"""仅对受信代理还原请求协议，不全局信任 X-Forwarded-Proto。"""

from __future__ import annotations

import ipaddress
from collections.abc import Callable

from django.conf import settings
from django.http import HttpRequest, HttpResponse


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


def _trusted_proto(request: HttpRequest) -> str | None:
    """返回受信代理提供的 http/https，其他情况一律拒绝。"""
    networks = _trusted_networks(settings.TRUSTED_PROXY_IPS)
    if not networks:
        return None
    try:
        remote_address = ipaddress.ip_address(request.META.get("REMOTE_ADDR", ""))
    except ValueError:
        return None
    if not any(remote_address in network for network in networks):
        return None
    forwarded = request.META.get("HTTP_X_FORWARDED_PROTO", "")
    proto = forwarded.split(",", 1)[0].strip().lower()
    if proto not in {"http", "https"}:
        return None
    return proto


class TrustedForwardedProtoMiddleware:
    """在请求对象创建后、其他中间件读取 scheme 前还原协议。"""

    def __init__(self, get_response: Callable[[HttpRequest], HttpResponse]) -> None:
        self.get_response = get_response

    def __call__(self, request: HttpRequest) -> HttpResponse:
        proto = _trusted_proto(request)
        if proto:
            request.META["wsgi.url_scheme"] = proto
        return self.get_response(request)
