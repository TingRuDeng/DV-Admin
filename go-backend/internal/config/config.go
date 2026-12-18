package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"

	defaultDatabaseURL        = "postgres://localhost:5432/dvadmin"
	defaultRedisURL           = "redis://localhost:6379/0"
	defaultCORSAllowedOrigins = "http://localhost:9527,http://127.0.0.1:9527"
	defaultAllowedHosts       = "localhost,127.0.0.1"
	defaultMaxUploadSize      = 10 * 1024 * 1024
	defaultMediaRootDevTest   = "./media"
	defaultMediaRootProd      = "/data/media"
)

type lookupFunc func(string) (string, bool)

type Config struct {
	AppEnv                   string
	Debug                    bool
	Host                     string
	Port                     int
	DatabaseURL              string
	RedisURL                 string
	RedisPassword            string
	SecretKey                string
	JWTAlgorithm             string
	JWTIssuer                string
	AccessTokenExpireMinutes int
	RefreshTokenExpireDays   int
	PasswordMinLength        int
	PasswordMaxLength        int
	DefaultPassword          string
	TrustedProxyIPs          string
	AllowedHosts             []string
	CORSAllowedOrigins       []string
	LogLevel                 string
	DBMinConns               int32
	DBMaxConns               int32
	MaxUploadSize            int
	MediaRoot                string
	CaptchaEnabled           bool
	OIDCEnabled              bool
	OIDCIssuer               string
	OIDCClientID             string
	OIDCClientSecret         string
	OIDCRedirectURI          string
	OIDCScopes               string
	OIDCAutoProvision        bool
	OIDCMatchExistingByEmail bool
	OIDCAllowedEmailDomains  []string
}

func (c *Config) IsProduction() bool {
	return c.AppEnv == EnvProduction
}

func (c *Config) IsDevelopment() bool {
	return c.AppEnv == EnvDevelopment
}

func (c *Config) IsTest() bool {
	return c.AppEnv == EnvTest
}

// Load 从进程环境加载并校验配置。
func Load() (*Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadMigrate 只加载迁移命令所需的数据库连接配置。
// 迁移不依赖 Redis、密钥或其他应用运行参数，支持离线/独立 Job 执行。
func LoadMigrate() (*Config, error) {
	return LoadMigrateFrom(os.LookupEnv)
}

// LoadMigrateFrom 是迁移配置的显式 lookup 入口，只读取并校验 DATABASE_URL。
func LoadMigrateFrom(lookup lookupFunc) (*Config, error) {
	raw, exists := lookup("DATABASE_URL")
	databaseURL := strings.TrimSpace(raw)
	if !exists || databaseURL == "" {
		return nil, errors.New("迁移配置必须设置 DATABASE_URL")
	}
	if !isPostgresURL(databaseURL) {
		return nil, errors.New("DATABASE_URL 必须使用 postgres:// 或 postgresql:// 协议")
	}
	return &Config{DatabaseURL: databaseURL}, nil
}

// LoadFromLookup 允许测试以显式 map 方式验证完整配置矩阵。
func LoadFromLookup(lookup lookupFunc) (*Config, error) {
	appEnv, err := loadAppEnv(lookup)
	if err != nil {
		return nil, err
	}
	debug, err := parseBoolValue(lookup, "DEBUG", true)
	if err != nil {
		return nil, err
	}
	host, err := parseStringValue(lookup, "HOST", "0.0.0.0", false)
	if err != nil {
		return nil, err
	}
	port, err := parseIntValue(lookup, "PORT", 8769)
	if err != nil {
		return nil, err
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("PORT 必须在 1–65535 之间")
	}
	databaseURL, err := parseStringValue(lookup, "DATABASE_URL", defaultDatabaseURL, false)
	if err != nil {
		return nil, err
	}
	if !isPostgresURL(databaseURL) {
		return nil, errors.New("DATABASE_URL 必须使用 postgres:// 或 postgresql:// 协议")
	}
	redisURL, err := loadRedisURL(lookup, appEnv)
	if err != nil {
		return nil, err
	}
	redisPassword, err := parseStringValue(lookup, "REDIS_PASSWORD", "", true)
	if err != nil {
		return nil, err
	}
	secretKey, err := loadSecretKey(lookup, appEnv)
	if err != nil {
		return nil, err
	}
	jwtAlgorithm, err := parseStringValue(lookup, "JWT_ALGORITHM", "HS256", false)
	if err != nil {
		return nil, err
	}
	if jwtAlgorithm != "HS256" {
		return nil, errors.New("JWT_ALGORITHM 仅支持 HS256")
	}
	jwtIssuer, err := parseStringValue(lookup, "JWT_ISSUER", "dvadmin", false)
	if err != nil {
		return nil, err
	}
	accessExpire, err := parseIntValue(lookup, "ACCESS_TOKEN_EXPIRE_MINUTES", 30)
	if err != nil {
		return nil, err
	}
	if accessExpire <= 0 {
		return nil, errors.New("ACCESS_TOKEN_EXPIRE_MINUTES 必须大于 0")
	}
	refreshExpire, err := parseIntValue(lookup, "REFRESH_TOKEN_EXPIRE_DAYS", 7)
	if err != nil {
		return nil, err
	}
	if refreshExpire <= 0 {
		return nil, errors.New("REFRESH_TOKEN_EXPIRE_DAYS 必须大于 0")
	}
	passwordMin, err := parseIntValue(lookup, "PASSWORD_MIN_LENGTH", auth.MinPasswordLength)
	if err != nil {
		return nil, err
	}
	passwordMax, err := parseIntValue(lookup, "PASSWORD_MAX_LENGTH", auth.MaxPasswordLength)
	if err != nil {
		return nil, err
	}
	if err := auth.ValidateBounds(passwordMin, passwordMax); err != nil {
		return nil, err
	}
	defaultPassword, err := parseStringValue(lookup, "DEFAULT_PASSWORD", "", true)
	if err != nil {
		return nil, err
	}
	trustedProxyIPs, err := parseStringValue(lookup, "TRUSTED_PROXY_IPS", "", true)
	if err != nil {
		return nil, err
	}
	corsOrigins, err := loadCORSOrigins(lookup)
	if err != nil {
		return nil, err
	}
	allowedHosts, err := loadAllowedHosts(lookup, appEnv)
	if err != nil {
		return nil, err
	}
	logLevel, err := parseStringValue(lookup, "LOG_LEVEL", "INFO", false)
	if err != nil {
		return nil, err
	}
	logLevel = strings.ToUpper(logLevel)
	if !validLogLevel(logLevel) {
		return nil, fmt.Errorf("LOG_LEVEL 无效: %s", logLevel)
	}
	dbMinConns, err := parseIntValue(lookup, "DB_MIN_CONNS", 1)
	if err != nil {
		return nil, err
	}
	dbMaxConns, err := parseIntValue(lookup, "DB_MAX_CONNS", 10)
	if err != nil {
		return nil, err
	}
	if dbMinConns < 1 || dbMaxConns < dbMinConns {
		return nil, errors.New("DB_MIN_CONNS/DB_MAX_CONNS 必须满足 1 <= min <= max")
	}
	maxUploadSize, err := parseIntValue(lookup, "MAX_UPLOAD_SIZE", defaultMaxUploadSize)
	if err != nil {
		return nil, err
	}
	if maxUploadSize <= 0 {
		return nil, errors.New("MAX_UPLOAD_SIZE 必须为正整数")
	}
	mediaRootDefault := defaultMediaRootDevTest
	if appEnv == EnvProduction {
		mediaRootDefault = defaultMediaRootProd
	}
	mediaRoot, err := parseStringValue(lookup, "MEDIA_ROOT", mediaRootDefault, false)
	if err != nil {
		return nil, err
	}
	captchaEnabled, err := parseBoolValue(lookup, "CAPTCHA_ENABLED", false)
	if err != nil {
		return nil, err
	}
	oidcEnabled, err := parseBoolValue(lookup, "OIDC_ENABLED", false)
	if err != nil {
		return nil, err
	}
	oidcIssuer, err := parseStringValue(lookup, "OIDC_ISSUER", "", true)
	if err != nil {
		return nil, err
	}
	oidcClientID, err := parseStringValue(lookup, "OIDC_CLIENT_ID", "", true)
	if err != nil {
		return nil, err
	}
	oidcClientSecret, err := parseStringValue(lookup, "OIDC_CLIENT_SECRET", "", true)
	if err != nil {
		return nil, err
	}
	oidcRedirectURI, err := parseStringValue(lookup, "OIDC_REDIRECT_URI", "", true)
	if err != nil {
		return nil, err
	}
	oidcScopes, err := parseStringValue(lookup, "OIDC_SCOPES", "openid profile email", true)
	if err != nil {
		return nil, err
	}
	oidcAutoProvision, err := parseBoolValue(lookup, "OIDC_AUTO_PROVISION", true)
	if err != nil {
		return nil, err
	}
	oidcMatchExistingByEmail, err := parseBoolValue(lookup, "OIDC_MATCH_EXISTING_BY_EMAIL", false)
	if err != nil {
		return nil, err
	}
	oidcAllowedEmailDomains, err := loadOIDCAllowedEmailDomains(lookup, oidcEnabled)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		AppEnv:                   appEnv,
		Debug:                    debug,
		Host:                     host,
		Port:                     port,
		DatabaseURL:              databaseURL,
		RedisURL:                 redisURL,
		RedisPassword:            redisPassword,
		SecretKey:                secretKey,
		JWTAlgorithm:             jwtAlgorithm,
		JWTIssuer:                jwtIssuer,
		AccessTokenExpireMinutes: accessExpire,
		RefreshTokenExpireDays:   refreshExpire,
		PasswordMinLength:        passwordMin,
		PasswordMaxLength:        passwordMax,
		DefaultPassword:          defaultPassword,
		TrustedProxyIPs:          trustedProxyIPs,
		AllowedHosts:             allowedHosts,
		CORSAllowedOrigins:       corsOrigins,
		LogLevel:                 logLevel,
		DBMinConns:               int32(dbMinConns),
		DBMaxConns:               int32(dbMaxConns),
		MaxUploadSize:            maxUploadSize,
		MediaRoot:                mediaRoot,
		CaptchaEnabled:           captchaEnabled,
		OIDCEnabled:              oidcEnabled,
		OIDCIssuer:               strings.TrimSpace(oidcIssuer),
		OIDCClientID:             strings.TrimSpace(oidcClientID),
		OIDCClientSecret:         oidcClientSecret,
		OIDCRedirectURI:          strings.TrimSpace(oidcRedirectURI),
		OIDCScopes:               oidcScopes,
		OIDCAutoProvision:        oidcAutoProvision,
		OIDCMatchExistingByEmail: oidcMatchExistingByEmail,
		OIDCAllowedEmailDomains:  oidcAllowedEmailDomains,
	}
	if cfg.OIDCEnabled {
		if err := ValidateOIDCEnabledConfig(cfg, cfg.IsProduction()); err != nil {
			return nil, err
		}
	}
	if cfg.IsProduction() {
		if err := ValidateProductionConfig(cfg); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func loadAppEnv(lookup lookupFunc) (string, error) {
	raw, exists := lookup("APP_ENV")
	if !exists {
		return EnvDevelopment, nil
	}
	return NormalizeAppEnv(raw)
}

func NormalizeAppEnv(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	switch normalized {
	case "dev", "development":
		return EnvDevelopment, nil
	case "test", "testing":
		return EnvTest, nil
	case "pro", "prod", "production":
		return EnvProduction, nil
	default:
		return "", errors.New("APP_ENV 必须是 development、test 或 production 之一")
	}
}

func parseStringValue(lookup lookupFunc, key, fallback string, allowEmpty bool) (string, error) {
	value, exists := lookup(key)
	if !exists {
		return fallback, nil
	}
	if !allowEmpty && strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s 不能为空", key)
	}
	return value, nil
}

func parseIntValue(lookup lookupFunc, key string, fallback int) (int, error) {
	value, exists := lookup(key)
	if !exists {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("%s 必须是整数", key)
	}
	return parsed, nil
}

func parseBoolValue(lookup lookupFunc, key string, fallback bool) (bool, error) {
	value, exists := lookup(key)
	if !exists {
		return fallback, nil
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "t", "true", "yes", "y", "on":
		return true, nil
	case "0", "f", "false", "no", "n", "off":
		return false, nil
	default:
		return false, fmt.Errorf("%s 必须是布尔值", key)
	}
}

func loadRedisURL(lookup lookupFunc, appEnv string) (string, error) {
	value, exists := lookup("REDIS_URL")
	trimmed := strings.TrimSpace(value)
	if appEnv == EnvProduction && (!exists || trimmed == "") {
		return "", errors.New("生产环境必须设置 REDIS_URL")
	}
	if !exists || trimmed == "" {
		value = defaultRedisURL
		trimmed = value
	}
	lowered := strings.ToLower(trimmed)
	if !strings.HasPrefix(lowered, "redis://") && !strings.HasPrefix(lowered, "rediss://") {
		return "", errors.New("REDIS_URL 必须使用 redis:// 或 rediss:// 协议")
	}
	return trimmed, nil
}

func loadSecretKey(lookup lookupFunc, appEnv string) (string, error) {
	value, exists := lookup("SECRET_KEY")
	if exists && strings.TrimSpace(value) != "" {
		return value, nil
	}
	if appEnv == EnvDevelopment {
		return generateTemporarySecretKey()
	}
	return "", errors.New("SECRET_KEY 必须显式提供")
}

func generateTemporarySecretKey() (string, error) {
	buffer := make([]byte, 48)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成临时 SECRET_KEY 失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func loadCORSOrigins(lookup lookupFunc) ([]string, error) {
	raw, exists := lookup("CORS_ALLOWED_ORIGINS")
	if !exists || strings.TrimSpace(raw) == "" {
		raw = defaultCORSAllowedOrigins
	}
	origins := make([]string, 0)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			origins = append(origins, item)
		}
	}
	if len(origins) == 0 {
		return nil, errors.New("CORS_ALLOWED_ORIGINS 不能为空")
	}
	return origins, nil
}

func loadAllowedHosts(lookup lookupFunc, appEnv string) ([]string, error) {
	raw, exists := lookup("ALLOWED_HOSTS")
	trimmed := strings.TrimSpace(raw)
	if appEnv == EnvProduction && (!exists || trimmed == "") {
		return nil, errors.New("生产环境必须设置 ALLOWED_HOSTS")
	}
	if !exists || trimmed == "" {
		raw = defaultAllowedHosts
	}
	hosts := make([]string, 0)
	seen := make(map[string]struct{})
	for _, item := range strings.Split(raw, ",") {
		host := strings.ToLower(strings.TrimSpace(item))
		if host == "" {
			continue
		}
		if strings.Contains(host, "://") || strings.ContainsAny(host, "/\\ \t\r\n") {
			return nil, fmt.Errorf("ALLOWED_HOSTS 包含无效主机: %s", item)
		}
		if _, duplicate := seen[host]; duplicate {
			continue
		}
		seen[host] = struct{}{}
		hosts = append(hosts, host)
	}
	if len(hosts) == 0 {
		return nil, errors.New("ALLOWED_HOSTS 不能为空")
	}
	return hosts, nil
}

func isPostgresURL(value string) bool {
	lowered := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lowered, "postgres://") || strings.HasPrefix(lowered, "postgresql://")
}

func loadOIDCAllowedEmailDomains(lookup lookupFunc, enabled bool) ([]string, error) {
	raw, exists := lookup("OIDC_ALLOWED_EMAIL_DOMAINS")
	if !exists || strings.TrimSpace(raw) == "" {
		return []string{}, nil
	}
	items := splitOIDCSetting(raw)
	domains := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		domain := strings.ToLower(strings.TrimSpace(item))
		if enabled && !validEmailDomain(domain) {
			return nil, fmt.Errorf("OIDC_ALLOWED_EMAIL_DOMAINS 包含无效域名: %s", item)
		}
		if _, exists := seen[domain]; exists {
			continue
		}
		seen[domain] = struct{}{}
		domains = append(domains, domain)
	}
	return domains, nil
}

func splitOIDCSetting(value string) []string {
	parts := oidcSettingSeparator.Split(value, -1)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func validEmailDomain(domain string) bool {
	if domain == "" || len(domain) > 253 {
		return false
	}
	return emailDomainPattern.MatchString(domain)
}

func validLogLevel(value string) bool {
	switch value {
	case "DEBUG", "INFO", "WARN", "WARNING", "ERROR":
		return true
	default:
		return false
	}
}
