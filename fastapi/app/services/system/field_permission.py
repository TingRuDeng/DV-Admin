"""字段读取权限与脱敏规则。"""

from typing import Any

from app.db.models.oauth import Users

USER_FIELD_PLAIN_PERMISSION = "system:users:field:plain"
USER_FIELD_WRITE_PERMISSION = "system:users:field:write"
LOG_FIELD_PLAIN_PERMISSION = "system:logs:field:plain"
NOTICE_TARGET_WRITE_PERMISSION = "system:notices:target:write"
NOTICE_TARGET_PLAIN_PERMISSION = "system:notices:target:plain"
NOTICE_CONTENT_PLAIN_PERMISSION = "system:notices:content:plain"
MASKED_TEXT = "[已脱敏]"

_LOG_CONTEXT_VALUE_KEYS = ("body", "query", "pathParams", "path_params")
_SAFE_LOG_CONTEXT_HEADERS = frozenset({"content-type", "accept", "user-agent", "x-request-id"})


async def can_view_plain_fields(
    user: Users | None,
    permission_code: str,
    default_when_anonymous: bool = True,
) -> bool:
    """判断当前用户是否可以查看指定资源的敏感字段原文。"""
    if user is None:
        return default_when_anonymous
    if user.is_superuser:
        return True
    permissions = await user.get_permissions(fresh=True)
    return permission_code in permissions


async def can_write_sensitive_user_fields(
    user: Users | None,
    default_when_anonymous: bool = True,
) -> bool:
    """判断当前用户是否可以写入用户敏感字段。"""
    if user is None:
        return default_when_anonymous
    if user.is_superuser:
        return True
    permissions = await user.get_permissions(fresh=True)
    return USER_FIELD_WRITE_PERMISSION in permissions


async def can_write_notice_target_fields(
    user: Users | None,
    default_when_anonymous: bool = True,
) -> bool:
    """判断当前用户是否可以写入通知指定用户目标字段。"""
    if user is None:
        return default_when_anonymous
    if user.is_superuser:
        return True
    permissions = await user.get_permissions(fresh=True)
    return NOTICE_TARGET_WRITE_PERMISSION in permissions


async def can_view_notice_target_fields(
    user: Users | None,
    default_when_anonymous: bool = True,
) -> bool:
    """判断当前用户是否可以查看通知指定用户目标字段原文。"""
    return await can_view_plain_fields(
        user,
        NOTICE_TARGET_PLAIN_PERMISSION,
        default_when_anonymous=default_when_anonymous,
    )


async def can_view_notice_content_fields(
    user: Users | None,
    default_when_anonymous: bool = True,
) -> bool:
    """判断当前用户是否可以查看后台通知正文字段原文。"""
    return await can_view_plain_fields(
        user,
        NOTICE_CONTENT_PLAIN_PERMISSION,
        default_when_anonymous=default_when_anonymous,
    )


async def can_view_notice_admin_fields(
    user: Users | None,
    default_when_anonymous: bool = True,
) -> tuple[bool, bool]:
    """一次读取同时判定通知目标与正文的原文读取权限。"""
    if user is None:
        return default_when_anonymous, default_when_anonymous
    if user.is_superuser:
        return True, True
    permissions = set(await user.get_permissions(fresh=True))
    return (
        NOTICE_TARGET_PLAIN_PERMISSION in permissions,
        NOTICE_CONTENT_PLAIN_PERMISSION in permissions,
    )


def has_sensitive_user_write(email: str | None, mobile: str | None) -> bool:
    """判断请求是否显式写入了非空用户敏感字段。"""
    return any(value not in (None, "") for value in (email, mobile))


def has_notice_target_write(target_user_ids: list[int] | None) -> bool:
    """判断请求是否显式写入了非空通知指定用户目标字段。"""
    return target_user_ids not in (None, [])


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


def filter_notice_target_user_ids(
    target_user_ids: list[int] | None,
    can_view_plain: bool,
) -> list[int]:
    """按通知目标字段读取权限返回目标用户 ID。"""
    if can_view_plain:
        return list(target_user_ids or [])
    return []


def filter_notice_content(content: str, can_view_plain: bool) -> str:
    """按后台通知正文字段读取权限返回正文。"""
    if can_view_plain:
        return content
    return MASKED_TEXT if content else content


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
