package httpapi

import (
	"net"
	"net/http"
	"strings"
)

// AllowedHosts 仅放行白名单内请求 Host，防止 Host 头伪造进入业务处理。
func AllowedHosts(hosts []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		normalized := normalizeAllowedHost(host)
		if normalized != "" {
			allowed[normalized] = struct{}{}
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestHost := strings.ToLower(requestHostname(r.Host))
			if _, ok := allowed[requestHost]; !ok {
				WriteError(w, http.StatusBadRequest, http.StatusBadRequest, "非法 Host 请求头")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func normalizeAllowedHost(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		return strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
	}
	return trimmed
}

// requestHostname 去掉可选端口并还原 IPv6 方括号形式。
func requestHostname(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "[") {
		if end := strings.Index(trimmed, "]"); end > 0 {
			return trimmed[1:end]
		}
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		return strings.TrimSuffix(host, ".")
	}
	return strings.TrimSuffix(trimmed, ".")
}
