package system

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5"
)

type UserCreateInput struct {
	Username string
	Password *string
	Name     *string
	Email    *string
	Mobile   *string
	Gender   int32
	IsActive int32
	DeptID   *int32
	Avatar   *string
	RoleIDs  []int32
}

type UserUpdateInput struct {
	Name     *string
	Email    *string
	Mobile   *string
	Gender   *int32
	IsActive *int32
	DeptID   *int32
	RoleIDs  *[]int32
	Avatar   *string
}

type UserPartialUpdateInput struct {
	IsActive int32
}

type UserResetPasswordInput struct {
	Password *string
}

func (s *Service) validateSensitiveUserWrite(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	email *string,
	mobile *string,
) error {
	if !hasSensitiveUserWrite(email, mobile) {
		return nil
	}
	canWrite, err := s.canWriteSensitiveFields(ctx, db, actor)
	if err != nil {
		return err
	}
	if !canWrite {
		return validationError("缺少字段写入权限，不能写入手机号或邮箱")
	}
	if isMaskedSensitiveValue(email) || isMaskedSensitiveValue(mobile) {
		return validationError("不能提交脱敏后的敏感字段")
	}
	return nil
}

func (s *Service) validateDepartmentWrite(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	deptID *int32,
) error {
	if actor == nil {
		return nil
	}
	canManage, err := s.scopes.WithDBTX(db).CanManageUserDepartment(
		ctx,
		actor.ID,
		actor.IsSuperuser,
		deptID,
	)
	if err != nil {
		return err
	}
	if !canManage {
		return validationError("目标部门超出当前用户数据范围")
	}
	return nil
}

func (s *Service) resolveRolesForWrite(
	ctx context.Context,
	queries *sqlcgen.Queries,
	roleIDs []int32,
) ([]int32, error) {
	uniqueIDs := uniqueSortedIDs(roleIDs)
	if len(uniqueIDs) == 0 {
		return []int32{}, nil
	}
	rows, err := queries.LockRolesByIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, err
	}
	if len(rows) != len(uniqueIDs) {
		return nil, validationError("角色不存在")
	}
	return uniqueIDs, nil
}

func (s *Service) hashPasswordForWrite(password string) (string, error) {
	if err := auth.ValidateNewPassword(
		password,
		s.config.PasswordMinLength,
		s.config.PasswordMaxLength,
	); err != nil {
		return "", validationError(err.Error())
	}
	return auth.HashPassword(password)
}

func userObjectName(user sqlcgen.SystemUser) string {
	if user.Name != "" {
		return user.Name
	}
	return user.Username
}

func (s *Service) CreateUser(
	ctx context.Context,
	actor *auth.Principal,
	input UserCreateInput,
) (UserOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return UserOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:add")
	if err != nil {
		return UserOut{}, err
	}
	effective := effectiveActor(actor, boundary)
	exists, err := queries.UserUsernameExists(ctx, input.Username)
	if err != nil {
		return UserOut{}, err
	}
	if exists {
		return UserOut{}, validationError("用户名已存在")
	}
	if err := s.validateSensitiveUserWrite(ctx, tx, effective, input.Email, input.Mobile); err != nil {
		return UserOut{}, err
	}
	if err := s.validateDepartmentWrite(ctx, tx, effective, input.DeptID); err != nil {
		return UserOut{}, err
	}
	roleIDs, err := s.resolveRolesForWrite(ctx, queries, input.RoleIDs)
	if err != nil {
		return UserOut{}, err
	}
	if len(roleIDs) == 0 {
		defaultRole, err := queries.GetDefaultActiveRoleForUpdate(ctx)
		if err == nil {
			roleIDs = []int32{defaultRole.ID}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return UserOut{}, err
		}
	}
	if err := boundary.CheckUserCreate(ctx, input.DeptID, roleIDs); err != nil {
		return UserOut{}, err
	}
	if input.Mobile != nil && *input.Mobile != "" {
		mobileExists, err := queries.UserMobileExists(ctx, input.Mobile)
		if err != nil {
			return UserOut{}, err
		}
		if mobileExists {
			return UserOut{}, validationError("手机号已存在")
		}
	}
	password := s.config.DefaultPassword
	if input.Password != nil {
		password = *input.Password
	}
	hashedPassword, err := s.hashPasswordForWrite(password)
	if err != nil {
		return UserOut{}, err
	}
	name := ""
	if input.Name != nil {
		name = *input.Name
	}
	pinyin, initials := BuildUserPinyin(name)
	avatar := "avatar/default.png"
	if input.Avatar != nil {
		avatar = *input.Avatar
	}
	row, err := queries.InsertSystemUser(ctx, sqlcgen.InsertSystemUserParams{
		Username:           input.Username,
		Password:           hashedPassword,
		Name:               name,
		NamePinyin:         pinyin,
		NamePinyinInitials: initials,
		Email:              input.Email,
		Mobile:             input.Mobile,
		Avatar:             avatar,
		Gender:             input.Gender,
		IsActive:           input.IsActive,
		DeptID:             input.DeptID,
	})
	if err != nil {
		return UserOut{}, err
	}
	if len(roleIDs) > 0 {
		if err := queries.InsertUserRoles(ctx, sqlcgen.InsertUserRolesParams{
			UsersID: row.ID,
			Column2: uniqueSortedIDs(roleIDs),
		}); err != nil {
			return UserOut{}, err
		}
	}
	result, err := s.serializeUser(ctx, tx, effective, row, nil)
	if err != nil {
		return UserOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserOut{}, err
	}
	return result, nil
}

func (s *Service) UpdateUser(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
	input UserUpdateInput,
) (UserOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return UserOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:edit")
	if err != nil {
		return UserOut{}, err
	}
	effective := effectiveActor(actor, boundary)
	target, err := s.getScopedUser(ctx, tx, effective, userID, true)
	if err != nil {
		return UserOut{}, err
	}
	if err := s.validateSensitiveUserWrite(ctx, tx, effective, input.Email, input.Mobile); err != nil {
		return UserOut{}, err
	}
	if input.DeptID != nil {
		if err := s.validateDepartmentWrite(ctx, tx, effective, input.DeptID); err != nil {
			return UserOut{}, err
		}
	}
	rolesSet := input.RoleIDs != nil
	roleIDs := []int32{}
	if rolesSet {
		roleIDs, err = s.resolveRolesForWrite(ctx, queries, *input.RoleIDs)
		if err != nil {
			return UserOut{}, err
		}
	}
	actorIsNonSuperuser := actor != nil && !actor.IsSuperuser
	if actorIsNonSuperuser && input.IsActive != nil && *input.IsActive == 0 && target.ID == actor.ID {
		return UserOut{}, validationError("不能禁用自己的账号")
	}
	if err := boundary.CheckUserUpdate(
		ctx,
		target,
		roleIDs,
		rolesSet,
		input.DeptID,
		input.DeptID != nil,
	); err != nil {
		return UserOut{}, err
	}
	if input.Mobile != nil && *input.Mobile != "" {
		used, err := queries.UserMobileUsedByOther(ctx, sqlcgen.UserMobileUsedByOtherParams{
			Mobile: input.Mobile,
			ID:     target.ID,
		})
		if err != nil {
			return UserOut{}, err
		}
		if used {
			return UserOut{}, validationError("手机号已存在")
		}
	}
	name := target.Name
	pinyin := target.NamePinyin
	initials := target.NamePinyinInitials
	if input.Name != nil {
		name = *input.Name
		pinyin, initials = BuildUserPinyin(name)
	}
	email := target.Email
	if input.Email != nil {
		email = input.Email
	}
	mobile := target.Mobile
	if input.Mobile != nil {
		mobile = input.Mobile
	}
	avatar := target.Avatar
	if input.Avatar != nil {
		avatar = *input.Avatar
	}
	gender := target.Gender
	if input.Gender != nil {
		gender = *input.Gender
	}
	isActive := target.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	deptID := target.DeptID
	if input.DeptID != nil {
		deptID = input.DeptID
	}
	updated, err := queries.UpdateSystemUser(ctx, sqlcgen.UpdateSystemUserParams{
		ID:                 target.ID,
		Name:               name,
		NamePinyin:         pinyin,
		NamePinyinInitials: initials,
		Email:              email,
		Mobile:             mobile,
		Avatar:             avatar,
		Gender:             gender,
		IsActive:           isActive,
		DeptID:             deptID,
	})
	if err != nil {
		return UserOut{}, err
	}
	if rolesSet {
		if err := queries.DeleteUserRoles(ctx, target.ID); err != nil {
			return UserOut{}, err
		}
		if len(roleIDs) > 0 {
			if err := queries.InsertUserRoles(ctx, sqlcgen.InsertUserRolesParams{
				UsersID: target.ID,
				Column2: roleIDs,
			}); err != nil {
				return UserOut{}, err
			}
		}
	}
	result, err := s.serializeUser(ctx, tx, effective, updated, nil)
	if err != nil {
		return UserOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserOut{}, err
	}
	s.bumpUserVersions(ctx, []int32{target.ID})
	return result, nil
}

func (s *Service) PartialUpdateUser(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
	input UserPartialUpdateInput,
) (UserOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return UserOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:edit")
	if err != nil {
		return UserOut{}, err
	}
	effective := effectiveActor(actor, boundary)
	target, err := s.getScopedUser(ctx, tx, effective, userID, true)
	if err != nil {
		return UserOut{}, err
	}
	actorIsNonSuperuser := actor != nil && !actor.IsSuperuser
	if actorIsNonSuperuser && input.IsActive == 0 && target.ID == actor.ID {
		return UserOut{}, validationError("不能禁用自己的账号")
	}
	if err := boundary.CheckUserUpdate(ctx, target, nil, false, nil, false); err != nil {
		return UserOut{}, err
	}
	updated, err := queries.UpdateSystemUser(ctx, sqlcgen.UpdateSystemUserParams{
		ID:                 target.ID,
		Name:               target.Name,
		NamePinyin:         target.NamePinyin,
		NamePinyinInitials: target.NamePinyinInitials,
		Email:              target.Email,
		Mobile:             target.Mobile,
		Avatar:             target.Avatar,
		Gender:             target.Gender,
		IsActive:           input.IsActive,
		DeptID:             target.DeptID,
	})
	if err != nil {
		return UserOut{}, err
	}
	result, err := s.serializeUser(ctx, tx, effective, updated, nil)
	if err != nil {
		return UserOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserOut{}, err
	}
	s.bumpUserVersions(ctx, []int32{target.ID})
	return result, nil
}

func (s *Service) DeleteUser(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
) error {
	if actor != nil && actor.ID == userID {
		return businessError("不能删除当前登录用户")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:delete")
	if err != nil {
		return err
	}
	effective := effectiveActor(actor, boundary)
	target, err := s.getScopedUser(ctx, tx, effective, userID, true)
	if err != nil {
		return err
	}
	if err := boundary.CheckUserTarget(ctx, target); err != nil {
		return err
	}
	if err := queries.DeleteUserByID(ctx, target.ID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.bumpUserVersions(ctx, []int32{target.ID})
	return nil
}

func (s *Service) BatchDeleteUsers(
	ctx context.Context,
	actor *auth.Principal,
	ids []int32,
	retry bool,
) (BatchDeleteResult, error) {
	successItems := make([]BatchDeleteSuccessItem, 0)
	failures := make([]BatchDeleteFailure, 0)
	if !retry {
		rows, err := s.queries.ListSystemUsersByIDs(ctx, ids)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		if len(rows) != len(ids) {
			return BatchDeleteResult{}, notFoundError("用户不存在")
		}
		usersByID := make(map[int32]sqlcgen.SystemUser, len(rows))
		for _, row := range rows {
			usersByID[row.ID] = row
		}
		scope, err := s.buildUserScope(ctx, s.pool, actor)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		departmentSet := make(map[int32]struct{}, len(scope.DepartmentIDs))
		for _, id := range scope.DepartmentIDs {
			departmentSet[id] = struct{}{}
		}
		for _, userID := range ids {
			row := usersByID[userID]
			visible := scope.All
			if !visible && actor != nil && userID == actor.ID {
				visible = true
			}
			if !visible && row.DeptID != nil {
				_, visible = departmentSet[*row.DeptID]
			}
			if !visible {
				return BatchDeleteResult{}, notFoundError("用户不存在")
			}
		}
		for _, userID := range ids {
			row := usersByID[userID]
			if actor != nil && userID == actor.ID {
				failures = append(failures, BatchDeleteFailure{
					ObjectID:   strconv.FormatInt(int64(userID), 10),
					ObjectName: userObjectName(row),
					ErrorCode:  "PROTECTED_OBJECT",
					Message:    "不能删除当前登录用户",
				})
				continue
			}
			outcome, failure, err := s.deleteUserForBatch(
				ctx,
				actor,
				userID,
				userObjectName(row),
				false,
			)
			if err != nil {
				return BatchDeleteResult{}, err
			}
			if failure != nil {
				failures = append(failures, *failure)
				continue
			}
			successItems = append(successItems, outcome)
		}
		return buildBatchDeleteResult(ids, successItems, failures), nil
	}
	fullScope := true
	if actor != nil {
		value, err := s.scopes.HasFullScope(ctx, actor.ID, actor.IsSuperuser)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		fullScope = value
	}
	for _, userID := range ids {
		objectID := strconv.FormatInt(int64(userID), 10)
		if actor != nil && userID == actor.ID {
			objectName := actor.Name
			if objectName == "" {
				objectName = actor.Username
			}
			failures = append(failures, BatchDeleteFailure{
				ObjectID:   objectID,
				ObjectName: objectName,
				ErrorCode:  "PROTECTED_OBJECT",
				Message:    "不能删除当前登录用户",
			})
			continue
		}
		scope, err := s.buildUserScope(ctx, s.pool, actor)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		row, err := s.queries.GetSystemUserByID(ctx, userID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return BatchDeleteResult{}, err
		}
		visible := err == nil
		if visible && !scope.All {
			visible = false
			if scope.SelfOnly && scope.UserID == row.ID {
				visible = true
			}
			if !visible && row.DeptID != nil {
				for _, deptID := range scope.DepartmentIDs {
					if deptID == *row.DeptID {
						visible = true
						break
					}
				}
			}
		}
		if !visible {
			code := "NOT_FOUND"
			message := "用户不存在"
			if fullScope {
				code = "ALREADY_DELETED"
				message = "用户已不存在"
			}
			failures = append(failures, BatchDeleteFailure{
				ObjectID:  objectID,
				ErrorCode: code,
				Message:   message,
			})
			continue
		}
		objectName := userObjectName(row)
		outcome, failure, err := s.deleteUserForBatch(ctx, actor, userID, objectName, true)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		if failure != nil {
			failures = append(failures, *failure)
			continue
		}
		successItems = append(successItems, outcome)
	}
	return buildBatchDeleteResult(ids, successItems, failures), nil
}

func (s *Service) deleteUserForBatch(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
	objectName string,
	retry bool,
) (BatchDeleteSuccessItem, *BatchDeleteFailure, error) {
	objectID := strconv.FormatInt(int64(userID), 10)
	deleteFailed := &BatchDeleteFailure{
		ObjectID:   objectID,
		ObjectName: objectName,
		ErrorCode:  "DELETE_FAILED",
		Message:    "删除用户失败",
		Retryable:  true,
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:delete")
	if err != nil {
		return BatchDeleteSuccessItem{}, batchFailureFromError(err, objectID, objectName, "删除用户失败"), nil
	}
	effective := effectiveActor(actor, boundary)
	txFullScope := true
	if retry && effective != nil {
		value, err := s.scopes.WithDBTX(tx).HasFullScope(ctx, effective.ID, effective.IsSuperuser)
		if err != nil {
			return BatchDeleteSuccessItem{}, deleteFailed, nil
		}
		txFullScope = value
	}
	lockedUser, err := s.getScopedUser(ctx, tx, effective, userID, true)
	if err != nil {
		var apiError *httpapi.APIError
		if errors.As(err, &apiError) && apiError.StatusCode == 404 {
			if retry {
				code := "NOT_FOUND"
				message := "用户不存在"
				if txFullScope {
					code = "ALREADY_DELETED"
					message = "用户已不存在"
				}
				return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
					ObjectID:  objectID,
					ErrorCode: code,
					Message:   message,
				}, nil
			}
			return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
				ObjectID:   objectID,
				ObjectName: objectName,
				ErrorCode:  "NOT_FOUND",
				Message:    "用户不存在",
			}, nil
		}
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	if err := boundary.CheckUserTarget(ctx, lockedUser); err != nil {
		failure := batchFailureFromError(err, objectID, objectName, "删除用户失败")
		if failure.ErrorCode == "NOT_FOUND" {
			if retry {
				code := "NOT_FOUND"
				message := "用户不存在"
				if txFullScope {
					code = "ALREADY_DELETED"
					message = "用户已不存在"
				}
				failure.ObjectName = ""
				failure.ErrorCode = code
				failure.Message = message
			}
		}
		return BatchDeleteSuccessItem{}, failure, nil
	}
	if err := queries.DeleteUserByID(ctx, lockedUser.ID); err != nil {
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	s.bumpUserVersions(ctx, []int32{userID})
	return BatchDeleteSuccessItem{ObjectID: objectID, ObjectName: objectName}, nil, nil
}

func (s *Service) ResetUserPassword(
	ctx context.Context,
	actor *auth.Principal,
	userID int32,
	input UserResetPasswordInput,
) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:password:reset")
	if err != nil {
		return err
	}
	effective := effectiveActor(actor, boundary)
	target, err := s.getScopedUser(ctx, tx, effective, userID, true)
	if err != nil {
		return err
	}
	if err := boundary.CheckUserTarget(ctx, target); err != nil {
		return err
	}
	password := s.config.DefaultPassword
	if input.Password != nil {
		password = *input.Password
	}
	if err := auth.ValidateNewPassword(
		password,
		s.config.PasswordMinLength,
		s.config.PasswordMaxLength,
	); err != nil {
		return validationError(err.Error())
	}
	if s.stateStore == nil {
		return serviceUnavailableError("旧令牌撤销失败，密码未更新")
	}
	if err := s.stateStore.RevokeAllUserTokens(
		ctx,
		target.ID,
		time.Now().UTC(),
		s.config.RefreshTokenTTL,
	); err != nil {
		return serviceUnavailableError("旧令牌撤销失败，密码未更新")
	}
	hashed, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if err := queries.UpdateUserPassword(ctx, sqlcgen.UpdateUserPasswordParams{
		ID:       target.ID,
		Password: hashed,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.bumpUserVersions(ctx, []int32{target.ID})
	return nil
}
