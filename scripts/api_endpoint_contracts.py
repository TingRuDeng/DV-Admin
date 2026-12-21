from __future__ import annotations

from scripts.api_endpoint_contract_types import (
    BATCH_DELETE_RESPONSE_FIELDS,
    ContractEvidence,
    EndpointContract,
)
from scripts.api_endpoint_dept_contracts import DEPT_ENDPOINT_CONTRACTS
from scripts.api_endpoint_information_contracts import INFORMATION_ENDPOINT_CONTRACTS
from scripts.api_endpoint_menu_contracts import MENU_ENDPOINT_CONTRACTS
from scripts.api_endpoint_notice_contracts import NOTICE_ENDPOINT_CONTRACTS
from scripts.api_endpoint_role_contracts import ROLE_ENDPOINT_CONTRACTS


HTTP_METHODS = {"GET", "POST", "PUT", "PATCH", "DELETE"}
REQUIRED_ENDPOINT_KEYS = {
    "auth_login",
    "auth_refresh",
    "auth_oidc_authorize",
    "auth_oidc_end_session",
    "auth_oidc_login",
    "auth_info",
    "auth_routes",
    "information_profile",
    "information_profile_update",
    "information_password",
    "information_password_policy",
    "information_avatar",
    "users_page",
    "users_options",
    "users_form",
    "users_create",
    "users_update",
    "users_password_reset",
    "users_delete",
    "users_delete_retry",
    "users_template",
    "users_import",
    "users_export",
    "roles_page",
    "roles_create",
    "roles_update",
    "roles_form",
    "roles_delete",
    "roles_delete_retry",
    "roles_menu_ids",
    "roles_menu_assign",
    "depts_tree",
    "depts_create",
    "depts_update",
    "depts_delete",
    "menus_tree",
    "menus_create",
    "menus_update",
    "menus_delete",
    "notices_page",
    "notices_create",
    "notices_update",
    "notices_delete",
    "notices_delete_retry",
    "notices_publish",
    "notices_revoke",
    "notices_form",
    "notices_detail",
    "notices_read_all",
    "notices_my_page",
    "logs_page",
    "logs_detail",
    "files_upload",
    "files_delete",
}


CRITICAL_ENDPOINT_CONTRACTS: tuple[EndpointContract, ...] = (
    EndpointContract(
        key="auth_login",
        method="POST",
        path="/api/v1/oauth/login/",
        auth_required=False,
        request_fields=("username", "password"),
        response_fields=("accessToken", "refreshToken", "tokenType", "expiresIn", "refreshExpiresIn"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/login/", "auth_login")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/login/:", 'x-contract-key: "auth_login"')),
            ContractEvidence("backend/drf_admin/apps/oauth/urls.py", ("login/",)),
            ContractEvidence("frontend/src/api/auth-api.ts", ("/api/oauth", "/login/")),
        ),
    ),
    EndpointContract(
        key="auth_refresh",
        method="POST",
        path="/api/v1/oauth/refresh-token/",
        auth_required=False,
        request_fields=("refreshToken",),
        response_fields=("accessToken", "refreshToken", "tokenType", "expiresIn", "refreshExpiresIn"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/refresh-token/", "auth_refresh")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/refresh-token/:", 'x-contract-key: "auth_refresh"')),
            ContractEvidence(
                "backend/drf_admin/apps/oauth/urls.py",
                ("refresh-token/", "RefreshTokenAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/oauth/views/oauth.py",
                ("class RefreshTokenAPIView", "authentication_classes = []", "build_token_payload"),
            ),
            ContractEvidence(
                "frontend/src/api/auth-api.ts",
                ("refreshToken(refreshToken: string)", "/refresh-token/", 'Authorization: "no-auth"'),
            ),
        ),
    ),
    EndpointContract(
        key="auth_oidc_authorize",
        method="POST",
        path="/api/v1/oauth/oidc/authorize/",
        auth_required=False,
        response_fields=("authorizationUrl", "state", "flowSecret"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/oidc/authorize/", "auth_oidc_authorize")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/oidc/authorize/:", 'x-contract-key: "auth_oidc_authorize"')),
            ContractEvidence("backend/drf_admin/apps/oauth/urls.py", ("oidc/authorize/",)),
            ContractEvidence("frontend/src/api/auth-api.ts", ("oidcAuthorize", "/oidc/authorize/")),
        ),
    ),
    EndpointContract(
        key="auth_oidc_login",
        method="POST",
        path="/api/v1/oauth/oidc/login/",
        auth_required=False,
        request_fields=("authorizationCode", "state", "flowSecret"),
        response_fields=("accessToken", "refreshToken", "tokenType", "expiresIn", "refreshExpiresIn"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/oidc/login/", "auth_oidc_login")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/oidc/login/:", 'x-contract-key: "auth_oidc_login"')),
            ContractEvidence("backend/drf_admin/apps/oauth/urls.py", ("oidc/login/",)),
            ContractEvidence("frontend/src/api/auth-api.ts", ("oidcLogin", "/oidc/login/")),
        ),
    ),
    EndpointContract(
        key="auth_oidc_end_session",
        method="GET",
        path="/api/v1/oauth/oidc/end-session/",
        auth_required=True,
        request_fields=(),
        response_fields=("endSessionUrl",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/oidc/end-session/", "auth_oidc_end_session")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/oidc/end-session/:", 'x-contract-key: "auth_oidc_end_session"')),
            ContractEvidence("backend/drf_admin/apps/oauth/urls.py", ("oidc/end-session/",)),
            ContractEvidence("frontend/src/api/auth-api.ts", ("oidcEndSession", "/oidc/end-session/")),
        ),
    ),
    EndpointContract(
        key="auth_info",
        method="GET",
        path="/api/v1/oauth/info/",
        auth_required=True,
        response_fields=("id", "username", "roles", "perms"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/info/", "auth_info")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/info/:", 'x-contract-key: "auth_info"')),
            ContractEvidence("backend/drf_admin/apps/oauth/urls.py", ("info/",)),
            ContractEvidence("frontend/src/api/auth-api.ts", ("getInfo", "/info/")),
        ),
    ),
    EndpointContract(
        key="auth_routes",
        method="GET",
        path="/api/v1/oauth/menus/routes/",
        auth_required=True,
        response_fields=("children", "component", "meta", "path"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/oauth/handler.go", ("/api/v1/oauth/menus/routes/", "auth_routes")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/oauth/menus/routes/:", 'x-contract-key: "auth_routes"')),
            ContractEvidence("backend/drf_admin/apps/oauth/urls.py", ("menus/routes/",)),
            ContractEvidence("frontend/src/api/auth-api.ts", ("getRoutes", "/menus/routes/")),
        ),
    ),
    *INFORMATION_ENDPOINT_CONTRACTS,
    EndpointContract(
        key="users_page",
        method="GET",
        path="/api/v1/system/users/",
        auth_required=True,
        query_params=("pageNum", "pageSize", "search", "isActive", "roleId", "dept"),
        response_fields=("list", "total"),
        permissions=("system:users:query",),
        paginated=True,
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/", "users_page")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/:", 'x-contract-key: "users_page"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("users", "UsersViewSet")),
            ContractEvidence("frontend/src/api/system/user-api.ts", ("getPage", "/api/system/users")),
        ),
    ),
    EndpointContract(
        key="users_options",
        method="GET",
        path="/api/v1/system/users/options/",
        auth_required=True,
        response_fields=("id", "value", "label", "username", "namePinyin", "namePinyinInitials"),
        permissions=("system:users:query",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/options/", "users_options")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/options/:", 'x-contract-key: "users_options"')),
            ContractEvidence("backend/drf_admin/apps/system/views/users.py", ("UsersOptionsViewSet",)),
            ContractEvidence("frontend/src/api/system/user-api.ts", ("getOptions", "/api/system/users")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("GET  /api/v1/system/users/options/",)),
        ),
    ),
    EndpointContract(
        key="users_form",
        method="GET",
        path="/api/v1/system/users/{id}/",
        auth_required=True,
        response_fields=("id", "username", "roles"),
        permissions=("system:users:query",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/{id}/", "users_form")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/{id}/:", 'x-contract-key: "users_form"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("users", "UsersViewSet")),
            ContractEvidence("frontend/src/api/system/user-api.ts", ("getFormData", "/api/system/users")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("GET    /api/v1/system/users/{id}/",)),
        ),
    ),
    EndpointContract(
        key="users_create",
        method="POST",
        path="/api/v1/system/users/",
        auth_required=True,
        request_fields=("username", "name", "password"),
        response_fields=("id", "username", "name"),
        permissions=("system:users:add",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/", "users_create")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/:", 'x-contract-key: "users_create"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("users", "UsersViewSet")),
            ContractEvidence("frontend/src/api/system/user-api.ts", ("create", 'method: "post"')),
        ),
    ),
    EndpointContract(
        key="users_update",
        method="PUT",
        path="/api/v1/system/users/{id}/",
        auth_required=True,
        response_fields=("id", "username", "name"),
        permissions=("system:users:edit",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/{id}/", "users_update")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/{id}/:", 'x-contract-key: "users_update"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("users", "UsersViewSet")),
            ContractEvidence("frontend/src/api/system/user-api.ts", ("update", 'method: "put"')),
        ),
    ),
    EndpointContract(
        key="users_password_reset",
        method="PUT",
        path="/api/v1/system/users/{id}/password/reset/",
        auth_required=True,
        request_fields=("password", "confirm_password"),
        permissions=("system:users:password:reset",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/{id}/password/reset/", "users_password_reset")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/{id}/password/reset/:", 'x-contract-key: "users_password_reset"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("users/<int:pk>/password/reset/", "ResetPasswordAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/users.py",
                ("ResetPasswordAPIView", '"put": "password:reset"'),
            ),
            ContractEvidence(
                "frontend/src/api/system/user-api.ts",
                ("resetPassword", 'method: "put"', "confirm_password"),
            ),
            ContractEvidence(
                "docs/API_ENDPOINTS.md",
                ("PUT  /api/v1/system/users/{id}/password/reset/",),
            ),
        ),
    ),
    EndpointContract(
        key="users_delete",
        method="DELETE",
        path="/api/v1/system/users/",
        auth_required=True,
        request_fields=("ids",),
        response_fields=BATCH_DELETE_RESPONSE_FIELDS,
        permissions=("system:users:delete",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/", "users_delete")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/:", 'x-contract-key: "users_delete"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("users", "UsersViewSet")),
            ContractEvidence("frontend/src/api/system/user-api.ts", ("deleteByIds", 'method: "delete"')),
        ),
    ),
    EndpointContract(
        key="users_delete_retry",
        method="POST",
        path="/api/v1/system/users/batch-delete/retry/",
        auth_required=True,
        request_fields=("ids",),
        response_fields=BATCH_DELETE_RESPONSE_FIELDS,
        permissions=("system:users:delete",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/batch-delete/retry/", "users_delete_retry")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/batch-delete/retry/:", 'x-contract-key: "users_delete_retry"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("users/batch-delete/retry/",)),
            ContractEvidence(
                "frontend/src/api/system/user-api.ts",
                ("retryBatchDelete", "/batch-delete/retry/", 'method: "post"'),
            ),
            ContractEvidence("docs/API_ENDPOINTS.md", ("POST   /api/v1/system/users/batch-delete/retry/",)),
        ),
    ),
    EndpointContract(
        key="users_template",
        method="GET",
        path="/api/v1/system/users/template",
        auth_required=True,
        response_fields=("filename", "content", "contentType"),
        permissions=("system:users:import",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/template", "users_template")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/template:", 'x-contract-key: "users_template"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("users/template", "UserImportTemplateAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/users.py",
                ("UserImportTemplateAPIView", '"get": "import"'),
            ),
            ContractEvidence(
                "frontend/src/api/system/user-api.ts",
                ("downloadTemplate", 'method: "get"'),
            ),
        ),
    ),
    EndpointContract(
        key="users_import",
        method="POST",
        path="/api/v1/system/users/import",
        auth_required=True,
        query_params=("deptId",),
        request_fields=("file",),
        response_fields=("validCount", "skippedCount", "invalidCount", "messageList"),
        permissions=("system:users:import",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/import", "users_import")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/import:", 'x-contract-key: "users_import"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("users/import", "UserImportAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/users.py",
                ("UserImportAPIView", '"post": "import"', 'get("deptId"'),
            ),
            ContractEvidence(
                "frontend/src/api/system/user-api.ts",
                ('formData.append("file"', "deptId", 'method: "post"'),
            ),
        ),
    ),
    EndpointContract(
        key="users_export",
        method="POST",
        path="/api/v1/system/users/export/",
        auth_required=True,
        query_params=("roleId",),
        response_fields=("filename", "content", "contentType"),
        permissions=("system:users:export",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/users/export/", "users_export")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/users/export/:", 'x-contract-key: "users_export"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("users/export/", "UserExportAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/users.py",
                ("UserExportAPIView", '"post": "export"'),
            ),
            ContractEvidence(
                "frontend/src/api/system/user-api.ts",
                ('url: `${USER_BASE_URL}/export/`', 'method: "post"'),
            ),
        ),
    ),
    *ROLE_ENDPOINT_CONTRACTS,
    *DEPT_ENDPOINT_CONTRACTS,
    *MENU_ENDPOINT_CONTRACTS,
    *NOTICE_ENDPOINT_CONTRACTS,
    EndpointContract(
        key="logs_page",
        method="GET",
        path="/api/v1/system/logs/page",
        auth_required=True,
        query_params=(
            "pageNum",
            "pageSize",
            "operation",
            "username",
            "requestId",
            "objectType",
            "objectId",
            "method",
            "status",
            "startTime",
            "endTime",
        ),
        response_fields=("list", "total"),
        permissions=("system:logs:query",),
        paginated=True,
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/log_handler.go", ("/api/v1/system/logs/page", "logs_page")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/logs/page:", 'x-contract-key: "logs_page"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("logs/page", "LogPageAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/logs.py",
                ("system:logs:query", "page_num", "request_id", "object_type", "object_id", "start_time"),
            ),
            ContractEvidence(
                "frontend/src/api/system/log-api.ts",
                ("getPage", "/api/system/logs", "requestId", "objectType", "objectId"),
            ),
            ContractEvidence("docs/API_ENDPOINTS.md", ("GET    /api/v1/system/logs/page", "objectType/objectId")),
        ),
    ),
    EndpointContract(
        key="logs_detail",
        method="GET",
        path="/api/v1/system/logs/{id}",
        auth_required=True,
        response_fields=(
            "id",
            "method",
            "path",
            "requestId",
            "objectType",
            "objectId",
            "responseStatus",
            "status",
            "errorMsg",
            "requestContext",
        ),
        permissions=("system:logs:query",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/log_handler.go", ("/api/v1/system/logs/{id}", "logs_detail")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/logs/{id}:", 'x-contract-key: "logs_detail"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("logs/<int:id>", "LogResourceAPIView"),
            ),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/logs.py",
                ("class LogResourceAPIView", "apply_log_data_scope", "操作日志不存在"),
            ),
            ContractEvidence("frontend/src/api/system/log-api.ts", ("getDetail", "${LOG_BASE_URL}/${id}")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("GET    /api/v1/system/logs/{id}",)),
        ),
    ),
    EndpointContract(
        key="files_upload",
        method="POST",
        path="/api/v1/files/",
        auth_required=True,
        request_fields=("file",),
        response_fields=("name", "url", "path"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/files/handler.go", ("/api/v1/files/", "files_upload")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/files/:", 'x-contract-key: "files_upload"')),
            ContractEvidence("backend/drf_admin/apps/files/urls.py", ("FileAPIView.as_view",)),
            ContractEvidence(
                "backend/drf_admin/apps/files/views.py",
                ("class FileAPIView", "def post", "save_upload_file"),
            ),
            ContractEvidence("frontend/src/api/file-api.ts", ("upload", "/api/v1/files/", "path")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("POST   /api/v1/files/", "name/url/path")),
        ),
    ),
    EndpointContract(
        key="files_delete",
        method="DELETE",
        path="/api/v1/files/",
        auth_required=True,
        query_params=("filePath",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/files/handler.go", ("/api/v1/files/", "files_delete")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/files/:", 'x-contract-key: "files_delete"')),
            ContractEvidence("backend/drf_admin/apps/files/urls.py", ("FileAPIView.as_view",)),
            ContractEvidence(
                "backend/drf_admin/apps/files/views.py",
                ("def delete", 'get("filePath")', "ensure_file_owner"),
            ),
            ContractEvidence("frontend/src/api/file-api.ts", ("delete", "/api/v1/files/")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("DELETE /api/v1/files/",)),
        ),
    ),
)


def iter_critical_endpoint_contracts() -> tuple[EndpointContract, ...]:
    """返回不可变端点契约目录，避免调用方修改共享基线。"""
    return CRITICAL_ENDPOINT_CONTRACTS


def assert_endpoint_contract_catalog() -> None:
    """断言关键端点契约目录自身完整且没有明显漂移。"""
    keys = {contract.key for contract in CRITICAL_ENDPOINT_CONTRACTS}
    assert keys == REQUIRED_ENDPOINT_KEYS
    assert len(keys) == len(CRITICAL_ENDPOINT_CONTRACTS)
    for contract in CRITICAL_ENDPOINT_CONTRACTS:
        _assert_endpoint_contract(contract)


def _assert_endpoint_contract(contract: EndpointContract) -> None:
    """校验单个端点契约的基础字段，避免无效契约进入门禁。"""
    assert contract.method in HTTP_METHODS, f"invalid method: {contract.method}"
    assert contract.path.startswith("/api/v1/"), f"invalid path: {contract.path}"
    assert " " not in contract.path, f"path must not contain spaces: {contract.path}"
    assert contract.evidence, f"{contract.key}: missing evidence"
    if contract.paginated:
        assert "list" in contract.response_fields
        assert "total" in contract.response_fields
    if contract.permissions:
        assert contract.auth_required, f"{contract.key}: permission requires auth"
