# -*- coding: utf-8 -*-
"""序列化器内操作者字段权限快照。"""

from drf_admin.apps.system.services.field_permission import (
    resolve_fresh_user_permissions,
)


class RequestFieldPermissionMixin:
    """在单个序列化器实例内复用一次操作者权限快照。

    DRF `many=True` 会为整页复用同一个 child 序列化器实例，快照只挂在
    该实例上，序列化结束即销毁；绝不缓存在用户或请求对象上。
    """

    _actor_permissions_key = None
    _actor_permissions_value = frozenset()

    def _get_actor_permissions(self, user):
        key = (id(user), getattr(user, "pk", None))
        if key != self._actor_permissions_key:
            self._actor_permissions_value = resolve_fresh_user_permissions(user)
            self._actor_permissions_key = key
        return self._actor_permissions_value
