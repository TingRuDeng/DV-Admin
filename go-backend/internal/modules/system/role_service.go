package system

import (
	"context"
	"errors"
	"strconv"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
)

type RoleCreateInput struct {
	Name          string
	Code          *string
	Status        int32
	Sort          int32
	IsDefault     int32
	DataScope     int32
	Desc          *string
	PermissionIDs []int32
	DeptIDs       []int32
}

type RoleUpdateInput struct {
	Name          *string
	Code          *string
	Status        *int32
	Sort          *int32
	IsDefault     *int32
	DataScope     *int32
	Desc          *string
	PermissionIDs *[]int32
	DeptIDs       *[]int32
}

func roleOutFromRow(
	row sqlcgen.SystemRole,
	permissionIDs []int32,
	deptIDs []int32,
) RoleOut {
	if permissionIDs == nil {
		permissionIDs = []int32{}
	}
	effectiveDeptIDs := []int32{}
	if row.DataScope == DataScopeCustom && deptIDs != nil {
		effectiveDeptIDs = deptIDs
	}
	return RoleOut{
		ID:          row.ID,
		Name:        row.Name,
		Code:        row.Code,
		Status:      row.Status,
		Sort:        row.Sort,
		IsDefault:   row.IsDefault,
		DataScope:   row.DataScope,
		DeptIDs:     effectiveDeptIDs,
		Desc:        row.Desc,
		Permissions: permissionIDs,
		CreateTime:  timestampValue(row.CreatedAt),
		UpdateTime:  timestampValue(row.UpdatedAt),
	}
}

func (s *Service) ListRoles(
	ctx context.Context,
	page, pageSize int,
	search string,
) (PageResult[RoleOut], error) {
	escapedSearch := escapeLikePattern(search)
	total, err := s.queries.CountRoles(ctx, escapedSearch)
	if err != nil {
		return PageResult[RoleOut]{}, err
	}
	rows, err := s.queries.ListRolesPage(ctx, sqlcgen.ListRolesPageParams{
		Column1: escapedSearch,
		Limit:   int32(pageSize),
		Offset:  int32((page - 1) * pageSize),
	})
	if err != nil {
		return PageResult[RoleOut]{}, err
	}
	roleIDs := make([]int32, 0, len(rows))
	for _, row := range rows {
		roleIDs = append(roleIDs, row.ID)
	}
	permissionsByRole := make(map[int32][]int32)
	deptsByRole := make(map[int32][]int32)
	if len(roleIDs) > 0 {
		permissionPairs, err := s.queries.ListRolePermissionPairsByRoleIDs(ctx, roleIDs)
		if err != nil {
			return PageResult[RoleOut]{}, err
		}
		for _, pair := range permissionPairs {
			permissionsByRole[pair.RolesID] = append(permissionsByRole[pair.RolesID], pair.PermissionsID)
		}
		deptPairs, err := s.queries.ListRoleDeptPairsByRoleIDs(ctx, roleIDs)
		if err != nil {
			return PageResult[RoleOut]{}, err
		}
		for _, pair := range deptPairs {
			deptsByRole[pair.RolesID] = append(deptsByRole[pair.RolesID], pair.DepartmentsID)
		}
	}
	list := make([]RoleOut, 0, len(rows))
	for _, row := range rows {
		list = append(list, roleOutFromRow(row, permissionsByRole[row.ID], deptsByRole[row.ID]))
	}
	return newPageResult(total, page, pageSize, list), nil
}

func (s *Service) GetRole(ctx context.Context, id int32) (RoleOut, error) {
	row, err := s.queries.GetRoleByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RoleOut{}, notFoundError("角色不存在")
		}
		return RoleOut{}, err
	}
	permissionIDs, err := s.queries.ListRolePermissionIDs(ctx, id)
	if err != nil {
		return RoleOut{}, err
	}
	deptIDs, err := s.queries.ListRoleDeptIDs(ctx, id)
	if err != nil {
		return RoleOut{}, err
	}
	return roleOutFromRow(row, permissionIDs, deptIDs), nil
}

func (s *Service) CreateRole(
	ctx context.Context,
	actor *auth.Principal,
	input RoleCreateInput,
) (RoleOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return RoleOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:roles:add")
	if err != nil {
		return RoleOut{}, err
	}
	changes := RoleChanges{
		Name:          &input.Name,
		Code:          input.Code,
		Status:        &input.Status,
		Sort:          &input.Sort,
		IsDefault:     &input.IsDefault,
		DataScope:     &input.DataScope,
		Desc:          input.Desc,
		PermissionIDs: &input.PermissionIDs,
		DeptIDs:       &input.DeptIDs,
	}
	if _, err := boundary.CheckRoleWrite(ctx, nil, changes); err != nil {
		return RoleOut{}, err
	}
	if _, err := queries.GetRoleIDByName(ctx, input.Name); err == nil {
		return RoleOut{}, validationError("角色名称已存在")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return RoleOut{}, err
	}
	desc := ""
	if input.Desc != nil {
		desc = *input.Desc
	}
	row, err := queries.InsertRole(ctx, sqlcgen.InsertRoleParams{
		Name:      input.Name,
		Code:      input.Code,
		Status:    input.Status,
		Sort:      input.Sort,
		IsDefault: input.IsDefault,
		Desc:      desc,
		DataScope: input.DataScope,
	})
	if err != nil {
		return RoleOut{}, err
	}
	permissionIDs := uniqueSortedIDs(input.PermissionIDs)
	if len(permissionIDs) > 0 {
		if err := queries.InsertRolePermissions(ctx, sqlcgen.InsertRolePermissionsParams{
			RolesID: row.ID,
			Column2: permissionIDs,
		}); err != nil {
			return RoleOut{}, err
		}
	}
	deptIDs := uniqueSortedIDs(input.DeptIDs)
	if row.DataScope == DataScopeCustom && len(deptIDs) > 0 {
		if err := queries.InsertRoleDepartments(ctx, sqlcgen.InsertRoleDepartmentsParams{
			RolesID: row.ID,
			Column2: deptIDs,
		}); err != nil {
			return RoleOut{}, err
		}
	} else {
		deptIDs = []int32{}
	}
	if err := tx.Commit(ctx); err != nil {
		return RoleOut{}, err
	}
	return roleOutFromRow(row, permissionIDs, deptIDs), nil
}

func (s *Service) UpdateRole(
	ctx context.Context,
	actor *auth.Principal,
	id int32,
	input RoleUpdateInput,
) (RoleOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return RoleOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:roles:edit")
	if err != nil {
		return RoleOut{}, err
	}
	current, err := queries.LockRoleByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RoleOut{}, notFoundError("角色不存在")
		}
		return RoleOut{}, err
	}
	roleID := id
	changes := RoleChanges(input)
	if _, err := boundary.CheckRoleWrite(ctx, &roleID, changes); err != nil {
		return RoleOut{}, err
	}
	update := sqlcgen.UpdateRoleParams{
		ID:        id,
		Name:      current.Name,
		Code:      current.Code,
		Status:    current.Status,
		Sort:      current.Sort,
		IsDefault: current.IsDefault,
		Desc:      current.Desc,
		DataScope: current.DataScope,
	}
	if input.Name != nil {
		update.Name = *input.Name
	}
	if input.Code != nil {
		update.Code = input.Code
	}
	if input.Status != nil {
		update.Status = *input.Status
	}
	if input.Sort != nil {
		update.Sort = *input.Sort
	}
	if input.IsDefault != nil {
		update.IsDefault = *input.IsDefault
	}
	if input.Desc != nil {
		update.Desc = *input.Desc
	}
	if input.DataScope != nil {
		update.DataScope = *input.DataScope
	}
	updated, err := queries.UpdateRole(ctx, update)
	if err != nil {
		return RoleOut{}, err
	}
	var permissionIDs []int32
	if input.PermissionIDs != nil {
		permissionIDs = uniqueSortedIDs(*input.PermissionIDs)
		if err := queries.DeleteRolePermissions(ctx, id); err != nil {
			return RoleOut{}, err
		}
		if len(permissionIDs) > 0 {
			if err := queries.InsertRolePermissions(ctx, sqlcgen.InsertRolePermissionsParams{
				RolesID: id,
				Column2: permissionIDs,
			}); err != nil {
				return RoleOut{}, err
			}
		}
	} else {
		permissionIDs, err = queries.ListRolePermissionIDs(ctx, id)
		if err != nil {
			return RoleOut{}, err
		}
	}
	deptIDs := []int32{}
	if updated.DataScope == DataScopeCustom {
		if input.DeptIDs != nil {
			deptIDs = uniqueSortedIDs(*input.DeptIDs)
			if err := queries.DeleteRoleDepartments(ctx, id); err != nil {
				return RoleOut{}, err
			}
			if len(deptIDs) > 0 {
				if err := queries.InsertRoleDepartments(ctx, sqlcgen.InsertRoleDepartmentsParams{
					RolesID: id,
					Column2: deptIDs,
				}); err != nil {
					return RoleOut{}, err
				}
			}
		} else {
			deptIDs, err = queries.ListRoleDeptIDs(ctx, id)
			if err != nil {
				return RoleOut{}, err
			}
		}
	} else {
		if err := queries.DeleteRoleDepartments(ctx, id); err != nil {
			return RoleOut{}, err
		}
	}
	affectedUserIDs, err := queries.ListRoleUserIDs(ctx, id)
	if err != nil {
		return RoleOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RoleOut{}, err
	}
	s.bumpUserVersions(ctx, affectedUserIDs)
	return roleOutFromRow(updated, permissionIDs, deptIDs), nil
}

func (s *Service) AssignRoleMenus(
	ctx context.Context,
	actor *auth.Principal,
	roleID int32,
	menuIDs []int32,
) ([]int32, error) {
	uniqueIDs := make([]int32, 0, len(menuIDs))
	seen := make(map[int32]struct{}, len(menuIDs))
	for _, id := range menuIDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:roles:edit")
	if err != nil {
		return nil, err
	}
	rawIDs := append([]int32(nil), menuIDs...)
	roleIDValue := roleID
	if _, err := boundary.CheckRoleWrite(ctx, &roleIDValue, RoleChanges{
		PermissionIDs: &rawIDs,
	}); err != nil {
		return nil, err
	}
	existing, err := queries.ListExistingPermissionIDs(ctx, uniqueSortedIDs(uniqueIDs))
	if err != nil {
		return nil, err
	}
	if len(existing) != len(uniqueSortedIDs(uniqueIDs)) {
		return nil, validationError("权限不存在")
	}
	if err := queries.DeleteRolePermissions(ctx, roleID); err != nil {
		return nil, err
	}
	if len(uniqueIDs) > 0 {
		if err := queries.InsertRolePermissions(ctx, sqlcgen.InsertRolePermissionsParams{
			RolesID: roleID,
			Column2: uniqueIDs,
		}); err != nil {
			return nil, err
		}
	}
	affectedUserIDs, err := queries.ListRoleUserIDs(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.bumpUserVersions(ctx, affectedUserIDs)
	return uniqueIDs, nil
}

func (s *Service) GetRoleMenuIDs(ctx context.Context, roleID int32) ([]int32, error) {
	if _, err := s.queries.GetRoleByID(ctx, roleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFoundError("角色不存在")
		}
		return nil, err
	}
	ids, err := s.queries.ListRolePermissionIDs(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int32{}
	}
	return ids, nil
}

func (s *Service) GetRoleMenus(ctx context.Context, roleID int32) ([]RoleMenuItem, error) {
	if _, err := s.queries.GetRoleByID(ctx, roleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFoundError("角色不存在")
		}
		return nil, err
	}
	rows, err := s.queries.ListRoleMenuItems(ctx, roleID)
	if err != nil {
		return nil, err
	}
	items := make([]RoleMenuItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, RoleMenuItem{ID: row.ID, Name: row.Name, Type: row.Type})
	}
	return items, nil
}

func (s *Service) ListRoleOptions(ctx context.Context) ([]RoleOption, error) {
	rows, err := s.queries.ListRoleOptions(ctx)
	if err != nil {
		return nil, err
	}
	options := make([]RoleOption, 0, len(rows))
	for _, row := range rows {
		options = append(options, RoleOption{ID: row.ID, Label: row.Name})
	}
	return options, nil
}

func (s *Service) DeleteRole(ctx context.Context, actor *auth.Principal, roleID int32) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:roles:delete")
	if err != nil {
		return err
	}
	role, err := queries.LockRoleByID(ctx, roleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError("角色不存在")
		}
		return err
	}
	if isProtectedRoleValues(role.Name, role.Code) {
		return validationError("系统角色不可删除")
	}
	id := roleID
	if _, err := boundary.CheckRoleWrite(ctx, &id, RoleChanges{}); err != nil {
		return err
	}
	affectedUserIDs, err := queries.ListRoleUserIDs(ctx, roleID)
	if err != nil {
		return err
	}
	if err := queries.DeleteRoleByID(ctx, roleID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.bumpUserVersions(ctx, affectedUserIDs)
	return nil
}

func (s *Service) BatchDeleteRoles(
	ctx context.Context,
	actor *auth.Principal,
	ids []int32,
	retry bool,
) (BatchDeleteResult, error) {
	successItems := make([]BatchDeleteSuccessItem, 0)
	failures := make([]BatchDeleteFailure, 0)
	rolesByID := make(map[int32]sqlcgen.SystemRole)
	if !retry {
		rows, err := s.queries.ListRolesByIDs(ctx, ids)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		if len(rows) != len(ids) {
			return BatchDeleteResult{}, notFoundError("角色不存在")
		}
		for _, row := range rows {
			rolesByID[row.ID] = row
		}
	}
	for _, roleID := range ids {
		var objectName string
		if !retry {
			row := rolesByID[roleID]
			objectName = row.Name
			if isProtectedRoleValues(row.Name, row.Code) {
				failures = append(failures, BatchDeleteFailure{
					ObjectID:   strconv.FormatInt(int64(roleID), 10),
					ObjectName: objectName,
					ErrorCode:  "PROTECTED_OBJECT",
					Message:    "系统角色不可删除",
				})
				continue
			}
		}
		outcome, failure, err := s.deleteRoleForBatch(
			ctx,
			actor,
			roleID,
			objectName,
			retry,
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

func (s *Service) deleteRoleForBatch(
	ctx context.Context,
	actor *auth.Principal,
	roleID int32,
	objectName string,
	retry bool,
) (BatchDeleteSuccessItem, *BatchDeleteFailure, error) {
	objectID := strconv.FormatInt(int64(roleID), 10)
	failureName := objectName
	if retry {
		failureName = ""
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID: objectID, ObjectName: failureName, ErrorCode: "DELETE_FAILED", Message: "删除角色失败", Retryable: true,
		}, nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:roles:delete")
	if err != nil {
		return BatchDeleteSuccessItem{}, batchFailureFromError(err, objectID, failureName, "删除角色失败"), nil
	}
	role, err := queries.LockRoleByID(ctx, roleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			missingCode := "NOT_FOUND"
			missingMessage := "角色不存在"
			if retry {
				missingCode = "ALREADY_DELETED"
				missingMessage = "角色已不存在"
			}
			return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
				ObjectID: objectID, ObjectName: failureName, ErrorCode: missingCode, Message: missingMessage,
			}, nil
		}
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID: objectID, ObjectName: failureName, ErrorCode: "DELETE_FAILED", Message: "删除角色失败", Retryable: true,
		}, nil
	}
	if isProtectedRoleValues(role.Name, role.Code) {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID: objectID, ObjectName: failureName, ErrorCode: "PROTECTED_OBJECT", Message: "系统角色不可删除",
		}, nil
	}
	id := roleID
	if _, err := boundary.CheckRoleWrite(ctx, &id, RoleChanges{}); err != nil {
		failure := batchFailureFromError(err, objectID, failureName, "删除角色失败")
		if failure.ErrorCode == "NOT_FOUND" {
			if retry {
				failure.ErrorCode = "ALREADY_DELETED"
				failure.Message = "角色已不存在"
			} else {
				failure.ErrorCode = "NOT_FOUND"
				failure.Message = "角色不存在"
			}
		}
		return BatchDeleteSuccessItem{}, failure, nil
	}
	affectedUserIDs, err := queries.ListRoleUserIDs(ctx, roleID)
	if err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID: objectID, ObjectName: failureName, ErrorCode: "DELETE_FAILED", Message: "删除角色失败", Retryable: true,
		}, nil
	}
	if err := queries.DeleteRoleByID(ctx, roleID); err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID: objectID, ObjectName: failureName, ErrorCode: "DELETE_FAILED", Message: "删除角色失败", Retryable: true,
		}, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID: objectID, ObjectName: failureName, ErrorCode: "DELETE_FAILED", Message: "删除角色失败", Retryable: true,
		}, nil
	}
	s.bumpUserVersions(ctx, affectedUserIDs)
	return BatchDeleteSuccessItem{ObjectID: objectID, ObjectName: role.Name}, nil, nil
}
