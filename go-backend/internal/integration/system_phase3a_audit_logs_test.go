//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAuditMiddlewareLogsWritesMaskingAnd403(t *testing.T) {
	env := newPhase3aEnvironment(t)

	loginResponse := env.requestWithHeaders(
		t,
		http.MethodPost,
		"/api/v1/oauth/login/",
		"",
		map[string]string{"username": "admin", "password": "123456"},
		map[string]string{"X-Request-ID": "phase3a-login-1"},
	)
	requireSuccessEnvelope(t, loginResponse)
	if loginResponse.Header.Get("X-Request-ID") != "phase3a-login-1" {
		t.Fatalf("login response request id = %q", loginResponse.Header.Get("X-Request-ID"))
	}

	// GET 不落操作日志
	requireSuccessEnvelope(t, env.request(t, http.MethodGet, "/api/v1/oauth/info/", env.adminToken, nil))
	if queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_operation_log WHERE method = 'GET'`,
	) != 0 {
		t.Fatal("GET requests must not be persisted to operation log")
	}

	loginLogs := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?requestId=phase3a-login-1",
		env.adminToken,
		nil,
	))
	if loginLogs["total"].(float64) != 1 {
		t.Fatalf("login log total = %v", loginLogs["total"])
	}
	loginLog := loginLogs["list"].([]any)[0].(map[string]any)
	if loginLog["method"] != "POST" || loginLog["path"] != "/api/v1/oauth/login/" ||
		loginLog["objectType"] != "system.users" || loginLog["responseStatus"].(float64) != 200 ||
		loginLog["status"].(float64) != 1 || loginLog["responseBody"] != "" ||
		loginLog["errorMsg"] != "" || loginLog["operation"] == "" ||
		loginLog["operation"] != "用户登录" {
		t.Fatalf("unexpected login log: %#v", loginLog)
	}
	operationFiltered := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?operation="+url.QueryEscape("用户登录")+"&requestId=phase3a-login-1",
		env.adminToken,
		nil,
	))
	if operationFiltered["total"].(float64) != 1 {
		t.Fatalf("operation filter total = %v", operationFiltered["total"])
	}
	if strings.Contains(loginLog["requestBody"].(string), "123456") ||
		!strings.Contains(loginLog["requestBody"].(string), "******") {
		t.Fatalf("login request body not masked: %v", loginLog["requestBody"])
	}
	loginContext := loginLog["requestContext"].(map[string]any)
	loginBody := loginContext["body"].(map[string]any)
	if loginBody["password"] != "******" || loginBody["username"] != "admin" {
		t.Fatalf("login context body = %#v", loginBody)
	}

	// 403 越权写请求仍留痕且带 Principal
	operatorID, _, operatorToken := env.createOperator(
		t,
		"audit_403_operator",
		[]string{},
		systemDataScopeAll(),
		nil,
		nil,
	)
	forbidden := env.requestWithHeaders(
		t,
		http.MethodPost,
		"/api/v1/system/roles/",
		operatorToken,
		map[string]any{"name": "越权角色"},
		map[string]string{"X-Request-ID": "phase3a-403"},
	)
	requireErrorEnvelope(t, forbidden, http.StatusForbidden, 403)
	forbiddenLogs := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?requestId=phase3a-403",
		env.adminToken,
		nil,
	))
	if forbiddenLogs["total"].(float64) != 1 {
		t.Fatalf("403 log total = %v", forbiddenLogs["total"])
	}
	forbiddenLog := forbiddenLogs["list"].([]any)[0].(map[string]any)
	forbiddenUserID := int32(forbiddenLog["userId"].(float64))
	if forbiddenUserID != operatorID || forbiddenLog["username"] != "audit_403_operator" ||
		forbiddenLog["status"].(float64) != 0 || forbiddenLog["responseStatus"].(float64) != 403 ||
		!strings.Contains(forbiddenLog["errorMsg"].(string), "缺少权限") ||
		!strings.Contains(forbiddenLog["responseBody"].(string), "缺少权限") ||
		forbiddenLog["operation"] != "POST /api/v1/system/roles/" {
		t.Fatalf("unexpected 403 log: %#v", forbiddenLog)
	}
	forbiddenContext := forbiddenLog["requestContext"].(map[string]any)
	if forbiddenContext["objectType"] != nil {
		t.Fatalf("403 handler should not set object type: %#v", forbiddenContext)
	}

	// 递归敏感字段脱敏、对象/变更字段/路径参数登记与查询参数脱敏
	createResponse := env.requestWithHeaders(
		t,
		http.MethodPost,
		"/api/v1/system/departments/?token=query-secret&search=one&search=two",
		env.adminToken,
		map[string]any{
			"name":     "审计部门",
			"password": "top-secret",
			"nested": map[string]any{
				"accessToken": "tok-secret",
				"api_key":     "key-secret",
			},
		},
		map[string]string{"X-Request-ID": "phase3a-dept-1"},
	)
	createdDept := decodeEnvelopeData[map[string]any](t, createResponse)
	deptID := int32(createdDept["id"].(float64))
	updateResponse := env.requestWithHeaders(
		t,
		http.MethodPut,
		fmt.Sprintf("/api/v1/system/departments/%d/", deptID),
		env.adminToken,
		map[string]any{"name": "审计部门更新"},
		map[string]string{"X-Request-ID": "phase3a-dept-update"},
	)
	requireSuccessEnvelope(t, updateResponse)

	deptLogs := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?requestId=phase3a-dept-1",
		env.adminToken,
		nil,
	))
	deptLog := deptLogs["list"].([]any)[0].(map[string]any)
	assertJSONKeys(t, deptLog,
		"id", "userId", "username", "name", "operation", "method", "path", "requestId",
		"objectType", "objectId", "queryParams", "requestContext", "requestBody", "responseStatus",
		"responseBody", "ip", "browser", "os", "executionTime", "status", "errorMsg",
		"createdAt", "updatedAt",
	)
	if deptLog["objectType"] != "system.departments" || deptLog["objectId"] != fmt.Sprintf("%d", deptID) {
		t.Fatalf("department audit object = %#v", deptLog)
	}
	if deptLog["operation"] != "创建部门" {
		t.Fatalf("department audit operation = %v", deptLog["operation"])
	}
	deptOperationFiltered := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?operation="+url.QueryEscape("创建部门")+"&requestId=phase3a-dept-1",
		env.adminToken,
		nil,
	))
	if deptOperationFiltered["total"].(float64) != 1 {
		t.Fatalf("department operation filter total = %v", deptOperationFiltered["total"])
	}
	deptContext := deptLog["requestContext"].(map[string]any)
	changedFields := deptContext["changedFields"].([]any)
	if len(changedFields) != 1 || changedFields[0] != "name" {
		t.Fatalf("department changed fields = %#v", changedFields)
	}
	if len(deptContext["bodyHash"].(string)) != 64 {
		t.Fatalf("bodyHash = %v", deptContext["bodyHash"])
	}
	serializedDeptLog, _ := json.Marshal(deptLog)
	for _, secret := range []string{"top-secret", "tok-secret", "key-secret", "query-secret"} {
		if strings.Contains(string(serializedDeptLog), secret) {
			t.Fatalf("audit log leaks %q: %s", secret, serializedDeptLog)
		}
	}
	queryArgument := deptContext["query"].(map[string]any)
	if queryArgument["token"] != "******" {
		t.Fatalf("query context token = %#v", queryArgument)
	}
	searchValues, ok := queryArgument["search"].([]any)
	if !ok || len(searchValues) != 2 {
		t.Fatalf("query duplicate search = %#v", queryArgument["search"])
	}
	nestedBody := deptContext["body"].(map[string]any)["nested"].(map[string]any)
	if nestedBody["accessToken"] != "******" || nestedBody["api_key"] != "******" {
		t.Fatalf("nested body masking = %#v", nestedBody)
	}
	queryParams := deptLog["queryParams"].(string)
	if strings.Contains(queryParams, "query-secret") || !strings.Contains(queryParams, `"token":"******"`) {
		t.Fatalf("queryParams not masked: %s", queryParams)
	}

	updateLogs := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?requestId=phase3a-dept-update",
		env.adminToken,
		nil,
	))
	updateLog := updateLogs["list"].([]any)[0].(map[string]any)
	if updateLog["operation"] != "更新部门" {
		t.Fatalf("update department operation = %v", updateLog["operation"])
	}
	updateContext := updateLog["requestContext"].(map[string]any)
	pathParams := updateContext["pathParams"].(map[string]any)
	if pathParams["id"] != fmt.Sprintf("%d", deptID) {
		t.Fatalf("pathParams = %#v", pathParams)
	}

	// 超 64 KiB 的写请求只标记 bodyCapture，不截断业务请求体
	largePayload := map[string]any{
		"name":  "大体积部门",
		"notes": strings.Repeat("x", 70*1024),
	}
	largeResponse := env.requestWithHeaders(
		t,
		http.MethodPost,
		"/api/v1/system/departments/",
		env.adminToken,
		largePayload,
		map[string]string{"X-Request-ID": "phase3a-big"},
	)
	requireSuccessEnvelope(t, largeResponse)
	bigLogs := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?requestId=phase3a-big",
		env.adminToken,
		nil,
	))
	bigLog := bigLogs["list"].([]any)[0].(map[string]any)
	if bigLog["requestBody"] != "" {
		t.Fatalf("oversize request body must not be stored: %v", bigLog["requestBody"])
	}
	bigContext := bigLog["requestContext"].(map[string]any)
	bodyCapture := bigContext["bodyCapture"].(map[string]any)
	if bodyCapture["status"] != "skipped" || bodyCapture["reason"] != "content-length-exceeds-limit" ||
		bodyCapture["maxBytes"].(float64) != 64*1024 || bigContext["truncated"] != true {
		t.Fatalf("unexpected bodyCapture: %#v", bigContext)
	}
	if strings.Contains(string(bigLog["requestBody"].(string)), "xxxx") {
		t.Fatal("oversize body content leaked")
	}
}

func TestLogsEndpointsScopeMaskingTrendStatsDeleteClear(t *testing.T) {
	env := newPhase3aEnvironment(t)
	visibleDept := insertPhase2Dept(t, env.pool, "日志可见部门", nil)
	hiddenDept := insertPhase2Dept(t, env.pool, "日志隐藏部门", nil)
	operatorID, _, operatorToken := env.createOperator(
		t,
		"log_scope_operator",
		[]string{"system:logs:query", "system:logs:delete"},
		systemDataScopeDept(),
		nil,
		&visibleDept,
	)
	visibleUser := insertPhase2User(t, env.pool, "log_visible_target", "", "可见目标", &visibleDept, 1, false)
	hiddenUser := insertPhase2User(t, env.pool, "log_hidden_target", "", "隐藏目标", &hiddenDept, 1, false)
	localZone := time.FixedZone("CST", 8*3600)
	nowLocal := time.Now().In(localZone)
	day1 := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 10, 0, 0, 0, localZone).AddDate(0, 0, -4)
	day3 := day1.AddDate(0, 0, 2)
	day2 := day1.AddDate(0, 0, 1)
	contextMap := map[string]any{
		"body":            map[string]any{"email": "secret@example.com"},
		"query":           map[string]any{"search": "private"},
		"pathParams":      map[string]any{"userId": "7"},
		"selectedHeaders": map[string]any{"content-type": "application/json", "referer": "https://example.test/private"},
		"bodyHash":        strings.Repeat("a", 64),
	}
	visible1 := insertOperationLog(
		t, env.pool, &visibleUser, "log_visible_target", "可见操作", "POST", "/api/visible",
		"log-req-1", "system.users", "7", `{"password":"secret"}`, `{"token":"secret"}`,
		"192.168.1.20", day1, 1, 100, contextMap,
	)
	visible2 := insertOperationLog(
		t, env.pool, &visibleUser, "log_visible_target", "失败操作", "DELETE", "/api/visible2",
		"log-req-2", "system.users", "8", "", "", "10.0.0.2", day3, 0, 300, map[string]any{},
	)
	hidden1 := insertOperationLog(
		t, env.pool, &hiddenUser, "log_hidden_target", "隐藏操作", "POST", "/api/hidden",
		"log-req-hidden", "system.roles", "9", "", "", "172.16.0.1", day1, 1, 500, map[string]any{},
	)
	for logID, name := range map[int32]string{
		visible1: "可见姓名甲",
		visible2: "可见姓名乙",
		hidden1:  "隐藏姓名丙",
	} {
		if _, err := env.pool.Exec(
			context.Background(),
			`UPDATE system_operation_log SET name = $1 WHERE id = $2`,
			name,
			logID,
		); err != nil {
			t.Fatalf("update operation log name: %v", err)
		}
	}
	_ = operatorID

	page := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?pageNum=1&pageSize=10",
		operatorToken,
		nil,
	))
	if page["total"].(float64) != 2 || len(page["list"].([]any)) != 2 {
		t.Fatalf("scoped log page = %#v", page)
	}
	items := page["list"].([]any)
	first := items[0].(map[string]any)
	if first["requestId"] != "log-req-2" {
		// 默认按 created_at 倒序：day3 在前
		t.Fatalf("unexpected ordering: %#v", first)
	}
	second := items[1].(map[string]any)
	if second["ip"] != "192.168.1.*" || second["requestBody"] != systemMaskedText() ||
		second["responseBody"] != systemMaskedText() {
		t.Fatalf("log sensitive fields not masked: %#v", second)
	}
	maskedContext := second["requestContext"].(map[string]any)
	if maskedContext["body"] != systemMaskedText() || maskedContext["query"] != systemMaskedText() ||
		maskedContext["pathParams"] != systemMaskedText() {
		t.Fatalf("log context not masked: %#v", maskedContext)
	}
	headers := maskedContext["selectedHeaders"].(map[string]any)
	if headers["content-type"] != "application/json" || headers["referer"] != systemMaskedText() {
		t.Fatalf("log headers not masked: %#v", headers)
	}
	if maskedContext["bodyHash"] != strings.Repeat("a", 64) {
		t.Fatalf("bodyHash should remain: %#v", maskedContext)
	}

	filterCases := []struct {
		query string
		total int
	}{
		{"username=log_visible_target", 2},
		{"username=" + url.QueryEscape("可见姓名"), 2},
		{"username=" + url.QueryEscape("隐藏姓名"), 0},
		{"username=" + url.QueryEscape("不存在姓名"), 0},
		{"operation=" + url.QueryEscape("可见操作"), 1},
		{"requestId=log-req-1", 1},
		{"objectType=system.users", 2},
		{"objectId=7", 1},
		{"method=delete", 1},
		{"status=0", 1},
		{"startTime=" + url.QueryEscape(day1.Format(time.RFC3339)) + "&endTime=" + url.QueryEscape(day1.Format(time.RFC3339)), 1},
	}
	for _, filterCase := range filterCases {
		filtered := decodeEnvelopeData[map[string]any](t, env.request(
			t,
			http.MethodGet,
			"/api/v1/system/logs/page?"+filterCase.query,
			operatorToken,
			nil,
		))
		if int(filtered["total"].(float64)) != filterCase.total {
			t.Fatalf("filter %q total = %v, want %d", filterCase.query, filtered["total"], filterCase.total)
		}
	}
	adminNameFiltered := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/page?username="+url.QueryEscape("隐藏姓名"),
		env.adminToken,
		nil,
	))
	if adminNameFiltered["total"].(float64) != 1 {
		t.Fatalf("admin name filter total = %v", adminNameFiltered["total"])
	}
	for _, invalidQuery := range []string{"status=abc", "startTime=not-a-date", "endTime=2026-13-40"} {
		requireErrorEnvelope(t, env.request(
			t,
			http.MethodGet,
			"/api/v1/system/logs/page?"+invalidQuery,
			operatorToken,
			nil,
		), http.StatusBadRequest, 400)
	}

	// 详情范围与字段脱敏
	visibleDetail := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/logs/%d", visible1),
		operatorToken,
		nil,
	))
	if visibleDetail["requestBody"] != systemMaskedText() || visibleDetail["ip"] != "192.168.1.*" {
		t.Fatalf("masked detail = %#v", visibleDetail)
	}
	requireErrorEnvelope(t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/logs/%d", hidden1),
		operatorToken,
		nil,
	), http.StatusNotFound, 404)
	adminDetail := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/logs/%d", visible1),
		env.adminToken,
		nil,
	))
	if adminDetail["requestBody"] != `{"password":"secret"}` || adminDetail["ip"] != "192.168.1.20" ||
		adminDetail["requestContext"].(map[string]any)["body"].(map[string]any)["email"] != "secret@example.com" {
		t.Fatalf("plain detail = %#v", adminDetail)
	}
	_, plainRole, plainToken := env.createOperator(
		t,
		"log_plain_operator",
		[]string{"system:logs:query", "system:logs:field:plain"},
		systemDataScopeAll(),
		nil,
		nil,
	)
	_ = plainRole
	plainDetail := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/logs/%d", hidden1),
		plainToken,
		nil,
	))
	if plainDetail["ip"] != "172.16.0.1" {
		t.Fatalf("plain permission detail = %#v", plainDetail)
	}

	// 访问趋势：数据库聚合、缺失日期补 0、兼容 snake_case、反向/超 366/非法日期拒绝
	trend := decodeEnvelopeData[[]VisitTrend](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/visit-trend?startDate="+url.QueryEscape(day1.Format("2006-01-02")+"T00:00:00+08:00")+
			"&endDate="+url.QueryEscape(day3.Format("2006-01-02")+"T23:59:59+08:00"),
		operatorToken,
		nil,
	))
	expectedTrend := []VisitTrend{{day1.Format("2006-01-02"), 1}, {day2.Format("2006-01-02"), 0}, {day3.Format("2006-01-02"), 1}}
	if !reflect.DeepEqual(trend, expectedTrend) {
		t.Fatalf("trend = %#v, want %#v", trend, expectedTrend)
	}
	legacyTrend := decodeEnvelopeData[[]VisitTrend](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/visit-trend?start_date="+url.QueryEscape(day1.Format("2006-01-02")+"T00:00:00+08:00")+
			"&end_date="+url.QueryEscape(day3.Format("2006-01-02")+"T23:59:59+08:00"),
		operatorToken,
		nil,
	))
	if !reflect.DeepEqual(legacyTrend, expectedTrend) {
		t.Fatalf("legacy trend = %#v", legacyTrend)
	}
	for _, badTrendQuery := range []string{
		"startDate=2026-03-03T00:00:00%2B08:00&endDate=2026-03-01T00:00:00%2B08:00",
		"startDate=2024-01-01T00:00:00%2B08:00&endDate=2025-01-02T00:00:00%2B08:00",
		"startDate=not-a-date",
	} {
		requireErrorEnvelope(t, env.request(
			t,
			http.MethodGet,
			"/api/v1/system/logs/visit-trend?"+badTrendQuery,
			operatorToken,
			nil,
		), http.StatusBadRequest, 400)
	}

	// 访问统计：数据库聚合且受数据范围约束
	stats := decodeEnvelopeData[map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/visit-stats",
		operatorToken,
		nil,
	))
	if stats["totalCount"].(float64) != 2 || stats["successCount"].(float64) != 1 ||
		stats["failCount"].(float64) != 1 || stats["avgExecutionTime"].(float64) != 200 {
		t.Fatalf("unexpected stats: %#v", stats)
	}
	topUsers := stats["topUsers"].([]any)
	if len(topUsers) != 1 || topUsers[0].(map[string]any)["username"] != "log_visible_target" ||
		topUsers[0].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("unexpected topUsers: %#v", topUsers)
	}
	if len(stats["topPaths"].([]any)) != 2 {
		t.Fatalf("unexpected topPaths: %#v", stats["topPaths"])
	}

	// 清理历史日志：仅清理当前范围内且早于阈值的日志
	oldTime := time.Now().UTC().AddDate(0, 0, -40)
	oldVisible := insertOperationLog(
		t, env.pool, &visibleUser, "log_visible_target", "历史可见", "POST", "/api/old-visible",
		"log-old-visible", "system.users", "1", "", "", "192.168.1.1", oldTime, 1, 10, map[string]any{},
	)
	oldHidden := insertOperationLog(
		t, env.pool, &hiddenUser, "log_hidden_target", "历史隐藏", "POST", "/api/old-hidden",
		"log-old-hidden", "system.users", "2", "", "", "192.168.1.2", oldTime, 1, 10, map[string]any{},
	)
	recentVisible := insertOperationLog(
		t, env.pool, &visibleUser, "log_visible_target", "近期可见", "POST", "/api/recent-visible",
		"log-recent-visible", "system.users", "3", "", "", "192.168.1.3", time.Now().UTC().Add(-time.Hour), 1, 10, map[string]any{},
	)
	clearResp := env.request(t, http.MethodDelete, "/api/v1/system/logs/clear/30", operatorToken, nil)
	requireSuccessEnvelope(t, clearResp)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_operation_log WHERE id = $1`, oldVisible) != 0 ||
		queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_operation_log WHERE id = $1`, oldHidden) != 1 ||
		queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_operation_log WHERE id = $1`, recentVisible) != 1 {
		t.Fatal("clear history did not respect data scope and threshold")
	}
	maxLogIDBeforeInvalidClear := queryScalarInt32(
		t,
		env.pool,
		`SELECT COALESCE(MAX(id), 0) FROM system_operation_log`,
	)
	existingLogCountBeforeInvalidClear := queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_operation_log WHERE id <= $1`,
		maxLogIDBeforeInvalidClear,
	)
	for _, invalidDays := range []string{"1000000000", "36501"} {
		requireErrorEnvelope(t, env.request(
			t,
			http.MethodDelete,
			"/api/v1/system/logs/clear/"+invalidDays,
			operatorToken,
			nil,
		), http.StatusBadRequest, 400)
	}
	existingLogCountAfterInvalidClear := queryScalarInt32(
		t,
		env.pool,
		`SELECT count(*)::int FROM system_operation_log WHERE id <= $1`,
		maxLogIDBeforeInvalidClear,
	)
	if existingLogCountAfterInvalidClear != existingLogCountBeforeInvalidClear {
		t.Fatalf(
			"invalid retention days deleted logs: before=%d after=%d",
			existingLogCountBeforeInvalidClear,
			existingLogCountAfterInvalidClear,
		)
	}
	requireErrorEnvelope(t, env.request(t, http.MethodDelete, "/api/v1/system/logs/clear/0", operatorToken, nil), http.StatusBadRequest, 400)

	// 批量删除整批预检与全有或全无语义
	preflightResp := env.request(
		t,
		http.MethodDelete,
		fmt.Sprintf("/api/v1/system/logs/%d,%d", visible1, hidden1),
		operatorToken,
		nil,
	)
	requireErrorEnvelope(t, preflightResp, http.StatusNotFound, 404)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_operation_log WHERE id = ANY($1::int[])`, []int32{visible1, hidden1}) != 2 {
		t.Fatal("preflight failure must not delete any log")
	}
	missingResp := env.request(
		t,
		http.MethodDelete,
		fmt.Sprintf("/api/v1/system/logs/%d,999999", visible1),
		operatorToken,
		nil,
	)
	requireErrorEnvelope(t, missingResp, http.StatusNotFound, 404)
	deleteResp := env.request(
		t,
		http.MethodDelete,
		fmt.Sprintf("/api/v1/system/logs/%d,%d,%d", visible1, visible1, visible2),
		operatorToken,
		nil,
	)
	requireSuccessEnvelope(t, deleteResp)
	if deleteResp.Envelope.Message != "成功删除 2 条日志" {
		t.Fatalf("delete message = %q", deleteResp.Envelope.Message)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_operation_log WHERE id = ANY($1::int[])`, []int32{visible1, visible2, hidden1}) != 1 {
		t.Fatal("batch delete should delete only visible logs")
	}
	invalidDelete := env.request(t, http.MethodDelete, "/api/v1/system/logs/0", operatorToken, nil)
	requireErrorEnvelope(t, invalidDelete, http.StatusBadRequest, 400)
}

type VisitTrend struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

func systemMaskedText() string { return "[已脱敏]" }

func systemDataScopeAll() int32          { return 1 }
func systemDataScopeDept() int32         { return 3 }
func systemDataScopeSelf() int32         { return 2 }
func systemDataScopeDeptChildren() int32 { return 4 }
func systemDataScopeCustom() int32       { return 5 }

func TestLogsFiveLevelDataScope(t *testing.T) {
	env := newPhase3aEnvironment(t)
	deptRoot := insertPhase2Dept(t, env.pool, "日志树根部门", nil)
	deptChild := insertPhase2Dept(t, env.pool, "日志树子部门", &deptRoot)
	deptGrand := insertPhase2Dept(t, env.pool, "日志树孙部门", &deptChild)
	deptOther := insertPhase2Dept(t, env.pool, "日志其他部门", nil)
	deptCustom := insertPhase2Dept(t, env.pool, "日志自定义部门", nil)
	userRoot := insertPhase2User(t, env.pool, "log_u_root", "", "根用户", &deptRoot, 1, false)
	userChild := insertPhase2User(t, env.pool, "log_u_child", "", "子用户", &deptChild, 1, false)
	userGrand := insertPhase2User(t, env.pool, "log_u_grand", "", "孙用户", &deptGrand, 1, false)
	userOther := insertPhase2User(t, env.pool, "log_u_other", "", "他用户", &deptOther, 1, false)
	userCustom := insertPhase2User(t, env.pool, "log_u_custom", "", "自定义用户", &deptCustom, 1, false)

	opSelfID, _, opSelfToken := env.createOperator(
		t, "log_op_self", []string{"system:logs:query"}, systemDataScopeSelf(), nil, &deptChild,
	)
	_, _, opDeptToken := env.createOperator(
		t, "log_op_dept", []string{"system:logs:query"}, systemDataScopeDept(), nil, &deptRoot,
	)
	opTreeID, _, opTreeToken := env.createOperator(
		t, "log_op_tree", []string{"system:logs:query"}, systemDataScopeDeptChildren(), nil, &deptChild,
	)
	_, _, opCustomToken := env.createOperator(
		t, "log_op_custom", []string{"system:logs:query"}, systemDataScopeCustom(), []int32{deptGrand, deptOther}, &deptRoot,
	)
	_, _, opAllToken := env.createOperator(
		t, "log_op_all", []string{"system:logs:query"}, systemDataScopeAll(), nil, &deptOther,
	)
	now := time.Now().UTC()
	insertLogFor := func(userID int32, username, requestID string) int32 {
		return insertOperationLog(
			t, env.pool, &userID, username, "范围操作", "POST", "/api/scope/"+requestID,
			requestID, "system.users", "1", "", "", "10.0.0.1", now, 1, 10, map[string]any{},
		)
	}
	logRoot := insertLogFor(userRoot, "log_u_root", "scope-root")
	logChild := insertLogFor(userChild, "log_u_child", "scope-child")
	logGrand := insertLogFor(userGrand, "log_u_grand", "scope-grand")
	logOther := insertLogFor(userOther, "log_u_other", "scope-other")
	logCustom := insertLogFor(userCustom, "log_u_custom", "scope-custom")
	logSelf := insertLogFor(opSelfID, "log_op_self", "scope-self")
	logTree := insertLogFor(opTreeID, "log_op_tree", "scope-tree")

	visibleIDs := func(token string) map[int32]struct{} {
		page := decodeEnvelopeData[map[string]any](t, env.request(
			t,
			http.MethodGet,
			"/api/v1/system/logs/page?pageNum=1&pageSize=100",
			token,
			nil,
		))
		result := make(map[int32]struct{})
		for _, raw := range page["list"].([]any) {
			item := raw.(map[string]any)
			result[int32(item["id"].(float64))] = struct{}{}
		}
		return result
	}
	assertIDs := func(name string, got map[int32]struct{}, want ...int32) {
		t.Helper()
		expected := make(map[int32]struct{}, len(want))
		for _, id := range want {
			expected[id] = struct{}{}
		}
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s visible = %#v, want %#v", name, got, expected)
		}
	}
	assertIDs("ALL", visibleIDs(opAllToken), logRoot, logChild, logGrand, logOther, logCustom, logSelf, logTree)
	assertIDs("SELF", visibleIDs(opSelfToken), logSelf)
	assertIDs("DEPT", visibleIDs(opDeptToken), logRoot)
	assertIDs("DEPT_AND_CHILDREN", visibleIDs(opTreeToken), logChild, logGrand, logSelf, logTree)
	assertIDs("CUSTOM", visibleIDs(opCustomToken), logGrand, logOther)

	// 统计与趋势复用同一数据范围
	stats := decodeEnvelopeData[map[string]any](t, env.request(
		t, http.MethodGet, "/api/v1/system/logs/visit-stats", opDeptToken, nil,
	))
	if stats["totalCount"].(float64) != 1 {
		t.Fatalf("DEPT stats total = %v", stats["totalCount"])
	}
	trend := decodeEnvelopeData[[]map[string]any](t, env.request(
		t,
		http.MethodGet,
		"/api/v1/system/logs/visit-trend?startDate="+url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339))+
			"&endDate="+url.QueryEscape(now.Add(time.Hour).Format(time.RFC3339)),
		opDeptToken,
		nil,
	))
	totalTrend := 0
	for _, item := range trend {
		totalTrend += int(item["count"].(float64))
	}
	if totalTrend != 1 {
		t.Fatalf("DEPT trend total = %d", totalTrend)
	}
	// 范围外详情按 404
	requireErrorEnvelope(t, env.request(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/system/logs/%d", logOther),
		opDeptToken,
		nil,
	), http.StatusNotFound, 404)
}
