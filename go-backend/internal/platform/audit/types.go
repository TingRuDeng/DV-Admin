package audit

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	MaxRequestBodyBytes        = 64 * 1024
	MaxFailedResponseBodyBytes = 16 * 1024
	MaxRequestContextBytes     = 64 * 1024
	MaxRequestIDLength         = 64
	MaxObjectTypeLength        = 100
	MaxObjectIDLength          = 255
	MaxContextDepth            = 10
)

// Entry 是审计中间件交给 Sink 的结构化操作日志。
type Entry struct {
	UserID         *int32
	Username       string
	Name           string
	Operation      string
	Method         string
	Path           string
	RequestID      string
	ObjectType     string
	ObjectID       string
	QueryParams    string
	RequestContext map[string]any
	RequestBody    string
	ResponseStatus int
	ResponseBody   string
	IP             string
	Browser        string
	OS             string
	ExecutionTime  int
	Status         int
	ErrorMsg       string
}

// Sink 持久化审计日志；实现方失败不得影响业务响应。
type Sink interface {
	Write(ctx context.Context, entry Entry) error
}

// Options 配置审计中间件的日志输出与受信代理边界。
type Options struct {
	Logger          *slog.Logger
	TrustedProxyIPs string
}

type auditStateKey struct{}

type requestIDContextKey struct{}

func withRequestID(r *http.Request, requestID string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), requestIDContextKey{}, requestID))
}

// RequestID 返回审计中间件为当前请求解析的链路标识。
func RequestID(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey{}).(string)
	return requestID
}

type auditState struct {
	mu            sync.Mutex
	objectType    string
	objectID      string
	operation     string
	changedFields []string
	extra         map[string]any
}

type objectOption func(*objectUpdate)

type objectUpdate struct {
	changedFields []string
	extra         map[string]any
	operation     string
	operationSet  bool
}

// WithOperation 为显式登记的业务对象设置稳定的操作描述。
func WithOperation(operation string) objectOption {
	return func(update *objectUpdate) {
		update.operation = operation
		update.operationSet = true
	}
}

func normalizeOperation(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= 100 {
		return trimmed
	}
	trimmed = trimmed[:100]
	for len(trimmed) > 0 && !utf8.ValidString(trimmed) {
		trimmed = trimmed[:len(trimmed)-1]
	}
	return trimmed
}

// WithChangedFields 为显式登记的业务对象补充变更字段。
func WithChangedFields(fields ...string) objectOption {
	return func(update *objectUpdate) {
		update.changedFields = append(update.changedFields, fields...)
	}
}

// WithContext 为显式登记的业务对象补充结构化上下文。
func WithContext(values map[string]any) objectOption {
	return func(update *objectUpdate) {
		if update.extra == nil {
			update.extra = make(map[string]any)
		}
		for key, value := range values {
			update.extra[key] = value
		}
	}
}

func stateFromRequest(r *http.Request) *auditState {
	if r == nil {
		return nil
	}
	state, _ := r.Context().Value(auditStateKey{}).(*auditState)
	return state
}

func withAuditState(r *http.Request) (*http.Request, *auditState) {
	state := &auditState{extra: make(map[string]any)}
	return r.WithContext(context.WithValue(r.Context(), auditStateKey{}, state)), state
}

// SetObject 显式登记当前写请求的业务对象类型、对象 ID 与可选上下文。
func SetObject(r *http.Request, objectType string, objectID any, options ...objectOption) {
	state := stateFromRequest(r)
	if state == nil {
		return
	}
	update := &objectUpdate{}
	for _, option := range options {
		if option != nil {
			option(update)
		}
	}
	normalizedType := strings.TrimSpace(objectType)
	if len(normalizedType) > MaxObjectTypeLength {
		normalizedType = normalizedType[:MaxObjectTypeLength]
	}
	normalizedID := ""
	if objectID != nil {
		normalizedID = strings.TrimSpace(fmt.Sprint(objectID))
		if len(normalizedID) > MaxObjectIDLength {
			normalizedID = normalizedID[:MaxObjectIDLength]
		}
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if normalizedType != "" {
		state.objectType = normalizedType
		state.objectID = normalizedID
	}
	if len(update.changedFields) > 0 {
		state.changedFields = GetChangedFields(update.changedFields)
	} else if len(state.changedFields) == 0 && update.changedFields != nil {
		state.changedFields = []string{}
	}
	for key, value := range update.extra {
		state.mergeExtraLocked(key, value)
	}
	if update.operationSet {
		state.operation = normalizeOperation(update.operation)
	}
}

// SetOperation 登记当前写请求的稳定操作描述。
func SetOperation(r *http.Request, operation string) {
	state := stateFromRequest(r)
	if state == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	state.operation = normalizeOperation(operation)
}

// SetAuditObject 是 SetObject 的兼容别名。
func SetAuditObject(r *http.Request, objectType string, objectID any, options ...objectOption) {
	SetObject(r, objectType, objectID, options...)
}

// SetChangedFields 更新当前请求的变更字段列表。
func SetChangedFields(r *http.Request, fields ...string) {
	state := stateFromRequest(r)
	if state == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	state.changedFields = GetChangedFields(fields)
}

// SetContext 合并当前请求的附加结构化审计上下文。
func SetContext(r *http.Request, values map[string]any) {
	state := stateFromRequest(r)
	if state == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	for key, value := range values {
		state.mergeExtraLocked(key, value)
	}
}

// SetAuditContext 是 SetContext 的兼容别名。
func SetAuditContext(r *http.Request, values map[string]any) {
	SetContext(r, values)
}

func (s *auditState) mergeExtraLocked(key string, value any) {
	normalizedKey := toCamel(strings.TrimSpace(key))
	if normalizedKey == "" || isReservedContextKey(normalizedKey) {
		return
	}
	if s.extra == nil {
		s.extra = make(map[string]any)
	}
	s.extra[normalizedKey] = MaskSensitiveData(value)
}

func (s *auditState) snapshot() (
	objectType, objectID, operation string,
	changedFields []string,
	extra map[string]any,
) {
	if s == nil {
		return "", "", "", []string{}, map[string]any{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	extraCopy := make(map[string]any, len(s.extra))
	for key, value := range s.extra {
		extraCopy[key] = value
	}
	changedCopy := append([]string{}, s.changedFields...)
	return s.objectType, s.objectID, s.operation, changedCopy, extraCopy
}
