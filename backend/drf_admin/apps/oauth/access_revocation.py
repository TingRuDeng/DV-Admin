"""Access Token 撤销状态存储；生产模式故障时 fail-closed 返回 503。"""

import time

from django.conf import settings
from django.core.cache import cache
from django_redis import get_redis_connection
from rest_framework.exceptions import APIException

from drf_admin.apps.oauth import login_throttle

REVOKED_KEY_PREFIX = "dvadmin:access:revoked:"
_REDIS_ERRORS = (*login_throttle.REDIS_ERRORS, ValueError)


class AccessRevocationUnavailable(APIException):
    status_code = 503
    default_detail = "认证状态存储暂不可用，请稍后重试"


def _revocation_key(token) -> str:
    return f"{REVOKED_KEY_PREFIX}{token['jti']}"


def _use_locmem() -> bool:
    return bool(getattr(settings, "ACCESS_REVOCATION_USE_LOCMEM", False))


def is_access_revoked(token) -> bool:
    key = _revocation_key(token)
    if _use_locmem():
        return bool(cache.get(key))
    try:
        return bool(get_redis_connection("default").exists(key))
    except _REDIS_ERRORS as error:
        raise AccessRevocationUnavailable() from error


def revoke_access(token) -> None:
    key = _revocation_key(token)
    exp = int(token["exp"])
    now = time.time()
    if exp <= now:
        return
    if _use_locmem():
        # LocMem 的 cache.set 返回 None，不能用返回值判断是否写入成功。
        cache.set(key, 1, timeout=exp - now)
        return
    try:
        get_redis_connection("default").set(key, 1, exat=exp)
    except _REDIS_ERRORS as error:
        raise AccessRevocationUnavailable() from error
