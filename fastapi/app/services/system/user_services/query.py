"""用户查询服务。"""

import re

from tortoise.expressions import Q

from app.core.exceptions import NotFound
from app.db.models.oauth import Users
from app.db.models.system import Departments
from app.schemas.base import PageResult
from app.schemas.system import UserFormOut, UserOut
from app.schemas.system_user import UserOption
from app.services.system.data_scope import apply_user_data_scope
from app.services.system.field_permission import (
    USER_FIELD_PLAIN_PERMISSION,
    can_view_plain_fields,
)
from app.services.system.user_services.serializers import UserSerializerMixin

SEARCH_TOKEN_SEPARATOR = re.compile(r"[\s,，]+")


class UserQueryMixin(UserSerializerMixin):
    """承载用户分页、详情和下拉选项查询。"""




    async def get_page(
        self,
        page: int,
        page_size: int,
        search: str | None = None,
        is_active: int | None = None,
        dept_id: int | None = None,
        ordering: str | None = None,
        current_user: Users | None = None,
    ) -> PageResult[UserOut]:
        """
        获取用户分页列表
        """
        # 构建查询条件
        query = await apply_user_data_scope(Users.all(), current_user)

        if search:
            for token in SEARCH_TOKEN_SEPARATOR.split(search.strip()):
                if not token:
                    continue
                query = query.filter(
                    Q(username__icontains=token)
                    | Q(name__icontains=token)
                    | Q(name_pinyin__icontains=token)
                    | Q(name_pinyin_initials__icontains=token)
                    | Q(mobile__icontains=token)
                    | Q(email__icontains=token)
                )

        if is_active is not None:
            query = query.filter(is_active=is_active)

        if dept_id:
            query = query.filter(dept_id=dept_id)

        # 与 DRF OrderingFilter 白名单一致：默认启用账号在前、禁用账号沉底，
        # 显式 id / -id 才覆盖默认排序。
        if ordering == "id":
            query = query.order_by("id")
        elif ordering == "-id":
            query = query.order_by("-id")
        else:
            query = query.order_by("-is_active", "id")

        # 计算总数
        total = await query.count()

        # 分页查询。部门名已经在下方批量查询，这里避免额外预取 direct relation，
        # 否则在 sqlite 测试环境里会触发跨事件循环锁错误。
        users = await query.prefetch_related("roles").offset((page - 1) * page_size).limit(page_size).all()

        # 预加载所有部门（避免每个用户单独查询）
        dept_ids = [u.dept_id for u in users if u.dept_id]
        depts = {}
        if dept_ids:
            depts = {d.id: d.name for d in await Departments.filter(id__in=dept_ids).all()}

        # 同一批序列化只读取一次操作者字段权限，空页不触发权限查询。
        can_view_plain = None
        if users:
            can_view_plain = await can_view_plain_fields(
                current_user,
                USER_FIELD_PLAIN_PERMISSION,
            )

        # 序列化结果
        user_list = []
        for user in users:
            user_data = await self._serialize_user_optimized(
                user,
                depts,
                current_user,
                can_view_plain=can_view_plain,
            )
            user_list.append(user_data)

        return PageResult.create(
            total=total,
            page=page,
            page_size=page_size,
            results=user_list,
        )

    async def get(self, user_id: int, current_user: Users | None = None) -> UserOut:
        """
        获取用户详情
        """
        query = await apply_user_data_scope(Users.all(), current_user)
        user = await query.filter(id=user_id).first()
        if not user:
            raise NotFound("用户不存在")

        return await self._serialize_user(user, current_user)


    async def get_form(
        self,
        user_id: int,
        current_user: Users | None = None,
    ) -> UserFormOut:
        """
        获取用户表单详情（用于编辑回填）
        """
        query = await apply_user_data_scope(Users.all(), current_user)
        user = await query.filter(id=user_id).first()
        if not user:
            raise NotFound("用户不存在")

        return await self._serialize_user_form(user, current_user)


    async def get_options(
        self,
        current_user: Users | None = None,
    ) -> list[UserOption]:
        """
        获取用户下拉选项
        """
        query = await apply_user_data_scope(
            Users.filter(is_active=1),
            current_user,
        )
        users = await query.all()

        return [
            UserOption(
                id=user.id,
                value=user.id,
                label=user.name or user.username,
                username=user.username,
                name_pinyin=user.name_pinyin,
                name_pinyin_initials=user.name_pinyin_initials,
            )
            for user in users
        ]
