# -*- coding: utf-8 -*-
"""用户列表默认排序：正常账号在前，禁用账号在后，同状态按 ID 升序。"""
from django.core.cache import cache
from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Users
from drf_admin.apps.system.test_helpers import create_admin_user

USERS_URL = "/api/v1/system/users/"


class UserListDefaultOrderingTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.admin = create_admin_user()
        self.client.force_authenticate(user=self.admin)
        # 先建禁用账号，确保其 ID 小于后建的正常账号。
        self.inactive_ids = [
            Users.objects.create_user(
                username=f"disabled_{index}", password="admin123", is_active=0
            ).pk
            for index in range(3)
        ]
        self.active_ids = [
            Users.objects.create_user(
                username=f"active_{index}", password="admin123", is_active=1
            ).pk
            for index in range(9)
        ]

    def _list_ids(self, **params):
        response = self.client.get(USERS_URL, params)
        self.assertEqual(response.status_code, status.HTTP_200_OK, response.data)
        return [row["id"] for row in response.data["data"]["list"]]

    def test_default_list_puts_inactive_users_last_and_orders_by_id(self):
        ids = self._list_ids(pageSize=100)

        self.assertLess(min(self.inactive_ids), min(self.active_ids))
        expected_active = sorted(self.active_ids + [self.admin.pk])
        self.assertEqual(ids, expected_active + sorted(self.inactive_ids))

    def test_pagination_keeps_default_order_without_duplicates_or_gaps(self):
        full_ids = self._list_ids(pageSize=100)

        paged_ids = []
        for page_num in (1, 2, 3):
            response = self.client.get(
                USERS_URL, {"pageNum": page_num, "pageSize": 5}
            )
            self.assertEqual(response.status_code, status.HTTP_200_OK, response.data)
            self.assertEqual(response.data["data"]["total"], len(full_ids))
            paged_ids.extend(row["id"] for row in response.data["data"]["list"])

        self.assertEqual(len(paged_ids), len(set(paged_ids)))
        self.assertEqual(paged_ids, full_ids)

    def test_explicit_id_ordering_keeps_id_order(self):
        all_ids = sorted(self.active_ids + self.inactive_ids + [self.admin.pk])

        self.assertEqual(self._list_ids(pageSize=100, ordering="id"), all_ids)
