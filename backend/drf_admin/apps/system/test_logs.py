# -*- coding: utf-8 -*-
"""
系统管理 - 操作日志接口与落库中间件测试
"""
import uuid
from datetime import timedelta

from django.core.cache import cache
from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from django.utils import timezone
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Departments, OperationLog, Permissions, Roles, Users
from drf_admin.apps.system.test_helpers import create_admin_user, grant_log_permissions


def create_scoped_log_permission_role(data_scope, permission_codes=()):
    """创建带操作日志查询权限的数据范围角色。"""
    role = Roles.objects.create(
        name=f"日志数据范围角色{data_scope}",
        code=f"log_scope_role_{data_scope}",
        status=1,
        data_scope=data_scope,
    )
    permission, _ = Permissions.objects.get_or_create(
        perm="system:logs:query",
        defaults={"name": "system:logs:query", "type": "BUTTON"},
    )
    role.permissions.add(permission)
    for code in permission_codes:
        permission, _ = Permissions.objects.get_or_create(
            perm=code,
            defaults={"name": code, "type": "BUTTON"},
        )
        role.permissions.add(permission)
    return role


def create_scoped_log_context(permission_codes=()):
    """创建部门范围操作人与范围内外日志。"""
    visible_dept = Departments.objects.create(name="日志范围内部门", status=1, sort=1)
    hidden_dept = Departments.objects.create(name="日志范围外部门", status=1, sort=2)
    role = create_scoped_log_permission_role(
        Roles.DATA_SCOPE_DEPT,
        permission_codes=permission_codes,
    )
    operator = Users.objects.create_user(
        username="log_scope_operator",
        password="admin123",
        name="日志范围操作人",
        dept=visible_dept,
        is_active=1,
    )
    operator.roles.add(role)
    visible_user = Users.objects.create_user(
        username="log_scope_visible_user",
        password="admin123",
        name="日志范围内用户",
        dept=visible_dept,
        is_active=1,
    )
    hidden_user = Users.objects.create_user(
        username="log_scope_hidden_user",
        password="admin123",
        name="日志范围外用户",
        dept=hidden_dept,
        is_active=1,
    )
    visible_log = OperationLog.objects.create(
        user_id=visible_user.id,
        username=visible_user.username,
        operation="范围内操作",
        method="POST",
        path="/api/visible",
        status=1,
        execution_time=100,
    )
    hidden_log = OperationLog.objects.create(
        user_id=hidden_user.id,
        username=hidden_user.username,
        operation="范围外操作",
        method="POST",
        path="/api/hidden",
        status=0,
        execution_time=300,
    )
    return {
        "operator": operator,
        "visible_log": visible_log,
        "hidden_log": hidden_log,
    }


class OperationLogPersistenceTestCase(TestCase):
    """写操作落库行为测试。"""

    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_post_request_is_persisted_with_request_id(self):
        """POST 写操作必须落库，并持久化响应头对应的 request id。"""
        before = OperationLog.objects.count()
        response = self.client.post(
            "/api/v1/system/users/",
            {"username": "audit-log-user", "name": "审计用户", "password": "admin123"},
            format="json",
            HTTP_X_REQUEST_ID="django-audit-request-id",
        )
        logs = OperationLog.objects.filter(method="POST", path__contains="/system/users")
        self.assertTrue(logs.exists())
        self.assertGreater(OperationLog.objects.count(), before)
        log = logs.first()
        self.assertEqual(log.username, self.user.username)
        self.assertEqual(response["X-Request-ID"], "django-audit-request-id")
        self.assertEqual(log.request_id, "django-audit-request-id")
        self.assertEqual(log.error_msg, "")
        self.assertEqual(log.response_body, "")

    def test_failed_post_persists_error_summary_and_response_body(self):
        """失败写操作必须记录可定位且已脱敏的错误摘要。"""
        response = self.client.post(
            "/api/v1/system/users/",
            {"username": "", "name": "", "password": "must-not-leak"},
            format="json",
            HTTP_X_REQUEST_ID="django-audit-failure-id",
        )

        self.assertGreaterEqual(response.status_code, 400)
        log = OperationLog.objects.filter(method="POST", path__contains="/system/users").latest(
            "created_at"
        )
        self.assertEqual(log.request_id, "django-audit-failure-id")
        self.assertEqual(log.status, 0)
        self.assertTrue(log.error_msg)
        self.assertTrue(log.response_body)
        self.assertNotIn("must-not-leak", log.response_body)

    def test_query_params_are_masked_before_persistence(self):
        """旧查询参数字段也必须脱敏，不能绕过结构化上下文的安全规则。"""
        request_id = f"django-query-params-{uuid.uuid4().hex[:8]}"
        response = self.client.post(
            "/api/v1/system/users/?token=django-query-secret&search=visible-term",
            {
                "username": f"query_user_{uuid.uuid4().hex[:8]}",
                "name": "查询用户",
                "password": "admin123",
            },
            format="json",
            HTTP_X_REQUEST_ID=request_id,
        )

        self.assertLess(response.status_code, 400)
        log = OperationLog.objects.get(request_id=request_id)
        self.assertNotIn("django-query-secret", log.query_params)
        self.assertIn("******", log.query_params)
        self.assertIn("visible-term", log.query_params)

    def test_get_request_is_not_persisted(self):
        """GET 读请求不落库，避免审计表被轮询淹没。"""
        self.client.get("/api/v1/system/users/")
        self.assertFalse(OperationLog.objects.filter(method="GET").exists())


class OperationLogPageTestCase(TestCase):
    """操作日志查询端点测试。"""

    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.user = create_admin_user()
        grant_log_permissions(self.user)
        self.client.force_authenticate(user=self.user)
        for index in range(3):
            OperationLog.objects.create(
                username="admin", operation=f"创建用户{index}", method="POST",
                path=f"/api/v1/system/users/{index}", request_id=f"django-request-{index}",
                status=1, execution_time=10,
            )
        OperationLog.objects.create(
            username="admin", operation="删除角色", method="DELETE",
            path="/api/v1/system/roles/1", request_id="django-request-delete-role",
            status=0, execution_time=20,
        )

    def test_page_returns_list_total_and_camel_fields(self):
        """分页结构为 list/total，且字段含 createdAt（对齐前端 LogPageVO）。"""
        response = self.client.get("/api/v1/system/logs/page", {"pageNum": 1, "pageSize": 10})
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.json()["data"]
        self.assertEqual(data["total"], 4)
        self.assertIn("createdAt", data["list"][0])
        self.assertIn("executionTime", data["list"][0])
        self.assertIn("requestId", data["list"][0])

    def test_page_filters_by_operation_keyword(self):
        """按 operation 关键字过滤。"""
        response = self.client.get("/api/v1/system/logs/page", {"operation": "删除"})
        data = response.json()["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["list"][0]["operation"], "删除角色")

    def test_page_filters_by_operator_name_keyword(self):
        """username 查询参数模糊匹配操作日志中的中文姓名。"""
        OperationLog.objects.all().delete()
        OperationLog.objects.create(
            username="zhangsan",
            name="张三丰",
            operation="按姓名操作",
            method="POST",
            path="/api/name",
            status=1,
        )
        OperationLog.objects.create(
            username="lisi",
            name="李四",
            operation="其他操作",
            method="POST",
            path="/api/other",
            status=1,
        )

        response = self.client.get("/api/v1/system/logs/page", {"username": "三丰"})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.json()["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["list"][0]["operation"], "按姓名操作")
        self.assertEqual(data["list"][0]["name"], "张三丰")

    def test_page_filters_by_operator_username_keyword(self):
        """username 查询参数模糊匹配操作人的英文账号。"""
        OperationLog.objects.all().delete()
        OperationLog.objects.create(
            username="jasset_sync",
            name="同步账号",
            operation="同步操作",
            method="POST",
            path="/api/sync",
            status=1,
        )
        OperationLog.objects.create(
            username="other_user",
            name="其他账号",
            operation="其他操作",
            method="POST",
            path="/api/other",
            status=1,
        )

        response = self.client.get("/api/v1/system/logs/page", {"username": "jasset"})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.json()["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["list"][0]["username"], "jasset_sync")

    def test_page_operator_filter_returns_empty_when_account_and_name_not_matched(self):
        """账号与姓名均不匹配时不返回日志。"""
        response = self.client.get(
            "/api/v1/system/logs/page",
            {"username": "不存在的操作人"},
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.json()["data"]["total"], 0)
        self.assertEqual(response.json()["data"]["list"], [])

    def test_page_operator_name_filter_respects_data_scope(self):
        """非超管按姓名筛选时仍不会返回数据范围外的日志。"""
        OperationLog.objects.all().delete()
        context = create_scoped_log_context()
        OperationLog.objects.filter(
            id__in=[context["visible_log"].id, context["hidden_log"].id]
        ).update(name="共享姓名关键字")
        self.client.force_authenticate(user=context["operator"])

        response = self.client.get(
            "/api/v1/system/logs/page",
            {"username": "共享姓名关键字"},
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.json()["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["list"][0]["username"], context["visible_log"].username)

    def test_page_filters_by_exact_request_id(self):
        """按 requestId 精确过滤，避免链路标识被模糊命中。"""
        response = self.client.get(
            "/api/v1/system/logs/page",
            {"requestId": "django-request-1"},
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.json()["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["list"][0]["requestId"], "django-request-1")

    def test_page_rejects_overlong_request_id(self):
        """requestId 查询值沿用审计链路标识的 64 字符上限。"""
        response = self.client.get(
            "/api/v1/system/logs/page",
            {"requestId": "x" * 65},
        )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_detail_returns_single_log(self):
        """详情接口返回指定日志，并保持 camelCase 字段契约。"""
        log = OperationLog.objects.get(operation="删除角色")

        response = self.client.get(f"/api/v1/system/logs/{log.id}")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.json()["data"]
        self.assertEqual(data["id"], log.id)
        self.assertEqual(data["operation"], "删除角色")
        self.assertIn("responseStatus", data)
        self.assertIn("requestId", data)

    def test_detail_returns_404_for_missing_log(self):
        """不存在或不可见的日志统一返回 404。"""
        response = self.client.get("/api/v1/system/logs/999999")

        self.assertEqual(response.status_code, status.HTTP_404_NOT_FOUND)

    def test_page_pagination_navigates_second_page(self):
        """pageNum 驱动真实翻页。"""
        first = self.client.get("/api/v1/system/logs/page", {"pageNum": 1, "pageSize": 2}).json()["data"]
        second = self.client.get("/api/v1/system/logs/page", {"pageNum": 2, "pageSize": 2}).json()["data"]
        self.assertEqual(first["total"], 4)
        self.assertEqual(len(first["list"]), 2)
        self.assertEqual(len(second["list"]), 2)
        first_ids = {row["id"] for row in first["list"]}
        second_ids = {row["id"] for row in second["list"]}
        self.assertTrue(first_ids.isdisjoint(second_ids))

    def test_page_rejects_invalid_status(self):
        """无效 status 参数应返回 400，而不是抛出服务端异常。"""
        response = self.client.get("/api/v1/system/logs/page", {"status": "invalid"})
        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_page_rejects_invalid_pagination(self):
        """无效分页参数应返回 400，避免把外部输入转换错误暴露为 500。"""
        response = self.client.get("/api/v1/system/logs/page", {"pageNum": "invalid"})
        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_dept_data_scope_filters_logs_by_actor_dept(self):
        """部门数据范围只返回本部门用户产生的操作日志。"""
        OperationLog.objects.all().delete()
        visible_dept = Departments.objects.create(name="日志可见部门", status=1, sort=1)
        hidden_dept = Departments.objects.create(name="日志隐藏部门", status=1, sort=2)
        role = create_scoped_log_permission_role(Roles.DATA_SCOPE_DEPT)
        scoped_user = Users.objects.create_user(
            username="log_scoped_admin",
            password="admin123",
            name="日志范围管理员",
            dept=visible_dept,
            is_active=1,
        )
        scoped_user.roles.add(role)
        visible_user = Users.objects.create_user(
            username="log_visible_user",
            password="admin123",
            name="日志可见用户",
            dept=visible_dept,
            is_active=1,
        )
        hidden_user = Users.objects.create_user(
            username="log_hidden_user",
            password="admin123",
            name="日志隐藏用户",
            dept=hidden_dept,
            is_active=1,
        )
        visible_log = OperationLog.objects.create(
            user_id=visible_user.id,
            username=visible_user.username,
            operation="可见操作",
            method="POST",
            path="/api/visible",
            status=1,
        )
        hidden_log = OperationLog.objects.create(
            user_id=hidden_user.id,
            username=hidden_user.username,
            operation="隐藏操作",
            method="POST",
            path="/api/hidden",
            status=1,
        )
        self.client.force_authenticate(user=scoped_user)

        response = self.client.get("/api/v1/system/logs/page", {"pageNum": 1, "pageSize": 20})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        operations = {item["operation"] for item in response.data["data"]["list"]}
        self.assertIn("可见操作", operations)
        self.assertNotIn("隐藏操作", operations)
        self.assertEqual(
            self.client.get(f"/api/v1/system/logs/{visible_log.id}").status_code,
            status.HTTP_200_OK,
        )
        self.assertEqual(
            self.client.get(f"/api/v1/system/logs/{hidden_log.id}").status_code,
            status.HTTP_404_NOT_FOUND,
        )

    def test_sensitive_log_fields_are_masked_without_plain_permission(self):
        """无字段原文权限时，日志请求体、响应体和 IP 应脱敏。"""
        OperationLog.objects.all().delete()
        log = OperationLog.objects.create(
            username="admin",
            operation="敏感日志",
            method="POST",
            path="/api/sensitive",
            request_body='{"password":"secret","mobile":"13800138000"}',
            response_body='{"token":"secret-token","ok":true}',
            request_context={
                "body": {"email": "secret@example.com"},
                "query": {"search": "private-term"},
                "pathParams": {"userId": "7"},
                "selectedHeaders": {
                    "content-type": "application/json",
                    "referer": "https://example.test/private",
                },
                "bodyHash": "a" * 64,
            },
            ip="192.168.1.20",
            status=1,
        )

        response = self.client.get("/api/v1/system/logs/page", {"operation": "敏感日志"})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        item = response.data["data"]["list"][0]
        self.assertEqual(item["request_body"], "[已脱敏]")
        self.assertEqual(item["response_body"], "[已脱敏]")
        self.assertEqual(item["ip"], "192.168.1.*")
        context = item["request_context"]
        self.assertEqual(context["body"], "[已脱敏]")
        self.assertEqual(context["query"], "[已脱敏]")
        self.assertEqual(context["pathParams"], "[已脱敏]")
        self.assertEqual(context["selectedHeaders"]["content-type"], "application/json")
        self.assertEqual(context["selectedHeaders"]["referer"], "[已脱敏]")
        detail = self.client.get(f"/api/v1/system/logs/{log.id}").data["data"]
        self.assertEqual(detail["request_body"], "[已脱敏]")
        self.assertEqual(detail["response_body"], "[已脱敏]")
        self.assertEqual(detail["ip"], "192.168.1.*")
        self.assertEqual(detail["request_context"]["body"], "[已脱敏]")

    def test_sensitive_log_fields_keep_plain_with_permission(self):
        """拥有字段原文权限时，日志敏感字段返回原文。"""
        role = self.user.roles.first()
        permission, _ = Permissions.objects.get_or_create(
            perm="system:logs:field:plain",
            defaults={"name": "system:logs:field:plain", "type": "BUTTON"},
        )
        role.permissions.add(permission)
        cache.delete(f"user_info_{self.user.id}_perms")
        OperationLog.objects.all().delete()
        OperationLog.objects.create(
            username="admin",
            operation="原文字段日志",
            method="POST",
            path="/api/plain",
            request_body='{"password":"secret"}',
            response_body='{"token":"secret-token"}',
            request_context={
                "body": {"email": "plain@example.com"},
                "query": {"search": "plain-term"},
                "pathParams": {"userId": "7"},
                "selectedHeaders": {"referer": "https://example.test/plain"},
            },
            ip="10.0.0.8",
            status=1,
        )

        response = self.client.get("/api/v1/system/logs/page", {"operation": "原文字段日志"})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        item = response.data["data"]["list"][0]
        self.assertEqual(item["request_body"], '{"password":"secret"}')
        self.assertEqual(item["response_body"], '{"token":"secret-token"}')
        self.assertEqual(item["ip"], "10.0.0.8")
        self.assertEqual(item["request_context"]["body"]["email"], "plain@example.com")
        self.assertEqual(item["request_context"]["query"]["search"], "plain-term")
        self.assertEqual(item["request_context"]["selectedHeaders"]["referer"], "https://example.test/plain")

    def test_visit_stats_shape(self):
        """访问统计返回汇总字段。"""
        data = self.client.get("/api/v1/system/logs/visit-stats").json()["data"]
        self.assertEqual(data["totalCount"], 4)
        self.assertEqual(data["successCount"], 3)
        self.assertEqual(data["failCount"], 1)
        self.assertIn("topUsers", data)

    def test_visit_stats_and_trend_follow_data_scope(self):
        """统计与趋势只能聚合当前用户可见日志。"""
        OperationLog.objects.all().delete()
        context = create_scoped_log_context()
        self.client.force_authenticate(user=context["operator"])

        stats = self.client.get("/api/v1/system/logs/visit-stats").json()["data"]
        trend = self.client.get("/api/v1/system/logs/visit-trend").json()["data"]

        self.assertEqual(stats["totalCount"], 1)
        self.assertEqual(stats["successCount"], 1)
        self.assertEqual(stats["failCount"], 0)
        self.assertEqual(stats["avgExecutionTime"], 100)
        self.assertEqual(stats["topUsers"][0]["username"], context["visible_log"].username)
        self.assertEqual(sum(item["count"] for item in trend), 1)

    def test_visit_stats_top_users_and_paths_cover_all_logs(self):
        """Top 统计应覆盖全量日志，不能只统计最近 1000 条。"""
        OperationLog.objects.all().delete()
        OperationLog.objects.bulk_create(
            [
                OperationLog(
                    username="历史高频用户",
                    operation="历史操作",
                    method="GET",
                    path="/api/history/hot",
                    status=1,
                    execution_time=20,
                )
                for _ in range(20)
            ]
        )
        OperationLog.objects.bulk_create(
            [
                OperationLog(
                    username=f"recent_user_{index}",
                    operation="近期操作",
                    method="GET",
                    path=f"/api/recent/{index}",
                    status=1,
                    execution_time=10,
                )
                for index in range(1000)
            ]
        )

        data = self.client.get("/api/v1/system/logs/visit-stats").json()["data"]

        self.assertEqual(data["totalCount"], 1020)
        self.assertEqual(data["avgExecutionTime"], 10)
        self.assertEqual(data["topUsers"][0], {"username": "历史高频用户", "count": 20})
        self.assertEqual(data["topPaths"][0], {"path": "/api/history/hot", "count": 20})

    def test_visit_trend_shape(self):
        """访问趋势返回按日聚合列表。"""
        data = self.client.get("/api/v1/system/logs/visit-trend").json()["data"]
        self.assertIsInstance(data, list)
        self.assertTrue(all("date" in row and "count" in row for row in data))

    def test_visit_trend_uses_database_daily_aggregation(self):
        """趋势查询只拉取每日聚合行，不把范围内日志逐条载入 Python。"""
        with CaptureQueriesContext(connection) as queries:
            response = self.client.get("/api/v1/system/logs/visit-trend")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertTrue(
            any(
                "GROUP BY" in query["sql"].upper()
                and "created_at" in query["sql"]
                for query in queries.captured_queries
            )
        )

    def test_visit_trend_rejects_invalid_date(self):
        """访问趋势日期参数非法时应返回 400。"""
        response = self.client.get("/api/v1/system/logs/visit-trend", {"startDate": "not-a-date"})
        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_visit_trend_rejects_reversed_range(self):
        """开始时间晚于结束时间时拒绝查询。"""
        response = self.client.get(
            "/api/v1/system/logs/visit-trend",
            {
                "startDate": "2026-01-02T00:00:00",
                "endDate": "2026-01-01T00:00:00",
            },
        )
        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_visit_trend_rejects_range_over_366_days(self):
        """访问趋势最多允许 366 个自然日。"""
        response = self.client.get(
            "/api/v1/system/logs/visit-trend",
            {
                "startDate": "2025-01-01T00:00:00",
                "endDate": "2026-01-02T00:00:00",
            },
        )
        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_visit_trend_accepts_exactly_366_days(self):
        """自然日数量恰好为 366 时仍允许查询。"""
        response = self.client.get(
            "/api/v1/system/logs/visit-trend",
            {
                "startDate": "2025-01-01T00:00:00",
                "endDate": "2026-01-01T00:00:00",
            },
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(len(response.json()["data"]), 366)

    def test_delete_logs_by_ids(self):
        """按 ID 批量删除日志（删除操作本身也会被审计，故按目标 ID 校验）。"""
        ids_to_delete = [log.id for log in OperationLog.objects.all()[:2]]
        self.client.delete(f"/api/v1/system/logs/{','.join(str(i) for i in ids_to_delete)}")
        self.assertFalse(OperationLog.objects.filter(id__in=ids_to_delete).exists())

    def test_delete_rejects_invalid_ids(self):
        """批量删除 ID 非法时应返回 400，不能抛出未处理 ValueError。"""
        response = self.client.delete("/api/v1/system/logs/1,invalid")
        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_delete_logs_is_atomic_across_data_scope(self):
        """批量目标混入范围外日志时全部拒绝。"""
        OperationLog.objects.all().delete()
        context = create_scoped_log_context(("system:logs:delete",))
        self.client.force_authenticate(user=context["operator"])

        response = self.client.delete(
            f"/api/v1/system/logs/{context['visible_log'].id},{context['hidden_log'].id}"
        )

        self.assertEqual(response.status_code, status.HTTP_404_NOT_FOUND)
        self.assertTrue(OperationLog.objects.filter(id=context["visible_log"].id).exists())
        self.assertTrue(OperationLog.objects.filter(id=context["hidden_log"].id).exists())

    def test_clear_old_logs_only_deletes_visible_logs(self):
        """历史日志清理也必须遵守当前用户的数据范围。"""
        OperationLog.objects.all().delete()
        context = create_scoped_log_context(("system:logs:delete",))
        old_time = timezone.now() - timedelta(days=31)
        OperationLog.objects.filter(
            id__in=[context["visible_log"].id, context["hidden_log"].id]
        ).update(created_at=old_time)
        self.client.force_authenticate(user=context["operator"])

        response = self.client.delete("/api/v1/system/logs/clear/30")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertFalse(OperationLog.objects.filter(id=context["visible_log"].id).exists())
        self.assertTrue(OperationLog.objects.filter(id=context["hidden_log"].id).exists())


class OperationLogPermissionTestCase(TestCase):
    """操作日志权限校验测试。"""

    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.user = create_admin_user()  # 未授予 system:logs:query
        self.client.force_authenticate(user=self.user)

    def test_page_requires_logs_query_permission(self):
        """缺少 system:logs:query 时拒绝访问。"""
        response = self.client.get("/api/v1/system/logs/page")
        self.assertEqual(response.status_code, status.HTTP_403_FORBIDDEN)

    def test_detail_requires_logs_query_permission(self):
        """缺少 system:logs:query 时拒绝访问日志详情。"""
        log = OperationLog.objects.create(operation="受限日志", method="POST", path="/api/restricted")

        response = self.client.get(f"/api/v1/system/logs/{log.id}")

        self.assertEqual(response.status_code, status.HTTP_403_FORBIDDEN)
