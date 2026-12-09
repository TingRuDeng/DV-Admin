"""用户列表拼音搜索与下拉选项 HTTP 契约。"""

import uuid

import pytest
import pytest_asyncio

from app.core.security import get_password_hash
from app.db.models.oauth import Users
from app.db.models.system import Departments, Permissions, Roles


@pytest_asyncio.fixture
async def pinyin_user(db):
    """登录账号与姓名拼音完全不同的目标用户。"""
    return await Users.create(
        username="employee017",
        password=get_password_hash("admin123"),
        name="张三",
        is_active=1,
    )


@pytest_asyncio.fixture
async def inactive_pinyin_user(db):
    """停用用户不得出现在下拉选项中。"""
    return await Users.create(
        username="inactive_employee",
        password=get_password_hash("admin123"),
        name="李四",
        is_active=0,
    )


@pytest_asyncio.fixture
async def scoped_login_users(db):
    """部门范围操作人与范围内外用户。"""
    visible_dept = await Departments.create(name="范围内部门", sort=1, status=1)
    hidden_dept = await Departments.create(name="范围外部门", sort=2, status=1)
    suffix = uuid.uuid4().hex[:8]
    role = await Roles.create(
        name=f"部门范围角色_{suffix}",
        code=f"dept_scope_{suffix}",
        status=1,
        data_scope=Roles.DATA_SCOPE_DEPT,
    )
    permission = await Permissions.create(
        name="system:users:query",
        type="BUTTON",
        perm="system:users:query",
    )
    await role.permissions.add(permission)
    operator = await Users.create(
        username=f"scope_operator_{suffix}",
        password=get_password_hash("admin123"),
        name="范围操作人",
        dept_id=visible_dept.id,
        is_active=1,
    )
    await operator.roles.add(role)
    visible_user = await Users.create(
        username=f"visible_user_{suffix}",
        password=get_password_hash("admin123"),
        name="范围内用户",
        dept_id=visible_dept.id,
        is_active=1,
    )
    hidden_user = await Users.create(
        username=f"hidden_user_{suffix}",
        password=get_password_hash("admin123"),
        name="范围外用户",
        dept_id=hidden_dept.id,
        is_active=1,
    )
    return {
        "operator": operator,
        "visible_user": visible_user,
        "hidden_user": hidden_user,
    }


def _search_usernames(auth_client, search):
    response = auth_client.get(
        "/api/v1/system/users/",
        params={"search": search, "pageSize": 100},
    )
    assert response.status_code == 200
    return {item["username"] for item in response.json()["data"]["list"]}


def test_search_matches_full_pinyin(auth_client, pinyin_user):
    assert "employee017" in _search_usernames(auth_client, "zhangsan")


def test_search_matches_pinyin_initials(auth_client, pinyin_user):
    assert "employee017" in _search_usernames(auth_client, "zs")


def test_search_terms_are_combined_with_and(auth_client, pinyin_user):
    assert "employee017" in _search_usernames(auth_client, "employee017 zhangsan")
    assert "employee017" in _search_usernames(auth_client, "employee017，zhangsan")
    assert "employee017" not in _search_usernames(auth_client, "employee017 lisi")


def test_search_normalizes_full_width_comma(auth_client, pinyin_user):
    response = auth_client.get(
        "/api/v1/system/users/",
        params={"search": "employee017，zhangsan", "pageSize": 100},
    )

    assert response.status_code == 200
    data = response.json()["data"]
    assert data["total"] == 1
    assert [item["id"] for item in data["list"]] == [pinyin_user.id]


def test_options_return_complete_user_option_shape(
    auth_client,
    pinyin_user,
    inactive_pinyin_user,
):
    response = auth_client.get("/api/v1/system/users/options/")

    assert response.status_code == 200
    options = response.json()["data"]
    option = next(item for item in options if item["username"] == "employee017")
    assert set(option) == {
        "id",
        "value",
        "label",
        "username",
        "namePinyin",
        "namePinyinInitials",
    }
    assert option["id"] == pinyin_user.id
    assert option["value"] == pinyin_user.id
    assert option["label"] == "张三"
    assert "zhangsan" in option["namePinyin"].split(" ")
    assert "zs" in option["namePinyinInitials"].split(" ")
    assert inactive_pinyin_user.id not in {item["id"] for item in options}


def test_options_respect_data_scope_over_http(client, scoped_login_users):
    operator = scoped_login_users["operator"]
    login = client.post(
        "/api/v1/oauth/login/",
        json={"username": operator.username, "password": "admin123"},
    )
    assert login.status_code == 200
    token = login.json()["data"]["accessToken"]

    response = client.get(
        "/api/v1/system/users/options/",
        headers={"Authorization": f"Bearer {token}"},
    )

    assert response.status_code == 200
    option_ids = {item["id"] for item in response.json()["data"]}
    assert scoped_login_users["visible_user"].id in option_ids
    assert scoped_login_users["hidden_user"].id not in option_ids


@pytest.mark.asyncio
async def test_user_save_maintains_pinyin_columns(db):
    user = await Users.create(
        username="pinyin_save",
        password="x",
        name="单伟",
        is_active=1,
    )
    assert "shanwei" in user.name_pinyin.split(" ")

    user.name = "曾明"
    await user.save(update_fields=["name"])
    await user.refresh_from_db()
    assert "zengming" in user.name_pinyin.split(" ")
    assert "cm" in user.name_pinyin_initials.split(" ")

    user.is_active = 0
    await user.save(update_fields=["is_active"])
    await user.refresh_from_db()
    assert "zengming" in user.name_pinyin.split(" ")


@pytest.mark.asyncio
async def test_import_writer_derives_pinyin_from_final_name(db):
    from app.db.django_import_state import (
        FieldAssignContext,
        ImportTasks,
        ModelWriteBuffers,
    )
    from app.db.django_import_writer import build_model_kwargs

    context = FieldAssignContext(
        "system.users",
        Users,
        1,
        ModelWriteBuffers(create={"id": 1}),
        ImportTasks(),
    )

    buffers = build_model_kwargs(
        context,
        {"name": "单伟", "name_pinyin": "stale-value"},
    )

    assert "shanwei" in buffers.create["name_pinyin"].split(" ")
    assert "danwei" in buffers.create["name_pinyin"].split(" ")
    assert "sw" in buffers.create["name_pinyin_initials"].split(" ")
    assert buffers.create["name_pinyin"] == buffers.update["name_pinyin"]
