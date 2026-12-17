package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
)

type requestCapture struct {
	rawBody      []byte
	body         any
	fileMeta     []any
	requestBody  string
	bodyHash     string
	bodyCapture  map[string]any
	headers      map[string]any
	truncated    bool
	capturedBody bool
}

type combinedReadCloser struct {
	io.Reader
	closer io.Closer
}

func (c *combinedReadCloser) Close() error {
	if c.closer != nil {
		return c.closer.Close()
	}
	return nil
}

func captureRequest(r *http.Request) requestCapture {
	capture := requestCapture{
		body:     map[string]any{},
		fileMeta: []any{},
		headers:  selectedRequestHeaders(r),
	}
	// OIDC 路由的请求体包含一次性 state/授权码/flowSecret，与 FastAPI 排除列表一致地整段跳过采集。
	if r != nil && r.URL != nil && strings.HasPrefix(r.URL.Path, "/api/v1/oauth/oidc") {
		capture.bodyCapture = map[string]any{
			"status": "skipped",
			"reason": "excluded-path",
		}
		return capture
	}
	length, skipInfo, canRead := contentLengthForCapture(r)
	if skipInfo != nil {
		capture.bodyCapture = skipInfo
		capture.truncated = true
		return capture
	}
	if !canRead || length == 0 {
		return capture
	}
	if r.Body == nil {
		return capture
	}
	limited := io.LimitReader(r.Body, MaxRequestBodyBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		restoreBody(r, raw)
		capture.bodyCapture = map[string]any{
			"status":   "unavailable",
			"reason":   "read-error",
			"maxBytes": MaxRequestBodyBytes,
		}
		capture.truncated = true
		return capture
	}
	if len(raw) > MaxRequestBodyBytes {
		restoreBody(r, raw)
		capture.bodyCapture = map[string]any{
			"status":        "skipped",
			"reason":        "content-length-exceeds-limit",
			"contentLength": len(raw),
			"maxBytes":      MaxRequestBodyBytes,
		}
		capture.truncated = true
		return capture
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if len(raw) == 0 {
		return capture
	}
	capture.rawBody = raw
	capture.capturedBody = true
	sum := sha256.Sum256(raw)
	capture.bodyHash = hex.EncodeToString(sum[:])
	parseCapturedBody(r, raw, &capture)
	return capture
}

func restoreBody(r *http.Request, consumed []byte) {
	if r == nil {
		return
	}
	previous := r.Body
	if previous == nil {
		r.Body = io.NopCloser(bytes.NewReader(consumed))
		return
	}
	r.Body = &combinedReadCloser{
		Reader: io.MultiReader(bytes.NewReader(consumed), previous),
		closer: previous,
	}
}

func contentLengthForCapture(r *http.Request) (int64, map[string]any, bool) {
	headerValues, hasHeader := r.Header["Content-Length"]
	if !hasHeader {
		values := r.Header.Values("Content-Length")
		if len(values) > 0 {
			hasHeader = true
			headerValues = values
		}
	}
	if hasHeader {
		if len(headerValues) == 0 {
			return 0, skippedCapture("content-length-invalid", 0), false
		}
		parsed, err := strconv.ParseInt(strings.TrimSpace(headerValues[0]), 10, 64)
		if err != nil || parsed < 0 {
			return 0, skippedCapture("content-length-invalid", 0), false
		}
		if parsed > MaxRequestBodyBytes {
			return 0, skippedCapture("content-length-exceeds-limit", parsed), false
		}
		return parsed, nil, true
	}
	if r.ContentLength < 0 {
		return 0, skippedCapture("content-length-missing", 0), false
	}
	if r.ContentLength > MaxRequestBodyBytes {
		return 0, skippedCapture("content-length-exceeds-limit", r.ContentLength), false
	}
	return r.ContentLength, nil, true
}

func skippedCapture(reason string, contentLength int64) map[string]any {
	info := map[string]any{
		"status":   "skipped",
		"reason":   reason,
		"maxBytes": MaxRequestBodyBytes,
	}
	if contentLength > 0 || reason == "content-length-exceeds-limit" {
		info["contentLength"] = contentLength
	}
	return info
}

func parseCapturedBody(r *http.Request, raw []byte, capture *requestCapture) {
	contentType := r.Header.Get("Content-Type")
	lowered := strings.ToLower(contentType)
	switch {
	case strings.Contains(lowered, "application/json"):
		var parsed any
		if err := json.Unmarshal(raw, &parsed); err != nil {
			capture.body = map[string]any{"_invalid": true}
			return
		}
		masked := MaskSensitiveData(parsed)
		capture.body = masked
		if encoded, err := encodeCompactJSON(masked); err == nil {
			if len(encoded) > MaxRequestBodyBytes {
				capture.requestBody = truncateStringBytes(encoded, MaxRequestBodyBytes)
				capture.truncated = true
			} else {
				capture.requestBody = encoded
			}
		}
	case strings.Contains(lowered, "multipart/form-data"):
		parseMultipartBody(raw, contentType, capture)
	case strings.Contains(lowered, "application/x-www-form-urlencoded"):
		values, err := url.ParseQuery(string(raw))
		if err == nil {
			capture.body = queryValues(values)
		} else {
			capture.body = map[string]any{"_invalid": true}
		}
	default:
		capture.body = map[string]any{}
	}
}

func parseMultipartBody(raw []byte, contentType string, capture *requestCapture) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || params["boundary"] == "" {
		capture.body = map[string]any{"_invalid": true}
		return
	}
	reader := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
	formValues := url.Values{}
	fileMeta := make([]any, 0)
	for {
		part, nextErr := reader.NextPart()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			capture.body = map[string]any{"_invalid": true}
			return
		}
		data, readErr := io.ReadAll(part)
		_ = part.Close()
		if readErr != nil {
			capture.body = map[string]any{"_invalid": true}
			return
		}
		fieldName := part.FormName()
		fileName := part.FileName()
		if fileName != "" {
			sum := sha256.Sum256(data)
			partContentType := strings.TrimSpace(part.Header.Get("Content-Type"))
			if partContentType == "" {
				partContentType = "application/octet-stream"
			}
			fileMeta = append(fileMeta, map[string]any{
				"fieldName":   fieldName,
				"fileName":    fileName,
				"contentType": partContentType,
				"size":        len(data),
				"sha256":      hex.EncodeToString(sum[:]),
			})
			continue
		}
		if fieldName == "" {
			continue
		}
		value := string(data)
		if !utf8.Valid(data) {
			value = "[BINARY DATA]"
		}
		formValues[fieldName] = append(formValues[fieldName], value)
	}
	capture.body = queryValues(formValues)
	capture.fileMeta = fileMeta
}

func selectedRequestHeaders(r *http.Request) map[string]any {
	result := make(map[string]any)
	for inputName, outputName := range selectedHeaders {
		value := r.Header.Get(inputName)
		if value == "" {
			continue
		}
		result[outputName] = sanitizeSelectedHeader(outputName, value)
	}
	return result
}

func pathParameters(r *http.Request) map[string]any {
	result := make(map[string]any)
	routeContext := chi.RouteContext(r.Context())
	if routeContext == nil {
		return result
	}
	for index, key := range routeContext.URLParams.Keys {
		if index >= len(routeContext.URLParams.Values) {
			break
		}
		result[toCamel(key)] = routeContext.URLParams.Values[index]
	}
	masked := MaskSensitiveData(result)
	if typed, ok := masked.(map[string]any); ok {
		return typed
	}
	return map[string]any{}
}

func buildRequestContext(
	r *http.Request,
	capture requestCapture,
	state *auditState,
) map[string]any {
	objectType, objectID, _, changedFields, extra := state.snapshot()
	fileMeta := capture.fileMeta
	if fileMeta == nil {
		fileMeta = []any{}
	}
	if changedFields == nil {
		changedFields = []string{}
	}
	context := map[string]any{
		"pathParams":      pathParameters(r),
		"query":           queryValues(r.URL.Query()),
		"body":            capture.body,
		"selectedHeaders": capture.headers,
		"fileMeta":        fileMeta,
		"changedFields":   changedFields,
		"bodyHash":        capture.bodyHash,
	}
	if capture.bodyCapture != nil {
		context["bodyCapture"] = capture.bodyCapture
	}
	if capture.truncated {
		context["truncated"] = true
	}
	if objectType != "" {
		context["objectType"] = objectType
		context["objectId"] = objectID
	}
	for key, value := range extra {
		if isReservedContextKey(key) {
			continue
		}
		context[key] = value
	}
	return LimitRequestContext(context)
}

// BuildRequestContext 采集当前请求的脱敏结构化上下文，供中间件与测试复用。
func BuildRequestContext(r *http.Request) map[string]any {
	state := stateFromRequest(r)
	if state == nil {
		state = &auditState{}
	}
	capture := captureRequest(r)
	return buildRequestContext(r, capture, state)
}

func truncateStringBytes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(value) <= limit {
		return value
	}
	suffix := "...[TRUNCATED]"
	if limit <= len(suffix) {
		return suffix[:limit]
	}
	cut := limit - len(suffix)
	for cut > 0 && !utf8.ValidString(value[:cut]) {
		cut--
	}
	return value[:cut] + suffix
}
