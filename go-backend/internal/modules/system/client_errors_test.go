package system

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
)

const (
	testClientErrorToken    = "client-error-access-token"
	testClientErrorPath     = "/api/v1/system/client-errors/"
	testClientErrorNoSlash  = "/api/v1/system/client-errors"
	testClientErrorLogKey   = "CLIENT_ERROR"
	testClientErrorUserID   = int32(42)
	testClientErrorUsername = "client_error_user"
)

type clientErrorTestAuthenticator struct {
	principal auth.Principal
	token     string
}

type clientErrorFailingLimiter struct{}

func (clientErrorFailingLimiter) Enforce(_ context.Context, _ int32) (int, error) {
	return 0, errors.New("redis unavailable")
}

func (a clientErrorTestAuthenticator) Authenticate(_ context.Context, authorizationHeader string) (auth.AuthContext, error) {
	if authorizationHeader != "Bearer "+a.token {
		return auth.AuthContext{}, httpapi.NewAPIError(http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "无效的访问令牌")
	}
	return auth.AuthContext{Principal: a.principal}, nil
}

type clientErrorRecordingSink struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (s *clientErrorRecordingSink) Write(_ context.Context, entry audit.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

func (s *clientErrorRecordingSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

type clientErrorTestApp struct {
	router *chi.Mux
	buffer *bytes.Buffer
	sink   *clientErrorRecordingSink
}

func newClientErrorTestApp(t *testing.T, withAudit bool) *clientErrorTestApp {
	t.Helper()
	return newClientErrorTestAppWithLimiter(t, withAudit, NewMemoryClientErrorLimiter())
}

func newClientErrorTestAppWithLimiter(t *testing.T, withAudit bool, limiter ClientErrorLimiter) *clientErrorTestApp {
	t.Helper()
	authenticator := clientErrorTestAuthenticator{
		principal: auth.Principal{
			ID:       testClientErrorUserID,
			Username: testClientErrorUsername,
			Name:     "普通用户",
		},
		token: testClientErrorToken,
	}
	handler := NewHandler(nil, authenticator)
	buffer := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buffer, nil))
	handler.WithClientError(limiter, logger)
	sink := &clientErrorRecordingSink{}
	if withAudit {
		middleware := audit.Middleware(sink, audit.Options{
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		handler.WithAudit(middleware)
	}
	router := chi.NewRouter()
	registry := httpapi.NewRouteRegistry(router)
	handler.registerClientErrorRoutes(registry)
	return &clientErrorTestApp{router: router, buffer: buffer, sink: sink}
}

func (a *clientErrorTestApp) post(path, body string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if path != "" {
		request.Header.Set("Authorization", "Bearer "+testClientErrorToken)
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	a.router.ServeHTTP(recorder, request)
	return recorder
}

func parseClientErrorLog(t *testing.T, buffer *bytes.Buffer) map[string]any {
	t.Helper()
	raw := strings.TrimSpace(buffer.String())
	if raw == "" {
		t.Fatal("expected CLIENT_ERROR log output")
	}
	if strings.Contains(raw, "\n") {
		t.Fatalf("CLIENT_ERROR log must be single line: %q", raw)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		t.Fatalf("decode log json: %v (%s)", err, raw)
	}
	return entry
}

func TestClientErrorRequiresAuthentication(t *testing.T) {
	app := newClientErrorTestApp(t, false)
	request := httptest.NewRequest(
		http.MethodPost,
		testClientErrorPath,
		strings.NewReader(`{"kind":"vue_error","message":"boom"}`),
	)
	recorder := httptest.NewRecorder()
	app.router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want 401", recorder.Code)
	}
}

func TestClientErrorAcceptedForOrdinaryUserWithoutAuditPersistence(t *testing.T) {
	for _, path := range []string{testClientErrorPath, testClientErrorNoSlash} {
		app := newClientErrorTestApp(t, true)
		body := `{
			"kind":"vue_error",
			"message":"渲染异常",
			"path":"/system/users?token=secret#hash",
			"stack":"Error: boom\r\n    at UserPage",
			"recentRoutes":["/dashboard?token=secret","/system/users?tab=1#x"],
			"component":"UserPage",
			"info":"render function"
		}`
		response := app.post(path, body, map[string]string{
			"X-Request-ID": "client-error-request-id",
			"User-Agent":   "ClientErrorTest/1.0",
		})
		if response.Code != http.StatusAccepted {
			t.Fatalf("%s status = %d, body=%s", path, response.Code, response.Body.String())
		}
		if response.Header().Get("X-Request-ID") != "client-error-request-id" {
			t.Fatalf("X-Request-ID = %q", response.Header().Get("X-Request-ID"))
		}
		var envelope map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if envelope["code"] != float64(httpapi.CodeSuccess) || envelope["message"] != "success" {
			t.Fatalf("unexpected envelope: %#v", envelope)
		}
		data, ok := envelope["data"].(map[string]any)
		if !ok || data["accepted"] != true {
			t.Fatalf("unexpected response data: %#v", envelope["data"])
		}
		if app.sink.count() != 0 {
			t.Fatalf("client error report must not persist audit logs, got %d", app.sink.count())
		}
		entry := parseClientErrorLog(t, app.buffer)
		if entry["logger"] != "client_error" || entry["requestId"] != "client-error-request-id" ||
			entry["userId"] != float64(testClientErrorUserID) || entry["username"] != testClientErrorUsername ||
			entry["kind"] != "vue_error" || entry["message"] != "渲染异常" ||
			entry["path"] != "/system/users" || entry["component"] != "UserPage" ||
			entry["info"] != "render function" || entry["userAgent"] != "ClientErrorTest/1.0" {
			t.Fatalf("unexpected log entry: %#v", entry)
		}
		routes, ok := entry["recentRoutes"].([]any)
		if !ok || len(routes) != 2 || routes[0] != "/dashboard" || routes[1] != "/system/users" {
			t.Fatalf("unexpected recentRoutes: %#v", entry["recentRoutes"])
		}
		for _, secret := range []string{"secret", "token=secret"} {
			if strings.Contains(app.buffer.String(), secret) {
				t.Fatalf("log leaks %q: %s", secret, app.buffer.String())
			}
		}
	}
}

func TestClientErrorStrictValidationRejectsInvalidPayloads(t *testing.T) {
	longRoute := "/" + strings.Repeat("a", 256)
	cases := map[string]string{
		"non-object array":     `[]`,
		"non-object null":      `null`,
		"non-object string":    `"boom"`,
		"missing kind":         `{"message":"x"}`,
		"missing message":      `{"kind":"vue_error"}`,
		"invalid kind":         `{"kind":"unknown_kind","message":"x"}`,
		"kind wrong type":      `{"kind":123,"message":"x"}`,
		"message wrong type":   `{"kind":"vue_error","message":123}`,
		"blank message":        `{"kind":"vue_error","message":"   "}`,
		"message too long":     `{"kind":"vue_error","message":"` + strings.Repeat("界", 501) + `"}`,
		"path too long":        `{"kind":"vue_error","message":"x","path":"` + longRoute + `"}`,
		"stack too long":       `{"kind":"vue_error","message":"x","stack":"` + strings.Repeat("s", 2001) + `"}`,
		"too many routes":      `{"kind":"vue_error","message":"x","recentRoutes":[` + strings.TrimSuffix(strings.Repeat(`"/r",`, 11), ",") + `]}`,
		"route too long":       `{"kind":"vue_error","message":"x","recentRoutes":["` + longRoute + `"]}`,
		"routes wrong type":    `{"kind":"vue_error","message":"x","recentRoutes":"/single"}`,
		"route item wrong":     `{"kind":"vue_error","message":"x","recentRoutes":[123]}`,
		"routes null":          `{"kind":"vue_error","message":"x","recentRoutes":null}`,
		"component too long":   `{"kind":"vue_error","message":"x","component":"` + strings.Repeat("c", 121) + `"}`,
		"info too long":        `{"kind":"vue_error","message":"x","info":"` + strings.Repeat("i", 121) + `"}`,
		"extra field":          `{"kind":"vue_error","message":"x","extraPayload":"` + strings.Repeat("y", 1024) + `"}`,
		"trailing json":        `{"kind":"vue_error","message":"x"} {}`,
		"oversized body":       `{"kind":"vue_error","message":"` + strings.Repeat("a", ClientErrorMaxBodyBytes) + `"}`,
		"path null":            `{"kind":"vue_error","message":"x","path":null}`,
		"component wrong type": `{"kind":"vue_error","message":"x","component":12}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			app := newClientErrorTestApp(t, false)
			response := app.post(testClientErrorPath, body, nil)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestClientErrorRedactsCredentialsAndPreservesFreeTextCodeState(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJzZWNyZXQifQ.sentinel-jwt-signature"
	app := newClientErrorTestApp(t, false)
	body := `{
		"kind":"window_error",
		"message":"request failed https://example.test/callback?token=sentinel-url-token&state=sentinel-state&ok=1",
		"stack":"Error: failed\nCookie: sessionid=sentinel-cookie\nAuthorization=Bearer sentinel-bearer\n` + jwt + `",
		"component":"Component token=sentinel-component",
		"info":"Authorization=sentinel-info",
		"path":"/system/users?token=sentinel-path",
		"recentRoutes":["/dashboard?token=sentinel-route"]
	}`
	response := app.post(testClientErrorPath, body, map[string]string{
		"User-Agent": "ClientError " + strings.Repeat("u", 300),
	})
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	raw := app.buffer.String()
	if strings.Contains(raw, "sentinel") || strings.Contains(strings.TrimSpace(raw), "\n") {
		t.Fatalf("log leaks sensitive value or multiple lines: %s", raw)
	}
	entry := parseClientErrorLog(t, app.buffer)
	if entry["message"] != "request failed https://example.test/callback?token=******&state=******&ok=1" {
		t.Fatalf("message = %#v", entry["message"])
	}
	if entry["path"] != "/system/users" {
		t.Fatalf("path = %#v", entry["path"])
	}
	routes, _ := entry["recentRoutes"].([]any)
	if len(routes) != 1 || routes[0] != "/dashboard" {
		t.Fatalf("recentRoutes = %#v", entry["recentRoutes"])
	}
	component, _ := entry["component"].(string)
	if component != "Component token=******" {
		t.Fatalf("component = %q", component)
	}
	info, _ := entry["info"].(string)
	if info != "Authorization=******" {
		t.Fatalf("info = %q", info)
	}
	userAgent, _ := entry["userAgent"].(string)
	if len([]rune(userAgent)) != clientErrorMaxUserAgentLength {
		t.Fatalf("userAgent rune length = %d, want %d", len([]rune(userAgent)), clientErrorMaxUserAgentLength)
	}

	app = newClientErrorTestApp(t, false)
	response = app.post(testClientErrorPath, `{
		"kind":"window_error",
		"message":"Request failed with status code: 401, state: PENDING",
		"stack":"Error: Request failed with status code: 401, state: PENDING\nhttps://example.test/callback?code=secret-code&state=secret-state&ok=1",
		"component":"code: 401",
		"info":"state: PENDING"
	}`, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d", response.Code)
	}
	entry = parseClientErrorLog(t, app.buffer)
	if entry["message"] != "Request failed with status code: 401, state: PENDING" ||
		entry["component"] != "code: 401" || entry["info"] != "state: PENDING" {
		t.Fatalf("free text code/state was over-redacted: %#v", entry)
	}
	stack, _ := entry["stack"].(string)
	if !strings.Contains(stack, "Request failed with status code: 401, state: PENDING") ||
		!strings.Contains(stack, "?code=******&state=******&ok=1") ||
		strings.Contains(stack, "secret-code") || strings.Contains(stack, "secret-state") {
		t.Fatalf("stack = %q", stack)
	}
}

func TestClientErrorBearerPrecedesKeyValueAndRedactsHeaders(t *testing.T) {
	app := newClientErrorTestApp(t, false)
	response := app.post(testClientErrorPath, `{
		"kind":"window_error",
		"message":"token: Bearer sentinel-bearer\u2028while loading page",
		"stack":"Proxy-Authorization: Basic sentinel-basic\ntoken=sentinel-val while loading page",
		"component":"token=sentinel-component while loading page",
		"info":"Proxy-Authorization=Basic sentinel-info-basic"
	}`, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	raw := app.buffer.String()
	if strings.Contains(raw, "sentinel") || strings.Contains(raw, "\u2028") ||
		strings.Contains(strings.TrimSpace(raw), "\n") {
		t.Fatalf("log leaks sensitive value or line separator: %s", raw)
	}
	entry := parseClientErrorLog(t, app.buffer)
	message, _ := entry["message"].(string)
	if !strings.Contains(message, "token: ******") || !strings.Contains(message, "while loading page") {
		t.Fatalf("message = %q", message)
	}
	stack, _ := entry["stack"].(string)
	if !strings.Contains(stack, "Proxy-Authorization: ******") ||
		!strings.Contains(stack, "token=****** while loading page") {
		t.Fatalf("stack = %q", stack)
	}
	if entry["component"] != "token=****** while loading page" {
		t.Fatalf("component = %#v", entry["component"])
	}
	if entry["info"] != "Proxy-Authorization=******" {
		t.Fatalf("info = %#v", entry["info"])
	}
}

func TestClientErrorRateLimitReturns429OnThirtyFirstReport(t *testing.T) {
	app := newClientErrorTestApp(t, true)
	body := `{"kind":"window_error","message":"throttle check"}`
	for index := 0; index < ClientErrorRateLimitPerWindow; index++ {
		response := app.post(testClientErrorPath, body, nil)
		if response.Code != http.StatusAccepted {
			t.Fatalf("report %d status = %d, want 202", index+1, response.Code)
		}
	}
	blocked := app.post(testClientErrorPath, body, nil)
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("31st report status = %d, want 429", blocked.Code)
	}
	var envelope map[string]any
	if err := json.Unmarshal(blocked.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode 429 response: %v", err)
	}
	if envelope["code"] != float64(httpapi.CodeRateLimit) {
		t.Fatalf("429 envelope code = %#v", envelope["code"])
	}
	retryAfter, err := strconv.Atoi(blocked.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 || retryAfter > 60 {
		t.Fatalf("Retry-After = %q (err=%v)", blocked.Header().Get("Retry-After"), err)
	}
	if app.sink.count() != 0 {
		t.Fatalf("client error reports must not persist audit logs, got %d", app.sink.count())
	}
}

func TestClientErrorLimiterFailureReturns503WithoutDiagnosticLog(t *testing.T) {
	app := newClientErrorTestAppWithLimiter(t, true, clientErrorFailingLimiter{})
	response := app.post(testClientErrorPath, `{"kind":"window_error","message":"limiter failure"}`, map[string]string{
		"X-Request-ID": "limiter-failure-request-id",
	})
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503, body=%s", response.Code, response.Body.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode 503 response: %v", err)
	}
	if envelope["code"] != float64(httpapi.CodeServiceUnavailable) {
		t.Fatalf("503 envelope code = %#v", envelope["code"])
	}
	raw := app.buffer.String()
	if strings.Contains(raw, "CLIENT_ERROR") {
		t.Fatalf("limiter failure must not write CLIENT_ERROR log: %s", raw)
	}
	if !strings.Contains(raw, `"level":"ERROR"`) || !strings.Contains(raw, "limiter unavailable") {
		t.Fatalf("expected slog.Error for limiter failure: %s", raw)
	}
	if app.sink.count() != 0 {
		t.Fatalf("client error reports must not persist audit logs, got %d", app.sink.count())
	}
}
