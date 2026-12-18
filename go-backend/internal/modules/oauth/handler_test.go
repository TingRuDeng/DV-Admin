package oauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

type testHTTPApp struct {
	server  *httptest.Server
	repo    *fakeRepository
	store   *fakeStateStore
	limiter *fakeLimiter
	service *Service
}

func newTestHTTPApp(t *testing.T) *testHTTPApp {
	t.Helper()
	repo := newFakeRepository()
	user := activeUser(t, 1, "admin")
	user.DeptID = int32Ptr(1)
	repo.addUser(user)
	repo.deptNames[1] = "总部"
	repo.rolesByUser[1] = []Role{{ID: 1, Name: "管理员", Code: stringPtr("ADMIN"), Status: 1, Sort: 1}}
	systemPath := "/system"
	layout := "Layout"
	systemName := "System"
	repo.menusByUser[1] = []PermissionRecord{
		{
			ID: 1, Name: "系统管理", Type: "CATALOG", RouteName: &systemName,
			RoutePath: &systemPath, Component: &layout, Sort: 1, Visible: 1,
			AlwaysShow: boolPtr(true), Params: []byte(`[]`),
		},
		{
			ID: 2, Name: "用户管理", Type: "MENU", RouteName: stringPtr("User"),
			RoutePath: stringPtr("user"), Component: stringPtr("system/user/index"),
			Sort: 1, Visible: 1, KeepAlive: boolPtr(true), ParentID: int32Ptr(1),
			Params: []byte(`[]`),
		},
	}
	store := newFakeStateStore()
	limiter := newFakeLimiter()
	service, _ := newTestService(repo, store, limiter)
	router := httpapi.NewRouter(httpapi.RouterDeps{})
	NewHandler(service).RegisterRoutes(httpapi.NewRouteRegistry(router))
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return &testHTTPApp{server: server, repo: repo, store: store, limiter: limiter, service: service}
}

func boolPtr(value bool) *bool { return &value }

func doJSONRequest(t *testing.T, method, url, accessToken string, payload any) (*http.Response, map[string]any) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request payload: %v", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, url, body)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("HTTP request error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	decoded := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("unmarshal response %q: %v", string(raw), err)
		}
	}
	return response, decoded
}

func requireEnvelope(t *testing.T, response *http.Response, body map[string]any, status, code int) {
	t.Helper()
	if response.StatusCode != status {
		t.Fatalf("status = %d, want %d; body = %#v", response.StatusCode, status, body)
	}
	if body["code"] != float64(code) {
		t.Fatalf("code = %#v, want %d; body = %#v", body["code"], code, body)
	}
}

func TestHTTPAuthLifecycleAndRevocation(t *testing.T) {
	app := newTestHTTPApp(t)
	loginResponse, loginBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin", "password": "123456", "captchaKey": "", "captchaCode": "", "rememberMe": true,
	})
	requireEnvelope(t, loginResponse, loginBody, http.StatusOK, httpapi.CodeSuccess)
	loginData := loginBody["data"].(map[string]any)
	if loginData["tokenType"] != "bearer" || len(loginData) != 5 {
		t.Fatalf("unexpected login data: %#v", loginData)
	}
	accessToken := loginData["accessToken"].(string)
	refreshToken := loginData["refreshToken"].(string)
	if accessToken == "" || refreshToken == "" {
		t.Fatal("login must return both tokens")
	}

	infoResponse, infoBody := doJSONRequest(t, http.MethodGet, app.server.URL+"/api/v1/oauth/info/", accessToken, nil)
	requireEnvelope(t, infoResponse, infoBody, http.StatusOK, httpapi.CodeSuccess)
	infoData := infoBody["data"].(map[string]any)
	if infoData["username"] != "admin" || infoData["deptName"] != "总部" ||
		infoData["avatar"] != "/media/avatar/default.png" {
		t.Fatalf("unexpected info data: %#v", infoData)
	}
	roles := infoData["roles"].([]any)
	if len(roles) != 2 || roles[0] != "ADMIN" || roles[1] != "ROOT" {
		t.Fatalf("unexpected roles: %#v", roles)
	}
	if perms := infoData["perms"].([]any); len(perms) != 0 {
		t.Fatalf("superuser perms should be []: %#v", perms)
	}
	if _, exists := infoData["createdAt"]; !exists {
		t.Fatal("info missing createdAt")
	}
	if _, exists := infoData["updatedAt"]; !exists {
		t.Fatal("info missing updatedAt")
	}
	if _, exists := infoData["isActive"]; !exists {
		t.Fatal("info missing isActive")
	}

	routesResponse, routesBody := doJSONRequest(t, http.MethodGet, app.server.URL+"/api/v1/oauth/menus/routes/", accessToken, nil)
	requireEnvelope(t, routesResponse, routesBody, http.StatusOK, httpapi.CodeSuccess)
	routes := routesBody["data"].([]any)
	if len(routes) != 1 {
		t.Fatalf("routes = %#v", routes)
	}
	root := routes[0].(map[string]any)
	if root["path"] != "/system" || root["component"] != "Layout" {
		t.Fatalf("unexpected root route: %#v", root)
	}
	children := root["children"].([]any)
	child := children[0].(map[string]any)
	if child["component"] != "system/user/index" || child["name"] != "User" {
		t.Fatalf("unexpected child route: %#v", child)
	}
	if _, exists := child["children"]; exists {
		t.Fatal("leaf route should omit children")
	}

	refreshResponse, refreshBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/refresh-token/", "", map[string]any{
		"refreshToken": refreshToken,
	})
	requireEnvelope(t, refreshResponse, refreshBody, http.StatusOK, httpapi.CodeSuccess)
	rotated := refreshBody["data"].(map[string]any)
	newAccess := rotated["accessToken"].(string)
	newRefresh := rotated["refreshToken"].(string)
	if newRefresh == refreshToken || newAccess == accessToken {
		t.Fatal("refresh must rotate tokens")
	}

	replayResponse, replayBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/refresh-token/", "", map[string]any{
		"refreshToken": refreshToken,
	})
	requireEnvelope(t, replayResponse, replayBody, http.StatusUnauthorized, httpapi.CodeRefreshInvalid)

	logoutResponse, logoutBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/logout/", newAccess, map[string]any{
		"refreshToken": newRefresh,
	})
	requireEnvelope(t, logoutResponse, logoutBody, http.StatusOK, httpapi.CodeSuccess)
	if logoutBody["message"] != "登出成功" || logoutBody["data"] != nil {
		t.Fatalf("unexpected logout body: %#v", logoutBody)
	}

	afterLogoutInfo, afterLogoutInfoBody := doJSONRequest(t, http.MethodGet, app.server.URL+"/api/v1/oauth/info/", newAccess, nil)
	requireEnvelope(t, afterLogoutInfo, afterLogoutInfoBody, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid)
	if afterLogoutInfoBody["data"] != nil {
		t.Fatal("error envelope data must be null")
	}
	afterLogoutRefresh, afterLogoutRefreshBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/refresh-token/", "", map[string]any{
		"refreshToken": newRefresh,
	})
	requireEnvelope(t, afterLogoutRefresh, afterLogoutRefreshBody, http.StatusUnauthorized, httpapi.CodeRefreshInvalid)

	noRedirectClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	noSlashResponse, err := noRedirectClient.Post(app.server.URL+"/api/v1/oauth/login", "application/json", bytes.NewReader([]byte(`{"username":"admin","password":"123456"}`)))
	if err != nil {
		t.Fatalf("no slash request error = %v", err)
	}
	_ = noSlashResponse.Body.Close()
	if noSlashResponse.StatusCode == http.StatusTemporaryRedirect || noSlashResponse.StatusCode == http.StatusPermanentRedirect {
		t.Fatalf("trailing slash must not redirect: %d", noSlashResponse.StatusCode)
	}
	if noSlashResponse.StatusCode != http.StatusNotFound {
		t.Fatalf("no slash status = %d", noSlashResponse.StatusCode)
	}
}

func TestHTTPLoginFailureRetryAfterAndValidation(t *testing.T) {
	app := newTestHTTPApp(t)
	response, body := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin", "password": "wrong",
	})
	requireEnvelope(t, response, body, http.StatusUnauthorized, httpapi.CodeError)
	if body["data"] != nil || body["code"] == float64(httpapi.CodeAccessTokenInvalid) {
		t.Fatalf("unexpected login failure body: %#v", body)
	}

	app.limiter.retryByAction["check"] = 9
	limitedResponse, limitedBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin", "password": "123456",
	})
	requireEnvelope(t, limitedResponse, limitedBody, http.StatusTooManyRequests, httpapi.CodeRateLimit)
	if limitedResponse.Header.Get("Retry-After") != "9" {
		t.Fatalf("Retry-After = %q", limitedResponse.Header.Get("Retry-After"))
	}

	missingResponse, missingBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin",
	})
	requireEnvelope(t, missingResponse, missingBody, http.StatusUnprocessableEntity, 422)
	if missingResponse.StatusCode == http.StatusOK {
		t.Fatal("missing password must not succeed")
	}
}

func TestHTTPAuthDependencyFailuresReturn503(t *testing.T) {
	app := newTestHTTPApp(t)
	response, body := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin", "password": "123456",
	})
	requireEnvelope(t, response, body, http.StatusOK, httpapi.CodeSuccess)
	accessToken := body["data"].(map[string]any)["accessToken"].(string)
	refreshToken := body["data"].(map[string]any)["refreshToken"].(string)

	app.store.err = errors.New("redis down")
	protectedResponse, protectedBody := doJSONRequest(t, http.MethodGet, app.server.URL+"/api/v1/oauth/info/", accessToken, nil)
	requireEnvelope(t, protectedResponse, protectedBody, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable)
	if protectedResponse.StatusCode == http.StatusUnauthorized ||
		protectedBody["code"] == float64(httpapi.CodeAccessTokenInvalid) {
		t.Fatal("storage failure must not masquerade as invalid token")
	}
	refreshResponse, refreshBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/refresh-token/", "", map[string]any{
		"refreshToken": refreshToken,
	})
	requireEnvelope(t, refreshResponse, refreshBody, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable)
	app.store.err = nil

	app.limiter.err = errors.New("redis down")
	loginResponse, loginBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin", "password": "123456",
	})
	requireEnvelope(t, loginResponse, loginBody, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable)
}

func TestHTTPLogoutWithoutBodyAndAuthRequired(t *testing.T) {
	app := newTestHTTPApp(t)
	loginResponse, loginBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/login/", "", map[string]any{
		"username": "admin", "password": "123456",
	})
	requireEnvelope(t, loginResponse, loginBody, http.StatusOK, httpapi.CodeSuccess)
	accessToken := loginBody["data"].(map[string]any)["accessToken"].(string)
	logoutResponse, logoutBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/logout/", accessToken, nil)
	requireEnvelope(t, logoutResponse, logoutBody, http.StatusOK, httpapi.CodeSuccess)

	unauthorizedResponse, unauthorizedBody := doJSONRequest(t, http.MethodPost, app.server.URL+"/api/v1/oauth/logout/", "", nil)
	requireEnvelope(t, unauthorizedResponse, unauthorizedBody, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid)
}
