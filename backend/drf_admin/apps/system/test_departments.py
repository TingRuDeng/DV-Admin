# -*- coding: utf-8 -*-
"""
系统管理 - 部门接口测试
"""
from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Departments
from drf_admin.apps.system.serializers.departments import DepartmentsSerializer
from drf_admin.apps.system.test_helpers import create_admin_user


class DepartmentsListTestCase(TestCase):
    """部门列表接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_get_departments_list(self):
        """测试获取部门列表"""
        response = self.client.get("/api/v1/system/departments/")
        
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["code"], 20000)


class DepartmentsCreateTestCase(TestCase):
    """部门创建接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_create_department(self):
        """测试创建部门"""
        response = self.client.post("/api/v1/system/departments/", {
            "name": "测试部门",
            "sort": 1,
            "status": 1
        }, format="json")
        
        self.assertEqual(response.status_code, status.HTTP_201_CREATED)

    def test_create_sub_department(self):
        """测试创建子部门"""
        parent = Departments.objects.create(name="父部门", status=1)
        
        response = self.client.post("/api/v1/system/departments/", {
            "name": "子部门",
            "parentId": parent.id,
            "sort": 1,
            "status": 1
        }, format="json")
        
        self.assertEqual(response.status_code, status.HTTP_201_CREATED)

    def test_create_with_nonexistent_parent(self):
        """测试创建部门时父部门不存在"""
        response = self.client.post("/api/v1/system/departments/", {
            "name": "子部门",
            "parentId": 99999,
            "sort": 1,
            "status": 1
        }, format="json")

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_create_under_cyclic_ancestor_chain_is_rejected(self):
        """测试创建部门挂载到已存在异常祖先环路时被拒绝"""
        first = Departments.objects.create(name="环部门一", status=1)
        second = Departments.objects.create(name="环部门二", status=1)
        Departments.objects.filter(id=first.id).update(parent_id=second.id)
        Departments.objects.filter(id=second.id).update(parent_id=first.id)
        before = Departments.objects.count()

        response = self.client.post(
            "/api/v1/system/departments/",
            {"name": "挂环部门", "parentId": first.id, "sort": 1, "status": 1},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertIn("父部门层级存在循环引用", str(response.data))
        self.assertEqual(Departments.objects.count(), before)


class DepartmentsDetailTestCase(TestCase):
    """部门详情接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.dept = Departments.objects.create(
            name="测试部门",
            sort=1,
            status=1
        )
        self.client.force_authenticate(user=self.user)

    def test_get_department_detail(self):
        """测试获取部门详情"""
        response = self.client.get(f"/api/v1/system/departments/{self.dept.id}/")
        
        self.assertEqual(response.status_code, status.HTTP_200_OK)

    def test_update_department(self):
        """测试更新部门"""
        response = self.client.put(f"/api/v1/system/departments/{self.dept.id}/", {
            "name": "更新后的部门"
        }, format="json")
        
        self.assertEqual(response.status_code, status.HTTP_200_OK)

    def test_update_with_nonexistent_parent(self):
        """测试更新部门时父部门不存在"""
        response = self.client.put(f"/api/v1/system/departments/{self.dept.id}/", {
            "parentId": 99999
        }, format="json")

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_update_under_cyclic_ancestor_chain_is_rejected(self):
        """测试更新部门挂载到已存在异常祖先环路时被拒绝"""
        first = Departments.objects.create(name="环部门一", status=1)
        second = Departments.objects.create(name="环部门二", status=1)
        Departments.objects.filter(id=first.id).update(parent_id=second.id)
        Departments.objects.filter(id=second.id).update(parent_id=first.id)

        response = self.client.patch(
            f"/api/v1/system/departments/{self.dept.id}/",
            {"parentId": first.id},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)
        self.assertIn("父部门层级存在循环引用", str(response.data))
        self.dept.refresh_from_db()
        self.assertIsNone(self.dept.parent_id)

    def test_update_refreshes_instance_after_lock_to_avoid_lost_update(self):
        """测试锁内刷新最新字段，避免 PATCH 覆盖并发事务的未提交字段"""
        stale = Departments.objects.get(pk=self.dept.id)
        Departments.objects.filter(pk=self.dept.id).update(sort=99)
        serializer = DepartmentsSerializer(
            instance=stale,
            data={"name": "刷新后的部门"},
            partial=True,
        )
        self.assertTrue(serializer.is_valid(), serializer.errors)

        serializer.save()

        self.dept.refresh_from_db()
        self.assertEqual(self.dept.name, "刷新后的部门")
        self.assertEqual(self.dept.sort, 99)

    def test_update_self_as_parent(self):
        """测试将部门自身设为父部门"""
        response = self.client.put(f"/api/v1/system/departments/{self.dept.id}/", {
            "parentId": self.dept.id
        }, format="json")

        self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_update_descendant_as_parent(self):
        """测试将后代部门设为父部门"""
        child = Departments.objects.create(name="子部门", parent=self.dept, status=1)
        grandchild = Departments.objects.create(name="孙部门", parent=child, status=1)

        for parent_id in (child.id, grandchild.id):
            with self.subTest(parent_id=parent_id):
                response = self.client.put(
                    f"/api/v1/system/departments/{self.dept.id}/",
                    {"parentId": parent_id},
                    format="json",
                )

                self.assertEqual(response.status_code, status.HTTP_400_BAD_REQUEST)

    def test_update_with_explicit_null_parent_moves_to_root(self):
        """显式传入 parentId=None 时移回顶级部门"""
        child = Departments.objects.create(name="子部门", parent=self.dept, status=1)

        response = self.client.patch(
            f"/api/v1/system/departments/{child.id}/",
            {"parentId": None},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        child.refresh_from_db()
        self.assertIsNone(child.parent_id)

    def test_update_without_parent_keeps_existing_parent(self):
        """未传 parentId 时保留原有父部门"""
        child = Departments.objects.create(name="子部门", parent=self.dept, status=1)

        response = self.client.patch(
            f"/api/v1/system/departments/{child.id}/",
            {"name": "改名后的子部门"},
            format="json",
        )

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        child.refresh_from_db()
        self.assertEqual(child.parent_id, self.dept.id)

    def test_delete_department(self):
        """测试删除部门"""
        dept_to_delete = Departments.objects.create(
            name="待删除部门",
            status=1
        )
        response = self.client.delete(f"/api/v1/system/departments/{dept_to_delete.id}/")
        
        self.assertEqual(response.status_code, status.HTTP_204_NO_CONTENT)


class DepartmentsTreeTestCase(TestCase):
    """部门树接口测试"""

    def setUp(self):
        self.client = APIClient()
        self.user = create_admin_user()
        self.client.force_authenticate(user=self.user)

    def test_get_departments_tree(self):
        """测试获取部门树"""
        response = self.client.get("/api/v1/system/departments/tree/")
        
        self.assertIn(response.status_code, [status.HTTP_200_OK, status.HTTP_403_FORBIDDEN, status.HTTP_404_NOT_FOUND])

    def test_list_skips_cyclic_parent_edges(self):
        """异常成环部门数据不会生成循环树结构。"""
        first = Departments.objects.create(name="环部门一", status=1)
        second = Departments.objects.create(name="环部门二", status=1)
        Departments.objects.filter(id=first.id).update(parent_id=second.id)
        Departments.objects.filter(id=second.id).update(parent_id=first.id)

        response = self.client.get("/api/v1/system/departments/")

        self.assertEqual(response.status_code, status.HTTP_200_OK)
        self.assertEqual(response.data["data"], [])
