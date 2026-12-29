# -*- coding: utf-8 -*-
"""用户导入导出双后端共享契约测试。"""

import base64
import csv
import io
from unittest.mock import patch

from django.core.cache import cache
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from openpyxl import Workbook, load_workbook
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Departments, Permissions, Roles, Users
from drf_admin.apps.system.services.user_import_export import (
    ImportContext,
    _collect_data_rows,
    sanitize_csv_cell,
)
from drf_admin.apps.system.test_helpers import create_admin_user
from drf_admin.utils.import_lookup import MAX_IMPORT_DATA_ROWS


def grant_permission(user: Users, code: str) -> None:
    permission, _ = Permissions.objects.get_or_create(
        perm=code,
        defaults={"name": code, "type": "BUTTON"},
    )
    user.roles.first().permissions.add(permission)
    cache.delete(f"user_info_{user.id}_perms")


def create_dept_scoped_user_context(permission_codes: tuple[str, ...] = ()):
    visible_dept = Departments.objects.create(name="导入范围内部门", status=1, sort=1)
    hidden_dept = Departments.objects.create(name="导入范围外部门", status=1, sort=2)
    role = Roles.objects.create(
        name="导入数据范围角色",
        code="import_scope_role",
        status=1,
        data_scope=Roles.DATA_SCOPE_DEPT,
    )
    for code in ("system:users:query", *permission_codes):
        permission, _ = Permissions.objects.get_or_create(
            perm=code,
            defaults={"name": code, "type": "BUTTON"},
        )
        role.permissions.add(permission)
    operator = Users.objects.create_user(
        username="import_scope_operator",
        password="admin123",
        dept=visible_dept,
        is_active=1,
    )
    operator.roles.add(role)
    visible_user = Users.objects.create_user(
        username="import_scope_visible",
        password="admin123",
        dept=visible_dept,
        is_active=1,
    )
    hidden_user = Users.objects.create_user(
        username="import_scope_hidden",
        password="admin123",
        dept=hidden_dept,
        is_active=1,
    )
    return {
        "operator": operator,
        "visible_dept": visible_dept,
        "hidden_dept": hidden_dept,
        "visible_user": visible_user,
        "hidden_user": hidden_user,
    }


def build_import_file(rows: list[list[str]]) -> SimpleUploadedFile:
    workbook = Workbook()
    worksheet = workbook.active
    worksheet.append(
        ["用户名*", "姓名", "邮箱", "手机号", "性别", "部门ID", "角色ID(多个用逗号分隔)"]
    )
    for row in rows:
        worksheet.append(row)
    buffer = io.BytesIO()
    workbook.save(buffer)
    workbook.close()
    return SimpleUploadedFile(
        "users.xlsx",
        buffer.getvalue(),
        content_type="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    )


class UserImportExportTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_template_returns_base64_xlsx_contract(self):
        grant_permission(self.user, "system:users:import")

        response = self.client.get("/api/v1/system/users/template")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.data["data"]
        self.assertEqual(result["filename"], "用户导入模板.xlsx")
        self.assertEqual(
            result["contentType"],
            "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        )
        workbook = load_workbook(io.BytesIO(base64.b64decode(result["content"])), read_only=True)
        self.assertEqual(workbook.active["A1"].value, "用户名*")
        workbook.close()

    def test_export_follows_data_scope_and_field_masking(self):
        context = create_dept_scoped_user_context(("system:users:export",))
        visible_user = context["visible_user"]
        visible_user.email = "visible@example.com"
        visible_user.mobile = "13800138000"
        visible_user.save(update_fields=("email", "mobile"))
        context["hidden_user"].email = "hidden@example.com"
        context["hidden_user"].save(update_fields=("email",))
        self.client.force_authenticate(user=context["operator"])

        response = self.client.post("/api/v1/system/users/export/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        result = response.data["data"]
        self.assertEqual(result["contentType"], "text/csv;charset=utf-8")
        rows = list(
            csv.reader(
                io.StringIO(base64.b64decode(result["content"]).decode("utf-8-sig"))
            )
        )
        exported = {row[0]: row for row in rows[1:]}
        self.assertIn(visible_user.username, exported)
        self.assertNotIn(context["hidden_user"].username, exported)
        self.assertEqual(exported[visible_user.username][2], "v******@example.com")
        self.assertEqual(exported[visible_user.username][3], "138****8000")

    def test_export_is_repeatable_without_writes(self):
        grant_permission(self.user, "system:users:export")
        first = self.client.post("/api/v1/system/users/export/")
        second = self.client.post("/api/v1/system/users/export/")

        self.assertEqual(first.status_code, status.HTTP_200_OK)
        self.assertEqual(second.status_code, status.HTTP_200_OK)
        self.assertEqual(first.data["data"], second.data["data"])

    def test_sanitize_csv_cell_escapes_formulas_and_keeps_normal_values(self):
        cases = {
            "=HYPERLINK(...)": "'=HYPERLINK(...)",
            "+cmd": "'+cmd",
            "-1+1": "'-1+1",
            "@SUM(A1)": "'@SUM(A1)",
            " =1+1": "' =1+1",
            "\t=1+1": "'\t=1+1",
            "\r=1+1": "'\r=1+1",
            "\n=1+1": "'\n=1+1",
            "\tplain": "'\tplain",
            "normal_user": "normal_user",
            "普通姓名": "普通姓名",
            "": "",
        }
        for raw, expected in cases.items():
            with self.subTest(raw=raw):
                self.assertEqual(sanitize_csv_cell(raw), expected)

    def test_export_sanitizes_formula_cells_and_keeps_normal_fields(self):
        grant_permission(self.user, "system:users:export")
        formula_values = [
            '=HYPERLINK("http://example.com")',
            "+cmd",
            "-1+1",
            "@SUM(A1)",
            " =1+1",
            "\t=1+1",
        ]
        for index, value in enumerate(formula_values):
            Users.objects.create_user(
                username=f"formula_export_{index}",
                password="admin123",
                name=value,
                is_active=1,
            )
        normal = Users.objects.create_user(
            username="normal_export_field",
            password="admin123",
            name="普通姓名",
            is_active=1,
        )

        response = self.client.post("/api/v1/system/users/export/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        rows = list(
            csv.reader(
                io.StringIO(base64.b64decode(response.data["data"]["content"]).decode("utf-8-sig"))
            )
        )
        self.assertEqual(rows[0], ["用户名", "姓名", "邮箱", "手机号", "状态", "创建时间"])
        exported = {row[0]: row for row in rows[1:]}
        for index, value in enumerate(formula_values):
            with self.subTest(value=value):
                self.assertEqual(exported[f"formula_export_{index}"][1], "'" + value)
        self.assertEqual(exported[normal.username][0], normal.username)
        self.assertEqual(exported[normal.username][1], normal.name)
        self.assertEqual(exported[normal.username][4], "启用")

    def test_export_role_filter_aliases_and_data_scope(self):
        context = create_dept_scoped_user_context(("system:users:export",))
        target_role = Roles.objects.create(name="导出筛选角色", code="export_role", status=1)
        context["visible_user"].roles.add(target_role)
        context["hidden_user"].roles.add(target_role)
        other_visible = Users.objects.create_user(
            username="export_other_visible",
            password="admin123",
            dept=context["visible_dept"],
            is_active=1,
        )
        self.client.force_authenticate(user=context["operator"])

        def exported_usernames(response):
            self.assertEqual(response.status_code, status.HTTP_200_OK, response.data)
            result = response.data["data"]
            rows = list(
                csv.reader(
                    io.StringIO(base64.b64decode(result["content"]).decode("utf-8-sig"))
                )
            )
            return {row[0] for row in rows[1:]}

        for key in ("roleId", "role_id"):
            response = self.client.post(
                f"/api/v1/system/users/export/?{key}={target_role.id}"
            )
            self.assertEqual(
                exported_usernames(response),
                {context["visible_user"].username},
            )
        body_response = self.client.post(
            "/api/v1/system/users/export/",
            {"roleId": target_role.id},
            format="json",
        )
        self.assertEqual(
            exported_usernames(body_response),
            {context["visible_user"].username},
        )
        self.assertNotIn(other_visible.username, exported_usernames(body_response))
        invalid_response = self.client.post(
            "/api/v1/system/users/export/?roleId=abc",
        )
        self.assertEqual(invalid_response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_export_role_id_body_overrides_query_and_validates_strictly(self):
        context = create_dept_scoped_user_context(("system:users:export",))
        query_role = Roles.objects.create(name="导出Query角色", code="export_query_role", status=1)
        body_role = Roles.objects.create(name="导出Body角色", code="export_body_role", status=1)
        query_role_user = Users.objects.create_user(
            username="export_query_role_user",
            password="admin123",
            dept=context["visible_dept"],
            is_active=1,
        )
        query_role_user.roles.add(query_role)
        body_role_user = Users.objects.create_user(
            username="export_body_role_user",
            password="admin123",
            dept=context["visible_dept"],
            is_active=1,
        )
        body_role_user.roles.add(body_role)
        self.client.force_authenticate(user=context["operator"])

        def exported_usernames(response):
            self.assertEqual(response.status_code, status.HTTP_200_OK, response.data)
            result = response.data["data"]
            rows = list(
                csv.reader(
                    io.StringIO(base64.b64decode(result["content"]).decode("utf-8-sig"))
                )
            )
            return {row[0] for row in rows[1:]}

        body_wins = self.client.post(
            f"/api/v1/system/users/export/?roleId={query_role.id}",
            {"roleId": body_role.id},
            format="json",
        )
        self.assertEqual(exported_usernames(body_wins), {body_role_user.username})

        snake_body_wins = self.client.post(
            f"/api/v1/system/users/export/?roleId={query_role.id}",
            {"role_id": body_role.id},
            format="json",
        )
        self.assertEqual(exported_usernames(snake_body_wins), {body_role_user.username})

        invalid_query_valid_body = self.client.post(
            "/api/v1/system/users/export/?roleId=abc",
            {"roleId": body_role.id},
            format="json",
        )
        self.assertEqual(
            invalid_query_valid_body.status_code,
            status.HTTP_400_BAD_REQUEST,
        )

        null_body_preserves_query = self.client.post(
            f"/api/v1/system/users/export/?roleId={query_role.id}",
            {"roleId": None},
            format="json",
        )
        self.assertEqual(
            exported_usernames(null_body_preserves_query),
            {query_role_user.username},
        )

        for invalid_body in ({"roleId": True}, {"roleId": "1.5"}, {"roleId": 1.5}, {"roleId": ""}):
            response = self.client.post(
                "/api/v1/system/users/export/",
                invalid_body,
                format="json",
            )
            self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_import_creates_valid_user_with_roles(self):
        grant_permission(self.user, "system:users:import")
        grant_permission(self.user, "system:users:field:write")
        department = create_dept_scoped_user_context()["visible_dept"]
        role = Roles.objects.create(name="导入角色", code="import_role", status=1)
        uploaded = build_import_file(
            [
                [
                    "xlsx_import_user",
                    "导入用户",
                    "xlsx-import@example.com",
                    "13800138001",
                    "1",
                    str(department.id),
                    str(role.id),
                ]
            ]
        )

        response = self.client.post(
            f"/api/v1/system/users/import?deptId={department.id}",
            {"file": uploaded},
            format="multipart",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["data"]["validCount"], 1)
        self.assertEqual(response.data["data"]["invalidCount"], 0)
        created = Users.objects.get(username="xlsx_import_user")
        self.assertEqual(created.dept_id, department.id)
        self.assertEqual(list(created.roles.values_list("id", flat=True)), [role.id])

    def test_retrying_same_import_skips_existing_rows_without_duplicates(self):
        """重复提交同一文件时只报告跳过，不重复创建用户。"""
        grant_permission(self.user, "system:users:import")
        username = "idempotent_import_user"
        first = self.client.post(
            "/api/v1/system/users/import",
            {"file": build_import_file([[username, "幂等用户", "", "", "0", "", ""]])},
            format="multipart",
        )
        second = self.client.post(
            "/api/v1/system/users/import",
            {"file": build_import_file([[username, "幂等用户", "", "", "0", "", ""]])},
            format="multipart",
        )

        self.assertEqual(first.status_code, status.HTTP_200_OK)
        self.assertEqual(first.data["data"]["validCount"], 1)
        self.assertEqual(first.data["data"]["skippedCount"], 0)
        self.assertEqual(second.status_code, status.HTTP_200_OK)
        self.assertEqual(second.data["data"]["validCount"], 0)
        self.assertEqual(second.data["data"]["skippedCount"], 1)
        self.assertEqual(second.data["data"]["invalidCount"], 0)
        self.assertEqual(Users.objects.filter(username=username).count(), 1)

    def test_import_unique_constraint_race_is_reported_as_skip(self):
        """预查询之后发生唯一约束冲突时也返回幂等跳过结果。"""
        grant_permission(self.user, "system:users:import")
        username = "raced_import_user"
        Users.objects.create_user(username=username, password="admin123")
        empty_context = ImportContext({}, {}, set(), set())
        with patch(
            "drf_admin.apps.system.services.user_import_export._build_context",
            return_value=empty_context,
        ):
            response = self.client.post(
                "/api/v1/system/users/import",
                {"file": build_import_file([[username, "竞态用户", "", "", "0", "", ""]])},
                format="multipart",
            )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["data"]["validCount"], 0)
        self.assertEqual(response.data["data"]["skippedCount"], 1)
        self.assertEqual(response.data["data"]["invalidCount"], 0)

    def test_import_rolls_back_when_second_save_fails(self):
        """意外保存失败时不能留下前面已写入的部分用户。"""
        grant_permission(self.user, "system:users:import")
        usernames = ["atomic_import_first", "atomic_import_second"]
        uploaded = build_import_file(
            [[username, "原子导入", "", "", "0", "", ""] for username in usernames]
        )
        original_create_user = Users.objects.create_user
        create_count = 0

        def fail_on_second_save(*args, **kwargs):
            nonlocal create_count
            create_count += 1
            if create_count == 2:
                raise RuntimeError("simulated persistence failure")
            return original_create_user(*args, **kwargs)

        with patch.object(Users.objects, "create_user", side_effect=fail_on_second_save):
            response = self.client.post(
                "/api/v1/system/users/import",
                {"file": uploaded},
                format="multipart",
            )

        self.assertEqual(response.status_code, status.HTTP_500_INTERNAL_SERVER_ERROR)
        self.assertFalse(Users.objects.filter(username__in=usernames).exists())

    def test_import_rejects_department_outside_data_scope(self):
        context = create_dept_scoped_user_context(("system:users:import",))
        self.client.force_authenticate(user=context["operator"])
        uploaded = build_import_file(
            [
                [
                    "hidden_import_user",
                    "范围外导入",
                    "",
                    "",
                    "0",
                    str(context["hidden_dept"].id),
                    "",
                ]
            ]
        )

        response = self.client.post(
            "/api/v1/system/users/import",
            {"file": uploaded},
            format="multipart",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["data"]["validCount"], 0)
        self.assertEqual(response.data["data"]["invalidCount"], 1)
        self.assertIn("目标部门超出", response.data["data"]["messageList"][0])
        self.assertFalse(Users.objects.filter(username="hidden_import_user").exists())

    def test_import_permission_rejection_does_not_reserve_unique_value(self):
        """权限拒绝行不能污染同文件后续行的唯一字段判定。"""
        context = create_dept_scoped_user_context(("system:users:import",))
        self.client.force_authenticate(user=context["operator"])
        denied_permission = Permissions.objects.create(
            name="导入越权权限",
            perm="outside:write",
            type="BUTTON",
        )
        denied_role = Roles.objects.create(
            name="导入越权角色",
            code="import_outside_role",
            status=1,
            data_scope=Roles.DATA_SCOPE_DEPT,
        )
        denied_role.permissions.add(denied_permission)
        username = "permission_retry_import"
        uploaded = build_import_file(
            [
                [username, "拒绝行", "", "", "0", str(context["visible_dept"].id), str(denied_role.id)],
                [username, "有效行", "", "", "0", str(context["visible_dept"].id), ""],
            ]
        )

        response = self.client.post(
            "/api/v1/system/users/import",
            {"file": uploaded},
            format="multipart",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["data"]["validCount"], 1)
        self.assertEqual(response.data["data"]["invalidCount"], 1)
        self.assertEqual(response.data["data"]["skippedCount"], 0)
        self.assertEqual(Users.objects.filter(username=username).count(), 1)

    def test_import_rejects_legacy_xls(self):
        grant_permission(self.user, "system:users:import")
        uploaded = SimpleUploadedFile("users.xls", b"legacy", content_type="application/vnd.ms-excel")

        response = self.client.post(
            "/api/v1/system/users/import",
            {"file": uploaded},
            format="multipart",
        )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertIn("仅支持 .xlsx", str(response.data))

    def test_import_rejects_more_than_500_non_empty_rows_before_lookup(self):
        grant_permission(self.user, "system:users:import")
        uploaded = build_import_file(
            [
                [f"over_limit_{index}", "超限用户", "", "", "0", "", ""]
                for index in range(MAX_IMPORT_DATA_ROWS + 1)
            ]
        )

        with patch(
            "drf_admin.apps.system.services.user_import_export._build_context"
        ) as build_context_mock:
            response = self.client.post(
                "/api/v1/system/users/import",
                {"file": uploaded},
                format="multipart",
            )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertEqual(response.data["code"], 40000)
        self.assertIn("导入数据行数不能超过 500 行", str(response.data))
        build_context_mock.assert_not_called()
        self.assertFalse(Users.objects.filter(username__startswith="over_limit_").exists())

    def test_import_ignores_empty_rows_and_keeps_partial_rows_for_validation(self):
        grant_permission(self.user, "system:users:import")
        uploaded = build_import_file(
            [
                ["empty_row_skip_valid", "有效用户", "", "", "0", "", ""],
                [None, None, None, None, None, None, None],
                ["", "仅姓名", "", "", "1", "", ""],
                [None] * 7,
                ["   ", "   ", "", "", "", "", ""],
            ]
        )

        response = self.client.post(
            "/api/v1/system/users/import",
            {"file": uploaded},
            format="multipart",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["data"]["validCount"], 1)
        self.assertEqual(response.data["data"]["invalidCount"], 1)
        self.assertEqual(response.data["data"]["skippedCount"], 0)
        self.assertEqual(
            response.data["data"]["messageList"],
            ["第4行: 用户名不能为空"],
        )
        self.assertTrue(Users.objects.filter(username="empty_row_skip_valid").exists())

    def test_collect_data_rows_ignores_trailing_empty_rows_at_limit(self):
        workbook = Workbook()
        worksheet = workbook.active
        worksheet.append(
            ["用户名*", "姓名", "邮箱", "手机号", "性别", "部门ID", "角色ID(多个用逗号分隔)"]
        )
        for index in range(MAX_IMPORT_DATA_ROWS):
            worksheet.append([f"limit_user_{index}", "边界用户", "", "", "0", "", ""])
        for _ in range(3):
            worksheet.append([None] * 7)
        try:
            rows = _collect_data_rows(worksheet)
        finally:
            workbook.close()

        self.assertEqual(len(rows), MAX_IMPORT_DATA_ROWS)
        self.assertEqual(rows[0][0], 2)
        self.assertEqual(rows[-1][0], MAX_IMPORT_DATA_ROWS + 1)

    @override_settings(MAX_UPLOAD_SIZE=4)
    def test_import_rejects_oversize_file_before_parsing(self):
        grant_permission(self.user, "system:users:import")
        uploaded = SimpleUploadedFile("users.xlsx", b"oversize")

        with patch(
            "drf_admin.apps.system.views.users.import_users",
        ) as import_mock:
            response = self.client.post(
                "/api/v1/system/users/import",
                {"file": uploaded},
                format="multipart",
            )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertIn("文件大小不能超过 4 字节", str(response.data))
        import_mock.assert_not_called()
