package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/go-chi/chi/v5"
)

type recordingSink struct {
	mu      sync.Mutex
	entries []Entry
	err     error
}

func (s *recordingSink) Write(_ context.Context, entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return s.err
}

func (s *recordingSink) snapshot() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.entries...)
}

func TestMaskSensitiveDataAndQuerySerialization(t *testing.T) {
	masked := MaskSensitiveData(map[string]any{
		"name":      "Alice",
		"password":  "must-not-leak",
		"state":     "state-secret",
		"statement": "statement-visible",
		"nested": map[string]any{
			"accessToken": "token-value",
			"Api_Key":     "key-value",
			"items":       []any{map[string]any{"secret": "hidden"}},
		},
	})
	encoded, err := encodeCompactJSON(masked)
	if err != nil {
		t.Fatalf("encodeCompactJSON() error = %v", err)
	}
	for _, secret := range []string{"must-not-leak", "state-secret", "token-value", "key-value", "hidden"} {
		if strings.Contains(encoded, secret) {
			t.Fatalf("masked data leaks %q: %s", secret, encoded)
		}
	}
	if !strings.Contains(encoded, "Alice") || !strings.Contains(encoded, "******") ||
		!strings.Contains(encoded, "statement-visible") {
		t.Fatalf("unexpected masked data: %s", encoded)
	}

	serialized := SerializeQueryParams(url.Values{
		"token":     {"secret"},
		"state":     {"state-query-secret"},
		"statement": {"statement-query-visible"},
		"search":    {"one", "two"},
		"empty":     {""},
	})
	var parsed map[string]any
	if err := json.Unmarshal([]byte(serialized), &parsed); err != nil {
		t.Fatalf("unmarshal query params: %v", err)
	}
	if parsed["token"] != "******" || parsed["state"] != "******" ||
		parsed["statement"] != "statement-query-visible" || parsed["empty"] != "" {
		t.Fatalf("unexpected query masking: %#v", parsed)
	}
	search, ok := parsed["search"].([]any)
	if !ok || len(search) != 2 || search[0] != "one" || search[1] != "two" {
		t.Fatalf("unexpected duplicate query values: %#v", parsed["search"])
	}
}

func TestOIDCExcludedPathSkipsBodyCaptureWithoutBreakingHandler(t *testing.T) {
	sink := &recordingSink{}
	middleware := Middleware(sink, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	seenBody := ""
	router := chi.NewRouter()
	router.With(middleware).Post("/api/v1/oauth/oidc/login/", func(writer http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("handler read body: %v", err)
		}
		seenBody = string(raw)
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte(`{"code":20000}`))
	})
	body := `{"authorizationCode":"one-time-code","state":"sensitive-state","flowSecret":"flow-secret"}`
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || seenBody != body {
		t.Fatalf("handler response=%d body=%q", response.Code, seenBody)
	}
	entries := sink.snapshot()
	if len(entries) != 1 {
		t.Fatalf("persisted entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.RequestBody != "" {
		t.Fatalf("excluded OIDC path must not persist request body: %q", entry.RequestBody)
	}
	bodyValue, ok := entry.RequestContext["body"].(map[string]any)
	if !ok || len(bodyValue) != 0 {
		t.Fatalf("excluded OIDC path body context should be empty: %#v", entry.RequestContext["body"])
	}
	if entry.RequestContext["bodyHash"] != "" {
		t.Fatalf("excluded OIDC path bodyHash should be empty: %#v", entry.RequestContext["bodyHash"])
	}
	bodyCapture, ok := entry.RequestContext["bodyCapture"].(map[string]any)
	if !ok || bodyCapture["status"] != "skipped" || bodyCapture["reason"] != "excluded-path" {
		t.Fatalf("unexpected bodyCapture: %#v", entry.RequestContext["bodyCapture"])
	}
	encoded, _ := json.Marshal(entry)
	for _, secret := range []string{"one-time-code", "sensitive-state", "flow-secret"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("entry leaks %q: %s", secret, encoded)
		}
	}
}

func TestSelectedHeaderSanitizationAndRequestID(t *testing.T) {
	referer := "https://host.example/path?token=referer-secret&next=/home&code=oauth-secret#state=state-secret"
	masked := sanitizeSelectedHeader("referer", referer)
	if masked != "https://host.example/path?token=******&next=******&code=******#state=******" {
		t.Fatalf("masked referer = %q", masked)
	}
	if strings.Contains(masked, "secret") {
		t.Fatalf("referer leaked secret: %s", masked)
	}
	if got := sanitizeSelectedHeader("x-forwarded-for", "10.0.0.1, token=forwarded-secret"); got != "10.0.0.1, ******" {
		t.Fatalf("masked forwarded-for = %q", got)
	}
	if normalizeRequestID("  abc.123:xyz_-  ") != "abc.123:xyz_-" {
		t.Fatal("valid request id should be trimmed and kept")
	}
	if normalizeRequestID("bad id with spaces") != "" {
		t.Fatal("invalid request id should be rejected")
	}
	if value := normalizeRequestID(strings.Repeat("a", 100)); len(value) != MaxRequestIDLength {
		t.Fatalf("request id should be truncated to %d, got %d", MaxRequestIDLength, len(value))
	}
}

func TestMiddlewareOnlyPersistsWritesAndCapturesFailure(t *testing.T) {
	sink := &recordingSink{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	middleware := Middleware(sink, Options{Logger: logger, TrustedProxyIPs: "127.0.0.1/32"})
	router := chi.NewRouter()
	router.With(middleware).Get("/api/v1/items", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})
	router.With(middleware).Post("/api/v1/items/{token}", func(writer http.ResponseWriter, request *http.Request) {
		SetObject(
			request,
			"system.users",
			9,
			WithChangedFields("name", "target_user_id"),
			WithContext(map[string]any{"batchCount": 2, "spoofed": map[string]any{"token": "ctx-secret"}}),
			WithOperation("更新用户"),
		)
		_, _ = io.ReadAll(request.Body)
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`{"code":403,"message":"缺少权限","token":"response-secret"}`))
	})
	router.With(middleware).Post("/api/v1/multipart", func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.ReadAll(request.Body)
		writer.WriteHeader(http.StatusCreated)
	})

	// GET 不落库
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/items", nil))
	if len(sink.snapshot()) != 0 {
		t.Fatal("GET request must not be persisted")
	}

	// 写请求记录认证主体、对象、脱敏请求体/响应体与路径参数
	body := `{"name":"Alice","password":"body-secret","nested":{"accessToken":"body-token"}}`
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/items/path-token?token=query-secret&search=one&search=two",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer header-secret")
	request.Header.Set("X-Request-ID", "req-1")
	request.Header.Set("Referer", "https://host.example/p?token=ref-secret")
	request = request.WithContext(auth.WithAuthContext(request.Context(), auth.AuthContext{
		Principal: auth.Principal{ID: 7, Username: "admin", Name: "管理员", IsActive: 1},
	}))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d", response.Code)
	}
	if response.Header().Get("X-Request-ID") != "req-1" {
		t.Fatalf("X-Request-ID = %q", response.Header().Get("X-Request-ID"))
	}
	entries := sink.snapshot()
	if len(entries) != 1 {
		t.Fatalf("persisted entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.UserID == nil || *entry.UserID != 7 || entry.Username != "admin" ||
		entry.ObjectType != "system.users" || entry.ObjectID != "9" ||
		entry.RequestID != "req-1" || entry.Status != 0 || entry.ResponseStatus != 403 ||
		entry.Operation != "更新用户" {
		t.Fatalf("unexpected entry identity: %#v", entry)
	}
	encodedEntry, _ := json.Marshal(entry)
	for _, secret := range []string{"body-secret", "body-token", "query-secret", "header-secret", "response-secret", "ref-secret", "ctx-secret"} {
		if strings.Contains(string(encodedEntry), secret) {
			t.Fatalf("entry leaks %q: %s", secret, encodedEntry)
		}
	}
	if !strings.Contains(entry.RequestBody, "******") || !strings.Contains(entry.ResponseBody, "******") {
		t.Fatalf("body not masked: request=%s response=%s", entry.RequestBody, entry.ResponseBody)
	}
	if entry.ErrorMsg != "缺少权限" {
		t.Fatalf("errorMsg = %q", entry.ErrorMsg)
	}
	if entry.RequestContext["pathParams"].(map[string]any)["token"] != "******" {
		t.Fatalf("path params not masked: %#v", entry.RequestContext["pathParams"])
	}
	changed := entry.RequestContext["changedFields"].([]string)
	if len(changed) != 2 || changed[0] != "name" || changed[1] != "targetUserId" {
		t.Fatalf("changedFields = %#v", changed)
	}
	if entry.RequestContext["batchCount"] != 2 || len(entry.RequestContext["bodyHash"].(string)) != 64 {
		t.Fatalf("unexpected context metadata: %#v", entry.RequestContext)
	}
	headers := entry.RequestContext["selectedHeaders"].(map[string]any)
	if _, exists := headers["authorization"]; exists {
		t.Fatalf("authorization header must be excluded: %#v", headers)
	}
	if headers["referer"] != "https://host.example/p?token=******" {
		t.Fatalf("referer not sanitized: %#v", headers)
	}

	// multipart 文件只保留元数据
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	_ = writer.WriteField("name", "upload")
	fileWriter, err := writer.CreateFormFile("file", "credentials.txt")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	_, _ = fileWriter.Write([]byte("private-file-content"))
	_ = writer.Close()
	multipartRequest := httptest.NewRequest(http.MethodPost, "/api/v1/multipart", &buffer)
	multipartRequest.Header.Set("Content-Type", writer.FormDataContentType())
	multipartResponse := httptest.NewRecorder()
	router.ServeHTTP(multipartResponse, multipartRequest)
	entries = sink.snapshot()
	if len(entries) != 2 {
		t.Fatalf("entries after multipart = %d", len(entries))
	}
	fileMeta, ok := entries[1].RequestContext["fileMeta"].([]any)
	if !ok || len(fileMeta) != 1 {
		t.Fatalf("fileMeta = %#v", entries[1].RequestContext["fileMeta"])
	}
	meta := fileMeta[0].(map[string]any)
	if meta["fieldName"] != "file" || meta["fileName"] != "credentials.txt" || meta["size"] != len("private-file-content") {
		t.Fatalf("unexpected file metadata: %#v", meta)
	}
	if entries[1].Operation != "POST /api/v1/multipart" {
		t.Fatalf("fallback operation = %q", entries[1].Operation)
	}
	serializedEntry, _ := json.Marshal(entries[1])
	if strings.Contains(string(serializedEntry), "private-file-content") {
		t.Fatal("multipart entry must not contain file content")
	}
}

func TestOperationRegistrationPrecedenceAndTruncation(t *testing.T) {
	sink := &recordingSink{}
	middleware := Middleware(sink, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		SetOperation(request, " 手动登记操作 ")
		SetObject(request, "system.users", 1, WithOperation("  覆盖操作  "))
		writer.WriteHeader(http.StatusOK)
	})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/operation", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	middleware(handler).ServeHTTP(httptest.NewRecorder(), request)
	entry := sink.snapshot()[0]
	if entry.Operation != "覆盖操作" {
		t.Fatalf("operation = %q, want 覆盖操作", entry.Operation)
	}

	handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		SetOperation(request, "  "+strings.Repeat("长", 120)+"  ")
		writer.WriteHeader(http.StatusOK)
	})
	middleware(handler).ServeHTTP(httptest.NewRecorder(), request)
	entry = sink.snapshot()[1]
	if entry.Operation == "" || len(entry.Operation) > 100 {
		t.Fatalf("truncated operation length = %d", len(entry.Operation))
	}
}

func TestBodyCaptureLimitMarkerAndContextTruncation(t *testing.T) {
	sink := &recordingSink{}
	middleware := Middleware(sink, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	seenBody := ""
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		seenBody = string(raw)
		writer.WriteHeader(http.StatusOK)
	})

	// 未知长度：不抢读流，业务仍可读取完整 body
	request := httptest.NewRequest(http.MethodPost, "/api/v1/upload", strings.NewReader(`{"name":"x"}`))
	request.ContentLength = -1
	request.Header.Del("Content-Length")
	request.Header.Set("Content-Type", "application/json")
	middleware(handler).ServeHTTP(httptest.NewRecorder(), request)
	if seenBody != `{"name":"x"}` {
		t.Fatalf("handler body = %q", seenBody)
	}
	entry := sink.snapshot()[0]
	bodyCapture, ok := entry.RequestContext["bodyCapture"].(map[string]any)
	if !ok || bodyCapture["status"] != "skipped" || bodyCapture["reason"] != "content-length-missing" ||
		bodyCapture["maxBytes"] != MaxRequestBodyBytes || entry.RequestContext["truncated"] != true {
		t.Fatalf("unexpected bodyCapture: %#v", entry.RequestContext)
	}
	if entry.RequestBody != "" {
		t.Fatalf("request body should not be captured: %q", entry.RequestBody)
	}

	// 超限：只记录标记，不截断业务流
	largeBody := strings.Repeat("x", MaxRequestBodyBytes+10)
	request = httptest.NewRequest(http.MethodPost, "/api/v1/upload", strings.NewReader(largeBody))
	request.Header.Set("Content-Type", "application/json")
	middleware(handler).ServeHTTP(httptest.NewRecorder(), request)
	if len(seenBody) != len(largeBody) {
		t.Fatalf("handler received %d bytes, want %d", len(seenBody), len(largeBody))
	}
	entries := sink.snapshot()
	bodyCapture = entries[1].RequestContext["bodyCapture"].(map[string]any)
	if bodyCapture["status"] != "skipped" || bodyCapture["reason"] != "content-length-exceeds-limit" ||
		bodyCapture["maxBytes"] != MaxRequestBodyBytes || bodyCapture["contentLength"] != int64(len(largeBody)) {
		t.Fatalf("unexpected oversize bodyCapture: %#v", bodyCapture)
	}

	// 结构化上下文超过上限时裁剪并标记 truncated
	context := map[string]any{
		"objectType": "system.users",
		"objectId":   "7",
		"bodyHash":   strings.Repeat("a", 64),
		"batchCount": 10,
		"body":       map[string]any{"notes": strings.Repeat("x", MaxRequestContextBytes*2)},
	}
	for index := 0; index < 200; index++ {
		context["extra"+strings.Repeat("k", index%5)+string(rune('a'+index%26))] = strings.Repeat("y", 500)
	}
	limited := LimitRequestContext(context)
	encoded, err := encodeCompactJSON(limited)
	if err != nil {
		t.Fatalf("encode limited context: %v", err)
	}
	if len(encoded) > MaxRequestContextBytes || limited["truncated"] != true ||
		limited["objectType"] != "system.users" || limited["batchCount"] != 10 {
		t.Fatalf("unexpected limited context length=%d value=%#v", len(encoded), limited)
	}
}

func TestSinkFailureDoesNotAffectResponse(t *testing.T) {
	sink := &recordingSink{err: errors.New("audit storage unavailable")}
	logs := &bytes.Buffer{}
	middleware := Middleware(sink, Options{Logger: slog.New(slog.NewTextHandler(logs, nil))})
	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte(`{"ok":true}`))
	})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/test", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", "sink-failure-1")
	recorder := httptest.NewRecorder()
	middleware(handler).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated || recorder.Body.String() != `{"ok":true}` {
		t.Fatalf("response altered by sink failure: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "sink-failure-1") || !strings.Contains(logs.String(), "audit storage unavailable") {
		t.Fatalf("sink failure log missing details: %s", logs.String())
	}
}
