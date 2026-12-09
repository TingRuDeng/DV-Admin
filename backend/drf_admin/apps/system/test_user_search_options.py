"""用户列表拼音搜索与下拉选项契约。"""
from django.core.cache import cache
from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Users
from drf_admin.apps.system.test_helpers import create_admin_user
from drf_admin.apps.system.tests import create_dept_scoped_user_context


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
