//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"testing"
)

func TestSystemPhase2SmokeCRUD(t *testing.T) {
	env := newPhase2Environment(t)

	// 部门树与选项
	deptTree := env.request(t, http.MethodGet, "/api/v1/system/departments/", env.adminToken, nil)
	tree := decodeEnvelopeData[[]map[string]any](t, deptTree)
	if len(tree) == 0 {
		t.Fatal("department tree should not be empty")
	}
	deptOptions := env.request(t, http.MethodGet, "/api/v1/system/departments/options/", env.adminToken, nil)
	options := decodeEnvelopeData[[]map[string]any](t, deptOptions)
	if len(options) == 0 || options[0]["value"] == nil {
		t.Fatalf("unexpected department options: %#v", options)
	}

	// 菜单树、选项与权限标识
	menus := env.request(t, http.MethodGet, "/api/v1/system/menus/", env.adminToken, nil)
	menuTree := decodeEnvelopeData[[]map[string]any](t, menus)
	if len(menuTree) == 0 {
		t.Fatal("menu tree should not be empty")
	}
	menuOptions := env.request(t, http.MethodGet, "/api/v1/system/menus/options/", env.adminToken, nil)
	if len(decodeEnvelopeData[[]map[string]any](t, menuOptions)) == 0 {
		t.Fatal("menu options should not be empty")
	}
	perms := env.request(t, http.MethodGet, "/api/v1/system/menus/perms", env.adminToken, nil)
	_ = decodeEnvelopeData[[]string](t, perms)

	// 角色分页、创建、详情、菜单分配
	rolePage := env.request(t, http.MethodGet, "/api/v1/system/roles/", env.adminToken, nil)
	page := decodeEnvelopeData[map[string]any](t, rolePage)
	if page["list"] == nil || page["total"] == nil {
		t.Fatalf("unexpected role page: %#v", page)
	}
	permissionID := insertPhase2Permission(t, env.pool, "smoke:menu:perm")
	createRoleResp := env.request(t, http.MethodPost, "/api/v1/system/roles/", env.adminToken, map[string]any{
		"name": "冒烟角色", "code": "smoke_role", "status": 1, "sort": 3, "isDefault": 0,
		"dataScope": 5, "permissionIds": []int32{permissionID}, "deptIds": []int32{},
	})
	role := decodeEnvelopeData[map[string]any](t, createRoleResp)
	roleID := int32(role["id"].(float64))
	if role["name"] != "冒烟角色" || role["dataScope"].(float64) != 5 {
		t.Fatalf("unexpected role: %#v", role)
	}
	assignResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID), env.adminToken, map[string]any{
		"menuIds": []int32{permissionID},
	})
	assigned := decodeEnvelopeData[[]int32](t, assignResp)
	if len(assigned) != 1 || assigned[0] != permissionID {
		t.Fatalf("unexpected assigned menus: %#v", assigned)
	}
	menuIDsResp := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/system/roles/%d/menu-ids/", roleID), env.adminToken, nil)
	if ids := decodeEnvelopeData[[]int32](t, menuIDsResp); len(ids) != 1 || ids[0] != permissionID {
		t.Fatalf("unexpected role menu ids: %#v", ids)
	}
	roleMenusResp := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID), env.adminToken, nil)
	roleMenus := decodeEnvelopeData[[]map[string]any](t, roleMenusResp)
	if len(roleMenus) != 0 {
		t.Fatalf("BUTTON permission should not appear in role menus: %#v", roleMenus)
	}

	// 用户分页、创建、详情、更新、选项
	userPage := env.request(t, http.MethodGet, "/api/v1/system/users/", env.adminToken, nil)
	usersData := decodeEnvelopeData[map[string]any](t, userPage)
	if usersData["list"] == nil || usersData["total"] == nil {
		t.Fatalf("unexpected user page: %#v", usersData)
	}
	createUserResp := env.request(t, http.MethodPost, "/api/v1/system/users/", env.adminToken, map[string]any{
		"username": "smoke_user", "password": "Smoke User Passphrase 2026", "name": "单伟",
		"deptId": tree[0]["id"], "roles": []int32{roleID},
	})
	createdUser := decodeEnvelopeData[map[string]any](t, createUserResp)
	userID := int32(createdUser["id"].(float64))
	if createdUser["username"] != "smoke_user" || createdUser["name"] != "单伟" {
		t.Fatalf("unexpected created user: %#v", createdUser)
	}
	pinyin := queryScalarText(t, env.pool, `SELECT name_pinyin FROM system_users WHERE id = $1`, userID)
	if pinyin != "shanwei danwei chanwei" {
		t.Fatalf("unexpected pinyin: %q", pinyin)
	}
	userOptions := env.request(t, http.MethodGet, "/api/v1/system/users/options/", env.adminToken, nil)
	optionList := decodeEnvelopeData[[]map[string]any](t, userOptions)
	if len(optionList) == 0 {
		t.Fatal("user options should not be empty")
	}
	userPerms := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/system/users/%d/permissions/", userID), env.adminToken, nil)
	userPermsData := decodeEnvelopeData[map[string]any](t, userPerms)
	if _, ok := userPermsData["results"].([]any); !ok {
		t.Fatalf("unexpected user permissions: %#v", userPermsData)
	}
}
