package oauth

import (
	"context"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
)

// Authenticator 将 OAuth Service 的对令牌认证结果适配为平台 auth 接口。
type Authenticator struct {
	service *Service
}

func NewAuthenticator(service *Service) *Authenticator {
	return &Authenticator{service: service}
}

func (a *Authenticator) Authenticate(ctx context.Context, authorizationHeader string) (auth.AuthContext, error) {
	user, token, err := a.service.Authenticate(ctx, authorizationHeader)
	if err != nil {
		return auth.AuthContext{}, err
	}
	return auth.AuthContext{
		Principal: PrincipalFromUser(user),
		Token:     token,
	}, nil
}

// PrincipalFromUser 将认证模块用户快照转换为平台 Principal。
func PrincipalFromUser(user User) auth.Principal {
	return auth.Principal{
		ID:          user.ID,
		Username:    user.Username,
		Name:        user.Name,
		Email:       user.Email,
		Mobile:      user.Mobile,
		Avatar:      user.Avatar,
		Gender:      user.Gender,
		IsActive:    user.IsActive,
		IsSuperuser: user.IsSuperuser,
		IsStaff:     user.IsStaff,
		DeptID:      user.DeptID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
	}
}

// UserFromPrincipal 将平台 Principal 还原为认证模块用户快照，供既有服务方法复用。
func UserFromPrincipal(principal auth.Principal) User {
	return User{
		ID:          principal.ID,
		Username:    principal.Username,
		Name:        principal.Name,
		Email:       principal.Email,
		Mobile:      principal.Mobile,
		Avatar:      principal.Avatar,
		Gender:      principal.Gender,
		IsActive:    principal.IsActive,
		IsSuperuser: principal.IsSuperuser,
		IsStaff:     principal.IsStaff,
		DeptID:      principal.DeptID,
		CreatedAt:   principal.CreatedAt,
		UpdatedAt:   principal.UpdatedAt,
	}
}
