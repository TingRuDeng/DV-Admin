//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/jackc/pgx/v5/pgxpool"
)

type concurrentRequestSpec struct {
	method  string
	path    string
	token   string
	payload any
}

type concurrentRequestOutcome struct {
	response integrationHTTPResponse
	err      error
}

func runConcurrentRequests(
	t *testing.T,
	env *phase2Environment,
	specs []concurrentRequestSpec,
) []concurrentRequestOutcome {
	t.Helper()
	start := make(chan struct{})
	outcomes := make([]concurrentRequestOutcome, len(specs))
	var waitGroup sync.WaitGroup
	for index, spec := range specs {
		waitGroup.Add(1)
		go func(index int, spec concurrentRequestSpec) {
			defer waitGroup.Done()
			<-start
			response, err := doJSONRequest(
				env.client,
				spec.method,
				env.server.URL+spec.path,
				spec.token,
				spec.payload,
			)
			outcomes[index] = concurrentRequestOutcome{response: response, err: err}
		}(index, spec)
	}
	close(start)
	finished := make(chan struct{})
	go func() {
		waitGroup.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(15 * time.Second):
		t.Fatal("concurrent authorization requests deadlocked")
	}
	for index, outcome := range outcomes {
		if outcome.err != nil {
			t.Fatalf("concurrent request %d error = %v", index, outcome.err)
		}
	}
	return outcomes
}

func createGrantOperator(
	t *testing.T,
	env *phase2Environment,
	username string,
	permissionIDs []int32,
	scope int32,
	deptIDs []int32,
	userDeptID *int32,
) (int32, int32, string) {
	t.Helper()
	roleID := insertPhase2Role(t, env.pool, "gr_"+username, "gr_"+username, 1, scope)
	attachRolePermissions(t, env.pool, roleID, permissionIDs...)
	if len(deptIDs) > 0 {
		attachRoleDepartments(t, env.pool, roleID, deptIDs...)
	}
	userID := insertPhase2User(t, env.pool, username, "", "测试操作员", userDeptID, 1, false)
	attachUserRoles(t, env.pool, userID, roleID)
	token := issueToken(t, env.tokens, userID, username, username, time.Now().UTC())
	return userID, roleID, token
}

func TestGrantBoundaryConcurrentSameRoleUpdates(t *testing.T) {
	env := newPhase2Environment(t)
	roleEditPerm := insertPhase2Permission(t, env.pool, "system:roles:edit")
	_, _, tokenA := createGrantOperator(t, env, "same_role_admin_a", []int32{roleEditPerm}, system.DataScopeAll, nil, nil)
	_, _, tokenB := createGrantOperator(t, env, "same_role_admin_b", []int32{roleEditPerm}, system.DataScopeAll, nil, nil)
	targetRole := insertPhase2Role(t, env.pool, "并发同角色目标", "same_role_target", 1, 2)

	outcomes := runConcurrentRequests(t, env, []concurrentRequestSpec{
		{
			method: http.MethodPut,
			path:   fmt.Sprintf("/api/v1/system/roles/%d/", targetRole),
			token:  tokenA,
			payload: map[string]any{
				"desc": "updated-by-a", "sort": 10,
			},
		},
		{
			method: http.MethodPut,
			path:   fmt.Sprintf("/api/v1/system/roles/%d/", targetRole),
			token:  tokenB,
			payload: map[string]any{
				"desc": "updated-by-b", "sort": 20,
			},
		},
	})
	for index, outcome := range outcomes {
		if outcome.response.Status != http.StatusOK || outcome.response.Envelope.Code != 20000 {
			t.Fatalf("concurrent same-role update %d failed: %s", index, string(outcome.response.Raw))
		}
	}
	role := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/roles/%d/", targetRole),
		env.adminToken,
		nil,
	))
	desc := role["desc"]
	if desc != "updated-by-a" && desc != "updated-by-b" {
		t.Fatalf("unexpected final role desc: %v", desc)
	}
}

func TestGrantBoundaryMutuallyHeldRolesNoDeadlock(t *testing.T) {
	env := newPhase2Environment(t)
	roleEditPerm := insertPhase2Permission(t, env.pool, "system:roles:edit")
	_, roleA, tokenA := createGrantOperator(t, env, "mutual_admin_a", []int32{roleEditPerm}, system.DataScopeAll, nil, nil)
	_, roleB, tokenB := createGrantOperator(t, env, "mutual_admin_b", []int32{roleEditPerm}, system.DataScopeAll, nil, nil)
	// 互相持有对方要修改的角色？此处 roleA 被 adminA 持有，roleB 被 adminB 持有；
	// adminA 修改 roleB（持有者 adminB），adminB 修改 roleA（持有者 adminA）。

	outcomes := runConcurrentRequests(t, env, []concurrentRequestSpec{
		{
			method:  http.MethodPut,
			path:    fmt.Sprintf("/api/v1/system/roles/%d/", roleB),
			token:   tokenA,
			payload: map[string]any{"desc": "role-b-updated-by-a"},
		},
		{
			method:  http.MethodPut,
			path:    fmt.Sprintf("/api/v1/system/roles/%d/", roleA),
			token:   tokenB,
			payload: map[string]any{"desc": "role-a-updated-by-b"},
		},
	})
	for index, outcome := range outcomes {
		if outcome.response.Status != http.StatusOK || outcome.response.Envelope.Code != 20000 {
			t.Fatalf("mutually held role update %d failed: %s", index, string(outcome.response.Raw))
		}
	}
	if queryScalarText(t, env.pool, `SELECT "desc" FROM system_roles WHERE id = $1`, roleA) != "role-a-updated-by-b" ||
		queryScalarText(t, env.pool, `SELECT "desc" FROM system_roles WHERE id = $1`, roleB) != "role-b-updated-by-a" {
		t.Fatal("mutually held role updates not persisted")
	}
}

func TestGrantBoundaryConcurrentRolePermissionAndUserAssignment(t *testing.T) {
	env := newPhase2Environment(t)
	roleEditPerm := insertPhase2Permission(t, env.pool, "system:roles:edit")
	userEditPerm := insertPhase2Permission(t, env.pool, "system:users:edit")
	permP1 := insertPhase2Permission(t, env.pool, "concurrent:perm:p1")
	permP2 := insertPhase2Permission(t, env.pool, "concurrent:perm:p2")
	_, _, actorToken := createGrantOperator(
		t,
		env,
		"concurrent_role_user_admin",
		[]int32{roleEditPerm, userEditPerm, permP1, permP2},
		system.DataScopeAll,
		nil,
		nil,
	)
	role1 := insertPhase2Role(t, env.pool, "并发角色一", "concurrent_role_one", 1, 1)
	attachRolePermissions(t, env.pool, role1, permP1)
	role2 := insertPhase2Role(t, env.pool, "并发角色二", "concurrent_role_two", 1, 1)
	attachRolePermissions(t, env.pool, role2, permP2)
	targetUser := insertPhase2User(t, env.pool, "concurrent_target_user", "", "并发目标用户", nil, 1, false)
	attachUserRoles(t, env.pool, targetUser, role1)

	outcomes := runConcurrentRequests(t, env, []concurrentRequestSpec{
		{
			method:  http.MethodPut,
			path:    fmt.Sprintf("/api/v1/system/roles/%d/", role2),
			token:   actorToken,
			payload: map[string]any{"desc": "role2-updated", "permissionIds": []int32{permP2}},
		},
		{
			method:  http.MethodPut,
			path:    fmt.Sprintf("/api/v1/system/users/%d/", targetUser),
			token:   actorToken,
			payload: map[string]any{"name": "并发目标更新", "roles": []int32{role2}},
		},
	})
	for index, outcome := range outcomes {
		if outcome.response.Status != http.StatusOK || outcome.response.Envelope.Code != 20000 {
			t.Fatalf("concurrent role/user write %d failed: %s", index, string(outcome.response.Raw))
		}
	}
	roleIDs := queryScalarInt32ArrayValues(
		t,
		env.pool,
		`SELECT roles_id FROM system_users_to_system_roles WHERE users_id = $1 ORDER BY roles_id`,
		targetUser,
	)
	if len(roleIDs) != 1 || roleIDs[0] != role2 {
		t.Fatalf("target user roles = %#v, want [%d]", roleIDs, role2)
	}
	permissionIDs := queryScalarInt32ArrayValues(
		t,
		env.pool,
		`SELECT permissions_id FROM system_roles_to_system_permissions WHERE roles_id = $1 ORDER BY permissions_id`,
		role2,
	)
	if len(permissionIDs) != 1 || permissionIDs[0] != permP2 {
		t.Fatalf("role2 permissions = %#v, want [%d]", permissionIDs, permP2)
	}
}

func queryScalarInt32ArrayValues(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) []int32 {
	t.Helper()
	rows, err := pool.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatalf("query %q error = %v", sql, err)
	}
	defer rows.Close()
	values := make([]int32, 0)
	for rows.Next() {
		var value int32
		if err := rows.Scan(&value); err != nil {
			t.Fatalf("scan %q error = %v", sql, err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate %q error = %v", sql, err)
	}
	return values
}

func TestGrantBoundaryOverGrantWholeRollback(t *testing.T) {
	env := newPhase2Environment(t)
	roleEditPerm := insertPhase2Permission(t, env.pool, "system:roles:edit")
	roleAddPerm := insertPhase2Permission(t, env.pool, "system:roles:add")
	userEditPerm := insertPhase2Permission(t, env.pool, "system:users:edit")
	userAddPerm := insertPhase2Permission(t, env.pool, "system:users:add")
	safePerm := insertPhase2Permission(t, env.pool, "overgrant:safe")
	dangerPerm := insertPhase2Permission(t, env.pool, "overgrant:dangerous")
	rootDept := queryScalarInt32(t, env.pool, `SELECT id FROM system_departments WHERE parent_id IS NULL ORDER BY id LIMIT 1`)

	_, _, actorToken := createGrantOperator(
		t,
		env,
		"overgrant_actor",
		[]int32{roleEditPerm, roleAddPerm, userEditPerm, userAddPerm, safePerm},
		system.DataScopeAll,
		nil,
		nil,
	)
	safeRole := insertPhase2Role(t, env.pool, "安全角色", "safe_role", 1, 2)
	attachRolePermissions(t, env.pool, safeRole, safePerm)
	dangerRole := insertPhase2Role(t, env.pool, "危险角色", "dangerous_role", 1, 2)
	attachRolePermissions(t, env.pool, dangerRole, dangerPerm)
	targetUser := insertPhase2User(t, env.pool, "overgrant_target", "", "原始姓名", &rootDept, 1, false)
	attachUserRoles(t, env.pool, targetUser, safeRole)

	// 用户更新同时修改姓名与越权角色：整批拒绝且标量/关系均不落库
	userResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetUser), actorToken, map[string]any{
		"name": "越权改名", "roles": []int32{dangerRole},
	})
	requireErrorEnvelope(t, userResp, http.StatusForbidden, 403)
	if queryScalarText(t, env.pool, `SELECT name FROM system_users WHERE id = $1`, targetUser) != "原始姓名" {
		t.Fatal("over-grant user update must roll back scalar change")
	}
	userRoles := queryScalarInt32ArrayValues(t, env.pool, `SELECT roles_id FROM system_users_to_system_roles WHERE users_id = $1 ORDER BY roles_id`, targetUser)
	if len(userRoles) != 1 || userRoles[0] != safeRole {
		t.Fatalf("over-grant user update changed roles: %#v", userRoles)
	}

	// 角色更新同时修改描述与越权权限：整批拒绝
	roleResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/", safeRole), actorToken, map[string]any{
		"desc": "越权描述", "permissionIds": []int32{dangerPerm},
	})
	requireErrorEnvelope(t, roleResp, http.StatusForbidden, 403)
	if queryScalarText(t, env.pool, `SELECT "desc" FROM system_roles WHERE id = $1`, safeRole) == "越权描述" {
		t.Fatal("over-grant role update must roll back description")
	}
	rolePerms := queryScalarInt32ArrayValues(t, env.pool, `SELECT permissions_id FROM system_roles_to_system_permissions WHERE roles_id = $1 ORDER BY permissions_id`, safeRole)
	if len(rolePerms) != 1 || rolePerms[0] != safePerm {
		t.Fatalf("over-grant role update changed permissions: %#v", rolePerms)
	}

	// 创建角色包含越权权限：拒绝且无残留
	createRoleResp := env.request(t, http.MethodPost, "/api/v1/system/roles/", actorToken, map[string]any{
		"name": "越权新角色", "permissionIds": []int32{dangerPerm},
	})
	requireErrorEnvelope(t, createRoleResp, http.StatusForbidden, 403)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles WHERE name = '越权新角色'`) != 0 {
		t.Fatal("over-grant role creation left residual role")
	}

	// 默认危险角色：创建用户按默认角色也要经过边界检查，拒绝且无用户残留
	execSQL(t, env.pool, `UPDATE system_roles SET is_default = 0`)
	execSQL(t, env.pool, `UPDATE system_roles SET is_default = 1, status = 1 WHERE id = $1`, dangerRole)
	createUserResp := env.request(t, http.MethodPost, "/api/v1/system/users/", actorToken, map[string]any{
		"username": "overgrant_forbidden_user", "deptId": rootDept,
	})
	requireErrorEnvelope(t, createUserResp, http.StatusForbidden, 403)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'overgrant_forbidden_user'`) != 0 {
		t.Fatal("over-grant default role creation left residual user")
	}
}

func TestGrantBoundaryConcurrentHolderMovedOutOfScope(t *testing.T) {
	env := newPhase2Environment(t)
	deptOwned := insertPhase2Dept(t, env.pool, "并发持有者范围内部门", nil)
	deptHidden := insertPhase2Dept(t, env.pool, "并发持有者范围外部门", nil)
	roleEditPerm := insertPhase2Permission(t, env.pool, "system:roles:edit")
	safePerm := insertPhase2Permission(t, env.pool, "holder:safe")
	_, _, actorToken := createGrantOperator(
		t,
		env,
		"holder_move_actor",
		[]int32{roleEditPerm, safePerm},
		system.DataScopeCustom,
		[]int32{deptOwned},
		&deptOwned,
	)
	targetRole := insertPhase2Role(t, env.pool, "持有者被移动角色", "holder_move_role", 1, 2)
	attachRolePermissions(t, env.pool, targetRole, safePerm)
	holderID := insertPhase2User(t, env.pool, "holder_to_move", "", "被移动持有者", &deptOwned, 1, false)
	attachUserRoles(t, env.pool, holderID, targetRole)

	// 初始可管理
	initialResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/", targetRole), actorToken, map[string]any{
		"desc": "initial-before-race",
	})
	requireSuccessEnvelope(t, initialResp)

	tx, err := env.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin holder lock tx: %v", err)
	}
	var lockedID int32
	if err := tx.QueryRow(context.Background(), `SELECT id FROM system_users WHERE id = $1 FOR UPDATE`, holderID).Scan(&lockedID); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("lock holder row: %v", err)
	}
	started := make(chan struct{})
	resultCh := make(chan concurrentRequestOutcome, 1)
	go func() {
		close(started)
		response, requestErr := doJSONRequest(
			env.client,
			http.MethodPut,
			fmt.Sprintf("%s/api/v1/system/roles/%d/", env.server.URL, targetRole),
			actorToken,
			map[string]any{"desc": "race-updated"},
		)
		resultCh <- concurrentRequestOutcome{response: response, err: requestErr}
	}()
	<-started
	time.Sleep(200 * time.Millisecond)
	if _, err := tx.Exec(context.Background(), `UPDATE system_users SET dept_id = $1 WHERE id = $2`, deptHidden, holderID); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("move holder out of scope: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit holder move: %v", err)
	}
	var outcome concurrentRequestOutcome
	select {
	case outcome = <-resultCh:
	case <-time.After(10 * time.Second):
		t.Fatal("role update blocked after concurrent holder move")
	}
	if outcome.err != nil {
		t.Fatalf("concurrent role update error = %v", outcome.err)
	}
	if outcome.response.Status != http.StatusForbidden || outcome.response.Envelope.Code != 403 {
		t.Fatalf("role update after holder moved out of scope should be 403: %s", string(outcome.response.Raw))
	}
	if queryScalarText(t, env.pool, `SELECT "desc" FROM system_roles WHERE id = $1`, targetRole) != "initial-before-race" {
		t.Fatal("forbidden concurrent update changed role desc")
	}
}

func TestGrantBoundaryConcurrentActorRoleDisabled(t *testing.T) {
	env := newPhase2Environment(t)
	roleEditPerm := insertPhase2Permission(t, env.pool, "system:roles:edit")
	safePerm := insertPhase2Permission(t, env.pool, "actor_disable:safe")
	_, actorRoleID, actorToken := createGrantOperator(
		t,
		env,
		"actor_disable_operator",
		[]int32{roleEditPerm, safePerm},
		system.DataScopeAll,
		nil,
		nil,
	)
	targetRole := insertPhase2Role(t, env.pool, "被禁用竞态目标角色", "actor_disable_target", 1, 2)
	attachRolePermissions(t, env.pool, targetRole, safePerm)

	tx, err := env.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin role lock tx: %v", err)
	}
	var lockedRoleID int32
	if err := tx.QueryRow(context.Background(), `SELECT id FROM system_roles WHERE id = $1 FOR UPDATE`, actorRoleID).Scan(&lockedRoleID); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("lock actor role row: %v", err)
	}
	started := make(chan struct{})
	resultCh := make(chan concurrentRequestOutcome, 1)
	go func() {
		close(started)
		response, requestErr := doJSONRequest(
			env.client,
			http.MethodPut,
			fmt.Sprintf("%s/api/v1/system/roles/%d/", env.server.URL, targetRole),
			actorToken,
			map[string]any{"desc": "disabled-race-updated"},
		)
		resultCh <- concurrentRequestOutcome{response: response, err: requestErr}
	}()
	<-started
	time.Sleep(200 * time.Millisecond)
	if _, err := tx.Exec(context.Background(), `UPDATE system_roles SET status = 0 WHERE id = $1`, actorRoleID); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("disable actor role: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit actor role disable: %v", err)
	}
	var outcome concurrentRequestOutcome
	select {
	case outcome = <-resultCh:
	case <-time.After(10 * time.Second):
		t.Fatal("role update blocked after concurrent actor role disable")
	}
	if outcome.err != nil {
		t.Fatalf("concurrent role update error = %v", outcome.err)
	}
	if outcome.response.Status != http.StatusForbidden || outcome.response.Envelope.Code != 403 {
		t.Fatalf("update after actor role disabled should be 403: %s", string(outcome.response.Raw))
	}
	if queryScalarText(t, env.pool, `SELECT "desc" FROM system_roles WHERE id = $1`, targetRole) == "disabled-race-updated" {
		t.Fatal("forbidden update after actor role disabled persisted")
	}
}
