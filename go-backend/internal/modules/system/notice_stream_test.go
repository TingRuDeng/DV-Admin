package system

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"
)

const (
	testStreamNoticePath = "/api/v1/system/notices/stream"
	testStreamUserAToken = "stream-user-a-token"
	testStreamUserBToken = "stream-user-b-token"
)

type streamTestAuthenticator struct {
	mu         sync.Mutex
	principals map[string]auth.Principal
	failures   map[string]error
	calls      map[string]int
}

func newStreamTestAuthenticator() *streamTestAuthenticator {
	return &streamTestAuthenticator{
		principals: map[string]auth.Principal{
			testStreamUserAToken: {ID: 101, Username: "user-a", Name: "用户 A", IsActive: 1},
			testStreamUserBToken: {ID: 102, Username: "user-b", Name: "用户 B", IsActive: 1},
		},
		failures: make(map[string]error),
		calls:    make(map[string]int),
	}
}

func (a *streamTestAuthenticator) Authenticate(
	_ context.Context,
	authorizationHeader string,
) (auth.AuthContext, error) {
	token, ok := strings.CutPrefix(authorizationHeader, "Bearer ")
	if !ok || token == "" {
		return auth.AuthContext{}, httpapi.NewAPIError(
			http.StatusUnauthorized,
			httpapi.CodeAccessTokenInvalid,
			"未提供认证令牌",
		)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls[token]++
	if err := a.failures[token]; err != nil {
		return auth.AuthContext{}, err
	}
	principal, exists := a.principals[token]
	if !exists {
		return auth.AuthContext{}, httpapi.NewAPIError(
			http.StatusUnauthorized,
			httpapi.CodeAccessTokenInvalid,
			"无效的访问令牌",
		)
	}
	return auth.AuthContext{Principal: principal}, nil
}

func (a *streamTestAuthenticator) invalidate(token string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failures[token] = err
}

func (a *streamTestAuthenticator) callCount(token string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls[token]
}

func newStreamTestServer(
	t *testing.T,
	authenticator auth.TokenAuthenticator,
	hub *NoticeStreamHub,
	heartbeat time.Duration,
) *httptest.Server {
	t.Helper()
	handler := NewHandler(nil, authenticator).WithNoticeStream(hub, heartbeat)
	router := chi.NewRouter()
	registry := httpapi.NewRouteRegistry(router)
	handler.registerNoticeRoutes(registry)
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		hub.Close()
		server.CloseClientConnections()
		server.Close()
	})
	return server
}

type streamTestFrame struct {
	Comment string
	Event   string
	Data    string
}

type streamTestReader struct {
	frames chan streamTestFrame
}

func newStreamTestReader(body io.ReadCloser) *streamTestReader {
	stream := &streamTestReader{frames: make(chan streamTestFrame, 128)}
	go func() {
		defer close(stream.frames)
		reader := bufio.NewReader(body)
		event := ""
		dataLines := make([]string, 0)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if len(line) > 0 {
					line = strings.TrimRight(line, "\r\n")
					if strings.HasPrefix(line, ":") {
						stream.frames <- streamTestFrame{Comment: strings.TrimSpace(line)}
					}
				}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if event != "" || len(dataLines) > 0 {
					stream.frames <- streamTestFrame{
						Event: event,
						Data:  strings.Join(dataLines, "\n"),
					}
					event = ""
					dataLines = dataLines[:0]
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
				stream.frames <- streamTestFrame{Comment: strings.TrimSpace(line)}
				continue
			}
			field, value, found := strings.Cut(line, ":")
			if !found {
				continue
			}
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "event":
				event = value
			case "data":
				dataLines = append(dataLines, value)
			}
		}
	}()
	return stream
}

func (r *streamTestReader) nextFrame(t *testing.T) streamTestFrame {
	t.Helper()
	select {
	case frame, ok := <-r.frames:
		if !ok {
			t.Fatal("SSE 流已关闭")
		}
		return frame
	case <-time.After(2 * time.Second):
		t.Fatal("等待 SSE 帧超时")
		return streamTestFrame{}
	}
}

func (r *streamTestReader) nextEvent(t *testing.T) streamTestFrame {
	t.Helper()
	for {
		frame := r.nextFrame(t)
		if frame.Event != "" {
			return frame
		}
	}
}

func (r *streamTestReader) expectConnected(t *testing.T) {
	t.Helper()
	frame := r.nextFrame(t)
	if frame.Comment != ": connected" {
		t.Fatalf("首个 SSE 帧 = %#v, want : connected", frame)
	}
}

func (r *streamTestReader) expectClosed(t *testing.T) {
	t.Helper()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case _, ok := <-r.frames:
			if !ok {
				return
			}
		case <-timer.C:
			t.Fatal("等待 SSE 流关闭超时")
		}
	}
}

func doStreamTestRequest(
	t *testing.T,
	url, token string,
) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		cancel()
		t.Fatalf("create SSE request: %v", err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	response, err := client.Do(request)
	if err != nil {
		cancel()
		t.Fatalf("open SSE request: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		_ = response.Body.Close()
	})
	return response, cancel
}

func openStreamTestReader(
	t *testing.T,
	baseURL, token string,
) (*http.Response, *streamTestReader, context.CancelFunc) {
	t.Helper()
	response, cancel := doStreamTestRequest(t, baseURL+testStreamNoticePath, token)
	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("SSE status = %d body=%s", response.StatusCode, string(raw))
	}
	return response, newStreamTestReader(response.Body), cancel
}

func TestNoticeStreamRequiresBearerHeader(t *testing.T) {
	authenticator := newStreamTestAuthenticator()
	hub := NewNoticeStreamHub()
	server := newStreamTestServer(t, authenticator, hub, 0)

	response, _ := doStreamTestRequest(t, server.URL+testStreamNoticePath, "")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("未认证状态码 = %d, want 401", response.StatusCode)
	}
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode 未认证响应: %v", err)
	}
	if envelope.Code != httpapi.CodeAccessTokenInvalid {
		t.Fatalf("未认证业务码 = %d, want %d", envelope.Code, httpapi.CodeAccessTokenInvalid)
	}

	queryResponse, _ := doStreamTestRequest(
		t,
		server.URL+testStreamNoticePath+"?token="+testStreamUserAToken,
		"",
	)
	if queryResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("query token 状态码 = %d, want 401", queryResponse.StatusCode)
	}
}

func TestNoticeStreamHeadersAndConnectedComment(t *testing.T) {
	authenticator := newStreamTestAuthenticator()
	hub := NewNoticeStreamHub()
	server := newStreamTestServer(t, authenticator, hub, 0)

	response, stream, _ := openStreamTestReader(t, server.URL, testStreamUserAToken)
	if contentType := response.Header.Get("Content-Type"); contentType != "text/event-stream; charset=utf-8" {
		t.Fatalf("Content-Type = %q", contentType)
	}
	if cacheControl := response.Header.Get("Cache-Control"); !strings.Contains(cacheControl, "no-cache") ||
		!strings.Contains(cacheControl, "no-transform") {
		t.Fatalf("Cache-Control = %q", cacheControl)
	}
	if buffering := response.Header.Get("X-Accel-Buffering"); buffering != "no" {
		t.Fatalf("X-Accel-Buffering = %q", buffering)
	}
	stream.expectConnected(t)
}

func TestNoticeStreamPublishedRevokedPayloadsAndTargetIsolation(t *testing.T) {
	authenticator := newStreamTestAuthenticator()
	hub := NewNoticeStreamHub()
	server := newStreamTestServer(t, authenticator, hub, 0)
	sink := NewNoticeEventSink(hub, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, streamA, _ := openStreamTestReader(t, server.URL, testStreamUserAToken)
	_, streamB, _ := openStreamTestReader(t, server.URL, testStreamUserBToken)
	streamA.expectConnected(t)
	streamB.expectConnected(t)

	publishTime := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	broadcastNotice := sqlcgen.SystemNotice{
		ID:            123,
		Title:         "系统维护通知",
		Content:       "正文不应出现在 SSE 中",
		Type:          1,
		TargetType:    1,
		PublisherID:   int32Pointer(7),
		PublisherName: "发布人",
		PublishTime:   pgtype.Timestamptz{Time: publishTime, Valid: true},
	}
	sink.PublishNoticePublished(context.Background(), broadcastNotice)

	for name, stream := range map[string]*streamTestReader{"A": streamA, "B": streamB} {
		event := stream.nextEvent(t)
		if event.Event != NoticeEventKindPublished {
			t.Fatalf("%s event = %q, want %q", name, event.Event, NoticeEventKindPublished)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(event.Data), &payload); err != nil {
			t.Fatalf("%s decode payload: %v", name, err)
		}
		if len(payload) != 4 {
			t.Fatalf("%s payload keys = %#v, want 4 minimal fields", name, payload)
		}
		if payload["id"] != float64(123) || payload["title"] != "系统维护通知" ||
			payload["type"] != float64(1) || payload["publishTime"] != "2026-12-23T10:00:00Z" {
			t.Fatalf("%s payload = %#v", name, payload)
		}
		for _, forbidden := range []string{"content", "targetUserIds", "publisherId", "publisherName"} {
			if _, exists := payload[forbidden]; exists {
				t.Fatalf("%s payload 包含禁用字段 %s: %s", name, forbidden, event.Data)
			}
		}
	}

	sink.PublishNoticeRevoked(context.Background(), broadcastNotice)
	for name, stream := range map[string]*streamTestReader{"A": streamA, "B": streamB} {
		event := stream.nextEvent(t)
		if event.Event != NoticeEventKindRevoked {
			t.Fatalf("%s event = %q, want %q", name, event.Event, NoticeEventKindRevoked)
		}
		if event.Data != `{"id":123}` {
			t.Fatalf("%s revoked payload = %q", name, event.Data)
		}
	}

	targetedNotice := sqlcgen.SystemNotice{
		ID:            201,
		Title:         "只发给 A",
		Type:          2,
		TargetType:    2,
		TargetUserIds: []byte(`[101]`),
		PublishTime:   pgtype.Timestamptz{Time: publishTime, Valid: true},
	}
	sink.PublishNoticePublished(context.Background(), targetedNotice)
	sink.PublishNoticePublished(context.Background(), sqlcgen.SystemNotice{
		ID:          202,
		Title:       "全体标记",
		Type:        1,
		TargetType:  1,
		PublishTime: pgtype.Timestamptz{Time: publishTime.Add(time.Minute), Valid: true},
	})

	eventA1 := streamA.nextEvent(t)
	eventA2 := streamA.nextEvent(t)
	if !strings.Contains(eventA1.Data, `"id":201`) || !strings.Contains(eventA2.Data, `"id":202`) {
		t.Fatalf("用户 A 事件顺序 = %q, %q", eventA1.Data, eventA2.Data)
	}
	eventB := streamB.nextEvent(t)
	if !strings.Contains(eventB.Data, `"id":202`) || strings.Contains(eventB.Data, `"id":201`) {
		t.Fatalf("非目标用户 B 收到定向事件: %q", eventB.Data)
	}

	sink.PublishNoticeRevoked(context.Background(), targetedNotice)
	sink.PublishNoticeRevoked(context.Background(), sqlcgen.SystemNotice{
		ID:         202,
		TargetType: 1,
	})
	revokedA1 := streamA.nextEvent(t)
	revokedA2 := streamA.nextEvent(t)
	if revokedA1.Data != `{"id":201}` || revokedA2.Data != `{"id":202}` {
		t.Fatalf("用户 A 撤回顺序 = %q, %q", revokedA1.Data, revokedA2.Data)
	}
	revokedB := streamB.nextEvent(t)
	if revokedB.Data != `{"id":202}` {
		t.Fatalf("非目标用户 B 收到定向撤回: %q", revokedB.Data)
	}
}

func TestNoticeStreamSlowClientBufferFullClosesConnection(t *testing.T) {
	hub := NewNoticeStreamHub()
	connection, ok := hub.Register(101)
	if !ok {
		t.Fatal("注册连接失败")
	}
	for index := 0; index < NoticeStreamEventBufferSize; index++ {
		hub.DispatchToUsers([]int32{101}, NoticeStreamEvent{
			Kind:     NoticeEventKindPublished,
			NoticeID: int32(index + 1),
		})
	}
	select {
	case <-connection.Done():
		t.Fatal("缓冲区未满时不应关闭连接")
	default:
	}
	hub.DispatchToUsers([]int32{101}, NoticeStreamEvent{
		Kind:     NoticeEventKindPublished,
		NoticeID: 17,
	})
	select {
	case <-connection.Done():
	case <-time.After(time.Second):
		t.Fatal("慢客户端缓冲满后未关闭连接")
	}
	if count := hub.ConnectionCount(101); count != 0 {
		t.Fatalf("慢客户端注销后连接数 = %d, want 0", count)
	}
}

func TestNoticeStreamPerUserConnectionLimitReturns429(t *testing.T) {
	authenticator := newStreamTestAuthenticator()
	hub := NewNoticeStreamHub()
	server := newStreamTestServer(t, authenticator, hub, 0)

	streams := make([]*streamTestReader, 0, 5)
	for index := 0; index < NoticeStreamMaxConnectionsPerUser; index++ {
		_, stream, _ := openStreamTestReader(t, server.URL, testStreamUserAToken)
		stream.expectConnected(t)
		streams = append(streams, stream)
	}

	sixth, _ := doStreamTestRequest(t, server.URL+testStreamNoticePath, testStreamUserAToken)
	if sixth.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("第 6 个连接状态码 = %d, want 429", sixth.StatusCode)
	}
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.NewDecoder(sixth.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode 429 响应: %v", err)
	}
	if envelope.Code != httpapi.CodeRateLimit {
		t.Fatalf("429 业务码 = %d, want %d", envelope.Code, httpapi.CodeRateLimit)
	}

	_, otherUserStream, _ := openStreamTestReader(t, server.URL, testStreamUserBToken)
	otherUserStream.expectConnected(t)
	if len(streams) != NoticeStreamMaxConnectionsPerUser {
		t.Fatalf("已建立连接数 = %d", len(streams))
	}
}

func TestNoticeStreamHeartbeatAuthInvalidClosesConnection(t *testing.T) {
	cases := []struct {
		name    string
		message string
	}{
		{name: "expired", message: "访问令牌已过期"},
		{name: "revoked", message: "令牌已被撤销"},
		{name: "disabled", message: "用户已被禁用"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			authenticator := newStreamTestAuthenticator()
			hub := NewNoticeStreamHub()
			server := newStreamTestServer(t, authenticator, hub, 15*time.Millisecond)
			_, stream, _ := openStreamTestReader(t, server.URL, testStreamUserAToken)
			stream.expectConnected(t)
			authenticator.invalidate(testStreamUserAToken, httpapi.NewAPIError(
				http.StatusUnauthorized,
				httpapi.CodeAccessTokenInvalid,
				testCase.message,
			))
			event := stream.nextEvent(t)
			if event.Event != "stream.closed" || event.Data != `{"reason":"auth_invalid"}` {
				t.Fatalf("认证失效事件 = %#v", event)
			}
			stream.expectClosed(t)
			if authenticator.callCount(testStreamUserAToken) < 2 {
				t.Fatal("心跳未复核认证令牌")
			}
		})
	}
}

func TestNoticeStreamHubCloseEndsHandler(t *testing.T) {
	authenticator := newStreamTestAuthenticator()
	hub := NewNoticeStreamHub()
	server := newStreamTestServer(t, authenticator, hub, 0)
	_, stream, _ := openStreamTestReader(t, server.URL, testStreamUserAToken)
	stream.expectConnected(t)

	hub.Close()
	stream.expectClosed(t)
	if count := hub.ConnectionCount(101); count != 0 {
		t.Fatalf("hub.Close 后连接数 = %d, want 0", count)
	}
}

type streamTestLookup struct {
	mu     sync.Mutex
	notice sqlcgen.SystemNotice
	calls  int
}

func (l *streamTestLookup) GetNoticeByID(
	_ context.Context,
	_ int32,
) (sqlcgen.SystemNotice, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	return l.notice, nil
}

func (l *streamTestLookup) callCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

func TestNoticeEventSinkSkipsSameSourceAndFiltersCrossInstanceTargets(t *testing.T) {
	hub := NewNoticeStreamHub()
	connectionA, _ := hub.Register(101)
	connectionB, _ := hub.Register(102)
	lookup := &streamTestLookup{
		notice: sqlcgen.SystemNotice{
			ID:            88,
			Title:         "跨实例定向通知",
			Type:          2,
			TargetType:    2,
			TargetUserIds: []byte(`[102]`),
			PublishTime:   pgtype.Timestamptz{Time: time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC), Valid: true},
		},
	}
	sink := NewNoticeEventSink(hub, nil, lookup, slog.New(slog.NewTextHandler(io.Discard, nil)))
	sink.WithSource("instance-a")

	sameSourcePayload, _ := json.Marshal(noticeEventMessage{
		Source:   "instance-a",
		Kind:     NoticeEventKindPublished,
		NoticeID: 88,
	})
	sink.handleRedisMessage(context.Background(), string(sameSourcePayload))
	if lookup.callCount() != 0 {
		t.Fatal("同 source 消息不应回查 PostgreSQL")
	}
	select {
	case event := <-connectionA.Events():
		t.Fatalf("同 source 消息不应分发: %#v", event)
	default:
	}

	otherSourcePayload, _ := json.Marshal(noticeEventMessage{
		Source:   "instance-b",
		Kind:     NoticeEventKindPublished,
		NoticeID: 88,
	})
	sink.handleRedisMessage(context.Background(), string(otherSourcePayload))
	if lookup.callCount() != 1 {
		t.Fatalf("跨实例消息回查次数 = %d, want 1", lookup.callCount())
	}
	select {
	case event := <-connectionA.Events():
		t.Fatalf("非目标用户收到跨实例通知: %#v", event)
	default:
	}
	select {
	case event := <-connectionB.Events():
		if event.Kind != NoticeEventKindPublished || event.NoticeID != 88 ||
			event.Title != "跨实例定向通知" || event.Type != 2 {
			t.Fatalf("目标用户收到事件 = %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("目标用户未收到跨实例通知")
	}
}

type noticePublishHook struct {
	redis.Hook
	mu                 sync.Mutex
	payload            string
	payloads           []string
	contextErr         error
	publishDeadline    time.Time
	hasPublishDeadline bool
}

func (h *noticePublishHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

func (h *noticePublishHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "publish" {
			if err := ctx.Err(); err != nil {
				h.mu.Lock()
				h.contextErr = err
				h.mu.Unlock()
				if intCmd, ok := cmd.(*redis.IntCmd); ok {
					intCmd.SetErr(err)
				}
				return err
			}
			args := cmd.Args()
			if len(args) >= 3 {
				h.mu.Lock()
				switch payload := args[2].(type) {
				case string:
					h.payload = payload
				case []byte:
					h.payload = string(payload)
				}
				h.payloads = append(h.payloads, h.payload)
				h.publishDeadline, h.hasPublishDeadline = ctx.Deadline()
				h.mu.Unlock()
			}
			if intCmd, ok := cmd.(*redis.IntCmd); ok {
				intCmd.SetVal(1)
				return nil
			}
		}
		return next(ctx, cmd)
	}
}

func (h *noticePublishHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestNoticeEventSinkRedisPublishIgnoresCanceledRequestContext(t *testing.T) {
	hub := NewNoticeStreamHub()
	connection, _ := hub.Register(101)
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = client.Close() })
	hook := &noticePublishHook{}
	client.AddHook(hook)
	sink := NewNoticeEventSink(hub, client, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	sink.WithSource("instance-canceled-ctx")

	requestCtx, cancelRequest := context.WithCancel(context.Background())
	cancelRequest()
	publishTime := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	notice := sqlcgen.SystemNotice{
		ID:            654,
		Title:         "取消后仍应跨实例发布",
		Type:          1,
		TargetType:    2,
		TargetUserIds: []byte(`[101]`),
		PublishTime:   pgtype.Timestamptz{Time: publishTime, Valid: true},
	}

	sink.PublishNoticePublished(requestCtx, notice)
	sink.PublishNoticeRevoked(requestCtx, sqlcgen.SystemNotice{
		ID:            notice.ID,
		TargetType:    notice.TargetType,
		TargetUserIds: notice.TargetUserIds,
	})

	for _, expectedKind := range []string{NoticeEventKindPublished, NoticeEventKindRevoked} {
		select {
		case event := <-connection.Events():
			if event.Kind != expectedKind || event.NoticeID != notice.ID {
				t.Fatalf("本地分发事件 = %#v, want kind=%s", event, expectedKind)
			}
		case <-time.After(time.Second):
			t.Fatalf("未收到本地分发事件 %s", expectedKind)
		}
	}

	hook.mu.Lock()
	payloads := append([]string(nil), hook.payloads...)
	contextErr := hook.contextErr
	hasDeadline := hook.hasPublishDeadline
	deadline := hook.publishDeadline
	hook.mu.Unlock()
	if contextErr != nil {
		t.Fatalf("Redis publish 收到已取消上下文: %v", contextErr)
	}
	if len(payloads) != 2 {
		t.Fatalf("Redis publish 次数 = %d, want 2", len(payloads))
	}
	if !hasDeadline || time.Until(deadline) > noticeEventPublishTimeout+time.Second {
		t.Fatalf("Redis publish 缺少有界超时: hasDeadline=%v deadline=%v", hasDeadline, deadline)
	}
	for index, expectedKind := range []string{NoticeEventKindPublished, NoticeEventKindRevoked} {
		var decoded map[string]any
		if err := json.Unmarshal([]byte(payloads[index]), &decoded); err != nil {
			t.Fatalf("decode Redis payload[%d]: %v", index, err)
		}
		if decoded["source"] != "instance-canceled-ctx" ||
			decoded["kind"] != expectedKind ||
			decoded["noticeId"] != float64(notice.ID) {
			t.Fatalf("Redis payload[%d] = %s", index, payloads[index])
		}
	}
}

func TestNoticeEventSinkPublishesMinimalRedisPayload(t *testing.T) {
	hub := NewNoticeStreamHub()
	connection, _ := hub.Register(101)
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = client.Close() })
	hook := &noticePublishHook{}
	client.AddHook(hook)
	sink := NewNoticeEventSink(hub, client, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	sink.WithSource("instance-test")

	sink.PublishNoticePublished(context.Background(), sqlcgen.SystemNotice{
		ID:            321,
		Title:         "标题不得进入 Redis",
		Content:       "正文",
		Type:          1,
		TargetType:    2,
		TargetUserIds: []byte(`[101]`),
		PublisherID:   int32Pointer(9),
		PublisherName: "发布人",
		PublishTime:   pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	select {
	case event := <-connection.Events():
		if event.Kind != NoticeEventKindPublished || event.NoticeID != 321 {
			t.Fatalf("本地分发事件 = %#v", event)
		}
	default:
		t.Fatal("本地分发未生效")
	}

	hook.mu.Lock()
	payload := hook.payload
	hook.mu.Unlock()
	if payload == "" {
		t.Fatal("未捕获 Redis publish 消息")
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		t.Fatalf("decode Redis payload: %v", err)
	}
	if len(decoded) != 3 || decoded["source"] != "instance-test" ||
		decoded["kind"] != NoticeEventKindPublished || decoded["noticeId"] != float64(321) {
		t.Fatalf("Redis payload = %s", payload)
	}
	for _, forbidden := range []string{"title", "content", "publisherName", "targetUserIds"} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("Redis payload 包含敏感字段 %s: %s", forbidden, payload)
		}
	}
}

func TestNoticeEventSinkRedisPublishFailureWarnsWithoutBlockingLocalDispatch(t *testing.T) {
	hub := NewNoticeStreamHub()
	connection, _ := hub.Register(101)
	client := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   -1,
	})
	t.Cleanup(func() { _ = client.Close() })
	var logs bytes.Buffer
	sink := NewNoticeEventSink(hub, client, nil, slog.New(slog.NewTextHandler(&logs, nil)))

	sink.PublishNoticePublished(context.Background(), sqlcgen.SystemNotice{
		ID:         99,
		Title:      "本地仍应送达",
		Type:       1,
		TargetType: 1,
		PublishTime: pgtype.Timestamptz{
			Time:  time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
			Valid: true,
		},
	})
	select {
	case event := <-connection.Events():
		if event.NoticeID != 99 {
			t.Fatalf("本地事件 = %#v", event)
		}
	default:
		t.Fatal("Redis 发布失败时本地分发应已送达")
	}
	if !strings.Contains(logs.String(), "WARN") || !strings.Contains(logs.String(), "发布通知事件到 Redis 失败") {
		t.Fatalf("Redis 发布失败日志 = %q", logs.String())
	}
}

type recordingNoticeEventPublisher struct {
	mu        sync.Mutex
	published []sqlcgen.SystemNotice
	revoked   []sqlcgen.SystemNotice
}

func (p *recordingNoticeEventPublisher) PublishNoticePublished(
	_ context.Context,
	notice sqlcgen.SystemNotice,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.published = append(p.published, notice)
}

func (p *recordingNoticeEventPublisher) PublishNoticeRevoked(
	_ context.Context,
	notice sqlcgen.SystemNotice,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.revoked = append(p.revoked, notice)
}

func (p *recordingNoticeEventPublisher) counts() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.published), len(p.revoked)
}

type fakeNoticeTx struct {
	pgx.Tx
	row           sqlcgen.SystemNotice
	updateErr     error
	commitErr     error
	commitCalls   int
	rollbackCalls int
}

func (tx *fakeNoticeTx) QueryRow(
	_ context.Context,
	sql string,
	args ...any,
) pgx.Row {
	if strings.Contains(sql, "UPDATE system_notices") {
		if tx.updateErr != nil {
			return &fakeNoticeRow{err: tx.updateErr}
		}
		if strings.Contains(sql, "publish_status = 1") {
			tx.row.PublishStatus = 1
			if len(args) > 1 {
				if publishTime, ok := args[1].(pgtype.Timestamptz); ok {
					tx.row.PublishTime = publishTime
				}
			}
		} else if strings.Contains(sql, "publish_status = -1") {
			tx.row.PublishStatus = -1
			if len(args) > 1 {
				if revokeTime, ok := args[1].(pgtype.Timestamptz); ok {
					tx.row.RevokeTime = revokeTime
				}
			}
		}
	}
	return &fakeNoticeRow{row: tx.row}
}

func (tx *fakeNoticeTx) Commit(context.Context) error {
	tx.commitCalls++
	return tx.commitErr
}

func (tx *fakeNoticeTx) Rollback(context.Context) error {
	tx.rollbackCalls++
	return nil
}

type fakeNoticeRow struct {
	row sqlcgen.SystemNotice
	err error
}

func (r *fakeNoticeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != 14 {
		return errors.New("unexpected notice scan destination count")
	}
	*dest[0].(*int32) = r.row.ID
	*dest[1].(*pgtype.Timestamptz) = r.row.CreatedAt
	*dest[2].(*pgtype.Timestamptz) = r.row.UpdatedAt
	*dest[3].(*string) = r.row.Title
	*dest[4].(*string) = r.row.Content
	*dest[5].(*int32) = r.row.Type
	*dest[6].(*string) = r.row.Level
	*dest[7].(*int32) = r.row.TargetType
	*dest[8].(*[]byte) = r.row.TargetUserIds
	*dest[9].(**int32) = r.row.PublisherID
	*dest[10].(*string) = r.row.PublisherName
	*dest[11].(*int32) = r.row.PublishStatus
	*dest[12].(*pgtype.Timestamptz) = r.row.PublishTime
	*dest[13].(*pgtype.Timestamptz) = r.row.RevokeTime
	return nil
}

func newNoticeServiceForTxTest(tx *fakeNoticeTx, publisher NoticeEventPublisher) *Service {
	service := &Service{noticeEventSink: publisher}
	service.beginNoticeTxFn = func(context.Context) (pgx.Tx, error) {
		return tx, nil
	}
	return service
}

func TestNoticePublishAndRevokeEmitOnlyAfterCommittedChange(t *testing.T) {
	publisher := &recordingNoticeEventPublisher{}
	tx := &fakeNoticeTx{row: sqlcgen.SystemNotice{
		ID:            77,
		Title:         "生命周期通知",
		Type:          1,
		TargetType:    1,
		PublishStatus: 0,
	}}
	service := newNoticeServiceForTxTest(tx, publisher)

	if err := service.PublishNotice(context.Background(), nil, 77); err != nil {
		t.Fatalf("PublishNotice() error = %v", err)
	}
	publishedCount, revokedCount := publisher.counts()
	if publishedCount != 1 || revokedCount != 0 {
		t.Fatalf("首次发布事件数 = %d/%d, want 1/0", publishedCount, revokedCount)
	}
	if tx.row.PublishStatus != 1 {
		t.Fatalf("发布后状态 = %d", tx.row.PublishStatus)
	}

	if err := service.PublishNotice(context.Background(), nil, 77); err != nil {
		t.Fatalf("重复 PublishNotice() error = %v", err)
	}
	publishedCount, _ = publisher.counts()
	if publishedCount != 1 {
		t.Fatalf("重复发布不应重发事件，当前事件数 = %d", publishedCount)
	}

	if err := service.RevokeNotice(context.Background(), nil, 77); err != nil {
		t.Fatalf("RevokeNotice() error = %v", err)
	}
	publishedCount, revokedCount = publisher.counts()
	if publishedCount != 1 || revokedCount != 1 {
		t.Fatalf("首次撤回事件数 = %d/%d, want 1/1", publishedCount, revokedCount)
	}
	if tx.row.PublishStatus != -1 {
		t.Fatalf("撤回后状态 = %d", tx.row.PublishStatus)
	}

	if err := service.RevokeNotice(context.Background(), nil, 77); err != nil {
		t.Fatalf("重复 RevokeNotice() error = %v", err)
	}
	_, revokedCount = publisher.counts()
	if revokedCount != 1 {
		t.Fatalf("重复撤回不应重发事件，当前事件数 = %d", revokedCount)
	}
}

func TestNoticePublishAndRevokeDoNotEmitOnRollbackOrCommitFailure(t *testing.T) {
	publishError := errors.New("更新通知失败")
	publisher := &recordingNoticeEventPublisher{}
	tx := &fakeNoticeTx{
		row: sqlcgen.SystemNotice{
			ID:            88,
			Title:         "回滚通知",
			TargetType:    1,
			PublishStatus: 0,
		},
		updateErr: publishError,
	}
	service := newNoticeServiceForTxTest(tx, publisher)
	if err := service.PublishNotice(context.Background(), nil, 88); !errors.Is(err, publishError) {
		t.Fatalf("发布更新失败 error = %v", err)
	}
	if tx.rollbackCalls == 0 {
		t.Fatal("发布失败后未回滚事务")
	}
	if publishedCount, revokedCount := publisher.counts(); publishedCount != 0 || revokedCount != 0 {
		t.Fatalf("回滚后发送了事件: %d/%d", publishedCount, revokedCount)
	}

	commitError := errors.New("提交事务失败")
	commitTx := &fakeNoticeTx{
		row: sqlcgen.SystemNotice{
			ID:            89,
			Title:         "提交失败通知",
			TargetType:    1,
			PublishStatus: 0,
		},
		commitErr: commitError,
	}
	commitService := newNoticeServiceForTxTest(commitTx, publisher)
	if err := commitService.PublishNotice(context.Background(), nil, 89); !errors.Is(err, commitError) {
		t.Fatalf("提交失败 error = %v", err)
	}
	if commitTx.rollbackCalls == 0 {
		t.Fatal("提交失败后未调用事务回滚清理")
	}
	if publishedCount, revokedCount := publisher.counts(); publishedCount != 0 || revokedCount != 0 {
		t.Fatalf("事务提交失败后发送了事件: %d/%d", publishedCount, revokedCount)
	}

	revokeTx := &fakeNoticeTx{
		row: sqlcgen.SystemNotice{
			ID:            90,
			Title:         "撤回失败通知",
			TargetType:    1,
			PublishStatus: 1,
		},
		updateErr: errors.New("撤回更新失败"),
		commitErr: errors.New("撤回提交失败"),
	}
	revokeService := newNoticeServiceForTxTest(revokeTx, publisher)
	if err := revokeService.RevokeNotice(context.Background(), nil, 90); err == nil {
		t.Fatal("撤回失败应返回错误")
	}
	if revokeTx.rollbackCalls == 0 {
		t.Fatal("撤回失败后未回滚事务")
	}
	if publishedCount, revokedCount := publisher.counts(); publishedCount != 0 || revokedCount != 0 {
		t.Fatalf("撤回失败后发送了事件: %d/%d", publishedCount, revokedCount)
	}
}
