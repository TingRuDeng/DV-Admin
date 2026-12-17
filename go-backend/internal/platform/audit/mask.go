package audit

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"unicode"
)

var sensitiveKeywords = []string{
	"password",
	"passwd",
	"token",
	"secret",
	"authorization",
	"cookie",
	"apikey",
	"accesskey",
	"privatekey",
	"clientsecret",
	"key",
}

var reservedContextKeys = map[string]struct{}{
	"pathParams":      {},
	"query":           {},
	"body":            {},
	"selectedHeaders": {},
	"fileMeta":        {},
	"changedFields":   {},
	"bodyHash":        {},
	"bodyCapture":     {},
	"objectType":      {},
	"objectId":        {},
	"truncated":       {},
}

var priorityContextKeys = []string{
	"objectType",
	"objectId",
	"bodyHash",
	"bodyCapture",
	"pathParams",
	"changedFields",
	"batchCount",
	"batchIds",
	"processedCount",
	"successCount",
	"failedCount",
	"failureCodes",
}

var selectedHeaders = map[string]string{
	"content-type":    "content-type",
	"accept":          "accept",
	"user-agent":      "user-agent",
	"x-request-id":    "x-request-id",
	"x-forwarded-for": "x-forwarded-for",
	"referer":         "referer",
}

func isReservedContextKey(key string) bool {
	_, reserved := reservedContextKeys[key]
	return reserved
}

func normalizeSensitiveKey(key string) string {
	var builder strings.Builder
	for _, char := range strings.ToLower(key) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

func isSensitiveKey(key string) bool {
	normalized := normalizeSensitiveKey(key)
	if normalized == "state" {
		return true
	}
	for _, keyword := range sensitiveKeywords {
		if strings.Contains(normalized, keyword) {
			return true
		}
	}
	return false
}

// MaskSensitiveData 递归掩码敏感键，覆盖 JSON、query、路径参数、Header 与响应体。
func MaskSensitiveData(data any) any {
	return maskSensitiveData(data, 0)
}

func maskSensitiveData(data any, depth int) any {
	if depth > MaxContextDepth {
		return "***MAX_DEPTH***"
	}
	switch typed := data.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, value := range typed {
			if isSensitiveKey(key) {
				result[key] = "******"
				continue
			}
			result[key] = maskSensitiveData(value, depth+1)
		}
		return result
	case map[string]string:
		result := make(map[string]any, len(typed))
		for key, value := range typed {
			if isSensitiveKey(key) {
				result[key] = "******"
				continue
			}
			result[key] = value
		}
		return result
	case []any:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, maskSensitiveData(item, depth+1))
		}
		return result
	case []string:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, item)
		}
		return result
	case map[string][]string:
		result := make(map[string]any, len(typed))
		for key, values := range typed {
			if isSensitiveKey(key) {
				result[key] = "******"
				continue
			}
			if len(values) == 1 {
				result[key] = values[0]
			} else {
				items := make([]any, 0, len(values))
				for _, item := range values {
					items = append(items, item)
				}
				result[key] = items
			}
		}
		return result
	case string, bool, nil, json.Number:
		return typed
	case float64, float32, int, int32, int64, uint, uint32, uint64:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

func toCamel(value string) string {
	parts := strings.Split(value, "_")
	if len(parts) == 1 {
		return value
	}
	var builder strings.Builder
	builder.WriteString(parts[0])
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		builder.WriteString(string(runes))
	}
	return builder.String()
}

// GetChangedFields 将字段名统一为 camelCase，并限制数量与长度。
func GetChangedFields(value any) []string {
	if value == nil {
		return []string{}
	}
	var fields []string
	switch typed := value.(type) {
	case []string:
		fields = typed
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				fields = append(fields, text)
			}
		}
	case map[string]any:
		for key := range typed {
			fields = append(fields, key)
		}
	default:
		return []string{}
	}
	if len(fields) > 100 {
		fields = fields[:100]
	}
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		normalized := toCamel(strings.TrimSpace(field))
		if len(normalized) > 100 {
			normalized = normalized[:100]
		}
		if normalized != "" {
			result = append(result, normalized)
		}
	}
	return result
}

// queryValues 将 URL 查询或表单值转换为脱敏后的 camelCase 结构。
func queryValues(values url.Values) map[string]any {
	if len(values) == 0 {
		return map[string]any{}
	}
	grouped := make(map[string][]string, len(values))
	for key, items := range values {
		grouped[toCamel(key)] = append(grouped[toCamel(key)], items...)
	}
	masked := maskSensitiveData(grouped, 0)
	result, ok := masked.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return result
}

// SerializeQueryParams 将查询参数序列化为脱敏后的紧凑 JSON。
func SerializeQueryParams(values url.Values) string {
	converted := queryValues(values)
	if len(converted) == 0 {
		return ""
	}
	encoded, err := encodeCompactJSON(converted)
	if err != nil {
		return ""
	}
	return encoded
}

func encodeCompactJSON(value any) (string, error) {
	var builder strings.Builder
	encoder := json.NewEncoder(&builder)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(builder.String(), "\n"), nil
}

func sanitizeSelectedHeader(name, value string) string {
	switch name {
	case "referer":
		return maskReferer(value)
	case "x-forwarded-for":
		return maskForwardedFor(value)
	default:
		return value
	}
}

func maskQueryLikeComponent(value string) string {
	var builder strings.Builder
	for _, segment := range splitKeepingSeparators(value) {
		if segment == "&" || segment == ";" {
			builder.WriteString(segment)
			continue
		}
		if segment == "" {
			continue
		}
		key, _, hasValue := strings.Cut(segment, "=")
		if hasValue {
			builder.WriteString(key)
			builder.WriteString("=******")
		} else {
			builder.WriteString("******")
		}
	}
	return builder.String()
}

func splitKeepingSeparators(value string) []string {
	result := make([]string, 0)
	start := 0
	for index, char := range value {
		if char == '&' || char == ';' {
			if index > start {
				result = append(result, value[start:index])
			}
			result = append(result, string(char))
			start = index + 1
		}
	}
	if start < len(value) {
		result = append(result, value[start:])
	}
	return result
}

func maskReferer(value string) string {
	beforeFragment, fragment, hasFragment := strings.Cut(value, "#")
	if path, query, hasQuery := strings.Cut(beforeFragment, "?"); hasQuery {
		beforeFragment = path + "?" + maskQueryLikeComponent(query)
	}
	schemeIndex := strings.Index(beforeFragment, "://")
	if schemeIndex >= 0 {
		prefix := beforeFragment[:schemeIndex+3]
		rest := beforeFragment[schemeIndex+3:]
		authorityEnd := strings.IndexAny(rest, "/?#")
		authority := rest
		suffix := ""
		if authorityEnd >= 0 {
			authority = rest[:authorityEnd]
			suffix = rest[authorityEnd:]
		}
		if atIndex := strings.LastIndex(authority, "@"); atIndex >= 0 {
			userInfo := authority[:atIndex]
			host := authority[atIndex+1:]
			username, _, hasPassword := strings.Cut(userInfo, ":")
			if hasPassword {
				userInfo = username + ":******"
			} else {
				userInfo = username + ":******"
			}
			beforeFragment = prefix + userInfo + "@" + host + suffix
		}
	}
	if hasFragment {
		return beforeFragment + "#" + maskQueryLikeComponent(fragment)
	}
	return beforeFragment
}

func maskForwardedFor(value string) string {
	parts := strings.Split(value, ",")
	masked := make([]string, 0, len(parts))
	for _, part := range parts {
		candidate := strings.TrimSpace(part)
		if net.ParseIP(candidate) == nil {
			masked = append(masked, "******")
		} else {
			masked = append(masked, candidate)
		}
	}
	return strings.Join(masked, ", ")
}

func trimValue(value any, stringLimit, itemLimit, depth int, priorityKeys []string) any {
	if depth > MaxContextDepth {
		return "***MAX_DEPTH***"
	}
	switch typed := value.(type) {
	case string:
		if len(typed) <= stringLimit {
			return typed
		}
		return typed[:stringLimit] + "...[TRUNCATED]"
	case map[string]any:
		type pair struct {
			key   string
			value any
		}
		pairs := make([]pair, 0, len(typed))
		if depth == 0 && len(priorityKeys) > 0 {
			prioritySet := make(map[string]struct{}, len(priorityKeys))
			for _, key := range priorityKeys {
				prioritySet[key] = struct{}{}
			}
			for _, key := range priorityKeys {
				if value, exists := typed[key]; exists {
					pairs = append(pairs, pair{key: key, value: value})
				}
			}
			for key, value := range typed {
				if _, priority := prioritySet[key]; priority {
					continue
				}
				if len(pairs) >= len(priorityKeys)+itemLimit {
					break
				}
				pairs = append(pairs, pair{key: key, value: value})
			}
		} else {
			for key, value := range typed {
				if len(pairs) >= itemLimit {
					break
				}
				pairs = append(pairs, pair{key: key, value: value})
			}
		}
		result := make(map[string]any, len(pairs)+1)
		for _, item := range pairs {
			result[item.key] = trimValue(item.value, stringLimit, itemLimit, depth+1, nil)
		}
		if len(pairs) < len(typed) {
			result["_truncated"] = true
		}
		return result
	case []any:
		limit := itemLimit
		if len(typed) < limit {
			limit = len(typed)
		}
		result := make([]any, 0, limit+1)
		for _, item := range typed[:limit] {
			result = append(result, trimValue(item, stringLimit, itemLimit, depth+1, nil))
		}
		if len(typed) > limit {
			result = append(result, "...[TRUNCATED]")
		}
		return result
	default:
		return value
	}
}

// LimitRequestContext 将结构化上下文限制在固定字节上限内并显式标记截断。
func LimitRequestContext(context map[string]any) map[string]any {
	original := make(map[string]any, len(context)+1)
	for key, value := range context {
		original[key] = value
	}
	truncated := false
	if value, exists := original["truncated"].(bool); exists {
		truncated = value
	}
	original["truncated"] = truncated
	if encoded, err := encodeCompactJSON(original); err == nil && len(encoded) <= MaxRequestContextBytes {
		return original
	}
	budgets := [][2]int{
		{2048, 100},
		{1024, 50},
		{512, 25},
		{256, 10},
		{128, 5},
		{32, 2},
		{8, 1},
	}
	for _, budget := range budgets {
		candidate, ok := trimValue(original, budget[0], budget[1], 0, priorityContextKeys).(map[string]any)
		if !ok {
			continue
		}
		candidate["truncated"] = true
		if encoded, err := encodeCompactJSON(candidate); err == nil && len(encoded) <= MaxRequestContextBytes {
			return candidate
		}
	}
	minimal := map[string]any{"truncated": true}
	for _, key := range priorityContextKeys {
		if value, exists := original[key]; exists {
			minimal[key] = trimValue(value, 64, 5, 0, nil)
		}
	}
	if encoded, err := encodeCompactJSON(minimal); err == nil && len(encoded) <= MaxRequestContextBytes {
		return minimal
	}
	final := map[string]any{"truncated": true}
	for _, key := range priorityContextKeys {
		if value, exists := original[key]; exists {
			candidate := make(map[string]any, len(final)+1)
			for existingKey, existingValue := range final {
				candidate[existingKey] = existingValue
			}
			candidate[key] = trimValue(value, 8, 1, 0, nil)
			if encoded, err := encodeCompactJSON(candidate); err == nil && len(encoded) <= MaxRequestContextBytes {
				final = candidate
			}
		}
	}
	return final
}
