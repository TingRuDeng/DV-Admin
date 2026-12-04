"""受限的 Host 白名单与受信代理协议还原 ASGI 中间件。"""

from __future__ import annotations

import ipaddress

from starlette.responses import PlainTextResponse
from starlette.types import ASGIApp, Receive, Scope, Send

from app.core.config import settings

INVALID_HOST_RESPONSE = "Invalid host header"
WEBSOCKET_POLICY_VIOLATION = 1008


def _header_values(scope: Scope, name: bytes) -> list[str]:
    """按小写头名读取 ASGI 头，保留重复头的全部值。"""
    return [
        value.decode("latin-1")
        for key, value in scope.get("headers", [])
        if key.lower() == name
    ]


def _validate_port(port: str) -> None:
    if not port.isdigit():
        raise ValueError("invalid port")
    if not 1 <= int(port) <= 65535:
        raise ValueError("invalid port")


def _parse_host(value: str) -> tuple[str, str]:
    """解析 Host 头为 IP 或域名；拒绝空白和分隔符注入。"""
    if not value or any(character.isspace() for character in value):
        raise ValueError("invalid host")
    if any(character in value for character in "@/\\*"):
        raise ValueError("invalid host")

    if value.startswith("["):
        end = value.find("]")
        if end < 0:
            raise ValueError("invalid host")
        literal = value[1:end]
        rest = value[end + 1 :]
        if rest:
            if not rest.startswith(":"):
                raise ValueError("invalid host")
            _validate_port(rest[1:])
        try:
            ipv6_address = ipaddress.IPv6Address(literal)
        except ValueError as error:
            raise ValueError("invalid host") from error
        return "ip", ipv6_address.compressed

    if value.count(":") > 1:
        raise ValueError("invalid host")
    hostname, separator, port = value.partition(":")
    if separator:
        _validate_port(port)
    hostname = hostname.rstrip(".").lower()
    if not hostname:
        raise ValueError("invalid host")
    try:
        address = ipaddress.ip_address(hostname)
    except ValueError:
        return "domain", hostname
    return "ip", address.compressed


def _host_matches(kind: str, host: str, allowed_hosts: list[str]) -> bool:
    """匹配精确 Host、IPv4/IPv6 以及 .example.com / *.example.com 子域。"""
    if kind == "ip":
        for entry in allowed_hosts:
            candidate = entry.strip()
            if candidate.startswith("[") and candidate.endswith("]"):
                candidate = candidate[1:-1]
            try:
                address = ipaddress.ip_address(candidate)
            except ValueError:
                continue
            if address.compressed == host:
                return True
        return False

    for entry in allowed_hosts:
        candidate = entry.lower().rstrip(".")
        if candidate.startswith("*."):
            candidate = candidate[1:]
        if candidate.startswith("."):
            if len(host) > len(candidate) and host.endswith(candidate):
                return True
        elif candidate == host:
            return True
    return False


def _trusted_networks(
    raw_value: str,
) -> list[ipaddress.IPv4Network | ipaddress.IPv6Network]:
    """解析逗号分隔的受信代理 IP/CIDR，非法项忽略。"""
    networks: list[ipaddress.IPv4Network | ipaddress.IPv6Network] = []
    for item in raw_value.split(","):
        item = item.strip()
        if not item:
            continue
        try:
            networks.append(ipaddress.ip_network(item, strict=False))
        except ValueError:
            continue
    return networks


def _client_is_trusted(
    scope: Scope, networks: list[ipaddress.IPv4Network | ipaddress.IPv6Network]
) -> bool:
    client = scope.get("client")
    if not client or not networks:
        return False
    try:
        address = ipaddress.ip_address(client[0])
    except ValueError:
        return False
    return any(address in network for network in networks)


class TrustedHostMiddleware:
    """严格校验 Host 头，不使用 Starlette 自带实现。"""

    def __init__(self, app: ASGIApp) -> None:
        self.app = app

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] not in {"http", "websocket"}:
            await self.app(scope, receive, send)
            return

        allowed_hosts = settings.allowed_hosts
        if "*" in allowed_hosts:
            await self.app(scope, receive, send)
            return

        host_values = _header_values(scope, b"host")
        valid = False
        if len(host_values) == 1 and host_values[0]:
            try:
                kind, host = _parse_host(host_values[0])
            except ValueError:
                valid = False
            else:
                valid = _host_matches(kind, host, allowed_hosts)

        if not valid:
            if scope["type"] == "http":
                response = PlainTextResponse(INVALID_HOST_RESPONSE, status_code=400)
                await response(scope, receive, send)
            else:
                await send(
                    {"type": "websocket.close", "code": WEBSOCKET_POLICY_VIOLATION}
                )
            return

        await self.app(scope, receive, send)


class TrustedForwardedProtoMiddleware:
    """仅对受信代理采信 X-Forwarded-Proto，其余来源保持原协议。"""

    def __init__(self, app: ASGIApp) -> None:
        self.app = app

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] in {"http", "websocket"}:
            networks = _trusted_networks(settings.trusted_proxy_ips)
            if _client_is_trusted(scope, networks):
                values = _header_values(scope, b"x-forwarded-proto")
                if values:
                    proto = values[0].split(",", 1)[0].strip().lower()
                    if proto in {"http", "https"}:
                        if scope["type"] == "websocket":
                            scope["scheme"] = "wss" if proto == "https" else "ws"
                        else:
                            scope["scheme"] = proto
        await self.app(scope, receive, send)
