package config

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
)

const (
	minSecretKeyLength      = 32
	minSecretKeyUniqueChars = 8
)

var (
	weakSecretKeyFragments = []string{
		"replace-with",
		"replace_with",
		"change-me",
		"change_me",
		"changeme",
		"compose-dev-",
		"change-in-production",
		"your-secret-key",
		"your-generated-secret-key",
	}
	weakSecretKeyPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^secret$`),
		regexp.MustCompile(`(?i)^key$`),
		regexp.MustCompile(`(?i)^test`),
		regexp.MustCompile(`(?i)^dev`),
		regexp.MustCompile(`(?i)^development`),
		regexp.MustCompile(`^\{+$`),
		regexp.MustCompile(`^\[+$`),
	}
	defaultPasswordPlaceholders = []string{
		"replace-with",
		"replace_with",
		"change-me",
		"change_me",
		"changeme",
		"compose-dev-",
	}
	emailDomainPattern   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
	oidcSettingSeparator = regexp.MustCompile(`[\s,]+`)
)

// ValidateProductionConfig 集中执行生产环境 fail-closed 安全校验。
func ValidateProductionConfig(cfg *Config) error {
	if cfg.Debug {
		return errors.New("生产环境不能启用 DEBUG 模式")
	}
	if !isPostgresURL(cfg.DatabaseURL) {
		return errors.New("生产环境 DATABASE_URL 必须为 PostgreSQL 连接串")
	}
	if err := ValidateProductionSecretKey(cfg.SecretKey); err != nil {
		return err
	}
	if err := ValidateProductionDefaultPassword(cfg.DefaultPassword, cfg.PasswordMinLength, cfg.PasswordMaxLength); err != nil {
		return err
	}
	if cfg.JWTAlgorithm != "HS256" {
		return errors.New("生产环境 JWT_ALGORITHM 必须为 HS256")
	}
	if strings.TrimSpace(cfg.RedisURL) == "" || !isRedisURL(cfg.RedisURL) {
		return errors.New("生产环境 REDIS_URL 必须为 redis:// 或 rediss:// 协议")
	}
	for _, origin := range cfg.CORSAllowedOrigins {
		if strings.Contains(origin, "*") {
			return errors.New("生产环境 CORS_ALLOWED_ORIGINS 不允许带凭据通配符 *")
		}
	}
	if err := ValidateProductionMediaRoot(cfg.MediaRoot); err != nil {
		return err
	}
	if err := ValidateProductionAllowedHosts(cfg.AllowedHosts); err != nil {
		return err
	}
	if cfg.OIDCEnabled {
		if err := ValidateOIDCEnabledConfig(cfg, true); err != nil {
			return err
		}
	}
	return nil
}

// ValidateProductionAllowedHosts 要求生产环境显式配置主机白名单且禁止通配符。
func ValidateProductionAllowedHosts(hosts []string) error {
	if len(hosts) == 0 {
		return errors.New("生产环境必须设置 ALLOWED_HOSTS")
	}
	for _, host := range hosts {
		trimmed := strings.TrimSpace(host)
		if trimmed == "" {
			return errors.New("生产环境 ALLOWED_HOSTS 不能包含空主机")
		}
		if strings.Contains(trimmed, "*") {
			return errors.New("生产环境 ALLOWED_HOSTS 不能包含通配符 *")
		}
	}
	return nil
}

// ValidateOIDCEnabledConfig 校验启用单点登录后的配置边界。
// 生产环境要求必填项齐全、issuer/redirect 使用 https，所有环境均拒绝相对地址与 fragment。
func ValidateOIDCEnabledConfig(cfg *Config, production bool) error {
	if cfg == nil || !cfg.OIDCEnabled {
		return nil
	}
	scopes := splitOIDCSetting(cfg.OIDCScopes)
	if !containsSettingValue(scopes, "openid") {
		return errors.New("OIDC_SCOPES 必须包含 openid")
	}
	if production {
		if strings.TrimSpace(cfg.OIDCIssuer) == "" {
			return errors.New("OIDC_ISSUER 未配置")
		}
		if strings.TrimSpace(cfg.OIDCClientID) == "" {
			return errors.New("OIDC_CLIENT_ID 未配置")
		}
		if strings.TrimSpace(cfg.OIDCRedirectURI) == "" {
			return errors.New("OIDC_REDIRECT_URI 未配置")
		}
	}
	if err := validateOIDCEndpointURL("OIDC_ISSUER", cfg.OIDCIssuer, production); err != nil {
		return err
	}
	if err := validateOIDCEndpointURL("OIDC_REDIRECT_URI", cfg.OIDCRedirectURI, production); err != nil {
		return err
	}
	if production && len(cfg.OIDCIssuer) > 255 {
		return errors.New("OIDC_ISSUER 长度不能超过 255 字符")
	}
	return nil
}

func validateOIDCEndpointURL(name, value string, production bool) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%s 必须为绝对 http/https URL", name)
	}
	if parsed.Fragment != "" || strings.Contains(trimmed, "#") {
		return fmt.Errorf("%s 不能包含 fragment", name)
	}
	if production && parsed.Scheme != "https" {
		return fmt.Errorf("%s 在生产环境必须使用 https", name)
	}
	return nil
}

func containsSettingValue(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// ValidateProductionMediaRoot 要求生产媒体目录为绝对路径且不含未解析的 .. 路径段。
func ValidateProductionMediaRoot(mediaRoot string) error {
	if strings.TrimSpace(mediaRoot) == "" || !filepath.IsAbs(mediaRoot) {
		return errors.New("生产环境 MEDIA_ROOT 必须为绝对路径")
	}
	for _, segment := range strings.FieldsFunc(mediaRoot, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if segment == ".." {
			return errors.New("生产环境 MEDIA_ROOT 不能包含未解析的 .. 路径段")
		}
	}
	return nil
}

func ValidateProductionSecretKey(secretKey string) error {
	candidate := strings.TrimSpace(secretKey)
	if candidate == "" {
		return errors.New("生产环境必须设置 SECRET_KEY")
	}
	if len(candidate) < minSecretKeyLength {
		return fmt.Errorf("生产环境 SECRET_KEY 长度必须至少 %d 字符", minSecretKeyLength)
	}
	normalized := strings.ToLower(candidate)
	for _, fragment := range weakSecretKeyFragments {
		if strings.Contains(normalized, fragment) {
			return errors.New("生产环境 SECRET_KEY 不能使用默认或弱密钥模式")
		}
	}
	for _, pattern := range weakSecretKeyPatterns {
		if pattern.MatchString(candidate) {
			return errors.New("生产环境 SECRET_KEY 不能使用默认或弱密钥模式")
		}
	}
	unique := make(map[rune]struct{})
	for _, char := range candidate {
		unique[char] = struct{}{}
	}
	if len(unique) < minSecretKeyUniqueChars {
		return fmt.Errorf("生产环境 SECRET_KEY 字符多样性不足，仅包含 %d 种不同字符", len(unique))
	}
	return nil
}

func ValidateProductionDefaultPassword(password string, minLength, maxLength int) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("生产环境必须设置 DEFAULT_PASSWORD")
	}
	normalized := strings.ToLower(strings.TrimSpace(password))
	for _, placeholder := range defaultPasswordPlaceholders {
		if strings.Contains(normalized, placeholder) {
			return errors.New("生产环境 DEFAULT_PASSWORD 不能使用模板占位值")
		}
	}
	if err := auth.ValidateNewPassword(password, minLength, maxLength); err != nil {
		return fmt.Errorf("生产环境 DEFAULT_PASSWORD 不符合密码策略: %w", err)
	}
	return nil
}

func isRedisURL(value string) bool {
	lowered := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lowered, "redis://") || strings.HasPrefix(lowered, "rediss://")
}
