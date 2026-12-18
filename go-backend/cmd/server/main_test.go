package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

type healthyPinger struct{}

func (healthyPinger) Ping(context.Context) error { return nil }

func TestRunUsageAndSeedProductionRejection(t *testing.T) {
	if code := run(nil); code != 2 {
		t.Fatalf("missing command exit code = %d, want 2", code)
	}
	if code := run([]string{"unknown"}); code != 2 {
		t.Fatalf("unknown command exit code = %d, want 2", code)
	}
	t.Setenv("APP_ENV", "production")
	t.Setenv("DEBUG", "false")
	t.Setenv("DATABASE_URL", "postgresql://user:pass@postgres:5432/dv_admin")
	t.Setenv("REDIS_URL", "redis://redis:6379/0")
	t.Setenv("SECRET_KEY", "go-production-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	t.Setenv("DEFAULT_PASSWORD", "Go production default passphrase 2026")
	t.Setenv("JWT_ALGORITHM", "HS256")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://admin.example.com")
	t.Setenv("PASSWORD_MIN_LENGTH", "15")
	t.Setenv("PASSWORD_MAX_LENGTH", "128")
	if code := run([]string{"seed"}); code == 0 {
		t.Fatal("production seed must exit non-zero")
	}
	if code := run([]string{"import-django"}); code != 2 {
		t.Fatalf("import-django missing --src exit code = %d, want 2", code)
	}
	if code := run([]string{"import-django", "--src", "missing-dir", "--dry-run"}); code == 0 {
		t.Fatal("import-django missing bundle must exit non-zero")
	}
}

func TestHealthcheckSubcommandExitCodes(t *testing.T) {
	t.Setenv("ALLOWED_HOSTS", "")
	readyServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/health/ready" {
			t.Errorf("healthcheck path = %q", request.URL.Path)
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer readyServer.Close()
	readyURL, err := url.Parse(readyServer.URL)
	if err != nil {
		t.Fatalf("parse httptest URL: %v", err)
	}
	t.Setenv("PORT", readyURL.Port())
	if code := run([]string{"healthcheck"}); code != 0 {
		t.Fatalf("ready healthcheck exit code = %d, want 0", code)
	}

	notReadyServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer notReadyServer.Close()
	notReadyURL, err := url.Parse(notReadyServer.URL)
	if err != nil {
		t.Fatalf("parse httptest URL: %v", err)
	}
	t.Setenv("PORT", notReadyURL.Port())
	if code := run([]string{"healthcheck"}); code == 0 {
		t.Fatal("503 healthcheck must exit non-zero")
	}

	t.Setenv("PORT", "not-a-port")
	if code := run([]string{"healthcheck"}); code == 0 {
		t.Fatal("invalid PORT healthcheck must exit non-zero")
	}
	if code := run([]string{"healthcheck", "extra"}); code != 2 {
		t.Fatalf("healthcheck extra args exit code = %d, want 2", code)
	}
}

func TestHealthcheckUsesFirstAllowedHostForStrictAllowlist(t *testing.T) {
	router := httpapi.NewRouter(httpapi.RouterDeps{
		AllowedHosts: []string{"api.example.com"},
		Health:       httpapi.NewHealthHandler(healthyPinger{}, healthyPinger{}),
	})
	server := httptest.NewServer(router)
	defer server.Close()
	serverURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse httptest URL: %v", err)
	}
	t.Setenv("PORT", serverURL.Port())
	t.Setenv("ALLOWED_HOSTS", "  api.example.com , extra.example.com ")
	if code := run([]string{"healthcheck"}); code != 0 {
		t.Fatalf("strict allowlist healthcheck exit code = %d, want 0", code)
	}

	for _, host := range []string{"127.0.0.1:" + serverURL.Port(), "evil.example"} {
		request, err := http.NewRequest(http.MethodGet, server.URL+"/health/ready", nil)
		if err != nil {
			t.Fatalf("build direct request: %v", err)
		}
		request.Host = host
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatalf("direct request Host %q error: %v", host, err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("direct request Host %q status = %d, want 400", host, response.StatusCode)
		}
	}
}

func TestHealthcheckAllowedHostNormalization(t *testing.T) {
	cases := map[string]string{
		" api.example.com , localhost ": "api.example.com",
		" [::1] ":                       "[::1]",
		"::1, localhost":                "[::1]",
		"*, api.example.com":            "api.example.com",
		"":                              "",
	}
	for raw, expected := range cases {
		if actual := healthcheckAllowedHost(raw); actual != expected {
			t.Fatalf("healthcheckAllowedHost(%q) = %q, want %q", raw, actual, expected)
		}
	}
}

func TestServeFailsClosedWhenDefaultAvatarCannotBeWritten(t *testing.T) {
	rootFile := filepath.Join(t.TempDir(), "media-file")
	if err := os.WriteFile(rootFile, []byte("not-a-directory"), 0o644); err != nil {
		t.Fatalf("write media root file: %v", err)
	}
	t.Setenv("APP_ENV", "development")
	t.Setenv("MEDIA_ROOT", rootFile)
	if code := run([]string{"serve"}); code == 0 {
		t.Fatal("serve must exit non-zero when default avatar initialization fails")
	}
}
