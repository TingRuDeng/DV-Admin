package system

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/redis/go-redis/v9"
)

const (
	ClientErrorMaxBodyBytes       = 16 * 1024
	clientErrorMaxMessageLength   = 500
	clientErrorMaxPathLength      = 256
	clientErrorMaxStackLength     = 2000
	clientErrorMaxRecentRoutes    = 10
	clientErrorMaxComponentLength = 120
	clientErrorMaxInfoLength      = 120
	clientErrorMaxUserAgentLength = 256
	ClientErrorRateLimitPerWindow = 30
	ClientErrorRateLimitWindow    = time.Minute
	clientErrorRedactionMask      = "******"
	clientErrorRateLimitKeyPrefix = "client_error:rate:"
)

var clientErrorKinds = map[string]struct{}{
	"vue_error":           {},
	"window_error":        {},
	"unhandled_rejection": {},
	"chunk_error":         {},
	"guard_error":         {},
	"app_render_error":    {},
}

var (
	clientErrorControlCharPattern = regexp.MustCompile(`[\x00-\x1f\x7f\x{2028}\x{2029}]+`)
	// RE2 不支持 lookbehind，用显式边界捕获组替代 (?<![A-Za-z0-9_-])。
	clientErrorSensitiveHeaderPattern = regexp.MustCompile(
		`(?i)(^|[^A-Za-z0-9_-])((?:Proxy-)?Authorization|Set-Cookie|Cookie)(\s*[:=]\s*)[^\r\n]+`,
	)
	clientErrorURLQuerySensitivePattern = regexp.MustCompile(
		`(?i)([?&](?:code|state|ticket|access[_-]?token|refresh[_-]?token|password|passwd|secret|sessionid|csrf[_-]?token|api[_-]?key|apikey|token)=)[^&#\s"',;<>\]\[\{\}\r\n]+`,
	)
	clientErrorBearerPattern        = regexp.MustCompile(`(?i)(\bBearer\s+)[A-Za-z0-9._~+/=-]+`)
	clientErrorSensitivePairPattern = regexp.MustCompile(
		`(?i)(^|[^A-Za-z0-9_])(["']?(?:access[_-]?token|refresh[_-]?token|api[_-]?key|csrf[_-]?token|authorization|set-cookie|cookie|password|passwd|secret|sessionid|token|ticket|apikey)["']?\s*[:=]\s*["']?)[^&\s"',;<>\]\[\{\}\r\n]+`,
	)
	clientErrorJWTPattern = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`)
)

var clientErrorRateLimitScript = `
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
if current > tonumber(ARGV[2]) then
  local ttl = redis.call('PTTL', KEYS[1])
  if ttl < 1 then
    ttl = tonumber(ARGV[1])
  end
  return ttl
end
return 0
`

type clientErrorPayload struct {
	Kind         string
	Message      string
	Path         string
	Stack        string
	RecentRoutes []string
	Component    string
	Info         string
}

type clientErrorRawField struct {
	set bool
	raw json.RawMessage
}

func (f *clientErrorRawField) UnmarshalJSON(data []byte) error {
	f.set = true
	f.raw = append([]byte(nil), data...)
	return nil
}

type clientErrorPayloadFields struct {
	Kind         clientErrorRawField `json:"kind"`
	Message      clientErrorRawField `json:"message"`
	Path         clientErrorRawField `json:"path"`
	Stack        clientErrorRawField `json:"stack"`
	RecentRoutes clientErrorRawField `json:"recentRoutes"`
	Component    clientErrorRawField `json:"component"`
	Info         clientErrorRawField `json:"info"`
}

func redactClientErrorText(value string) string {
	text := clientErrorSensitiveHeaderPattern.ReplaceAllString(value, "${1}${2}${3}"+clientErrorRedactionMask)
	text = clientErrorURLQuerySensitivePattern.ReplaceAllString(text, "${1}"+clientErrorRedactionMask)
	text = clientErrorBearerPattern.ReplaceAllString(text, "${1}"+clientErrorRedactionMask)
	text = clientErrorSensitivePairPattern.ReplaceAllString(text, "${1}${2}"+clientErrorRedactionMask)
	return clientErrorJWTPattern.ReplaceAllString(text, clientErrorRedactionMask)
}

func cleanClientErrorText(value string) string {
	cleaned := clientErrorControlCharPattern.ReplaceAllString(redactClientErrorText(value), " ")
	return strings.TrimSpace(cleaned)
}

func sanitizeClientErrorPath(value string) string {
	if index := strings.IndexAny(value, "?#"); index >= 0 {
		value = value[:index]
	}
	return cleanClientErrorText(value)
}

func decodeClientErrorString(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", false
	}
	var value string
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return "", false
	}
	return value, true
}

func decodeClientErrorPayload(writer http.ResponseWriter, request *http.Request) (clientErrorPayload, error) {
	payload := clientErrorPayload{RecentRoutes: []string{}}
	if request.Body == nil {
		return payload, validationError("请求体必须是 JSON 对象")
	}
	limited := http.MaxBytesReader(writer, request.Body, ClientErrorMaxBodyBytes)
	decoder := json.NewDecoder(limited)
	decoder.DisallowUnknownFields()
	var fields clientErrorPayloadFields
	if err := decoder.Decode(&fields); err != nil {
		return payload, validationError("请求体必须是合法 JSON 对象")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return payload, validationError("请求体必须是单个 JSON 对象")
	}

	if !fields.Kind.set {
		return payload, validationError("kind 为必填字段")
	}
	kind, ok := decodeClientErrorString(fields.Kind.raw)
	if !ok {
		return payload, validationError("kind 必须是字符串")
	}
	if _, allowed := clientErrorKinds[kind]; !allowed {
		return payload, validationError("kind 取值不合法")
	}
	payload.Kind = kind

	if !fields.Message.set {
		return payload, validationError("message 为必填字段")
	}
	rawMessage, ok := decodeClientErrorString(fields.Message.raw)
	if !ok {
		return payload, validationError("message 必须是字符串")
	}
	if utf8.RuneCountInString(rawMessage) > clientErrorMaxMessageLength {
		return payload, validationError(fmt.Sprintf("message 长度不能超过 %d 个字符", clientErrorMaxMessageLength))
	}
	message := cleanClientErrorText(rawMessage)
	if message == "" {
		return payload, validationError("message 不能为空")
	}
	payload.Message = message

	optionalString := func(field string, maxLength int) (string, error) {
		var rawField clientErrorRawField
		switch field {
		case "stack":
			rawField = fields.Stack
		case "component":
			rawField = fields.Component
		case "info":
			rawField = fields.Info
		}
		if !rawField.set {
			return "", nil
		}
		value, valid := decodeClientErrorString(rawField.raw)
		if !valid {
			return "", validationError(field + " 必须是字符串")
		}
		if maxLength > 0 && utf8.RuneCountInString(value) > maxLength {
			return "", validationError(fmt.Sprintf("%s 长度不能超过 %d 个字符", field, maxLength))
		}
		return cleanClientErrorText(value), nil
	}

	if fields.Path.set {
		pathValue, valid := decodeClientErrorString(fields.Path.raw)
		if !valid {
			return payload, validationError("path 必须是字符串")
		}
		sanitizedPath := sanitizeClientErrorPath(pathValue)
		if utf8.RuneCountInString(sanitizedPath) > clientErrorMaxPathLength {
			return payload, validationError(fmt.Sprintf("path 长度不能超过 %d 个字符", clientErrorMaxPathLength))
		}
		payload.Path = sanitizedPath
	}

	stack, err := optionalString("stack", clientErrorMaxStackLength)
	if err != nil {
		return payload, err
	}
	payload.Stack = stack

	if fields.RecentRoutes.set {
		trimmed := bytes.TrimSpace(fields.RecentRoutes.raw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			return payload, validationError("recentRoutes 必须是字符串列表")
		}
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return payload, validationError("recentRoutes 必须是字符串列表")
		}
		if len(items) > clientErrorMaxRecentRoutes {
			return payload, validationError(fmt.Sprintf("recentRoutes 数量不能超过 %d 项", clientErrorMaxRecentRoutes))
		}
		routes := make([]string, 0, len(items))
		for _, item := range items {
			value, valid := decodeClientErrorString(item)
			if !valid {
				return payload, validationError("recentRoutes 必须是字符串列表")
			}
			sanitizedRoute := sanitizeClientErrorPath(value)
			if utf8.RuneCountInString(sanitizedRoute) > clientErrorMaxPathLength {
				return payload, validationError(fmt.Sprintf("recentRoutes 每项长度不能超过 %d 个字符", clientErrorMaxPathLength))
			}
			routes = append(routes, sanitizedRoute)
		}
		payload.RecentRoutes = routes
	}

	component, err := optionalString("component", clientErrorMaxComponentLength)
	if err != nil {
		return payload, err
	}
	payload.Component = component

	info, err := optionalString("info", clientErrorMaxInfoLength)
	if err != nil {
		return payload, err
	}
	payload.Info = info

	return payload, nil
}

// ClientErrorLimiter 按用户限制前端异常上报频率，返回需等待的秒数（0 表示放行）。
type ClientErrorLimiter interface {
	Enforce(ctx context.Context, userID int32) (retryAfterSeconds int, err error)
}

type memoryClientErrorWindow struct {
	start time.Time
	count int
}

// MemoryClientErrorLimiter 用于无 Redis 场景的受控内存限流，避免单测耦合外部依赖。
type MemoryClientErrorLimiter struct {
	mu      sync.Mutex
	windows map[int32]*memoryClientErrorWindow
	now     func() time.Time
	limit   int
	window  time.Duration
}

func NewMemoryClientErrorLimiter() *MemoryClientErrorLimiter {
	return &MemoryClientErrorLimiter{
		windows: make(map[int32]*memoryClientErrorWindow),
		now:     time.Now,
		limit:   ClientErrorRateLimitPerWindow,
		window:  ClientErrorRateLimitWindow,
	}
}

func (l *MemoryClientErrorLimiter) Enforce(_ context.Context, userID int32) (int, error) {
	if l == nil {
		return 0, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.windows) > 1024 {
		for id, window := range l.windows {
			if now.Sub(window.start) >= l.window {
				delete(l.windows, id)
			}
		}
	}
	window, exists := l.windows[userID]
	if !exists || now.Sub(window.start) >= l.window {
		l.windows[userID] = &memoryClientErrorWindow{start: now, count: 1}
		return 0, nil
	}
	if window.count >= l.limit {
		retryAfter := window.start.Add(l.window).Sub(now)
		return auth.RetrySeconds(retryAfter.Milliseconds()), nil
	}
	window.count++
	return 0, nil
}

// RedisClientErrorLimiter 复用现有 Redis 客户端，通过原子 Lua 计数实现按用户固定窗口限流。
type RedisClientErrorLimiter struct {
	client *redis.Client
}

func NewRedisClientErrorLimiter(client *redis.Client) *RedisClientErrorLimiter {
	return &RedisClientErrorLimiter{client: client}
}

func (l *RedisClientErrorLimiter) Enforce(ctx context.Context, userID int32) (int, error) {
	if l == nil || l.client == nil {
		return 0, errors.New("redis client not configured")
	}
	key := fmt.Sprintf("%s%d", clientErrorRateLimitKeyPrefix, userID)
	ttlMilliseconds, err := l.client.Eval(
		ctx,
		clientErrorRateLimitScript,
		[]string{key},
		int64(ClientErrorRateLimitWindow/time.Millisecond),
		ClientErrorRateLimitPerWindow,
	).Int64()
	if err != nil {
		return 0, err
	}
	if ttlMilliseconds <= 0 {
		return 0, nil
	}
	return auth.RetrySeconds(ttlMilliseconds), nil
}

func (h *Handler) clientErrorMiddlewares() []func(http.Handler) http.Handler {
	middlewares := []func(http.Handler) http.Handler{
		auth.RequireAuth(h.authenticator),
	}
	if h.auditMiddleware != nil {
		middlewares = append(middlewares, h.auditMiddleware)
	}
	return middlewares
}

func (h *Handler) registerClientErrorRoutes(routes *httpapi.RouteRegistry) {
	routes.Post("/api/v1/system/client-errors/", "reportClientError", "", true, "", h.reportClientError, h.clientErrorMiddlewares()...)
	routes.Post("/api/v1/system/client-errors", "reportClientErrorNoSlash", "", true, "", h.reportClientError, h.clientErrorMiddlewares()...)
}

func (h *Handler) reportClientError(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	requestID := audit.RequestID(request.Context())
	if requestID == "" {
		requestID = strings.TrimSpace(request.Header.Get("X-Request-ID"))
	}
	logger := h.clientErrorLogger
	if logger == nil {
		logger = slog.Default()
	}
	if h.clientErrorLimiter == nil {
		logger.Error(
			"client error rate limiter unavailable",
			"logger", "client_error",
			"requestId", requestID,
			"userId", principal.ID,
			"error", "limiter not configured",
		)
		writeAPIError(writer, serviceUnavailableError("诊断限流存储暂不可用，请稍后重试"))
		return
	}
	retryAfter, limitErr := h.clientErrorLimiter.Enforce(request.Context(), principal.ID)
	if limitErr != nil {
		logger.Error(
			"client error rate limiter unavailable",
			"logger", "client_error",
			"requestId", requestID,
			"userId", principal.ID,
			"error", limitErr,
		)
		writeAPIError(writer, serviceUnavailableError("诊断限流存储暂不可用，请稍后重试"))
		return
	}
	if retryAfter > 0 {
		writeAPIError(writer, &httpapi.APIError{
			StatusCode: http.StatusTooManyRequests,
			Code:       httpapi.CodeRateLimit,
			Message:    "请求过于频繁，请稍后重试",
			RetryAfter: retryAfter,
		})
		return
	}
	payload, err := decodeClientErrorPayload(writer, request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	userAgent := cleanClientErrorText(request.Header.Get("User-Agent"))
	if utf8.RuneCountInString(userAgent) > clientErrorMaxUserAgentLength {
		userAgent = truncateClientErrorRunes(userAgent, clientErrorMaxUserAgentLength)
	}
	logger.Warn(
		"CLIENT_ERROR",
		"logger", "client_error",
		"requestId", requestID,
		"userId", principal.ID,
		"username", principal.Username,
		"kind", payload.Kind,
		"message", payload.Message,
		"path", payload.Path,
		"stack", payload.Stack,
		"recentRoutes", payload.RecentRoutes,
		"component", payload.Component,
		"info", payload.Info,
		"userAgent", userAgent,
	)
	httpapi.WriteJSON(writer, http.StatusAccepted, httpapi.Envelope{
		Code:    httpapi.CodeSuccess,
		Message: "success",
		Data:    map[string]bool{"accepted": true},
	})
}

func truncateClientErrorRunes(value string, maxLength int) string {
	if utf8.RuneCountInString(value) <= maxLength {
		return value
	}
	runes := []rune(value)
	return string(runes[:maxLength])
}
