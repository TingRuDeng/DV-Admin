//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLiveHTTP(t *testing.T) {
	databaseURL, redisURL := requireIntegrationEnvironment(t)
	resetSchema(t, databaseURL)
	if err := db.RunMigrations(context.Background(), databaseURL); err != nil {
		t.Fatalf("RunMigrations() error = %v", err)
	}
	pool := openIntegrationPool(t, databaseURL)
	if err := db.RunSeed(context.Background(), pool, "test"); err != nil {
		t.Fatalf("RunSeed() error = %v", err)
	}
	fixtures := prepareLiveBrowserFixtures(t, pool)
	redisClient := newIntegrationRedisClient(t, redisURL)
	if err := redisClient.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("FlushDB: %v", err)
	}

	binaryPath := buildLiveServerBinary(t)
	port := freeLocalPort(t)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	mediaRoot := filepath.Join(t.TempDir(), "media")
	serverOutput := &lockedBuffer{}
	serverCommand := exec.Command(binaryPath, "serve")
	serverCommand.Env = mergeEnvironment(map[string]string{
		"APP_ENV":                     "test",
		"DEBUG":                       "false",
		"HOST":                        "127.0.0.1",
		"PORT":                        strconv.Itoa(port),
		"DATABASE_URL":                databaseURL,
		"REDIS_URL":                   redisURL,
		"SECRET_KEY":                  integrationSecret,
		"DEFAULT_PASSWORD":            integrationDefault,
		"JWT_ALGORITHM":               "HS256",
		"JWT_ISSUER":                  "dvadmin",
		"ACCESS_TOKEN_EXPIRE_MINUTES": "30",
		"REFRESH_TOKEN_EXPIRE_DAYS":   "7",
		"PASSWORD_MIN_LENGTH":         "15",
		"PASSWORD_MAX_LENGTH":         "128",
		"MEDIA_ROOT":                  mediaRoot,
		"ALLOWED_HOSTS":               "localhost,127.0.0.1",
		"CORS_ALLOWED_ORIGINS":        "http://localhost:9532,http://127.0.0.1:9532",
		"TRUSTED_PROXY_IPS":           "127.0.0.1/32,::1/128",
		"NO_PROXY":                    "localhost,127.0.0.1,::1",
		"no_proxy":                    "localhost,127.0.0.1,::1",
	})
	serverCommand.Stdout = serverOutput
	serverCommand.Stderr = serverOutput
	if err := serverCommand.Start(); err != nil {
		t.Fatalf("start live server: %v", err)
	}
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- serverCommand.Wait()
	}()
	t.Cleanup(func() {
		if serverCommand.Process == nil {
			return
		}
		select {
		case <-waitCh:
			return
		default:
		}
		_ = serverCommand.Process.Signal(syscall.SIGTERM)
		select {
		case <-waitCh:
		case <-time.After(5 * time.Second):
			_ = serverCommand.Process.Kill()
			<-waitCh
		}
	})

	client := newIntegrationHTTPClient()
	waitForEndpoint(t, client, baseURL+"/health/live", 15*time.Second, serverOutput)

	healthStatus, healthBody, err := getRaw(client, baseURL+"/health")
	if err != nil || healthStatus != http.StatusOK {
		t.Fatalf("GET /health status=%d err=%v body=%s", healthStatus, err, string(healthBody))
	}
	if bytes.Contains(healthBody, []byte(integrationSecret)) ||
		bytes.Contains(healthBody, []byte(databaseURL)) ||
		bytes.Contains(healthBody, []byte("version")) ||
		bytes.Contains(healthBody, []byte("postgres")) {
		t.Fatalf("/health leaks configuration: %s", string(healthBody))
	}
	var healthPayload map[string]string
	if err := json.Unmarshal(healthBody, &healthPayload); err != nil || healthPayload["status"] != "healthy" {
		t.Fatalf("unexpected /health body: %s (%v)", string(healthBody), err)
	}
	for _, path := range []string{"/health/live", "/health/ready"} {
		status, body, requestErr := getRaw(client, baseURL+path)
		if requestErr != nil || status != http.StatusOK {
			t.Fatalf("GET %s status=%d err=%v body=%s", path, status, requestErr, string(body))
		}
		var payload map[string]string
		if err := json.Unmarshal(body, &payload); err != nil || payload["status"] == "" {
			t.Fatalf("unexpected %s body: %s", path, string(body))
		}
	}

	loginResponse := requestJSON(t, client, http.MethodPost, baseURL+"/api/v1/oauth/login/", "", map[string]string{
		"username": integrationUsername,
		"password": integrationPassword,
	})
	login := decodeLoginResult(t, loginResponse)
	if login.TokenType != "bearer" || login.ExpiresIn != 1800 || login.RefreshExpiresIn != 604800 ||
		login.AccessToken == "" || login.RefreshToken == "" {
		t.Fatalf("unexpected live login result: %#v", login)
	}

	infoResponse := requestJSON(t, client, http.MethodGet, baseURL+"/api/v1/oauth/info/", login.AccessToken, nil)
	requireSuccessEnvelope(t, infoResponse)
	var info map[string]any
	if err := json.Unmarshal(infoResponse.Envelope.Data, &info); err != nil {
		t.Fatalf("decode info: %v", err)
	}
	if info["username"] != "admin" || info["name"] != "超级管理员" || info["deptName"] != "总部" ||
		info["avatar"] != "/media/avatar/default.png" || info["isActive"] != float64(1) {
		t.Fatalf("unexpected live info: %#v", info)
	}
	roles, ok := info["roles"].([]any)
	if !ok || len(roles) == 0 {
		t.Fatalf("unexpected live roles: %#v", info["roles"])
	}
	hasRoot := false
	for _, role := range roles {
		if role == "ROOT" {
			hasRoot = true
		}
	}
	if !hasRoot {
		t.Fatalf("live info roles missing ROOT: %#v", roles)
	}
	if perms, ok := info["perms"].([]any); !ok || len(perms) != 0 {
		t.Fatalf("superuser perms should be []: %#v", info["perms"])
	}
	for _, field := range []string{"id", "email", "mobile", "gender", "deptId", "roleNames", "createdAt", "updatedAt"} {
		if _, exists := info[field]; !exists {
			t.Fatalf("live info missing field %s: %#v", field, info)
		}
	}

	routesResponse := requestJSON(t, client, http.MethodGet, baseURL+"/api/v1/oauth/menus/routes/", login.AccessToken, nil)
	requireSuccessEnvelope(t, routesResponse)
	var routes []map[string]any
	if err := json.Unmarshal(routesResponse.Envelope.Data, &routes); err != nil {
		t.Fatalf("decode routes: %v", err)
	}
	if len(routes) == 0 {
		t.Fatal("live routes should not be empty")
	}
	for _, route := range routes {
		assertLiveRouteTree(t, route)
	}
	systemRoute := findLiveRoute(routes, "/system")
	if systemRoute == nil || systemRoute["component"] != "Layout" {
		t.Fatalf("live routes missing /system Layout route: %#v", routes)
	}
	children, ok := systemRoute["children"].([]any)
	if !ok || len(children) != 6 {
		t.Fatalf("live /system children = %#v", systemRoute["children"])
	}
	foundUser := false
	for _, rawChild := range children {
		child, ok := rawChild.(map[string]any)
		if !ok {
			t.Fatalf("invalid child route: %#v", rawChild)
		}
		if child["component"] == "system/user/index" {
			foundUser = true
			if _, hasChildren := child["children"]; hasChildren {
				t.Fatalf("leaf route must omit children: %#v", child)
			}
		}
	}
	if !foundUser {
		t.Fatalf("live /system children missing user menu: %#v", children)
	}

	refreshResponse := requestJSON(t, client, http.MethodPost, baseURL+"/api/v1/oauth/refresh-token/", "", map[string]string{
		"refreshToken": login.RefreshToken,
	})
	rotated := decodeLoginResult(t, refreshResponse)
	if rotated.AccessToken == login.AccessToken || rotated.RefreshToken == login.RefreshToken {
		t.Fatal("live refresh must rotate tokens")
	}
	replayResponse := requestJSON(t, client, http.MethodPost, baseURL+"/api/v1/oauth/refresh-token/", "", map[string]string{
		"refreshToken": login.RefreshToken,
	})
	requireErrorEnvelope(t, replayResponse, http.StatusUnauthorized, httpapi.CodeRefreshInvalid)

	logoutResponse := requestJSON(t, client, http.MethodPost, baseURL+"/api/v1/oauth/logout/", rotated.AccessToken, map[string]string{
		"refreshToken": rotated.RefreshToken,
	})
	requireSuccessEnvelope(t, logoutResponse)
	if logoutResponse.Envelope.Message != "登出成功" || string(logoutResponse.Envelope.Data) != "null" {
		t.Fatalf("unexpected live logout response: %s", string(logoutResponse.Raw))
	}
	revokedInfo := requestJSON(t, client, http.MethodGet, baseURL+"/api/v1/oauth/info/", rotated.AccessToken, nil)
	requireErrorEnvelope(t, revokedInfo, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid)
	revokedRefresh := requestJSON(t, client, http.MethodPost, baseURL+"/api/v1/oauth/refresh-token/", "", map[string]string{
		"refreshToken": rotated.RefreshToken,
	})
	requireErrorEnvelope(t, revokedRefresh, http.StatusUnauthorized, httpapi.CodeRefreshInvalid)

	noRedirectClient := *client
	noRedirectClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	noSlashRequest, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		baseURL+"/api/v1/oauth/login",
		strings.NewReader(`{"username":"admin","password":"123456"}`),
	)
	if err != nil {
		t.Fatalf("build no-slash request: %v", err)
	}
	noSlashRequest.Header.Set("Content-Type", "application/json")
	noSlashResponse, err := noRedirectClient.Do(noSlashRequest)
	if err != nil {
		t.Fatalf("no-slash request error: %v", err)
	}
	_ = noSlashResponse.Body.Close()
	if noSlashResponse.StatusCode == http.StatusTemporaryRedirect ||
		noSlashResponse.StatusCode == http.StatusPermanentRedirect ||
		noSlashResponse.StatusCode != http.StatusNotFound {
		t.Fatalf("missing trailing slash status = %d, want 404 without redirect", noSlashResponse.StatusCode)
	}

	verifyProductionServeRejectsUnavailableRedis(t, binaryPath, databaseURL)

	if os.Getenv("RUN_REAL_BACKEND_PLAYWRIGHT") == "1" {
		runFullPlaywrightSmoke(t, baseURL, fixtures)
	}
}

type liveBrowserFixtures struct {
	Username                string
	Password                string
	NoticeTitle             string
	NoticeContent           string
	RBACUsername            string
	RBACPassword            string
	RBACRoleID              int32
	RBACBasePermissionIDs   []int32
	RBACGrainedPermissionID []int32
	LifecycleRoleName       string
	LifecycleDeptName       string
}

func prepareLiveBrowserFixtures(t *testing.T, pool *pgxpool.Pool) liveBrowserFixtures {
	t.Helper()
	ctx := context.Background()

	visibleDeptID := insertRuntimeDepartment(t, pool, "运行时契约部门", 1, 1)
	insertRuntimeDepartment(t, pool, "运行时过滤部门", 0, 2)

	runtimeRoleID := insertPhase2Role(t, pool, "运行时契约角色", "runtime-contract", 1, 1)
	buttonCodes := []string{
		"system:users:query",
		"system:users:add",
		"system:users:edit",
		"system:users:delete",
		"system:users:password:reset",
		"system:users:import",
		"system:users:export",
		"system:roles:query",
		"system:roles:add",
		"system:roles:edit",
		"system:roles:delete",
		"system:departments:query",
		"system:departments:add",
		"system:departments:edit",
		"system:departments:delete",
		"system:permissions:query",
		"system:permissions:add",
		"system:permissions:edit",
		"system:permissions:delete",
		"system:notices:query",
		"system:notices:add",
		"system:notices:edit",
		"system:notices:delete",
		"system:notices:publish",
		"system:notices:revoke",
		"system:logs:query",
		"system:logs:delete",
	}
	buttonIDs := make(map[string]int32, len(buttonCodes))
	allPermissionIDs := make([]int32, 0, len(buttonCodes)+6)
	for _, code := range buttonCodes {
		id := insertPhase2Permission(t, pool, code)
		buttonIDs[code] = id
		allPermissionIDs = append(allPermissionIDs, id)
	}
	var catalogID, userMenuID int32
	catalogID = insertRuntimePermission(
		t, pool,
		"契约目录", "CATALOG",
		runtimeStringPtr("runtime:catalog"),
		runtimeStringPtr("RuntimeContract"),
		runtimeStringPtr("/runtime-contract"),
		runtimeStringPtr("Layout"),
		1, nil,
	)
	userMenuID = insertRuntimePermission(
		t, pool,
		"用户管理", "MENU",
		runtimeStringPtr("runtime:menu"),
		runtimeStringPtr("RuntimeContractUser"),
		runtimeStringPtr("user"),
		runtimeStringPtr("system/user/index"),
		2, &catalogID,
	)
	noticeMenuID := insertRuntimePermission(
		t, pool,
		"通知公告", "MENU",
		runtimeStringPtr("runtime:notice:menu"),
		runtimeStringPtr("RuntimeContractNotice"),
		runtimeStringPtr("notices"),
		runtimeStringPtr("system/notice/index"),
		3, &catalogID,
	)
	logMenuID := insertRuntimePermission(
		t, pool,
		"日志管理", "MENU",
		runtimeStringPtr("system:logs:query"),
		runtimeStringPtr("RuntimeContractLog"),
		runtimeStringPtr("log"),
		runtimeStringPtr("system/log/index"),
		4, &catalogID,
	)
	menuManagementID := insertRuntimePermission(
		t, pool,
		"菜单管理", "MENU",
		runtimeStringPtr("system:permissions:query"),
		runtimeStringPtr("RuntimeContractMenus"),
		runtimeStringPtr("menus"),
		runtimeStringPtr("system/menu/index"),
		5, &catalogID,
	)
	uploadMenuID := insertRuntimePermission(
		t, pool,
		"文件上传", "MENU",
		runtimeStringPtr("demo:upload:query"),
		runtimeStringPtr("RuntimeContractUpload"),
		runtimeStringPtr("upload"),
		runtimeStringPtr("demo/upload"),
		6, &catalogID,
	)
	allPermissionIDs = append(
		allPermissionIDs,
		catalogID, userMenuID, noticeMenuID, logMenuID, menuManagementID, uploadMenuID,
	)
	attachRolePermissions(t, pool, runtimeRoleID, allPermissionIDs...)
	if _, err := pool.Exec(ctx, `
		INSERT INTO system_roles_to_system_permissions (roles_id, permissions_id)
		SELECT $1, permissions_id
		FROM system_roles_to_system_permissions
		WHERE roles_id = (
			SELECT id FROM system_roles WHERE is_default = 1 AND status = 1 ORDER BY id LIMIT 1
		)
		ON CONFLICT DO NOTHING
	`, runtimeRoleID); err != nil {
		t.Fatalf("attach default role permissions to runtime role: %v", err)
	}

	adminID := insertPhase2User(
		t, pool,
		"runtime-admin", "testpass123", "运行时契约管理员",
		&visibleDeptID, 1, false,
	)
	attachUserRoles(t, pool, adminID, runtimeRoleID)
	insertPhase2User(
		t, pool,
		"runtime-extra", "testpass123", "运行时契约分页用户",
		&visibleDeptID, 1, false,
	)
	bootstrapID := insertPhase2User(
		t, pool,
		"rbac-bootstrap", "Bootstrap test passphrase", "权限初始化超管",
		&visibleDeptID, 1, true,
	)
	attachUserRoles(t, pool, bootstrapID, runtimeRoleID)

	rbacRoleID := insertPhase2Role(t, pool, "运行时 RBAC 角色", "runtime-rbac", 1, 1)
	rbacUserID := insertPhase2User(
		t, pool,
		"runtime-rbac", "rbacPass123", "运行时 RBAC 用户",
		&visibleDeptID, 1, false,
	)
	attachUserRoles(t, pool, rbacUserID, rbacRoleID)

	var noticeID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO system_notices (
			title, content, type, level, target_type, target_user_ids,
			publisher_id, publisher_name, publish_status
		)
		VALUES ($1, $2, 1, 'M', 1, '[]'::jsonb, $3, $4, 1)
		RETURNING id
	`, "Go 真实 HTTP 通知", "Go 真实 HTTP 正文", adminID, "runtime-admin").Scan(&noticeID); err != nil {
		t.Fatalf("insert live notice: %v", err)
	}
	_ = noticeID

	insertRuntimeOperationLog(
		t, pool, adminID, "runtime-admin", "运行时契约管理员",
		"真实浏览器日志删除目标", "DELETE", "/api/v1/runtime-contract/logs/delete-target",
		"real-backend-log-delete", `{"password":"delete-secret"}`, 200,
		`{"token":"delete-response-secret"}`, "10.0.0.10", 18, 1, "", 0,
	)
	insertRuntimeOperationLog(
		t, pool, adminID, "runtime-admin", "运行时契约管理员",
		"真实浏览器日志保留目标", "POST", "/api/v1/runtime-contract/logs/keep-target",
		"real-backend-log-keep", `{"status":"keep"}`, 200,
		`{"ok":true}`, "10.0.0.11", 12, 1, "", 0,
	)
	insertRuntimeOperationLog(
		t, pool, adminID, "runtime-admin", "运行时契约管理员",
		"真实浏览器日志清理目标", "POST", "/api/v1/runtime-contract/logs/clear-target",
		"real-backend-log-clear", `{"password":"clear-secret"}`, 500,
		`{"token":"clear-response-secret"}`, "10.0.0.12", 21, 0, "清理前历史样本", 10,
	)
	return liveBrowserFixtures{
		Username:      "runtime-admin",
		Password:      "testpass123",
		NoticeTitle:   "Go 真实 HTTP 通知",
		NoticeContent: "Go 真实 HTTP 正文",
		RBACUsername:  "runtime-rbac",
		RBACPassword:  "rbacPass123",
		RBACRoleID:    rbacRoleID,
		RBACBasePermissionIDs: []int32{
			buttonIDs["system:departments:query"],
			buttonIDs["system:notices:query"],
		},
		RBACGrainedPermissionID: []int32{
			buttonIDs["system:departments:query"],
			buttonIDs["system:notices:query"],
			catalogID,
			userMenuID,
			buttonIDs["system:users:query"],
		},
		LifecycleRoleName: "运行时契约角色",
		LifecycleDeptName: "运行时契约部门",
	}
}

func runtimeStringPtr(value string) *string {
	return &value
}

func insertRuntimeDepartment(t *testing.T, pool *pgxpool.Pool, name string, status, sort int32) int32 {
	t.Helper()
	var id int32
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO system_departments (name, status, sort)
		VALUES ($1, $2, $3)
		RETURNING id
	`, name, status, sort).Scan(&id); err != nil {
		t.Fatalf("insert runtime department %q: %v", name, err)
	}
	return id
}

func insertRuntimePermission(
	t *testing.T,
	pool *pgxpool.Pool,
	name, permissionType string,
	perm, routeName, routePath, component *string,
	sort int32,
	parentID *int32,
) int32 {
	t.Helper()
	var id int32
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO system_permissions (
			name, type, perm, route_name, route_path, component, sort, visible, params, parent_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1, '[]'::jsonb, $8)
		RETURNING id
	`, name, permissionType, perm, routeName, routePath, component, sort, parentID).Scan(&id); err != nil {
		t.Fatalf("insert runtime permission %q: %v", name, err)
	}
	return id
}

func insertRuntimeOperationLog(
	t *testing.T,
	pool *pgxpool.Pool,
	userID int32,
	username, name, operation, method, path, requestID, requestBody string,
	responseStatus int32,
	responseBody, ip string,
	executionTime int32,
	status int32,
	errorMsg string,
	ageDays int,
) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO system_operation_log (
			user_id, username, name, operation, method, path, request_id,
			request_body, response_status, response_body, ip, browser, os,
			execution_time, status, error_msg, created_at, updated_at,
			query_params, request_context, object_type, object_id
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, 'Chromium', 'macOS',
			$12, $13, $14,
			NOW() - make_interval(days => $15),
			NOW() - make_interval(days => $15),
			'', '{}'::jsonb, '', ''
		)
	`, userID, username, name, operation, method, path, requestID,
		requestBody, responseStatus, responseBody, ip,
		executionTime, status, errorMsg, ageDays); err != nil {
		t.Fatalf("insert runtime operation log %q: %v", requestID, err)
	}
}

func buildLiveServerBinary(t *testing.T) string {
	t.Helper()
	binaryPath := filepath.Join(t.TempDir(), "dvadmin-server")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/server")
	build.Dir = goBackendRoot(t)
	build.Env = os.Environ()
	output, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("build server binary: %v\n%s", err, string(output))
	}
	return binaryPath
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free port: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().(*net.TCPAddr).Port
}

func waitForEndpoint(t *testing.T, client *http.Client, url string, timeout time.Duration, output *lockedBuffer) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		status, _, err := getRaw(client, url)
		if err == nil && status == http.StatusOK {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("live server did not become healthy at %s: %v\noutput:\n%s", url, err, output.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func getRaw(client *http.Client, url string) (int, []byte, error) {
	response, err := client.Get(url)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, nil, err
	}
	return response.StatusCode, body, nil
}

func assertLiveRouteTree(t *testing.T, route map[string]any) {
	t.Helper()
	if _, ok := route["path"].(string); !ok {
		t.Fatalf("route path invalid: %#v", route)
	}
	component, ok := route["component"].(string)
	if !ok || component == "" {
		t.Fatalf("route component invalid: %#v", route)
	}
	if _, ok := route["name"].(string); !ok {
		t.Fatalf("route name invalid: %#v", route)
	}
	meta, ok := route["meta"].(map[string]any)
	if !ok {
		t.Fatalf("route meta missing: %#v", route)
	}
	for _, field := range []string{"title", "icon", "hidden", "alwaysShow", "params", "keepAlive"} {
		if _, exists := meta[field]; !exists {
			t.Fatalf("route meta missing %s: %#v", field, meta)
		}
	}
	if _, ok := meta["params"].([]any); !ok {
		t.Fatalf("route meta params should be array: %#v", meta["params"])
	}
	if rawChildren, exists := route["children"]; exists {
		children, ok := rawChildren.([]any)
		if !ok || len(children) == 0 {
			t.Fatalf("route children must be non-empty when present: %#v", rawChildren)
		}
		for _, rawChild := range children {
			child, ok := rawChild.(map[string]any)
			if !ok {
				t.Fatalf("invalid child route: %#v", rawChild)
			}
			assertLiveRouteTree(t, child)
		}
	}
}

func findLiveRoute(routes []map[string]any, path string) map[string]any {
	for _, route := range routes {
		if route["path"] == path {
			return route
		}
	}
	return nil
}

func verifyProductionServeRejectsUnavailableRedis(t *testing.T, binaryPath, databaseURL string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binaryPath, "serve")
	command.Env = mergeEnvironment(map[string]string{
		"APP_ENV":              "production",
		"DEBUG":                "false",
		"HOST":                 "127.0.0.1",
		"PORT":                 strconv.Itoa(freeLocalPort(t)),
		"DATABASE_URL":         databaseURL,
		"REDIS_URL":            "redis://127.0.0.1:1/0",
		"SECRET_KEY":           integrationSecret,
		"DEFAULT_PASSWORD":     integrationDefault,
		"JWT_ALGORITHM":        "HS256",
		"JWT_ISSUER":           "dvadmin",
		"CORS_ALLOWED_ORIGINS": "https://admin.example.com",
		"ALLOWED_HOSTS":        "localhost,127.0.0.1",
		"MEDIA_ROOT":           filepath.Join(t.TempDir(), "production-media"),
		"PASSWORD_MIN_LENGTH":  "15",
		"PASSWORD_MAX_LENGTH":  "128",
	})
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("production serve did not fail fast on unavailable Redis: %v\n%s", ctx.Err(), string(output))
	}
	if err == nil {
		t.Fatalf("production serve unexpectedly started with unavailable Redis:\n%s", string(output))
	}
	if !strings.Contains(strings.ToLower(string(output)), "redis") {
		t.Fatalf("production serve failure did not mention Redis:\n%s", string(output))
	}
}

func runFullPlaywrightSmoke(t *testing.T, baseURL string, fixtures liveBrowserFixtures) {
	t.Helper()
	frontendDir := filepath.Join(repositoryRoot(t), "frontend")
	if _, err := os.Stat(filepath.Join(frontendDir, "node_modules")); err != nil {
		t.Fatalf("frontend node_modules unavailable: %v", err)
	}
	script := filepath.Join(repositoryRoot(t), "scripts", "real_backend_playwright.py")
	command := exec.CommandContext(
		context.Background(),
		"python3",
		script,
		"--backend-name", "Go",
		"--backend-url", baseURL,
		"--username", fixtures.Username,
		"--password", fixtures.Password,
		"--notice-title", fixtures.NoticeTitle,
		"--notice-content", fixtures.NoticeContent,
		"--rbac-username", fixtures.RBACUsername,
		"--rbac-password", fixtures.RBACPassword,
		"--rbac-role-id", strconv.FormatInt(int64(fixtures.RBACRoleID), 10),
		"--rbac-base-permission-ids", joinInt32List(fixtures.RBACBasePermissionIDs),
		"--rbac-granted-permission-ids", joinInt32List(fixtures.RBACGrainedPermissionID),
		"--lifecycle-role-name", fixtures.LifecycleRoleName,
		"--lifecycle-dept-name", fixtures.LifecycleDeptName,
	)
	command.Dir = repositoryRoot(t)
	command.Env = mergeEnvironment(map[string]string{
		"NO_PROXY": "localhost,127.0.0.1,::1",
		"no_proxy": "localhost,127.0.0.1,::1",
	})
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		t.Fatalf("real backend Playwright smoke failed: %v", err)
	}
}

func joinInt32List(values []int32) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.FormatInt(int64(value), 10))
	}
	return strings.Join(parts, ",")
}
