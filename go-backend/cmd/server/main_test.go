package main

import "testing"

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
