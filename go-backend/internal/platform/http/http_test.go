package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubPinger struct {
	err   error
	calls int
}

func (p *stubPinger) Ping(context.Context) error {
	p.calls++
	return p.err
}

func TestEnvelopeSuccessAndErrorShapes(t *testing.T) {
	successRecorder := httptest.NewRecorder()
	WriteSuccess(successRecorder, map[string]string{"value": "ok"})
	if successRecorder.Code != http.StatusOK {
		t.Fatalf("success status = %d", successRecorder.Code)
	}
	var successBody map[string]any
	if err := json.Unmarshal(successRecorder.Body.Bytes(), &successBody); err != nil {
		t.Fatalf("unmarshal success: %v", err)
	}
	if successBody["code"] != float64(CodeSuccess) || successBody["message"] != "success" ||
		successBody["data"].(map[string]any)["value"] != "ok" {
		t.Fatalf("unexpected success envelope: %#v", successBody)
	}
	errorRecorder := httptest.NewRecorder()
	WriteAPIError(errorRecorder, &APIError{
		StatusCode: 429,
		Code:       CodeRateLimit,
		Message:    "too many",
		RetryAfter: 60,
	})
	if errorRecorder.Code != 429 || errorRecorder.Header().Get("Retry-After") != "60" {
		t.Fatalf("429 response code=%d headers=%v", errorRecorder.Code, errorRecorder.Header())
	}
	var errorBody map[string]any
	if err := json.Unmarshal(errorRecorder.Body.Bytes(), &errorBody); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errorBody["code"] != float64(CodeRateLimit) || errorBody["data"] != nil || errorBody["message"] != "too many" {
		t.Fatalf("unexpected error envelope: %#v", errorBody)
	}
}

func TestHealthEndpointsShortJSONAndDependencyChecks(t *testing.T) {
	healthyDB := &stubPinger{}
	healthyRedis := &stubPinger{}
	handler := NewHealthHandler(healthyDB, healthyRedis)
	router := NewRouter(RouterDeps{Health: handler, AllowedHosts: []string{"example.com"}})

	for _, path := range []string{"/health", "/health/live"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, recorder.Code)
		}
		if strings.Contains(recorder.Body.String(), "version") ||
			strings.Contains(recorder.Body.String(), "secret") ||
			strings.Contains(recorder.Body.String(), "postgres") {
			t.Fatalf("%s leaks configuration: %s", path, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "20000") {
			t.Fatalf("%s must not use business envelope: %s", path, recorder.Body.String())
		}
	}
	if healthyDB.calls != 0 || healthyRedis.calls != 0 {
		t.Fatal("liveness/basic health must not ping dependencies")
	}
	ready := httptest.NewRecorder()
	router.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if ready.Code != http.StatusOK || !strings.Contains(ready.Body.String(), `"ready"`) {
		t.Fatalf("ready response = %d %s", ready.Code, ready.Body.String())
	}

	failingDB := &stubPinger{err: errors.New("down")}
	failingReady := httptest.NewRecorder()
	NewRouter(RouterDeps{Health: NewHealthHandler(failingDB, &stubPinger{}), AllowedHosts: []string{"example.com"}}).ServeHTTP(
		failingReady, httptest.NewRequest(http.MethodGet, "/health/ready", nil),
	)
	if failingReady.Code != http.StatusServiceUnavailable {
		t.Fatalf("db failure ready status = %d", failingReady.Code)
	}
	failingRedis := httptest.NewRecorder()
	NewRouter(RouterDeps{Health: NewHealthHandler(&stubPinger{}, &stubPinger{err: errors.New("down")}), AllowedHosts: []string{"example.com"}}).ServeHTTP(
		failingRedis, httptest.NewRequest(http.MethodGet, "/health/ready", nil),
	)
	if failingRedis.Code != http.StatusServiceUnavailable {
		t.Fatalf("redis failure ready status = %d", failingRedis.Code)
	}
}

func TestCORSAndTrailingSlashDoesNotRedirect(t *testing.T) {
	router := NewRouter(RouterDeps{
		AllowedHosts:       []string{"example.com"},
		CORSAllowedOrigins: []string{"http://localhost:9527"},
	})
	request := httptest.NewRequest(http.MethodOptions, "/health", nil)
	request.Header.Set("Origin", "http://localhost:9527")
	request.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d", recorder.Code)
	}
	if recorder.Header().Get("Access-Control-Allow-Origin") != "http://localhost:9527" ||
		recorder.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("unexpected CORS headers: %v", recorder.Header())
	}
	disallowed := httptest.NewRequest(http.MethodGet, "/health", nil)
	disallowed.Header.Set("Origin", "http://evil.example.com")
	disallowedRecorder := httptest.NewRecorder()
	router.ServeHTTP(disallowedRecorder, disallowed)
	if disallowedRecorder.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disallowed origin must not receive CORS headers")
	}
	postRecorder := httptest.NewRecorder()
	router.ServeHTTP(postRecorder, httptest.NewRequest(http.MethodPost, "/api/v1/oauth/login", nil))
	if postRecorder.Code == http.StatusTemporaryRedirect || postRecorder.Code == http.StatusPermanentRedirect {
		t.Fatalf("missing trailing slash must not redirect: %d", postRecorder.Code)
	}
	if postRecorder.Code != http.StatusNotFound {
		t.Fatalf("missing trailing slash status = %d", postRecorder.Code)
	}
}

func TestRecovererReturnsJSONEnvelope(t *testing.T) {
	router := NewRouter(RouterDeps{AllowedHosts: []string{"example.com"}})
	router.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d", recorder.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal panic response: %v", err)
	}
	if body["code"] != float64(500) || body["data"] != nil {
		t.Fatalf("unexpected panic envelope: %#v", body)
	}
}

func TestAllowedHostsRejectsForgedHostAndParsesIPv6Ports(t *testing.T) {
	router := NewRouter(RouterDeps{
		AllowedHosts: []string{"localhost", "127.0.0.1", "::1"},
		Health:       NewHealthHandler(&stubPinger{}, &stubPinger{}),
	})
	allowedHosts := []string{"127.0.0.1:8080", "localhost:8769", "[::1]:9000", "localhost", "[::1]"}
	for _, host := range allowedHosts {
		request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
		request.Host = host
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("allowed Host %q status = %d", host, recorder.Code)
		}
	}
	for _, host := range []string{"evil.example.invalid", "127.0.0.1.evil", "", "[::2]:9000"} {
		request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
		request.Host = host
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("forged Host %q status = %d, want 400", host, recorder.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal forged host response: %v", err)
		}
		if body["code"] != float64(http.StatusBadRequest) || body["message"] != "非法 Host 请求头" {
			t.Fatalf("unexpected forged host envelope: %#v", body)
		}
	}
	emptyListRouter := NewRouter(RouterDeps{
		AllowedHosts: []string{},
		Health:       NewHealthHandler(&stubPinger{}, &stubPinger{}),
	})
	recorder := httptest.NewRecorder()
	emptyListRouter.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("empty explicit allowlist status = %d, want 400", recorder.Code)
	}
}
