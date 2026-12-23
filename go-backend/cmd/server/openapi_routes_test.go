package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/files"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/information"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"
)

type criticalEndpoint struct {
	Key          string   `json:"key"`
	Method       string   `json:"method"`
	Path         string   `json:"path"`
	AuthRequired bool     `json:"auth_required"`
	Permissions  []string `json:"permissions"`
}

type capabilityEndpoint struct {
	Key    string `json:"key"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Owner  string `json:"owner_backend"`
}

type openAPIOperation struct {
	OperationID     string                 `yaml:"operationId"`
	Security        []map[string][]string  `yaml:"security"`
	PermissionCode  *string                `yaml:"x-permission-code"`
	ContractKey     *string                `yaml:"x-contract-key"`
	Responses       map[string]any         `yaml:"responses"`
	Parameters      []map[string]any       `yaml:"parameters"`
	RequestBody     map[string]any         `yaml:"requestBody"`
	ExtraProperties map[string]interface{} `yaml:",inline"`
}

type openAPIDocument struct {
	OpenAPI    string `yaml:"openapi"`
	Info       map[string]any
	Components struct {
		SecuritySchemes map[string]struct {
			Type         string `yaml:"type"`
			Scheme       string `yaml:"scheme"`
			BearerFormat string `yaml:"bearerFormat"`
		} `yaml:"securitySchemes"`
		Schemas map[string]struct {
			Required   []string       `yaml:"required"`
			Properties map[string]any `yaml:"properties"`
		} `yaml:"schemas"`
	} `yaml:"components"`
	Paths map[string]map[string]openAPIOperation `yaml:"paths"`
}

var openAPIMethods = map[string]struct{}{
	"get": {}, "post": {}, "put": {}, "patch": {}, "delete": {},
}

func TestOpenAPIAndRouteRegistryMatchCriticalEndpoints(t *testing.T) {
	root := repositoryRootForTest(t)
	app := buildContractTestApp(t)

	actualRoutes := walkBusinessRoutes(t, app.Router)
	registryRoutes := registryRouteKeys(app.Routes.Routes())
	if !equalRouteSets(actualRoutes, registryRoutes) {
		t.Fatalf("chi.Walk 路由与 RouteRegistry 不一致:\nchi-only=%v\nregistry-only=%v",
			diffRouteSets(actualRoutes, registryRoutes), diffRouteSets(registryRoutes, actualRoutes))
	}

	openapiPath := filepath.Join(root, "go-backend", "openapi.yaml")
	raw, err := os.ReadFile(openapiPath)
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc openAPIDocument
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	validateOpenAPIMetadata(t, doc)

	openAPIRoutes, openAPIOps := collectOpenAPIOperations(t, doc)
	if !equalRouteSets(actualRoutes, openAPIRoutes) {
		t.Fatalf("chi.Walk 路由与 openapi.yaml 不一致:\nchi-only=%v\nopenapi-only=%v",
			diffRouteSets(actualRoutes, openAPIRoutes), diffRouteSets(openAPIRoutes, actualRoutes))
	}
	validateRegistryAgainstOpenAPI(t, app.Routes.Routes(), openAPIOps)

	criticals := loadCriticalEndpoints(t, root)
	if len(criticals) != 54 {
		t.Fatalf("关键端点数量 = %d, want 54", len(criticals))
	}
	capabilities := loadCapabilityEndpoints(t, root)
	validateCriticalContractsBidirectional(t, criticals, doc, openAPIOps, capabilities)
	validateCapabilityContracts(t, capabilities, openAPIOps)

	expectedRuntime := loadExpectedGoRuntimeRoutes(t, root)
	actualNormalized := make(map[string]struct{}, len(actualRoutes))
	for route := range actualRoutes {
		method, path, _ := strings.Cut(route, " ")
		actualNormalized[method+" "+normalizeRoutePath(path)] = struct{}{}
	}
	if !equalStringSets(actualNormalized, expectedRuntime) {
		t.Fatalf("Go 实际路由与 api_runtime_route_contracts 不一致:\nactual-only=%v\nexpected-only=%v",
			diffStringSets(actualNormalized, expectedRuntime), diffStringSets(expectedRuntime, actualNormalized))
	}
}

func TestRouteRegistryRejectsDuplicateAndInconsistentRegistration(t *testing.T) {
	router := chi.NewRouter()
	registry := httpapi.NewRouteRegistry(router)
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	registry.Get("/api/v1/demo", "demo", "", true, "", handler)
	assertPanics(t, "duplicate route", func() {
		registry.Post("/api/v1/demo", "demoPost", "", true, "", handler)
		registry.Get("/api/v1/demo", "demo", "", true, "", handler)
	})
	assertPanics(t, "permission without auth", func() {
		registry.Get("/api/v1/demo-perm", "demoPerm", "", false, "system:users:query", handler)
	})
	assertPanics(t, "missing operation id", func() {
		registry.Get("/api/v1/demo-op", "", "", true, "", handler)
	})
}

func buildContractTestApp(t *testing.T) *AppRouter {
	t.Helper()
	authenticator := oauth.NewAuthenticator(nil)
	return NewAppRouter(AppRouterDependencies{
		AllowedHosts: []string{"localhost"},
		MediaRoot:    t.TempDir(),
		OAuth:        oauth.NewHandler(nil, authenticator),
		System:       system.NewHandler(nil, authenticator),
		Information:  information.NewHandler(nil, authenticator),
		Files:        files.NewHandler(nil, authenticator),
	})
}

func walkBusinessRoutes(t *testing.T, router *chi.Mux) map[string]struct{} {
	t.Helper()
	routes := make(map[string]struct{})
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodHead || method == http.MethodOptions {
			return nil
		}
		if !strings.HasPrefix(route, "/api/v1/") {
			return nil
		}
		key := method + " " + route
		if _, exists := routes[key]; exists {
			t.Fatalf("真实路由重复出现: %s", key)
		}
		routes[key] = struct{}{}
		return nil
	})
	if err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}
	return routes
}

func registryRouteKeys(metas []httpapi.RouteMeta) map[string]struct{} {
	routes := make(map[string]struct{}, len(metas))
	for _, meta := range metas {
		routes[meta.Method+" "+meta.Path] = struct{}{}
	}
	return routes
}

func collectOpenAPIOperations(t *testing.T, doc openAPIDocument) (map[string]struct{}, map[string]openAPIOperation) {
	t.Helper()
	routes := make(map[string]struct{})
	operations := make(map[string]openAPIOperation)
	for path, pathItem := range doc.Paths {
		if !strings.HasPrefix(path, "/api/v1/") {
			t.Fatalf("openapi.yaml 包含非业务路径: %s", path)
		}
		for rawMethod, operation := range pathItem {
			method := strings.ToUpper(rawMethod)
			if _, ok := openAPIMethods[rawMethod]; !ok {
				t.Fatalf("openapi.yaml 路径 %s 包含非法方法键 %s", path, rawMethod)
			}
			key := method + " " + path
			if _, exists := routes[key]; exists {
				t.Fatalf("openapi.yaml 重复定义操作: %s", key)
			}
			routes[key] = struct{}{}
			operations[key] = operation
		}
	}
	return routes, operations
}

func validateOpenAPIMetadata(t *testing.T, doc openAPIDocument) {
	t.Helper()
	if doc.OpenAPI != "3.0.3" {
		t.Fatalf("openapi 版本 = %q, want 3.0.3", doc.OpenAPI)
	}
	if doc.Info["title"] == "" || doc.Info["version"] == "" {
		t.Fatal("openapi info 缺少 title/version")
	}
	bearer, ok := doc.Components.SecuritySchemes["BearerAuth"]
	if !ok || bearer.Type != "http" || bearer.Scheme != "bearer" {
		t.Fatalf("components.securitySchemes.BearerAuth 无效: %#v", doc.Components.SecuritySchemes)
	}
	envelope, ok := doc.Components.Schemas["Envelope"]
	if !ok {
		t.Fatal("components.schemas.Envelope 缺失")
	}
	for _, field := range []string{"code", "message", "data"} {
		if _, exists := envelope.Properties[field]; !exists {
			t.Fatalf("Envelope 缺少字段 %s", field)
		}
	}
	pageResult, ok := doc.Components.Schemas["PageResult"]
	if !ok {
		t.Fatal("components.schemas.PageResult 缺失")
	}
	for _, field := range []string{"list", "total"} {
		if _, exists := pageResult.Properties[field]; !exists {
			t.Fatalf("PageResult 缺少字段 %s", field)
		}
	}
}

func validateRegistryAgainstOpenAPI(
	t *testing.T,
	metas []httpapi.RouteMeta,
	operations map[string]openAPIOperation,
) {
	t.Helper()
	metaByRoute := make(map[string]httpapi.RouteMeta, len(metas))
	for _, meta := range metas {
		metaByRoute[meta.Method+" "+meta.Path] = meta
		if _, exists := operations[meta.Method+" "+meta.Path]; !exists {
			t.Fatalf("openapi.yaml 缺少已注册路由 %s %s", meta.Method, meta.Path)
		}
	}
	operationIDs := make(map[string]string)
	for key, operation := range operations {
		meta, exists := metaByRoute[key]
		if !exists {
			t.Fatalf("RouteRegistry 缺少 openapi 路由 %s", key)
		}
		if operation.OperationID == "" || operation.OperationID != meta.OperationID {
			t.Fatalf("%s operationId=%q, registry=%q", key, operation.OperationID, meta.OperationID)
		}
		if previous, duplicate := operationIDs[operation.OperationID]; duplicate {
			t.Fatalf("operationId %q 重复用于 %s 与 %s", operation.OperationID, previous, key)
		}
		operationIDs[operation.OperationID] = key
		if operation.PermissionCode == nil {
			t.Fatalf("%s 缺少 x-permission-code", key)
		}
		if *operation.PermissionCode != meta.Permission {
			t.Fatalf("%s x-permission-code=%q, registry=%q", key, *operation.PermissionCode, meta.Permission)
		}
		if operation.ContractKey == nil {
			t.Fatalf("%s 缺少 x-contract-key", key)
		}
		if *operation.ContractKey != meta.ContractKey {
			t.Fatalf("%s x-contract-key=%q, registry=%q", key, *operation.ContractKey, meta.ContractKey)
		}
		if !securityMatches(operation.Security, meta.AuthRequired) {
			t.Fatalf("%s security=%v, authRequired=%v", key, operation.Security, meta.AuthRequired)
		}
		_, hasOK := operation.Responses["200"]
		_, hasAccepted := operation.Responses["202"]
		if !hasOK && !hasAccepted {
			t.Fatalf("%s 缺少 200/202 成功响应定义", key)
		}
	}
}

func validateCriticalContractsBidirectional(
	t *testing.T,
	criticals []criticalEndpoint,
	doc openAPIDocument,
	operations map[string]openAPIOperation,
	capabilities []capabilityEndpoint,
) {
	t.Helper()
	criticalKeys := make(map[string]struct{}, len(criticals))
	capabilityKeys := make(map[string]struct{}, len(capabilities))
	for _, capability := range capabilities {
		capabilityKeys[capability.Key] = struct{}{}
	}
	for _, contract := range criticals {
		criticalKeys[contract.Key] = struct{}{}
		pathItem, pathExists := doc.Paths[contract.Path]
		if !pathExists {
			t.Fatalf("openapi.yaml 缺少关键端点路径 %s (%s)", contract.Path, contract.Key)
		}
		operation, operationExists := pathItem[strings.ToLower(contract.Method)]
		if !operationExists {
			t.Fatalf("openapi.yaml 缺少关键端点 %s %s (%s)", contract.Method, contract.Path, contract.Key)
		}
		if operation.OperationID == "" {
			t.Fatalf("%s 缺少 operationId", contract.Key)
		}
		if operation.ContractKey == nil || *operation.ContractKey != contract.Key {
			t.Fatalf("%s x-contract-key=%v 与契约 key 不一致", contract.Key, operation.ContractKey)
		}
		if !securityMatches(operation.Security, contract.AuthRequired) {
			t.Fatalf("%s security=%v, auth_required=%v", contract.Key, operation.Security, contract.AuthRequired)
		}
		expectedPermission := ""
		if len(contract.Permissions) > 0 {
			expectedPermission = contract.Permissions[0]
		}
		if operation.PermissionCode == nil || *operation.PermissionCode != expectedPermission {
			t.Fatalf("%s x-permission-code=%v, want %q", contract.Key, operation.PermissionCode, expectedPermission)
		}
		routeKey := contract.Method + " " + contract.Path
		if _, exists := operations[routeKey]; !exists {
			t.Fatalf("operation 索引缺少关键端点 %s", routeKey)
		}
	}
	for key, operation := range operations {
		if operation.ContractKey == nil || *operation.ContractKey == "" {
			continue
		}
		if _, exists := criticalKeys[*operation.ContractKey]; !exists {
			if _, capabilityExists := capabilityKeys[*operation.ContractKey]; !capabilityExists {
				t.Fatalf(
					"%s 引用了不存在于 scripts/api_endpoint_contracts.py 或 scripts/api_capability_contracts.py 的契约 key %q",
					key,
					*operation.ContractKey,
				)
			}
		}
	}
}

func validateCapabilityContracts(
	t *testing.T,
	capabilities []capabilityEndpoint,
	operations map[string]openAPIOperation,
) {
	t.Helper()
	for _, contract := range capabilities {
		if contract.Owner != "Go" {
			t.Fatalf("%s owner_backend=%q, want Go", contract.Key, contract.Owner)
		}
		key := contract.Method + " " + contract.Path
		operation, exists := operations[key]
		if !exists {
			t.Fatalf("openapi.yaml 缺少 Go 能力端点 %s (%s)", key, contract.Key)
		}
		if operation.ContractKey == nil || *operation.ContractKey != contract.Key {
			t.Fatalf("%s x-contract-key=%v, want %q", key, operation.ContractKey, contract.Key)
		}
		if operation.OperationID == "" {
			t.Fatalf("%s 缺少 operationId", key)
		}
	}
	operation, exists := operations["GET /api/v1/system/notices/stream"]
	if !exists {
		t.Fatal("openapi.yaml 缺少通知 SSE 路由")
	}
	if operation.OperationID != "streamNoticeEvents" {
		t.Fatalf("notices_stream operationId=%q, want streamNoticeEvents", operation.OperationID)
	}
	if operation.PermissionCode == nil || *operation.PermissionCode != "" {
		t.Fatalf("notices_stream x-permission-code=%v, want empty", operation.PermissionCode)
	}
	if !securityMatches(operation.Security, true) {
		t.Fatalf("notices_stream security=%v, want BearerAuth", operation.Security)
	}
	response, ok := operation.Responses["200"].(map[string]any)
	if !ok {
		t.Fatalf("notices_stream 缺少 200 响应定义: %#v", operation.Responses["200"])
	}
	content, ok := response["content"].(map[string]any)
	if !ok {
		t.Fatalf("notices_stream 200 响应缺少 content: %#v", response)
	}
	if _, exists := content["text/event-stream"]; !exists {
		t.Fatalf("notices_stream 200 响应缺少 text/event-stream: %#v", content)
	}
}

func securityMatches(security []map[string][]string, authRequired bool) bool {
	if !authRequired {
		return len(security) == 0
	}
	if len(security) != 1 {
		return false
	}
	_, exists := security[0]["BearerAuth"]
	return exists
}

func loadCriticalEndpoints(t *testing.T, root string) []criticalEndpoint {
	t.Helper()
	const script = `import json, sys
sys.path.insert(0, '.')
from scripts.api_contracts import assert_endpoint_contract_catalog, iter_critical_endpoint_contracts
assert_endpoint_contract_catalog()
print(json.dumps([
    {"key": c.key, "method": c.method, "path": c.path,
     "auth_required": c.auth_required, "permissions": list(c.permissions)}
    for c in iter_critical_endpoint_contracts()
]))`
	var endpoints []criticalEndpoint
	if err := json.Unmarshal(runPythonJSON(t, root, script), &endpoints); err != nil {
		t.Fatalf("decode critical endpoints: %v", err)
	}
	return endpoints
}

func loadCapabilityEndpoints(t *testing.T, root string) []capabilityEndpoint {
	t.Helper()
	const script = `import json, sys
sys.path.insert(0, '.')
from scripts.api_capability_contracts import assert_api_capability_contract_catalog, iter_api_capability_contracts
assert_api_capability_contract_catalog()
print(json.dumps([
    {"key": c.key, "method": c.method, "path": c.path, "owner_backend": c.owner_backend}
    for c in iter_api_capability_contracts()
]))`
	var endpoints []capabilityEndpoint
	if err := json.Unmarshal(runPythonJSON(t, root, script), &endpoints); err != nil {
		t.Fatalf("decode capability endpoints: %v", err)
	}
	return endpoints
}

func loadExpectedGoRuntimeRoutes(t *testing.T, root string) map[string]struct{} {
	t.Helper()
	const script = `import json, sys
sys.path.insert(0, '.')
from scripts.api_runtime_route_contracts import assert_runtime_route_registry, expected_routes
assert_runtime_route_registry()
print(json.dumps([list(route) for route in sorted(expected_routes('go'))]))`
	var rows [][]string
	if err := json.Unmarshal(runPythonJSON(t, root, script), &rows); err != nil {
		t.Fatalf("decode runtime routes: %v", err)
	}
	expected := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if len(row) != 2 {
			t.Fatalf("unexpected runtime route row: %#v", row)
		}
		expected[row[0]+" "+normalizeRoutePath(row[1])] = struct{}{}
	}
	return expected
}

func runPythonJSON(t *testing.T, root, script string) []byte {
	t.Helper()
	command := exec.Command("python3", "-c", script)
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("python contract query failed: %v\n%s", err, string(output))
	}
	return output
}

func repositoryRootForTest(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}

var routePlaceholderPattern = regexp.MustCompile(`\{[^}]*\}`)

func normalizeRoutePath(path string) string {
	path = routePlaceholderPattern.ReplaceAllString(path, "{}")
	segments := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	if len(segments) == 0 {
		return "/"
	}
	return "/" + strings.Join(segments, "/")
}

func equalRouteSets(a, b map[string]struct{}) bool {
	return equalStringSets(a, b)
}

func equalStringSets(a, b map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if _, exists := b[key]; !exists {
			return false
		}
	}
	return true
}

func diffRouteSets(a, b map[string]struct{}) []string {
	return diffStringSets(a, b)
}

func diffStringSets(a, b map[string]struct{}) []string {
	result := make([]string, 0)
	for key := range a {
		if _, exists := b[key]; !exists {
			result = append(result, key)
		}
	}
	sort.Strings(result)
	return result
}

func assertPanics(t *testing.T, label string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s expected panic", label)
		}
	}()
	fn()
}
