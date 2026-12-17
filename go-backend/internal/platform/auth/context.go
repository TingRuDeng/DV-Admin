package auth

import (
	"context"
	"time"
)

// Principal 是平台层可安全跨模块传递的已认证用户快照。
// 业务模块通过它获取身份与基础资料，不反向依赖具体认证模块模型。
type Principal struct {
	ID          int32
	Username    string
	Name        string
	Email       *string
	Mobile      *string
	Avatar      string
	Gender      int32
	IsActive    int32
	IsSuperuser bool
	IsStaff     bool
	DeptID      *int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AuthContext 保存一次请求认证得到的用户与令牌解析结果。
type AuthContext struct {
	Principal Principal
	Token     ParsedToken
}

type authContextKey struct{}

func WithAuthContext(ctx context.Context, authContext AuthContext) context.Context {
	return context.WithValue(ctx, authContextKey{}, authContext)
}

func CurrentAuth(ctx context.Context) (AuthContext, bool) {
	value, ok := ctx.Value(authContextKey{}).(AuthContext)
	return value, ok
}

func CurrentPrincipal(ctx context.Context) (Principal, bool) {
	value, ok := ctx.Value(authContextKey{}).(AuthContext)
	if !ok {
		return Principal{}, false
	}
	return value.Principal, true
}

// TokenAuthenticator 将 Authorization 头解析为平台认证上下文。
type TokenAuthenticator interface {
	Authenticate(ctx context.Context, authorizationHeader string) (AuthContext, error)
}

// PermissionEvaluator 判断操作者是否拥有指定权限码。
type PermissionEvaluator interface {
	HasPermission(ctx context.Context, principal Principal, permission string) (bool, error)
}
