package system

import (
	"context"
	"strings"
	"unicode"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
)

const (
	UserFieldPlainPermission     = "system:users:field:plain"
	UserFieldWritePermission     = "system:users:field:write"
	LogFieldPlainPermission      = "system:logs:field:plain"
	NoticeTargetWritePermission  = "system:notices:target:write"
	NoticeTargetPlainPermission  = "system:notices:target:plain"
	NoticeContentPlainPermission = "system:notices:content:plain"
	MaskedText                   = "[已脱敏]"
)

var (
	logContextValueKeys   = []string{"body", "query", "pathParams", "path_params"}
	safeLogContextHeaders = map[string]struct{}{
		"content-type": {},
		"accept":       {},
		"user-agent":   {},
		"x-request-id": {},
	}
)

// FieldPermissionChecker 基于数据库最新权限快照判定字段级权限。
type FieldPermissionChecker struct {
	db sqlcgen.DBTX
}

func NewFieldPermissionChecker(db sqlcgen.DBTX) *FieldPermissionChecker {
	return &FieldPermissionChecker{db: db}
}

func (c *FieldPermissionChecker) WithDBTX(db sqlcgen.DBTX) *FieldPermissionChecker {
	return &FieldPermissionChecker{db: db}
}

func (c *FieldPermissionChecker) permissionSet(
	ctx context.Context,
	principal auth.Principal,
) (map[string]struct{}, bool, error) {
	if principal.IsSuperuser {
		return nil, true, nil
	}
	rows, err := sqlcgen.New(c.db).ListAccessPermissionCodes(ctx, principal.ID)
	if err != nil {
		return nil, false, err
	}
	permissions := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row != nil && *row != "" {
			permissions[*row] = struct{}{}
		}
	}
	return permissions, false, nil
}

func (c *FieldPermissionChecker) CanViewPlainFields(
	ctx context.Context,
	principal auth.Principal,
	permissionCode string,
) (bool, error) {
	permissions, superuser, err := c.permissionSet(ctx, principal)
	if err != nil {
		return false, err
	}
	if superuser {
		return true, nil
	}
	_, ok := permissions[permissionCode]
	return ok, nil
}

// HasPermission 判断操作者是否拥有指定权限码，超管始终返回 true。
func (c *FieldPermissionChecker) HasPermission(
	ctx context.Context,
	principal auth.Principal,
	permissionCode string,
) (bool, error) {
	permissions, superuser, err := c.permissionSet(ctx, principal)
	if err != nil {
		return false, err
	}
	if superuser {
		return true, nil
	}
	_, ok := permissions[permissionCode]
	return ok, nil
}

func (c *FieldPermissionChecker) CanWriteSensitiveUserFields(
	ctx context.Context,
	principal auth.Principal,
) (bool, error) {
	permissions, superuser, err := c.permissionSet(ctx, principal)
	if err != nil {
		return false, err
	}
	if superuser {
		return true, nil
	}
	_, ok := permissions[UserFieldWritePermission]
	return ok, nil
}

func hasSensitiveUserWrite(email, mobile *string) bool {
	return anyNonEmpty(email) || anyNonEmpty(mobile)
}

func anyNonEmpty(value *string) bool {
	return value != nil && *value != ""
}

// isMaskedSensitiveValue 识别从读取响应回传的掩码值，避免被重新写入数据库。
func isMaskedSensitiveValue(value *string) bool {
	if value == nil || *value == "" {
		return false
	}
	text := *value
	if text == MaskedText || strings.Contains(text, "****") {
		return true
	}
	local, _, found := strings.Cut(text, "@")
	return found && strings.Contains(local, "*")
}

func maskMobile(value *string) *string {
	if value == nil || *value == "" {
		return value
	}
	text := *value
	if len(text) < 7 || len(text) > 15 {
		masked := MaskedText
		return &masked
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			masked := MaskedText
			return &masked
		}
	}
	masked := text[:3] + "****" + text[len(text)-4:]
	return &masked
}

func hasWhitespaceOrControl(value string) bool {
	for _, character := range value {
		if unicode.IsSpace(character) || unicode.IsControl(character) {
			return true
		}
	}
	return false
}

func maskEmail(value *string) *string {
	if value == nil || *value == "" {
		return value
	}
	text := *value
	if strings.Count(text, "@") != 1 {
		masked := MaskedText
		return &masked
	}
	local, domain, found := strings.Cut(text, "@")
	if !found || local == "" || domain == "" {
		masked := MaskedText
		return &masked
	}
	if hasWhitespaceOrControl(local) || hasWhitespaceOrControl(domain) {
		masked := MaskedText
		return &masked
	}
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") ||
		strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		masked := MaskedText
		return &masked
	}
	localRunes := []rune(local)
	stars := len(localRunes) - 1
	if stars < 1 {
		stars = 1
	}
	masked := string(localRunes[0]) + strings.Repeat("*", stars) + "@" + domain
	return &masked
}

func MaskIP(value *string) *string {
	return maskIP(value)
}

func maskIP(value *string) *string {
	if value == nil || *value == "" {
		return value
	}
	parts := strings.Split(*value, ".")
	if len(parts) != 4 {
		masked := MaskedText
		return &masked
	}
	for _, part := range parts {
		if part == "" {
			masked := MaskedText
			return &masked
		}
	}
	masked := strings.Join(append(parts[:3:3], "*"), ".")
	return &masked
}

func MaskPayload(value *string) *string {
	return maskPayload(value)
}

func maskPayload(value *string) *string {
	if value == nil || *value == "" {
		return value
	}
	masked := MaskedText
	return &masked
}

func visibleContactFields(
	email, mobile *string,
	canViewPlain bool,
) (*string, *string) {
	if canViewPlain {
		return email, mobile
	}
	return maskEmail(email), maskMobile(mobile)
}

func MaskLogRequestContext(value map[string]any) map[string]any {
	return maskLogRequestContext(value)
}

func maskLogRequestContext(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	context := make(map[string]any, len(value))
	for key, item := range value {
		context[key] = item
	}
	for _, key := range logContextValueKeys {
		item, exists := context[key]
		if !exists || item == nil {
			continue
		}
		switch typed := item.(type) {
		case string:
			if typed != "" {
				context[key] = MaskedText
			}
		case []any:
			if len(typed) > 0 {
				context[key] = MaskedText
			}
		case map[string]any:
			if len(typed) > 0 {
				context[key] = MaskedText
			}
		default:
			context[key] = MaskedText
		}
	}
	if headers, ok := context["selectedHeaders"].(map[string]any); ok {
		selected := make(map[string]any, len(headers))
		for key, headerValue := range headers {
			if _, safe := safeLogContextHeaders[strings.ToLower(key)]; safe {
				selected[key] = headerValue
			} else {
				selected[key] = MaskedText
			}
		}
		context["selectedHeaders"] = selected
	}
	return context
}
