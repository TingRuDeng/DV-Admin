//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"sort"
	"testing"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
)

func assertJSONKeys(t *testing.T, data map[string]any, expected ...string) {
	t.Helper()
	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	want := append([]string(nil), expected...)
	sort.Strings(want)
	if len(keys) != len(want) {
		t.Fatalf("response keys = %v, want %v", keys, want)
	}
	for index := range keys {
		if keys[index] != want[index] {
			t.Fatalf("response keys = %v, want %v", keys, want)
		}
	}
}

func TestRoleDataScopeDeptAssociationValidationAndMenuCompat(t *testing.T) {
	env := newPhase2Environment(t)
	deptID := insertPhase2Dept(t, env.pool, "角色自定义部门", nil)
	menuPermissionID := queryScalarInt32(
		t,
		env.pool,
		`INSERT INTO system_permissions (name, type, perm, sort, visible) VALUES ('角色菜单权限', 'MENU', 'role:compat:menu', 1, 1) RETURNING id`,
	)

	createResp := env.request(t, http.MethodPost, "/api/v1/system/roles/", env.adminToken, map[string]any{
		"name": "自定义范围角色", "code": "custom_scope_role", "status": 1, "sort": 1,
		"dataScope": 5, "deptIds": []int32{deptID}, "permissionIds": []int32{menuPermissionID},
	})
	created := decodeEnvelopeData[map[string]any](t, createResp)
	assertJSONKeys(t, created,
		"id", "name", "code", "status", "sort", "isDefault", "dataScope", "deptIds",
		"desc", "permissions", "createTime", "updateTime")
	roleID := int32(created["id"].(float64))
	deptIDs := created["deptIds"].([]any)
	if len(deptIDs) != 1 || int32(deptIDs[0].(float64)) != deptID {
		t.Fatalf("custom scope deptIds = %#v", deptIDs)
	}

	// 非 CUSTOM 不关联 deptIds，并在更新时清理旧关联
	updateResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/", roleID), env.adminToken, map[string]any{
		"dataScope": 3, "deptIds": []int32{deptID},
	})
	updated := decodeEnvelopeData[map[string]any](t, updateResp)
	if len(updated["deptIds"].([]any)) != 0 {
		t.Fatalf("non-custom role must not expose deptIds: %#v", updated)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles_to_system_departments WHERE roles_id = $1`, roleID) != 0 {
		t.Fatal("non-custom role must not persist dept association")
	}

	// 不存在的 deptIds / menuIds 拒绝
	invalidDept := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/", roleID), env.adminToken, map[string]any{
		"dataScope": 5, "deptIds": []int32{999999},
	})
	requireErrorEnvelope(t, invalidDept, http.StatusBadRequest, 400)
	invalidMenu := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID), env.adminToken, map[string]any{
		"menuIds": []int32{999999},
	})
	requireErrorEnvelope(t, invalidMenu, http.StatusBadRequest, 400)

	// 重复角色名
	dupResp := env.request(t, http.MethodPost, "/api/v1/system/roles/", env.adminToken, map[string]any{
		"name": "自定义范围角色", "code": "another_code",
	})
	requireErrorEnvelope(t, dupResp, http.StatusBadRequest, 400)

	// 分配 MENU 类型权限后角色菜单兼容接口返回 {id,name,type}
	assignResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID), env.adminToken, map[string]any{
		"menuIds": []int32{menuPermissionID},
	})
	decodeEnvelopeData[[]int32](t, assignResp)
	roleMenus := decodeEnvelopeData[[]map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID),
		env.adminToken,
		nil,
	))
	if len(roleMenus) != 1 || roleMenus[0]["name"] != "角色菜单权限" || roleMenus[0]["type"] != "MENU" {
		t.Fatalf("unexpected role menus: %#v", roleMenus)
	}
	assertJSONKeys(t, roleMenus[0], "id", "name", "type")

	// 菜单契约：数字布尔兼容、params 数组与完整字段
	menuResp := env.request(t, http.MethodPost, "/api/v1/system/menus/", env.adminToken, map[string]any{
		"name": "数字布尔菜单", "type": "MENU", "routeName": "BoolMenu", "routePath": "bool-menu",
		"component": "system/bool/index", "visible": 1, "sort": 1,
		"keepAlive": 1, "alwaysShow": 0, "params": []map[string]any{{"key": "k", "value": "v"}},
		"icon": "menu", "perm": "bool:menu:query",
	})
	menu := decodeEnvelopeData[map[string]any](t, menuResp)
	assertJSONKeys(t, menu,
		"id", "name", "type", "routeName", "routePath", "component", "sort", "visible",
		"icon", "redirect", "perm", "keepAlive", "alwaysShow", "params", "desc",
		"parentId", "createTime", "updateTime")
	if menu["keepAlive"] != true || menu["alwaysShow"] != false {
		t.Fatalf("numeric boolean not coerced: %#v", menu)
	}
	params, ok := menu["params"].([]any)
	if !ok || len(params) != 1 {
		t.Fatalf("params array not preserved: %#v", menu["params"])
	}
	menuID := int32(menu["id"].(float64))
	updateMenu := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/menus/%d/", menuID), env.adminToken, map[string]any{
		"keepAlive": 0, "alwaysShow": 1,
	})
	updatedMenu := decodeEnvelopeData[map[string]any](t, updateMenu)
	if updatedMenu["keepAlive"] != false || updatedMenu["alwaysShow"] != true {
		t.Fatalf("menu boolean update failed: %#v", updatedMenu)
	}
}

func TestUserCreatePermissionsDefaultRoleSelfProtectionAndPermissionsEndpoint(t *testing.T) {
	env := newPhase2Environment(t)
	rootDeptID := queryScalarInt32(t, env.pool, `SELECT id FROM system_departments WHERE parent_id IS NULL ORDER BY id LIMIT 1`)
	userQueryPerm := insertPhase2Permission(t, env.pool, "system:users:query")
	userAddPerm := insertPhase2Permission(t, env.pool, "system:users:add")
	userEditPerm := insertPhase2Permission(t, env.pool, "system:users:edit")
	userDeletePerm := insertPhase2Permission(t, env.pool, "system:users:delete")
	fieldWritePerm := insertPhase2Permission(t, env.pool, "system:users:field:write")
	fieldPlainPerm := insertPhase2Permission(t, env.pool, "system:users:field:plain")

	defaultRole := insertPhase2Role(t, env.pool, "默认注册角色", "default_register_role", 1, 2)
	execSQL(t, env.pool, `UPDATE system_roles SET is_default = 0`)
	execSQL(t, env.pool, `UPDATE system_roles SET is_default = 1 WHERE id = $1`, defaultRole)
	_, _, operatorToken := createGrantOperator(
		t,
		env,
		"user_manage_operator",
		[]int32{userQueryPerm, userAddPerm, userEditPerm, userDeletePerm},
		system.DataScopeAll,
		nil,
		&rootDeptID,
	)
	operatorID := queryScalarInt32(t, env.pool, `SELECT id FROM system_users WHERE username = 'user_manage_operator'`)
	_, _, writerToken := createGrantOperator(
		t,
		env,
		"user_write_operator",
		[]int32{userQueryPerm, userAddPerm, userEditPerm, userDeletePerm, fieldWritePerm},
		system.DataScopeAll,
		nil,
		&rootDeptID,
	)

	// 无写权限显式写敏感字段拒绝且不创建用户
	blockedCreate := env.request(t, http.MethodPost, "/api/v1/system/users/", operatorToken, map[string]any{
		"username": "blocked_sensitive_create", "email": "blocked@example.com", "mobile": "13911110000",
		"deptId": rootDeptID,
	})
	requireErrorEnvelope(t, blockedCreate, http.StatusBadRequest, 400)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'blocked_sensitive_create'`) != 0 {
		t.Fatal("blocked sensitive create must not persist user")
	}

	// 默认角色与省略敏感字段创建成功
	createdResp := env.request(t, http.MethodPost, "/api/v1/system/users/", operatorToken, map[string]any{
		"username": "default_role_created", "name": "默认角色用户", "deptId": rootDeptID,
	})
	created := decodeEnvelopeData[map[string]any](t, createdResp)
	assertJSONKeys(t, created,
		"id", "username", "name", "email", "mobile", "avatar", "gender", "isActive",
		"deptId", "deptName", "roles", "roleNames", "createdAt", "updatedAt")
	roles := created["roles"].([]any)
	if len(roles) != 1 || int32(roles[0].(float64)) != defaultRole {
		t.Fatalf("default role not assigned: %#v", created)
	}

	// 有写权限时掩码值仍拒绝；原值创建成功且响应默认脱敏
	maskedCreate := env.request(t, http.MethodPost, "/api/v1/system/users/", writerToken, map[string]any{
		"username": "masked_create_user", "email": "[已脱敏]", "mobile": "138****8000",
	})
	requireErrorEnvelope(t, maskedCreate, http.StatusBadRequest, 400)
	writeCreate := env.request(t, http.MethodPost, "/api/v1/system/users/", writerToken, map[string]any{
		"username": "raw_sensitive_create", "name": "原文创建", "email": "raw@example.com", "mobile": "13922223333",
		"deptId": rootDeptID,
	})
	writeCreateData := decodeEnvelopeData[map[string]any](t, writeCreate)
	if writeCreateData["email"] != "r**@example.com" || writeCreateData["mobile"] != "139****3333" {
		t.Fatalf("writer without plain permission should see masked response: %#v", writeCreateData)
	}
	rawID := int32(writeCreateData["id"].(float64))
	if queryScalarText(t, env.pool, `SELECT email FROM system_users WHERE id = $1`, rawID) != "raw@example.com" ||
		queryScalarText(t, env.pool, `SELECT mobile FROM system_users WHERE id = $1`, rawID) != "13922223333" {
		t.Fatal("sensitive create should persist raw values")
	}

	// 不存在的角色拒绝创建；重复用户名/手机号拒绝
	for _, payload := range []map[string]any{
		{"username": "invalid_role_user", "roles": []int32{999999}},
		{"username": "default_role_created", "deptId": rootDeptID},
		{"username": "duplicate_mobile_user", "mobile": "13922223333", "deptId": rootDeptID},
	} {
		response := env.request(t, http.MethodPost, "/api/v1/system/users/", writerToken, payload)
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'invalid_role_user'`) != 0 {
		t.Fatal("invalid role create must not persist user")
	}

	// 非超管不能禁用/删除自己，也不能删除超管
	selfDisable := env.request(t, http.MethodPatch, fmt.Sprintf("/api/v1/system/users/%d/", operatorID), operatorToken, map[string]any{
		"isActive": 0,
	})
	requireErrorEnvelope(t, selfDisable, http.StatusBadRequest, 400)
	selfDisablePut := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", operatorID), operatorToken, map[string]any{
		"isActive": 0,
	})
	requireErrorEnvelope(t, selfDisablePut, http.StatusBadRequest, 400)
	selfDelete := env.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/system/users/%d/", operatorID), operatorToken, nil)
	requireAnyErrorEnvelope(t, selfDelete)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE id = $1`, operatorID) != 1 {
		t.Fatal("self delete must not remove current user")
	}
	deleteSuperuser := env.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/system/users/%d/", env.adminID), operatorToken, nil)
	requireErrorEnvelope(t, deleteSuperuser, http.StatusForbidden, 403)

	// ROOT 角色编码不可由普通管理员授予
	rootCodeRole := insertPhase2Role(t, env.pool, "伪最高角色", "ROOT", 1, 2)
	rootGrant := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", rawID), operatorToken, map[string]any{
		"roles": []int32{rootCodeRole},
	})
	requireErrorEnvelope(t, rootGrant, http.StatusForbidden, 403)

	// PATCH 局部启禁用成功
	patchResp := env.request(t, http.MethodPatch, fmt.Sprintf("/api/v1/system/users/%d/", rawID), env.adminToken, map[string]any{
		"isActive": 0,
	})
	patchData := decodeEnvelopeData[map[string]any](t, patchResp)
	if patchData["isActive"].(float64) != 0 {
		t.Fatalf("patch isActive failed: %#v", patchData)
	}
	requireErrorEnvelope(t, env.request(t, http.MethodPatch, fmt.Sprintf("/api/v1/system/users/%d/", rawID), env.adminToken, map[string]any{}), http.StatusUnprocessableEntity, 422)

	// 用户权限 ID 列表：普通用户仅启用角色权限并集，超管返回全部权限
	activeRole := insertPhase2Role(t, env.pool, "权限列表启用角色", "permission_list_active", 1, 2)
	disabledRole := insertPhase2Role(t, env.pool, "权限列表禁用角色", "permission_list_disabled", 0, 2)
	attachRolePermissions(t, env.pool, activeRole, userQueryPerm, fieldPlainPerm)
	attachRolePermissions(t, env.pool, disabledRole, userEditPerm)
	targetUser := insertPhase2User(t, env.pool, "permission_list_target", "", "权限列表目标", &rootDeptID, 1, false)
	attachUserRoles(t, env.pool, targetUser, activeRole, disabledRole)
	targetPerms := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/users/%d/permissions/", targetUser),
		env.adminToken,
		nil,
	))
	assertJSONKeys(t, targetPerms, "results")
	resultIDs := targetPerms["results"].([]any)
	wantIDs := []int32{userQueryPerm, fieldPlainPerm}
	sort.Slice(wantIDs, func(left, right int) bool { return wantIDs[left] < wantIDs[right] })
	if len(resultIDs) != len(wantIDs) {
		t.Fatalf("target permissions = %#v, want %#v", resultIDs, wantIDs)
	}
	for index, id := range wantIDs {
		if int32(resultIDs[index].(float64)) != id {
			t.Fatalf("target permissions = %#v, want %#v", resultIDs, wantIDs)
		}
	}
	adminPerms := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/users/%d/permissions/", env.adminID),
		env.adminToken,
		nil,
	))
	allPermissionCount := queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_permissions`)
	if int(adminPerms["results"].([]any)[0].(float64)) <= 0 || len(adminPerms["results"].([]any)) != int(allPermissionCount) {
		t.Fatalf("superuser permissions should include all permissions: count=%d want=%d", len(adminPerms["results"].([]any)), allPermissionCount)
	}
}
