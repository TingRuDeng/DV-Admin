"""列表与详情字段权限查询去重回归测试。"""

import uuid

import pytest

from app.core.cache import cache_service
from app.db.models import oauth_user_access
from app.db.models.oauth import Users
from app.db.models.system import Notices, Permissions, Roles
from app.services.system.field_permission import (
    NOTICE_CONTENT_PLAIN_PERMISSION,
    NOTICE_TARGET_PLAIN_PERMISSION,
    USER_FIELD_PLAIN_PERMISSION,
)
from app.services.system.notice_service import notice_service
from app.services.system.user_service import user_service

USER_PAGE_SIZE = 20
LIST_ROWS = 15


@pytest.fixture
async def list_permission_context(db):
    """构造带字段读取权限的非超管操作人及用户、通知列表数据。"""
    suffix = uuid.uuid4().hex[:8]
    role = await Roles.create(
        name=f"列表字段权限角色_{suffix}",
        code=f"list_field_{suffix}",
        status=1,
        data_scope=Roles.DATA_SCOPE_ALL,
    )
    plain_permission = None
    for code in (
        "system:users:query",
        USER_FIELD_PLAIN_PERMISSION,
        "system:notices:query",
        NOTICE_TARGET_PLAIN_PERMISSION,
        NOTICE_CONTENT_PLAIN_PERMISSION,
    ):
        permission = await Permissions.create(name=code, type="BUTTON", perm=code)
        await role.permissions.add(permission)
        if code == USER_FIELD_PLAIN_PERMISSION:
            plain_permission = permission

    operator = await Users.create(
        username=f"list_operator_{suffix}",
        password="admin123",
        name="列表字段权限操作人",
        is_active=1,
    )
    await operator.roles.add(role)

    users = []
    for index in range(LIST_ROWS):
        user = await Users.create(
            username=f"list_target_{suffix}_{index}",
            password="admin123",
            name=f"列表用户{index}",
            email=f"u{index}@example.com",
            mobile=f"1390000{index:04d}",
            is_active=1,
        )
        users.append(user)

    notices = []
    for index in range(LIST_ROWS):
        notice = await Notices.create(
            title=f"列表通知_{suffix}_{index}",
            content=f"通知正文{index}",
            target_type=2,
            target_user_ids=[users[index].id],
            publisher_id=operator.id,
            publisher_name=operator.username,
            publish_status=0,
        )
        notices.append(notice)

    return {
        "operator": operator,
        "role": role,
        "plain_permission": plain_permission,
        "users": users,
        "notices": notices,
    }


def count_permission_reads(monkeypatch):
    """包装真实权限查询与缓存写入，记录每次调用。"""
    fresh_flags: list[bool] = []
    cache_writes: list[str] = []
    original_get_user_permissions = oauth_user_access.get_user_permissions
    original_cache_set = cache_service.set

    async def counting_get_user_permissions(user, *, fresh=False):
        fresh_flags.append(fresh)
        return await original_get_user_permissions(user, fresh=fresh)

    async def counting_cache_set(key, value, ttl=None):
        cache_writes.append(key)
        return await original_cache_set(key, value, ttl)

    monkeypatch.setattr(
        oauth_user_access,
        "get_user_permissions",
        counting_get_user_permissions,
    )
    monkeypatch.setattr(cache_service, "set", counting_cache_set)
    return fresh_flags, cache_writes


async def test_user_page_reads_permission_once_and_revoke_applies_immediately(
    list_permission_context,
    monkeypatch,
):
    """整页序列化只读一次权限，撤权后下一次调用立即脱敏。"""
    operator = list_permission_context["operator"]
    role = list_permission_context["role"]
    plain_permission = list_permission_context["plain_permission"]
    target = list_permission_context["users"][0]
    fresh_flags, cache_writes = count_permission_reads(monkeypatch)

    first_page = await user_service.get_page(
        page=1,
        page_size=USER_PAGE_SIZE,
        current_user=operator,
    )

    assert fresh_flags == [True]
    assert len(cache_writes) == 1
    serialized = next(item for item in first_page.list if item.id == target.id)
    assert serialized.email == "u0@example.com"
    assert serialized.mobile == "13900000000"

    await role.permissions.remove(plain_permission)
    fresh_flags.clear()
    cache_writes.clear()

    second_page = await user_service.get_page(
        page=1,
        page_size=USER_PAGE_SIZE,
        current_user=operator,
    )

    assert fresh_flags == [True]
    assert len(cache_writes) == 1
    serialized = next(item for item in second_page.list if item.id == target.id)
    assert serialized.email == "u*@example.com"
    assert serialized.mobile == "139****0000"


async def test_user_page_empty_result_reads_permission_zero(
    list_permission_context,
    monkeypatch,
):
    """空用户结果页不触发字段权限查询或缓存写入。"""
    operator = list_permission_context["operator"]
    fresh_flags, cache_writes = count_permission_reads(monkeypatch)

    page = await user_service.get_page(
        page=1,
        page_size=USER_PAGE_SIZE,
        search=f"不存在的用户_{uuid.uuid4().hex}",
        current_user=operator,
    )

    assert page.list == []
    assert page.total == 0
    assert fresh_flags == []
    assert cache_writes == []


async def test_notice_page_and_form_read_permission_once_and_empty_page_reads_zero(
    list_permission_context,
    monkeypatch,
):
    """通知列表与表单各读一次权限，空结果页不读权限。"""
    operator = list_permission_context["operator"]
    notice = list_permission_context["notices"][0]
    fresh_flags, cache_writes = count_permission_reads(monkeypatch)

    page = await notice_service.get_page(
        page_num=1,
        page_size=USER_PAGE_SIZE,
        current_user=operator,
    )

    assert page.total == LIST_ROWS
    assert fresh_flags == [True]
    assert len(cache_writes) == 1
    serialized = next(item for item in page.list if item.id == notice.id)
    assert serialized.target_user_ids == [list_permission_context["users"][0].id]
    assert serialized.content == "通知正文0"

    fresh_flags.clear()
    cache_writes.clear()
    form = await notice_service.get_form(notice.id, current_user=operator)

    assert fresh_flags == [True]
    assert len(cache_writes) == 1
    assert form.target_user_ids == [list_permission_context["users"][0].id]
    assert form.content == "通知正文0"

    fresh_flags.clear()
    cache_writes.clear()
    empty_page = await notice_service.get_page(
        page_num=1,
        page_size=USER_PAGE_SIZE,
        title=f"不存在的通知_{uuid.uuid4().hex}",
        current_user=operator,
    )

    assert empty_page.list == []
    assert empty_page.total == 0
    assert fresh_flags == []
    assert cache_writes == []


async def test_user_form_fetches_roles_only_once(
    list_permission_context,
    monkeypatch,
):
    """用户表单详情复用基础序列化已加载的角色，不再二次预取。"""
    operator = list_permission_context["operator"]
    target = list_permission_context["users"][0]
    original_fetch_related = Users.fetch_related
    fetch_calls: list[list[str]] = []

    async def counting_fetch_related(self, *related, **kwargs):
        fetch_calls.append((self.id, list(related)))
        return await original_fetch_related(self, *related, **kwargs)

    monkeypatch.setattr(Users, "fetch_related", counting_fetch_related)

    form = await user_service.get_form(target.id, current_user=operator)

    assert form.id == target.id
    assert form.roles == []
    assert [related for user_id, related in fetch_calls if user_id == target.id] == [["roles"]]
