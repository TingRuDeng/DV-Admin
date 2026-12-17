package auth

import (
	"errors"
	"net/http"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

const (
	messageAccessTokenMissing = "未提供认证令牌"
	messageAccessTokenInvalid = "无效的访问令牌"
)

// RequireAuth 校验 Bearer 令牌并将认证上下文写入请求。
func RequireAuth(authenticator TokenAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if authenticator == nil {
				WriteAuthError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenInvalid))
				return
			}
			authContext, err := authenticator.Authenticate(r.Context(), r.Header.Get("Authorization"))
			if err != nil {
				WriteAuthError(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithAuthContext(r.Context(), authContext)))
		})
	}
}

// RequirePerm 在已认证请求上校验权限码；权限判定失败时按 fail-closed 处理。
func RequirePerm(evaluator PermissionEvaluator, perm string) func(http.Handler) http.Handler {
	guard := PermissionMiddleware{Evaluator: evaluator}
	return guard.RequirePerm(perm)
}

// PermissionMiddleware 暴露方法式权限中间件构造入口，便于路由分组复用。
type PermissionMiddleware struct {
	Evaluator PermissionEvaluator
}

func (m PermissionMiddleware) RequirePerm(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authContext, ok := CurrentAuth(r.Context())
			if !ok {
				WriteAuthError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
				return
			}
			if m.Evaluator == nil {
				WriteAuthError(w, httpapi.NewAPIError(500, 500, "服务器内部错误"))
				return
			}
			allowed, err := m.Evaluator.HasPermission(r.Context(), authContext.Principal, perm)
			if err != nil {
				var apiError *httpapi.APIError
				if errors.As(err, &apiError) {
					httpapi.WriteAPIError(w, apiError)
					return
				}
				httpapi.WriteError(w, http.StatusInternalServerError, 500, "服务器内部错误")
				return
			}
			if !allowed {
				httpapi.WriteError(w, http.StatusForbidden, httpapi.CodePermissionDenied, "缺少权限: "+perm)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// WriteAuthError 统一输出认证中间件错误信封。
func WriteAuthError(w http.ResponseWriter, err error) {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		httpapi.WriteAPIError(w, apiError)
		return
	}
	httpapi.WriteError(w, http.StatusInternalServerError, 500, "服务器内部错误")
}
