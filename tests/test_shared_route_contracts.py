"""
共享路由契约静态测试（Django + Go）
"""

import json
import re
import unittest
from pathlib import Path

from scripts.api_endpoint_contracts import CRITICAL_ENDPOINT_CONTRACTS
from scripts.api_route_coverage_validation import (
    load_go_routes,
    validate_go_openapi_bidirectional,
)


ROOT = Path(__file__).resolve().parents[1]


def read_text(rel: str) -> str:
    """读取仓库文本文件。"""
    return (ROOT / rel).read_text(encoding="utf-8")


class SharedRouteContractsTestCase(unittest.TestCase):
    def valid_go_operations(self) -> dict[tuple[str, str], dict[str, object]]:
        return {
            (contract.method, contract.path): {
                "operation_id": f"operation{index}",
                "permission": contract.permissions[0] if contract.permissions else "",
                "contract_key": contract.key,
                "security": contract.auth_required,
                "responses": True,
            }
            for index, contract in enumerate(CRITICAL_ENDPOINT_CONTRACTS)
        }

    def copy_operations(
        self, operations: dict[tuple[str, str], dict[str, object]]
    ) -> dict[tuple[str, str], dict[str, object]]:
        return {key: dict(value) for key, value in operations.items()}

    def test_user_reset_password_route_is_aligned(self):
        django_urls = read_text("backend/drf_admin/apps/system/urls.py")
        go_handler = read_text("go-backend/internal/modules/system/handler.go")
        openapi = read_text("go-backend/openapi.yaml")
        frontend_user_api = read_text("frontend/src/api/system/user-api.ts")
        api_docs = read_text("docs/API_ENDPOINTS.md")

        self.assertIn("users/<int:pk>/password/reset/", django_urls)
        self.assertIn('routes.Put("/api/v1/system/users/{id}/password/reset/"', go_handler)
        self.assertIn('x-contract-key: "users_password_reset"', openapi)
        self.assertIn('${USER_BASE_URL}/${id}/password/reset/', frontend_user_api)
        self.assertIn("/api/v1/system/users/{id}/password/reset/", api_docs)

    def test_role_menu_ids_route_is_aligned(self):
        django_urls = read_text("backend/drf_admin/apps/system/urls.py")
        go_handler = read_text("go-backend/internal/modules/system/handler.go")
        openapi = read_text("go-backend/openapi.yaml")
        frontend_role_api = read_text("frontend/src/api/system/role-api.ts")
        api_docs = read_text("docs/API_ENDPOINTS.md")

        self.assertIn("roles/<int:pk>/menu-ids/", django_urls)
        self.assertIn('routes.Get("/api/v1/system/roles/{id}/menu-ids/"', go_handler)
        self.assertIn('x-contract-key: "roles_menu_ids"', openapi)
        self.assertIn('${ROLE_BASE_URL}/${roleId}/menu-ids/', frontend_role_api)
        self.assertIn("/api/v1/system/roles/{id}/menu-ids/", api_docs)

    def test_information_avatar_route_is_documented_as_current_path(self):
        go_handler = read_text("go-backend/internal/modules/information/handler.go")
        openapi = read_text("go-backend/openapi.yaml")
        frontend_information_api = read_text("frontend/src/api/information-api.ts")
        api_docs = read_text("docs/API_ENDPOINTS.md")

        self.assertIn('"/api/v1/information/change-avatar/"', go_handler)
        self.assertIn('x-contract-key: "information_avatar"', openapi)
        self.assertIn('${INFO_BASE_URL}/change-avatar/', frontend_information_api)
        self.assertIn("/api/v1/information/change-avatar/", api_docs)

    def test_login_result_declares_auth_refresh_response_fields(self):
        frontend_auth_api = read_text("frontend/src/api/auth-api.ts")
        match = re.search(
            r"export\s+interface\s+LoginResult\s*\{(?P<body>.*?)\n\}",
            frontend_auth_api,
            re.DOTALL,
        )
        self.assertIsNotNone(match)
        login_result_body = match.group("body")
        refresh_contract = next(
            contract for contract in CRITICAL_ENDPOINT_CONTRACTS if contract.key == "auth_refresh"
        )

        for field in refresh_contract.response_fields:
            self.assertRegex(
                login_result_body,
                rf"(?m)^\s*{re.escape(field)}\??\s*:",
                msg=f"LoginResult 缺少 auth_refresh 响应字段 {field}",
            )
        go_models = read_text("go-backend/internal/modules/oauth/models.go")
        login_match = re.search(
            r"type LoginResult struct \{(?P<body>.*?)\n\}", go_models, re.DOTALL
        )
        self.assertIsNotNone(login_match)
        for field in refresh_contract.response_fields:
            self.assertIn(f'json:"{field}"', login_match.group("body"))

    def test_go_openapi_contains_all_critical_endpoint_operations(self):
        operations = load_go_routes(ROOT)
        self.assertEqual(len(CRITICAL_ENDPOINT_CONTRACTS), 54)
        for contract in CRITICAL_ENDPOINT_CONTRACTS:
            self.assertIn(
                (contract.method, contract.path),
                operations,
                msg=f"{contract.key}: Go openapi.yaml 缺少 {contract.method} {contract.path}",
            )
            self.assertEqual(
                operations[(contract.method, contract.path)]["contract_key"],
                contract.key,
            )
            self.assertTrue(operations[(contract.method, contract.path)]["operation_id"])
            self.assertTrue(operations[(contract.method, contract.path)]["responses"])

    def test_go_bidirectional_rejects_duplicate_contract_key(self):
        operations = self.valid_go_operations()
        first = next(iter(operations.values()))
        duplicate_key = ("GET", "/api/v1/duplicate-contract-key")
        operations[duplicate_key] = {
            "operation_id": "duplicateContractKey",
            "permission": "",
            "contract_key": first["contract_key"],
            "security": False,
            "responses": True,
        }
        issues = validate_go_openapi_bidirectional(CRITICAL_ENDPOINT_CONTRACTS, operations)
        self.assertTrue(
            any("x-contract-key" in issue and "重复" in issue for issue in issues),
            issues,
        )

    def test_go_bidirectional_rejects_missing_or_duplicate_operation_id(self):
        base = self.valid_go_operations()
        first_key = next(iter(base))
        missing = self.copy_operations(base)
        missing[first_key]["operation_id"] = ""
        missing_issues = validate_go_openapi_bidirectional(CRITICAL_ENDPOINT_CONTRACTS, missing)
        self.assertTrue(
            any("缺少 operationId" in issue for issue in missing_issues),
            missing_issues,
        )

        duplicate = self.copy_operations(base)
        second_key = list(base)[1]
        duplicate[second_key]["operation_id"] = duplicate[first_key]["operation_id"]
        duplicate_issues = validate_go_openapi_bidirectional(CRITICAL_ENDPOINT_CONTRACTS, duplicate)
        self.assertTrue(
            any("operationId" in issue and "重复" in issue for issue in duplicate_issues),
            duplicate_issues,
        )

    def test_go_bidirectional_rejects_missing_responses_and_contract_coverage(self):
        base = self.valid_go_operations()
        first_key = next(iter(base))
        missing_responses = self.copy_operations(base)
        missing_responses[first_key]["responses"] = False
        issues = validate_go_openapi_bidirectional(
            CRITICAL_ENDPOINT_CONTRACTS, missing_responses
        )
        self.assertTrue(
            any("responses" in issue for issue in issues),
            issues,
        )

        missing_contract = self.copy_operations(base)
        missing_contract[first_key]["contract_key"] = ""
        coverage_issues = validate_go_openapi_bidirectional(
            CRITICAL_ENDPOINT_CONTRACTS, missing_contract
        )
        self.assertTrue(
            any("缺少关键端点 x-contract-key 覆盖" in issue for issue in coverage_issues),
            coverage_issues,
        )


if __name__ == "__main__":
    unittest.main()
