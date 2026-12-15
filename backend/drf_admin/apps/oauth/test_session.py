# -*- coding: utf-8 -*-
"""
OAuth 会话接口测试
"""

import json
from unittest.mock import MagicMock, patch
from urllib.parse import urlparse

from django.core.cache import cache
from django.db import connection
from django.test import TestCase, override_settings
from django.test.utils import CaptureQueriesContext
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.oauth.test_helpers import (
    authenticated_client,
    create_oauth_user,
    create_role_with_permission,
)
from drf_admin.apps.system.models import Permissions, Roles, Users


class OAuthInfoTestCase(TestCase):
    """用户信息接口测试"""

    def setUp(self):
        role = create_role_with_permission()
        self.user = create_oauth_user()
        self.user.roles.add(role)
        self.client = authenticated_client(self.user)

    def test_get_user_info(self):
        """测试获取用户信息"""
        response = self.client.get("/api/v1/oauth/info/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

    def test_user_info_query_count(self):
        """测试用户信息接口查询次数不退化"""
        with CaptureQueriesContext(connection) as context:
            response = self.client.get("/api/v1/oauth/info/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        query_count = len(context.captured_queries)
        self.assertLessEqual(
            query_count,
            5,
            f"UserInfoView should use <=5 queries with prefetch, got {query_count}",
        )


@override_settings(ALLOWED_HOSTS=["*"])
class OAuthInfoAvatarURLTestCase(TestCase):
    """用户信息头像 URL 在端口映射、HTTPS、IPv6 和 Redis 异常下的契约。"""

    def setUp(self):
        cache.clear()
        self.user = create_oauth_user(username="avatar_url_user")
        self.client = authenticated_client(self.user)

    def _get_avatar(self, **extra):
        response = self.client.get("/api/v1/oauth/info/", **extra)

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        return response.data["data"]["avatar"]

    def test_container_port_mapping_returns_single_port_absolute_url(self):
        """反向代理映射端口时不能重复拼接容器端口。"""
        avatar = self._get_avatar(HTTP_HOST="qa.example.com:8088", SERVER_PORT="8000")

        self.assertEqual(avatar, "http://qa.example.com:8088/media/avatar/default.png")
        self.assertNotIn(":8088:8000", avatar)
        self.assertEqual(urlparse(avatar).port, 8088)

    def test_https_scheme_returns_https_absolute_url(self):
        """HTTPS 请求生成 https 绝对 URL。"""
        avatar = self._get_avatar(secure=True)

        self.assertEqual(avatar, "https://testserver/media/avatar/default.png")
        self.assertEqual(urlparse(avatar).scheme, "https")

    def test_ipv6_host_returns_single_port_absolute_url(self):
        """IPv6 Host 保留方括号且只出现一个端口。"""
        avatar = self._get_avatar(HTTP_HOST="[::1]:8088", SERVER_PORT="8000")

        self.assertEqual(avatar, "http://[::1]:8088/media/avatar/default.png")
        self.assertNotIn(":8088:8000", avatar)
        self.assertEqual(urlparse(avatar).port, 8088)

    @override_settings(REDIS_HOST="redis.invalid", REDIS_PORT=6379)
    def test_redis_connection_error_still_returns_absolute_avatar_url(self):
        """Redis 连接异常时响应仍返回单端口绝对头像 URL。"""
        middleware_conn = MagicMock()
        middleware_conn.sismember.return_value = False
        with (
            patch(
                "drf_admin.utils.middleware.get_redis_connection",
                return_value=middleware_conn,
            ),
            patch(
                "drf_admin.apps.oauth.views.oauth.get_redis_connection",
                side_effect=Exception("redis unavailable"),
            ),
        ):
            avatar = self._get_avatar(HTTP_HOST="qa.example.com:8088", SERVER_PORT="8000")

        self.assertEqual(avatar, "http://qa.example.com:8088/media/avatar/default.png")
        self.assertNotIn(":8088:8000", avatar)

    @override_settings(TRUSTED_PROXY_IPS="10.0.0.0/8")
    def test_trusted_proxy_https_forwarded_proto_returns_https_avatar_url(self):
        """受信代理的 X-Forwarded-Proto 还原为 https 绝对 URL。"""
        avatar = self._get_avatar(
            REMOTE_ADDR="10.1.2.3",
            SERVER_PORT="443",
            HTTP_X_FORWARDED_PROTO="https",
        )

        self.assertEqual(avatar, "https://testserver/media/avatar/default.png")

    @override_settings(TRUSTED_PROXY_IPS="10.0.0.0/8")
    def test_untrusted_client_forwarded_proto_is_ignored(self):
        """非受信来源伪造 https 协议头仍返回 http 绝对 URL。"""
        avatar = self._get_avatar(
            REMOTE_ADDR="192.0.2.10", HTTP_X_FORWARDED_PROTO="https"
        )

        self.assertEqual(avatar, "http://testserver/media/avatar/default.png")

    @override_settings(TRUSTED_PROXY_IPS="")
    def test_unconfigured_trusted_proxy_keeps_http_avatar_url(self):
        """未配置 TRUSTED_PROXY_IPS 时完全 fail-closed。"""
        avatar = self._get_avatar(
            REMOTE_ADDR="10.1.2.3",
            SERVER_PORT="80",
            HTTP_X_FORWARDED_PROTO="https",
        )

        self.assertEqual(avatar, "http://testserver/media/avatar/default.png")

    @override_settings(TRUSTED_PROXY_IPS="10.0.0.0/8")
    def test_invalid_forwarded_proto_is_ignored(self):
        """非 http/https 协议值不会改变请求 scheme。"""
        avatar = self._get_avatar(REMOTE_ADDR="10.1.2.3", HTTP_X_FORWARDED_PROTO="ftp")

        self.assertEqual(avatar, "http://testserver/media/avatar/default.png")


class OAuthInfoRoleContractTestCase(TestCase):
    """用户信息角色编码与权限契约测试"""

    def create_user(self, username, *, is_superuser=False):
        user = create_oauth_user(username=username, name=username)
        if is_superuser:
            user.is_superuser = True
            user.save(update_fields=["is_superuser"])
        return user

    def create_role(self, name, *, code, status=1, perm=None):
        role = Roles.objects.create(name=name, code=code, status=status, sort=1)
        if perm:
            permission = Permissions.objects.create(name=f"{name}权限", perm=perm, type="BUTTON")
            role.permissions.add(permission)
        return role

    def test_superuser_roles_include_root_without_fake_admin_perm(self):
        """超管返回 ROOT 编码数组，且不再注入伪权限 admin。"""
        role = self.create_role("超管角色", code="SUPER", perm="system:super:query")
        user = self.create_user("root_with_role", is_superuser=True)
        user.roles.add(role)
        client = authenticated_client(user)

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.data["data"]
        self.assertIsInstance(data["roles"], list)
        self.assertIn("ROOT", data["roles"])
        self.assertIn("SUPER", data["roles"])
        self.assertIsInstance(data["perms"], list)
        self.assertNotIn("admin", data["perms"])

    def test_superuser_without_role_still_gets_root(self):
        """超管无角色时 roles 仍包含 ROOT。"""
        client = authenticated_client(self.create_user("root_without_role", is_superuser=True))

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.data["data"]["roles"], ["ROOT"])
        self.assertEqual(response.data["data"]["perms"], [])

    def test_superuser_with_no_permission_role_keeps_root(self):
        """超管仅绑定无权限角色时仍包含 ROOT。"""
        role = self.create_role("无权限角色", code="LIMITED")
        user = self.create_user("root_limited", is_superuser=True)
        user.roles.add(role)
        client = authenticated_client(user)

        response = client.get("/api/v1/oauth/info/")

        self.assertIn("ROOT", response.data["data"]["roles"])
        self.assertIn("LIMITED", response.data["data"]["roles"])
        self.assertEqual(response.data["data"]["perms"], [])

    def test_regular_user_gets_active_role_codes_and_perms(self):
        """普通用户返回启用角色编码与授权权限，过滤禁用角色。"""
        active_role = self.create_role("启用角色", code="EDITOR", perm="system:users:query")
        disabled_role = self.create_role(
            "禁用角色", code="DISABLED", status=0, perm="system:disabled:query"
        )
        user = self.create_user("regular_editor")
        user.roles.add(active_role, disabled_role)
        client = authenticated_client(user)

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.data["data"]["roles"], ["EDITOR"])
        self.assertIn("system:users:query", response.data["data"]["perms"])
        self.assertNotIn("system:disabled:query", response.data["data"]["perms"])
        self.assertEqual(response.data["data"]["roleNames"], "启用角色")
        self.assertNotIn("禁用角色", response.data["data"]["roleNames"])

    def test_regular_user_cannot_forge_root_role(self):
        """普通用户绑定 code=ROOT 的角色也不输出 ROOT。"""
        root_role = self.create_role("普通ROOT角色", code="ROOT")
        user = self.create_user("regular_fake_root")
        user.roles.add(root_role)
        client = authenticated_client(user)

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.data["data"]["roles"], [])

    def test_regular_user_cannot_forge_root_role_with_case_or_whitespace(self):
        """普通用户绑定空白或大小写 ROOT 变体角色也不输出 ROOT。"""
        spaced_role = self.create_role("空白ROOT角色", code=" root ")
        named_role = Roles.objects.create(name="Root", code=None, status=1, sort=1)
        user = self.create_user("fake_root_variant")
        user.roles.add(spaced_role, named_role)
        client = authenticated_client(user)

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.data["data"]["roles"], [])
        self.assertNotIn("ROOT", response.data["data"]["roles"])

    def test_no_permission_user_gets_empty_arrays(self):
        """无角色无权限用户返回空数组。"""
        client = authenticated_client(self.create_user("no_permission_user"))

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.data["data"]["roles"], [])
        self.assertEqual(response.data["data"]["perms"], [])

    @override_settings(REDIS_HOST="127.0.0.1", REDIS_PORT=6379)
    @patch("drf_admin.utils.middleware.get_redis_connection")
    @patch("drf_admin.apps.oauth.views.oauth.get_redis_connection")
    def test_redis_hash_serializes_lists_while_http_keeps_arrays(
        self, view_redis_connection, middleware_redis_connection
    ):
        """Redis Hash 写入 JSON 字符串，HTTP 响应保持角色与权限数组。"""
        middleware_redis_connection.return_value.sismember.return_value = False
        view_redis_connection.return_value = MagicMock()
        user = self.create_user("redis_contract_user", is_superuser=True)
        client = authenticated_client(user)

        response = client.get("/api/v1/oauth/info/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.data["data"]
        self.assertEqual(data["roles"], ["ROOT"])
        self.assertEqual(data["perms"], [])
        view_redis_connection.return_value.hmset.assert_called_once()
        cache_key, payload = view_redis_connection.return_value.hmset.call_args.args
        self.assertEqual(cache_key, f"user_info_{user.id}")
        self.assertEqual(payload["roles"], json.dumps(["ROOT"]))
        self.assertEqual(payload["perms"], "[]")


class OAuthMenusTestCase(TestCase):
    """用户菜单接口测试"""

    def setUp(self):
        role = create_role_with_permission(
            permission_name="测试菜单",
            permission_code="test:menu",
            permission_type="MENU",
            route_name="TestMenu",
            route_path="/test",
        )
        self.user = create_oauth_user()
        self.user.roles.add(role)
        self.client = authenticated_client(self.user)

    def test_get_user_menus(self):
        """测试获取用户菜单"""
        response = self.client.get("/api/v1/oauth/menus/routes/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)
        self.assertIsInstance(response.data["data"], list)

    def test_get_user_menus_with_disabled_user(self):
        """测试禁用用户不能获取菜单"""
        self.user.is_active = 0
        self.user.save(update_fields=["is_active"])

        response = self.client.get("/api/v1/oauth/menus/routes/")

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertEqual(response.data["code"], 40000)
        self.assertIn("用户已被禁用", str(response.data["errors"]))

    def test_get_user_menus_with_deleted_user(self):
        """测试已删除用户不能获取菜单"""
        stale_user = self.user
        Users.objects.filter(id=stale_user.id).delete()
        self.client.force_authenticate(user=stale_user)

        response = self.client.get("/api/v1/oauth/menus/routes/")

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertEqual(response.data["code"], 40000)
        self.assertIn("用户已被禁用", str(response.data["errors"]))

    def test_routes_query_count(self):
        """测试菜单接口查询次数不退化"""
        with CaptureQueriesContext(connection) as context:
            response = self.client.get("/api/v1/oauth/menus/routes/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        query_count = len(context.captured_queries)
        self.assertLessEqual(
            query_count,
            4,
            f"RoutesAPIView should use <=4 queries with prefetch, got {query_count}",
        )


class OAuthLogoutTestCase(TestCase):
    """登出接口测试"""

    def setUp(self):
        cache.clear()
        self.addCleanup(cache.clear)
        self.user = create_oauth_user()
        self.client = APIClient()
        response = self.client.post(
            "/api/v1/oauth/login/",
            {"username": "testuser", "password": "testpass123"},
            format="json",
        )
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        access_token = response.data["data"]["accessToken"]
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {access_token}")

    def test_logout(self):
        """测试登出"""
        response = self.client.post("/api/v1/oauth/logout/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)
        self.assertIn("message", response.data["data"])
        self.assertNotIn("code", response.data["data"])
