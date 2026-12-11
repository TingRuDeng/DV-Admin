"""批量删除逐条结果与重试契约测试。"""

from unittest.mock import patch

from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Departments, Notices, Permissions, Roles, Users
from drf_admin.apps.system.test_helpers import create_admin_user
from drf_admin.apps.system.views import notices as notices_views
from drf_admin.apps.system.views import users as users_views


def create_scoped_delete_operator():
    """创建只可见本部门、但拥有用户删除权限的受限操作者。"""
    visible_dept = Departments.objects.create(name="批量删除可见部门", status=1, sort=1)
    hidden_dept = Departments.objects.create(name="批量删除隐藏部门", status=1, sort=2)
    role = Roles.objects.create(
        name="批量删除范围角色",
        code="batch-delete-scope",
        status=1,
        data_scope=Roles.DATA_SCOPE_DEPT,
    )
    permission, _ = Permissions.objects.get_or_create(
        perm="system:users:delete",
        defaults={"name": "用户删除权限", "type": "BUTTON"},
    )
    role.permissions.add(permission)
    operator = Users.objects.create_user(
        username="batch-delete-scoped-operator",
        password="admin123",
        name="批量删除受限操作人",
        dept=visible_dept,
        is_active=1,
    )
    operator.roles.add(role)
    hidden_user = Users.objects.create_user(
        username="batch-delete-hidden-target",
        password="admin123",
        name="范围外真实用户",
        dept=hidden_dept,
        is_active=1,
    )
    return operator, hidden_user


class BatchDeleteResultTestCase(TestCase):
    """验证 Django 批量删除的部分成功响应。"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)
        self.target = Users.objects.create_user(
            username="batch-result-target",
            password="admin123",
            name="可删除用户",
            is_active=1,
        )

    def test_user_batch_delete_returns_item_failures_without_blocking_other_items(self):
        """当前登录用户失败时，其他用户仍应成功删除并返回逐条结果。"""
        response = self.client.delete(
            "/api/v1/system/users/",
            {"ids": [self.user.id, self.target.id]},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["status"], "partial_failed")
        self.assertEqual(result["totalCount"], 2)
        self.assertEqual(result["successCount"], 1)
        self.assertEqual(result["failedCount"], 1)
        self.assertEqual(result["processedCount"], 2)
        self.assertEqual(result["successItems"][0]["objectId"], str(self.target.id))
        self.assertEqual(result["failures"][0]["objectId"], str(self.user.id))
        self.assertEqual(result["failures"][0]["errorCode"], "PROTECTED_OBJECT")
        self.assertFalse(result["failures"][0]["retryable"])
        self.assertTrue(Users.objects.filter(id=self.user.id).exists())
        self.assertFalse(Users.objects.filter(id=self.target.id).exists())

    def test_user_retry_endpoint_rechecks_deleted_state(self):
        """重试接口应逐条重查状态，已成功删除的用户返回稳定失败码。"""
        response = self.client.delete(
            "/api/v1/system/users/",
            {"ids": [self.target.id]},
            format="json",
        )
        self.assertEqual(response.status_code, status.HTTP_200_OK)

        retry_response = self.client.post(
            "/api/v1/system/users/batch-delete/retry/",
            {"ids": [self.target.id]},
            format="json",
        )

        self.assertEqual(retry_response.status_code, status.HTTP_200_OK)
        failure = retry_response.json()["data"]["failures"][0]
        self.assertEqual(failure["errorCode"], "ALREADY_DELETED")
        self.assertEqual(failure["objectName"], "")
        self.assertFalse(failure["retryable"])

    def test_restricted_retry_does_not_leak_scope_names_or_existence(self):
        """受限操作者重试范围外真实 ID 与不存在 ID 时返回完全一致的失败项。"""
        operator, hidden_user = create_scoped_delete_operator()
        missing_id = hidden_user.id + 100000
        self.client.force_authenticate(user=operator)

        response = self.client.post(
            "/api/v1/system/users/batch-delete/retry/",
            {"ids": [hidden_user.id, missing_id]},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["failedCount"], 2)
        failures = result["failures"]
        self.assertEqual([item["objectId"] for item in failures], [str(hidden_user.id), str(missing_id)])
        for failure in failures:
            self.assertEqual(failure["errorCode"], "NOT_FOUND")
            self.assertEqual(failure["message"], "用户不存在")
            self.assertEqual(failure["objectName"], "")
            self.assertFalse(failure["retryable"])
        self.assertEqual(
            {key: value for key, value in failures[0].items() if key != "objectId"},
            {key: value for key, value in failures[1].items() if key != "objectId"},
        )
        self.assertTrue(Users.objects.filter(id=hidden_user.id).exists())

    def test_restricted_retry_keeps_self_protection_when_self_out_of_scope(self):
        """当前登录用户即使不在常规范围内，仍返回稳定的自删保护结果。"""
        operator, _ = create_scoped_delete_operator()
        role = operator.roles.first()
        role.data_scope = Roles.DATA_SCOPE_CUSTOM
        role.save(update_fields=["data_scope"])
        self.client.force_authenticate(user=operator)

        response = self.client.post(
            "/api/v1/system/users/batch-delete/retry/",
            {"ids": [operator.id]},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        failure = response.json()["data"]["failures"][0]
        self.assertEqual(failure["errorCode"], "PROTECTED_OBJECT")
        self.assertEqual(failure["message"], "不能删除当前登录用户")
        self.assertEqual(failure["objectName"], operator.name)
        self.assertFalse(failure["retryable"])
        self.assertTrue(Users.objects.filter(id=operator.id).exists())

    def test_retry_recomputes_scope_inside_transaction_after_permission_narrowing(self):
        """事务内权限收窄后，范围外真实用户重试删除返回 NOT_FOUND 而非 ALREADY_DELETED。"""
        target = Users.objects.create_user(
            username="retry-narrowed-target",
            password="admin123",
            name="事务收窄目标",
            is_active=1,
        )
        self.client.force_authenticate(user=self.user)
        original_load = users_views.GrantBoundary.load

        def narrow_scope_then_load(actor, permission):
            role = actor.roles.first()
            role.data_scope = Roles.DATA_SCOPE_CUSTOM
            role.save(update_fields=["data_scope"])
            return original_load(actor, permission)

        with patch.object(
            users_views.GrantBoundary,
            "load",
            side_effect=narrow_scope_then_load,
        ):
            response = self.client.post(
                "/api/v1/system/users/batch-delete/retry/",
                {"ids": [target.id]},
                format="json",
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        failure = response.json()["data"]["failures"][0]
        self.assertEqual(failure["errorCode"], "NOT_FOUND")
        self.assertEqual(failure["message"], "用户不存在")
        self.assertEqual(failure["objectName"], "")
        self.assertTrue(Users.objects.filter(id=target.id).exists())

    def test_initial_batch_delete_reports_not_found_when_target_disappears_after_preflight(self):
        """初次批量删除在预检后并发消失时返回 NOT_FOUND，即使操作者全量可见。"""
        target = Users.objects.create_user(
            username="initial-concurrent-target",
            password="admin123",
            name="初次并发消失目标",
            is_active=1,
        )
        self.client.force_authenticate(user=self.user)
        original_load = users_views.GrantBoundary.load

        def delete_target_then_load(actor, permission):
            Users.objects.filter(id=target.id).delete()
            return original_load(actor, permission)

        with patch.object(
            users_views.GrantBoundary,
            "load",
            side_effect=delete_target_then_load,
        ):
            response = self.client.delete(
                "/api/v1/system/users/",
                {"ids": [target.id]},
                format="json",
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        failure = response.json()["data"]["failures"][0]
        self.assertEqual(failure["errorCode"], "NOT_FOUND")
        self.assertEqual(failure["message"], "用户不存在")
        self.assertFalse(Users.objects.filter(id=target.id).exists())

    def test_role_batch_delete_reports_protected_item_and_deletes_other_items(self):
        """系统角色失败不应阻塞同批普通角色。"""
        protected = Roles.objects.get(name="超级管理员")
        target = Roles.objects.create(name="批量可删除角色", code="batch-delete-role", status=1)

        response = self.client.delete(
            "/api/v1/system/roles/",
            {"ids": [protected.id, target.id]},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["status"], "partial_failed")
        self.assertEqual(result["successItems"][0]["objectId"], str(target.id))
        self.assertEqual(result["failures"][0]["errorCode"], "PROTECTED_OBJECT")
        self.assertFalse(result["failures"][0]["retryable"])
        self.assertTrue(Roles.objects.filter(id=protected.id).exists())
        self.assertFalse(Roles.objects.filter(id=target.id).exists())

    def test_role_delete_stays_successful_when_cache_invalidation_raises(self):
        """数据库删除已提交时，缓存失效异常不能伪装成删除失败。"""
        target = Roles.objects.create(name="缓存异常角色", code="cache-error-role", status=1)
        assigned_user = Users.objects.create_user(
            username="cache-error-user",
            password="admin123",
            name="缓存异常用户",
            is_active=1,
        )
        assigned_user.roles.add(target)

        with patch(
            "drf_admin.apps.system.views.roles.clear_user_permission_cache",
            side_effect=RuntimeError("cache unavailable"),
        ):
            response = self.client.delete(
                "/api/v1/system/roles/",
                {"ids": [target.id]},
                format="json",
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["status"], "succeeded")
        self.assertEqual(result["successCount"], 1)
        self.assertEqual(result["failedCount"], 0)
        self.assertFalse(Roles.objects.filter(id=target.id).exists())

    def test_notice_json_batch_delete_and_retry_published_item(self):
        """通知 JSON body 返回逐条结果，撤回后可通过重试删除。"""
        pending = Notices.objects.create(
            title="批量待删除通知",
            content="内容",
            target_type=1,
            publish_status=0,
        )
        published = Notices.objects.create(
            title="批量已发布通知",
            content="内容",
            target_type=1,
            publish_status=1,
        )

        response = self.client.delete(
            "/api/v1/system/notices/",
            {"ids": [pending.id, published.id]},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["status"], "partial_failed")
        self.assertEqual(result["successItems"][0]["objectId"], str(pending.id))
        self.assertEqual(result["failures"][0]["objectId"], str(published.id))
        self.assertEqual(result["failures"][0]["errorCode"], "PUBLISHED_OBJECT")
        self.assertTrue(result["failures"][0]["retryable"])
        self.assertFalse(Notices.objects.filter(id=pending.id).exists())

        Notices.objects.filter(id=published.id).update(publish_status=-1)
        retry_response = self.client.post(
            "/api/v1/system/notices/batch-delete/retry/",
            {"ids": [published.id]},
            format="json",
        )

        self.assertEqual(retry_response.status_code, status.HTTP_200_OK)
        retry_result = retry_response.json()["data"]
        self.assertEqual(retry_result["status"], "succeeded")
        self.assertFalse(Notices.objects.filter(id=published.id).exists())

    def test_notice_batch_delete_rechecks_scope_before_locked_delete(self):
        """预检后发布人变更到范围外时，最终锁定删除必须拒绝。"""
        visible_dept = Departments.objects.create(name="通知竞态可见部门", status=1, sort=1)
        hidden_dept = Departments.objects.create(name="通知竞态隐藏部门", status=1, sort=2)
        role = Roles.objects.create(
            name="通知竞态范围角色",
            code="notice-race-scope",
            status=1,
            data_scope=Roles.DATA_SCOPE_DEPT,
        )
        permission = Permissions.objects.create(
            name="通知竞态删除权限",
            type="BUTTON",
            perm="system:notices:delete",
        )
        role.permissions.add(permission)
        scoped_user = Users.objects.create_user(
            username="notice-race-scoped-user",
            password="admin123",
            name="通知竞态操作人",
            dept=visible_dept,
            is_active=1,
        )
        scoped_user.roles.add(role)
        hidden_publisher = Users.objects.create_user(
            username="notice-race-hidden-publisher",
            password="admin123",
            name="通知竞态隐藏发布人",
            dept=hidden_dept,
            is_active=1,
        )
        notice = Notices.objects.create(
            title="通知竞态对象",
            content="内容",
            publisher_id=scoped_user.id,
            publisher_name=scoped_user.username,
            publish_status=0,
        )
        self.client.force_authenticate(user=scoped_user)

        original_scope = notices_views.apply_notice_admin_data_scope
        scope_calls = 0

        def scope_with_race(queryset, user):
            nonlocal scope_calls
            scope_calls += 1
            if scope_calls == 3:
                Notices.objects.filter(id=notice.id).update(
                    publisher_id=hidden_publisher.id,
                )
            return original_scope(queryset, user)

        with patch.object(
            notices_views,
            "apply_notice_admin_data_scope",
            side_effect=scope_with_race,
        ):
            response = self.client.delete(
                "/api/v1/system/notices/",
                {"ids": [notice.id]},
                format="json",
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["status"], "failed")
        self.assertEqual(result["failures"][0]["errorCode"], "NOT_FOUND")
        self.assertTrue(Notices.objects.filter(id=notice.id).exists())
        self.assertEqual(scope_calls, 3)

    def test_notice_comma_path_keeps_result_contract(self):
        """通知历史逗号路径保留兼容性并返回新结果结构。"""
        first = Notices.objects.create(title="兼容通知一", content="内容", target_type=1)
        second = Notices.objects.create(title="兼容通知二", content="内容", target_type=1)

        response = self.client.delete(
            f"/api/v1/system/notices/{first.id},{second.id}",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.json()["data"]
        self.assertEqual(result["totalCount"], 2)
        self.assertEqual(result["successCount"], 2)
        self.assertEqual(
            [item["objectId"] for item in result["successItems"]],
            [str(first.id), str(second.id)],
        )

    def test_batch_delete_rejects_invalid_ids_with_bad_request(self):
        """三类接口对空列表、字符串、布尔值和非正整数统一返回 400。"""
        endpoints = (
            "/api/v1/system/users/",
            "/api/v1/system/roles/",
            "/api/v1/system/notices/",
        )
        for endpoint in endpoints:
            for ids in ([], [0], [-1], ["1"], [True]):
                with self.subTest(endpoint=endpoint, ids=ids):
                    response = self.client.delete(endpoint, {"ids": ids}, format="json")
                    self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
