//go:build integration

package integration

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/xuri/excelize/v2"
)

func decodeEncodedFile(t *testing.T, response integrationHTTPResponse) (string, string, []byte) {
	t.Helper()
	data := decodeEnvelopeData[map[string]any](t, response)
	assertJSONKeys(t, data, "filename", "content", "contentType")
	content, err := base64.StdEncoding.DecodeString(data["content"].(string))
	if err != nil {
		t.Fatalf("decode encoded file base64: %v", err)
	}
	return data["filename"].(string), data["contentType"].(string), content
}

func TestUserExcelTemplateExportPermissionsAndMasking(t *testing.T) {
	env := newPhase3aEnvironment(t)
	templateResponse := env.request(
		t, http.MethodGet, "/api/v1/system/users/template", env.adminToken, nil,
	)
	filename, contentType, content := decodeEncodedFile(t, templateResponse)
	if filename != "用户导入模板.xlsx" ||
		contentType != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("template metadata = %q %q", filename, contentType)
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("open template xlsx: %v", err)
	}
	rows, err := workbook.GetRows(workbook.GetSheetList()[0])
	_ = workbook.Close()
	if err != nil || len(rows) != 2 || rows[0][0] != "用户名*" || rows[1][0] != "zhangsan" {
		t.Fatalf("unexpected template rows: %#v, %v", rows, err)
	}

	visibleDept := insertPhase2Dept(t, env.pool, "导出可见部门", nil)
	hiddenDept := insertPhase2Dept(t, env.pool, "导出隐藏部门", nil)
	visibleUser := insertPhase2User(t, env.pool, "export_visible_user", "", "导出可见", &visibleDept, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET email = 'visible@example.com', mobile = '13900000001' WHERE id = $1`, visibleUser)
	hiddenUser := insertPhase2User(t, env.pool, "export_hidden_user", "", "导出隐藏", &hiddenDept, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET email = 'hidden@example.com', mobile = '13900000002' WHERE id = $1`, hiddenUser)
	disabledUser := insertPhase2User(t, env.pool, "export_disabled_user", "", "导出禁用", &visibleDept, 0, false)
	execSQL(t, env.pool, `UPDATE system_users SET email = 'disabled@example.com', mobile = '13900000003' WHERE id = $1`, disabledUser)
	exportFilterRole := insertPhase2Role(t, env.pool, "导出筛选角色", "export_filter_role", 1, 1)
	attachUserRoles(t, env.pool, visibleUser, exportFilterRole)
	attachUserRoles(t, env.pool, hiddenUser, exportFilterRole)

	_, _, noImportToken := env.createOperator(
		t, "excel_no_import", []string{"system:users:query"}, systemDataScopeAll(), nil, nil,
	)
	requireErrorEnvelope(t, env.request(
		t, http.MethodGet, "/api/v1/system/users/template", noImportToken, nil,
	), http.StatusForbidden, 403)
	requireErrorEnvelope(t, env.request(
		t, http.MethodPost, "/api/v1/system/users/export/", noImportToken, nil,
	), http.StatusForbidden, 403)

	operatorID, _, operatorToken := env.createOperator(
		t,
		"export_operator",
		[]string{"system:users:export"},
		systemDataScopeDept(),
		nil,
		&visibleDept,
	)
	exportResponse := env.request(
		t, http.MethodPost, "/api/v1/system/users/export/", operatorToken, nil,
	)
	exportName, exportType, exportContent := decodeEncodedFile(t, exportResponse)
	if exportName != "用户导出.csv" || exportType != "text/csv;charset=utf-8" {
		t.Fatalf("export metadata = %q %q", exportName, exportType)
	}
	if !bytes.HasPrefix(exportContent, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("export CSV missing UTF-8 BOM")
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(exportContent, []byte{0xEF, 0xBB, 0xBF})))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("parse export CSV: %v", err)
	}
	if len(records) < 3 || strings.Join(records[0], ",") != "用户名,姓名,邮箱,手机号,状态,创建时间" {
		t.Fatalf("unexpected CSV records: %#v", records)
	}
	byUsername := make(map[string][]string)
	for _, row := range records[1:] {
		byUsername[row[0]] = row
	}
	if _, hidden := byUsername["export_hidden_user"]; hidden {
		t.Fatal("export leaked hidden scope user")
	}
	if _, exists := byUsername["export_disabled_user"]; !exists {
		t.Fatal("export missing visible disabled user")
	}
	if _, exists := byUsername["export_operator"]; !exists {
		t.Fatal("export missing operator itself")
	}
	if row := byUsername["export_visible_user"]; len(row) != 6 ||
		row[2] != "v******@example.com" || row[3] != "139****0001" {
		t.Fatalf("masked visible export row = %#v", row)
	}
	if row := byUsername["export_operator"]; len(row) != 6 || row[2] != "" || row[3] != "" {
		t.Fatalf("operator export row = %#v", row)
	}
	if strings.Contains(string(exportContent), "visible@example.com") ||
		strings.Contains(string(exportContent), "hidden@example.com") {
		t.Fatal("export CSV leaked raw email")
	}

	// 请求筛选条件（查询参数与 JSON body）
	filteredResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/system/users/export/?search="+url.QueryEscape("导出可见"),
		operatorToken,
		nil,
	)
	_, _, filteredContent := decodeEncodedFile(t, filteredResponse)
	filteredReader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(filteredContent, []byte{0xEF, 0xBB, 0xBF})))
	filteredRecords, err := filteredReader.ReadAll()
	if err != nil || len(filteredRecords) != 2 || filteredRecords[1][0] != "export_visible_user" {
		t.Fatalf("search filtered export = %#v, %v", filteredRecords, err)
	}
	bodyFilteredResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/system/users/export/",
		operatorToken,
		map[string]any{"isActive": 0, "deptId": visibleDept},
	)
	_, _, bodyFilteredContent := decodeEncodedFile(t, bodyFilteredResponse)
	bodyReader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(bodyFilteredContent, []byte{0xEF, 0xBB, 0xBF})))
	bodyRecords, err := bodyReader.ReadAll()
	if err != nil || len(bodyRecords) != 2 || bodyRecords[1][0] != "export_disabled_user" {
		t.Fatalf("body filtered export = %#v, %v", bodyRecords, err)
	}
	for _, query := range []string{
		fmt.Sprintf("roleId=%d", exportFilterRole),
		fmt.Sprintf("role_id=%d", exportFilterRole),
	} {
		roleFilteredResponse := env.request(
			t,
			http.MethodPost,
			"/api/v1/system/users/export/?"+query,
			operatorToken,
			nil,
		)
		_, _, roleFilteredContent := decodeEncodedFile(t, roleFilteredResponse)
		roleReader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(roleFilteredContent, []byte{0xEF, 0xBB, 0xBF})))
		roleRecords, err := roleReader.ReadAll()
		if err != nil || len(roleRecords) != 2 || roleRecords[1][0] != "export_visible_user" {
			t.Fatalf("role filtered export (%s) = %#v, %v", query, roleRecords, err)
		}
	}
	bodyRoleFilteredResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/system/users/export/",
		operatorToken,
		map[string]any{"role_id": exportFilterRole},
	)
	_, _, bodyRoleFilteredContent := decodeEncodedFile(t, bodyRoleFilteredResponse)
	bodyRoleReader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(bodyRoleFilteredContent, []byte{0xEF, 0xBB, 0xBF})))
	bodyRoleRecords, err := bodyRoleReader.ReadAll()
	if err != nil || len(bodyRoleRecords) != 2 || bodyRoleRecords[1][0] != "export_visible_user" {
		t.Fatalf("body role filtered export = %#v, %v", bodyRoleRecords, err)
	}
	requireErrorEnvelope(
		t,
		env.request(t, http.MethodPost, "/api/v1/system/users/export/?roleId=abc", operatorToken, nil),
		http.StatusUnprocessableEntity,
		422,
	)
	// 超管导出包含范围外用户与原始敏感字段
	adminExport := env.request(
		t, http.MethodPost, "/api/v1/system/users/export/", env.adminToken, nil,
	)
	_, _, adminContent := decodeEncodedFile(t, adminExport)
	if !strings.Contains(string(adminContent), "hidden@example.com") ||
		!strings.Contains(string(adminContent), "13900000002") {
		t.Fatal("superuser export should include raw hidden scope user")
	}
	_ = operatorID
}

type excelImportOutcome struct {
	ValidCount   int      `json:"validCount"`
	SkippedCount int      `json:"skippedCount"`
	InvalidCount int      `json:"invalidCount"`
	MessageList  []string `json:"messageList"`
}

func TestUserExcelImportRowsBoundaryDuplicatesAndTransactions(t *testing.T) {
	env := newPhase3aEnvironment(t)
	deptVisible := insertPhase2Dept(t, env.pool, "导入可见部门", nil)
	deptChild := insertPhase2Dept(t, env.pool, "导入子部门", &deptVisible)
	deptHidden := insertPhase2Dept(t, env.pool, "导入隐藏部门", nil)
	execSQL(t, env.pool, `UPDATE system_roles SET is_default = 0`)
	roleAllowed := insertPhase2Role(t, env.pool, "导入允许角色", "import_allowed_role", 1, 1)
	execSQL(t, env.pool, `UPDATE system_roles SET is_default = 1 WHERE id = $1`, roleAllowed)
	roleScoped := insertPhase2Role(t, env.pool, "导入部门范围角色", "import_scoped_role", 1, 3)
	roleDisabled := insertPhase2Role(t, env.pool, "导入禁用角色", "import_disabled_role", 0, 1)
	roleHighID := insertPhase2Role(t, env.pool, "导入高权限角色", "import_high_role", 1, 1)
	highPermission := insertPhase2Permission(t, env.pool, "system:users:query")
	attachRolePermissions(t, env.pool, roleHighID, highPermission)
	existingUser := insertPhase2User(t, env.pool, "import_existing_user", "", "已存在用户", &deptVisible, 1, false)
	execSQL(t, env.pool, `UPDATE system_users SET mobile = '13911113333' WHERE id = $1`, existingUser)

	_, _, noWriteToken := env.createOperator(
		t,
		"import_no_write",
		[]string{"system:users:import"},
		systemDataScopeAll(),
		nil,
		nil,
	)
	headers := userImportHeaders()
	workbook := buildUserImportWorkbook(t, headers, [][]string{
		{"u_import_valid", "导入用户", "", "", "1", "", fmt.Sprintf("%d", roleAllowed)},
		{"u_import_valid", "重复文件内", "", "", "1", "", fmt.Sprintf("%d", roleAllowed)},
		{"u_import_dup_mobile", "重复手机号", "", "13911113333", "1", "", fmt.Sprintf("%d", roleAllowed)},
		{"import_existing_user", "重复用户名", "", "", "1", "", fmt.Sprintf("%d", roleAllowed)},
		{"u_import_high_role", "高权限角色", "", "", "1", "", fmt.Sprintf("%d", roleHighID)},
		{"u_import_disabled_role", "禁用角色", "", "", "1", "", fmt.Sprintf("%d", roleDisabled)},
		{"u_import_sensitive_denied", "敏感拒绝", "deny@example.com", "13911114444", "1", "", fmt.Sprintf("%d", roleAllowed)},
		{"u_import_fallback_dept", "部门回退", "", "", "9", "999999", fmt.Sprintf("%d", roleAllowed)},
		{"u_import_bad_role", "坏角色", "", "", "1", "", "abc"},
		{"", "空用户名", "", "", "0", "", fmt.Sprintf("%d", roleAllowed)},
	})
	importResponse := env.uploadMultipart(
		t,
		"/api/v1/system/users/import",
		noWriteToken,
		"file",
		"users.xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		workbook,
		fmt.Sprintf("deptId=%d", deptVisible),
	)
	imported := decodeEnvelopeData[excelImportOutcome](t, importResponse)
	if imported.ValidCount != 2 || imported.SkippedCount != 3 || imported.InvalidCount != 5 {
		t.Fatalf("unexpected import counts: %#v messages=%v", imported, imported.MessageList)
	}
	if len(imported.MessageList) == 0 {
		t.Fatal("import should return messageList")
	}
	messageText := strings.Join(imported.MessageList, "\n")
	if !strings.Contains(messageText, "已跳过") ||
		!strings.Contains(messageText, "缺少字段写入权限") ||
		!strings.Contains(messageText, "不存在或已禁用") ||
		!strings.Contains(messageText, "部门ID '999999' 不存在，使用默认部门") {
		t.Fatalf("unexpected import messages:\n%s", messageText)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'u_import_valid'`) != 1 ||
		queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'u_import_fallback_dept'`) != 1 {
		t.Fatal("valid import rows not persisted")
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username IN ('u_import_high_role','u_import_disabled_role','u_import_sensitive_denied','u_import_bad_role','u_import_dup_mobile')`) != 0 {
		t.Fatal("invalid import rows must not persist")
	}
	validHash := queryScalarText(t, env.pool, `SELECT password FROM system_users WHERE username = 'u_import_valid'`)
	if !auth.VerifyPassword(integrationDefault, validHash) {
		t.Fatal("imported user default password hash invalid")
	}
	if queryScalarText(t, env.pool, `SELECT name_pinyin FROM system_users WHERE username = 'u_import_valid'`) == "" ||
		queryScalarText(t, env.pool, `SELECT name_pinyin_initials FROM system_users WHERE username = 'u_import_valid'`) == "" {
		t.Fatal("imported user pinyin not populated")
	}
	importedID := queryScalarInt32(t, env.pool, `SELECT id FROM system_users WHERE username = 'u_import_valid'`)
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users_to_system_roles WHERE users_id = $1 AND roles_id = $2`, importedID, roleAllowed) != 1 {
		t.Fatal("imported user role not assigned")
	}
	if queryScalarInt32(t, env.pool, `SELECT dept_id FROM system_users WHERE username = 'u_import_fallback_dept'`) != deptVisible {
		t.Fatal("fallback department not applied")
	}

	// 受限操作者：data_scope、field:write 与行级授权边界
	_, _, scopedToken := env.createOperator(
		t,
		"import_scoped_writer",
		[]string{"system:users:import", "system:users:field:write"},
		systemDataScopeDept(),
		nil,
		&deptVisible,
	)
	scopedWorkbook := buildUserImportWorkbook(t, headers, [][]string{
		{"u_scoped_valid", "范围有效", "scoped@example.com", "13922220001", "2", fmt.Sprintf("%d", deptVisible), fmt.Sprintf("%d", roleScoped)},
		{"u_scoped_blank_dept", "默认部门", "", "", "1", "", fmt.Sprintf("%d", roleScoped)},
		{"u_scoped_child_out", "子部门越权", "", "", "1", fmt.Sprintf("%d", deptChild), fmt.Sprintf("%d", roleScoped)},
		{"u_scoped_hidden_out", "隐藏部门越权", "", "", "1", fmt.Sprintf("%d", deptHidden), fmt.Sprintf("%d", roleScoped)},
		{"u_scoped_high_role", "越权角色", "", "", "1", fmt.Sprintf("%d", deptVisible), fmt.Sprintf("%d", roleHighID)},
	})
	scopedResponse := env.uploadMultipart(
		t,
		"/api/v1/system/users/import",
		scopedToken,
		"file",
		"scoped.xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		scopedWorkbook,
		fmt.Sprintf("deptId=%d", deptVisible),
	)
	scopedImported := decodeEnvelopeData[excelImportOutcome](t, scopedResponse)
	if scopedImported.ValidCount != 2 || scopedImported.InvalidCount != 3 || scopedImported.SkippedCount != 0 {
		t.Fatalf("scoped import result = %#v messages=%v", scopedImported, scopedImported.MessageList)
	}
	if queryScalarText(t, env.pool, `SELECT email FROM system_users WHERE username = 'u_scoped_valid'`) != "scoped@example.com" ||
		queryScalarText(t, env.pool, `SELECT mobile FROM system_users WHERE username = 'u_scoped_valid'`) != "13922220001" {
		t.Fatal("field write import did not persist raw sensitive fields")
	}
	if queryScalarInt32(t, env.pool, `SELECT dept_id FROM system_users WHERE username = 'u_scoped_blank_dept'`) != deptVisible {
		t.Fatal("blank department should fall back to default deptId")
	}
	for _, username := range []string{"u_scoped_child_out", "u_scoped_hidden_out", "u_scoped_high_role"} {
		if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = $1`, username) != 0 {
			t.Fatalf("out-of-scope import row %s should not persist", username)
		}
	}

	// 唯一约束竞态通过 SAVEPOINT 转为跳过，其他数据库异常整批回滚
	execSQL(t, env.pool, `
		CREATE OR REPLACE FUNCTION simulate_unique_conflict() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.username = 'u_race_conflict' THEN
				RAISE EXCEPTION 'duplicate username' USING ERRCODE = '23505', CONSTRAINT = 'system_users_username_key';
			END IF;
			RETURN NEW;
		END;
		$$
	`)
	execSQL(t, env.pool, `
		CREATE TRIGGER simulate_unique_conflict_trigger BEFORE INSERT ON system_users
		FOR EACH ROW EXECUTE FUNCTION simulate_unique_conflict()
	`)
	raceWorkbook := buildUserImportWorkbook(t, headers, [][]string{
		{"u_race_conflict", "竞态冲突", "", "", "1", fmt.Sprintf("%d", deptVisible), fmt.Sprintf("%d", roleAllowed)},
		{"u_race_ok", "竞态成功", "", "", "1", fmt.Sprintf("%d", deptVisible), fmt.Sprintf("%d", roleAllowed)},
	})
	raceResponse := env.uploadMultipart(
		t,
		"/api/v1/system/users/import",
		noWriteToken,
		"file",
		"race.xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		raceWorkbook,
		fmt.Sprintf("deptId=%d", deptVisible),
	)
	raceImported := decodeEnvelopeData[excelImportOutcome](t, raceResponse)
	if raceImported.ValidCount != 1 || raceImported.SkippedCount != 1 || raceImported.InvalidCount != 0 {
		t.Fatalf("race import result = %#v messages=%v", raceImported, raceImported.MessageList)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'u_race_ok'`) != 1 ||
		queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username = 'u_race_conflict'`) != 0 {
		t.Fatal("unexpected race import persistence")
	}
	execSQL(t, env.pool, `DROP TRIGGER simulate_unique_conflict_trigger ON system_users`)
	execSQL(t, env.pool, `
		CREATE OR REPLACE FUNCTION simulate_unexpected_failure() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.username = 'u_boom_failure' THEN
				RAISE EXCEPTION 'unexpected database failure';
			END IF;
			RETURN NEW;
		END;
		$$
	`)
	execSQL(t, env.pool, `
		CREATE TRIGGER simulate_unexpected_failure_trigger BEFORE INSERT ON system_users
		FOR EACH ROW EXECUTE FUNCTION simulate_unexpected_failure()
	`)
	boomWorkbook := buildUserImportWorkbook(t, headers, [][]string{
		{"u_before_boom", "异常前成功", "", "", "1", fmt.Sprintf("%d", deptVisible), fmt.Sprintf("%d", roleAllowed)},
		{"u_boom_failure", "触发异常", "", "", "1", fmt.Sprintf("%d", deptVisible), fmt.Sprintf("%d", roleAllowed)},
	})
	boomResponse := env.uploadMultipart(
		t,
		"/api/v1/system/users/import",
		noWriteToken,
		"file",
		"boom.xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		boomWorkbook,
		fmt.Sprintf("deptId=%d", deptVisible),
	)
	if boomResponse.Status != http.StatusInternalServerError {
		t.Fatalf("unexpected db failure status=%d body=%s", boomResponse.Status, boomResponse.Raw)
	}
	if queryScalarInt32(t, env.pool, `SELECT count(*)::int FROM system_users WHERE username IN ('u_before_boom','u_boom_failure')`) != 0 {
		t.Fatal("unexpected database failure must roll back entire import batch")
	}
}

func TestUserExcelImportRejectsInvalidFiles(t *testing.T) {
	env := newPhase3aEnvironment(t)
	_, _, importToken := env.createOperator(
		t, "import_file_validator", []string{"system:users:import"}, systemDataScopeAll(), nil, nil,
	)
	xlsxType := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	nonXlsx := env.uploadMultipart(
		t, "/api/v1/system/users/import", importToken, "file", "users.txt", "text/plain",
		[]byte("not excel"), "",
	)
	requireErrorEnvelope(t, nonXlsx, http.StatusBadRequest, 400)
	if !strings.Contains(nonXlsx.Envelope.Message, "仅支持 .xlsx 格式") {
		t.Fatalf("non-xlsx message = %q", nonXlsx.Envelope.Message)
	}
	malformed := env.uploadMultipart(
		t, "/api/v1/system/users/import", importToken, "file", "broken.xlsx", xlsxType,
		[]byte("not a valid xlsx"), "",
	)
	requireErrorEnvelope(t, malformed, http.StatusBadRequest, 400)
	if !strings.Contains(malformed.Envelope.Message, "Excel 文件解析失败") {
		t.Fatalf("malformed xlsx message = %q", malformed.Envelope.Message)
	}
	missingHeader := buildUserImportWorkbook(t, []string{"姓名"}, [][]string{{"张三"}})
	missingHeaderResp := env.uploadMultipart(
		t, "/api/v1/system/users/import", importToken, "file", "missing.xlsx", xlsxType,
		missingHeader, "",
	)
	requireErrorEnvelope(t, missingHeaderResp, http.StatusBadRequest, 400)
	if !strings.Contains(missingHeaderResp.Envelope.Message, "缺少必要字段: 用户名*") {
		t.Fatalf("missing header message = %q", missingHeaderResp.Envelope.Message)
	}
	emptyHeader := buildUserImportWorkbook(t, []string{""}, nil)
	emptyHeaderResp := env.uploadMultipart(
		t, "/api/v1/system/users/import", importToken, "file", "empty.xlsx", xlsxType,
		emptyHeader, "",
	)
	requireErrorEnvelope(t, emptyHeaderResp, http.StatusBadRequest, 400)

	rows := make([][]string, 0, 501)
	for index := 0; index < 501; index++ {
		rows = append(rows, []string{fmt.Sprintf("u_limit_%d", index)})
	}
	tooMany := buildUserImportWorkbook(t, []string{"用户名*"}, rows)
	tooManyResp := env.uploadMultipart(
		t, "/api/v1/system/users/import", importToken, "file", "too_many.xlsx", xlsxType,
		tooMany, "",
	)
	requireErrorEnvelope(t, tooManyResp, http.StatusBadRequest, 400)
	if !strings.Contains(tooManyResp.Envelope.Message, "500") {
		t.Fatalf("too many rows message = %q", tooManyResp.Envelope.Message)
	}
	invalidDept := env.uploadMultipart(
		t, "/api/v1/system/users/import", importToken, "file", "valid.xlsx", xlsxType,
		buildUserImportWorkbook(t, userImportHeaders(), nil), "deptId=not-int",
	)
	requireErrorEnvelope(t, invalidDept, http.StatusBadRequest, 400)
}
