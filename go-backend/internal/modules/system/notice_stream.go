package system

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/redis/go-redis/v9"
)

const (
	NoticeEventChannel                = "dvadmin:notice-events:v1"
	NoticeEventKindPublished          = "notice.published"
	NoticeEventKindRevoked            = "notice.revoked"
	NoticeStreamMaxConnectionsPerUser = 5
	NoticeStreamEventBufferSize       = 16
	defaultNoticeStreamHeartbeat      = 25 * time.Second
	noticeEventPublishTimeout         = 2 * time.Second
)

type NoticeStreamEvent struct {
	Kind        string
	NoticeID    int32
	Title       string
	Type        int32
	PublishTime *time.Time
}

type NoticeStreamConnection struct {
	hub       *NoticeStreamHub
	userID    int32
	events    chan NoticeStreamEvent
	done      chan struct{}
	closeOnce sync.Once
}

func (c *NoticeStreamConnection) Events() <-chan NoticeStreamEvent {
	return c.events
}

func (c *NoticeStreamConnection) Done() <-chan struct{} {
	return c.done
}

func (c *NoticeStreamConnection) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.hub.remove(c)
	})
}

func (c *NoticeStreamConnection) trySend(event NoticeStreamEvent) bool {
	select {
	case <-c.done:
		return false
	default:
	}
	select {
	case c.events <- event:
		return true
	default:
		c.Close()
		return false
	}
}

type NoticeStreamHub struct {
	mu          sync.Mutex
	connections map[int32]map[*NoticeStreamConnection]struct{}
	closed      bool
}

func NewNoticeStreamHub() *NoticeStreamHub {
	return &NoticeStreamHub{
		connections: make(map[int32]map[*NoticeStreamConnection]struct{}),
	}
}

func (h *NoticeStreamHub) Register(userID int32) (*NoticeStreamConnection, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, false
	}
	userConnections := h.connections[userID]
	if len(userConnections) >= NoticeStreamMaxConnectionsPerUser {
		return nil, false
	}
	if userConnections == nil {
		userConnections = make(map[*NoticeStreamConnection]struct{})
		h.connections[userID] = userConnections
	}
	connection := &NoticeStreamConnection{
		hub:    h,
		userID: userID,
		events: make(chan NoticeStreamEvent, NoticeStreamEventBufferSize),
		done:   make(chan struct{}),
	}
	userConnections[connection] = struct{}{}
	return connection, true
}

func (h *NoticeStreamHub) remove(connection *NoticeStreamConnection) {
	h.mu.Lock()
	defer h.mu.Unlock()
	userConnections := h.connections[connection.userID]
	delete(userConnections, connection)
	if len(userConnections) == 0 {
		delete(h.connections, connection.userID)
	}
}

func (h *NoticeStreamHub) ConnectionCount(userID int32) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.connections[userID])
}

func (h *NoticeStreamHub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	connections := make([]*NoticeStreamConnection, 0)
	for _, userConnections := range h.connections {
		for connection := range userConnections {
			connections = append(connections, connection)
		}
	}
	h.connections = make(map[int32]map[*NoticeStreamConnection]struct{})
	h.mu.Unlock()
	for _, connection := range connections {
		connection.closeOnce.Do(func() {
			close(connection.done)
		})
	}
}

func (h *NoticeStreamHub) DispatchAll(event NoticeStreamEvent) {
	h.mu.Lock()
	connections := make([]*NoticeStreamConnection, 0)
	for _, userConnections := range h.connections {
		for connection := range userConnections {
			connections = append(connections, connection)
		}
	}
	h.mu.Unlock()
	for _, connection := range connections {
		connection.trySend(event)
	}
}

func (h *NoticeStreamHub) DispatchToUsers(userIDs []int32, event NoticeStreamEvent) {
	if len(userIDs) == 0 {
		return
	}
	targets := make(map[int32]struct{}, len(userIDs))
	for _, userID := range userIDs {
		targets[userID] = struct{}{}
	}
	h.mu.Lock()
	connections := make([]*NoticeStreamConnection, 0)
	for userID := range targets {
		for connection := range h.connections[userID] {
			connections = append(connections, connection)
		}
	}
	h.mu.Unlock()
	for _, connection := range connections {
		connection.trySend(event)
	}
}

type NoticeLookup interface {
	GetNoticeByID(ctx context.Context, noticeID int32) (sqlcgen.SystemNotice, error)
}

type noticeEventMessage struct {
	Source   string `json:"source"`
	Kind     string `json:"kind"`
	NoticeID int32  `json:"noticeId"`
}

type NoticeEventSink struct {
	hub    *NoticeStreamHub
	client *redis.Client
	lookup NoticeLookup
	source string
	logger *slog.Logger
}

func NewNoticeEventSink(
	hub *NoticeStreamHub,
	client *redis.Client,
	lookup NoticeLookup,
	logger *slog.Logger,
) *NoticeEventSink {
	if logger == nil {
		logger = slog.Default()
	}
	return &NoticeEventSink{
		hub:    hub,
		client: client,
		lookup: lookup,
		source: newNoticeInstanceID(),
		logger: logger,
	}
}

func newNoticeInstanceID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err == nil {
		return hex.EncodeToString(buffer)
	}
	return time.Now().UTC().Format("20060102150405.000000000")
}

func (s *NoticeEventSink) WithSource(source string) *NoticeEventSink {
	s.source = source
	return s
}

func (s *NoticeEventSink) Source() string {
	return s.source
}

func (s *NoticeEventSink) PublishNoticePublished(ctx context.Context, notice sqlcgen.SystemNotice) {
	if s == nil {
		return
	}
	event := NoticeStreamEvent{
		Kind:        NoticeEventKindPublished,
		NoticeID:    notice.ID,
		Title:       notice.Title,
		Type:        notice.Type,
		PublishTime: timestampPointer(notice.PublishTime),
	}
	s.dispatchLocal(notice, event)
	s.publishRedis(ctx, NoticeEventKindPublished, notice.ID)
}

func (s *NoticeEventSink) PublishNoticeRevoked(ctx context.Context, notice sqlcgen.SystemNotice) {
	if s == nil {
		return
	}
	event := NoticeStreamEvent{
		Kind:     NoticeEventKindRevoked,
		NoticeID: notice.ID,
	}
	s.dispatchLocal(notice, event)
	s.publishRedis(ctx, NoticeEventKindRevoked, notice.ID)
}

func (s *NoticeEventSink) dispatchLocal(notice sqlcgen.SystemNotice, event NoticeStreamEvent) {
	switch notice.TargetType {
	case 1:
		s.hub.DispatchAll(event)
	case 2:
		s.hub.DispatchToUsers(decodeNoticeTargetIDs(notice.TargetUserIds), event)
	}
}

func (s *NoticeEventSink) publishRedis(ctx context.Context, kind string, noticeID int32) {
	if s.client == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	publishCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		noticeEventPublishTimeout,
	)
	defer cancel()
	payload, err := json.Marshal(noticeEventMessage{
		Source:   s.source,
		Kind:     kind,
		NoticeID: noticeID,
	})
	if err != nil {
		s.logger.Warn("编码通知事件失败", "kind", kind, "noticeId", noticeID, "error", err)
		return
	}
	if err := s.client.Publish(publishCtx, NoticeEventChannel, payload).Err(); err != nil {
		s.logger.Warn("发布通知事件到 Redis 失败", "kind", kind, "noticeId", noticeID, "error", err)
	}
}

func (s *NoticeEventSink) Subscribe(ctx context.Context) {
	if s.client == nil {
		return
	}
	pubsub := s.client.Subscribe(ctx, NoticeEventChannel)
	defer func() { _ = pubsub.Close() }()
	messages := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-messages:
			if !ok {
				return
			}
			s.handleRedisMessage(ctx, message.Payload)
		}
	}
}

func (s *NoticeEventSink) handleRedisMessage(ctx context.Context, payload string) {
	var message noticeEventMessage
	if err := json.Unmarshal([]byte(payload), &message); err != nil {
		s.logger.Warn("解析通知事件失败", "error", err)
		return
	}
	if message.Source == s.source {
		return
	}
	if message.Kind != NoticeEventKindPublished && message.Kind != NoticeEventKindRevoked {
		s.logger.Warn("忽略未知通知事件类型", "kind", message.Kind, "noticeId", message.NoticeID)
		return
	}
	if s.lookup == nil {
		return
	}
	notice, err := s.lookup.GetNoticeByID(ctx, message.NoticeID)
	if err != nil {
		s.logger.Warn("回查通知事件失败", "kind", message.Kind, "noticeId", message.NoticeID, "error", err)
		return
	}
	if message.Kind == NoticeEventKindPublished {
		s.dispatchLocal(notice, NoticeStreamEvent{
			Kind:        NoticeEventKindPublished,
			NoticeID:    notice.ID,
			Title:       notice.Title,
			Type:        notice.Type,
			PublishTime: timestampPointer(notice.PublishTime),
		})
		return
	}
	s.dispatchLocal(notice, NoticeStreamEvent{
		Kind:     NoticeEventKindRevoked,
		NoticeID: notice.ID,
	})
}

type noticePublishedPayload struct {
	ID          int32      `json:"id"`
	Title       string     `json:"title"`
	Type        int32      `json:"type"`
	PublishTime *time.Time `json:"publishTime"`
}

type noticeRevokedPayload struct {
	ID int32 `json:"id"`
}

type noticeStreamClosedPayload struct {
	Reason string `json:"reason"`
}

func (h *Handler) streamNoticeEvents(writer http.ResponseWriter, request *http.Request) {
	authContext, ok := auth.CurrentAuth(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	controller := http.NewResponseController(writer)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil &&
		!errors.Is(err, http.ErrNotSupported) {
		httpapi.WriteError(writer, http.StatusInternalServerError, 500, "服务器内部错误")
		return
	}
	flusher, ok := writer.(http.Flusher)
	if !ok {
		httpapi.WriteError(writer, http.StatusInternalServerError, 500, "服务器不支持流式响应")
		return
	}
	connection, ok := h.noticeHub.Register(authContext.Principal.ID)
	if !ok {
		httpapi.WriteError(writer, http.StatusTooManyRequests, httpapi.CodeRateLimit, "通知连接数已达上限")
		return
	}
	defer connection.Close()

	writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-cache, no-transform")
	writer.Header().Set("X-Accel-Buffering", "no")
	writer.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(writer, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	heartbeat := h.noticeHeartbeat
	if heartbeat <= 0 {
		heartbeat = defaultNoticeStreamHeartbeat
	}
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	authorizationHeader := request.Header.Get("Authorization")
	for {
		select {
		case <-request.Context().Done():
			return
		case <-connection.Done():
			return
		default:
		}
		select {
		case <-request.Context().Done():
			return
		case <-connection.Done():
			return
		case event := <-connection.Events():
			select {
			case <-request.Context().Done():
				return
			case <-connection.Done():
				return
			default:
			}
			if err := writeNoticeStreamEvent(writer, flusher, event); err != nil {
				return
			}
		case <-ticker.C:
			select {
			case <-request.Context().Done():
				return
			case <-connection.Done():
				return
			default:
			}
			if _, err := h.authenticator.Authenticate(request.Context(), authorizationHeader); err != nil {
				_ = writeNoticeStreamClosed(writer, flusher, "auth_invalid")
				return
			}
			if _, err := io.WriteString(writer, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeNoticeStreamEvent(
	writer io.Writer,
	flusher http.Flusher,
	event NoticeStreamEvent,
) error {
	var payload any
	switch event.Kind {
	case NoticeEventKindPublished:
		payload = noticePublishedPayload{
			ID:          event.NoticeID,
			Title:       event.Title,
			Type:        event.Type,
			PublishTime: event.PublishTime,
		}
	case NoticeEventKindRevoked:
		payload = noticeRevokedPayload{ID: event.NoticeID}
	default:
		return nil
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(writer, "event: "+event.Kind+"\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(writer, "data: "+string(encoded)+"\n\n"); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func writeNoticeStreamClosed(writer io.Writer, flusher http.Flusher, reason string) error {
	encoded, err := json.Marshal(noticeStreamClosedPayload{Reason: reason})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(writer, "event: stream.closed\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(writer, "data: "+string(encoded)+"\n\n"); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}
