from __future__ import annotations

import re
import sys
from pathlib import Path

from scripts.api_endpoint_contract_types import EndpointContract

DJANGO_ROUTER_RESOURCES = {"users", "roles", "menus", "departments"}
GO_OPENAPI_PATH = "go-backend/openapi.yaml"
GO_OPENAPI_METHODS = {"get", "post", "put", "patch", "delete"}


def validate_route_coverage(root: Path) -> list[str]:
    """校验关键端点契约同时覆盖 Django URLConf 与 Go openapi.yaml。"""
    issues: list[str] = []
    contracts = load_endpoint_contracts(root)
    capability_contracts = load_capability_contracts(root)
    django_routes = load_django_routes(root)
    go_operations = load_go_routes(root)

    for contract in contracts:
        issues.extend(validate_django_contract_route(contract, django_routes))
        issues.extend(validate_go_contract_route(contract, go_operations))
    capability_keys = {contract.key for contract in capability_contracts}
    issues.extend(
        validate_go_openapi_bidirectional(contracts, go_operations, capability_keys)
    )
    for contract in capability_contracts:
        operation = go_operations.get((contract.method, contract.path))
        if operation is None:
            issues.append(
                f"{contract.key}: Go openapi.yaml 未覆盖能力端点 "
                f"{contract.method} {contract.path!r}"
            )
        elif operation.get("contract_key") != contract.key:
            issues.append(
                f"{contract.key}: Go openapi.yaml x-contract-key="
                f"{operation.get('contract_key')!r} 不一致"
            )
    return issues


def validate_django_contract_route(contract: EndpointContract, routes: dict[str, object]) -> list[str]:
    """校验单个共享端点在 Django URLConf 或 AdminRouter 中有覆盖。"""
    route = normalized_contract_route(contract)
    if route.startswith("oauth/"):
        return validate_django_oauth_route(contract, route, routes)
    if route.startswith("information/"):
        return validate_django_information_route(contract, route, routes)
    if route.startswith("system/"):
        return validate_django_system_route(contract, route, routes)
    if route == "files" or route.startswith("files/"):
        return validate_django_files_route(contract, route, routes)
    return [f"{contract.key}: Django 路由覆盖校验暂不支持路径 {contract.path}"]


def validate_go_contract_route(
    contract: EndpointContract,
    operations: dict[tuple[str, str], dict[str, object]],
) -> list[str]:
    """校验单个关键端点在 Go openapi.yaml 中的路径、方法、认证、权限和契约 key。"""
    operation = operations.get((contract.method, contract.path))
    if operation is None:
        return [
            f"{contract.key}: Go openapi.yaml 未覆盖具体端点 {contract.method} {contract.path!r}"
        ]
    issues: list[str] = []
    if not operation.get("operation_id"):
        issues.append(f"{contract.key}: Go openapi.yaml 缺少 operationId")
    if bool(operation.get("security")) != contract.auth_required:
        issues.append(
            f"{contract.key}: Go openapi.yaml security 与 auth_required={contract.auth_required} 不一致"
        )
    expected_permission = contract.permissions[0] if contract.permissions else ""
    if operation.get("permission") != expected_permission:
        issues.append(
            f"{contract.key}: Go openapi.yaml x-permission-code="
            f"{operation.get('permission')!r}，期望 {expected_permission!r}"
        )
    if operation.get("contract_key") != contract.key:
        issues.append(
            f"{contract.key}: Go openapi.yaml x-contract-key={operation.get('contract_key')!r} 不一致"
        )
    return issues


def validate_go_openapi_bidirectional(
    contracts: tuple[EndpointContract, ...],
    operations: dict[tuple[str, str], dict[str, object]],
    allowed_contract_keys: set[str] | frozenset[str] = frozenset(),
) -> list[str]:
    """断言 Go openapi.yaml 与关键端点目录双向一致且操作元数据完整唯一。"""
    issues: list[str] = []
    contract_keys = {contract.key for contract in contracts}
    known_contract_keys = contract_keys | set(allowed_contract_keys)
    seen_operation_ids: dict[str, tuple[str, str]] = {}
    seen_contract_keys: dict[str, tuple[str, str]] = {}
    for (method, path), operation in sorted(operations.items()):
        location = (method, path)
        operation_id = str(operation.get("operation_id") or "").strip()
        if not operation_id:
            issues.append(
                f"go-backend/openapi.yaml: {method} {path} 缺少 operationId"
            )
        elif operation_id in seen_operation_ids:
            previous = seen_operation_ids[operation_id]
            issues.append(
                f"go-backend/openapi.yaml: operationId {operation_id!r} 重复: "
                f"{previous[0]} {previous[1]} 与 {method} {path}"
            )
        else:
            seen_operation_ids[operation_id] = location

        contract_key = str(operation.get("contract_key") or "").strip()
        if contract_key:
            if contract_key not in known_contract_keys:
                issues.append(
                    f"go-backend/openapi.yaml: {method} {path} 引用未知 "
                    f"x-contract-key {contract_key!r}"
                )
            elif contract_key in seen_contract_keys:
                previous = seen_contract_keys[contract_key]
                issues.append(
                    f"go-backend/openapi.yaml: x-contract-key {contract_key!r} 重复: "
                    f"{previous[0]} {previous[1]} 与 {method} {path}"
                )
            else:
                seen_contract_keys[contract_key] = location

        if not operation.get("responses"):
            issues.append(
                f"go-backend/openapi.yaml: {method} {path} 缺少非空 responses 定义"
            )
    missing_keys = sorted(contract_keys - set(seen_contract_keys))
    if missing_keys:
        issues.append(
            "go-backend/openapi.yaml: 缺少关键端点 x-contract-key 覆盖 "
            f"{missing_keys}"
        )
    if len(operations) < len(contracts):
        issues.append(
            "go-backend/openapi.yaml: 操作数量少于关键端点契约数量 "
            f"{len(operations)} < {len(contracts)}"
        )
    return issues


def validate_django_oauth_route(
    contract: EndpointContract,
    route: str,
    routes: dict[str, object],
) -> list[str]:
    """校验 Django OAuth 显式 path 路由。"""
    oauth_routes = routes["oauth_explicit"]
    route_tail = route.removeprefix("oauth/")
    if route_tail in oauth_routes:
        return []
    return [f"{contract.key}: Django OAuth URLConf 未覆盖路径 {route_tail!r}"]


def validate_django_information_route(
    contract: EndpointContract,
    route: str,
    routes: dict[str, object],
) -> list[str]:
    """校验 Django information 显式 path 路由。"""
    route_tail = route.removeprefix("information/")
    if route_tail in routes["information_explicit"]:
        return []
    return [f"{contract.key}: Django information URLConf 未覆盖路径 {route_tail!r}"]


def validate_django_system_route(
    contract: EndpointContract,
    route: str,
    routes: dict[str, object],
) -> list[str]:
    """校验 Django system URLConf、AdminRouter 或 detail action 路由。"""
    route_tail = route.removeprefix("system/")
    normalized_tail = route_tail.rstrip("/")
    segments = [segment for segment in normalized_tail.split("/") if segment]
    if not segments:
        return [f"{contract.key}: Django system 路由路径为空"]

    resource = segments[0]
    if is_django_router_crud_route(resource, segments, routes):
        return []
    if normalized_tail in routes["system_explicit"]:
        return []
    if is_django_detail_action_route(resource, segments, routes):
        return []
    return [f"{contract.key}: Django system URLConf 未覆盖路径 {route_tail!r}"]


def validate_django_files_route(
    contract: EndpointContract,
    route: str,
    routes: dict[str, object],
) -> list[str]:
    """校验 Django files 显式 path 路由。"""
    route_tail = route.removeprefix("files/") if route != "files" else ""
    if route_tail in routes["files_explicit"]:
        return []
    return [f"{contract.key}: Django files URLConf 未覆盖路径 {route_tail!r}"]


def is_django_router_crud_route(
    resource: str,
    segments: list[str],
    routes: dict[str, object],
) -> bool:
    """判断路径是否由 AdminRouter 的列表、详情或批量删除路由覆盖。"""
    registered = routes["system_router_resources"]
    if resource not in registered:
        return False
    if len(segments) == 1:
        return True
    if len(segments) == 2 and is_placeholder(segments[1]):
        return True
    return False


def is_django_detail_action_route(
    resource: str,
    segments: list[str],
    routes: dict[str, object],
) -> bool:
    """判断路径是否由 DRF detail @action 动态路由覆盖。"""
    if len(segments) != 3 or not is_placeholder(segments[1]):
        return False
    action_key = (resource, segments[2])
    return action_key in routes["system_detail_actions"]


def load_django_routes(root: Path) -> dict[str, object]:
    """读取 Django OAuth/information/system/files 路由注册信息。"""
    oauth_text = read_text(root / "backend/drf_admin/apps/oauth/urls.py")
    information_text = read_text(root / "backend/drf_admin/apps/information/urls.py")
    system_text = read_text(root / "backend/drf_admin/apps/system/urls.py")
    files_text = read_text(root / "backend/drf_admin/apps/files/urls.py")
    role_view_text = read_text(root / "backend/drf_admin/apps/system/views/roles.py")
    return {
        "oauth_explicit": extract_django_path_routes(oauth_text),
        "information_explicit": extract_django_path_routes(information_text),
        "system_explicit": extract_django_path_routes(system_text),
        "files_explicit": extract_django_path_routes(files_text),
        "system_router_resources": extract_django_router_resources(system_text),
        "system_detail_actions": extract_django_detail_actions(role_view_text, resource="roles"),
    }


def load_go_routes(root: Path) -> dict[tuple[str, str], dict[str, object]]:
    """读取 Go openapi.yaml 的真实业务操作元数据。"""
    path = root / GO_OPENAPI_PATH
    if not path.is_file():
        return {}
    return extract_go_openapi_operations(read_text(path))


def extract_go_openapi_operations(text: str) -> dict[tuple[str, str], dict[str, object]]:
    """解析生成格式稳定的 openapi.yaml，提取 method/path 操作与扩展字段。"""
    operations: dict[tuple[str, str], dict[str, object]] = {}
    current_path: str | None = None
    current_key: tuple[str, str] | None = None
    in_paths = False
    lines = text.splitlines()
    for index, raw_line in enumerate(lines):
        line = raw_line.rstrip()
        stripped = line.strip()
        if not in_paths:
            if stripped == "paths:":
                in_paths = True
            continue
        if not stripped:
            continue
        indent = len(line) - len(line.lstrip(" "))
        if indent == 0:
            in_paths = False
            continue
        if indent == 2 and stripped.endswith(":"):
            current_path = stripped[:-1].strip().strip("'\"")
            current_key = None
            continue
        if indent == 4 and current_path is not None:
            method = stripped[:-1] if stripped.endswith(":") else ""
            if method.lower() in GO_OPENAPI_METHODS:
                current_key = (method.upper(), current_path)
                operations[current_key] = {
                    "operation_id": "",
                    "permission": "",
                    "contract_key": "",
                    "security": False,
                    "responses": False,
                }
            else:
                current_key = None
            continue
        if current_key is None or indent < 6:
            continue
        operation = operations[current_key]
        if stripped.startswith("operationId:"):
            operation["operation_id"] = parse_quoted_value(stripped.split(":", 1)[1])
        elif stripped.startswith("x-permission-code:"):
            operation["permission"] = parse_quoted_value(stripped.split(":", 1)[1])
        elif stripped.startswith("x-contract-key:"):
            operation["contract_key"] = parse_quoted_value(stripped.split(":", 1)[1])
        elif stripped == "security: []":
            operation["security"] = False
        elif stripped == "security:":
            operation["security"] = True
        elif stripped.startswith("responses:"):
            tail = stripped.split(":", 1)[1].strip()
            if tail:
                operation["responses"] = tail not in {"{}", "null", "~"}
            else:
                has_responses = False
                for next_line in lines[index + 1 :]:
                    next_stripped = next_line.strip()
                    if not next_stripped:
                        continue
                    next_indent = len(next_line) - len(next_line.lstrip(" "))
                    has_responses = next_indent > indent
                    break
                operation["responses"] = has_responses
    return operations


def parse_quoted_value(raw: str) -> str:
    """解析 YAML 标量值与双引号字符串。"""
    value = raw.strip()
    if len(value) >= 2 and value[0] == value[-1] and value[0] in {'"', "'"}:
        return value[1:-1]
    return value


def extract_django_path_routes(text: str) -> set[str]:
    """从 Django urls.py 文本中提取 path('...') 路由并统一占位符。"""
    routes: set[str] = set()
    for match in re.finditer(r"path\('([^']*)'", text):
        route = normalize_django_path(match.group(1))
        routes.add(route)
        if route.startswith("notices/") and "{ids}" in route:
            routes.add(route.replace("{ids}", "{id}"))
    return routes


def extract_django_router_resources(text: str) -> set[str]:
    """从 AdminRouter.register 调用中提取资源前缀。"""
    return set(re.findall(r"router\.register\(r'([^']+)'", text))


def extract_django_detail_actions(text: str, resource: str) -> set[tuple[str, str]]:
    """从 DRF @action(detail=True, url_path='...') 中提取 detail action。"""
    actions: set[tuple[str, str]] = set()
    pattern = r"@action\(\s*detail=True,\s*methods=\[[^\]]+\],\s*url_path='([^']+)'"
    for match in re.finditer(pattern, text):
        actions.add((resource, match.group(1)))
    return actions


def normalize_django_path(route: str) -> str:
    """把 Django path converter 统一成端点契约的占位符风格。"""
    route = re.sub(r"<(?:int|str):pk>", "{id}", route)
    route = re.sub(r"<(?:int|str):id>", "{id}", route)
    route = re.sub(r"<str:ids>", "{ids}", route)
    route = re.sub(r"<int:days>", "{days}", route)
    return route.rstrip("/")


def normalized_contract_route(contract: EndpointContract) -> str:
    """去掉 /api/v1 前缀并统一路径尾部斜杠。"""
    return contract.path.removeprefix("/api/v1/").rstrip("/")


def is_placeholder(segment: str) -> bool:
    """判断路径片段是否为端点契约占位符。"""
    return segment.startswith("{") and segment.endswith("}")


def load_endpoint_contracts(root: Path) -> tuple[EndpointContract, ...]:
    """从仓库根目录加载端点契约目录。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_contracts import (
        assert_endpoint_contract_catalog,
        iter_critical_endpoint_contracts,
    )

    assert_endpoint_contract_catalog()
    return iter_critical_endpoint_contracts()


def load_capability_contracts(root: Path):
    """从仓库根目录加载单后端 API 能力边界契约。"""
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.api_capability_contracts import (
        assert_api_capability_contract_catalog,
        iter_api_capability_contracts,
    )

    assert_api_capability_contract_catalog()
    return iter_api_capability_contracts()


def read_text(path: Path) -> str:
    """按仓库约定读取 UTF-8 文本。"""
    return path.read_text(encoding="utf-8")
