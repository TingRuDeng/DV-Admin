package audit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
)

const maxFailedResponseCaptureBytes = 256 * 1024

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*$`)

var persistedMethods = map[string]struct{}{
	http.MethodPost:   {},
	http.MethodPut:    {},
	http.MethodPatch:  {},
	http.MethodDelete: {},
}

func isPersistedMethod(method string) bool {
	_, ok := persistedMethods[strings.ToUpper(method)]
	return ok
}

func normalizeRequestID(value string) string {
	candidate := strings.TrimSpace(value)
	if len(candidate) > MaxRequestIDLength {
		candidate = candidate[:MaxRequestIDLength]
	}
	if candidate == "" || !requestIDPattern.MatchString(candidate) {
		return ""
	}
	return candidate
}

func generateRequestID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(buffer)
}

type auditResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        []byte
	limit       int
}

func newAuditResponseWriter(writer http.ResponseWriter, limit int) *auditResponseWriter {
	return &auditResponseWriter{ResponseWriter: writer, status: http.StatusOK, limit: limit}
}

func (w *auditResponseWriter) WriteHeader(statusCode int) {
	if !w.wroteHeader {
		w.status = statusCode
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *auditResponseWriter) Write(payload []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if len(w.body) < w.limit {
		remaining := w.limit - len(w.body)
		if len(payload) <= remaining {
			w.body = append(w.body, payload...)
		} else {
			w.body = append(w.body, payload[:remaining]...)
		}
	}
	return w.ResponseWriter.Write(payload)
}

func (w *auditResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Middleware 记录写请求到 Sink；落库失败仅输出日志且不影响业务响应。
func Middleware(sink Sink, options Options) func(http.Handler) http.Handler {
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requestID := normalizeRequestID(request.Header.Get("X-Request-ID"))
			if requestID == "" {
				requestID = generateRequestID()
			}
			writer.Header().Set("X-Request-ID", requestID)
			request = withRequestID(request, requestID)
			if isClientErrorReportPath(request.URL.Path) {
				next.ServeHTTP(writer, request)
				return
			}
			if !isPersistedMethod(request.Method) {
				next.ServeHTTP(writer, request)
				return
			}
			request, state := withAuditState(request)
			startedAt := time.Now()
			capture := captureRequest(request)
			auditedWriter := newAuditResponseWriter(writer, maxFailedResponseCaptureBytes)
			next.ServeHTTP(auditedWriter, request)
			entry := buildEntry(
				request,
				capture,
				state,
				requestID,
				auditedWriter.status,
				auditedWriter.body,
				int(time.Since(startedAt).Milliseconds()),
				options.TrustedProxyIPs,
			)
			persistEntry(logger, sink, request, entry)
		})
	}
}

const clientErrorReportPath = "/api/v1/system/client-errors"

func isClientErrorReportPath(path string) bool {
	return strings.TrimRight(path, "/") == clientErrorReportPath
}

func buildEntry(
	request *http.Request,
	capture requestCapture,
	state *auditState,
	requestID string,
	statusCode int,
	responseRaw []byte,
	executionTime int,
	trustedProxyIPs string,
) Entry {
	objectType, objectID, operation, _, _ := state.snapshot()
	requestContext := buildRequestContext(request, capture, state)
	requestBody := capture.requestBody
	if len(requestBody) > MaxRequestBodyBytes {
		requestBody = truncateStringBytes(requestBody, MaxRequestBodyBytes)
	}
	responseBody := ""
	errorMsg := ""
	if statusCode >= 400 {
		responseBody, errorMsg = summarizeFailedResponse(responseRaw, statusCode)
	}
	queryParams := SerializeQueryParams(request.URL.Query())
	if len(queryParams) > 4096 {
		queryParams = truncateStringBytes(queryParams, 4096)
	}
	userAgent := request.Header.Get("User-Agent")
	browser, operatingSystem := parseUserAgent(userAgent)
	clientIP := auth.TrustedClientIP(request.RemoteAddr, request.Header.Get("X-Forwarded-For"), trustedProxyIPs)
	entry := Entry{
		Username:       "",
		Name:           "",
		Operation:      normalizeOperation(operation),
		Method:         request.Method,
		Path:           truncateStringBytes(request.URL.Path, 500),
		RequestID:      requestID,
		ObjectType:     truncateStringBytes(objectType, MaxObjectTypeLength),
		ObjectID:       truncateStringBytes(objectID, MaxObjectIDLength),
		QueryParams:    queryParams,
		RequestContext: requestContext,
		RequestBody:    requestBody,
		ResponseStatus: statusCode,
		ResponseBody:   responseBody,
		IP:             truncateStringBytes(clientIP, 50),
		Browser:        truncateStringBytes(browser, 100),
		OS:             truncateStringBytes(operatingSystem, 100),
		ExecutionTime:  executionTime,
		Status:         1,
		ErrorMsg:       errorMsg,
	}
	if statusCode >= 400 {
		entry.Status = 0
	}
	if entry.Operation == "" {
		entry.Operation = normalizeOperation(request.Method + " " + request.URL.Path)
	}
	if principal, ok := auth.CurrentPrincipal(request.Context()); ok && principal.ID > 0 {
		userID := principal.ID
		entry.UserID = &userID
		entry.Username = principal.Username
		entry.Name = principal.Name
	}
	return entry
}

func persistEntry(logger *slog.Logger, sink Sink, request *http.Request, entry Entry) {
	if sink == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Error("操作日志落库失败", "request_id", entry.RequestID, "error", recovered)
		}
	}()
	if err := sink.Write(request.Context(), entry); err != nil {
		logger.Error("操作日志落库失败", "request_id", entry.RequestID, "error", err)
	}
}

func summarizeFailedResponse(raw []byte, statusCode int) (string, string) {
	fallback := "HTTP " + httpStatusText(statusCode)
	if len(raw) == 0 {
		return "", "HTTP " + itoa(statusCode)
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", "HTTP " + itoa(statusCode)
	}
	masked := MaskSensitiveData(parsed)
	encoded, err := encodeCompactJSON(masked)
	if err != nil {
		return "", fallback
	}
	if len(encoded) > MaxFailedResponseBodyBytes {
		encoded = truncateStringBytes(encoded, MaxFailedResponseBodyBytes)
	}
	summary := summarizeErrorValue(masked, statusCode)
	return encoded, summary
}

func summarizeErrorValue(masked any, statusCode int) string {
	if payload, ok := masked.(map[string]any); ok {
		for _, key := range []string{"message", "msg", "errors", "detail", "error"} {
			value, exists := payload[key]
			if !exists || isEmptySummaryValue(value) {
				continue
			}
			switch typed := value.(type) {
			case map[string]any, []any:
				if encoded, err := encodeCompactJSON(typed); err == nil {
					return truncateStringBytes(encoded, 1000)
				}
			default:
				return truncateStringBytes(strings.TrimSpace(toString(typed)), 1000)
			}
		}
	}
	return "HTTP " + itoa(statusCode)
}

func isEmptySummaryValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case map[string]any:
		return len(typed) == 0
	case []any:
		return len(typed) == 0
	default:
		return false
	}
}

func toString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		return typed.String()
	default:
		if encoded, err := encodeCompactJSON(typed); err == nil {
			return encoded
		}
		return ""
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		index--
		digits[index] = '-'
	}
	return string(digits[index:])
}

func httpStatusText(statusCode int) string {
	text := http.StatusText(statusCode)
	if text == "" {
		return itoa(statusCode)
	}
	return text
}

func parseUserAgent(userAgent string) (string, string) {
	if userAgent == "" {
		return "Unknown", "Unknown"
	}
	lowered := strings.ToLower(userAgent)
	browser := "Unknown"
	switch {
	case strings.Contains(lowered, "edg/"):
		browser = "Edge"
	case strings.Contains(lowered, "chrome/"):
		browser = "Chrome"
	case strings.Contains(lowered, "firefox/"):
		browser = "Firefox"
	case strings.Contains(lowered, "safari/") && !strings.Contains(lowered, "chrome/"):
		browser = "Safari"
	case strings.Contains(lowered, "opera/") || strings.Contains(lowered, "opr/"):
		browser = "Opera"
	case strings.Contains(lowered, "msie") || strings.Contains(lowered, "trident/"):
		browser = "IE"
	}
	operatingSystem := "Unknown"
	switch {
	case strings.Contains(lowered, "windows"):
		operatingSystem = "Windows"
	case strings.Contains(lowered, "mac"):
		operatingSystem = "MacOS"
	case strings.Contains(lowered, "linux"):
		operatingSystem = "Linux"
	case strings.Contains(lowered, "android"):
		operatingSystem = "Android"
	case strings.Contains(lowered, "iphone") || strings.Contains(lowered, "ipad"):
		operatingSystem = "iOS"
	}
	return browser, operatingSystem
}
