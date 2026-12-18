from __future__ import annotations

from scripts.api_endpoint_contract_types import (
    BATCH_DELETE_RESPONSE_FIELDS,
    ContractEvidence,
    EndpointContract,
)


NOTICE_ENDPOINT_CONTRACTS: tuple[EndpointContract, ...] = (
    EndpointContract(
        key="notices_page",
        method="GET",
        path="/api/v1/system/notices/page",
        auth_required=True,
        query_params=("pageNum", "pageSize", "title", "publishStatus"),
        response_fields=("list", "total"),
        permissions=("system:notices:query",),
        paginated=True,
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/page", "notices_page")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/page:", 'x-contract-key: "notices_page"')),
            ContractEvidence("frontend/src/api/system/notice-api.ts", ("getPage", "/api/system/notices", "/page")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("GET    /api/v1/system/notices/page",)),
        ),
    ),
    EndpointContract(
        key="notices_create",
        method="POST",
        path="/api/v1/system/notices",
        auth_required=True,
        request_fields=("title", "content", "type", "level", "targetType"),
        response_fields=("id", "title", "content"),
        permissions=("system:notices:add",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices", "notices_create")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices:", 'x-contract-key: "notices_create"')),
            ContractEvidence("frontend/src/api/system/notice-api.ts", ("create", 'method: "post"')),
            ContractEvidence("docs/API_ENDPOINTS.md", ("POST   /api/v1/system/notices",)),
        ),
    ),
    EndpointContract(
        key="notices_update",
        method="PUT",
        path="/api/v1/system/notices/{id}",
        auth_required=True,
        response_fields=("id", "title", "content"),
        permissions=("system:notices:edit",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/{id}", "notices_update")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/{id}:", 'x-contract-key: "notices_update"')),
            ContractEvidence("frontend/src/api/system/notice-api.ts", ("update", 'method: "put"')),
            ContractEvidence("docs/API_ENDPOINTS.md", ("PUT    /api/v1/system/notices/{id}",)),
        ),
    ),
    EndpointContract(
        key="notices_delete",
        method="DELETE",
        path="/api/v1/system/notices/",
        auth_required=True,
        request_fields=("ids",),
        response_fields=BATCH_DELETE_RESPONSE_FIELDS,
        permissions=("system:notices:delete",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/", "notices_delete")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/:", 'x-contract-key: "notices_delete"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("notices/", "notices/<str:ids>"),
            ),
            ContractEvidence(
                "frontend/src/api/system/notice-api.ts",
                ("deleteByIds", 'method: "delete"', 'data: batchDeleteRequest(ids)'),
            ),
            ContractEvidence(
                "docs/API_ENDPOINTS.md",
                ("DELETE /api/v1/system/notices/", "DELETE /api/v1/system/notices/{ids}"),
            ),
        ),
    ),
    EndpointContract(
        key="notices_delete_retry",
        method="POST",
        path="/api/v1/system/notices/batch-delete/retry/",
        auth_required=True,
        request_fields=("ids",),
        response_fields=BATCH_DELETE_RESPONSE_FIELDS,
        permissions=("system:notices:delete",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/batch-delete/retry/", "notices_delete_retry")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/batch-delete/retry/:", 'x-contract-key: "notices_delete_retry"')),
            ContractEvidence("backend/drf_admin/apps/system/urls.py", ("notices/batch-delete/retry/",)),
            ContractEvidence(
                "frontend/src/api/system/notice-api.ts",
                ("retryBatchDelete", "/batch-delete/retry/", 'method: "post"'),
            ),
            ContractEvidence("docs/API_ENDPOINTS.md", ("POST   /api/v1/system/notices/batch-delete/retry/",)),
        ),
    ),
    EndpointContract(
        key="notices_publish",
        method="PUT",
        path="/api/v1/system/notices/{id}/publish",
        auth_required=True,
        permissions=("system:notices:publish",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/{id}/publish", "notices_publish")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/{id}/publish:", 'x-contract-key: "notices_publish"')),
            ContractEvidence("frontend/src/api/system/notice-api.ts", ("publish", "/publish")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("PUT    /api/v1/system/notices/{id}/publish",)),
        ),
    ),
    EndpointContract(
        key="notices_revoke",
        method="PUT",
        path="/api/v1/system/notices/{id}/revoke",
        auth_required=True,
        permissions=("system:notices:revoke",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/{id}/revoke", "notices_revoke")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/{id}/revoke:", 'x-contract-key: "notices_revoke"')),
            ContractEvidence("frontend/src/api/system/notice-api.ts", ("revoke", "/revoke")),
            ContractEvidence("docs/API_ENDPOINTS.md", ("PUT    /api/v1/system/notices/{id}/revoke",)),
        ),
    ),
    EndpointContract(
        key="notices_form",
        method="GET",
        path="/api/v1/system/notices/{id}/form",
        auth_required=True,
        response_fields=("id", "title", "content"),
        permissions=("system:notices:query",),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/{id}/form", "notices_form")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/{id}/form:", 'x-contract-key: "notices_form"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/urls.py",
                ("notices/<int:pk>/form", "retrieve"),
            ),
            ContractEvidence(
                "frontend/src/api/system/notice-api.ts",
                ("getFormData", "/form"),
            ),
        ),
    ),
    EndpointContract(
        key="notices_detail",
        method="GET",
        path="/api/v1/system/notices/{id}/detail",
        auth_required=True,
        response_fields=("id", "title", "content"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/{id}/detail", "notices_detail")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/{id}/detail:", 'x-contract-key: "notices_detail"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/notices.py",
                ("class NoticeDetailAPIView", "permission_classes = [IsAuthenticated]"),
            ),
            ContractEvidence(
                "frontend/src/api/system/notice-api.ts",
                ("getDetail", "/detail"),
            ),
        ),
    ),
    EndpointContract(
        key="notices_read_all",
        method="PUT",
        path="/api/v1/system/notices/read-all",
        auth_required=True,
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/read-all", "notices_read_all")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/read-all:", 'x-contract-key: "notices_read_all"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/notices.py",
                ("class NoticeReadAllAPIView", "permission_classes = [IsAuthenticated]"),
            ),
            ContractEvidence(
                "frontend/src/api/system/notice-api.ts",
                ("readAll", "/read-all"),
            ),
        ),
    ),
    EndpointContract(
        key="notices_my_page",
        method="GET",
        path="/api/v1/system/notices/my-page/",
        auth_required=True,
        query_params=("pageNum", "pageSize", "title", "isRead"),
        response_fields=("list", "total"),
        paginated=True,
        evidence=(
            ContractEvidence("go-backend/internal/modules/system/notice_handler.go", ("/api/v1/system/notices/my-page/", "notices_my_page")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/system/notices/my-page/:", 'x-contract-key: "notices_my_page"')),
            ContractEvidence(
                "backend/drf_admin/apps/system/views/notices.py",
                ("class NoticesAPIView", "permission_classes = [IsAuthenticated]"),
            ),
            ContractEvidence(
                "frontend/src/api/system/notice-api.ts",
                ("getMyNoticePage", "/my-page/"),
            ),
        ),
    ),
)
