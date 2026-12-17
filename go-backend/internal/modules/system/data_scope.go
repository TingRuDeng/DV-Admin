package system

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5"
)

const (
	DataScopeAll             = 1
	DataScopeSelf            = 2
	DataScopeDept            = 3
	DataScopeDeptAndChildren = 4
	DataScopeCustom          = 5
)

// UserDataScope 是用户维度数据范围的数据库无关快照。
type UserDataScope struct {
	All           bool
	SelfOnly      bool
	UserID        int32
	DepartmentIDs []int32
}

func (s UserDataScope) Unrestricted() bool {
	return s.All
}

// UserPredicate 生成针对用户别名的参数化 SQL 过滤片段。
// 返回空串表示不受限制；部门范围使用 = ANY($N::integer[])。
func (s UserDataScope) UserPredicate(alias string, args *[]any) string {
	if s.All {
		return ""
	}
	clauses := make([]string, 0, 2)
	if len(s.DepartmentIDs) > 0 {
		*args = append(*args, s.DepartmentIDs)
		clauses = append(clauses, fmt.Sprintf("%s.dept_id = ANY($%d::integer[])", alias, len(*args)))
	}
	if s.SelfOnly && s.UserID > 0 {
		*args = append(*args, s.UserID)
		clauses = append(clauses, fmt.Sprintf("%s.id = $%d", alias, len(*args)))
	}
	if len(clauses) == 0 {
		return "FALSE"
	}
	result := clauses[0]
	for _, clause := range clauses[1:] {
		result += " OR " + clause
	}
	return "(" + result + ")"
}

// UserIDSubqueryPredicate 将用户数据范围复用到日志/通知等按用户 ID 关联的查询。
func (s UserDataScope) UserIDSubqueryPredicate(column, userAlias string, args *[]any) string {
	if s.All {
		return ""
	}
	predicate := s.UserPredicate(userAlias, args)
	return fmt.Sprintf("%s IN (SELECT %s.id FROM system_users %s WHERE %s)", column, userAlias, userAlias, predicate)
}

// ScopeResolver 计算 5 级 data_scope 并集，可在连接或事务上复用。
type ScopeResolver struct {
	db sqlcgen.DBTX
}

func NewScopeResolver(db sqlcgen.DBTX) *ScopeResolver {
	return &ScopeResolver{db: db}
}

func (r *ScopeResolver) WithDBTX(db sqlcgen.DBTX) *ScopeResolver {
	return &ScopeResolver{db: db}
}

// Resolve 返回用户当前启用角色并集的数据范围。
func (r *ScopeResolver) Resolve(
	ctx context.Context,
	userID int32,
	isSuperuser bool,
) (UserDataScope, error) {
	if isSuperuser {
		return UserDataScope{All: true}, nil
	}
	if userID <= 0 {
		return UserDataScope{}, nil
	}
	queries := sqlcgen.New(r.db)
	deptID, err := queries.GetUserDeptIDByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserDataScope{}, nil
		}
		return UserDataScope{}, err
	}
	roleScopes, err := queries.ListUserActiveRoleScopes(ctx, userID)
	if err != nil {
		return UserDataScope{}, err
	}
	for _, role := range roleScopes {
		if role.DataScope == DataScopeAll {
			return UserDataScope{All: true}, nil
		}
	}
	customRoleIDs := make(map[int32]struct{})
	needsCustom := false
	for _, role := range roleScopes {
		if role.DataScope == DataScopeCustom {
			needsCustom = true
			customRoleIDs[role.ID] = struct{}{}
		}
	}
	roleDeptsByRole := make(map[int32][]int32)
	if needsCustom {
		roleDepts, err := queries.ListUserActiveRoleDeptIDs(ctx, userID)
		if err != nil {
			return UserDataScope{}, err
		}
		for _, item := range roleDepts {
			if _, ok := customRoleIDs[item.RoleID]; !ok {
				continue
			}
			roleDeptsByRole[item.RoleID] = append(roleDeptsByRole[item.RoleID], item.DepartmentsID)
		}
	}
	departmentSet := make(map[int32]struct{})
	selfOnly := false
	expandedChildren := false
	for _, role := range roleScopes {
		switch role.DataScope {
		case DataScopeSelf:
			selfOnly = true
		case DataScopeDept:
			if deptID != nil {
				departmentSet[*deptID] = struct{}{}
			}
		case DataScopeDeptAndChildren:
			if deptID != nil && !expandedChildren {
				subtree, err := queries.ListDepartmentSubtreeIDs(ctx, *deptID)
				if err != nil {
					return UserDataScope{}, err
				}
				for _, id := range subtree {
					departmentSet[id] = struct{}{}
				}
				expandedChildren = true
			}
		case DataScopeCustom:
			for _, id := range roleDeptsByRole[role.ID] {
				departmentSet[id] = struct{}{}
			}
		}
	}
	departments := make([]int32, 0, len(departmentSet))
	for id := range departmentSet {
		departments = append(departments, id)
	}
	sort.Slice(departments, func(left, right int) bool { return departments[left] < departments[right] })
	return UserDataScope{
		All:           false,
		SelfOnly:      selfOnly,
		UserID:        userID,
		DepartmentIDs: departments,
	}, nil
}

func (r *ScopeResolver) HasFullScope(ctx context.Context, userID int32, isSuperuser bool) (bool, error) {
	scope, err := r.Resolve(ctx, userID, isSuperuser)
	if err != nil {
		return false, err
	}
	return scope.All, nil
}

// VisibleDepartmentIDs 返回当前用户可管理的部门集合；unrestricted=true 表示不受部门限制。
func (r *ScopeResolver) VisibleDepartmentIDs(
	ctx context.Context,
	userID int32,
	isSuperuser bool,
) (map[int32]struct{}, bool, error) {
	scope, err := r.Resolve(ctx, userID, isSuperuser)
	if err != nil {
		return nil, false, err
	}
	if scope.All {
		return nil, true, nil
	}
	departments := make(map[int32]struct{}, len(scope.DepartmentIDs))
	for _, id := range scope.DepartmentIDs {
		departments[id] = struct{}{}
	}
	return departments, false, nil
}

func (r *ScopeResolver) CanManageUserDepartment(
	ctx context.Context,
	userID int32,
	isSuperuser bool,
	deptID *int32,
) (bool, error) {
	departments, unrestricted, err := r.VisibleDepartmentIDs(ctx, userID, isSuperuser)
	if err != nil {
		return false, err
	}
	if unrestricted {
		return true, nil
	}
	if deptID == nil {
		return false, nil
	}
	_, ok := departments[*deptID]
	return ok, nil
}
