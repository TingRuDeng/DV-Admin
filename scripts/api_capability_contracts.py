from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class ApiCapabilityContract:
    """描述 Django 与 Go 之间的单后端独占 API 能力边界。"""

    key: str
    method: str
    path: str
    owner_backend: str
    reason: str
    go_source: str
    go_snippets: frozenset[str]
    django_absent_source: str
    django_forbidden_snippets: frozenset[str]

# 操作日志已在 Django 与 Go 双实现，不再属于单后端独占能力。
API_CAPABILITY_CONTRACTS: tuple[ApiCapabilityContract, ...] = (
    ApiCapabilityContract(
        key="notices_stream",
        method="GET",
        path="/api/v1/system/notices/stream",
        owner_backend="Go",
        reason="Go 提供基于 Bearer 头鉴权的 SSE 通知实时流，Django 走前端静默降级。",
        go_source="go-backend/internal/modules/system/notice_handler.go",
        go_snippets=frozenset(
            {"/api/v1/system/notices/stream", "streamNoticeEvents", "notices_stream"}
        ),
        django_absent_source="backend/drf_admin/apps/system/urls.py",
        django_forbidden_snippets=frozenset({"notices/stream", "streamNoticeEvents"}),
    ),
)


def iter_api_capability_contracts() -> tuple[ApiCapabilityContract, ...]:
    """返回不可变 API 能力边界契约目录。"""
    return API_CAPABILITY_CONTRACTS


def assert_api_capability_contract_catalog() -> None:
    """校验能力边界契约目录自身一致性。"""
    keys = {contract.key for contract in API_CAPABILITY_CONTRACTS}
    assert len(keys) == len(API_CAPABILITY_CONTRACTS)
    for contract in API_CAPABILITY_CONTRACTS:
        _assert_api_capability_contract(contract)


def _assert_api_capability_contract(contract: ApiCapabilityContract) -> None:
    """校验单个能力边界契约的基础结构。"""
    assert contract.key
    assert contract.method in {"GET", "POST", "PUT", "DELETE", "PATCH"}
    assert contract.path.startswith("/api/v1/")
    assert contract.owner_backend == "Go"
    assert contract.reason
    assert contract.go_source
    assert contract.go_snippets
    assert contract.django_absent_source
    assert contract.django_forbidden_snippets
