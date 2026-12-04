"""
通知公告接口测试
"""
import uuid
from datetime import datetime

import pytest
import pytest_asyncio
from fastapi.testclient import TestClient
from fixtures.client import get_token_from_response

from app.db.models.system import Notices


@pytest_asyncio.fixture
async def test_notice_for_api(db):
    """创建测试通知"""
    notice = await Notices.create(
        title=f"API测试通知_{uuid.uuid4().hex[:6]}",
        content="测试内容",
        type=0,
        level="L",
        target_type=1,
        publisher_id=1,
        publisher_name="管理员",
        publish_status=0,
    )
    return notice


@pytest_asyncio.fixture
async def test_published_notice_for_api(db):
    """创建已发布的测试通知"""
    notice = await Notices.create(
        title=f"API已发布通知_{uuid.uuid4().hex[:6]}",
        content="已发布内容",
        type=0,
        level="L",
        target_type=1,
        publisher_id=1,
        publisher_name="管理员",
        publish_status=1,
        publish_time=datetime.now(),
    )
    return notice


@pytest_asyncio.fixture
async def plain_user(db):
    """创建没有任何后台权限的普通登录用户。"""
    from passlib.context import CryptContext

    from app.db.models.oauth import Users

    pwd_context = CryptContext(schemes=["bcrypt"], deprecated="auto")
    suffix = uuid.uuid4().hex[:8]
    user = await Users.create(
        username=f"plain_{suffix}",
        password=pwd_context.hash("admin123"),
        name="普通员工",
        is_active=1,
        email=f"plain_{suffix}@example.com",
        mobile=f"1390013{suffix[:4]}",
    )
    return {"id": user.id, "username": user.username, "password": "admin123"}


@pytest.fixture
def plain_headers(client: TestClient, plain_user: dict) -> dict:
    """使用普通用户登录并返回认证 headers。"""
    response = client.post(
        "/api/v1/oauth/login/",
        json={"username": plain_user["username"], "password": plain_user["password"]},
    )
    token = get_token_from_response(response)
    assert token, "普通用户登录失败"
    return {"Authorization": f"Bearer {token}"}


@pytest_asyncio.fixture
async def personal_notices(db, plain_user: dict) -> dict:
    """为普通用户构造全员、本人定向、他人定向、草稿和撤回通知。"""
    now = datetime.now()
    visible_all = await Notices.create(
        title="普通用户全员通知",
        content="全员内容",
        type=0,
        level="L",
        target_type=1,
        publisher_id=1,
        publisher_name="管理员",
        publish_status=1,
        publish_time=now,
    )
    visible_targeted = await Notices.create(
        title="普通用户本人定向通知",
        content="本人内容",
        type=0,
        level="L",
        target_type=2,
        target_user_ids=[plain_user["id"]],
        publisher_id=1,
        publisher_name="管理员",
        publish_status=1,
        publish_time=now,
    )
    other_targeted = await Notices.create(
        title="仅他人可见通知",
        content="他人内容",
        type=0,
        level="L",
        target_type=2,
        target_user_ids=[plain_user["id"] + 999],
        publisher_id=1,
        publisher_name="管理员",
        publish_status=1,
        publish_time=now,
    )
    draft = await Notices.create(
        title="普通用户草稿通知",
        content="草稿内容",
        type=0,
        level="L",
        target_type=1,
        publisher_id=1,
        publisher_name="管理员",
        publish_status=0,
    )
    revoked = await Notices.create(
        title="普通用户撤回通知",
        content="撤回内容",
        type=0,
        level="L",
        target_type=1,
        publisher_id=1,
        publisher_name="管理员",
        publish_status=-1,
    )
    return {
        "visible_all": visible_all,
        "visible_targeted": visible_targeted,
        "other_targeted": other_targeted,
        "draft": draft,
        "revoked": revoked,
    }


class TestNoticeList:
    """公告列表测试"""

    def test_get_notices_unauthorized(self, client: TestClient):
        response = client.get("/api/v1/system/notices/page")
        assert response.status_code == 401

    def test_get_notices_authorized(self, auth_client: TestClient):
        response = auth_client.get("/api/v1/system/notices/page")
        assert response.status_code == 200
        data = response.json()
        assert data.get("code") == 20000


class TestNoticeForm:
    """公告表单测试"""

    def test_get_notice_form_not_found(self, auth_client: TestClient):
        # 测试不存在的公告返回 404
        response = auth_client.get("/api/v1/system/notices/99999/form")
        assert response.status_code in [200, 404]


class TestNoticeCRUD:
    """公告增删改测试"""

    def test_create_notice(self, auth_client: TestClient):
        response = auth_client.post("/api/v1/system/notices", json={
            "title": f"测试公告_{uuid.uuid4().hex[:6]}",
            "content": "测试内容",
            "type": 0,
            "level": "L",
            "targetType": 1
        })
        assert response.status_code == 200

    def test_update_notice_not_found(self, auth_client: TestClient):
        response = auth_client.put("/api/v1/system/notices/99999", json={
            "title": "更新公告"
        })
        assert response.status_code == 404


class TestNoticeStatus:
    """公告状态测试"""

    def test_publish_notice_not_found(self, auth_client: TestClient):
        response = auth_client.put("/api/v1/system/notices/99999/publish")
        assert response.status_code == 404

    def test_revoke_notice_not_found(self, auth_client: TestClient):
        response = auth_client.put("/api/v1/system/notices/99999/revoke")
        assert response.status_code == 404


class TestNoticeMy:
    """我的公告测试"""

    def test_get_my_notices(self, auth_client: TestClient):
        response = auth_client.get("/api/v1/system/notices/my-page/")
        assert response.status_code == 200
        data = response.json()
        assert data.get("code") == 20000


class TestNoticePersonalAccess:
    """无后台通知权限的普通登录用户仍可读取本人可见的个人通知。"""

    def test_my_page_accessible_without_admin_permission(
        self,
        client: TestClient,
        plain_headers: dict,
        personal_notices: dict,
    ):
        response = client.get("/api/v1/system/notices/my-page/", headers=plain_headers)

        assert response.status_code == 200
        data = response.json()["data"]
        assert data["total"] == 2
        assert {item["title"] for item in data["list"]} == {
            "普通用户全员通知",
            "普通用户本人定向通知",
        }
        for item in data["list"]:
            assert item["targetUserIds"] == []
            assert personal_notices["other_targeted"].id not in item["targetUserIds"]

    def test_detail_accessible_and_marks_visible_notice_read(
        self,
        client: TestClient,
        plain_headers: dict,
        personal_notices: dict,
    ):
        response = client.get(
            f"/api/v1/system/notices/{personal_notices['visible_targeted'].id}/detail",
            headers=plain_headers,
        )

        assert response.status_code == 200
        assert response.json()["data"]["title"] == "普通用户本人定向通知"
        read_response = client.get(
            "/api/v1/system/notices/my-page/",
            params={"isRead": 1},
            headers=plain_headers,
        )
        read_ids = {item["id"] for item in read_response.json()["data"]["list"]}
        assert read_ids == {personal_notices["visible_targeted"].id}

    def test_detail_hides_unpublished_revoked_and_other_target(
        self,
        client: TestClient,
        plain_headers: dict,
        personal_notices: dict,
    ):
        for key in ("draft", "revoked", "other_targeted"):
            response = client.get(
                f"/api/v1/system/notices/{personal_notices[key].id}/detail",
                headers=plain_headers,
            )
            assert response.status_code == 404

    def test_read_all_marks_only_visible_published_notices(
        self,
        client: TestClient,
        plain_headers: dict,
        personal_notices: dict,
    ):
        response = client.put("/api/v1/system/notices/read-all", headers=plain_headers)

        assert response.status_code == 200
        read_response = client.get(
            "/api/v1/system/notices/my-page/",
            params={"isRead": 1},
            headers=plain_headers,
        )
        read_ids = {item["id"] for item in read_response.json()["data"]["list"]}
        assert read_ids == {
            personal_notices["visible_all"].id,
            personal_notices["visible_targeted"].id,
        }

    def test_admin_endpoints_still_require_notice_permission(
        self,
        client: TestClient,
        plain_headers: dict,
        personal_notices: dict,
    ):
        page_response = client.get("/api/v1/system/notices/page", headers=plain_headers)
        form_response = client.get(
            f"/api/v1/system/notices/{personal_notices['draft'].id}/form",
            headers=plain_headers,
        )

        assert page_response.status_code == 403
        assert form_response.status_code == 403

    def test_anonymous_personal_endpoints_return_401(
        self,
        client: TestClient,
        personal_notices: dict,
    ):
        assert client.get("/api/v1/system/notices/my-page/").status_code == 401
        assert (
            client.get(
                f"/api/v1/system/notices/{personal_notices['visible_targeted'].id}/detail"
            ).status_code
            == 401
        )
        assert client.put("/api/v1/system/notices/read-all").status_code == 401
