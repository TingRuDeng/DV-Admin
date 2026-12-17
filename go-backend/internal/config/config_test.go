package config

import (
	"strings"
	"testing"
)

const (
	testStrongSecretKey = "go-production-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	testDefaultPassword = "Go production default passphrase 2026"
)

func mapLookup(values map[string]string) lookupFunc {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func productionEnv(overrides map[string]string) map[string]string {
	values := map[string]string{
		"APP_ENV":              "production",
		"DEBUG":                "false",
		"DATABASE_URL":         "postgresql://user:pass@postgres:5432/dv_admin",
		"REDIS_URL":            "redis://redis:6379/0",
		"SECRET_KEY":           testStrongSecretKey,
		"DEFAULT_PASSWORD":     testDefaultPassword,
		"JWT_ALGORITHM":        "HS256",
		"CORS_ALLOWED_ORIGINS": "https://admin.example.com",
		"PASSWORD_MIN_LENGTH":  "15",
		"PASSWORD_MAX_LENGTH":  "128",
	}
	for key, value := range overrides {
		if value == "<delete>" {
			delete(values, key)
			continue
		}
		values[key] = value
	}
	return values
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	first, err := LoadFromLookup(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("LoadFromLookup() error = %v", err)
	}
	if first.AppEnv != EnvDevelopment || !first.IsDevelopment() || first.IsProduction() {
		t.Fatalf("unexpected app env: %#v", first)
	}
	if !first.Debug || first.Host != "0.0.0.0" || first.Port != 8769 {
		t.Fatalf("unexpected server defaults: %#v", first)
	}
	if first.DatabaseURL != defaultDatabaseURL || first.RedisURL != defaultRedisURL {
		t.Fatalf("unexpected dependency defaults: %#v", first)
	}
	if len(first.SecretKey) < 32 {
		t.Fatalf("development secret key too short: %d", len(first.SecretKey))
	}
	if first.JWTAlgorithm != "HS256" || first.JWTIssuer != "dvadmin" {
		t.Fatalf("unexpected JWT defaults: %#v", first)
	}
	if first.AccessTokenExpireMinutes != 30 || first.RefreshTokenExpireDays != 7 {
		t.Fatalf("unexpected token TTL defaults: %#v", first)
	}
	if first.PasswordMinLength != 15 || first.PasswordMaxLength != 128 {
		t.Fatalf("unexpected password bounds: %d/%d", first.PasswordMinLength, first.PasswordMaxLength)
	}
	if first.DBMinConns != 1 || first.DBMaxConns != 10 || first.LogLevel != "INFO" {
		t.Fatalf("unexpected pool/log defaults: %#v", first)
	}
	if first.MaxUploadSize != 10*1024*1024 || first.MediaRoot != "./media" {
		t.Fatalf("unexpected upload/media defaults: %#v", first)
	}
	if len(first.CORSAllowedOrigins) != 2 ||
		first.CORSAllowedOrigins[0] != "http://localhost:9527" ||
		first.CORSAllowedOrigins[1] != "http://127.0.0.1:9527" {
		t.Fatalf("unexpected CORS defaults: %#v", first.CORSAllowedOrigins)
	}
	second, err := LoadFromLookup(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("second LoadFromLookup() error = %v", err)
	}
	if first.SecretKey == second.SecretKey {
		t.Fatal("development temporary secret keys should be unique per load")
	}
}

func TestNormalizeAppEnvAliasesAndInvalidValues(t *testing.T) {
	cases := map[string]string{
		"dev":           EnvDevelopment,
		"development":   EnvDevelopment,
		" DEVELOPMENT ": EnvDevelopment,
		"test":          EnvTest,
		"testing":       EnvTest,
		"pro":           EnvProduction,
		" PROD ":        EnvProduction,
		"production":    EnvProduction,
	}
	for raw, expected := range cases {
		actual, err := NormalizeAppEnv(raw)
		if err != nil {
			t.Fatalf("NormalizeAppEnv(%q) error = %v", raw, err)
		}
		if actual != expected {
			t.Fatalf("NormalizeAppEnv(%q) = %q, want %q", raw, actual, expected)
		}
	}
	for _, raw := range []string{"", "   ", "staging", "prodction", "local"} {
		if _, err := NormalizeAppEnv(raw); err == nil {
			t.Fatalf("NormalizeAppEnv(%q) expected error", raw)
		}
	}
	if _, err := LoadFromLookup(mapLookup(map[string]string{"APP_ENV": ""})); err == nil {
		t.Fatal("empty APP_ENV must be rejected")
	}
	if _, err := LoadFromLookup(mapLookup(map[string]string{"APP_ENV": "staging", "SECRET_KEY": testStrongSecretKey})); err == nil {
		t.Fatal("unknown APP_ENV must be rejected")
	}
}

func TestEnvironmentSecretKeyPolicy(t *testing.T) {
	if _, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV": "test",
	})); err == nil {
		t.Fatal("test environment requires explicit SECRET_KEY")
	}
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":    "test",
		"SECRET_KEY": "test-explicit-secret-key-0123456789",
	}))
	if err != nil {
		t.Fatalf("test environment with explicit SECRET_KEY error = %v", err)
	}
	if cfg.SecretKey != "test-explicit-secret-key-0123456789" || cfg.DefaultPassword != "" {
		t.Fatalf("unexpected test config: %#v", cfg)
	}
}

func TestLoadProductionValidAndAliases(t *testing.T) {
	for _, env := range []string{"production", "prod", "pro"} {
		cfg, err := LoadFromLookup(mapLookup(productionEnv(map[string]string{
			"APP_ENV":   env,
			"REDIS_URL": "rediss://redis.example.com:6380/0",
		})))
		if err != nil {
			t.Fatalf("production config for %q error = %v", env, err)
		}
		if cfg.AppEnv != EnvProduction || !cfg.IsProduction() {
			t.Fatalf("production alias %q normalized to %q", env, cfg.AppEnv)
		}
		if cfg.MediaRoot != "/data/media" || cfg.MaxUploadSize != 10*1024*1024 {
			t.Fatalf("unexpected production upload/media defaults: %#v", cfg)
		}
	}
}

func TestUploadSizeAndMediaRootConfiguration(t *testing.T) {
	for _, value := range []string{"1", "10485760", "20971520"} {
		cfg, err := LoadFromLookup(mapLookup(map[string]string{"MAX_UPLOAD_SIZE": value}))
		if err != nil {
			t.Fatalf("MAX_UPLOAD_SIZE=%q error = %v", value, err)
		}
		if cfg.MaxUploadSize <= 0 {
			t.Fatalf("MAX_UPLOAD_SIZE=%q parsed as %d", value, cfg.MaxUploadSize)
		}
	}
	for _, value := range []string{"0", "-1", "abc", "", "1.5"} {
		if _, err := LoadFromLookup(mapLookup(map[string]string{"MAX_UPLOAD_SIZE": value})); err == nil {
			t.Fatalf("MAX_UPLOAD_SIZE=%q must be rejected", value)
		}
	}
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":    "test",
		"SECRET_KEY": "test-explicit-secret-key-0123456789",
		"MEDIA_ROOT": "/tmp/go-media",
	}))
	if err != nil || cfg.MediaRoot != "/tmp/go-media" {
		t.Fatalf("custom MEDIA_ROOT = %#v, %v", cfg, err)
	}
	if _, err := LoadFromLookup(mapLookup(map[string]string{"MEDIA_ROOT": "   "})); err == nil {
		t.Fatal("blank MEDIA_ROOT must be rejected")
	}
	for _, value := range []string{"/data/../media", "/data/media/..", "relative/media"} {
		env := productionEnv(map[string]string{"MEDIA_ROOT": value})
		if _, err := LoadFromLookup(mapLookup(env)); err == nil {
			t.Fatalf("production MEDIA_ROOT=%q must be rejected", value)
		}
	}
	prodCfg, err := LoadFromLookup(mapLookup(productionEnv(map[string]string{
		"MEDIA_ROOT": "/data/custom-media",
	})))
	if err != nil || prodCfg.MediaRoot != "/data/custom-media" {
		t.Fatalf("production custom MEDIA_ROOT = %#v, %v", prodCfg, err)
	}
}

func TestLoadMigrateOnlyRequiresDatabaseURL(t *testing.T) {
	cfg, err := LoadMigrateFrom(mapLookup(map[string]string{
		"APP_ENV":      "production",
		"DEBUG":        "true",
		"DATABASE_URL": "postgresql://user:pass@postgres:5432/dv_admin",
	}))
	if err != nil {
		t.Fatalf("LoadMigrateFrom() error = %v", err)
	}
	if cfg.DatabaseURL != "postgresql://user:pass@postgres:5432/dv_admin" {
		t.Fatalf("unexpected migrate config: %#v", cfg)
	}
	for _, databaseURL := range []string{"", "   ", "sqlite://./dv.db", "mysql://root:pass@localhost/db"} {
		values := map[string]string{"APP_ENV": "production", "DATABASE_URL": databaseURL}
		if _, err := LoadMigrateFrom(mapLookup(values)); err == nil {
			t.Fatalf("LoadMigrateFrom() should reject DATABASE_URL %q", databaseURL)
		}
	}
	if _, err := LoadMigrateFrom(mapLookup(map[string]string{})); err == nil {
		t.Fatal("LoadMigrateFrom() should reject missing DATABASE_URL")
	}
	for _, databaseURL := range []string{
		"postgres://user:pass@localhost:5432/db",
		"postgresql://user:pass@localhost:5432/db",
	} {
		cfg, err := LoadMigrateFrom(mapLookup(map[string]string{"DATABASE_URL": databaseURL}))
		if err != nil || cfg.DatabaseURL != databaseURL {
			t.Fatalf("LoadMigrateFrom(%q) = %#v, %v", databaseURL, cfg, err)
		}
	}
	t.Setenv("APP_ENV", "staging")
	t.Setenv("DEBUG", "true")
	t.Setenv("DATABASE_URL", "postgresql://user:pass@postgres:5432/dv_admin")
	envCfg, err := LoadMigrate()
	if err != nil || envCfg.DatabaseURL != "postgresql://user:pass@postgres:5432/dv_admin" {
		t.Fatalf("LoadMigrate() = %#v, %v", envCfg, err)
	}
}

func TestProductionFailClosedMatrix(t *testing.T) {
	cases := []struct {
		name      string
		overrides map[string]string
	}{
		{"debug enabled", map[string]string{"DEBUG": "true"}},
		{"sqlite database", map[string]string{"DATABASE_URL": "sqlite://./dv_admin.db"}},
		{"mysql database", map[string]string{"DATABASE_URL": "mysql://root:pass@localhost:3306/dv_admin"}},
		{"asyncpg scheme only", map[string]string{"DATABASE_URL": "postgresql+asyncpg://user:pass@db/dv"}},
		{"empty database", map[string]string{"DATABASE_URL": ""}},
		{"missing secret", map[string]string{"SECRET_KEY": "<delete>"}},
		{"short secret", map[string]string{"SECRET_KEY": "short-secret-key"}},
		{"placeholder replace-with", map[string]string{"SECRET_KEY": "replace-with-a-generated-secret-key-0123456789"}},
		{"placeholder change-me", map[string]string{"SECRET_KEY": "change-me-use-a-generated-secret-key-0123456789"}},
		{"placeholder compose-dev", map[string]string{"SECRET_KEY": "compose-dev-change-me-0123456789abcdef"}},
		{"placeholder your-secret-key", map[string]string{"SECRET_KEY": "your-secret-key-but-long-enough-0123456789"}},
		{"weak pattern test", map[string]string{"SECRET_KEY": "test-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"}},
		{"weak pattern dev", map[string]string{"SECRET_KEY": "dev-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"}},
		{"weak pattern secret", map[string]string{"SECRET_KEY": "secret"}},
		{"low entropy secret", map[string]string{"SECRET_KEY": strings.Repeat("a", 40)}},
		{"jwt algorithm", map[string]string{"JWT_ALGORITHM": "HS512"}},
		{"missing default password", map[string]string{"DEFAULT_PASSWORD": "<delete>"}},
		{"placeholder default password", map[string]string{"DEFAULT_PASSWORD": "change-me-production-passphrase-2026"}},
		{"short default password", map[string]string{"DEFAULT_PASSWORD": "short"}},
		{"common default password", map[string]string{"DEFAULT_PASSWORD": "films+pic+galeries"}},
		{"missing redis", map[string]string{"REDIS_URL": "<delete>"}},
		{"empty redis", map[string]string{"REDIS_URL": ""}},
		{"http redis", map[string]string{"REDIS_URL": "http://redis:6379/0"}},
		{"wildcard cors", map[string]string{"CORS_ALLOWED_ORIGINS": "*"}},
		{"partial wildcard cors", map[string]string{"CORS_ALLOWED_ORIGINS": "https://*.example.com"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := LoadFromLookup(mapLookup(productionEnv(testCase.overrides))); err == nil {
				t.Fatalf("expected production config rejection for %s", testCase.name)
			}
		})
	}
}

func TestGeneralSchemeAndBoundaryValidation(t *testing.T) {
	validDev := map[string]string{}
	for _, databaseURL := range []string{
		"postgres://user:pass@localhost:5432/db",
		"postgresql://user:pass@localhost:5432/db",
	} {
		env := map[string]string{"DATABASE_URL": databaseURL}
		if _, err := LoadFromLookup(mapLookup(env)); err != nil {
			t.Fatalf("database URL %q error = %v", databaseURL, err)
		}
	}
	for _, databaseURL := range []string{
		"sqlite://./dv.db",
		"mysql://root:pass@localhost/db",
		"postgresql+asyncpg://user:pass@localhost/db",
		"",
	} {
		env := map[string]string{"DATABASE_URL": databaseURL}
		if _, err := LoadFromLookup(mapLookup(env)); err == nil {
			t.Fatalf("database URL %q should be rejected", databaseURL)
		}
	}
	for _, algorithm := range []string{"HS512", "RS256", "none", ""} {
		env := map[string]string{"JWT_ALGORITHM": algorithm}
		if _, err := LoadFromLookup(mapLookup(env)); err == nil {
			t.Fatalf("JWT_ALGORITHM %q should be rejected", algorithm)
		}
	}
	for _, redisURL := range []string{"redis://localhost:6379/0", "rediss://localhost:6380/1"} {
		env := map[string]string{"REDIS_URL": redisURL}
		if _, err := LoadFromLookup(mapLookup(env)); err != nil {
			t.Fatalf("redis URL %q error = %v", redisURL, err)
		}
	}
	for _, redisURL := range []string{"http://localhost:6379/0", "localhost:6379"} {
		env := map[string]string{"REDIS_URL": redisURL}
		if _, err := LoadFromLookup(mapLookup(env)); err == nil {
			t.Fatalf("redis URL %q should be rejected", redisURL)
		}
	}
	boundCases := []map[string]string{
		{"PASSWORD_MIN_LENGTH": "14"},
		{"PASSWORD_MAX_LENGTH": "129"},
		{"PASSWORD_MIN_LENGTH": "20", "PASSWORD_MAX_LENGTH": "15"},
		{"PASSWORD_MIN_LENGTH": "abc"},
		{"DB_MIN_CONNS": "0"},
		{"DB_MIN_CONNS": "5", "DB_MAX_CONNS": "4"},
		{"PORT": "70000"},
		{"DEBUG": "not-a-bool"},
		{"LOG_LEVEL": "VERBOSE"},
	}
	for _, env := range boundCases {
		if _, err := LoadFromLookup(mapLookup(env)); err == nil {
			t.Fatalf("env %#v should be rejected", env)
		}
	}
	if _, err := LoadFromLookup(mapLookup(validDev)); err != nil {
		t.Fatalf("valid dev env error = %v", err)
	}
}
