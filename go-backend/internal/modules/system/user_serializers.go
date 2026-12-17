package system

import (
	"context"
	"errors"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
)

func effectiveActor(actor *auth.Principal, boundary *GrantBoundary) *auth.Principal {
	if actor == nil {
		return nil
	}
	if boundary != nil && boundary.policy != nil {
		fresh := boundary.Actor()
		return &fresh
	}
	return actor
}

func (s *Service) canViewPlainUserFields(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (bool, error) {
	if actor == nil {
		// 与 FastAPI field_permission 的 default_when_anonymous=True 对齐。
		return true, nil
	}
	return s.fieldPermissions.WithDBTX(db).CanViewPlainFields(
		ctx,
		*actor,
		UserFieldPlainPermission,
	)
}

func (s *Service) canWriteSensitiveFields(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (bool, error) {
	if actor == nil {
		return true, nil
	}
	return s.fieldPermissions.WithDBTX(db).CanWriteSensitiveUserFields(ctx, *actor)
}

func (s *Service) serializeUser(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	user sqlcgen.SystemUser,
	canViewPlain *bool,
) (UserOut, error) {
	queries := sqlcgen.New(db)
	var deptName *string
	if user.DeptID != nil {
		row, err := queries.GetDepartmentByID(ctx, *user.DeptID)
		if err == nil {
			name := row.Name
			deptName = &name
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return UserOut{}, err
		}
	}
	roleRows, err := queries.ListUserRolesWithNamesByUserIDs(ctx, []int32{user.ID})
	if err != nil {
		return UserOut{}, err
	}
	roleIDs := make([]int32, 0, len(roleRows))
	roleNames := make([]string, 0, len(roleRows))
	for _, row := range roleRows {
		roleIDs = append(roleIDs, row.ID)
		roleNames = append(roleNames, row.Name)
	}
	viewPlain := canViewPlain
	if viewPlain == nil {
		value, err := s.canViewPlainUserFields(ctx, db, actor)
		if err != nil {
			return UserOut{}, err
		}
		viewPlain = &value
	}
	email, mobile := visibleContactFields(user.Email, user.Mobile, *viewPlain)
	return UserOut{
		ID:        user.ID,
		Username:  user.Username,
		Name:      user.Name,
		Email:     email,
		Mobile:    mobile,
		Avatar:    user.Avatar,
		Gender:    user.Gender,
		IsActive:  user.IsActive,
		DeptID:    user.DeptID,
		DeptName:  deptName,
		Roles:     roleIDs,
		RoleNames: strings.Join(roleNames, ","),
		CreatedAt: timestampValue(user.CreatedAt),
		UpdatedAt: timestampValue(user.UpdatedAt),
	}, nil
}

func (s *Service) serializeUsersPage(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	users []sqlcgen.SystemUser,
) ([]UserOut, error) {
	if len(users) == 0 {
		return make([]UserOut, 0), nil
	}
	queries := sqlcgen.New(db)
	deptIDs := make([]int32, 0)
	userIDs := make([]int32, 0, len(users))
	seenDepts := make(map[int32]struct{})
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
		if user.DeptID != nil {
			if _, exists := seenDepts[*user.DeptID]; !exists {
				seenDepts[*user.DeptID] = struct{}{}
				deptIDs = append(deptIDs, *user.DeptID)
			}
		}
	}
	deptNames := make(map[int32]string)
	if len(deptIDs) > 0 {
		rows, err := queries.ListDepartmentNamesByIDs(ctx, deptIDs)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			deptNames[row.ID] = row.Name
		}
	}
	roleIDsByUser := make(map[int32][]int32)
	roleNamesByUser := make(map[int32][]string)
	roleRows, err := queries.ListUserRolesWithNamesByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range roleRows {
		roleIDsByUser[row.UsersID] = append(roleIDsByUser[row.UsersID], row.ID)
		roleNamesByUser[row.UsersID] = append(roleNamesByUser[row.UsersID], row.Name)
	}
	canViewPlain, err := s.canViewPlainUserFields(ctx, db, actor)
	if err != nil {
		return nil, err
	}
	list := make([]UserOut, 0, len(users))
	for _, user := range users {
		var deptName *string
		if user.DeptID != nil {
			if name, ok := deptNames[*user.DeptID]; ok {
				value := name
				deptName = &value
			}
		}
		email, mobile := visibleContactFields(user.Email, user.Mobile, canViewPlain)
		roleIDs := roleIDsByUser[user.ID]
		if roleIDs == nil {
			roleIDs = []int32{}
		}
		list = append(list, UserOut{
			ID:        user.ID,
			Username:  user.Username,
			Name:      user.Name,
			Email:     email,
			Mobile:    mobile,
			Avatar:    user.Avatar,
			Gender:    user.Gender,
			IsActive:  user.IsActive,
			DeptID:    user.DeptID,
			DeptName:  deptName,
			Roles:     roleIDs,
			RoleNames: strings.Join(roleNamesByUser[user.ID], ","),
			CreatedAt: timestampValue(user.CreatedAt),
			UpdatedAt: timestampValue(user.UpdatedAt),
		})
	}
	return list, nil
}
