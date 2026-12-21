//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type scopeRoleSpec struct {
	scope  int32
	status int32
	depts  []int32
}

func createScopeRole(
	t *testing.T,
	pool *pgxpool.Pool,
	username string,
	index int,
	queryPermissionID int32,
	spec scopeRoleSpec,
) int32 {
	t.Helper()
	name := fmt.Sprintf("scope_role_%s_%d", username, index)
	roleID := insertPhase2Role(t, pool, name, name, spec.status, spec.scope)
	attachRolePermissions(t, pool, roleID, queryPermissionID)
	if len(spec.depts) > 0 {
		attachRoleDepartments(t, pool, roleID, spec.depts...)
	}
	return roleID
}

func userDeptID(t *testing.T, pool *pgxpool.Pool, userID int32) *int32 {
	t.Helper()
	var deptID *int32
	if err := pool.QueryRow(context.Background(), `SELECT dept_id FROM system_users WHERE id = $1`, userID).Scan(&deptID); err != nil {
		t.Fatalf("query user dept: %v", err)
	}
	return deptID
}

func TestDataScopeFiveLevelMatrix(t *testing.T) {
	env := newPhase2Environment(t)
	queryPermissionID := insertPhase2Permission(t, env.pool, "system:users:query")

	deptA := insertPhase2Dept(t, env.pool, "范围部门A", nil)
	deptB := insertPhase2Dept(t, env.pool, "范围部门B", &deptA)
	deptC := insertPhase2Dept(t, env.pool, "范围部门C", &deptB)
	deptD := insertPhase2Dept(t, env.pool, "范围部门D", nil)
	deptE := insertPhase2Dept(t, env.pool, "范围部门E", nil)

	insertTarget := func(username string, deptID *int32) int32 {
		return insertPhase2User(t, env.pool, username, "", username, deptID, 1, false)
	}
	insertTarget("u_a", &deptA)
	insertTarget("u_b", &deptB)
	insertTarget("u_c", &deptC)
	insertTarget("u_d", &deptD)
	insertTarget("u_e", &deptE)
	insertTarget("u_none", nil)

	newOperator := func(username string, deptID *int32, specs ...scopeRoleSpec) (int32, string) {
		userID := insertPhase2User(t, env.pool, username, "", username, deptID, 1, false)
		roleIDs := make([]int32, 0, len(specs))
		for index, spec := range specs {
			roleIDs = append(roleIDs, createScopeRole(t, env.pool, username, index, queryPermissionID, spec))
		}
		attachUserRoles(t, env.pool, userID, roleIDs...)
		token := issueToken(t, env.tokens, userID, username, username, time.Now().UTC())
		return userID, token
	}

	visible := func(token string) map[string]struct{} {
		t.Helper()
		response := env.request(t, http.MethodGet, "/api/v1/system/users/?pageSize=100", token, nil)
		page := decodeEnvelopeData[map[string]any](t, response)
		list, _ := page["list"].([]any)
		if int(page["total"].(float64)) != len(list) {
			t.Fatalf("total mismatch: %#v", page)
		}
		result := make(map[string]struct{}, len(list))
		for _, raw := range list {
			item := raw.(map[string]any)
			result[item["username"].(string)] = struct{}{}
		}
		return result
	}
	assertSet := func(t *testing.T, got map[string]struct{}, want ...string) {
		t.Helper()
		wantSet := make(map[string]struct{}, len(want))
		for _, item := range want {
			wantSet[item] = struct{}{}
		}
		if !reflect.DeepEqual(got, wantSet) {
			t.Fatalf("visible = %#v, want %#v", got, wantSet)
		}
	}

	// 1. ALL：先验证当前库全量可见
	_, allToken := newOperator("op_all", &deptB, scopeRoleSpec{scope: 1, status: 1})
	assertSet(t, visible(allToken),
		"admin", "visitor", "op_all", "u_a", "u_b", "u_c", "u_d", "u_e", "u_none")

	// 2. SELF
	_, selfToken := newOperator("op_self", &deptA, scopeRoleSpec{scope: 2, status: 1})
	assertSet(t, visible(selfToken), "op_self")

	// 3. DEPT：独立部门避免其他操作者污染集合
	deptSingle := insertPhase2Dept(t, env.pool, "独立部门", nil)
	insertTarget("u_single", &deptSingle)
	_, deptToken := newOperator("op_dept", &deptSingle, scopeRoleSpec{scope: 3, status: 1})
	assertSet(t, visible(deptToken), "op_dept", "u_single")

	// 4. DEPT_AND_CHILDREN（PG 递归 CTE）
	treeRoot := insertPhase2Dept(t, env.pool, "树根", nil)
	treeChild := insertPhase2Dept(t, env.pool, "树子", &treeRoot)
	treeGrandchild := insertPhase2Dept(t, env.pool, "树孙", &treeChild)
	treeSibling := insertPhase2Dept(t, env.pool, "树兄弟", &treeRoot)
	insertTarget("u_tree_root", &treeRoot)
	insertTarget("u_tree_sibling", &treeSibling)
	insertTarget("u_tree_child", &treeChild)
	insertTarget("u_tree_grandchild", &treeGrandchild)
	_, deptChildrenToken := newOperator("op_dept_tree", &treeChild, scopeRoleSpec{scope: 4, status: 1})
	assertSet(t, visible(deptChildrenToken), "op_dept_tree", "u_tree_child", "u_tree_grandchild")

	// 5. CUSTOM：独立部门操作者，自定义 C/D
	deptCustom := insertPhase2Dept(t, env.pool, "自定义操作者部门", nil)
	_, customToken := newOperator("op_custom", &deptCustom, scopeRoleSpec{scope: 5, status: 1, depts: []int32{deptC, deptD}})
	assertSet(t, visible(customToken), "u_c", "u_d")
	optionResp := env.request(t, http.MethodGet, "/api/v1/system/users/options/", customToken, nil)
	options := decodeEnvelopeData[[]map[string]any](t, optionResp)
	optionUsernames := make(map[string]struct{}, len(options))
	for _, option := range options {
		optionUsernames[option["username"].(string)] = struct{}{}
	}
	assertSet(t, optionUsernames, "u_c", "u_d")

	// 禁用角色不生效：ALL 禁用角色不能扩大范围内结果
	deptMix := insertPhase2Dept(t, env.pool, "禁用混合部门", nil)
	insertTarget("u_mix", &deptMix)
	_, disabledMixToken := newOperator(
		"op_disabled_mix",
		&deptMix,
		scopeRoleSpec{scope: 3, status: 1},
		scopeRoleSpec{scope: 1, status: 0},
	)
	assertSet(t, visible(disabledMixToken), "op_disabled_mix", "u_mix")

	// 仅持有禁用角色的用户无查询权限
	_, disabledOnlyToken := newOperator(
		"op_disabled_only",
		&deptMix,
		scopeRoleSpec{scope: 1, status: 0},
	)
	disabledResponse := env.request(t, http.MethodGet, "/api/v1/system/users/", disabledOnlyToken, nil)
	requireErrorEnvelope(t, disabledResponse, http.StatusForbidden, 403)

	// 多启用角色并集：DEPT + CUSTOM(D) + SELF
	deptUnion := insertPhase2Dept(t, env.pool, "并集操作者部门", nil)
	insertTarget("u_union", &deptUnion)
	_, unionToken := newOperator(
		"op_union",
		&deptUnion,
		scopeRoleSpec{scope: 3, status: 1},
		scopeRoleSpec{scope: 5, status: 1, depts: []int32{deptD}},
		scopeRoleSpec{scope: 2, status: 1},
	)
	assertSet(t, visible(unionToken), "op_union", "u_union", "u_d")

	// 无部门用户：DEPT / DEPT_AND_CHILDREN 看不到任何用户，SELF 仅本人
	_, noDeptToken := newOperator("op_no_dept", nil, scopeRoleSpec{scope: 3, status: 1})
	assertSet(t, visible(noDeptToken))
	_, noDeptTreeToken := newOperator("op_no_dept_tree", nil, scopeRoleSpec{scope: 4, status: 1})
	assertSet(t, visible(noDeptTreeToken))
	_, noDeptSelfToken := newOperator("op_no_dept_self", nil, scopeRoleSpec{scope: 2, status: 1})
	assertSet(t, visible(noDeptSelfToken), "op_no_dept_self")

	// 超管始终全量可见
	adminVisible := visible(env.adminToken)
	for _, expected := range []string{"u_a", "u_b", "u_c", "u_d", "u_e", "u_none", "op_no_dept", "op_union"} {
		if _, ok := adminVisible[expected]; !ok {
			t.Fatalf("superuser missing %s", expected)
		}
	}
}

func TestFieldPermissionMatrixAndWriteGuards(t *testing.T) {
	env := newPhase2Environment(t)
	queryPerm := insertPhase2Permission(t, env.pool, "system:users:query")
	editPerm := insertPhase2Permission(t, env.pool, "system:users:edit")
	plainPerm := insertPhase2Permission(t, env.pool, "system:users:field:plain")
	writePerm := insertPhase2Permission(t, env.pool, "system:users:field:write")
	deptID := insertPhase2Dept(t, env.pool, "字段部门", nil)

	targetID := insertPhase2User(t, env.pool, "field_target", "", "字段目标", &deptID, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET email = 'sensitive@example.com', mobile = '13800138000' WHERE id = $1`, targetID)

	createOperator := func(username string, permissions ...int32) (int32, string) {
		userID := insertPhase2User(t, env.pool, username, "", username, &deptID, 1, false)
		roleID := insertPhase2Role(t, env.pool, "field_role_"+username, "field_role_"+username, 1, 1)
		allPermissions := append([]int32{queryPerm, editPerm}, permissions...)
		attachRolePermissions(t, env.pool, roleID, allPermissions...)
		attachUserRoles(t, env.pool, userID, roleID)
		token := issueToken(t, env.tokens, userID, username, username, time.Now().UTC())
		return userID, token
	}
	_, noneToken := createOperator("field_none")
	_, plainToken := createOperator("field_plain", plainPerm)
	_, writeToken := createOperator("field_write", writePerm)
	_, plainWriteToken := createOperator("field_plain_write", plainPerm, writePerm)

	getTarget := func(token string) map[string]any {
		t.Helper()
		response := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/system/users/%d/", targetID), token, nil)
		return decodeEnvelopeData[map[string]any](t, response)
	}
	listTarget := func(token string) map[string]any {
		t.Helper()
		response := env.request(t, http.MethodGet, "/api/v1/system/users/?search=field_target", token, nil)
		page := decodeEnvelopeData[map[string]any](t, response)
		list := page["list"].([]any)
		if len(list) != 1 {
			t.Fatalf("unexpected list: %#v", page)
		}
		return list[0].(map[string]any)
	}
	for _, testCase := range []struct {
		name       string
		token      string
		wantEmail  string
		wantMobile string
	}{
		{"none", noneToken, "s********@example.com", "138****8000"},
		{"plain", plainToken, "sensitive@example.com", "13800138000"},
		{"write", writeToken, "s********@example.com", "138****8000"},
		{"plain_write", plainWriteToken, "sensitive@example.com", "13800138000"},
		{"superuser", env.adminToken, "sensitive@example.com", "13800138000"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			detail := getTarget(testCase.token)
			if detail["email"] != testCase.wantEmail || detail["mobile"] != testCase.wantMobile {
				t.Fatalf("detail fields = %v / %v", detail["email"], detail["mobile"])
			}
			listed := listTarget(testCase.token)
			if listed["email"] != testCase.wantEmail || listed["mobile"] != testCase.wantMobile {
				t.Fatalf("list fields = %v / %v", listed["email"], listed["mobile"])
			}
			if _, hasPassword := detail["password"]; hasPassword {
				t.Fatal("password must never be returned")
			}
		})
	}

	targetEmail := func() string {
		return queryScalarText(t, env.pool, `SELECT email FROM system_users WHERE id = $1`, targetID)
	}
	targetMobile := func() string {
		return queryScalarText(t, env.pool, `SELECT mobile FROM system_users WHERE id = $1`, targetID)
	}

	// 无写权限（none/plain）显式写非空敏感字段被拒
	for _, token := range []string{noneToken, plainToken} {
		response := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), token, map[string]any{
			"email": "blocked@example.com", "mobile": "13911112222",
		})
		requireErrorEnvelope(t, response, http.StatusBadRequest, 400)
		if targetEmail() != "sensitive@example.com" || targetMobile() != "13800138000" {
			t.Fatal("rejected write changed sensitive fields")
		}
	}

	// 有写权限可写入；无原文权限时响应仍脱敏
	writeResponse := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), writeToken, map[string]any{
		"email": "new_sensitive@example.com", "mobile": "13911112222",
	})
	writeData := decodeEnvelopeData[map[string]any](t, writeResponse)
	maskedNewEmail := "n" + strings.Repeat("*", 12) + "@example.com"
	if writeData["email"] != maskedNewEmail || writeData["mobile"] != "139****2222" {
		t.Fatalf("write response should be masked for write-only operator: %#v", writeData)
	}
	if targetEmail() != "new_sensitive@example.com" || targetMobile() != "13911112222" {
		t.Fatalf("sensitive fields not updated: %s %s", targetEmail(), targetMobile())
	}
	plainWriteResponse := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), plainWriteToken, map[string]any{
		"email": "final_sensitive@example.com", "mobile": "13933334444",
	})
	plainWriteData := decodeEnvelopeData[map[string]any](t, plainWriteResponse)
	if plainWriteData["email"] != "final_sensitive@example.com" || plainWriteData["mobile"] != "13933334444" {
		t.Fatalf("plain writer should see raw response: %#v", plainWriteData)
	}

	// 拒绝掩码值落库（包含有写权限操作者）
	for _, token := range []string{writeToken, plainWriteToken, noneToken} {
		for _, payload := range []map[string]any{
			{"email": "f" + strings.Repeat("*", 14) + "@example.com"},
			{"mobile": "139****4444"},
			{"email": "[已脱敏]", "mobile": "[已脱敏]"},
		} {
			response := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), token, payload)
			requireAnyErrorEnvelope(t, response)
			if targetEmail() != "final_sensitive@example.com" || targetMobile() != "13933334444" {
				t.Fatalf("masked payload changed DB: %#v", payload)
			}
		}
	}

	// 省略或显式 null 保留原值；无写权限操作者仅改名允许
	omittedResponse := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), noneToken, map[string]any{
		"name": "曾明",
	})
	omittedData := decodeEnvelopeData[map[string]any](t, omittedResponse)
	if omittedData["name"] != "曾明" || omittedData["email"] != "f"+strings.Repeat("*", 14)+"@example.com" || omittedData["mobile"] != "139****4444" {
		t.Fatalf("omitted sensitive fields should keep original: %#v", omittedData)
	}
	nullResponse := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), plainWriteToken, map[string]any{
		"email": nil, "mobile": nil,
	})
	decodeEnvelopeData[map[string]any](t, nullResponse)
	if targetEmail() != "final_sensitive@example.com" || targetMobile() != "13933334444" {
		t.Fatalf("explicit null should keep original: %s %s", targetEmail(), targetMobile())
	}
	pinyin := queryScalarText(t, env.pool, `SELECT name_pinyin FROM system_users WHERE id = $1`, targetID)
	if !strings.Contains(pinyin, "zengming") || !strings.Contains(pinyin, "cengming") {
		t.Fatalf("updated pinyin = %q", pinyin)
	}

	// 超管可写且响应原文
	superResponse := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/system/users/%d/", targetID), env.adminToken, map[string]any{
		"email": "admin_written@example.com", "mobile": "13955556666",
	})
	superData := decodeEnvelopeData[map[string]any](t, superResponse)
	if superData["email"] != "admin_written@example.com" || superData["mobile"] != "13955556666" {
		t.Fatalf("superuser write response = %#v", superData)
	}
}

func TestUserQuerySearchOrderingPaginationAndDeptAlias(t *testing.T) {
	env := newPhase2Environment(t)
	deptA := insertPhase2Dept(t, env.pool, "查询部门A", nil)
	deptB := insertPhase2Dept(t, env.pool, "查询部门B", nil)

	employeeID := insertPhase2User(t, env.pool, "employee017", "", "张三", &deptA, 1, false)
	execSQL(
		t,
		env.pool,
		`UPDATE system_users SET name_pinyin = 'zhangsan', name_pinyin_initials = 'zs', mobile = '13900000001', email = 'zhangsan@example.com' WHERE id = $1`,
		employeeID,
	)
	inactiveID := insertPhase2User(t, env.pool, "inactive_user", "", "李四", &deptA, 0, false)
	execSQL(t, env.pool, `UPDATE system_users SET name_pinyin = 'lisi', name_pinyin_initials = 'ls' WHERE id = $1`, inactiveID)
	activeBID := insertPhase2User(t, env.pool, "dept_b_user", "", "王五", &deptB, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET name_pinyin = 'wangwu', name_pinyin_initials = 'ww' WHERE id = $1`, activeBID)

	queryUsernames := func(params string) map[string]struct{} {
		t.Helper()
		response := env.request(t, http.MethodGet, "/api/v1/system/users/?pageSize=100&"+params, env.adminToken, nil)
		page := decodeEnvelopeData[map[string]any](t, response)
		list := page["list"].([]any)
		names := make(map[string]struct{}, len(list))
		for _, raw := range list {
			names[raw.(map[string]any)["username"].(string)] = struct{}{}
		}
		return names
	}
	has := func(names map[string]struct{}, target string) bool {
		_, ok := names[target]
		return ok
	}
	if !has(queryUsernames("search=zhangsan"), "employee017") {
		t.Fatal("full pinyin search failed")
	}
	if !has(queryUsernames("search=zs"), "employee017") {
		t.Fatal("pinyin initials search failed")
	}
	if !has(queryUsernames("search=13900000001"), "employee017") {
		t.Fatal("mobile search failed")
	}
	if !has(queryUsernames("search=zhangsan%40example.com"), "employee017") {
		t.Fatal("email search failed")
	}
	for _, search := range []string{"employee017%20zhangsan", "employee017%EF%BC%8Czhangsan"} {
		if !has(queryUsernames("search="+search), "employee017") {
			t.Fatalf("AND token search failed for %s", search)
		}
	}
	if has(queryUsernames("search=employee017%20lisi"), "employee017") {
		t.Fatal("AND token search should reject mismatched second token")
	}
	if statusNames := queryUsernames("isActive=0"); !has(statusNames, "inactive_user") || has(statusNames, "employee017") {
		t.Fatalf("isActive filter failed: %#v", statusNames)
	}
	if !has(queryUsernames(fmt.Sprintf("deptId=%d", deptA)), "employee017") ||
		has(queryUsernames(fmt.Sprintf("deptId=%d", deptA)), "dept_b_user") {
		t.Fatal("deptId filter failed")
	}
	if !has(queryUsernames(fmt.Sprintf("dept=%d", deptB)), "dept_b_user") ||
		has(queryUsernames(fmt.Sprintf("dept=%d", deptB)), "employee017") {
		t.Fatal("dept alias filter failed")
	}
	conflict := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/system/users/?deptId=%d&dept=%d", deptA, deptB), env.adminToken, nil)
	requireErrorEnvelope(t, conflict, http.StatusBadRequest, 400)

	defaultPage := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageSize=100", env.adminToken, nil))
	list := defaultPage["list"].([]any)
	activeFirst := -1
	inactiveLast := -1
	lastActiveID := int32(0)
	var activeIDs []int32
	var inactiveIDs []int32
	for index, raw := range list {
		item := raw.(map[string]any)
		id := int32(item["id"].(float64))
		if item["isActive"].(float64) == 1 {
			activeIDs = append(activeIDs, id)
			if activeFirst == -1 {
				activeFirst = index
			}
			if id < lastActiveID {
				t.Fatalf("active IDs not ascending: %v", activeIDs)
			}
			lastActiveID = id
		} else {
			inactiveIDs = append(inactiveIDs, id)
			if inactiveLast == -1 {
				inactiveLast = index
			}
		}
	}
	if activeFirst < 0 || inactiveLast < 0 || activeFirst > inactiveLast {
		t.Fatalf("default ordering should put active users first: activeFirst=%d inactiveLast=%d", activeFirst, inactiveLast)
	}
	_ = defaultPage

	ascending := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageSize=100&ordering=id", env.adminToken, nil))
	var ascIDs []int32
	for _, raw := range ascending["list"].([]any) {
		ascIDs = append(ascIDs, int32(raw.(map[string]any)["id"].(float64)))
	}
	for index := 1; index < len(ascIDs); index++ {
		if ascIDs[index] < ascIDs[index-1] {
			t.Fatalf("ordering=id not ascending: %v", ascIDs)
		}
	}
	descending := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageSize=100&ordering=-id", env.adminToken, nil))
	var descIDs []int32
	for _, raw := range descending["list"].([]any) {
		descIDs = append(descIDs, int32(raw.(map[string]any)["id"].(float64)))
	}
	for index := 1; index < len(descIDs); index++ {
		if descIDs[index] > descIDs[index-1] {
			t.Fatalf("ordering=-id not descending: %v", descIDs)
		}
	}

	firstPage := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageNum=1&pageSize=2&ordering=id", env.adminToken, nil))
	secondPage := decodeEnvelopeData[map[string]any](t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageNum=2&pageSize=2&ordering=id", env.adminToken, nil))
	if int(firstPage["pageSize"].(float64)) != 2 || len(firstPage["list"].([]any)) != 2 || len(secondPage["list"].([]any)) == 0 {
		t.Fatalf("pagination mismatch: %#v %#v", firstPage, secondPage)
	}
	if firstPage["list"].([]any)[0].(map[string]any)["id"] == secondPage["list"].([]any)[0].(map[string]any)["id"] {
		t.Fatal("pagination pages overlap")
	}
	expectedTotalPages := int64(0)
	total := int64(firstPage["total"].(float64))
	pageSize := int64(2)
	expectedTotalPages = (total + pageSize - 1) / pageSize
	if int64(firstPage["totalPages"].(float64)) != expectedTotalPages {
		t.Fatalf("totalPages = %v, want %d", firstPage["totalPages"], expectedTotalPages)
	}
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageNum=0", env.adminToken, nil), http.StatusUnprocessableEntity, 422)
	requireErrorEnvelope(t, env.request(t, http.MethodGet, "/api/v1/system/users/?pageSize=101", env.adminToken, nil), http.StatusUnprocessableEntity, 422)

	optionsResp := env.request(t, http.MethodGet, "/api/v1/system/users/options/", env.adminToken, nil)
	options := decodeEnvelopeData[[]map[string]any](t, optionsResp)
	optionUsernames := make(map[string]struct{}, len(options))
	for _, option := range options {
		for _, field := range []string{"id", "value", "label", "username", "namePinyin", "namePinyinInitials"} {
			if _, ok := option[field]; !ok {
				t.Fatalf("user option missing %s: %#v", field, option)
			}
		}
		optionUsernames[option["username"].(string)] = struct{}{}
	}
	if !has(optionUsernames, "employee017") || has(optionUsernames, "inactive_user") {
		t.Fatalf("user options active filter failed: %#v", optionUsernames)
	}
	noSlashOptions := env.request(t, http.MethodGet, "/api/v1/system/users/options", env.adminToken, nil)
	requireSuccessEnvelope(t, noSlashOptions)
}

func TestUserListRoleFilterWithDataScope(t *testing.T) {
	env := newPhase2Environment(t)
	queryPermissionID := insertPhase2Permission(t, env.pool, "system:users:query")
	deptVisible := insertPhase2Dept(t, env.pool, "角色筛选可见部门", nil)
	deptHidden := insertPhase2Dept(t, env.pool, "角色筛选隐藏部门", nil)
	targetRole := insertPhase2Role(t, env.pool, "角色筛选目标", "role_filter_target", 1, 1)
	otherRole := insertPhase2Role(t, env.pool, "角色筛选其他", "role_filter_other", 1, 1)

	multiUser := insertPhase2User(t, env.pool, "role_filter_multi", "", "多角色用户", &deptVisible, 1, false)
	attachUserRoles(t, env.pool, multiUser, targetRole, otherRole)
	singleUser := insertPhase2User(t, env.pool, "role_filter_single", "", "单角色用户", &deptVisible, 1, false)
	attachUserRoles(t, env.pool, singleUser, targetRole)
	otherUser := insertPhase2User(t, env.pool, "role_filter_other", "", "其他角色用户", &deptVisible, 1, false)
	attachUserRoles(t, env.pool, otherUser, otherRole)
	hiddenUser := insertPhase2User(t, env.pool, "role_filter_hidden", "", "范围外角色用户", &deptHidden, 1, false)
	attachUserRoles(t, env.pool, hiddenUser, targetRole)

	operatorID := insertPhase2User(t, env.pool, "role_filter_operator", "", "角色筛选操作员", &deptVisible, 1, false)
	operatorRole := insertPhase2Role(t, env.pool, "角色筛选操作角色", "role_filter_operator_role", 1, 3)
	attachRolePermissions(t, env.pool, operatorRole, queryPermissionID)
	attachUserRoles(t, env.pool, operatorID, operatorRole)
	operatorToken := issueToken(t, env.tokens, operatorID, "role_filter_operator", "角色筛选操作员", time.Now().UTC())

	fetchVisible := func(token, query string) (int64, map[string]struct{}) {
		t.Helper()
		response := env.request(
			t,
			http.MethodGet,
			"/api/v1/system/users/?pageSize=100&"+query,
			token,
			nil,
		)
		page := decodeEnvelopeData[map[string]any](t, response)
		list := page["list"].([]any)
		total := int64(page["total"].(float64))
		if total != int64(len(list)) {
			t.Fatalf("total = %d, list length = %d", total, len(list))
		}
		usernames := make(map[string]struct{}, len(list))
		for _, raw := range list {
			usernames[raw.(map[string]any)["username"].(string)] = struct{}{}
		}
		return total, usernames
	}
	assertNames := func(got map[string]struct{}, want ...string) {
		t.Helper()
		wantSet := make(map[string]struct{}, len(want))
		for _, name := range want {
			wantSet[name] = struct{}{}
		}
		if !reflect.DeepEqual(got, wantSet) {
			t.Fatalf("visible users = %#v, want %#v", got, wantSet)
		}
	}

	for _, param := range []string{"roleId", "role_id"} {
		total, names := fetchVisible(operatorToken, param+"="+formatInt32(targetRole))
		if total != 2 {
			t.Fatalf("%s total = %d, want 2", param, total)
		}
		assertNames(names, "role_filter_multi", "role_filter_single")
	}

	total, names := fetchVisible(operatorToken, "roleId=99999999")
	if total != 0 {
		t.Fatalf("nonexistent role total = %d, want 0", total)
	}
	assertNames(names)

	requireErrorEnvelope(
		t,
		env.request(t, http.MethodGet, "/api/v1/system/users/?roleId=abc", operatorToken, nil),
		http.StatusUnprocessableEntity,
		422,
	)

	// SELF 数据范围叠加角色筛选时仅返回操作者本人。
	selfRole := insertPhase2Role(t, env.pool, "角色筛选本人角色", "role_filter_self_role", 1, 2)
	attachRolePermissions(t, env.pool, selfRole, queryPermissionID)
	selfOperatorID := insertPhase2User(t, env.pool, "role_filter_self_operator", "", "本人范围操作员", &deptVisible, 1, false)
	attachUserRoles(t, env.pool, selfOperatorID, selfRole)
	selfOtherID := insertPhase2User(t, env.pool, "role_filter_self_other", "", "本人范围其他用户", &deptVisible, 1, false)
	attachUserRoles(t, env.pool, selfOtherID, selfRole)
	selfToken := issueToken(t, env.tokens, selfOperatorID, "role_filter_self_operator", "本人范围操作员", time.Now().UTC())

	total, names = fetchVisible(selfToken, "roleId="+formatInt32(selfRole))
	if total != 1 {
		t.Fatalf("self scope total = %d, want 1", total)
	}
	assertNames(names, "role_filter_self_operator")
}
