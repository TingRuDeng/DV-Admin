from pathlib import Path

from scripts.api_endpoint_contract_types import EndpointContract
from scripts.api_route_coverage_validation import (
    extract_django_path_routes,
    validate_go_contract_route,
)

ROOT = Path(__file__).resolve().parents[3]


def test_api_route_coverage_validation_is_split_from_api_contract_cli():
    """API 路由覆盖校验必须独立维护，避免契约 CLI 继续膨胀。"""
    entrypoint = read_text("scripts/validate_api_contracts.py")
    assert "from scripts.api_route_coverage_validation import validate_route_coverage" in entrypoint
    assert "validate_route_coverage(root)" in entrypoint
    assert "DJANGO_ROUTER_RESOURCES" not in entrypoint
    assert (ROOT / "scripts/api_route_coverage_validation.py").exists()


def test_go_route_coverage_requires_exact_endpoint_path():
    """Go 覆盖校验不能放过缺失的 openapi 操作。"""
    contract = EndpointContract(
        key="roles_menu_assign",
        method="PUT",
        path="/api/v1/system/roles/{id}/menus/",
        auth_required=True,
    )

    issues = validate_go_contract_route(contract, {})

    assert issues
    assert "roles_menu_assign" in issues[0]
    assert "openapi.yaml" in issues[0]


def test_django_ids_to_id_alias_is_limited_to_notice_routes():
    """只有通知公告共用 ids 路由可兼容单 ID 契约，其他资源不能泛化。"""
    notice_routes = extract_django_path_routes("urlpatterns = [path('notices/<str:ids>', view)]")
    log_routes = extract_django_path_routes("urlpatterns = [path('logs/<str:ids>', view)]")

    assert "notices/{id}" in notice_routes
    assert "logs/{id}" not in log_routes


def read_text(relative_path: str) -> str:
    """读取仓库内文本文件。"""
    return (ROOT / relative_path).read_text(encoding="utf-8")
