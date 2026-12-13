"""
菜单管理 Service
"""
from typing import Any

from app.core.exceptions import BusinessError, NotFound, ValidationError
from app.db.models.system import Permissions
from app.schemas.system import MenuCreate, MenuOut, MenuTree, MenuUpdate
from app.services.system.access_cache import (
    clear_user_access_cache,
    get_permission_user_ids,
)


class MenuService:
    """菜单管理服务"""

    async def get_tree(self) -> list[MenuTree]:
        """
        获取菜单树形列表
        """
        menus = await Permissions.all()
        return self._build_menu_tree(menus)

    async def get(self, menu_id: int) -> MenuOut:
        """
        获取菜单详情
        """
        menu = await Permissions.get_or_none(id=menu_id)
        if not menu:
            raise NotFound("菜单不存在")

        return MenuOut(
            id=menu.id,
            name=menu.name,
            type=menu.type,
            route_name=menu.route_name,
            route_path=menu.route_path,
            component=menu.component,
            sort=menu.sort,
            visible=menu.visible,
            icon=menu.icon,
            redirect=menu.redirect,
            perm=menu.perm,
            keep_alive=menu.keep_alive,
            always_show=menu.always_show,
            params=menu.params,
            desc=menu.desc,
            parent_id=menu.parent_id,
            create_time=menu.created_at,
            update_time=menu.updated_at,
        )

    async def create(self, menu_data: MenuCreate) -> MenuOut:
        """
        创建菜单
        """
        # 检查父菜单是否存在
        if menu_data.parent_id is not None:
            parent = await Permissions.get_or_none(id=menu_data.parent_id)
            if not parent:
                raise ValidationError("父菜单不存在")

        menu = await Permissions.create(
            name=menu_data.name,
            type=menu_data.type,
            route_name=menu_data.route_name,
            route_path=menu_data.route_path,
            component=menu_data.component,
            sort=menu_data.sort,
            visible=menu_data.visible,
            icon=menu_data.icon,
            redirect=menu_data.redirect,
            perm=menu_data.perm,
            keep_alive=menu_data.keep_alive,
            always_show=menu_data.always_show,
            params=menu_data.params,
            desc=menu_data.desc,
            parent_id=menu_data.parent_id,
        )

        return MenuOut(
            id=menu.id,
            name=menu.name,
            type=menu.type,
            route_name=menu.route_name,
            route_path=menu.route_path,
            component=menu.component,
            sort=menu.sort,
            visible=menu.visible,
            icon=menu.icon,
            redirect=menu.redirect,
            perm=menu.perm,
            keep_alive=menu.keep_alive,
            always_show=menu.always_show,
            params=menu.params,
            desc=menu.desc,
            parent_id=menu.parent_id,
            create_time=menu.created_at,
            update_time=menu.updated_at,
        )

    async def update(self, menu_id: int, menu_data: MenuUpdate) -> MenuOut:
        """
        更新菜单
        """
        menu = await Permissions.get_or_none(id=menu_id)
        if not menu:
            raise NotFound("菜单不存在")

        assigned_user_ids = await get_permission_user_ids(menu_id)

        if menu_data.parent_id is not None:
            # 检查不能将自己设为父菜单
            if menu_data.parent_id == menu_id:
                raise ValidationError("不能将自己设为父菜单")

            # 沿祖先链向上遍历，阻止把后代菜单设为父菜单
            visited: set[int] = set()
            ancestor_id: int | None = menu_data.parent_id
            while ancestor_id is not None:
                if ancestor_id in visited:
                    raise ValidationError("父菜单层级存在循环引用")
                visited.add(ancestor_id)
                ancestor = await Permissions.get_or_none(id=ancestor_id)
                if not ancestor:
                    raise ValidationError("父菜单不存在")
                if ancestor.id == menu_id:
                    raise ValidationError("不能将子菜单设为父菜单")
                ancestor_id = ancestor.parent_id

        update_fields: dict[str, Any] = {}
        for field, value in menu_data.model_dump(exclude_unset=True).items():
            if field == "parent_id" or value is not None:
                update_fields[field] = value

        if update_fields:
            await Permissions.filter(id=menu_id).update(**update_fields)
            await menu.refresh_from_db()
            await clear_user_access_cache(assigned_user_ids)

        return MenuOut(
            id=menu.id,
            name=menu.name,
            type=menu.type,
            route_name=menu.route_name,
            route_path=menu.route_path,
            component=menu.component,
            sort=menu.sort,
            visible=menu.visible,
            icon=menu.icon,
            redirect=menu.redirect,
            perm=menu.perm,
            keep_alive=menu.keep_alive,
            always_show=menu.always_show,
            params=menu.params,
            desc=menu.desc,
            parent_id=menu.parent_id,
            create_time=menu.created_at,
            update_time=menu.updated_at,
        )

    async def delete(self, menu_id: int) -> None:
        """
        删除菜单
        """
        menu = await Permissions.get_or_none(id=menu_id)
        if not menu:
            raise NotFound("菜单不存在")

        assigned_user_ids = await get_permission_user_ids(menu_id)

        # 检查是否有子菜单
        children = await Permissions.filter(parent_id=menu_id).count()
        if children > 0:
            raise BusinessError("该菜单下存在子菜单，无法删除")

        await menu.delete()
        await clear_user_access_cache(assigned_user_ids)

    async def get_permissions(self) -> list[str]:
        """
        获取所有权限标识
        """
        perms = await Permissions.filter(perm__isnull=False).values_list("perm", flat=True)
        return [str(p) for p in perms if p]

    async def get_options(self) -> list[dict[str, Any]]:
        """
        获取菜单下拉选项
        """
        menus = await Permissions.all()
        return self._build_options(menus)

    def _build_menu_tree(self, menus: list[Permissions], parent_id: int | None = None) -> list[MenuTree]:
        """构建菜单树"""
        tree: list[MenuTree] = []
        for menu in menus:
            if menu.parent_id == parent_id:
                children = self._build_menu_tree(menus, menu.id)
                tree.append(
                    MenuTree(
                        id=menu.id,
                        name=menu.name,
                        label=menu.name,
                        type=menu.type,
                        route_name=menu.route_name,
                        route_path=menu.route_path,
                        component=menu.component,
                        sort=menu.sort,
                        visible=menu.visible,
                        icon=menu.icon,
                        redirect=menu.redirect,
                        perm=menu.perm,
                        keep_alive=menu.keep_alive,
                        always_show=menu.always_show,
                        params=menu.params,
                        desc=menu.desc,
                        parent_id=menu.parent_id,
                        create_time=menu.created_at,
                        update_time=menu.updated_at,
                        children=children,
                    )
                )
        return sorted(tree, key=lambda item: item.sort)

    def _build_options(
        self,
        menus: list[Permissions],
        parent_id: int | None = None,
    ) -> list[dict[str, Any]]:
        """构建前端 ElTreeSelect 使用的嵌套菜单选项。"""
        options: list[dict[str, Any]] = []
        for menu in sorted(menus, key=lambda item: item.sort):
            if menu.parent_id == parent_id:
                option: dict[str, Any] = {
                    "id": menu.id,
                    "label": menu.name,
                }
                children = self._build_options(menus, menu.id)
                if children:
                    option["children"] = children
                options.append(option)
        return options


# 导出服务实例
menu_service = MenuService()
