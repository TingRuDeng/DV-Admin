package system

import (
	"context"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
)

func (s *Service) ListUsers(
	ctx context.Context,
	actor *auth.Principal,
	params UserPageParams,
) (PageResult[UserOut], error) {
	params.Actor = actor
	total, rows, err := s.queryUserPage(ctx, s.pool, params)
	if err != nil {
		return PageResult[UserOut]{}, err
	}
	list, err := s.serializeUsersPage(ctx, s.pool, actor, rows)
	if err != nil {
		return PageResult[UserOut]{}, err
	}
	return newPageResult(total, params.Page, params.PageSize, list), nil
}

func (s *Service) GetUserForm(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
) (UserOut, error) {
	user, err := s.getScopedUser(ctx, s.pool, actor, userID, false)
	if err != nil {
		return UserOut{}, err
	}
	return s.serializeUser(ctx, s.pool, actor, user, nil)
}

func (s *Service) ListUserOptions(
	ctx context.Context,
	actor *auth.Principal,
) ([]UserOption, error) {
	users, err := s.listScopedActiveUserOptions(ctx, s.pool, actor)
	if err != nil {
		return nil, err
	}
	options := make([]UserOption, 0, len(users))
	for _, user := range users {
		label := user.Name
		if label == "" {
			label = user.Username
		}
		options = append(options, UserOption{
			ID:                 user.ID,
			Value:              user.ID,
			Label:              label,
			Username:           user.Username,
			NamePinyin:         user.NamePinyin,
			NamePinyinInitials: user.NamePinyinInitials,
		})
	}
	return options, nil
}

func (s *Service) GetUserPermissions(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
) (UserPermissionsResponse, error) {
	user, err := s.getScopedUser(ctx, s.pool, actor, userID, false)
	if err != nil {
		return UserPermissionsResponse{}, err
	}
	var ids []int32
	if user.IsSuperuser {
		ids, err = s.queries.ListAllPermissionIDs(ctx)
	} else {
		ids, err = s.queries.ListUserRolePermissionIDs(ctx, userID)
	}
	if err != nil {
		return UserPermissionsResponse{}, err
	}
	if ids == nil {
		ids = []int32{}
	}
	return UserPermissionsResponse{Results: ids}, nil
}
