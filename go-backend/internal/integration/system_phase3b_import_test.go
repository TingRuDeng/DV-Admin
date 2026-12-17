//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/importdjango"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"golang.org/x/crypto/bcrypt"
)

func importTimestamp(value time.Time) string {
	return value.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

func defaultImportValue(t *testing.T, table string, column importdjango.ColumnSchema) any {
	t.Helper()
	if column.Nullable {
		return nil
	}
	if column.IsID && column.Name == "id" {
		t.Fatalf("表 %s 行缺少显式 id", table)
	}
	switch column.Name {
	case "created_at", "updated_at", "date_joined", "read_time":
		return importTimestamp(time.Date(2025, 1, 2, 3, 4, 5, 123456000, time.UTC))
	case "is_superuser", "is_staff":
		return false
	case "params", "target_user_ids", "request_context":
		return []any{}
	case "id", "parent_id", "status", "sort", "visible", "gender", "is_active",
		"is_default", "data_scope", "type", "target_type", "publish_status",
		"response_status", "execution_time", "publisher_id", "dept_id",
		"notice_id", "user_id", "users_id", "roles_id", "permissions_id",
		"departments_id":
		return int64(0)
	default:
		return ""
	}
}

func completeImportRow(
	t *testing.T,
	table string,
	overrides map[string]any,
) importdjango.Row {
	t.Helper()
	schema, exists := importdjango.SchemaFor(table)
	if !exists {
		t.Fatalf("unknown import table %s", table)
	}
	row := importdjango.Row{}
	for _, column := range schema.Columns {
		if value, provided := overrides[column.Name]; provided {
			row[column.Name] = value
			continue
		}
		row[column.Name] = defaultImportValue(t, table, column)
	}
	for key := range overrides {
		found := false
		for _, column := range schema.Columns {
			if column.Name == key {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("表 %s 未知字段 %s", table, key)
		}
	}
	return row
}

func fullImportBundleRows(t *testing.T, idpIssuer string) map[string][]importdjango.Row {
	t.Helper()
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Legacy-passphrase-2026"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("generate legacy bcrypt hash: %v", err)
	}
	ts := importTimestamp(time.Date(2025, 1, 2, 3, 4, 5, 123456000, time.UTC))
	return map[string][]importdjango.Row{
		"system_departments": {
			completeImportRow(t, "system_departments", map[string]any{
				"id": int64(10), "name": "子部门", "parent_id": int64(20), "status": int64(1), "sort": int64(2),
			}),
			completeImportRow(t, "system_departments", map[string]any{
				"id": int64(20), "name": "总部导入", "parent_id": nil, "status": int64(1), "sort": int64(1),
			}),
		},
		"system_permissions": {
			completeImportRow(t, "system_permissions", map[string]any{
				"id": int64(102), "name": "用户管理", "type": "MENU", "parent_id": int64(101),
				"sort": int64(1), "visible": int64(1), "route_name": "User", "route_path": "user",
				"component": "system/user/index",
			}),
			completeImportRow(t, "system_permissions", map[string]any{
				"id": int64(101), "name": "系统管理", "type": "CATALOG", "parent_id": nil,
				"sort": int64(1), "visible": int64(1), "route_name": "System", "route_path": "/system",
				"component": "Layout",
			}),
		},
		"system_roles": {
			completeImportRow(t, "system_roles", map[string]any{
				"id": int64(20), "name": "导入管理员", "code": "ADMIN", "status": int64(1),
				"sort": int64(1), "is_default": int64(0), "desc": "管理员", "data_scope": int64(1),
			}),
			completeImportRow(t, "system_roles", map[string]any{
				"id": int64(21), "name": "导入访客", "code": "VISITOR", "status": int64(1),
				"sort": int64(2), "is_default": int64(1), "desc": "访客", "data_scope": int64(1),
			}),
		},
		"system_users": {
			completeImportRow(t, "system_users", map[string]any{
				"id": int64(30), "username": "legacy", "password": string(passwordHash),
				"name": "旧用户", "name_pinyin": "jiuyonghu", "name_pinyin_initials": "jyh",
				"email": "legacy@example.com", "mobile": "13800138000",
				"avatar": "avatar/default.png", "gender": int64(0), "is_active": int64(1),
				"is_superuser": false, "is_staff": false, "dept_id": int64(10),
				"last_login": nil, "first_name": "", "last_name": "", "date_joined": ts,
			}),
		},
		"system_notices": {
			completeImportRow(t, "system_notices", map[string]any{
				"id": int64(40), "title": "导入通知", "content": "通知内容", "type": int64(1),
				"level": "L", "target_type": int64(1), "target_user_ids": []any{int64(30)},
				"publisher_id": int64(30), "publisher_name": "旧用户", "publish_status": int64(1),
				"publish_time": ts, "revoke_time": nil,
			}),
		},
		"system_notice_reads": {
			completeImportRow(t, "system_notice_reads", map[string]any{
				"id": int64(50), "notice_id": int64(40), "user_id": int64(30), "read_time": ts,
			}),
		},
		"system_operation_log": {
			completeImportRow(t, "system_operation_log", map[string]any{
				"id": int64(60), "user_id": int64(30), "username": "legacy", "name": "旧用户",
				"operation": "导入日志", "method": "POST", "path": "/api/v1/test/",
				"request_id": "req-import-1", "object_type": "system.users", "object_id": "30",
				"request_context": map[string]any{"ok": true}, "response_status": int64(200),
				"ip": "127.0.0.1", "browser": "Chrome", "os": "Linux",
				"execution_time": int64(12), "status": int64(1), "error_msg": "",
			}),
		},
		"oauth_oidc_identities": {
			completeImportRow(t, "oauth_oidc_identities", map[string]any{
				"id": int64(70), "issuer": idpIssuer, "subject": "legacy-subject",
				"user_id": int64(30), "email": "legacy@example.com", "last_login_at": ts,
			}),
		},
		"system_users_to_system_roles": {
			completeImportRow(t, "system_users_to_system_roles", map[string]any{
				"users_id": int64(30), "roles_id": int64(20),
			}),
			completeImportRow(t, "system_users_to_system_roles", map[string]any{
				"users_id": int64(30), "roles_id": int64(21),
			}),
		},
		"system_roles_to_system_permissions": {
			completeImportRow(t, "system_roles_to_system_permissions", map[string]any{
				"roles_id": int64(20), "permissions_id": int64(101),
			}),
			completeImportRow(t, "system_roles_to_system_permissions", map[string]any{
				"roles_id": int64(20), "permissions_id": int64(102),
			}),
		},
		"system_roles_to_system_departments": {
			completeImportRow(t, "system_roles_to_system_departments", map[string]any{
				"roles_id": int64(20), "departments_id": int64(20),
			}),
			completeImportRow(t, "system_roles_to_system_departments", map[string]any{
				"roles_id": int64(20), "departments_id": int64(10),
			}),
		},
	}
}

func cloneImportTables(source map[string][]importdjango.Row) map[string][]importdjango.Row {
	result := make(map[string][]importdjango.Row, len(source))
	for table, rows := range source {
		copied := make([]importdjango.Row, 0, len(rows))
		for _, row := range rows {
			rowCopy := make(importdjango.Row, len(row))
			for key, value := range row {
				rowCopy[key] = value
			}
			copied = append(copied, rowCopy)
		}
		result[table] = copied
	}
	return result
}

func writeImportBundle(
	t *testing.T,
	dir string,
	tables map[string][]importdjango.Row,
) string {
	t.Helper()
	tablesDir := filepath.Join(dir, importdjango.TablesDirectoryName)
	if err := os.MkdirAll(tablesDir, 0o755); err != nil {
		t.Fatalf("mkDir tables: %v", err)
	}
	manifest := importdjango.Manifest{
		SchemaVersion: importdjango.ManifestSchemaVersion,
		Source:        "django-integration-test",
		ExportedAt:    "2025-01-02T03:04:05.123456Z",
		Tables:        map[string]importdjango.ManifestTable{},
	}
	for _, table := range importdjango.ImportOrder() {
		schema, exists := importdjango.SchemaFor(table)
		if !exists {
			t.Fatalf("missing schema for %s", table)
		}
		rows := tables[table]
		if rows == nil {
			rows = []importdjango.Row{}
		}
		var buffer strings.Builder
		for _, row := range rows {
			encoded, err := json.Marshal(row)
			if err != nil {
				t.Fatalf("marshal %s row: %v", table, err)
			}
			buffer.Write(encoded)
			buffer.WriteByte('\n')
		}
		content := buffer.String()
		if err := os.WriteFile(filepath.Join(tablesDir, table+".ndjson"), []byte(content), 0o644); err != nil {
			t.Fatalf("write table %s: %v", table, err)
		}
		checksum, err := importdjango.ChecksumRows(schema, rows)
		if err != nil {
			t.Fatalf("checksum %s: %v", table, err)
		}
		manifest.Tables[table] = importdjango.ManifestTable{
			Rows:   int64(len(rows)),
			Bytes:  int64(len(content)),
			SHA256: checksum,
		}
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, importdjango.ManifestFileName), encoded, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return dir
}

func runImportDjangoCLI(t *testing.T, binary, databaseURL string, args ...string) (int, string, string) {
	t.Helper()
	command := exec.Command(binary, append([]string{"import-django"}, args...)...)
	command.Env = []string{
		"APP_ENV=production",
		"DATABASE_URL=" + databaseURL,
	}
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			return exitError.ExitCode(), stdout.String(), stderr.String()
		}
		t.Fatalf("run import-django CLI: %v", err)
	}
	return 0, stdout.String(), stderr.String()
}

func TestPhase3BImportDjangoFullRoundTripIdempotentAndSequences(t *testing.T) {
	databaseURL, _ := requireIntegrationEnvironment(t)
	pool, redisClient := prepareEmptyMigratedIntegration(t)
	idp := newMockOIDCIdP(t)
	bundleDir := writeImportBundle(t, t.TempDir(), fullImportBundleRows(t, idp.issuer))
	binary := buildLiveServerBinary(t)

	exitCode, stdout, stderr := runImportDjangoCLI(t, binary, databaseURL, "--src", bundleDir, "--dry-run")
	if exitCode != 0 || !strings.Contains(stdout, "import-django dry-run passed") {
		t.Fatalf("dry-run CLI failed: exit=%d stdout=%s stderr=%s", exitCode, stdout, stderr)
	}
	for _, table := range importdjango.ImportOrder() {
		if !strings.Contains(stdout, table+": rows=") {
			t.Fatalf("dry-run output missing table %s: %s", table, stdout)
		}
	}
	if count := queryInt64(t, pool, `SELECT count(*) FROM system_users`); count != 0 {
		t.Fatalf("dry-run must not write database: users=%d", count)
	}

	exitCode, stdout, stderr = runImportDjangoCLI(t, binary, databaseURL, "--src", bundleDir)
	if exitCode != 0 || !strings.Contains(stdout, "import-django complete") {
		t.Fatalf("formal CLI import failed: exit=%d stdout=%s stderr=%s", exitCode, stdout, stderr)
	}
	expectedRows := map[string]int64{
		"system_departments":                 2,
		"system_permissions":                 2,
		"system_roles":                       2,
		"system_users":                       1,
		"system_notices":                     1,
		"system_notice_reads":                1,
		"system_operation_log":               1,
		"oauth_oidc_identities":              1,
		"system_users_to_system_roles":       2,
		"system_roles_to_system_permissions": 2,
		"system_roles_to_system_departments": 2,
	}
	for table, expected := range expectedRows {
		if count := queryInt64(t, pool, fmt.Sprintf(`SELECT count(*) FROM %s`, table)); count != expected {
			t.Fatalf("table %s count = %d, want %d", table, count, expected)
		}
	}
	if name := queryScalarText(t, pool, `SELECT name FROM system_departments WHERE id = 10`); name != "子部门" {
		t.Fatalf("department 10 parent update = %q", name)
	}
	if parentID := queryInt64(t, pool, `SELECT parent_id FROM system_departments WHERE id = 10`); parentID != 20 {
		t.Fatalf("out-of-order department parent_id = %d, want 20", parentID)
	}
	if parentID := queryInt64(t, pool, `SELECT parent_id FROM system_permissions WHERE id = 102`); parentID != 101 {
		t.Fatalf("out-of-order permission parent_id = %d, want 101", parentID)
	}
	storedPassword := queryScalarText(t, pool, `SELECT password FROM system_users WHERE id = 30`)
	if !strings.HasPrefix(storedPassword, "$2") || !auth.VerifyPassword("Legacy-passphrase-2026", storedPassword) {
		t.Fatalf("imported password hash is not usable: %q", storedPassword)
	}

	report, err := importdjango.Run(context.Background(), databaseURL, bundleDir, false)
	if err != nil {
		t.Fatalf("idempotent second import failed: %v", err)
	}
	if len(report.Tables) != len(importdjango.ImportOrder()) {
		t.Fatalf("report table count = %d", len(report.Tables))
	}
	for table, expected := range expectedRows {
		if count := queryInt64(t, pool, fmt.Sprintf(`SELECT count(*) FROM %s`, table)); count != expected {
			t.Fatalf("table %s count after re-import = %d, want %d", table, count, expected)
		}
	}

	entityTables := []string{
		"system_departments", "system_permissions", "system_roles", "system_users",
		"system_notices", "system_notice_reads", "system_operation_log", "oauth_oidc_identities",
	}
	for _, table := range entityTables {
		maxID := queryInt64(t, pool, fmt.Sprintf(`SELECT COALESCE(MAX(id), 0) FROM %s`, table))
		sequenceName := table + "_id_seq"
		var lastValue int64
		err := pool.QueryRow(context.Background(), `
			SELECT last_value FROM pg_sequences
			WHERE schemaname = current_schema() AND sequencename = $1
		`, sequenceName).Scan(&lastValue)
		if err != nil || lastValue != maxID {
			t.Fatalf("sequence %s last_value=%d err=%v, want max id %d", sequenceName, lastValue, err, maxID)
		}
	}
	var newDepartmentID int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO system_departments (name, status, sort) VALUES ('新部门', 1, 0) RETURNING id
	`).Scan(&newDepartmentID); err != nil {
		t.Fatalf("insert department after setval: %v", err)
	}
	if newDepartmentID != 21 {
		t.Fatalf("new department id = %d, want 21", newDepartmentID)
	}

	env := newPhase3bEnvironmentOnPool(t, pool, redisClient, phase3bOptions{})
	loginResponse := env.passwordLogin(t, "legacy", "Legacy-passphrase-2026", nil)
	tokens := decodeLoginResult(t, loginResponse)
	infoResponse := env.request(t, http.MethodGet, "/api/v1/oauth/info/", tokens.AccessToken, nil)
	requireSuccessEnvelope(t, infoResponse)
	var info struct {
		Username string   `json:"username"`
		DeptName string   `json:"deptName"`
		Roles    []string `json:"roles"`
	}
	if err := json.Unmarshal(infoResponse.Envelope.Data, &info); err != nil {
		t.Fatalf("decode imported user info: %v", err)
	}
	if info.Username != "legacy" || info.DeptName != "子部门" ||
		strings.Join(info.Roles, ",") != "ADMIN,VISITOR" {
		t.Fatalf("imported user relations mismatch: %#v", info)
	}
	if count := queryInt64(t, pool, `
		SELECT count(*) FROM system_notice_reads WHERE notice_id = 40 AND user_id = 30
	`); count != 1 {
		t.Fatalf("imported notice read relation count = %d", count)
	}
	if count := queryInt64(t, pool, `
		SELECT count(*) FROM oauth_oidc_identities
		WHERE issuer = $1 AND subject = 'legacy-subject' AND user_id = 30
	`, idp.issuer); count != 1 {
		t.Fatalf("imported OIDC identity count = %d", count)
	}

	oidcEnv := newPhase3bEnvironmentOnPool(t, pool, redisClient, phase3bOptions{
		OIDC: oidcTestConfig(idp, nil),
	})
	idp.setClaims(map[string]any{
		"sub":                "legacy-subject",
		"email":              "new-email@example.com",
		"email_verified":     true,
		"name":               "身份提供方新姓名",
		"preferred_username": "legacy-idp",
	})
	oidcTokens := decodeOIDCLoginSuccess(t, ssoLogin(t, oidcEnv, idp, nil))
	if id := currentUserIDFromToken(t, oidcEnv, oidcTokens.AccessToken); id != 30 {
		t.Fatalf("imported OIDC identity resolved user %d, want 30", id)
	}
	if name := queryScalarText(t, pool, `SELECT name FROM system_users WHERE id = 30`); name != "旧用户" {
		t.Fatalf("imported OIDC login overwrote local name: %q", name)
	}
	if count := queryInt64(t, pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 1 {
		t.Fatalf("imported OIDC login created extra identity: count=%d", count)
	}
}

func TestPhase3BImportDjangoPreflightRejectsInvalidBundles(t *testing.T) {
	databaseURL, _ := requireIntegrationEnvironment(t)
	pool, _ := prepareEmptyMigratedIntegration(t)
	idp := newMockOIDCIdP(t)
	baseRows := fullImportBundleRows(t, idp.issuer)

	assertNoWrites := func(t *testing.T) {
		t.Helper()
		for _, table := range importdjango.ImportOrder() {
			if count := queryInt64(t, pool, fmt.Sprintf(`SELECT count(*) FROM %s`, table)); count != 0 {
				t.Fatalf("preflight failure wrote table %s rows=%d", table, count)
			}
		}
	}

	t.Run("tampered manifest checksum", func(t *testing.T) {
		dir := writeImportBundle(t, t.TempDir(), baseRows)
		manifestPath := filepath.Join(dir, importdjango.ManifestFileName)
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatalf("read manifest: %v", err)
		}
		var manifest importdjango.Manifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("decode manifest: %v", err)
		}
		entry := manifest.Tables["system_users"]
		entry.SHA256 = strings.Repeat("0", 64)
		manifest.Tables["system_users"] = entry
		encoded, _ := json.Marshal(manifest)
		if err := os.WriteFile(manifestPath, encoded, 0o644); err != nil {
			t.Fatalf("write tampered manifest: %v", err)
		}
		if _, err := importdjango.Run(context.Background(), databaseURL, dir, true); err == nil {
			t.Fatal("tampered checksum must be rejected")
		}
		assertNoWrites(t)
	})

	t.Run("missing foreign key", func(t *testing.T) {
		rows := cloneImportTables(baseRows)
		rows["system_users"][0]["dept_id"] = int64(9999)
		dir := writeImportBundle(t, t.TempDir(), rows)
		if _, err := importdjango.Run(context.Background(), databaseURL, dir, true); err == nil ||
			!strings.Contains(err.Error(), "外键") {
			t.Fatalf("missing foreign key error = %v", err)
		}
		assertNoWrites(t)
	})

	t.Run("int32 overflow id", func(t *testing.T) {
		rows := cloneImportTables(baseRows)
		rows["system_departments"][0]["id"] = int64(math.MaxInt32) + 1
		dir := writeImportBundle(t, t.TempDir(), rows)
		if _, err := importdjango.Run(context.Background(), databaseURL, dir, true); err == nil {
			t.Fatal("id above MaxInt32 must be rejected")
		}
		assertNoWrites(t)
	})

	t.Run("missing required field", func(t *testing.T) {
		rows := cloneImportTables(baseRows)
		delete(rows["system_users"][0], "username")
		dir := writeImportBundle(t, t.TempDir(), rows)
		if _, err := importdjango.Run(context.Background(), databaseURL, dir, true); err == nil {
			t.Fatal("missing required field must be rejected")
		}
		assertNoWrites(t)
	})
}

func TestPhase3BImportDjangoRollsBackWhenTargetHasExtraRows(t *testing.T) {
	databaseURL, _ := requireIntegrationEnvironment(t)
	pool, _ := prepareEmptyMigratedIntegration(t)
	idp := newMockOIDCIdP(t)
	baseRows := fullImportBundleRows(t, idp.issuer)
	originalDir := writeImportBundle(t, t.TempDir(), baseRows)
	if _, err := importdjango.Run(context.Background(), databaseURL, originalDir, false); err != nil {
		t.Fatalf("initial import failed: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO system_departments (id, name, status, sort) VALUES (999, '额外部门', 0, 0)
	`); err != nil {
		t.Fatalf("insert extra target row: %v", err)
	}
	modifiedRows := cloneImportTables(baseRows)
	modifiedRows["system_users"][0]["name"] = "被篡改姓名"
	modifiedDir := writeImportBundle(t, t.TempDir(), modifiedRows)
	_, err := importdjango.Run(context.Background(), databaseURL, modifiedDir, false)
	if err == nil || !strings.Contains(err.Error(), "行数不一致") {
		t.Fatalf("import with extra target row error = %v", err)
	}
	if name := queryScalarText(t, pool, `SELECT name FROM system_users WHERE id = 30`); name != "旧用户" {
		t.Fatalf("failed import must roll back bundle writes: user name=%q", name)
	}
	if count := queryInt64(t, pool, `SELECT count(*) FROM system_departments WHERE id = 999`); count != 1 {
		t.Fatal("extra target row must not be deleted")
	}
}
