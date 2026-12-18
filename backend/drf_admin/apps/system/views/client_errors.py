# -*- coding: utf-8 -*-
"""前端异常诊断受控上报：校验后仅写运行日志，不落业务表。"""

import json
import logging
import re
from collections.abc import Mapping

from rest_framework import serializers, status
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.throttling import ScopedRateThrottle
from rest_framework.views import APIView

from drf_admin.utils.request_id import get_request_id

CLIENT_ERROR_LOGGER_NAME = "client_error"
CLIENT_ERROR_KINDS = (
    "vue_error",
    "window_error",
    "unhandled_rejection",
    "chunk_error",
    "guard_error",
    "app_render_error",
)
MAX_MESSAGE_LENGTH = 500
MAX_PATH_LENGTH = 256
MAX_STACK_LENGTH = 2000
MAX_RECENT_ROUTES = 10
MAX_COMPONENT_LENGTH = 120
MAX_INFO_LENGTH = 120
MAX_USER_AGENT_LENGTH = 256

# 换行、控制字符与 Unicode 行分隔符都可能破坏单行日志结构。
_CONTROL_CHAR_PATTERN = re.compile(r"[\x00-\x1f\x7f\u2028\u2029]+")
# OAuth 回调 query 中的 code/state 仍需保护；自由文本里的 code/state 是常见排障文案。
_URL_QUERY_SENSITIVE_KEY_PATTERN = (
    r"(?:code|state|ticket|access[_-]?token|refresh[_-]?token|"
    r"password|passwd|secret|sessionid|csrf[_-]?token|api[_-]?key|"
    r"apikey|token)"
)
_FREE_TEXT_SENSITIVE_KEY_PATTERN = (
    r"(?:access[_-]?token|refresh[_-]?token|api[_-]?key|csrf[_-]?token|"
    r"authorization|set-cookie|cookie|password|passwd|secret|sessionid|"
    r"token|ticket|apikey)"
)
_SENSITIVE_HEADER_PATTERN = re.compile(
    r"(?i)(?P<prefix>(?<![A-Za-z0-9_-])(?:(?:Proxy-)?Authorization|Set-Cookie|Cookie)\s*[:=]\s*)[^\r\n]+"
)
_SENSITIVE_QUERY_PATTERN = re.compile(
    rf"""(?i)(?P<prefix>[?&]{_URL_QUERY_SENSITIVE_KEY_PATTERN}=)[^&#\s"',;<>\]\[{{}}\r\n]+"""
)
_SENSITIVE_PAIR_PATTERN = re.compile(
    rf"""(?i)(?P<prefix>(?<![A-Za-z0-9_])["']?{_FREE_TEXT_SENSITIVE_KEY_PATTERN}["']?\s*[:=]\s*["']?)[^&\s"',;<>\]\[{{}}\r\n]+"""
)
_BEARER_PATTERN = re.compile(r"(?i)(?P<prefix>\bBearer\s+)[A-Za-z0-9._~+/=-]+")
_JWT_PATTERN = re.compile(r"\beyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*")
_REDACTION_MASK = "******"


def _redact_sensitive_text(value: object) -> str:
    """脱敏错误文本中的嵌入式 Header、凭据键值与 JWT，覆盖任意日志字段。"""
    text = str(value or "")
    text = _SENSITIVE_HEADER_PATTERN.sub(
        lambda match: f"{match.group('prefix')}{_REDACTION_MASK}", text
    )
    text = _SENSITIVE_QUERY_PATTERN.sub(
        lambda match: f"{match.group('prefix')}{_REDACTION_MASK}", text
    )
    text = _BEARER_PATTERN.sub(
        lambda match: f"{match.group('prefix')}{_REDACTION_MASK}", text
    )
    text = _SENSITIVE_PAIR_PATTERN.sub(
        lambda match: f"{match.group('prefix')}{_REDACTION_MASK}", text
    )
    return _JWT_PATTERN.sub(_REDACTION_MASK, text)


def _clean_text(value: object, max_length: int | None = None) -> str:
    cleaned = _CONTROL_CHAR_PATTERN.sub(
        " ", _redact_sensitive_text(value)
    ).strip()
    if max_length is not None:
        return cleaned[:max_length]
    return cleaned


def _sanitize_path(value: object) -> str:
    """移除 query/hash，避免前端 URL 凭据随诊断日志出库。"""
    path = str(value or "").split("?", 1)[0].split("#", 1)[0]
    return _clean_text(path)


class ClientErrorReportSerializer(serializers.Serializer):
    """严格白名单 + 长度上限，拒绝超大或任意字段载荷。"""

    kind = serializers.ChoiceField(choices=CLIENT_ERROR_KINDS)
    message = serializers.CharField(
        max_length=MAX_MESSAGE_LENGTH,
        allow_blank=False,
        trim_whitespace=False,
    )
    path = serializers.CharField(required=False, allow_blank=True, trim_whitespace=False)
    stack = serializers.CharField(
        required=False,
        allow_blank=True,
        max_length=MAX_STACK_LENGTH,
        trim_whitespace=False,
    )
    recent_routes = serializers.ListField(
        child=serializers.CharField(allow_blank=True, trim_whitespace=False),
        required=False,
        allow_empty=True,
        max_length=MAX_RECENT_ROUTES,
    )
    component = serializers.CharField(
        required=False,
        allow_blank=True,
        max_length=MAX_COMPONENT_LENGTH,
        trim_whitespace=False,
    )
    info = serializers.CharField(
        required=False,
        allow_blank=True,
        max_length=MAX_INFO_LENGTH,
        trim_whitespace=False,
    )

    def to_internal_value(self, data):
        if not isinstance(data, Mapping):
            raise serializers.ValidationError({"non_field_errors": ["请求体必须是 JSON 对象"]})
        unknown_fields = sorted(set(data.keys()) - set(self.fields.keys()))
        if unknown_fields:
            raise serializers.ValidationError(
                {str(field): ["不支持的字段"] for field in unknown_fields}
            )
        type_errors = {}
        for field_name in ("kind", "message", "path", "stack", "component", "info"):
            if field_name in data and not isinstance(data[field_name], str):
                type_errors[field_name] = ["必须是字符串"]
        if "recent_routes" in data:
            recent_routes = data["recent_routes"]
            if not isinstance(recent_routes, list) or any(
                not isinstance(item, str) for item in recent_routes
            ):
                type_errors["recent_routes"] = ["必须是字符串列表"]
        if type_errors:
            raise serializers.ValidationError(type_errors)
        return super().to_internal_value(data)

    def validate_message(self, value):
        cleaned = _clean_text(value)
        if not cleaned:
            raise serializers.ValidationError("不能为空")
        return cleaned

    def validate_path(self, value):
        sanitized = _sanitize_path(value)
        if len(sanitized) > MAX_PATH_LENGTH:
            raise serializers.ValidationError(f"长度不能超过 {MAX_PATH_LENGTH} 个字符")
        return sanitized

    def validate_stack(self, value):
        return _clean_text(value)

    def validate_recent_routes(self, value):
        sanitized_routes = []
        for item in value:
            route = _sanitize_path(item)
            if len(route) > MAX_PATH_LENGTH:
                raise serializers.ValidationError(
                    f"每项长度不能超过 {MAX_PATH_LENGTH} 个字符"
                )
            sanitized_routes.append(route)
        return sanitized_routes

    def validate_component(self, value):
        return _clean_text(value)

    def validate_info(self, value):
        return _clean_text(value)


def _build_client_error_payload(request, validated_data: dict) -> dict:
    user = request.user
    user_agent = request.META.get("HTTP_USER_AGENT", "") or ""
    return {
        "kind": validated_data["kind"],
        "message": validated_data["message"],
        "path": validated_data.get("path", ""),
        "stack": validated_data.get("stack", ""),
        "recent_routes": validated_data.get("recent_routes", []),
        "component": validated_data.get("component", ""),
        "info": validated_data.get("info", ""),
        "user_id": getattr(user, "id", None),
        "username": str(getattr(user, "username", "") or ""),
        "request_id": get_request_id() or "",
        "user_agent": _clean_text(user_agent, MAX_USER_AGENT_LENGTH),
    }


class ClientErrorReportAPIView(APIView):
    """接收已登录用户的前端异常摘要，仅输出容器日志并返回 202。"""

    permission_classes = (IsAuthenticated,)
    throttle_classes = (ScopedRateThrottle,)
    throttle_scope = "client_error"

    def post(self, request):
        serializer = ClientErrorReportSerializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        payload = _build_client_error_payload(request, serializer.validated_data)
        # json.dumps 再次转义引号/控制字符，确保日志始终单行且可检索。
        payload_json = json.dumps(payload, ensure_ascii=False, separators=(",", ":"))
        logging.getLogger(CLIENT_ERROR_LOGGER_NAME).warning(
            "CLIENT_ERROR %s",
            payload_json,
        )
        return Response({"accepted": True}, status=status.HTTP_202_ACCEPTED)
