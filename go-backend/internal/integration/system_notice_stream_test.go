//go:build integration

package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/information"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type noticeStreamInstance struct {
	server *httptestServer
	hub    *system.NoticeStreamHub
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newNoticeStreamInstance(
	t *testing.T,
	pool *pgxpool.Pool,
	redisClient *redis.Client,
	tokens *auth.TokenManager,
	source string,
) *noticeStreamInstance {
	t.Helper()
	store := auth.NewRedisStore(redisClient)
	limiter := auth.NewLoginThrottle(redisClient)
	accessCache := auth.NewAccessCache(redisClient)
	repository := oauth.NewSQLRepository(pool)
	oauthService := oauth.NewService(repository, tokens, store, limiter, oauth.Options{
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
		AccessCache:     accessCache,
	})
	authenticator := oauth.NewAuthenticator(oauthService)
	systemService := system.NewService(pool, store, accessCache, system.ServiceConfig{
		DefaultPassword:   integrationDefault,
		PasswordMinLength: auth.MinPasswordLength,
		PasswordMaxLength: auth.MaxPasswordLength,
		RefreshTokenTTL:   tokens.RefreshTTL(),
		MaxUploadSize:     10 * 1024 * 1024,
	})
	hub := system.NewNoticeStreamHub()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sink := system.NewNoticeEventSink(hub, redisClient, systemService, logger).WithSource(source)
	systemService.SetNoticeEventSink(sink)
	subscriptionCtx, cancel := context.WithCancel(context.Background())
	instance := &noticeStreamInstance{hub: hub, cancel: cancel}
	instance.wg.Add(1)
	go func() {
		defer instance.wg.Done()
		sink.Subscribe(subscriptionCtx)
	}()

	auditMiddleware := audit.Middleware(system.NewOperationLogSink(pool), audit.Options{
		Logger:          logger,
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
	})
	informationService := information.NewService(pool, store, information.ServiceConfig{
		PasswordMinLength: auth.MinPasswordLength,
		PasswordMaxLength: auth.MaxPasswordLength,
		RefreshTokenTTL:   tokens.RefreshTTL(),
		MediaRoot:         t.TempDir(),
	})
	router := httpapi.NewRouter(httpapi.RouterDeps{
		AllowedHosts:       []string{"localhost", "127.0.0.1"},
		CORSAllowedOrigins: []string{"http://localhost:9527"},
		Health:             httpapi.NewHealthHandler(pool, redisPinger{client: redisClient}),
	})
	routes := httpapi.NewRouteRegistry(router)
	oauth.NewHandler(oauthService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	system.NewHandler(systemService, authenticator).
		WithAudit(auditMiddleware).
		WithNoticeStream(hub, 20*time.Millisecond).
		RegisterRoutes(routes)
	information.NewHandler(informationService, authenticator).
		WithAudit(auditMiddleware).
		RegisterRoutes(routes)
	instance.server = newHTTPTestServer(t, router)
	t.Cleanup(func() {
		cancel()
		instance.wg.Wait()
		hub.Close()
	})
	return instance
}

type integrationSSEFrame struct {
	Event string
	Data  string
}

type integrationSSEReader struct {
	frames chan integrationSSEFrame
}

func newIntegrationSSEReader(body io.ReadCloser) *integrationSSEReader {
	reader := &integrationSSEReader{frames: make(chan integrationSSEFrame, 128)}
	go func() {
		defer close(reader.frames)
		scanner := bufio.NewScanner(body)
		event := ""
		dataLines := make([]string, 0)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			if line == "" {
				if event != "" || len(dataLines) > 0 {
					reader.frames <- integrationSSEFrame{
						Event: event,
						Data:  strings.Join(dataLines, "\n"),
					}
					event = ""
					dataLines = dataLines[:0]
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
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
	return reader
}

func (r *integrationSSEReader) nextEvent(t *testing.T) integrationSSEFrame {
	t.Helper()
	select {
	case frame, ok := <-r.frames:
		if !ok {
			t.Fatal("SSE 流已关闭")
		}
		return frame
	case <-time.After(3 * time.Second):
		t.Fatal("等待 SSE 事件超时")
		return integrationSSEFrame{}
	}
}

func (r *integrationSSEReader) expectClosed(t *testing.T) {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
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

func openIntegrationNoticeStream(
	t *testing.T,
	baseURL, token string,
) (*integrationSSEReader, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		baseURL+"/api/v1/system/notices/stream",
		nil,
	)
	if err != nil {
		cancel()
		t.Fatalf("build SSE request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	response, err := client.Do(request)
	if err != nil {
		cancel()
		t.Fatalf("open SSE stream: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		cancel()
		t.Fatalf("SSE status = %d body=%s", response.StatusCode, string(raw))
	}
	t.Cleanup(func() {
		cancel()
		_ = response.Body.Close()
	})
	return newIntegrationSSEReader(response.Body), cancel
}

func createNoticeForStreamTest(
	t *testing.T,
	client *http.Client,
	baseURL, adminToken, title string,
	targetType int32,
	targetUserIDs []int32,
) int32 {
	t.Helper()
	payload := map[string]any{
		"title":      title,
		"content":    "SSE 集成测试正文",
		"type":       1,
		"level":      "L",
		"targetType": targetType,
	}
	if targetUserIDs != nil {
		payload["targetUserIds"] = targetUserIDs
	}
	response := requestJSON(
		t,
		client,
		http.MethodPost,
		baseURL+"/api/v1/system/notices",
		adminToken,
		payload,
	)
	requireSuccessEnvelope(t, response)
	var data struct {
		ID int32 `json:"id"`
	}
	if err := json.Unmarshal(response.Envelope.Data, &data); err != nil {
		t.Fatalf("decode created notice: %v", err)
	}
	return data.ID
}

func publishNoticeActionForStreamTest(
	t *testing.T,
	client *http.Client,
	baseURL, adminToken, action string,
	noticeID int32,
) integrationHTTPResponse {
	t.Helper()
	return requestJSON(
		t,
		client,
		http.MethodPut,
		fmt.Sprintf("%s/api/v1/system/notices/%d/%s", baseURL, noticeID, action),
		adminToken,
		nil,
	)
}

func TestNoticeStreamDualInstanceBroadcastTargetedRevokeAndRollback(t *testing.T) {
	pool, redisClient := prepareSeededIntegration(t)
	tokens := integrationTokenManager()
	instanceA := newNoticeStreamInstance(t, pool, redisClient, tokens, "integration-instance-a")
	instanceB := newNoticeStreamInstance(t, pool, redisClient, tokens, "integration-instance-b")
	client := newIntegrationHTTPClient()

	adminID := queryScalarInt32(t, pool, `SELECT id FROM system_users WHERE username = 'admin'`)
	visitorID := queryScalarInt32(t, pool, `SELECT id FROM system_users WHERE username = 'visitor'`)
	adminToken := issueToken(t, tokens, adminID, "admin", "超级管理员", time.Now().UTC())
	visitorToken := issueToken(t, tokens, visitorID, "visitor", "访客用户", time.Now().UTC())

	adminStream, _ := openIntegrationNoticeStream(t, instanceB.server.URL, adminToken)
	visitorStream, _ := openIntegrationNoticeStream(t, instanceB.server.URL, visitorToken)

	allNoticeID := createNoticeForStreamTest(
		t, client, instanceA.server.URL, adminToken, "跨实例全体通知", 1, nil,
	)
	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "publish", allNoticeID,
	))
	for name, stream := range map[string]*integrationSSEReader{
		"admin": adminStream, "visitor": visitorStream,
	} {
		event := stream.nextEvent(t)
		if event.Event != system.NoticeEventKindPublished {
			t.Fatalf("%s event = %#v", name, event)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(event.Data), &payload); err != nil {
			t.Fatalf("%s decode published payload: %v", name, err)
		}
		if int32(payload["id"].(float64)) != allNoticeID ||
			payload["title"] != "跨实例全体通知" {
			t.Fatalf("%s published payload = %#v", name, payload)
		}
		if len(payload) != 4 {
			t.Fatalf("%s published payload fields = %#v", name, payload)
		}
	}

	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "revoke", allNoticeID,
	))
	for name, stream := range map[string]*integrationSSEReader{
		"admin": adminStream, "visitor": visitorStream,
	} {
		event := stream.nextEvent(t)
		if event.Event != system.NoticeEventKindRevoked || event.Data != fmt.Sprintf(`{"id":%d}`, allNoticeID) {
			t.Fatalf("%s revoked event = %#v", name, event)
		}
	}

	targetedNoticeID := createNoticeForStreamTest(
		t, client, instanceA.server.URL, adminToken, "跨实例定向通知", 2, []int32{visitorID},
	)
	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "publish", targetedNoticeID,
	))
	markerNoticeID := createNoticeForStreamTest(
		t, client, instanceA.server.URL, adminToken, "定向隔离标记", 1, nil,
	)
	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "publish", markerNoticeID,
	))
	visitorFirst := visitorStream.nextEvent(t)
	visitorSecond := visitorStream.nextEvent(t)
	if !strings.Contains(visitorFirst.Data, fmt.Sprintf(`"id":%d`, targetedNoticeID)) ||
		!strings.Contains(visitorSecond.Data, fmt.Sprintf(`"id":%d`, markerNoticeID)) {
		t.Fatalf("visitor 事件顺序 = %#v / %#v", visitorFirst, visitorSecond)
	}
	adminMarker := adminStream.nextEvent(t)
	if !strings.Contains(adminMarker.Data, fmt.Sprintf(`"id":%d`, markerNoticeID)) ||
		strings.Contains(adminMarker.Data, fmt.Sprintf(`"id":%d`, targetedNoticeID)) {
		t.Fatalf("非目标管理员收到定向事件: %#v", adminMarker)
	}

	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "revoke", targetedNoticeID,
	))
	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "revoke", markerNoticeID,
	))
	visitorRevokeFirst := visitorStream.nextEvent(t)
	visitorRevokeSecond := visitorStream.nextEvent(t)
	if visitorRevokeFirst.Data != fmt.Sprintf(`{"id":%d}`, targetedNoticeID) ||
		visitorRevokeSecond.Data != fmt.Sprintf(`{"id":%d}`, markerNoticeID) {
		t.Fatalf("visitor 撤回顺序 = %#v / %#v", visitorRevokeFirst, visitorRevokeSecond)
	}
	adminRevokeMarker := adminStream.nextEvent(t)
	if adminRevokeMarker.Data != fmt.Sprintf(`{"id":%d}`, markerNoticeID) {
		t.Fatalf("非目标管理员收到定向撤回: %#v", adminRevokeMarker)
	}

	rollbackNoticeID := createNoticeForStreamTest(
		t, client, instanceA.server.URL, adminToken, "事务回滚通知", 1, nil,
	)
	execSQL(t, pool, fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION fail_notice_publish_%d() RETURNS trigger AS $$
		BEGIN
			IF NEW.id = %d AND NEW.publish_status = 1 THEN
				RAISE EXCEPTION 'forced notice publish rollback';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql`, rollbackNoticeID, rollbackNoticeID))
	execSQL(t, pool, fmt.Sprintf(
		`CREATE TRIGGER fail_notice_publish_%d BEFORE UPDATE ON system_notices
		 FOR EACH ROW EXECUTE FUNCTION fail_notice_publish_%d()`,
		rollbackNoticeID,
		rollbackNoticeID,
	))
	failedPublish := publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "publish", rollbackNoticeID,
	)
	if failedPublish.Status == http.StatusOK {
		t.Fatalf("触发回滚的发布不应成功: %s", failedPublish.Raw)
	}
	if status := queryScalarInt32(
		t, pool, `SELECT publish_status FROM system_notices WHERE id = $1`, rollbackNoticeID,
	); status != 0 {
		t.Fatalf("回滚后 publish_status = %d, want 0", status)
	}
	rollbackMarkerID := createNoticeForStreamTest(
		t, client, instanceA.server.URL, adminToken, "回滚后标记", 1, nil,
	)
	requireSuccessEnvelope(t, publishNoticeActionForStreamTest(
		t, client, instanceA.server.URL, adminToken, "publish", rollbackMarkerID,
	))
	for name, stream := range map[string]*integrationSSEReader{
		"admin": adminStream, "visitor": visitorStream,
	} {
		event := stream.nextEvent(t)
		if !strings.Contains(event.Data, fmt.Sprintf(`"id":%d`, rollbackMarkerID)) ||
			strings.Contains(event.Data, fmt.Sprintf(`"id":%d`, rollbackNoticeID)) {
			t.Fatalf("%s 回滚后收到事件 = %#v", name, event)
		}
	}
	execSQL(t, pool, fmt.Sprintf(
		`DROP TRIGGER IF EXISTS fail_notice_publish_%d ON system_notices`,
		rollbackNoticeID,
	))
	execSQL(t, pool, fmt.Sprintf(
		`DROP FUNCTION IF EXISTS fail_notice_publish_%d()`,
		rollbackNoticeID,
	))
}

func TestNoticeStreamClosesOnLogoutPasswordChangeAndDisable(t *testing.T) {
	pool, redisClient := prepareSeededIntegration(t)
	tokens := integrationTokenManager()
	instanceA := newNoticeStreamInstance(t, pool, redisClient, tokens, "integration-auth-instance-a")
	instanceB := newNoticeStreamInstance(t, pool, redisClient, tokens, "integration-auth-instance-b")
	client := newIntegrationHTTPClient()
	password := "Lifecycle Passphrase 2026"

	cases := []struct {
		name       string
		username   string
		invalidate func(t *testing.T, userID int32, token string)
	}{
		{
			name:     "logout",
			username: "sse_logout_user",
			invalidate: func(t *testing.T, _ int32, token string) {
				response := requestJSON(
					t, client, http.MethodPost, instanceA.server.URL+"/api/v1/oauth/logout/",
					token, map[string]any{},
				)
				requireSuccessEnvelope(t, response)
			},
		},
		{
			name:     "password_change",
			username: "sse_password_user",
			invalidate: func(t *testing.T, _ int32, token string) {
				response := requestJSON(
					t, client, http.MethodPut, instanceA.server.URL+"/api/v1/information/password/",
					token,
					map[string]string{
						"oldPassword":     password,
						"newPassword":     "Lifecycle Changed Passphrase 2026",
						"confirmPassword": "Lifecycle Changed Passphrase 2026",
					},
				)
				requireSuccessEnvelope(t, response)
			},
		},
		{
			name:     "disable",
			username: "sse_disabled_user",
			invalidate: func(t *testing.T, userID int32, _ string) {
				execSQL(t, pool, `UPDATE system_users SET is_active = 0 WHERE id = $1`, userID)
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			userID := insertPhase2User(
				t, pool, testCase.username, password, testCase.username, nil, 1, false,
			)
			token := issueToken(
				t, tokens, userID, testCase.username, testCase.username, time.Now().UTC(),
			)
			stream, _ := openIntegrationNoticeStream(t, instanceB.server.URL, token)
			testCase.invalidate(t, userID, token)
			closed := stream.nextEvent(t)
			if closed.Event != "stream.closed" || closed.Data != `{"reason":"auth_invalid"}` {
				t.Fatalf("认证终止事件 = %#v", closed)
			}
			stream.expectClosed(t)
		})
	}
}
