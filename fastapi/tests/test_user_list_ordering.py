"""用户列表默认排序：正常账号在前，禁用账号在后，同状态按 ID 升序。"""

import uuid

import pytest

from app.core.security import get_password_hash
from app.db.models.oauth import Users
from app.services.system.user_service import user_service


async def create_user(*, is_active: int) -> Users:
    return await Users.create(
        username=f"order_{uuid.uuid4().hex[:8]}",
        password=get_password_hash("test123"),
        name=f"排序用户 {uuid.uuid4().hex[:4]}",
        is_active=is_active,
    )


@pytest.mark.asyncio
async def test_default_ordering_puts_inactive_users_last_and_orders_by_id(db):
    """默认排序按 -is_active, id，禁用账号沉底。"""
    inactive_ids = [(await create_user(is_active=0)).id for _ in range(3)]
    active_ids = [(await create_user(is_active=1)).id for _ in range(9)]

    result = await user_service.get_page(page=1, page_size=100)
    ids = [user.id for user in result.list]

    active_part = [user_id for user_id in ids if user_id in active_ids]
    inactive_part = [user_id for user_id in ids if user_id in inactive_ids]
    assert active_part == sorted(active_ids)
    assert inactive_part == sorted(inactive_ids)
    assert max(ids.index(user_id) for user_id in active_ids) < min(
        ids.index(user_id) for user_id in inactive_ids
    )


@pytest.mark.asyncio
async def test_pagination_keeps_default_order_without_duplicates_or_gaps(db):
    """跨页分页在默认排序下无重复、无遗漏。"""
    for _ in range(3):
        await create_user(is_active=0)
    for _ in range(9):
        await create_user(is_active=1)

    full = await user_service.get_page(page=1, page_size=100)
    full_ids = [user.id for user in full.list]

    paged_ids: list[int] = []
    page_size = 5
    total_pages = (full.total + page_size - 1) // page_size
    for page in range(1, total_pages + 1):
        result = await user_service.get_page(page=page, page_size=page_size)
        assert result.total == full.total
        paged_ids.extend(user.id for user in result.list)

    assert len(paged_ids) == len(set(paged_ids))
    assert paged_ids == full_ids


@pytest.mark.asyncio
async def test_explicit_id_ordering_overrides_default(db):
    """显式 ordering=id / -id 覆盖默认排序。"""
    for is_active in (0, 1):
        for _ in range(4):
            await create_user(is_active=is_active)

    ascending = await user_service.get_page(page=1, page_size=100, ordering="id")
    ascending_ids = [user.id for user in ascending.list]
    assert ascending_ids == sorted(ascending_ids)

    descending = await user_service.get_page(page=1, page_size=100, ordering="-id")
    descending_ids = [user.id for user in descending.list]
    assert descending_ids == sorted(descending_ids, reverse=True)
