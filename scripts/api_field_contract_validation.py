from __future__ import annotations

import re
import sys
from pathlib import Path

from scripts.api_field_source_introspection import (
    extract_go_struct_json_fields,
    go_source_has_symbol,
    resolve_dotted_source,
    resolve_go_source,
    source_has_symbol,
)
from scripts.api_route_coverage_validation import load_endpoint_contracts, load_go_routes


def validate_field_contracts(root: Path) -> list[str]:
    """校验字段契约目录、来源证据、读端点覆盖和收敛目标。"""
    issues: list[str] = []
    try:
        contracts, endpoint_contracts, converge_items = load_field_contract_data(root)
    except (AssertionError, ImportError) as exc:
        return [f"scripts/api_field_contracts.py: 字段契约目录无效：{exc}"]

    for contract in contracts:
        issues.extend(validate_backend_sources(root, contract))
    issues.extend(validate_go_openapi_field_coverage(root))

    endpoint_keys = {contract.key for contract in endpoint_contracts}
    covered_endpoint_keys = {endpoint_key for endpoint_key, _field_contract_key in load_endpoint_field_contracts(root)}
    for endpoint_key, field_contract_key in load_endpoint_field_contracts(root):
        if endpoint_key not in endpoint_keys:
            issues.append(f"scripts/api_field_contracts.py: 端点字段契约引用了不存在的端点 {endpoint_key}")
        if not field_contract_key:
            issues.append(f"scripts/api_field_contracts.py: 端点 {endpoint_key} 未绑定字段契约")
    exempt_endpoint_keys = load_field_contract_exempt_endpoints(root)
    for endpoint_key in iter_field_contract_required_endpoint_keys(endpoint_contracts):
        if endpoint_key in exempt_endpoint_keys:
            continue
        if endpoint_key not in covered_endpoint_keys:
            issues.append(f"scripts/api_field_contracts.py: 端点 {endpoint_key} 缺少字段契约覆盖关系")

    issues.extend(validate_converge_debt_doc(root, converge_items))
    return issues


def validate_backend_sources(root: Path, contract) -> list[str]:
    """校验单个字段契约的 Django 来源与 Go struct 响应字段证据。"""
    issues: list[str] = []
    source_path, symbol_chain = resolve_dotted_source(root, contract.django_source)
    if not source_path.exists():
        issues.append(
            f"{contract.key}: Django 字段来源文件不存在 {source_path.relative_to(root)}"
        )
    else:
        source_text = read_text(source_path)
        if not source_has_symbol(source_text, symbol_chain):
            symbol_name = ".".join(symbol_chain)
            issues.append(
                f"{contract.key}: {source_path.relative_to(root)} 缺少字段来源符号 {symbol_name}"
            )
    try:
        go_path, go_symbol = resolve_go_source(root, contract.go_source)
    except ValueError as exc:
        return [*issues, f"{contract.key}: {exc}"]
    if not go_path.exists():
        return [*issues, f"{contract.key}: Go 字段来源文件不存在 {go_path.relative_to(root)}"]
    go_text = read_text(go_path)
    if not go_source_has_symbol(go_text, go_symbol):
        return [
            *issues,
            f"{contract.key}: {go_path.relative_to(root)} 缺少 Go 字段来源符号 {go_symbol}",
        ]
    fields = extract_go_struct_json_fields(go_text, go_symbol)
    if fields is None:
        return [*issues, f"{contract.key}: {go_path.relative_to(root)} 的 {go_symbol} 不是 struct"]
    allowed = contract.canonical | contract.go_only
    missing = sorted(contract.canonical - set(fields))
    extra = sorted(set(fields) - allowed)
    if missing:
        issues.append(f"{contract.key}: Go struct {go_symbol} 缺少权威字段 {missing}")
    if extra:
        issues.append(f"{contract.key}: Go struct {go_symbol} 出现未登记字段 {extra}")
    for field in contract.string_array_fields:
        if fields.get(field) != "[]string":
            issues.append(
                f"{contract.key}: Go struct {go_symbol} 字段 {field} 必须声明为 []string"
            )
    return issues


def validate_go_openapi_field_coverage(root: Path) -> list[str]:
    """校验绑定字段契约的关键端点都出现在 Go openapi.yaml。"""
    operations = load_go_routes(root)
    if not operations:
        return ["go-backend/openapi.yaml: 缺少 Go OpenAPI 规范或未声明业务操作"]
    endpoints = {contract.key: contract for contract in load_endpoint_contracts(root)}
    issues: list[str] = []
    for endpoint_key, field_contract_key in load_endpoint_field_contracts(root):
        endpoint = endpoints.get(endpoint_key)
        if endpoint is None:
            continue
        if (endpoint.method, endpoint.path) not in operations:
            issues.append(
                f"{field_contract_key}: Go openapi.yaml 缺少端点 "
                f"{endpoint.method} {endpoint.path}"
            )
    return issues


def validate_frontend_field_contracts(root: Path) -> list[str]:
    """校验前端 API 类型字段声明仍覆盖已登记字段契约。"""
    issues: list[str] = []
    try:
        contracts = load_frontend_field_contracts(root)
    except (AssertionError, ImportError) as exc:
        return [f"scripts/api_frontend_field_contracts.py: 前端字段契约目录无效：{exc}"]

    for contract in contracts:
        source_path = root / contract.frontend_source
        if not source_path.exists():
            issues.append(f"{contract.key}: 前端字段来源文件不存在 {contract.frontend_source}")
            continue
        source_text = read_text(source_path)
        for field in contract.required_fields:
            if not has_typescript_field_declaration(source_text, field):
                issues.append(f"{contract.key}: {contract.frontend_source} 缺少字段声明 {field}")
        for field in contract.string_array_fields:
            pattern = rf"(^|\n)\s*{re.escape(field)}\??\s*:\s*string\[\]"
            if not re.search(pattern, source_text):
                issues.append(
                    f"{contract.key}: {contract.frontend_source} 字段 {field} 必须声明为 string[]"
                )

    endpoint_contracts = load_critical_endpoint_contracts(root)
    endpoint_field_contracts = dict(load_endpoint_field_contracts(root))
    tracked_backend_contracts = {contract.tracked_backend_contract for contract in contracts}
    frontend_exempt_endpoints = load_frontend_field_contract_exempt_endpoints(root)
    for endpoint_key in iter_frontend_field_contract_required_endpoint_keys(endpoint_contracts):
        if endpoint_key in frontend_exempt_endpoints:
            continue
        field_contract_key = endpoint_field_contracts.get(endpoint_key)
        if not field_contract_key:
            issues.append(f"scripts/api_frontend_field_contracts.py: 端点 {endpoint_key} 缺少前端字段契约或显式豁免")
            continue
        if field_contract_key not in tracked_backend_contracts:
            issues.append(
                "scripts/api_frontend_field_contracts.py: "
                f"端点 {endpoint_key} 绑定的字段契约 {field_contract_key} 缺少前端类型覆盖"
            )
    return issues


def iter_field_contract_required_endpoint_keys(endpoint_contracts) -> tuple[str, ...]:
    """返回必须绑定字段契约的前端对象响应端点。"""
    return tuple(
        contract.key
        for contract in endpoint_contracts
        if contract.method in {"GET", "POST", "PUT", "PATCH"}
        and contract.response_fields
        and any(evidence.file.startswith("frontend/src/api/") for evidence in contract.evidence)
    )


def iter_frontend_field_contract_required_endpoint_keys(endpoint_contracts) -> tuple[str, ...]:
    """返回必须纳入前端字段契约或豁免的端点。"""
    return tuple(
        contract.key
        for contract in endpoint_contracts
        if contract.method in {"GET", "POST", "PUT", "PATCH"}
        and contract.response_fields
        and any(evidence.file.startswith("frontend/src/api/") for evidence in contract.evidence)
    )


def validate_converge_debt_doc(root: Path, converge_items: tuple[tuple[str, str], ...]) -> list[str]:
    """校验待收敛字段已进入技术债文档，避免 converge 只停留在代码注释。"""
    tech_debt = read_text(root / "docs/TECH_DEBT.md")
    issues: list[str] = []
    for contract_key, field in converge_items:
        snippet = f"`{contract_key}.{field}`"
        if snippet not in tech_debt:
            issues.append(f"docs/TECH_DEBT.md: 缺少字段收敛债务 {snippet}")
    return issues


def load_field_contract_data(root: Path):
    """加载字段契约、端点契约和收敛项。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_endpoint_contracts import iter_critical_endpoint_contracts
    from scripts.api_field_contracts import (
        assert_api_field_contract_catalog,
        iter_api_field_contracts,
        iter_api_field_converge_items,
    )

    assert_api_field_contract_catalog()
    return iter_api_field_contracts(), iter_critical_endpoint_contracts(), iter_api_field_converge_items()


def load_endpoint_field_contracts(root: Path) -> tuple[tuple[str, str], ...]:
    """加载端点到字段契约的覆盖关系。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_field_contracts import iter_endpoint_field_contracts

    return iter_endpoint_field_contracts()


def load_field_contract_exempt_endpoints(root: Path) -> frozenset[str]:
    """加载不适用双后端字段契约的端点。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_field_contracts import iter_field_contract_exempt_endpoints

    return iter_field_contract_exempt_endpoints()


def load_critical_endpoint_contracts(root: Path):
    """加载关键端点契约目录。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_endpoint_contracts import iter_critical_endpoint_contracts

    return iter_critical_endpoint_contracts()


def load_frontend_field_contracts(root: Path):
    """从仓库根目录加载前端 API 字段契约目录。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_frontend_field_contracts import (
        assert_api_frontend_field_contract_catalog,
        iter_api_frontend_field_contracts,
    )

    assert_api_frontend_field_contract_catalog()
    return iter_api_frontend_field_contracts()


def load_frontend_field_contract_exempt_endpoints(root: Path) -> frozenset[str]:
    """加载不适用普通前端对象字段契约的端点。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_frontend_field_contracts import iter_frontend_field_contract_exempt_endpoints

    return iter_frontend_field_contract_exempt_endpoints()


def has_typescript_field_declaration(source_text: str, field: str) -> bool:
    """判断 TypeScript 接口中是否存在指定字段声明。"""
    pattern = rf"(^|\n)\s*{re.escape(field)}\??\s*:"
    return re.search(pattern, source_text) is not None


def read_text(path: Path) -> str:
    """按仓库约定读取 UTF-8 文本。"""
    return path.read_text(encoding="utf-8")
