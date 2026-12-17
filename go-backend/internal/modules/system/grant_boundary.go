package system

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type GrantBoundary struct {
	actorUser      sqlcgen.SystemUser
	actorPrincipal auth.Principal
	policy         *GrantPolicy
	queries        *sqlcgen.Queries
	tx             pgx.Tx
}

func (b *GrantBoundary) Actor() auth.Principal {
	return b.actorPrincipal
}

func (b *GrantBoundary) ActorUser() sqlcgen.SystemUser {
	return b.actorUser
}

func (b *GrantBoundary) Policy() *GrantPolicy {
	return b.policy
}

func timestampValue(value pgtype.Timestamptz) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return value.Time.UTC()
}

func principalFromSystemUser(row sqlcgen.SystemUser) auth.Principal {
	return auth.Principal{
		ID:          row.ID,
		Username:    row.Username,
		Name:        row.Name,
		Email:       row.Email,
		Mobile:      row.Mobile,
		Avatar:      row.Avatar,
		Gender:      row.Gender,
		IsActive:    row.IsActive,
		IsSuperuser: row.IsSuperuser,
		IsStaff:     row.IsStaff,
		DeptID:      row.DeptID,
		CreatedAt:   timestampValue(row.CreatedAt),
		UpdatedAt:   timestampValue(row.UpdatedAt),
	}
}

func mapGrantDenied(err error) error {
	if err == nil {
		return nil
	}
	var denied *GrantDeniedError
	if errors.As(err, &denied) {
		return permissionDeniedError(denied.Message)
	}
	return err
}

// LoadGrantBoundary 在写事务内先获取授权边界 advisory lock，再按固定顺序
// 锁操作者、操作者角色/权限/部门关系，并计算最新的授权策略。
func LoadGrantBoundary(
	ctx context.Context,
	tx pgx.Tx,
	actor *auth.Principal,
	permission string,
) (*GrantBoundary, error) {
	// None is reserved for trusted internal jobs; every HTTP write passes its actor.
	if actor == nil {
		return nil, nil
	}
	queries := sqlcgen.New(tx)
	if err := queries.LockGrantBoundary(ctx); err != nil {
		return nil, err
	}
	fresh, err := queries.LockSystemUserByID(ctx, actor.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, permissionDeniedError("操作者已失效")
		}
		return nil, err
	}
	if fresh.IsActive != 1 {
		return nil, permissionDeniedError("操作者已失效")
	}
	subject, err := loadSubjectFact(ctx, queries, fresh)
	if err != nil {
		return nil, err
	}
	parents, err := loadDepartmentParents(ctx, queries)
	if err != nil {
		return nil, err
	}
	policy, err := NewGrantPolicy(subject, parents)
	if err != nil {
		return nil, mapGrantDenied(err)
	}
	if !fresh.IsSuperuser {
		permissionIDs := make([]int32, 0, len(policy.Permissions))
		for id := range policy.Permissions {
			permissionIDs = append(permissionIDs, id)
		}
		sort.Slice(permissionIDs, func(left, right int) bool { return permissionIDs[left] < permissionIDs[right] })
		exists, err := queries.PermissionCodeExistsForIDs(ctx, sqlcgen.PermissionCodeExistsForIDsParams{
			Column1: permissionIDs,
			Perm:    &permission,
		})
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, permissionDeniedError("缺少操作权限")
		}
	}
	return &GrantBoundary{
		actorUser:      fresh,
		actorPrincipal: principalFromSystemUser(fresh),
		policy:         policy,
		queries:        queries,
		tx:             tx,
	}, nil
}

func loadDepartmentParents(ctx context.Context, queries *sqlcgen.Queries) (map[int32]*int32, error) {
	rows, err := queries.ListDepartmentParentPairs(ctx)
	if err != nil {
		return nil, err
	}
	parents := make(map[int32]*int32, len(rows))
	for _, row := range rows {
		parents[row.ID] = row.ParentID
	}
	return parents, nil
}

func uniqueSortedRoleIDs(roleIDs []int32) []int32 {
	result := make([]int32, 0, len(roleIDs))
	seen := make(map[int32]struct{}, len(roleIDs))
	for _, id := range roleIDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	sort.Slice(result, func(left, right int) bool { return result[left] < result[right] })
	return result
}

func lockRoleFactsByIDs(
	ctx context.Context,
	queries *sqlcgen.Queries,
	roleIDs []int32,
) ([]GrantRole, error) {
	uniqueIDs := uniqueSortedRoleIDs(roleIDs)
	if len(uniqueIDs) == 0 {
		return []GrantRole{}, nil
	}
	roles, err := queries.LockRolesByIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, err
	}
	permissionPairs, err := queries.LockRolePermissionRelationsByRoleIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, err
	}
	deptPairs, err := queries.LockRoleDeptRelationsByRoleIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, err
	}
	permissionsByRole := make(map[int32]map[int32]struct{}, len(uniqueIDs))
	for _, pair := range permissionPairs {
		set := permissionsByRole[pair.RolesID]
		if set == nil {
			set = make(map[int32]struct{})
			permissionsByRole[pair.RolesID] = set
		}
		set[pair.PermissionsID] = struct{}{}
	}
	departmentsByRole := make(map[int32]map[int32]struct{}, len(uniqueIDs))
	for _, pair := range deptPairs {
		set := departmentsByRole[pair.RolesID]
		if set == nil {
			set = make(map[int32]struct{})
			departmentsByRole[pair.RolesID] = set
		}
		set[pair.DepartmentsID] = struct{}{}
	}
	facts := make([]GrantRole, 0, len(roles))
	for _, role := range roles {
		permissions := permissionsByRole[role.ID]
		if permissions == nil {
			permissions = map[int32]struct{}{}
		}
		departments := departmentsByRole[role.ID]
		if departments == nil {
			departments = map[int32]struct{}{}
		}
		code := ""
		if role.Code != nil {
			code = *role.Code
		}
		facts = append(facts, GrantRole{
			ID:          role.ID,
			Permissions: permissions,
			Scope:       role.DataScope,
			Departments: departments,
			Name:        role.Name,
			Code:        code,
			Default:     role.IsDefault != 0,
			Active:      role.Status == 1,
		})
	}
	return facts, nil
}

func loadSubjectFact(
	ctx context.Context,
	queries *sqlcgen.Queries,
	user sqlcgen.SystemUser,
) (GrantSubject, error) {
	roleIDs, err := queries.ListUserRoleIDsForUpdate(ctx, user.ID)
	if err != nil {
		return GrantSubject{}, err
	}
	roleFacts, err := lockRoleFactsByIDs(ctx, queries, roleIDs)
	if err != nil {
		return GrantSubject{}, err
	}
	userID := user.ID
	return GrantSubject{
		ID:         &userID,
		Department: user.DeptID,
		Roles:      roleFacts,
		Superuser:  user.IsSuperuser,
	}, nil
}

func lockedRoleFactFromRole(
	ctx context.Context,
	queries *sqlcgen.Queries,
	role sqlcgen.SystemRole,
) (GrantRole, error) {
	permissionIDs, err := queries.ListRolePermissionIDsForUpdate(ctx, role.ID)
	if err != nil {
		return GrantRole{}, err
	}
	deptIDs, err := queries.ListRoleDeptIDsForUpdate(ctx, role.ID)
	if err != nil {
		return GrantRole{}, err
	}
	permissions := make(map[int32]struct{}, len(permissionIDs))
	for _, id := range permissionIDs {
		permissions[id] = struct{}{}
	}
	departments := make(map[int32]struct{}, len(deptIDs))
	for _, id := range deptIDs {
		departments[id] = struct{}{}
	}
	code := ""
	if role.Code != nil {
		code = *role.Code
	}
	return GrantRole{
		ID:          role.ID,
		Permissions: permissions,
		Scope:       role.DataScope,
		Departments: departments,
		Name:        role.Name,
		Code:        code,
		Default:     role.IsDefault != 0,
		Active:      role.Status == 1,
	}, nil
}

func (b *GrantBoundary) CheckUserCreate(ctx context.Context, deptID *int32, roleIDs []int32) error {
	if b == nil || b.policy == nil {
		return nil
	}
	roleFacts, err := lockRoleFactsByIDs(ctx, b.queries, roleIDs)
	if err != nil {
		return err
	}
	target := GrantSubject{
		ID:         nil,
		Department: deptID,
		Roles:      roleFacts,
	}
	if err := b.policy.CheckUser(target, true); err != nil {
		return mapGrantDenied(err)
	}
	return nil
}

func (b *GrantBoundary) CheckUserUpdate(
	ctx context.Context,
	target sqlcgen.SystemUser,
	roleIDs []int32,
	rolesSet bool,
	deptID *int32,
	deptSet bool,
) error {
	if b == nil || b.policy == nil {
		return nil
	}
	oldSubject, err := loadSubjectFact(ctx, b.queries, target)
	if err != nil {
		return err
	}
	newSubject := oldSubject
	if deptSet {
		newSubject.Department = deptID
	}
	if rolesSet {
		roleFacts, err := lockRoleFactsByIDs(ctx, b.queries, roleIDs)
		if err != nil {
			return err
		}
		newSubject.Roles = roleFacts
	}
	if err := b.policy.CheckUser(oldSubject, false); err != nil {
		return mapGrantDenied(err)
	}
	if err := b.policy.CheckUser(newSubject, false); err != nil {
		return mapGrantDenied(err)
	}
	return nil
}

func (b *GrantBoundary) CheckUserTarget(ctx context.Context, target sqlcgen.SystemUser) error {
	if b == nil || b.policy == nil {
		return nil
	}
	oldSubject, err := loadSubjectFact(ctx, b.queries, target)
	if err != nil {
		return err
	}
	if err := b.policy.CheckUser(oldSubject, false); err != nil {
		return mapGrantDenied(err)
	}
	return nil
}

type RoleChanges struct {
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

type RoleCheckResult struct {
	Old GrantRole
	New GrantRole
}

func uniqueSortedIDs(ids []int32) []int32 {
	result := make([]int32, 0, len(ids))
	seen := make(map[int32]struct{}, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	sort.Slice(result, func(left, right int) bool { return result[left] < result[right] })
	return result
}

func (b *GrantBoundary) CheckRoleWrite(
	ctx context.Context,
	roleID *int32,
	changes RoleChanges,
) (*RoleCheckResult, error) {
	queries := b.queries
	var oldRoleRow *sqlcgen.SystemRole
	var oldRole *GrantRole
	if roleID != nil {
		row, err := queries.LockRoleByID(ctx, *roleID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, notFoundError("角色不存在")
			}
			return nil, err
		}
		oldRoleRow = &row
		fact, err := lockedRoleFactFromRole(ctx, queries, row)
		if err != nil {
			return nil, err
		}
		oldRole = &fact
	}
	base := GrantRole{
		ID:          0,
		Permissions: map[int32]struct{}{},
		Scope:       1,
		Departments: map[int32]struct{}{},
		Active:      true,
	}
	if oldRole != nil {
		base = *oldRole
	}
	newRole := base
	if changes.Name != nil {
		newRole.Name = *changes.Name
	}
	if changes.Code != nil {
		newRole.Code = *changes.Code
	}
	if changes.Status != nil {
		value := *changes.Status
		if value != 0 && value != 1 {
			return nil, validationError("角色状态无效")
		}
		newRole.Active = value == 1
	}
	if changes.IsDefault != nil {
		value := *changes.IsDefault
		if value != 0 && value != 1 {
			return nil, validationError("角色状态无效")
		}
		newRole.Default = value == 1
	}
	if changes.DataScope != nil {
		newRole.Scope = *changes.DataScope
	}
	if changes.PermissionIDs != nil {
		ids := uniqueSortedIDs(*changes.PermissionIDs)
		if len(ids) > 0 {
			existing, err := queries.ListExistingPermissionIDs(ctx, ids)
			if err != nil {
				return nil, err
			}
			if len(existing) != len(ids) {
				return nil, validationError("部门或权限不存在")
			}
		}
		permissions := make(map[int32]struct{}, len(ids))
		for _, id := range ids {
			permissions[id] = struct{}{}
		}
		newRole.Permissions = permissions
	}
	if changes.DeptIDs != nil {
		ids := uniqueSortedIDs(*changes.DeptIDs)
		if len(ids) > 0 {
			existing, err := queries.ListExistingDepartmentIDs(ctx, ids)
			if err != nil {
				return nil, err
			}
			if len(existing) != len(ids) {
				return nil, validationError("部门或权限不存在")
			}
		}
		departments := make(map[int32]struct{}, len(ids))
		for _, id := range ids {
			departments[id] = struct{}{}
		}
		newRole.Departments = departments
	}
	if newRole.Scope < 1 || newRole.Scope > 5 {
		return nil, validationError("角色数据范围无效")
	}
	if oldRole != nil && grantProtected(*oldRole) && !grantProtected(newRole) {
		return nil, validationError("不能移除系统角色保护标识")
	}
	if b == nil || b.policy == nil {
		return &RoleCheckResult{Old: oldRoleValue(oldRole), New: newRole}, nil
	}
	holders := make([]GrantSubject, 0)
	if oldRoleRow != nil {
		holderIDs, err := queries.LockRoleHolderUserIDs(ctx, oldRoleRow.ID)
		if err != nil {
			return nil, err
		}
		for _, holderID := range holderIDs {
			holderRow, err := queries.LockSystemUserByID(ctx, holderID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				return nil, err
			}
			holder, err := loadSubjectFact(ctx, queries, holderRow)
			if err != nil {
				return nil, err
			}
			holders = append(holders, holder)
		}
	}
	if err := b.policy.CheckRole(oldRole, newRole, holders); err != nil {
		return nil, mapGrantDenied(err)
	}
	return &RoleCheckResult{Old: oldRoleValue(oldRole), New: newRole}, nil
}

func oldRoleValue(role *GrantRole) GrantRole {
	if role == nil {
		return GrantRole{}
	}
	return *role
}
