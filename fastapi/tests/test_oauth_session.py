"""
OAuth 用户信息、菜单和登出接口测试。
"""
import uuid

import pytest_asyncio
from fastapi.testclient import TestClient
from passlib.context import CryptContext

from app.db.models.oauth import Users
from app.db.models.system import Permissions, Roles

TEST_PASSWORD = "admin123"
pwd_context = CryptContext(schemes=["bcrypt"], deprecated="auto")


async def create_contract_user(label: str, suffix: str, *, is_superuser: bool = False) -> Users:
    """创建角色契约测试用户，用户名保持唯一。"""
    return await Users.create(
        username=f"{label}_{suffix}",
        password=pwd_context.hash(TEST_PASSWORD),
        name=label,
        is_active=1,
        is_superuser=is_superuser,
    )


async def create_contract_role(
    label: str,
    suffix: str,
    *,
    code: str | None = None,
    status: int = 1,
    perms: tuple[str, ...] = (),
) -> Roles:
    """创建带稳定编码与可选权限的角色。"""
    role = await Roles.create(
        name=f"{label}_{suffix}",
        code=code or f"{label.upper()}_{suffix}",
        status=status,
        sort=1,
    )
    for perm in perms:
        permission = await Permissions.create(
            name=f"{perm}_{suffix}",
            perm=perm,
            type="BUTTON",
        )
        await role.permissions.add(permission)
    return role


@pytest_asyncio.fixture
async def oauth_info_contract_users(db):
    """创建覆盖超管、授权、ROOT 伪造与无权限场景的用户。"""
    suffix = uuid.uuid4().hex[:6]

    super_role = await create_contract_role(
        "superrole", suffix, code=f"SUPER_{suffix}", perms=("system:super:query",)
    )
    super_with_role = await create_contract_user("superwithrole", suffix, is_superuser=True)
    await super_with_role.roles.add(super_role)

    super_without_role = await create_contract_user("superwithoutrole", suffix, is_superuser=True)

    limited_role = await create_contract_role("limitedrole", suffix, code=f"LIMITED_{suffix}")
    super_with_limited_role = await create_contract_user(
        "superlimitedrole", suffix, is_superuser=True
    )
    await super_with_limited_role.roles.add(limited_role)

    editor_role = await create_contract_role(
        "editorrole", suffix, code=f"EDITOR_{suffix}", perms=("system:users:query",)
    )
    disabled_role = await create_contract_role(
        "disabledrole",
        suffix,
        code=f"DISABLED_{suffix}",
        status=0,
        perms=("system:disabled:query",),
    )
    editor = await create_contract_user("editor", suffix)
    await editor.roles.add(editor_role, disabled_role)

    root_role = await create_contract_role("rootrole", suffix, code="ROOT")
    fake_root = await create_contract_user("fakeroot", suffix)
    await fake_root.roles.add(root_role)

    spaced_root_role = await create_contract_role("spacedrootrole", suffix, code=" root ")
    fake_spaced_root = await create_contract_user("fakespacedroot", suffix)
    await fake_spaced_root.roles.add(spaced_root_role)

    named_root_role = await Roles.create(name="Root", code=None, status=1, sort=1)
    fake_named_root = await create_contract_user("fakenamedroot", suffix)
    await fake_named_root.roles.add(named_root_role)

    no_permission = await create_contract_user("nopermission", suffix)

    return {
        "suffix": suffix,
        "super_with_role": super_with_role,
        "super_without_role": super_without_role,
        "super_with_limited_role": super_with_limited_role,
        "editor": editor,
        "fake_root": fake_root,
        "fake_spaced_root": fake_spaced_root,
        "fake_named_root": fake_named_root,
        "editor_role_name": f"editorrole_{suffix}",
        "disabled_role_name": f"disabledrole_{suffix}",
        "no_permission": no_permission,
    }


def login_user_info(client: TestClient, username: str) -> dict:
    """登录指定用户并返回 /oauth/info/ 的数据载荷。"""
    login = client.post(
        "/api/v1/oauth/login/",
        json={"username": username, "password": TEST_PASSWORD},
    )
    assert login.status_code == 200
    token = login.json()["data"]["accessToken"]
    response = client.get(
        "/api/v1/oauth/info/",
        headers={"Authorization": f"Bearer {token}"},
    )
    assert response.status_code == 200
    payload = response.json()
    assert payload.get("code") == 20000
    return payload["data"]


class TestOAuthInfo:
    """用户信息接口测试。"""

    def test_get_info_unauthorized(self, client: TestClient):
        """测试未授权访问。"""
        response = client.get("/api/v1/oauth/info/")
        assert response.status_code == 401

    def test_get_info_authorized(self, auth_client: TestClient):
        """测试获取用户信息。"""
        response = auth_client.get("/api/v1/oauth/info/")
        assert response.status_code == 200
        data = response.json()
        assert data.get("code") == 20000
        result = data.get("data", {})
        assert "username" in result or "id" in result

    def test_superuser_roles_include_root_and_perms_stay_explicit(
        self, client: TestClient, oauth_info_contract_users
    ):
        """超管有角色时固定下发 ROOT，权限保持显式空数组。"""
        data = login_user_info(client, oauth_info_contract_users["super_with_role"].username)

        assert isinstance(data["roles"], list)
        assert all(isinstance(code, str) for code in data["roles"])
        assert "ROOT" in data["roles"]
        assert f"SUPER_{oauth_info_contract_users['suffix']}" in data["roles"]
        assert data["perms"] == []

    def test_superuser_without_role_still_gets_root(
        self, client: TestClient, oauth_info_contract_users
    ):
        """超管无角色时仍下发 ROOT。"""
        data = login_user_info(client, oauth_info_contract_users["super_without_role"].username)

        assert data["roles"] == ["ROOT"]
        assert data["perms"] == []

    def test_superuser_with_no_permission_role_keeps_root(
        self, client: TestClient, oauth_info_contract_users
    ):
        """超管仅绑定无权限角色时保留 ROOT 且权限为空。"""
        data = login_user_info(client, oauth_info_contract_users["super_with_limited_role"].username)

        assert "ROOT" in data["roles"]
        assert f"LIMITED_{oauth_info_contract_users['suffix']}" in data["roles"]
        assert data["perms"] == []

    def test_active_role_codes_and_perms_exclude_disabled_role(
        self, client: TestClient, oauth_info_contract_users
    ):
        """普通授权用户只返回启用角色的编码与权限。"""
        data = login_user_info(client, oauth_info_contract_users["editor"].username)

        assert data["roles"] == [f"EDITOR_{oauth_info_contract_users['suffix']}"]
        assert "system:users:query" in data["perms"]
        assert "system:disabled:query" not in data["perms"]
        assert f"DISABLED_{oauth_info_contract_users['suffix']}" not in data["roles"]
        assert data["roleNames"] == oauth_info_contract_users["editor_role_name"]
        assert oauth_info_contract_users["disabled_role_name"] not in data["roleNames"]

    def test_regular_user_cannot_forge_root_role(
        self, client: TestClient, oauth_info_contract_users
    ):
        """普通用户绑定 ROOT 编码的角色也不下发 ROOT。"""
        data = login_user_info(client, oauth_info_contract_users["fake_root"].username)

        assert data["roles"] == []
        assert "ROOT" not in data["roles"]

    def test_regular_user_cannot_forge_root_role_with_case_or_whitespace(
        self, client: TestClient, oauth_info_contract_users
    ):
        """普通用户绑定空白或大小写 ROOT 变体角色也不下发 ROOT。"""
        for key in ("fake_spaced_root", "fake_named_root"):
            data = login_user_info(client, oauth_info_contract_users[key].username)
            assert data["roles"] == []
            assert "ROOT" not in data["roles"]

    def test_no_permission_user_gets_empty_arrays(
        self, client: TestClient, oauth_info_contract_users
    ):
        """无角色无权限用户返回空数组。"""
        data = login_user_info(client, oauth_info_contract_users["no_permission"].username)

        assert data["roles"] == []
        assert data["perms"] == []


class TestOAuthMenus:
    """菜单路由接口测试。"""

    def test_get_menus_unauthorized(self, client: TestClient):
        """测试未授权访问。"""
        response = client.get("/api/v1/oauth/menus/routes/")
        assert response.status_code == 401

    def test_get_menus_authorized(self, auth_client: TestClient):
        """测试获取用户菜单。"""
        response = auth_client.get("/api/v1/oauth/menus/routes/")
        assert response.status_code == 200
        data = response.json()
        assert data.get("code") == 20000
        assert isinstance(data.get("data"), list)


class TestOAuthLogout:
    """登出接口测试。"""

    def test_logout_authorized(self, auth_client: TestClient):
        """测试登出。"""
        response = auth_client.post("/api/v1/oauth/logout/")
        assert response.status_code == 200
        data = response.json()
        assert data.get("code") == 20000
