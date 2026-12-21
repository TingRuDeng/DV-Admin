"""用户列表拼音搜索与下拉选项契约。"""
from django.core.cache import cache
from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Roles, Users
from drf_admin.apps.system.test_helpers import create_admin_user
from drf_admin.apps.system.tests import (
    create_dept_scoped_user_context,
    create_scoped_user_permission_role,
)


class UserSearchPinyinTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.client.force_authenticate(user=create_admin_user())
        self.user = Users.objects.create_user(
            username="employee017",
            password="admin123",
            name="张三",
            is_active=1,
        )

    def _search_usernames(self, search):
        response = self.client.get("/api/v1/system/users/", {"search": search})
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        return {item["username"] for item in response.data["data"]["list"]}

    def test_search_matches_full_pinyin(self):
        self.assertIn("employee017", self._search_usernames("zhangsan"))

    def test_search_matches_pinyin_initials(self):
        self.assertIn("employee017", self._search_usernames("zs"))

    def test_search_terms_are_combined_with_and(self):
        self.assertIn("employee017", self._search_usernames("employee017 zhangsan"))
        self.assertNotIn("employee017", self._search_usernames("employee017 lisi"))
    def test_search_normalizes_full_width_comma(self):
        response = self.client.get(
            "/api/v1/system/users/",
            {"search": "employee017，zhangsan"},
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.data["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual([item["id"] for item in data["list"]], [self.user.id])


class UserOptionsContractTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.client.force_authenticate(user=create_admin_user())

    def test_options_return_complete_user_option_shape(self):
        user = Users.objects.create_user(
            username="employee017",
            password="admin123",
            name="张三",
            is_active=1,
        )

        response = self.client.get("/api/v1/system/users/options/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        option = next(
            item for item in response.json()["data"] if item["username"] == "employee017"
        )
        self.assertEqual(option["id"], user.id)
        self.assertEqual(option["value"], user.id)
        self.assertEqual(option["label"], "张三")
        self.assertIn("zhangsan", option["namePinyin"].split(" "))
        self.assertIn("zs", option["namePinyinInitials"].split(" "))

    def test_options_use_username_when_name_is_empty(self):
        user = Users.objects.create_user(
            username="employee018",
            password="admin123",
            name="",
            is_active=1,
        )

        response = self.client.get("/api/v1/system/users/options/")

        option = next(
            item for item in response.json()["data"] if item["id"] == user.id
        )
        self.assertEqual(option["label"], "employee018")

    def test_options_exclude_inactive_users(self):
        inactive = Users.objects.create_user(
            username="inactive_employee",
            password="admin123",
            name="李四",
            is_active=0,
        )

        response = self.client.get("/api/v1/system/users/options/")

        self.assertNotIn(inactive.id, {item["id"] for item in response.json()["data"]})

    def test_options_respect_data_scope(self):
        context = create_dept_scoped_user_context()
        self.client.force_authenticate(user=context["operator"])

        response = self.client.get("/api/v1/system/users/options/")

        option_ids = {item["id"] for item in response.json()["data"]}
        self.assertIn(context["visible_user"].id, option_ids)
        self.assertNotIn(context["hidden_user"].id, option_ids)


class UserRoleFilterTestCase(TestCase):
    """用户列表按角色筛选与数据范围叠加契约。"""

    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.client.force_authenticate(user=create_admin_user())
        self.role_a = Roles.objects.create(name="筛选角色A", code="filter_role_a", status=1)
        self.role_b = Roles.objects.create(name="筛选角色B", code="filter_role_b", status=1)
        self.role_a_only = Users.objects.create_user(
            username="role_filter_a",
            password="admin123",
            is_active=1,
        )
        self.role_a_only.roles.add(self.role_a)
        self.multi_role_user = Users.objects.create_user(
            username="role_filter_multi",
            password="admin123",
            is_active=1,
        )
        self.multi_role_user.roles.add(self.role_a, self.role_b)
        self.role_b_only = Users.objects.create_user(
            username="role_filter_b",
            password="admin123",
            is_active=1,
        )
        self.role_b_only.roles.add(self.role_b)

    def _list_ids(self, params):
        response = self.client.get(
            "/api/v1/system/users/",
            {"pageSize": 100, **params},
        )
        self.assertEqual(response.status_code, status.HTTP_200_OK, response.data)
        return (
            response.data["data"]["total"],
            [item["id"] for item in response.data["data"]["list"]],
        )

    def test_filter_by_role_id_and_alias_is_unique_and_total_accurate(self):
        expected_ids = {self.role_a_only.id, self.multi_role_user.id}
        for param in ("roleId", "role_id"):
            total, ids = self._list_ids({param: self.role_a.id})
            self.assertEqual(total, 2)
            self.assertEqual(len(ids), len(set(ids)))
            self.assertEqual(set(ids), expected_ids)

    def test_nonexistent_role_returns_empty_list(self):
        total, ids = self._list_ids({"roleId": 99999999})
        self.assertEqual(total, 0)
        self.assertEqual(ids, [])

    def test_invalid_role_id_returns_bad_request(self):
        invalid_queries = (
            "roleId=",
            "role_id=",
            "roleId=1.5",
            "roleId=abc",
            "role_id=%20%20",
        )
        for query in invalid_queries:
            response = self.client.get(f"/api/v1/system/users/?{query}")
            self.assertEqual(
                response.status_code,
                status.HTTP_400_BAD_REQUEST,
                f"{query}: {response.data}",
            )

    def test_role_filter_respects_department_and_self_data_scope(self):
        context = create_dept_scoped_user_context()
        context["visible_user"].roles.add(self.role_a)
        context["hidden_user"].roles.add(self.role_a)
        self.client.force_authenticate(user=context["operator"])

        response = self.client.get(
            "/api/v1/system/users/",
            {"pageSize": 100, "roleId": self.role_a.id},
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        usernames = {item["username"] for item in response.data["data"]["list"]}
        self.assertIn(context["visible_user"].username, usernames)
        self.assertNotIn(context["hidden_user"].username, usernames)

        self_role = create_scoped_user_permission_role(Roles.DATA_SCOPE_SELF)
        self_operator = Users.objects.create_user(
            username="self_role_operator",
            password="admin123",
            dept=context["visible_dept"],
            is_active=1,
        )
        self_operator.roles.add(self_role)
        other_self_scope_user = Users.objects.create_user(
            username="self_role_other",
            password="admin123",
            dept=context["visible_dept"],
            is_active=1,
        )
        other_self_scope_user.roles.add(self_role)
        self.client.force_authenticate(user=self_operator)

        response = self.client.get(
            "/api/v1/system/users/",
            {"pageSize": 100, "roleId": self_role.id},
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        usernames = {item["username"] for item in response.data["data"]["list"]}
        self.assertEqual(usernames, {self_operator.username})
