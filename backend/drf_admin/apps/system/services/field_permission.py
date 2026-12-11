# -*- coding: utf-8 -*-
"""字段读取权限与脱敏规则。"""

from collections.abc import Collection
from typing import Any

from drf_admin.utils.permissions import RBACPermission

USER_FIELD_PLAIN_PERMISSION = "system:users:field:plain"
USER_FIELD_WRITE_PERMISSION = "system:users:field:write"
LOG_FIELD_PLAIN_PERMISSION = "system:logs:field:plain"
NOTICE_TARGET_WRITE_PERMISSION = "system:notices:target:write"
NOTICE_TARGET_PLAIN_PERMISSION = "system:notices:target:plain"
NOTICE_CONTENT_PLAIN_PERMISSION = "system:notices:content:plain"
MASKED_TEXT = "[已脱敏]"

_LOG_CONTEXT_VALUE_KEYS = ("body", "query", "pathParams", "path_params")
_SAFE_LOG_CONTEXT_HEADERS = frozenset({"content-type", "accept", "user-agent", "x-request-id"})


def resolve_fresh_user_permissions(user) -> frozenset[str]:
    """读取一次操作者最新权限快照，供同批序列化复用。"""
    if user is None or not getattr(user, "is_authenticated", False):
        return frozenset()
    if getattr(user, "is_superuser", False):
        return frozenset()
    return frozenset(RBACPermission.get_user_permissions(user, fresh=True))


def can_view_plain_fields(
    user,
    permission_code: str,
    *,
    permissions: Collection[str] | None = None,
) -> bool:
    """判断当前用户是否可以查看指定资源的敏感字段原文。"""
    if user is None or not getattr(user, "is_authenticated", False):
        return False
    if getattr(user, "is_superuser", False):
        return True
    if permissions is not None:
        return permission_code in permissions
    return permission_code in RBACPermission.get_user_permissions(user, fresh=True)


def can_write_sensitive_user_fields(user) -> bool:
    """判断当前用户是否可以写入用户敏感字段。"""
    if user is None or not getattr(user, "is_authenticated", False):
        return False
    if getattr(user, "is_superuser", False):
        return True
    return USER_FIELD_WRITE_PERMISSION in RBACPermission.get_user_permissions(user, fresh=True)


def can_write_notice_target_fields(user) -> bool:
    """判断当前用户是否可以写入通知指定用户目标字段。"""
    if user is None or not getattr(user, "is_authenticated", False):
        return False
    if getattr(user, "is_superuser", False):
        return True
    return NOTICE_TARGET_WRITE_PERMISSION in RBACPermission.get_user_permissions(user, fresh=True)


def has_sensitive_user_write(attrs: dict[str, Any]) -> bool:
    """判断请求是否显式写入了非空用户敏感字段。"""
    return any(attrs.get(field) not in (None, "") for field in ("mobile", "email"))


def has_notice_target_write(attrs: dict[str, Any]) -> bool:
    """判断请求是否显式写入了非空通知指定用户目标字段。"""
    target_user_ids = attrs.get("target_user_ids")
    return target_user_ids not in (None, "", [])


def mask_mobile(value: str | None) -> str | None:
    """手机号保留前三后四，中间脱敏。"""
    if not value:
        return value
    if len(value) < 7:
        return MASKED_TEXT
    return f"{value[:3]}****{value[-4:]}"


def mask_email(value: str | None) -> str | None:
    """邮箱保留首字符和域名，用户名其余部分脱敏。"""
    if not value:
        return value
    local, separator, domain = value.partition("@")
    if not separator or not local:
        return MASKED_TEXT
    return f"{local[0]}{'*' * max(len(local) - 1, 1)}@{domain}"


def mask_ip(value: str | None) -> str | None:
    """IPv4 保留前三段，最后一段脱敏。"""
    if not value:
        return value
    parts = value.split(".")
    if len(parts) != 4 or any(part == "" for part in parts):
        return MASKED_TEXT
    return ".".join([*parts[:3], "*"])


def mask_payload(value: str | None) -> str | None:
    """日志请求体和响应体统一隐藏，避免泄露 token、密码等内容。"""
    return MASKED_TEXT if value else value


def apply_user_field_permissions(
    data: dict[str, Any],
    user,
    *,
    permissions: Collection[str] | None = None,
) -> dict[str, Any]:
    """按用户字段读取权限处理用户输出数据。"""
    if can_view_plain_fields(
        user,
        USER_FIELD_PLAIN_PERMISSION,
        permissions=permissions,
    ):
        return data
    data["mobile"] = mask_mobile(data.get("mobile"))
    data["email"] = mask_email(data.get("email"))
    return data


def apply_log_field_permissions(
    data: dict[str, Any],
    user,
    *,
    permissions: Collection[str] | None = None,
) -> dict[str, Any]:
    """按日志字段读取权限处理操作日志输出数据。"""
    if can_view_plain_fields(
        user,
        LOG_FIELD_PLAIN_PERMISSION,
        permissions=permissions,
    ):
        return data
    data["request_body"] = mask_payload(data.get("request_body"))
    data["response_body"] = mask_payload(data.get("response_body"))
    data["ip"] = mask_ip(data.get("ip"))
    data["request_context"] = mask_log_request_context(data.get("request_context"))
    return data


def mask_log_request_context(value: Any) -> dict[str, Any]:
    """隐藏结构化请求中的可逆输入值，保留审计定位所需元数据。"""
    if not isinstance(value, dict):
        return {}
    context = dict(value)
    for key in _LOG_CONTEXT_VALUE_KEYS:
        if context.get(key) not in (None, "", {}, []):
            context[key] = MASKED_TEXT

    headers = context.get("selectedHeaders")
    if isinstance(headers, dict):
        context["selectedHeaders"] = {
            key: header_value if key.lower() in _SAFE_LOG_CONTEXT_HEADERS else MASKED_TEXT
            for key, header_value in headers.items()
        }
    return context


def apply_notice_field_permissions(
    data: dict[str, Any],
    user,
    mask_content: bool = False,
    *,
    permissions: Collection[str] | None = None,
) -> dict[str, Any]:
    """按通知字段读取权限处理通知输出数据。"""
    # 需要同时判断目标与正文两个权限码时，先取一次快照复用。
    if permissions is None and mask_content:
        permissions = resolve_fresh_user_permissions(user)
    if can_view_plain_fields(
        user,
        NOTICE_TARGET_PLAIN_PERMISSION,
        permissions=permissions,
    ):
        target_user_ids = data.get("target_user_ids", [])
    else:
        target_user_ids = []
    data["target_user_ids"] = target_user_ids
    if mask_content and not can_view_plain_fields(
        user,
        NOTICE_CONTENT_PLAIN_PERMISSION,
        permissions=permissions,
    ):
        data["content"] = MASKED_TEXT if data.get("content") else data.get("content")
    return data
