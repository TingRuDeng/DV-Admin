# -*- coding: utf-8 -*-
"""
退出登录必须立即撤销当前 Access Token，并保留既有 Refresh Token 撤销语义
"""

import time
from unittest.mock import MagicMock, patch

import pytest
from django.core.cache import cache
from django.test import SimpleTestCase, TestCase, override_settings
from redis import Redis
from redis.exceptions import RedisError
from rest_framework import status
from rest_framework.test import APIClient
from rest_framework_simplejwt.tokens import AccessToken

from drf_admin.apps.oauth import access_revocation
from drf_admin.apps.oauth.access_revocation import (
    AccessRevocationUnavailable,
    is_access_revoked,
    revoke_access,
)
from drf_admin.apps.oauth.test_helpers import create_oauth_user
from drf_admin.apps.oauth.views.oauth import UserInfoView

REVOKED_MESSAGE = "认证状态存储暂不可用，请稍后重试"


class LogoutRevokesRefreshTokenTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.addCleanup(cache.clear)
        self.client = APIClient()
        self.user = create_oauth_user()
        self.access_token, self.refresh_token = self._login()

    def _login(self, username="testuser", password="testpass123"):
        response = APIClient().post(
            "/api/v1/oauth/login/",
            {"username": username, "password": password},
            format="json",
        )
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        return response.data["data"]["accessToken"], response.data["data"]["refreshToken"]

    def _logout(self, access_token, body=None):
        return self.client.post(
            "/api/v1/oauth/logout/",
            body,
            format="json",
            HTTP_AUTHORIZATION=f"Bearer {access_token}",
        )

    def _refresh(self, refresh_token):
        return self.client.post(
            "/api/v1/oauth/refresh-token/", {"refreshToken": refresh_token}, format="json"
        )

    def _info(self, access_token):
        return self.client.get(
            "/api/v1/oauth/info/",
            HTTP_AUTHORIZATION=f"Bearer {access_token}",
        )

    def test_logout_with_refresh_token_revokes_access_and_refresh(self):
        response = self._logout(self.access_token, {"refreshToken": self.refresh_token})
        self.assertEqual(response.status_code, status.HTTP_200_OK)

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40001)

        response = self._refresh(self.refresh_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40002)

    def test_logout_without_body_revokes_access_but_keeps_unsubmitted_refresh(self):
        response = self._logout(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40001)

        response = self._refresh(self.refresh_token)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

    def test_logout_ignores_malformed_refresh_token(self):
        response = self._logout(self.access_token, {"refreshToken": "not-a-jwt"})
        self.assertEqual(response.status_code, status.HTTP_200_OK)

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40001)

        response = self._refresh(self.refresh_token)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

    def test_logout_cannot_revoke_another_users_refresh_token(self):
        create_oauth_user(username="otheruser", password="otherpass123")
        other_access, other_refresh = self._login("otheruser", "otherpass123")

        response = self._logout(self.access_token, {"refreshToken": other_refresh})
        self.assertEqual(response.status_code, status.HTTP_200_OK)

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40001)

        response = self._info(other_access)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

        response = self._refresh(other_refresh)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

    def test_logout_one_device_keeps_other_device_access(self):
        second_access, second_refresh = self._login()
        self.assertNotEqual(second_access, self.access_token)

        response = self._logout(self.access_token, {"refreshToken": self.refresh_token})
        self.assertEqual(response.status_code, status.HTTP_200_OK)

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40001)

        response = self._info(second_access)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

        response = self._refresh(second_refresh)
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)

    def test_password_change_still_rejects_existing_tokens(self):
        self.user.set_password("Newpass123")
        self.user.save(update_fields=["password"])

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertNotEqual(response.data["code"], 20000)

        response = self._refresh(self.refresh_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40002)

    def test_disabled_user_still_rejects_existing_tokens(self):
        self.user.is_active = 0
        self.user.save(update_fields=["is_active"])

        response = self._info(self.access_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertNotEqual(response.data["code"], 20000)

        response = self._refresh(self.refresh_token)
        self.assertEqual(response.status_code, status.HTTP_401_UNAUTHORIZED)
        self.assertEqual(response.data["code"], 40002)


class AccessRevocationLocmemTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.addCleanup(cache.clear)

    def test_locmem_mode_skips_redis_connection(self):
        token = {"jti": "locmem-jti", "exp": int(time.time()) + 60}

        with patch.object(access_revocation, "get_redis_connection") as get_conn:
            self.assertFalse(is_access_revoked(token))
            revoke_access(token)
            self.assertTrue(is_access_revoked(token))

        get_conn.assert_not_called()
        self.assertEqual(cache.get(f"dvadmin:access:revoked:{token['jti']}"), 1)

    def test_locmem_mode_skips_expired_token(self):
        token = {"jti": "locmem-expired", "exp": int(time.time()) - 1}

        with patch.object(access_revocation, "get_redis_connection") as get_conn:
            revoke_access(token)

        get_conn.assert_not_called()
        self.assertIsNone(cache.get(f"dvadmin:access:revoked:{token['jti']}"))

    def test_locmem_mode_accepts_none_return_from_cache_set(self):
        token = {"jti": "locmem-none", "exp": int(time.time()) + 60}
        with patch("drf_admin.apps.oauth.access_revocation.cache.set", return_value=None) as set_cache:
            revoke_access(token)
        set_cache.assert_called_once()


@override_settings(ACCESS_REVOCATION_USE_LOCMEM=False)
class AccessRevocationRedisModeTestCase(SimpleTestCase):
    def test_expired_token_skips_redis_write(self):
        with (
            patch.object(access_revocation, "get_redis_connection") as get_conn,
            patch.object(access_revocation.time, "time", return_value=1000.0),
        ):
            revoke_access({"jti": "expired", "exp": 1000})

        get_conn.assert_not_called()

    def test_subsecond_remaining_token_still_writes_exat(self):
        connection = MagicMock()
        with (
            patch.object(access_revocation, "get_redis_connection", return_value=connection),
            patch.object(access_revocation.time, "time", return_value=1000.5),
        ):
            revoke_access({"jti": "almost-expired", "exp": 1001})

        connection.set.assert_called_once_with(
            "dvadmin:access:revoked:almost-expired", 1, exat=1001
        )

    def test_redis_read_errors_raise_503_exception(self):
        for error in (RedisError("redis down"), ValueError("bad config")):
            with self.subTest(error=type(error).__name__):
                with patch.object(
                    access_revocation, "get_redis_connection", side_effect=error
                ):
                    with pytest.raises(AccessRevocationUnavailable) as raised:
                        is_access_revoked({"jti": "read-failure"})

                self.assertEqual(raised.value.status_code, 503)
                self.assertIs(raised.value.__cause__, error)

    def test_redis_write_errors_raise_503_exception_without_locmem_fallback(self):
        token = {"jti": "write-failure", "exp": int(time.time()) + 60}
        for error in (RedisError("redis down"), ValueError("bad config")):
            with self.subTest(error=type(error).__name__):
                with patch.object(
                    access_revocation, "get_redis_connection", side_effect=error
                ):
                    with pytest.raises(AccessRevocationUnavailable) as raised:
                        revoke_access(token)

                self.assertEqual(raised.value.status_code, 503)
                self.assertIs(raised.value.__cause__, error)
                self.assertIsNone(cache.get(f"dvadmin:access:revoked:{token['jti']}"))


@override_settings(ACCESS_REVOCATION_USE_LOCMEM=False)
class LogoutRevocationOutageTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.addCleanup(cache.clear)
        self.client = APIClient()
        self.user = create_oauth_user(username="outage-user", password="outagepass123")
        response = APIClient().post(
            "/api/v1/oauth/login/",
            {"username": "outage-user", "password": "outagepass123"},
            format="json",
        )
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.access_token = response.data["data"]["accessToken"]
        self.refresh_token = response.data["data"]["refreshToken"]

    def test_read_boundary_outage_returns_503_and_never_enters_view(self):
        token = AccessToken(self.access_token)
        key = f"dvadmin:access:revoked:{token['jti']}"
        with (
            patch.object(
                access_revocation,
                "get_redis_connection",
                side_effect=RedisError("unavailable"),
            ) as revocation_conn,
            patch("drf_admin.utils.middleware.get_redis_connection") as middleware_conn,
            patch.object(UserInfoView, "get") as view_get,
        ):
            response = self.client.get(
                "/api/v1/oauth/info/",
                HTTP_AUTHORIZATION=f"Bearer {self.access_token}",
            )

        self.assertEqual(response.status_code, 503)
        self.assertEqual(response.data["code"], 503)
        self.assertEqual(response.data["errors"], REVOKED_MESSAGE)
        revocation_conn.assert_called_once_with("default")
        middleware_conn.assert_not_called()
        view_get.assert_not_called()
        self.assertIsNone(cache.get(key))

    def test_write_boundary_outage_on_logout_returns_503_without_locmem_fallback(self):
        token = AccessToken(self.access_token)
        key = f"dvadmin:access:revoked:{token['jti']}"
        connection = MagicMock()
        connection.exists.return_value = 0
        connection.set.side_effect = RedisError("unavailable")
        with (
            patch.object(
                access_revocation,
                "get_redis_connection",
                return_value=connection,
            ) as revocation_conn,
            patch("drf_admin.utils.middleware.get_redis_connection") as middleware_conn,
        ):
            response = self.client.post(
                "/api/v1/oauth/logout/",
                {"refreshToken": self.refresh_token},
                format="json",
                HTTP_AUTHORIZATION=f"Bearer {self.access_token}",
            )

        self.assertEqual(response.status_code, 503)
        self.assertEqual(response.data["code"], 503)
        self.assertEqual(response.data["errors"], REVOKED_MESSAGE)
        self.assertEqual(revocation_conn.call_count, 2)
        revocation_conn.assert_called_with("default")
        connection.exists.assert_called_once_with(key)
        connection.set.assert_called_once_with(key, 1, exat=int(token["exp"]))
        middleware_conn.assert_not_called()
        self.assertIsNone(cache.get(key))

        response = APIClient().post(
            "/api/v1/oauth/refresh-token/",
            {"refreshToken": self.refresh_token},
            format="json",
        )
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)


@pytest.mark.django_db
def test_access_revocation_is_shared_across_redis_connections_and_expires(
    login_redis_server,
):
    user = create_oauth_user(username="redis-revoke", password="redispass123")
    writer = Redis.from_url(login_redis_server.url, decode_responses=True)
    reader = Redis.from_url(login_redis_server.url, decode_responses=True)
    api = APIClient()
    try:
        with override_settings(ACCESS_REVOCATION_USE_LOCMEM=False):
            with patch.object(
                access_revocation, "get_redis_connection", return_value=writer
            ):
                login = api.post(
                    "/api/v1/oauth/login/",
                    {"username": user.username, "password": "redispass123"},
                    format="json",
                )
                assert login.status_code == status.HTTP_200_OK
                access_token = login.data["data"]["accessToken"]
                logout = api.post(
                    "/api/v1/oauth/logout/",
                    HTTP_AUTHORIZATION=f"Bearer {access_token}",
                )
            assert logout.status_code == status.HTTP_200_OK

            token = AccessToken(access_token)
            key = f"dvadmin:access:revoked:{token['jti']}"
            assert reader.exists(key) == 1
            assert 0 < reader.ttl(key) <= int(token["exp"] - time.time()) + 1

            with patch.object(
                access_revocation, "get_redis_connection", return_value=reader
            ):
                denied = api.get(
                    "/api/v1/oauth/info/",
                    HTTP_AUTHORIZATION=f"Bearer {access_token}",
                )
            assert denied.status_code == status.HTTP_401_UNAUTHORIZED
            assert denied.data["code"] == 40001

            short_jti = "redis-expiry-check"
            short_exp = int(time.time()) + 2
            with patch.object(
                access_revocation, "get_redis_connection", return_value=writer
            ):
                revoke_access({"jti": short_jti, "exp": short_exp})

            short_key = f"dvadmin:access:revoked:{short_jti}"
            assert reader.exists(short_key) == 1
            time.sleep(max(0.1, short_exp - time.time() + 0.1))
            assert reader.exists(short_key) == 0
    finally:
        writer.close()
        reader.close()
