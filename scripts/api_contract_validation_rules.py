from __future__ import annotations

MAX_RUNTIME_CONTRACT_TEST_LINES = 300

REQUIRED_FILES = (
    "scripts/api_contracts.py",
    "scripts/api_capability_contracts.py",
    "scripts/api_error_codes.py",
    "scripts/api_field_contracts.py",
    "scripts/api_field_contract_validation.py",
    "scripts/api_field_source_introspection.py",
    "scripts/api_frontend_field_contracts.py",
    "scripts/api_endpoint_contracts.py",
    "scripts/api_endpoint_contract_types.py",
    "scripts/api_endpoint_dept_contracts.py",
    "scripts/api_endpoint_menu_contracts.py",
    "scripts/api_endpoint_notice_contracts.py",
    "scripts/api_endpoint_role_contracts.py",
    "scripts/api_contract_validation_rules.py",
    "backend/drf_admin/utils/runtime_api_contracts/helpers.py",
    "backend/drf_admin/utils/runtime_api_contracts/test_file_contracts.py",
    "backend/drf_admin/utils/runtime_api_contracts/test_notice_write_contracts.py",
    "backend/drf_admin/utils/runtime_api_contracts/test_read_contracts.py",
    "backend/drf_admin/utils/runtime_api_contracts/test_write_contracts.py",
    "backend/drf_admin/utils/test_response_contract.py",
    "backend/drf_admin/utils/test_api_capability_contracts.py",
    "backend/drf_admin/utils/test_api_field_contracts.py",
    "go-backend/openapi.yaml",
    "go-backend/internal/platform/http/routes.go",
    "go-backend/internal/platform/http/router.go",
    "go-backend/cmd/server/app.go",
    "go-backend/cmd/server/openapi_routes_test.go",
    "go-backend/internal/modules/oauth/handler.go",
    "go-backend/internal/modules/information/handler.go",
    "go-backend/internal/modules/files/handler.go",
    "go-backend/internal/modules/system/handler.go",
    "go-backend/internal/modules/system/notice_handler.go",
    "go-backend/internal/modules/system/log_handler.go",
    "frontend/src/utils/__tests__/api-contract.test.ts",
    "frontend/src/api/__tests__/api-frontend-field-contract-governance.spec.ts",
    "frontend/src/enums/api/code-enum.ts",
    "backend/drf_admin/apps/system/README.md",
    "docs/API_ENDPOINTS.md",
)

RUNTIME_CONTRACT_TEST_PATTERNS = (
    "backend/drf_admin/utils/test_runtime_api_contracts.py",
    "backend/drf_admin/utils/runtime_api_contracts/test_*.py",
)

REQUIRED_CONTRACT_FUNCTIONS = (
    "normalize_api_envelope",
    "assert_success_envelope",
    "assert_error_envelope",
    "assert_page_payload",
    "iter_critical_endpoint_contracts",
    "assert_endpoint_contract_catalog",
)

REQUIRED_DOC_SNIPPETS = (
    "共享 API 契约验证",
    "关键端点契约目录",
    "共享错误码契约目录",
    "scripts/validate_api_contracts.py",
    "scripts/api_capability_contracts.py",
    "scripts/api_endpoint_contracts.py",
    "scripts/api_field_contracts.py",
    "scripts/api_field_contract_validation.py",
    "scripts/api_frontend_field_contracts.py",
    "scripts/api_error_codes.py",
    "读端点字段契约覆盖关系",
    "converge",
    "Django 响应中间件统一输出",
    "Go `Envelope` 统一输出",
)

REQUIRED_TEST_SNIPPETS = {
    "backend/drf_admin/utils/test_response_contract.py": (
        "assert_success_envelope",
        "assert_error_envelope",
        "assert_api_error_code_catalog",
        "assert_endpoint_contract_catalog",
    ),
    "backend/drf_admin/utils/test_api_field_contracts.py": (
        "iter_api_field_contracts",
        "iter_endpoint_field_contracts",
        "iter_api_field_converge_items",
        "iter_field_contract_exempt_endpoints",
        "assert_api_field_contract_catalog",
        "django_output_keys",
        "未登记字段",
    ),
    "backend/drf_admin/utils/test_api_capability_contracts.py": (
        "iter_api_capability_contracts",
        "assert_api_capability_contract_catalog",
        "system_logs_page",
        "双实现",
    ),
    "backend/drf_admin/utils/runtime_api_contracts/helpers.py": (
        "iter_critical_endpoint_contracts",
        "assert_success_envelope",
        "NOTICE_WRITE_SAMPLE_KEYS",
    ),
    "backend/drf_admin/utils/runtime_api_contracts/test_write_contracts.py": (
        "test_django_user_write_runtime_samples_match_endpoint_catalog",
        "users_create",
        "users_update",
        "users_delete",
        "users_delete_retry",
        "roles_delete_retry",
        "depts_create",
        "menus_create",
    ),
    "backend/drf_admin/utils/runtime_api_contracts/test_file_contracts.py": (
        "test_django_file_runtime_sample_matches_endpoint_catalog",
        "files_upload",
        "files_delete",
    ),
    "backend/drf_admin/utils/runtime_api_contracts/test_notice_write_contracts.py": (
        "test_django_notice_write_runtime_samples_match_endpoint_catalog",
        "notices_create",
        "notices_publish",
        "notices_revoke",
        "notices_delete_retry",
    ),
    "go-backend/cmd/server/openapi_routes_test.go": (
        "TestOpenAPIAndRouteRegistryMatchCriticalEndpoints",
        "chi.Walk",
        "RouteRegistry",
        "openapi.yaml",
        "x-contract-key",
        "loadCriticalEndpoints",
        "loadExpectedGoRuntimeRoutes",
        "api_endpoint_contracts.py",
        "api_runtime_route_contracts",
        "54",
    ),
    "go-backend/internal/platform/http/routes.go": (
        "type RouteRegistry struct",
        "func (r *RouteRegistry) Handle(",
        "重复注册业务路由",
        "RouteMeta",
    ),
    "go-backend/internal/modules/oauth/handler.go": (
        "RegisterRoutes(routes *httpapi.RouteRegistry)",
        '"auth_login"',
        '"auth_refresh"',
        '"auth_info"',
    ),
    "go-backend/internal/modules/system/handler.go": (
        "RegisterRoutes(routes *httpapi.RouteRegistry)",
        '"users_page"',
        '"roles_menu_assign"',
        '"depts_create"',
        '"menus_create"',
    ),
    "go-backend/internal/modules/system/log_handler.go": (
        '"logs_page"',
        '"system:logs:query"',
        "RouteRegistry",
    ),
    "go-backend/internal/modules/system/notice_handler.go": (
        '"notices_create"',
        '"notices_publish"',
        '"notices_revoke"',
        '"notices_delete_retry"',
        "RouteRegistry",
    ),
    "frontend/src/utils/__tests__/api-contract.test.ts": (
        "Django",
        "Go",
        "ApiCodeEnum.ACCESS_TOKEN_INVALID",
        "ApiCodeEnum.REFRESH_TOKEN_INVALID",
        "normalizeApiErrorEnvelope",
        "list",
        "total",
    ),
    "frontend/src/api/__tests__/api-frontend-field-contract-governance.spec.ts": (
        "api_frontend_field_contracts.py",
        "iter_api_frontend_field_contracts",
        "required_fields",
    ),
}

REQUIRED_FILE_ROUTE_SNIPPETS = {
    "docs/API_ENDPOINTS.md": (
        "POST   /api/v1/files/",
        "DELETE /api/v1/files/?filePath=files/{user_id}/{filename}",
        "上传响应 `data.path`",
    ),
}

FORBIDDEN_FILE_ROUTE_SNIPPETS = {
    "docs/API_ENDPOINTS.md": ("/api/v1/files/upload/",),
    "backend/drf_admin/apps/system/README.md": (
        "logs.py       # 操作日志",
        "| `/api/v1/system/logs/` | GET | 日志列表 |",
    ),
}
