# -*- coding: utf-8 -*-
"""
系统管理 - 菜单接口测试
"""
from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Permissions
from drf_admin.apps.system.serializers.permissions import MenusSerializer
from drf_admin.apps.system.test_helpers import create_admin_user


class MenusListTestCase(TestCase):
    """菜单列表接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_get_menus_list(self):
        """测试获取菜单列表"""
        response = self.client.get("/api/v1/system/menus/")
        
        self.assertIn(response.status_code, [status.HTTP_200_OK, status.HTTP_403_FORBIDDEN, status.HTTP_404_NOT_FOUND])


class MenusCreateTestCase(TestCase):
    """菜单创建接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_create_menu(self):
        """测试创建菜单"""
        response = self.client.post("/api/v1/system/menus/", {
            "name": "测试菜单",
            "type": "MENU",
            "sort": 1,
            "visible": 1
        }, format="json")
        
        self.assertIn(response.status_code, [status.HTTP_201_CREATED, status.HTTP_403_FORBIDDEN])

    def test_create_button(self):
        """测试创建按钮"""
        response = self.client.post("/api/v1/system/menus/", {
            "name": "新增按钮",
            "type": "BUTTON",
            "perm": "test:add"
        }, format="json")
        
        self.assertIn(response.status_code, [status.HTTP_201_CREATED, status.HTTP_403_FORBIDDEN, status.HTTP_400_BAD_REQUEST])

    def test_create_under_cyclic_ancestor_chain_is_rejected(self):
        """测试创建菜单挂载到已存在异常祖先环路时被拒绝"""
        first = Permissions.objects.create(name="环菜单一", type="CATALOG")
        second = Permissions.objects.create(name="环菜单二", type="CATALOG")
        Permissions.objects.filter(id=first.id).update(parent_id=second.id)
        Permissions.objects.filter(id=second.id).update(parent_id=first.id)
        before = Permissions.objects.count()

        response = self.client.post(
            "/api/v1/system/menus/",
            {"name": "挂环菜单", "type": "MENU", "parentId": first.id},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertIn("父菜单层级存在循环引用", str(response.data))
        self.assertEqual(Permissions.objects.count(), before)


class MenusDetailTestCase(TestCase):
    """菜单详情接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.menu = Permissions.objects.create(
            name="测试菜单",
            type="MENU",
            perm="test:menu",
            visible=1
        )
        self.client.force_authenticate(user=self.user)

    def test_get_menu_detail(self):
        """测试获取菜单详情"""
        response = self.client.get(f"/api/v1/system/menus/{self.menu.id}/")
        
        self.assertIn(response.status_code, [status.HTTP_200_OK, status.HTTP_403_FORBIDDEN])

    def test_update_menu(self):
        """测试更新菜单"""
        response = self.client.put(f"/api/v1/system/menus/{self.menu.id}/", {
            "name": "更新后的菜单"
        }, format="json")
        
        self.assertIn(response.status_code, [status.HTTP_200_OK, status.HTTP_403_FORBIDDEN])

    def test_update_self_child_or_grandchild_as_parent(self):
        """测试将自身、直接子菜单或孙菜单设为父菜单"""
        child = Permissions.objects.create(
            name="子菜单",
            type="MENU",
            parent=self.menu,
        )
        grandchild = Permissions.objects.create(
            name="孙菜单",
            type="BUTTON",
            parent=child,
        )

        for parent_id in (self.menu.id, child.id, grandchild.id):
            with self.subTest(parent_id=parent_id):
                response = self.client.put(
                    f"/api/v1/system/menus/{self.menu.id}/",
                    {"parentId": parent_id},
                    format="json",
                )

                self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_update_under_cyclic_ancestor_chain_is_rejected(self):
        """测试更新菜单挂载到已存在异常祖先环路时被拒绝"""
        first = Permissions.objects.create(name="环菜单一", type="CATALOG")
        second = Permissions.objects.create(name="环菜单二", type="CATALOG")
        Permissions.objects.filter(id=first.id).update(parent_id=second.id)
        Permissions.objects.filter(id=second.id).update(parent_id=first.id)

        response = self.client.patch(
            f"/api/v1/system/menus/{self.menu.id}/",
            {"parentId": first.id},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertIn("父菜单层级存在循环引用", str(response.data))
        self.menu.refresh_from_db()
        self.assertIsNone(self.menu.parent_id)

    def test_update_refreshes_instance_after_lock_to_avoid_lost_update(self):
        """测试锁内刷新最新字段，避免 PATCH 覆盖并发事务的未提交字段"""
        stale = Permissions.objects.get(pk=self.menu.id)
        Permissions.objects.filter(pk=self.menu.id).update(sort=99)
        serializer = MenusSerializer(
            instance=stale,
            data={"name": "刷新后的菜单"},
            partial=True,
        )
        self.assertTrue(serializer.is_valid(), serializer.errors)

        serializer.save()

        self.menu.refresh_from_db()
        self.assertEqual(self.menu.name, "刷新后的菜单")
        self.assertEqual(self.menu.sort, 99)

    def test_delete_menu(self):
        """测试删除菜单"""
        menu_to_delete = Permissions.objects.create(
            name="待删除菜单",
            type="MENU",
            visible=1
        )
        response = self.client.delete(f"/api/v1/system/menus/{menu_to_delete.id}/")
        
        self.assertIn(response.status_code, [status.HTTP_204_NO_CONTENT, status.HTTP_403_FORBIDDEN])


class MenusTreeTestCase(TestCase):
    """菜单树接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_get_menus_tree(self):
        """测试获取菜单树"""
        response = self.client.get("/api/v1/system/menus/")

        self.assertIn(response.status_code, [status.HTTP_200_OK, status.HTTP_403_FORBIDDEN])

    def test_list_skips_cyclic_parent_edges(self):
        """异常成环菜单数据不会生成循环树结构。"""
        first = Permissions.objects.create(name="环菜单一", type="CATALOG")
        second = Permissions.objects.create(name="环菜单二", type="CATALOG")
        Permissions.objects.filter(id=first.id).update(parent_id=second.id)
        Permissions.objects.filter(id=second.id).update(parent_id=first.id)

        response = self.client.get("/api/v1/system/menus/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        root_ids = {item["id"] for item in response.data["data"]}
        self.assertNotIn(first.id, root_ids)
        self.assertNotIn(second.id, root_ids)
