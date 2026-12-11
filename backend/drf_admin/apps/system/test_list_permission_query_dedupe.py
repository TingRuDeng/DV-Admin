# -*- coding: utf-8 -*-
"""列表序列化字段权限与角色列表查询去重回归测试。"""

from contextlib import contextmanager
from unittest.mock import patch

from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import (
    Departments,
    Notices,
    OperationLog,
    Permissions,
    Roles,
    Users,
)
from drf_admin.apps.system.services.field_permission import (
    MASKED_TEXT,
    apply_notice_field_permissions,
)
from drf_admin.utils.permissions import RBACPermission

LIST_ROWS = 15
FIELD_PERMISSION_CODES = (
    "system:users:query",
    "system:users:field:plain",
    "system:logs:query",
    "system:logs:field:plain",
    "system:notices:query",
    "system:notices:target:plain",
    "system:notices:content:plain",
)


@contextmanager
def count_fresh_permission_reads():
    """包装真实权限查询，记录每次 fresh 参数。"""
    calls: list[bool] = []
    original = RBACPermission.get_user_permissions

    def counting_get_user_permissions(user, *, fresh=False):
        calls.append(fresh)
        return original(user, fresh=fresh)

    with patch.object(
        RBACPermission,
        "get_user_permissions",
        side_effect=counting_get_user_permissions,
    ):
        yield calls


def create_field_permission_operator():
    """创建带字段读取权限的非超管操作人。"""
    role = Roles.objects.create(
        name="列表字段权限角色",
        code="list_field_role",
        status=1,
        data_scope=Roles.DATA_SCOPE_ALL,
    )
    permissions = {}
    for code in FIELD_PERMISSION_CODES:
        permission, _ = Permissions.objects.get_or_create(
            perm=code,
            defaults={"name": code, "type": "BUTTON"},
        )
        role.permissions.add(permission)
        permissions[code] = permission
    operator = Users.objects.create_user(
        username="list_field_operator",
        password="admin123",
        name="列表字段权限操作人",
        is_active=1,
    )
    operator.roles.add(role)
    return operator, role, permissions


class ListFieldPermissionDedupeTestCase(TestCase):
    """用户、日志、通知列表序列化每批只读取一次字段权限。"""

    def setUp(self):
        self.client = APIClient()
        self.operator, self.role, self.permissions = create_field_permission_operator()
        self.client.force_authenticate(user=self.operator)

        self.target_user = Users.objects.create_user(
            username="list_target_0",
            password="admin123",
            name="列表用户0",
            email="u0@example.com",
            mobile="13900000000",
            is_active=1,
        )
        for index in range(1, LIST_ROWS):
            Users.objects.create_user(
                username=f"list_target_{index}",
                password="admin123",
                name=f"列表用户{index}",
                email=f"u{index}@example.com",
                mobile=f"1390000{index:04d}",
                is_active=1,
            )

        for index in range(LIST_ROWS):
            OperationLog.objects.create(
                username=f"日志用户{index}",
                operation="列表权限测试",
                method="GET",
                path=f"/api/v1/system/users/{index}",
                request_body="secret-request",
                response_body="secret-response",
                ip="10.0.0.1",
                status=1,
                execution_time=1,
            )

        for index in range(LIST_ROWS):
            Notices.objects.create(
                title=f"列表通知{index}",
                content=f"通知正文{index}",
                target_type=2,
                target_user_ids=[self.target_user.id],
                publisher_id=self.operator.id,
                publisher_name=self.operator.username,
                publish_status=0,
            )

    def _revoke(self, permission_code):
        self.role.permissions.remove(self.permissions[permission_code])

    def test_users_list_reads_permission_once_and_revoke_masks_immediately(self):
        """用户列表整页最多两次权限读取，撤权后立即脱敏。"""
        with count_fresh_permission_reads() as calls:
            response = self.client.get("/api/v1/system/users/", {"pageSize": 20})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual([flag for flag in calls if flag], [True, True])
        rows = {row["id"]: row for row in response.json()["data"]["list"]}
        self.assertEqual(rows[self.target_user.id]["email"], "u0@example.com")
        self.assertEqual(rows[self.target_user.id]["mobile"], "13900000000")

        self._revoke("system:users:field:plain")
        with count_fresh_permission_reads() as calls:
            response = self.client.get("/api/v1/system/users/", {"pageSize": 20})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual([flag for flag in calls if flag], [True, True])
        rows = {row["id"]: row for row in response.json()["data"]["list"]}
        self.assertEqual(rows[self.target_user.id]["email"], "u*@example.com")
        self.assertEqual(rows[self.target_user.id]["mobile"], "139****0000")

    def test_logs_list_reads_permission_once_and_revoke_masks_immediately(self):
        """操作日志列表整页最多两次权限读取，撤权后立即脱敏。"""
        with count_fresh_permission_reads() as calls:
            response = self.client.get(
                "/api/v1/system/logs/page",
                {"pageNum": 1, "pageSize": 20},
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual([flag for flag in calls if flag], [True, True])
        data = response.json()["data"]
        self.assertEqual(data["total"], LIST_ROWS)
        self.assertEqual(data["list"][0]["requestBody"], "secret-request")
        self.assertEqual(data["list"][0]["ip"], "10.0.0.1")

        self._revoke("system:logs:field:plain")
        with count_fresh_permission_reads() as calls:
            response = self.client.get(
                "/api/v1/system/logs/page",
                {"pageNum": 1, "pageSize": 20},
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual([flag for flag in calls if flag], [True, True])
        data = response.json()["data"]
        self.assertEqual(data["list"][0]["requestBody"], MASKED_TEXT)
        self.assertEqual(data["list"][0]["responseBody"], MASKED_TEXT)
        self.assertEqual(data["list"][0]["ip"], "10.0.0.*")

    def test_notices_list_reads_permission_once_and_revoke_masks_immediately(self):
        """通知列表整页最多两次权限读取，撤权后立即脱敏。"""
        with count_fresh_permission_reads() as calls:
            response = self.client.get("/api/v1/system/notices/page", {"pageSize": 20})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual([flag for flag in calls if flag], [True, True])
        data = response.json()["data"]
        self.assertEqual(data["total"], LIST_ROWS)
        first_notice = next(row for row in data["list"] if row["title"] == "列表通知0")
        self.assertEqual(first_notice["targetUserIds"], [self.target_user.id])
        self.assertEqual(first_notice["content"], "通知正文0")

        self._revoke("system:notices:target:plain")
        self._revoke("system:notices:content:plain")
        with count_fresh_permission_reads() as calls:
            response = self.client.get("/api/v1/system/notices/page", {"pageSize": 20})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual([flag for flag in calls if flag], [True, True])
        data = response.json()["data"]
        first_notice = next(row for row in data["list"] if row["title"] == "列表通知0")
        self.assertEqual(first_notice["targetUserIds"], [])
        self.assertEqual(first_notice["content"], MASKED_TEXT)


class DirectNoticeFieldPermissionDedupeTestCase(TestCase):
    """单条通知脱敏在未传权限快照时也只读一次库。"""

    def test_masking_notice_without_snapshot_reads_permissions_once(self):
        """目标与正文两个权限码复用函数内的一次 fresh 查询。"""
        role = Roles.objects.create(
            name="单条通知权限角色",
            code="single_notice_role",
            status=1,
            data_scope=Roles.DATA_SCOPE_ALL,
        )
        operator = Users.objects.create_user(
            username="single_notice_operator",
            password="admin123",
            name="单条通知操作人",
            is_active=1,
        )
        operator.roles.add(role)
        original = RBACPermission.get_user_permissions
        calls = []

        def counting_get_user_permissions(user, *, fresh=False):
            calls.append(fresh)
            return original(user, fresh=fresh)

        data = {"target_user_ids": [1], "content": "通知正文"}
        with patch.object(
            RBACPermission,
            "get_user_permissions",
            side_effect=counting_get_user_permissions,
        ):
            result = apply_notice_field_permissions(data, operator, mask_content=True)

        self.assertEqual(calls, [True])
        self.assertEqual(result["target_user_ids"], [])
        self.assertEqual(result["content"], MASKED_TEXT)


class RolesListQueryCountTestCase(TestCase):
    """角色列表预取关联数据，查询数与角色条数无关。"""

    def setUp(self):
        self.client = APIClient()
        self.actor = Users.objects.create_superuser(
            username="roles_query_admin",
            password="admin123",
        )
        self.client.force_authenticate(user=self.actor)

        self.role_fixtures = []
        for index in range(10):
            role = Roles.objects.create(
                name=f"查询角色{index}",
                code=f"query_role_{index}",
                status=1,
                data_scope=Roles.DATA_SCOPE_CUSTOM,
                sort=index,
            )
            permissions = []
            for offset in range(3):
                permission, _ = Permissions.objects.get_or_create(
                    perm=f"system:roles:query:{index}:{offset}",
                    defaults={
                        "name": f"角色查询权限{index}-{offset}",
                        "type": "BUTTON",
                    },
                )
                role.permissions.add(permission)
                permissions.append(permission.id)
            departments = []
            for offset in range(2):
                department, _ = Departments.objects.get_or_create(
                    name=f"查询部门{index}-{offset}",
                    defaults={"status": 1, "sort": offset},
                )
                role.data_depts.add(department)
                departments.append(department.id)
            self.role_fixtures.append((role, permissions, departments))

    def test_roles_list_query_count_is_constant_and_relations_are_accurate(self):
        """角色列表 SQL 数量为常数且 permissions/deptIds 准确。"""
        with CaptureQueriesContext(connection) as queries:
            response = self.client.get("/api/v1/system/roles/", {"pageSize": 20})

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertLessEqual(len(queries.captured_queries), 8)

        rows = {row["id"]: row for row in response.json()["data"]["list"]}
        self.assertEqual(len(rows), len(self.role_fixtures))
        for role, permission_ids, department_ids in self.role_fixtures:
            self.assertEqual(set(rows[role.id]["permissions"]), set(permission_ids))
            self.assertEqual(rows[role.id]["deptIds"], department_ids)
