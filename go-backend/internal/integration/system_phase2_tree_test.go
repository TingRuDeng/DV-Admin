//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func (e *phase2Environment) createDept(t *testing.T, name string, parentID *int32) int32 {
	t.Helper()
	payload := map[string]any{"name": name, "status": 1, "sort": 1}
	if parentID != nil {
		payload["parentId"] = *parentID
	}
	response := e.request(t, http.MethodPost, "/api/v1/system/departments/", e.adminToken, payload)
	data := decodeEnvelopeData[map[string]any](t, response)
	return int32(data["id"].(float64))
}

func (e *phase2Environment) getDeptParent(t *testing.T, deptID int32) *int32 {
	t.Helper()
	var parentID *int32
	if err := e.pool.QueryRow(
		t.Context(),
		`SELECT parent_id FROM system_departments WHERE id = $1`,
		deptID,
	).Scan(&parentID); err != nil {
		t.Fatalf("query dept parent: %v", err)
	}
	return parentID
}

func TestDepartmentTreeGuardsAndAtomicBatchDelete(t *testing.T) {
	env := newPhase2Environment(t)

	// 父不存在（含 parentId=0）
	for _, parentID := range []int32{999999, 0} {
		response := env.request(t, http.MethodPost, "/api/v1/system/departments/", env.adminToken, map[string]any{
			"name": "孤儿部门", "parentId": parentID,
		})
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	}

	root := env.createDept(t, "根部门", nil)
	child := env.createDept(t, "子部门", &root)
	grandchild := env.createDept(t, "孙部门", &child)

	// 自指与后代成环拒绝
	response := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/departments/%d/", root), env.adminToken, map[string]any{
		"parentId": root,
	})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	for _, descendant := range []int32{child, grandchild} {
		response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/departments/%d/", root), env.adminToken, map[string]any{
			"parentId": descendant,
		})
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	}

	// 存量环检测
	cycleA := insertPhase2Dept(t, env.pool, "存量环A", nil)
	cycleB := insertPhase2Dept(t, env.pool, "存量环B", nil)
	cycleC := insertPhase2Dept(t, env.pool, "存量环C", nil)
	execSQL(t, env.pool, `UPDATE system_departments SET parent_id = $1 WHERE id = $2`, cycleC, cycleB)
	execSQL(t, env.pool, `UPDATE system_departments SET parent_id = $1 WHERE id = $2`, cycleB, cycleC)
	response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/departments/%d/", cycleA), env.adminToken, map[string]any{
		"parentId": cycleB,
	})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)

	// 合法跨层移动与显式移回顶级
	otherRoot := env.createDept(t, "另一根部门", nil)
	response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/departments/%d/", grandchild), env.adminToken, map[string]any{
		"parentId": otherRoot,
	})
	decodeEnvelopeData[map[string]any](t, response)
	if parent := env.getDeptParent(t, grandchild); parent == nil || *parent != otherRoot {
		t.Fatalf("cross-layer move failed: %v", parent)
	}
	response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/departments/%d/", grandchild), env.adminToken, map[string]any{
		"parentId": nil,
	})
	decodeEnvelopeData[map[string]any](t, response)
	if parent := env.getDeptParent(t, grandchild); parent != nil {
		t.Fatalf("move to root failed: %v", *parent)
	}

	// 单删存在子部门拒绝
	response = env.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/system/departments/%d/", root), env.adminToken, nil)
	requireAnyErrorEnvelope(t, response)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_departments WHERE id = $1`, root) != 1 {
		t.Fatal("department with child must not be deleted")
	}

	// 批量删：批外子部门整批回滚
	leaf := env.createDept(t, "独立叶子", nil)
	response = env.request(t, http.MethodDelete, "/api/v1/system/departments/", env.adminToken, map[string]any{
		"ids": []int32{root, leaf},
	})
	requireAnyErrorEnvelope(t, response)
	for _, id := range []int32{root, child, leaf} {
		if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_departments WHERE id = $1`, id) != 1 {
			t.Fatalf("department %d should remain after rollback", id)
		}
	}
	if parent := env.getDeptParent(t, child); parent == nil || *parent != root {
		t.Fatalf("rollback should preserve child parent: %v", parent)
	}

	// 批量删：缺失 ID 整批回滚
	response = env.request(t, http.MethodDelete, "/api/v1/system/departments/", env.adminToken, map[string]any{
		"ids": []int32{leaf, 999999},
	})
	requireErrorEnvelope(t, response, http.StatusNotFound, 404)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_departments WHERE id = $1`, leaf) != 1 {
		t.Fatal("leaf should remain when batch contains missing id")
	}

	// 批量删：批内父子孙同时删除成功（顺序打乱）
	batchParent := env.createDept(t, "批内父", nil)
	batchChild := env.createDept(t, "批内子", &batchParent)
	batchGrandchild := env.createDept(t, "批内孙", &batchChild)
	response = env.request(t, http.MethodDelete, "/api/v1/system/departments/", env.adminToken, map[string]any{
		"ids": []int32{batchGrandchild, batchParent, batchChild},
	})
	requireSuccessEnvelope(t, response)
	if count := queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_departments WHERE id = ANY($1::int[])`, []int32{batchParent, batchChild, batchGrandchild}); count != 0 {
		t.Fatalf("batch delete left %d rows", count)
	}

	// 非正整数 ID 拒绝
	response = env.request(t, http.MethodDelete, "/api/v1/system/departments/", env.adminToken, map[string]any{
		"ids": []any{0},
	})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	_ = otherRoot
}

func TestMenuTreeGuardsAndGlobalCacheInvalidation(t *testing.T) {
	env := newPhase2Environment(t)

	// 父不存在
	response := env.request(t, http.MethodPost, "/api/v1/system/menus/", env.adminToken, map[string]any{
		"name": "孤儿菜单", "type": "MENU", "parentId": 0,
	})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)

	createMenu := func(payload map[string]any) int32 {
		t.Helper()
		resp := env.request(t, http.MethodPost, "/api/v1/system/menus/", env.adminToken, payload)
		data := decodeEnvelopeData[map[string]any](t, resp)
		return int32(data["id"].(float64))
	}
	root := createMenu(map[string]any{"name": "缓存根菜单", "type": "CATALOG", "routeName": "CacheRoot", "routePath": "/cache-root", "component": "Layout"})
	child := createMenu(map[string]any{"name": "缓存子菜单", "type": "MENU", "routeName": "CacheChild", "routePath": "child", "component": "system/cache/index", "parentId": root})

	// 自指与后代成环
	response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/menus/%d/", root), env.adminToken, map[string]any{"parentId": root})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
	response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/menus/%d/", root), env.adminToken, map[string]any{"parentId": child})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)

	// 存量环
	cycleA := createMenu(map[string]any{"name": "菜单环A", "type": "MENU"})
	cycleB := createMenu(map[string]any{"name": "菜单环B", "type": "MENU"})
	cycleC := createMenu(map[string]any{"name": "菜单环C", "type": "MENU"})
	execSQL(t, env.pool, `UPDATE system_permissions SET parent_id = $1 WHERE id = $2`, cycleC, cycleB)
	execSQL(t, env.pool, `UPDATE system_permissions SET parent_id = $1 WHERE id = $2`, cycleB, cycleC)
	response = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/menus/%d/", cycleA), env.adminToken, map[string]any{"parentId": cycleB})
	requireErrorEnvelope(t, response, http.StatusBadRequest, 400)

	// 删除存在子菜单拒绝
	response = env.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/system/menus/%d/", root), env.adminToken, nil)
	requireAnyErrorEnvelope(t, response)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_permissions WHERE id = $1`, root) != 1 {
		t.Fatal("menu with child must not be deleted")
	}

	// 准备普通用户读取 /info/ 与 /menus/routes/，先预热权限与菜单缓存
	permissionID := insertPhase2Permission(t, env.pool, "system:users:query")
	roleID := insertPhase2Role(t, env.pool, "缓存观察角色", "cache_observer", 1, 1)
	attachRolePermissions(t, env.pool, roleID, permissionID, root, child)
	observerID := insertPhase2User(t, env.pool, "cache_observer", "", "缓存观察者", nil, 1, false)
	attachUserRoles(t, env.pool, observerID, roleID)
	observerToken := issueToken(t, env.tokens, observerID, "cache_observer", "缓存观察者", time.Now().UTC())

	infoResponse := env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil)
	info := decodeEnvelopeData[map[string]any](t, infoResponse)
	if perms, _ := info["perms"].([]any); len(perms) == 0 {
		t.Fatalf("observer perms should not be empty: %#v", info)
	}
	routesResponse := env.request(t, http.MethodGet, "/api/v1/oauth/menus/routes/", observerToken, nil)
	routes := decodeEnvelopeData[[]map[string]any](t, routesResponse)
	if !routeTreeContainsName(routes, "缓存根菜单") || !routeTreeContainsName(routes, "缓存子菜单") {
		t.Fatalf("routes missing cached menus: %#v", routes)
	}
	ctx := context.Background()
	readVersion := func(key string) int {
		value, err := env.redisClient.Get(ctx, key).Int()
		if err != nil {
			return 0
		}
		return value
	}
	globalBefore := readVersion("dvadmin:access:version:global")
	userBefore := readVersion(fmt.Sprintf("dvadmin:access:version:user:%d", observerID))
	permissionsKey := fmt.Sprintf("dvadmin:access:permissions:%d:g:%d:u:%d", observerID, globalBefore, userBefore)
	menusKey := fmt.Sprintf("dvadmin:access:menus:%d:g:%d:u:%d", observerID, globalBefore, userBefore)
	if err := env.redisClient.Get(ctx, permissionsKey).Err(); err != nil {
		t.Fatalf("permissions cache key %s missing: %v", permissionsKey, err)
	}
	if err := env.redisClient.Get(ctx, menusKey).Err(); err != nil {
		t.Fatalf("menus cache key %s missing: %v", menusKey, err)
	}

	// 修改菜单后全局版本递增，旧路由缓存立即失效并返回新字段
	updateResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/menus/%d/", child), env.adminToken, map[string]any{
		"name": "缓存子菜单已更新", "routePath": "child-updated",
	})
	decodeEnvelopeData[map[string]any](t, updateResp)
	globalAfter := readVersion("dvadmin:access:version:global")
	if globalAfter != globalBefore+1 {
		t.Fatalf("global version after update = %d, want %d", globalAfter, globalBefore+1)
	}
	newRoutesResp := env.request(t, http.MethodGet, "/api/v1/oauth/menus/routes/", observerToken, nil)
	newRoutes := decodeEnvelopeData[[]map[string]any](t, newRoutesResp)
	if !routeTreeContainsName(newRoutes, "缓存子菜单已更新") {
		t.Fatalf("routes did not refresh after menu update: %#v", newRoutes)
	}
	newMenusKey := fmt.Sprintf("dvadmin:access:menus:%d:g:%d:u:%d", observerID, globalAfter, userBefore)
	if err := env.redisClient.Get(ctx, newMenusKey).Err(); err != nil {
		t.Fatalf("new menus cache key %s missing: %v", newMenusKey, err)
	}

	// 缓存键缺失时直接回查 PostgreSQL，仍返回正确权限
	if err := env.redisClient.Del(ctx, fmt.Sprintf("dvadmin:access:permissions:%d:g:%d:u:%d", observerID, globalAfter, userBefore)).Err(); err != nil {
		t.Fatalf("delete cache key: %v", err)
	}
	refreshedInfo := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil))
	if perms, _ := refreshedInfo["perms"].([]any); len(perms) == 0 {
		t.Fatalf("refreshed perms should query PG: %#v", refreshedInfo)
	}
}

func routeTreeContainsName(routes []map[string]any, target string) bool {
	for _, route := range routes {
		meta, _ := route["meta"].(map[string]any)
		if meta != nil {
			if title, _ := meta["title"].(string); title == target || strings.Contains(title, target) {
				return true
			}
		}
		if children, ok := route["children"].([]any); ok {
			childRoutes := make([]map[string]any, 0, len(children))
			for _, child := range children {
				if childMap, ok := child.(map[string]any); ok {
					childRoutes = append(childRoutes, childMap)
				}
			}
			if routeTreeContainsName(childRoutes, target) {
				return true
			}
		}
	}
	return false
}
