# -*- coding: utf-8 -*-
"""前端异常诊断受控上报接口测试。"""

import json
import logging
from unittest import mock

from django.core.cache import cache
from django.test import TestCase
from rest_framework.test import APIClient

from drf_admin.apps.system.models import OperationLog, Users

CLIENT_ERROR_URL = "/api/v1/system/client-errors/"


class ClientErrorReportTestCase(TestCase):
    def setUp(self):
        cache.clear()
        OperationLog.objects.all().delete()
        self.user = Users.objects.create_user(
            username="client_error_user",
            password="admin123",
            name="普通用户",
            is_active=1,
        )
        self.client = APIClient()

    def _post(self, payload=None, **extra):
        return self.client.post(
            CLIENT_ERROR_URL,
            payload if payload is not None else {},
            format="json",
            **extra,
        )

    def test_anonymous_request_is_rejected(self):
        response = self._post({"kind": "vue_error", "message": "boom"})

        self.assertEqual(response.status_code, 401)

    def test_ordinary_authenticated_user_can_report_without_operation_log(self):
        self.client.force_authenticate(user=self.user)
        payload = {
            "kind": "vue_error",
            "message": "渲染异常",
            "path": "/system/users?token=secret#hash",
            "stack": "Error: boom\r\n    at UserPage",
            "recentRoutes": ["/dashboard?token=secret", "/system/users?tab=1#x"],
            "component": "UserPage",
            "info": "render function",
        }

        with (
            self.assertNoLogs("operation", level="INFO"),
            self.assertLogs("client_error", level="WARNING") as captured,
        ):
            response = self._post(
                payload,
                HTTP_X_REQUEST_ID="client-error-request-id",
                HTTP_USER_AGENT="ClientErrorTest/1.0",
            )

        self.assertEqual(response.status_code, 202)
        self.assertEqual(
            response.json(),
            {
                "msg": "成功",
                "errors": None,
                "code": 20000,
                "data": {"accepted": True},
            },
        )
        self.assertFalse(OperationLog.objects.exists())
        record = captured.records[-1]
        message = record.getMessage()
        self.assertTrue(message.startswith("CLIENT_ERROR "))
        logged = json.loads(message[len("CLIENT_ERROR "):])
        self.assertEqual(logged["kind"], "vue_error")
        self.assertEqual(logged["message"], "渲染异常")
        self.assertEqual(logged["path"], "/system/users")
        self.assertEqual(logged["recent_routes"], ["/dashboard", "/system/users"])
        self.assertEqual(logged["component"], "UserPage")
        self.assertEqual(logged["info"], "render function")
        self.assertEqual(logged["user_id"], self.user.id)
        self.assertEqual(logged["username"], self.user.username)
        self.assertEqual(logged["request_id"], "client-error-request-id")
        self.assertEqual(logged["user_agent"], "ClientErrorTest/1.0")
        self.assertNotIn("secret", message)
        self.assertNotIn("\n", message)

    def test_log_injection_and_sensitive_token_are_neutralized(self):
        self.client.force_authenticate(user=self.user)
        token = "sentinel-client-error-bearer-token"

        with self.assertLogs("client_error", level="WARNING") as captured:
            response = self._post(
                {
                    "kind": "chunk_error",
                    "message": f"line one\nline two Authorization: Bearer {token}",
                    "stack": "Error: chunk\r\n  at loadModule.js:1:1",
                    "component": "User\nPage",
                    "info": "render\nfunction",
                    "recentRoutes": ["/system/users?token=secret\nINJECT"],
                }
            )

        self.assertEqual(response.status_code, 202)
        record = captured.records[-1]
        raw_message = record.getMessage()
        self.assertNotIn("\n", raw_message)
        self.assertNotIn("\r", raw_message)
        self.assertNotIn("?token=", raw_message)
        self.assertNotIn("INJECT", raw_message)

        self.assertNotIn(token, raw_message)
        self.assertIn("******", raw_message)
        self.assertEqual(raw_message.count("\n"), 0)

    def test_embedded_credentials_are_redacted_in_all_text_fields(self):
        self.client.force_authenticate(user=self.user)
        jwt = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJzZWNyZXQifQ.sentinel-jwt-signature"

        with (
            self.assertNoLogs("operation", level="INFO"),
            self.assertLogs("client_error", level="WARNING") as captured,
        ):
            response = self._post(
                {
                    "kind": "window_error",
                    "message": (
                        "request failed https://example.test/callback"
                        "?token=sentinel-url-token&state=sentinel-state&ok=1"
                    ),
                    "stack": (
                        "Error: failed\n"
                        "Cookie: sessionid=sentinel-cookie\n"
                        "Authorization=Bearer sentinel-bearer\n"
                        f"{jwt}"
                    ),
                    "component": "Component token=sentinel-component",
                    "info": "Authorization=sentinel-info",
                    "path": "/system/users?token=sentinel-path",
                    "recentRoutes": ["/dashboard?token=sentinel-route"],
                }
            )

        self.assertEqual(response.status_code, 202)
        message = captured.records[-1].getMessage()
        self.assertNotIn("\n", message)
        self.assertNotIn("sentinel", message)
        self.assertIn("******", message)
        logged = json.loads(message[len("CLIENT_ERROR "):])
        self.assertEqual(
            logged["message"],
            "request failed https://example.test/callback"
            "?token=******&state=******&ok=1",
        )
        self.assertEqual(logged["path"], "/system/users")
        self.assertEqual(logged["recent_routes"], ["/dashboard"])
        self.assertNotIn("sentinel", logged["stack"])
        self.assertNotIn("sentinel", logged["component"])
        self.assertNotIn("sentinel", logged["info"])

    def test_code_and_state_text_is_preserved_while_oauth_query_is_redacted(self):
        self.client.force_authenticate(user=self.user)

        with (
            self.assertNoLogs("operation", level="INFO"),
            self.assertLogs("client_error", level="WARNING") as captured,
        ):
            response = self._post(
                {
                    "kind": "window_error",
                    "message": "Request failed with status code: 401, state: PENDING",
                    "stack": (
                        "Error: Request failed with status code: 401, state: PENDING\n"
                        "https://example.test/callback?code=secret-code&state=secret-state&ok=1"
                    ),
                    "component": "code: 401",
                    "info": "state: PENDING",
                }
            )

        self.assertEqual(response.status_code, 202)
        raw_message = captured.records[-1].getMessage()
        self.assertNotIn("secret-code", raw_message)
        self.assertNotIn("secret-state", raw_message)
        logged = json.loads(raw_message[len("CLIENT_ERROR "):])
        self.assertEqual(
            logged["message"], "Request failed with status code: 401, state: PENDING"
        )
        self.assertEqual(logged["component"], "code: 401")
        self.assertEqual(logged["info"], "state: PENDING")
        self.assertIn(
            "Request failed with status code: 401, state: PENDING",
            logged["stack"],
        )
        self.assertIn("?code=******&state=******&ok=1", logged["stack"])

    def test_bearer_after_key_and_proxy_authorization_are_redacted(self):
        self.client.force_authenticate(user=self.user)

        with (
            self.assertNoLogs("operation", level="INFO"),
            self.assertLogs("client_error", level="WARNING") as captured,
        ):
            response = self._post(
                {
                    "kind": "window_error",
                    "message": "token: Bearer sentinel-bearer while loading page",
                    "stack": (
                        "Proxy-Authorization: Basic sentinel-basic\n"
                        "token=sentinel-val while loading page"
                    ),
                    "component": "token=sentinel-component while loading page",
                    "info": "Proxy-Authorization=Basic sentinel-info-basic",
                }
            )

        self.assertEqual(response.status_code, 202)
        raw_message = captured.records[-1].getMessage()
        self.assertNotIn("sentinel", raw_message)
        logged = json.loads(raw_message[len("CLIENT_ERROR "):])
        self.assertIn("while loading page", logged["message"])
        self.assertIn("token: ******", logged["message"])
        self.assertIn("while loading page", logged["stack"])
        self.assertIn("Proxy-Authorization: ******", logged["stack"])
        self.assertIn("token=****** while loading page", logged["stack"])
        self.assertEqual(logged["component"], "token=****** while loading page")
        self.assertEqual(logged["info"], "Proxy-Authorization=******")

    def test_invalid_or_overlong_payload_returns_400(self):
        self.client.force_authenticate(user=self.user)
        invalid_payloads = [
            {"message": "缺少 kind"},
            {"kind": "unknown_kind", "message": "非法 kind"},
            {"kind": "vue_error"},
            {"kind": "vue_error", "message": "x" * 501},
            {"kind": "vue_error", "message": 123},
            {"kind": "vue_error", "message": "x", "path": "/" + "a" * 256},
            {"kind": "vue_error", "message": "x", "stack": "s" * 2001},
            {
                "kind": "vue_error",
                "message": "x",
                "recentRoutes": [f"/route-{index}" for index in range(11)],
            },
            {
                "kind": "vue_error",
                "message": "x",
                "recentRoutes": ["/" + "a" * 256],
            },
            {"kind": "vue_error", "message": "x", "recentRoutes": "/single"},
            {"kind": "vue_error", "message": "x", "component": "c" * 121},
            {"kind": "vue_error", "message": "x", "info": "i" * 121},
            {"kind": "vue_error", "message": "x", "extraPayload": "y" * 1024},
        ]

        for payload in invalid_payloads:
            with self.subTest(payload=list(payload.keys())):
                response = self._post(payload)
                self.assertEqual(response.status_code, 400)

    def test_rate_limit_returns_429_after_thirty_reports(self):
        self.client.force_authenticate(user=self.user)
        payload = {"kind": "window_error", "message": "throttle check"}
        logger = logging.getLogger("client_error")

        with (
            mock.patch.object(logger, "warning") as warning_mock,
            self.assertNoLogs("operation", level="INFO"),
        ):
            for index in range(30):
                response = self._post(payload)
                self.assertEqual(response.status_code, 202, f"第 {index + 1} 次上报应成功")
            blocked = self._post(payload)

        self.assertEqual(blocked.status_code, 429)
        self.assertEqual(warning_mock.call_count, 30)
        self.assertFalse(OperationLog.objects.exists())
