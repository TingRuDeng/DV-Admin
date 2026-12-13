"""
部门服务层测试
测试 DeptService 的所有方法
"""
import uuid

import pytest
import pytest_asyncio

from app.core.exceptions import BusinessError, NotFound, ValidationError
from app.db.models.system import Departments
from app.schemas.system import DeptCreate, DeptUpdate
from app.services.system.dept_service import dept_service


@pytest_asyncio.fixture
async def test_depts_for_service(db):
    """创建测试部门"""
    # 创建父部门
    parent = await Departments.create(
        name=f"父部门_{uuid.uuid4().hex[:6]}",
        sort=1,
        status=1,
    )

    # 创建子部门
    children = []
    for i in range(3):
        child = await Departments.create(
            name=f"子部门_{i}_{uuid.uuid4().hex[:6]}",
            sort=i + 1,
            status=1,
            parent_id=parent.id,
        )
        children.append(child)

    return {"parent": parent, "children": children}


class TestDeptServiceGetTree:
    """测试获取部门树"""

    @pytest.mark.asyncio
    async def test_get_tree_basic(self, db, test_depts_for_service):
        """测试基本获取部门树"""
        result = await dept_service.get_tree()
        assert len(result) >= 1

    @pytest.mark.asyncio
    async def test_get_tree_empty(self, db):
        """测试空部门树"""
        await Departments.all().delete()
        result = await dept_service.get_tree()
        assert len(result) == 0


class TestDeptServiceGetOptions:
    """测试获取部门选项"""

    @pytest.mark.asyncio
    async def test_get_options_basic(self, db, test_depts_for_service):
        """测试基本获取部门选项"""
        result = await dept_service.get_options()
        assert len(result) >= 1


class TestDeptServiceGet:
    """测试获取部门详情"""

    @pytest.mark.asyncio
    async def test_get_existing(self, db, test_depts_for_service):
        """测试获取存在的部门"""
        parent = test_depts_for_service["parent"]
        result = await dept_service.get(parent.id)
        assert result.id == parent.id
        assert result.name == parent.name

    @pytest.mark.asyncio
    async def test_get_nonexistent(self, db):
        """测试获取不存在的部门"""
        with pytest.raises(NotFound):
            await dept_service.get(99999)


class TestDeptServiceCreate:
    """测试创建部门"""

    @pytest.mark.asyncio
    async def test_create_basic(self, db):
        """测试基本创建部门"""
        dept_in = DeptCreate(
            name=f"新部门_{uuid.uuid4().hex[:6]}",
            sort=1,
            status=1,
        )
        result = await dept_service.create(dept_in)
        assert result.id is not None
        assert result.name == dept_in.name

    @pytest.mark.asyncio
    async def test_create_with_parent(self, db, test_depts_for_service):
        """测试创建子部门"""
        parent = test_depts_for_service["parent"]
        dept_in = DeptCreate(
            name=f"子部门_{uuid.uuid4().hex[:6]}",
            sort=1,
            status=1,
            parent_id=parent.id,
        )
        result = await dept_service.create(dept_in)
        assert result.parent_id == parent.id

    @pytest.mark.asyncio
    async def test_create_rejects_zero_parent(self, db):
        """parent_id=0 也必须走父部门存在性校验。"""
        dept_in = DeptCreate(
            name=f"零父部门_{uuid.uuid4().hex[:6]}",
            parent_id=0,
        )

        with pytest.raises(ValidationError, match="父部门不存在"):
            await dept_service.create(dept_in)


class TestDeptServiceUpdate:
    """测试更新部门"""

    @pytest.mark.asyncio
    async def test_update_basic(self, db, test_depts_for_service):
        """测试基本更新部门"""
        parent = test_depts_for_service["parent"]
        dept_in = DeptUpdate(name=f"更新部门_{uuid.uuid4().hex[:6]}")
        result = await dept_service.update(parent.id, dept_in)
        assert result.name == dept_in.name

    @pytest.mark.asyncio
    async def test_update_nonexistent(self, db):
        """测试更新不存在的部门"""
        dept_in = DeptUpdate(name="更新部门")
        with pytest.raises(NotFound):
            await dept_service.update(99999, dept_in)

    @pytest.mark.asyncio
    async def test_update_self_parent(self, db, test_depts_for_service):
        """测试将部门设为自己的父部门"""
        parent = test_depts_for_service["parent"]
        dept_in = DeptUpdate(parent_id=parent.id)
        with pytest.raises(ValidationError):
            await dept_service.update(parent.id, dept_in)

    @pytest.mark.asyncio
    async def test_update_rejects_nonexistent_parent(self, db, test_depts_for_service):
        """测试更新部门时父部门不存在"""
        parent = test_depts_for_service["parent"]

        with pytest.raises(ValidationError, match="父部门不存在"):
            await dept_service.update(parent.id, DeptUpdate(parent_id=99999))

    @pytest.mark.asyncio
    async def test_update_rejects_descendant_as_parent(self, db, test_depts_for_service):
        """测试将子部门或孙部门设为父部门"""
        parent = test_depts_for_service["parent"]
        child = test_depts_for_service["children"][0]
        grandchild = await Departments.create(
            name=f"孙部门_{uuid.uuid4().hex[:6]}",
            status=1,
            parent_id=child.id,
        )

        for ancestor_id in (child.id, grandchild.id):
            with pytest.raises(ValidationError, match="不能将子部门设为父部门"):
                await dept_service.update(parent.id, DeptUpdate(parent_id=ancestor_id))

    @pytest.mark.asyncio
    async def test_update_with_explicit_null_parent_moves_to_root(self, db, test_depts_for_service):
        """显式传 parent_id=None 时移回顶级部门"""
        child = test_depts_for_service["children"][0]

        result = await dept_service.update(child.id, DeptUpdate(parent_id=None))

        self_result = await Departments.filter(id=child.id).first()
        assert self_result is not None
        assert result.parent_id is None
        assert self_result.parent_id is None

    @pytest.mark.asyncio
    async def test_update_without_parent_keeps_existing_parent(self, db, test_depts_for_service):
        """未传 parent_id 时保留原有父部门"""
        parent = test_depts_for_service["parent"]
        child = test_depts_for_service["children"][0]

        result = await dept_service.update(child.id, DeptUpdate(name="改名后的子部门"))

        self_result = await Departments.filter(id=child.id).first()
        assert self_result is not None
        assert result.name == "改名后的子部门"
        assert self_result.parent_id == parent.id

    @pytest.mark.asyncio
    async def test_update_rejects_existing_parent_cycle(self, db):
        """存量父子环必须显式报错，而不是静默接受"""
        dept_a = await Departments.create(name=f"部门A_{uuid.uuid4().hex[:6]}", status=1)
        dept_b = await Departments.create(name=f"部门B_{uuid.uuid4().hex[:6]}", status=1)
        dept_c = await Departments.create(name=f"部门C_{uuid.uuid4().hex[:6]}", status=1)
        await Departments.filter(id=dept_b.id).update(parent_id=dept_c.id)
        await Departments.filter(id=dept_c.id).update(parent_id=dept_b.id)

        with pytest.raises(ValidationError, match="父部门层级存在循环引用"):
            await dept_service.update(dept_a.id, DeptUpdate(parent_id=dept_b.id))


class TestDeptServiceDelete:
    """测试删除部门"""

    @pytest.mark.asyncio
    async def test_delete_basic(self, db):
        """测试删除部门"""
        dept = await Departments.create(
            name=f"待删除部门_{uuid.uuid4().hex[:6]}",
            sort=1,
            status=1,
        )
        await dept_service.delete(dept.id)
        exists = await Departments.filter(id=dept.id).exists()
        assert not exists

    @pytest.mark.asyncio
    async def test_delete_nonexistent(self, db):
        """测试删除不存在的部门"""
        with pytest.raises(NotFound):
            await dept_service.delete(99999)

    @pytest.mark.asyncio
    async def test_delete_with_children(self, db, test_depts_for_service):
        """测试删除有子部门的部门"""
        parent = test_depts_for_service["parent"]
        with pytest.raises(BusinessError):
            await dept_service.delete(parent.id)


class TestDeptServiceBulkDelete:
    """测试批量删除部门"""

    @pytest.mark.asyncio
    async def test_bulk_delete(self, db):
        """测试批量删除部门"""
        depts = []
        for i in range(3):
            dept = await Departments.create(
                name=f"批量删除部门_{i}_{uuid.uuid4().hex[:6]}",
                sort=i,
                status=1,
            )
            depts.append(dept)

        ids = [d.id for d in depts]
        await dept_service.bulk_delete(ids)

        for dept_id in ids:
            exists = await Departments.filter(id=dept_id).exists()
            assert not exists

    @pytest.mark.asyncio
    async def test_bulk_delete_rolls_back_when_child_outside_batch_exists(self, db):
        """批次里有不可删父部门时整批回滚，可删叶子部门仍保留。"""
        parent = await Departments.create(
            name=f"父部门_{uuid.uuid4().hex[:6]}",
            status=1,
        )
        child = await Departments.create(
            name=f"子部门_{uuid.uuid4().hex[:6]}",
            status=1,
            parent_id=parent.id,
        )
        leaf = await Departments.create(
            name=f"叶子部门_{uuid.uuid4().hex[:6]}",
            status=1,
        )

        with pytest.raises(BusinessError, match="该部门下存在子部门，无法删除"):
            await dept_service.bulk_delete([parent.id, leaf.id])

        assert await Departments.filter(id__in=[parent.id, child.id, leaf.id]).count() == 3
        persisted_child = await Departments.filter(id=child.id).first()
        assert persisted_child is not None
        assert persisted_child.parent_id == parent.id

    @pytest.mark.asyncio
    async def test_bulk_delete_parent_and_child_together(self, db):
        """同时删除父部门和子部门不依赖删除顺序。"""
        parent = await Departments.create(
            name=f"父部门_{uuid.uuid4().hex[:6]}",
            status=1,
        )
        child = await Departments.create(
            name=f"子部门_{uuid.uuid4().hex[:6]}",
            status=1,
            parent_id=parent.id,
        )
        grandchild = await Departments.create(
            name=f"孙部门_{uuid.uuid4().hex[:6]}",
            status=1,
            parent_id=child.id,
        )

        await dept_service.bulk_delete([grandchild.id, parent.id, child.id])

        assert not await Departments.filter(id__in=[parent.id, child.id, grandchild.id]).exists()
