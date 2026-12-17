//go:build integration

package integration

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/redis/go-redis/v9"
)

func TestUserBatchDeletePreflightProtectedRetryAndScopeBlind(t *testing.T) {
	env := newPhase2Environment(t)
	deptVisible := insertPhase2Dept(t, env.pool, "批删可见部门", nil)
	deptHidden := insertPhase2Dept(t, env.pool, "批删隐藏部门", nil)
	deletePerm := insertPhase2Permission(t, env.pool, "system:users:delete")
	queryPerm := insertPhase2Permission(t, env.pool, "system:users:query")

	roleID := insertPhase2Role(t, env.pool, "批删操作员角色", "batch_delete_operator", 1, system.DataScopeCustom)
	attachRolePermissions(t, env.pool, roleID, deletePerm, queryPerm)
	attachRoleDepartments(t, env.pool, roleID, deptVisible)
	operatorID := insertPhase2User(t, env.pool, "batch_operator", "", "批删操作员", &deptHidden, 1, false)
	attachUserRoles(t, env.pool, operatorID, roleID)
	operatorToken := issueToken(t, env.tokens, operatorID, "batch_operator", "批删操作员", time.Now().UTC())

	visibleID := insertPhase2User(t, env.pool, "batch_visible", "", "可见目标", &deptVisible, 1, false)
	hiddenID := insertPhase2User(t, env.pool, "batch_hidden", "", "隐藏目标", &deptHidden, 1, false)

	// 初次批删范围预检：含不可见/不存在 ID 整批拒绝且不删除
	for _, payload := range []map[string]any{
		{"ids": []int32{visibleID, hiddenID}},
		{"ids": []int32{visibleID, 999999}},
	} {
		response := env.request(t, http.MethodDelete, "/api/v1/system/users/", operatorToken, payload)
		requireErrorEnvelope(t, response, http.StatusNotFound, 404)
		count := queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE id = ANY($1::int[])`, []int32{visibleID, hiddenID})
		if count != 2 {
			t.Fatalf("preflight failure must not delete any user, count=%d payload=%#v response=%s", count, payload, string(response.Raw))
		}
	}

	// 初次批删包含当前用户：当前用户 PROTECTED_OBJECT，其他目标成功
	response := env.request(t, http.MethodDelete, "/api/v1/system/users/", operatorToken, map[string]any{
		"ids": []int32{operatorID, visibleID},
	})
	result := decodeEnvelopeData[map[string]any](t, response)
	if result["status"] != "partial_failed" || result["totalCount"].(float64) != 2 ||
		result["successCount"].(float64) != 1 || result["failedCount"].(float64) != 1 ||
		result["processedCount"].(float64) != 2 {
		t.Fatalf("unexpected batch result: %#v", result)
	}
	failures := result["failures"].([]any)
	failure := failures[0].(map[string]any)
	if failure["objectId"] != fmt.Sprintf("%d", operatorID) || failure["errorCode"] != "PROTECTED_OBJECT" ||
		failure["message"] != "不能删除当前登录用户" || failure["retryable"] != false {
		t.Fatalf("unexpected protected failure: %#v", failure)
	}
	if failure["objectName"] != "批删操作员" {
		t.Fatalf("protected object name = %v", failure["objectName"])
	}
	successItems := result["successItems"].([]any)
	if successItems[0].(map[string]any)["objectId"] != fmt.Sprintf("%d", visibleID) {
		t.Fatalf("unexpected success item: %#v", successItems)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE id = $1`, visibleID) != 0 {
		t.Fatal("visible target should be deleted")
	}

	// 重复 ID 去重并保留对象名
	dupTarget := insertPhase2User(t, env.pool, "batch_dup", "", "重复目标", &deptVisible, 1, false)
	dupResp := env.request(t, http.MethodDelete, "/api/v1/system/users/", env.adminToken, map[string]any{
		"ids": []int32{dupTarget, dupTarget},
	})
	dupResult := decodeEnvelopeData[map[string]any](t, dupResp)
	if dupResult["totalCount"].(float64) != 1 || dupResult["successCount"].(float64) != 1 ||
		dupResult["successItems"].([]any)[0].(map[string]any)["objectName"] != "重复目标" {
		t.Fatalf("unexpected duplicate delete result: %#v", dupResult)
	}

	// 范围盲重试：受限操作者对隐藏真实 ID 与不存在 ID 返回完全一致的 NOT_FOUND 且不泄露对象名
	missingID := int32(999999)
	retryResp := env.request(t, http.MethodPost, "/api/v1/system/users/batch-delete/retry/", operatorToken, map[string]any{
		"ids": []int32{hiddenID, missingID},
	})
	retryResult := decodeEnvelopeData[map[string]any](t, retryResp)
	if retryResult["status"] != "failed" || retryResult["failedCount"].(float64) != 2 {
		t.Fatalf("unexpected restricted retry result: %#v", retryResult)
	}
	retryFailures := retryResult["failures"].([]any)
	first := retryFailures[0].(map[string]any)
	second := retryFailures[1].(map[string]any)
	for _, item := range []map[string]any{first, second} {
		if item["errorCode"] != "NOT_FOUND" || item["message"] != "用户不存在" ||
			item["objectName"] != "" || item["retryable"] != false {
			t.Fatalf("unexpected scope-blind retry failure: %#v", item)
		}
	}
	if first["objectId"] != fmt.Sprintf("%d", hiddenID) || second["objectId"] != fmt.Sprintf("%d", missingID) {
		t.Fatalf("retry objectIds = %#v / %#v", first, second)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE id = $1`, hiddenID) != 1 {
		t.Fatal("hidden user must remain after retry")
	}

	// 当前用户即使超出范围仍返回稳定的自删保护
	selfRetry := env.request(t, http.MethodPost, "/api/v1/system/users/batch-delete/retry/", operatorToken, map[string]any{
		"ids": []int32{operatorID},
	})
	selfResult := decodeEnvelopeData[map[string]any](t, selfRetry)
	selfFailure := selfResult["failures"].([]any)[0].(map[string]any)
	if selfFailure["errorCode"] != "PROTECTED_OBJECT" || selfFailure["objectName"] != "批删操作员" {
		t.Fatalf("unexpected self retry failure: %#v", selfFailure)
	}

	// 全量可见操作者重试已删除对象返回 ALREADY_DELETED 且无对象名
	alreadyDel := insertPhase2User(t, env.pool, "batch_already_deleted", "", "已删目标", &deptVisible, 1, false)
	decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodDelete, "/api/v1/system/users/", env.adminToken, map[string]any{
		"ids": []int32{alreadyDel},
	}))
	fullRetry := env.request(t, http.MethodPost, "/api/v1/system/users/batch-delete/retry/", env.adminToken, map[string]any{
		"ids": []int32{alreadyDel},
	})
	fullResult := decodeEnvelopeData[map[string]any](t, fullRetry)
	fullFailure := fullResult["failures"].([]any)[0].(map[string]any)
	if fullFailure["errorCode"] != "ALREADY_DELETED" || fullFailure["message"] != "用户已不存在" ||
		fullFailure["objectName"] != "" || fullFailure["retryable"] != false {
		t.Fatalf("unexpected full-scope retry failure: %#v", fullFailure)
	}

	// 非法批量 ID 校验
	for _, ids := range []any{[]any{}, []any{0}, []any{-1}, []any{"1"}, []any{true}} {
		invalidResp := env.request(t, http.MethodDelete, "/api/v1/system/users/", env.adminToken, map[string]any{"ids": ids})
		requireErrorEnvelope(t, invalidResp, http.StatusBadRequest, 400)
	}
}

func TestRoleBatchDeleteProtectedScopeAndRetry(t *testing.T) {
	env := newPhase2Environment(t)
	protectedID := insertPhase2Role(t, env.pool, "超级管理员", "superadmin_extra", 1, 1)
	targetID := insertPhase2Role(t, env.pool, "可删角色一", "deletable_one", 1, 1)
	response := env.request(t, http.MethodDelete, "/api/v1/system/roles/", env.adminToken, map[string]any{
		"ids": []int32{protectedID, targetID},
	})
	result := decodeEnvelopeData[map[string]any](t, response)
	if result["status"] != "partial_failed" || result["successCount"].(float64) != 1 || result["failedCount"].(float64) != 1 {
		t.Fatalf("unexpected role batch result: %#v", result)
	}
	failure := result["failures"].([]any)[0].(map[string]any)
	if failure["objectId"] != fmt.Sprintf("%d", protectedID) || failure["errorCode"] != "PROTECTED_OBJECT" ||
		failure["objectName"] != "超级管理员" || failure["message"] != "系统角色不可删除" || failure["retryable"] != false {
		t.Fatalf("unexpected protected role failure: %#v", failure)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles WHERE id = $1`, protectedID) != 1 ||
		queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles WHERE id = $1`, targetID) != 0 {
		t.Fatal("unexpected role existence after batch delete")
	}

	// 缺失 ID 预检整批拒绝
	preflightTarget := insertPhase2Role(t, env.pool, "预检角色", "preflight_role", 1, 1)
	preflightResp := env.request(t, http.MethodDelete, "/api/v1/system/roles/", env.adminToken, map[string]any{
		"ids": []int32{preflightTarget, 999999},
	})
	requireErrorEnvelope(t, preflightResp, http.StatusNotFound, 404)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles WHERE id = $1`, preflightTarget) != 1 {
		t.Fatal("preflight target role should remain")
	}

	// 范围外持有者阻止单删/批删/重试
	deptOwned := insertPhase2Dept(t, env.pool, "角色持有者范围部门", nil)
	deptHidden := insertPhase2Dept(t, env.pool, "角色持有者范围外部门", nil)
	roleDeletePerm := insertPhase2Permission(t, env.pool, "system:roles:delete")
	roleQueryPerm := insertPhase2Permission(t, env.pool, "system:roles:query")
	operatorRole := insertPhase2Role(t, env.pool, "委派删除角色", "delegated_delete_role", 1, system.DataScopeCustom)
	attachRolePermissions(t, env.pool, operatorRole, roleDeletePerm, roleQueryPerm)
	attachRoleDepartments(t, env.pool, operatorRole, deptOwned)
	operatorID := insertPhase2User(t, env.pool, "role_delete_operator", "", "角色删除操作员", &deptOwned, 1, false)
	attachUserRoles(t, env.pool, operatorID, operatorRole)
	operatorToken := issueToken(t, env.tokens, operatorID, "role_delete_operator", "角色删除操作员", time.Now().UTC())

	lowRole := insertPhase2Role(t, env.pool, "低权限角色", "low_scoped_role", 1, 2)
	attachRolePermissions(t, env.pool, lowRole, roleQueryPerm)
	holderID := insertPhase2User(t, env.pool, "outside_role_holder", "", "范围外持有者", &deptHidden, 1, false)
	attachUserRoles(t, env.pool, holderID, lowRole)

	singleDelete := env.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/system/roles/%d/", lowRole), operatorToken, nil)
	requireErrorEnvelope(t, singleDelete, http.StatusForbidden, 403)
	batchDelete := env.request(t, http.MethodDelete, "/api/v1/system/roles/", operatorToken, map[string]any{
		"ids": []int32{lowRole},
	})
	batchResult := decodeEnvelopeData[map[string]any](t, batchDelete)
	batchFailure := batchResult["failures"].([]any)[0].(map[string]any)
	if batchFailure["errorCode"] != "PERMISSION_DENIED" || batchFailure["objectName"] != "低权限角色" {
		t.Fatalf("unexpected outside holder failure: %#v", batchFailure)
	}
	retryDelete := env.request(t, http.MethodPost, "/api/v1/system/roles/batch-delete/retry/", operatorToken, map[string]any{
		"ids": []int32{lowRole},
	})
	retryResult := decodeEnvelopeData[map[string]any](t, retryDelete)
	retryFailure := retryResult["failures"].([]any)[0].(map[string]any)
	if retryFailure["errorCode"] != "PERMISSION_DENIED" || retryFailure["objectName"] != "" {
		t.Fatalf("unexpected retry failure: %#v", retryFailure)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles WHERE id = $1`, lowRole) != 1 {
		t.Fatal("outside holder role must not be deleted")
	}

	// 重试删除内置受保护角色不泄露对象名
	protectedRetry := env.request(t, http.MethodPost, "/api/v1/system/roles/batch-delete/retry/", env.adminToken, map[string]any{
		"ids": []int32{protectedID},
	})
	protectedResult := decodeEnvelopeData[map[string]any](t, protectedRetry)
	protectedFailure := protectedResult["failures"].([]any)[0].(map[string]any)
	if protectedFailure["errorCode"] != "PROTECTED_OBJECT" || protectedFailure["objectName"] != "" {
		t.Fatalf("unexpected protected role retry failure: %#v", protectedFailure)
	}

	// 角色重试已删除返回 ALREADY_DELETED 且对象名为空
	retryDeleted := env.request(t, http.MethodPost, "/api/v1/system/roles/batch-delete/retry/", env.adminToken, map[string]any{
		"ids": []int32{targetID},
	})
	deletedResult := decodeEnvelopeData[map[string]any](t, retryDeleted)
	deletedFailure := deletedResult["failures"].([]any)[0].(map[string]any)
	if deletedFailure["errorCode"] != "ALREADY_DELETED" || deletedFailure["objectName"] != "" ||
		deletedFailure["message"] != "角色已不存在" {
		t.Fatalf("unexpected role retry missing failure: %#v", deletedFailure)
	}

	// 正常重试删除成功时返回对象名
	retrySuccessRole := insertPhase2Role(t, env.pool, "重试成功角色", "retry_success_role", 1, 1)
	retrySuccess := env.request(t, http.MethodPost, "/api/v1/system/roles/batch-delete/retry/", env.adminToken, map[string]any{
		"ids": []int32{retrySuccessRole},
	})
	successResult := decodeEnvelopeData[map[string]any](t, retrySuccess)
	if successResult["status"] != "succeeded" || successResult["successCount"].(float64) != 1 {
		t.Fatalf("unexpected retry success result: %#v", successResult)
	}
	successItem := successResult["successItems"].([]any)[0].(map[string]any)
	if successItem["objectId"] != fmt.Sprintf("%d", retrySuccessRole) || successItem["objectName"] != "重试成功角色" {
		t.Fatalf("unexpected retry success item: %#v", successItem)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_roles WHERE id = $1`, retrySuccessRole) != 0 {
		t.Fatal("retry success role should be deleted")
	}
}

type failingRevokeStore struct {
	auth.StateStore
}

func (failingRevokeStore) RevokeAllUserTokens(context.Context, int32, time.Time, time.Duration) error {
	return auth.ErrStoreUnavailable
}

func TestResetPasswordRevokesTokensAndRejectsInvalidOrUnavailable(t *testing.T) {
	env := newPhase2Environment(t)
	targetID := insertPhase2User(t, env.pool, "reset_target", "Initial Password 2026", "重置目标", nil, 1, false)

	login := env.loginSuccess(t, "reset_target", "Initial Password 2026")
	oldAccess := login.AccessToken
	oldRefresh := login.RefreshToken
	requireSuccessEnvelope(t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", oldAccess, nil))

	// 空密码与两次密码不一致均 422，且不回退默认密码或修改旧密码
	for _, payload := range []map[string]any{
		{"password": "", "confirm_password": ""},
		{"password": "New Reset Password 2026", "confirm_password": "Different Password 2026"},
		{"password": "New Reset Password 2026"},
	} {
		response := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/password/reset/", targetID), env.adminToken, payload)
		requireErrorEnvelope(t, response, http.StatusUnprocessableEntity, 422)
	}

	newPassword := "New Reset Password 2026"
	resetResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/password/reset/", targetID), env.adminToken, map[string]any{
		"password": newPassword, "confirm_password": newPassword,
	})
	requireSuccessEnvelope(t, resetResp)
	if resetResp.Envelope.Message != "密码重置成功" || string(resetResp.Envelope.Data) != "null" {
		t.Fatalf("unexpected reset response: %s", string(resetResp.Raw))
	}

	// 既有 Access/Refresh Token 立即失效
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", oldAccess, nil), http.StatusUnauthorized, 40001)
	requireErrorEnvelope(t, env.request(t, http.MethodPost, "/api/v1/oauth/refresh-token/", "", map[string]string{
		"refreshToken": oldRefresh,
	}), http.StatusUnauthorized, 40002)
	requireErrorEnvelope(t, env.login(t, "reset_target", "Initial Password 2026"), http.StatusUnauthorized, 40000)

	// 新密码可登录且新令牌在同一秒内仍可用
	newLogin := env.loginSuccess(t, "reset_target", newPassword)
	requireSuccessEnvelope(t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", newLogin.AccessToken, nil))

	// POST 兼容入口使用显式配置默认密码
	postReset := env.request(t, http.MethodPost, fmt.Sprintf("/api/v1/system/users/%d/password/reset/", targetID), env.adminToken, nil)
	requireSuccessEnvelope(t, postReset)
	requireSuccessEnvelope(t, env.login(t, "reset_target", integrationDefault))

	// Redis 撤销失败时拒绝更新密码
	beforeHash := queryScalarText(t, env.pool, `SELECT password FROM system_users WHERE id = $1`, targetID)
	failingService := system.NewService(
		env.pool,
		failingRevokeStore{},
		auth.NewAccessCache(env.redisClient),
		system.ServiceConfig{
			DefaultPassword:   integrationDefault,
			PasswordMinLength: auth.MinPasswordLength,
			PasswordMaxLength: auth.MaxPasswordLength,
			RefreshTokenTTL:   7 * 24 * time.Hour,
		},
	)
	actor := auth.Principal{
		ID:          env.adminID,
		Username:    "admin",
		Name:        "超级管理员",
		IsActive:    1,
		IsSuperuser: true,
	}
	err := failingService.ResetUserPassword(
		context.Background(),
		&actor,
		targetID,
		system.UserResetPasswordInput{Password: &newPassword},
	)
	if err == nil {
		t.Fatal("reset password should fail when revocation store fails")
	}
	if !strings.Contains(err.Error(), "旧令牌撤销失败") {
		t.Fatalf("unexpected reset error: %v", err)
	}
	afterHash := queryScalarText(t, env.pool, `SELECT password FROM system_users WHERE id = $1`, targetID)
	if beforeHash != afterHash {
		t.Fatal("password should remain unchanged when Redis revocation fails")
	}
}

func TestAccessCacheVersionInvalidationAndFallback(t *testing.T) {
	env := newPhase2Environment(t)
	ctx := context.Background()
	queryUsersPerm := insertPhase2Permission(t, env.pool, "system:users:query")
	menuPermID := queryScalarInt32(
		t,
		env.pool,
		`INSERT INTO system_permissions (name, type, route_name, route_path, component, sort, visible, keep_alive)
		 VALUES ('缓存失效菜单', 'MENU', 'CacheInvalidateMenu', '/cache-menu', 'system/cache/index', 1, 1, true) RETURNING id`,
	)
	roleID := insertPhase2Role(t, env.pool, "权限缓存角色", "access_cache_role", 1, 1)
	attachRolePermissions(t, env.pool, roleID, queryUsersPerm, menuPermID)
	observerID := insertPhase2User(t, env.pool, "access_observer", "", "权限缓存观察者", nil, 1, false)
	attachUserRoles(t, env.pool, observerID, roleID)
	observerToken := issueToken(t, env.tokens, observerID, "access_observer", "权限缓存观察者", time.Now().UTC())

	readUserVersion := func() int {
		value, err := env.redisClient.Get(ctx, fmt.Sprintf("dvadmin:access:version:user:%d", observerID)).Int()
		if err != nil {
			return 0
		}
		return value
	}

	requireSuccessEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil))
	info := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil))
	if !containsAnyString(info["perms"], "system:users:query") {
		t.Fatalf("observer info perms missing query: %#v", info)
	}
	routes := decodeEnvelopeData[[]map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/menus/routes/", observerToken, nil))
	if !routeTreeContainsName(routes, "缓存失效菜单") {
		t.Fatalf("observer routes missing menu: %#v", routes)
	}

	// 角色菜单变更：用户版本递增，旧权限立即失效
	versionBefore := readUserVersion()
	assignResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID), env.adminToken, map[string]any{
		"menuIds": []int32{menuPermID},
	})
	requireSuccessEnvelope(t, assignResp)
	if readUserVersion() != versionBefore+1 {
		t.Fatalf("user version not incremented: before=%d after=%d", versionBefore, readUserVersion())
	}
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil), http.StatusForbidden, 403)
	info = decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil))
	if containsAnyString(info["perms"], "system:users:query") {
		t.Fatalf("info perms should be invalidated: %#v", info)
	}

	// 重新授权立即生效
	assignResp = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/menus/", roleID), env.adminToken, map[string]any{
		"menuIds": []int32{queryUsersPerm, menuPermID},
	})
	requireSuccessEnvelope(t, assignResp)
	requireSuccessEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil))
	info = decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil))
	if !containsAnyString(info["perms"], "system:users:query") {
		t.Fatalf("reassigned permission not visible: %#v", info)
	}

	// 角色状态变更同样递增用户版本
	disableResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/", roleID), env.adminToken, map[string]any{
		"status": 0,
	})
	requireSuccessEnvelope(t, disableResp)
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil), http.StatusForbidden, 403)
	info = decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil))
	if containsAnyString(info["perms"], "system:users:query") {
		t.Fatalf("disabled role permissions should not appear: %#v", info)
	}
	routes = decodeEnvelopeData[[]map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/menus/routes/", observerToken, nil))
	if len(routes) != 0 {
		t.Fatalf("disabled role menus should disappear: %#v", routes)
	}

	// 恢复角色并验证用户角色变更缓存失效
	requireSuccessEnvelope(t, env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/roles/%d/", roleID), env.adminToken, map[string]any{
		"status": 1,
	}))
	role2ID := insertPhase2Role(t, env.pool, "仅菜单角色", "access_cache_menu_only", 1, 1)
	attachRolePermissions(t, env.pool, role2ID, menuPermID)
	changeRolesResp := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", observerID), env.adminToken, map[string]any{
		"roles": []int32{role2ID},
	})
	requireSuccessEnvelope(t, changeRolesResp)
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil), http.StatusForbidden, 403)
	info = decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", observerToken, nil))
	if containsAnyString(info["perms"], "system:users:query") {
		t.Fatalf("role reassignment should invalidate query permission: %#v", info)
	}

	// 角色删除同样失效受影响用户缓存
	role3ID := insertPhase2Role(t, env.pool, "待删缓存角色", "access_cache_deleted_role", 1, 1)
	attachRolePermissions(t, env.pool, role3ID, queryUsersPerm)
	requireSuccessEnvelope(t, env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", observerID), env.adminToken, map[string]any{
		"roles": []int32{role3ID},
	}))
	requireSuccessEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil))

	// Redis 缓存不可用时 HasPermission 直接回查 PostgreSQL
	brokenRedis := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   0,
	})
	defer func() { _ = brokenRedis.Close() }()
	fallbackService := system.NewService(
		env.pool,
		nil,
		auth.NewAccessCache(brokenRedis),
		system.ServiceConfig{PasswordMinLength: 15, PasswordMaxLength: 128, RefreshTokenTTL: 7 * 24 * time.Hour},
	)
	observerPrincipal := auth.Principal{ID: observerID, Username: "access_observer", IsActive: 1}
	allowed, err := fallbackService.HasPermission(ctx, observerPrincipal, "system:users:query")
	if err != nil || !allowed {
		t.Fatalf("broken cache fallback HasPermission() = %v, %v", allowed, err)
	}
	denied, err := fallbackService.HasPermission(ctx, observerPrincipal, "system:users:delete")
	if err != nil || denied {
		t.Fatalf("broken cache fallback missing permission = %v, %v", denied, err)
	}

	deleteRoleResp := env.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/system/roles/%d/", role3ID), env.adminToken, nil)
	requireSuccessEnvelope(t, deleteRoleResp)
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/", observerToken, nil), http.StatusForbidden, 403)
}

func containsAnyString(value any, target string) bool {
	list, ok := value.([]any)
	if !ok {
		return false
	}
	for _, item := range list {
		if text, ok := item.(string); ok && text == target {
			return true
		}
	}
	return false
}

type toggleScriptFailureHook struct {
	failScripts atomic.Bool
}

func (h *toggleScriptFailureHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (h *toggleScriptFailureHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (h *toggleScriptFailureHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		name := strings.ToLower(cmd.Name())
		if h.failScripts.Load() && (name == "eval" || name == "evalsha") {
			return fmt.Errorf("injected script failure")
		}
		return next(ctx, cmd)
	}
}

func TestAccessCacheRecoveryAfterFailedInvalidationWithRealRedisAndPostgres(t *testing.T) {
	env := newPhase2Environment(t)
	ctx := context.Background()
	permissionID := insertPhase2Permission(t, env.pool, "recovery:old")
	roleID := insertPhase2Role(t, env.pool, "恢复回归角色", "recovery_regression_role", 1, 1)
	attachRolePermissions(t, env.pool, roleID, permissionID)
	userID := insertPhase2User(t, env.pool, "recovery_regression_user", "", "恢复回归用户", nil, 1, false)
	attachUserRoles(t, env.pool, userID, roleID)

	options := *env.redisClient.Options()
	recoveryClient := redis.NewClient(&options)
	defer func() { _ = recoveryClient.Close() }()
	hook := &toggleScriptFailureHook{}
	recoveryClient.AddHook(hook)
	cache := auth.NewAccessCache(recoveryClient)
	loads := 0
	loader := func(ctx context.Context) ([]string, error) {
		loads++
		rows, err := env.pool.Query(
			ctx,
			`SELECT DISTINCT p.perm
			 FROM system_permissions p
			 INNER JOIN system_roles_to_system_permissions rp ON rp.permissions_id = p.id
			 INNER JOIN system_roles r ON r.id = rp.roles_id
			 INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
			 WHERE ur.users_id = $1
			   AND r.status = 1
			   AND p.perm IS NOT NULL
			   AND p.perm <> ''
			 ORDER BY p.perm`,
			userID,
		)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		permissions := make([]string, 0)
		for rows.Next() {
			var permission *string
			if err := rows.Scan(&permission); err != nil {
				return nil, err
			}
			if permission != nil && *permission != "" {
				permissions = append(permissions, *permission)
			}
		}
		return permissions, rows.Err()
	}

	permissions, err := cache.CachedPermissions(ctx, userID, loader)
	if err != nil || len(permissions) != 1 || permissions[0] != "recovery:old" || loads != 1 {
		t.Fatalf("warm permissions = %#v, %v loads=%d", permissions, err, loads)
	}
	execSQL(
		t,
		env.pool,
		`DELETE FROM system_roles_to_system_permissions WHERE roles_id = $1 AND permissions_id = $2`,
		roleID,
		permissionID,
	)
	hook.failScripts.Store(true)
	if err := cache.BumpUserVersions(ctx, []int32{userID}); !errors.Is(err, auth.ErrStoreUnavailable) {
		t.Fatalf("BumpUserVersions() error = %v", err)
	}
	hook.failScripts.Store(false)

	permissions, err = cache.CachedPermissions(ctx, userID, loader)
	if err != nil || len(permissions) != 0 || loads != 2 {
		t.Fatalf("recovered permissions = %#v, %v loads=%d", permissions, err, loads)
	}
	globalVersion, err := env.redisClient.Get(ctx, auth.AccessGlobalVersionKey()).Int()
	if err != nil || globalVersion < 1 {
		t.Fatalf("global version = %d, err=%v", globalVersion, err)
	}
	permissions, err = cache.CachedPermissions(ctx, userID, loader)
	if err != nil || len(permissions) != 0 || loads != 2 {
		t.Fatalf("post-recovery cache hit permissions = %#v, %v loads=%d", permissions, err, loads)
	}
}
