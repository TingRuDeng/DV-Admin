from __future__ import annotations

from scripts.api_endpoint_contract_types import ContractEvidence, EndpointContract


MENU_ENDPOINT_CONTRACTS: tuple[EndpointContract, ...] = (
    EndpointContract(
        key="menus_tree",
        method="GET",
        path="/api/v1/system/menus/",
        auth_required=True,
        response_fields=("children", "component", "perm", "routePath"),
        permissions=("system:permissions:query",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/menus/", "menus_tree")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/menus/:", 'x-contract-key: "menus_tree"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("menus", "MenusViewSet")),
            ContractEvidence("frontend/src/api/system/menu-api.ts", ("getList", "/api/system/menus")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("GET    /api/v1/system/menus/",)),
        ),
    ),
    EndpointContract(
        key="menus_create",
        method="POST",
        path="/api/v1/system/menus/",
        auth_required=True,
        request_fields=("name", "type"),
        response_fields=("id", "name", "type"),
        permissions=("system:permissions:add",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/menus/", "menus_create")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/menus/:", 'x-contract-key: "menus_create"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("menus", "MenusViewSet")),
            ContractEvidence("frontend/src/api/system/menu-api.ts", ("create", 'method: "post"')),
            ContractEvidence("docs/API_ENDPOINTS.md", ("POST   /api/v1/system/menus/",)),
        ),
    ),
    EndpointContract(
        key="menus_update",
        method="PUT",
        path="/api/v1/system/menus/{id}/",
        auth_required=True,
        response_fields=("id", "name", "type"),
        permissions=("system:permissions:edit",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/menus/{id}/", "menus_update")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/menus/{id}/:", 'x-contract-key: "menus_update"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("menus", "MenusViewSet")),
            ContractEvidence("frontend/src/api/system/menu-api.ts", ("update", 'method: "put"')),
            ContractEvidence("docs/API_ENDPOINTS.md", ("PUT    /api/v1/system/menus/{id}/",)),
        ),
    ),
    EndpointContract(
        key="menus_delete",
        method="DELETE",
        path="/api/v1/system/menus/{id}/",
        auth_required=True,
        permissions=("system:permissions:delete",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/handler.go", ("/api/v1/system/menus/{id}/", "menus_delete")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/menus/{id}/:", 'x-contract-key: "menus_delete"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("menus", "MenusViewSet")),
            ContractEvidence("frontend/src/api/system/menu-api.ts", ("deleteById", 'method: "delete"')),
            ContractEvidence("docs/API_ENDPOINTS.md", ("DELETE /api/v1/system/menus/{id}/",)),
        ),
    ),
)
