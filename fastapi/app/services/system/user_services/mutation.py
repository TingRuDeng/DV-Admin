"""用户写操作服务。"""

from typing import Any, cast

from loguru import logger
from tortoise.transactions import atomic, in_transaction

from app.core.config import settings
from app.core.exceptions import BusinessError, NotFound, PermissionDenied, ValidationError
from app.core.security import hash_new_password
from app.db.models.oauth import Users
from app.db.models.system import Roles
from app.schemas.system import (
    BatchDeleteFailure,
    BatchDeleteResult,
    BatchDeleteSuccessItem,
    UserCreate,
    UserOut,
    UserPartialUpdate,
    UserUpdate,
)
from app.services.system.batch_delete import build_batch_delete_result, normalize_batch_ids
from app.services.system.data_scope import (
    apply_user_data_scope,
    can_manage_user_department,
    has_full_user_data_scope,
)
from app.services.system.field_permission import (
    can_write_sensitive_user_fields,
    has_sensitive_user_write,
)
from app.services.system.grant_boundary import GrantBoundary
from app.services.system.pinyin import build_user_pinyin
from app.services.system.user_services.cache import UserCacheMixin
from app.services.system.user_services.serializers import UserSerializerMixin
from app.services.token_blacklist import token_blacklist_service


class UserMutationMixin(UserCacheMixin, UserSerializerMixin):
    """承载用户创建、更新、删除和密码重置。"""

    @atomic()
    async def create(
        self,
        user_in: UserCreate,
        current_user: Users | None = None,
    ) -> UserOut:
        """
        创建用户
        """
        boundary = await GrantBoundary.load(current_user, "system:users:add")
        if boundary:
            current_user = boundary.actor
        # 检查用户名是否已存在
        existing = await Users.get_or_none(username=user_in.username)
        if existing:
            raise ValidationError("用户名已存在")

        await self._validate_sensitive_user_write(
            email=user_in.email,
            mobile=user_in.mobile,
            current_user=current_user,
        )
        await self._validate_department_write(current_user, user_in.dept_id)
        roles = await self._resolve_roles(user_in.role_ids)
        if not roles:
            default_role = await Roles.filter(is_default=1, status=1).select_for_update().first()
            if default_role:
                roles = [default_role]
        if boundary:
            await boundary.user(Users(dept_id=user_in.dept_id), roles, creating=True)

        # 检查手机号是否已存在
        if user_in.mobile:
            existing = await Users.get_or_none(mobile=user_in.mobile)
            if existing:
                raise ValidationError("手机号已存在")

        # 创建用户
        password = settings.default_password if user_in.password is None else user_in.password
        user = await Users.create(
            username=user_in.username,
            password=await hash_new_password(password),
            name=user_in.name,
            email=user_in.email,
            mobile=user_in.mobile,
            avatar=user_in.avatar,
            gender=user_in.gender,
            is_active=user_in.is_active,
            dept_id=user_in.dept_id,
        )

        # 关联角色
        if roles:
            await user.roles.add(*roles)

        return await self._serialize_user(user, current_user)


    @atomic()
    async def update(
        self,
        user_id: int,
        user_in: UserUpdate,
        current_user: Users | None = None,
    ) -> UserOut:
        """
        更新用户
        """
        user = await self._get_scoped_user(user_id, current_user)

        await self._validate_sensitive_user_write(
            email=user_in.email,
            mobile=user_in.mobile,
            current_user=current_user,
        )
        if user_in.dept_id is not None:
            await self._validate_department_write(current_user, user_in.dept_id)
        roles = (
            await self._resolve_roles(user_in.role_ids)
            if user_in.role_ids is not None
            else None
        )
        boundary = await GrantBoundary.load(current_user, "system:users:edit")
        if boundary:
            await boundary.user(user, roles, dept_id=user_in.dept_id)

        # 检查手机号是否已被其他用户使用
        if user_in.mobile:
            existing = await Users.get_or_none(mobile=user_in.mobile)
            if existing and existing.id != user_id:
                raise ValidationError("手机号已存在")

        # 更新用户字段
        update_fields: dict[str, Any] = {}
        if user_in.name is not None:
            update_fields["name"] = user_in.name
            update_fields["name_pinyin"], update_fields["name_pinyin_initials"] = (
                build_user_pinyin(user_in.name)
            )
        if user_in.email is not None:
            update_fields["email"] = user_in.email
        if user_in.mobile is not None:
            update_fields["mobile"] = user_in.mobile
        if user_in.gender is not None:
            update_fields["gender"] = user_in.gender
        if user_in.is_active is not None:
            update_fields["is_active"] = user_in.is_active
        if user_in.dept_id is not None:
            update_fields["dept_id"] = user_in.dept_id
        if user_in.avatar is not None:
            update_fields["avatar"] = user_in.avatar

        if update_fields:
            await Users.filter(id=user_id).update(**update_fields)
            await user.refresh_from_db()

        # 更新角色关联
        if roles is not None:
            # 清除现有角色
            await user.roles.clear()
            # 添加新角色
            if roles:
                await user.roles.add(*roles)

        # 清除用户缓存（角色变更会影响权限和菜单）
        await self._clear_user_cache(user_id)

        return await self._serialize_user(user, current_user)

    async def _validate_sensitive_user_write(
        self,
        email: str | None,
        mobile: str | None,
        current_user: Users | None,
    ) -> None:
        """校验当前操作者是否可写入用户手机号和邮箱。"""
        if not has_sensitive_user_write(email=email, mobile=mobile):
            return
        if await can_write_sensitive_user_fields(current_user):
            return
        raise ValidationError("缺少字段写入权限，不能写入手机号或邮箱")


    @atomic()
    async def partial_update(
        self,
        user_id: int,
        user_in: UserPartialUpdate,
        current_user: Users | None = None,
    ) -> UserOut:
        """
        局部更新用户（状态）
        """
        user = await self._get_scoped_user(user_id, current_user)

        # 更新状态
        user.is_active = user_in.is_active
        await user.save()

        # 清除用户缓存
        await self._clear_user_cache(user_id)

        return await self._serialize_user(user, current_user)


    @atomic()
    async def delete(
        self,
        user_id: int,
        current_user: Users | None = None,
    ) -> None:
        """
        删除用户
        """
        # 不能删除自己
        if current_user is not None and user_id == current_user.id:
            raise BusinessError("不能删除当前登录用户")

        user = await self._get_scoped_user(user_id, current_user, "system:users:delete")

        # 删除用户（级联删除角色关联）
        await user.delete()

        # 清除用户缓存
        await self._clear_user_cache(user_id)


    async def batch_delete(
        self,
        ids: list[int],
        current_user: Users | None = None,
    ) -> BatchDeleteResult:
        """批量删除用户并返回逐条结果。"""
        unique_ids = normalize_batch_ids(ids, resource_name="用户")
        users = await Users.filter(id__in=unique_ids).all()
        if len(users) != len(unique_ids):
            raise NotFound("用户不存在")

        # 预检必须覆盖整批对象；当前操作者需要得到“不能删除自己”的
        # 稳定逐条结果，即使其角色范围没有声明 SELF。
        scoped_query = await apply_user_data_scope(Users.all(), current_user)
        visible_ids: set[int] = set(
            cast(
                list[int],
                await scoped_query.filter(id__in=unique_ids).values_list("id", flat=True),
            )
        )
        if current_user is not None and current_user.id in unique_ids:
            visible_ids.add(current_user.id)
        if len(visible_ids) != len(unique_ids):
            raise NotFound("用户不存在")

        users_by_id = {user.id: user for user in users}
        success_items: list[BatchDeleteSuccessItem] = []
        failures: list[BatchDeleteFailure] = []
        for user_id in unique_ids:
            user = users_by_id[user_id]
            object_name = user.name or user.username
            if current_user is not None and user_id == current_user.id:
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name=object_name,
                        error_code="PROTECTED_OBJECT",
                        message="不能删除当前登录用户",
                        retryable=False,
                    )
                )
                continue

            try:
                async with in_transaction() as connection:
                    boundary = await GrantBoundary.load(current_user, "system:users:delete")
                    scoped_query = await apply_user_data_scope(
                        Users.all().using_db(connection),
                        boundary.actor if boundary else current_user,
                    )
                    locked_user = await (
                        scoped_query.filter(id=user_id).select_for_update().first()
                    )
                    if locked_user is None:
                        raise NotFound("用户不存在")
                    if boundary:
                        await boundary.user(locked_user)
                    await locked_user.delete(using_db=connection)
            except PermissionDenied as exc:
                failures.append(BatchDeleteFailure(object_id=str(user_id), object_name=object_name, error_code="PERMISSION_DENIED", message=exc.message, retryable=False))
                continue
            except NotFound:
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name=object_name,
                        error_code="NOT_FOUND",
                        message="用户不存在",
                        retryable=False,
                    )
                )
                continue
            except Exception:  # noqa: BLE001 - 单条失败不能阻塞其余项目
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name=object_name,
                        error_code="DELETE_FAILED",
                        message="删除用户失败",
                        retryable=True,
                    )
                )
                continue

            # 数据库提交后，缓存只是后处理；其故障不能把已删除对象报告成失败。
            try:
                await self._clear_user_cache(user_id)
            except Exception as exc:  # noqa: BLE001 - 记录后保留删除结果
                logger.warning("用户 {} 删除后清理缓存失败: {}", user_id, exc)

            success_items.append(
                BatchDeleteSuccessItem(object_id=str(user_id), object_name=object_name)
            )

        return build_batch_delete_result(unique_ids, success_items, failures)

    async def retry_batch_delete(
        self,
        ids: list[int],
        current_user: Users | None = None,
    ) -> BatchDeleteResult:
        """逐条重新校验并重试用户删除。"""
        unique_ids = normalize_batch_ids(ids, resource_name="用户")
        success_items: list[BatchDeleteSuccessItem] = []
        failures: list[BatchDeleteFailure] = []
        full_scope = await has_full_user_data_scope(current_user)

        for user_id in unique_ids:
            # 重试路径只按可见范围取对象，避免先查全表把范围外姓名带进响应。
            scoped_query = await apply_user_data_scope(Users.all(), current_user)
            visible = await scoped_query.filter(id=user_id).first()
            if visible is None and current_user is not None and user_id == current_user.id:
                # 当前登录用户即使因范围配置不可见，也维持稳定的自删保护结果。
                visible = current_user
            if visible is None:
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name="",
                        error_code="ALREADY_DELETED" if full_scope else "NOT_FOUND",
                        message="用户已不存在" if full_scope else "用户不存在",
                        retryable=False,
                    )
                )
                continue

            object_name = visible.name or visible.username
            if current_user is not None and user_id == current_user.id:
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name=object_name,
                        error_code="PROTECTED_OBJECT",
                        message="不能删除当前登录用户",
                        retryable=False,
                    )
                )
                continue

            try:
                tx_full_scope = full_scope
                async with in_transaction() as connection:
                    boundary = await GrantBoundary.load(current_user, "system:users:delete")
                    tx_actor = boundary.actor if boundary else current_user
                    # 操作者权限可能在预检后被并发收窄，事务内必须按刷新后的
                    # 操作者重新计算范围，不能沿用循环外的 full_scope。
                    tx_full_scope = await has_full_user_data_scope(
                        tx_actor,
                        using_db=connection,
                    )
                    scoped_query = await apply_user_data_scope(
                        Users.all().using_db(connection),
                        tx_actor,
                    )
                    locked_user = await (
                        scoped_query.filter(id=user_id).select_for_update().first()
                    )
                    if locked_user is None:
                        # 只有“重试 + 事务内仍全量可见”才表示对象已删除；
                        # 范围被收窄时统一按不存在处理，避免误报 ALREADY_DELETED。
                        raise NotFound(
                            "用户已不存在" if tx_full_scope else "用户不存在",
                        )
                    if boundary:
                        await boundary.user(locked_user)
                    await locked_user.delete(using_db=connection)
            except PermissionDenied as exc:
                failures.append(BatchDeleteFailure(object_id=str(user_id), object_name=object_name, error_code="PERMISSION_DENIED", message=exc.message, retryable=False))
                continue
            except NotFound:
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name="",
                        error_code="ALREADY_DELETED" if tx_full_scope else "NOT_FOUND",
                        message="用户已不存在" if tx_full_scope else "用户不存在",
                        retryable=False,
                    )
                )
                continue
            except Exception:  # noqa: BLE001 - 单条重试失败仍需可观察
                failures.append(
                    BatchDeleteFailure(
                        object_id=str(user_id),
                        object_name=object_name,
                        error_code="DELETE_FAILED",
                        message="删除用户失败",
                        retryable=True,
                    )
                )
                continue

            # 数据库提交后，缓存只是后处理；其故障不能把已删除对象报告成失败。
            try:
                await self._clear_user_cache(user_id)
            except Exception as exc:  # noqa: BLE001 - 记录后保留删除结果
                logger.warning("用户 {} 重试删除后清理缓存失败: {}", user_id, exc)

            success_items.append(
                BatchDeleteSuccessItem(object_id=str(user_id), object_name=object_name)
            )

        return build_batch_delete_result(unique_ids, success_items, failures)


    @atomic()
    async def reset_password(
        self,
        user_id: int,
        current_user: Users | None = None,
        password: str | None = None,
    ) -> None:
        """
        重置用户密码
        """
        user = await self._get_scoped_user(user_id, current_user, "system:users:password:reset")

        hashed = await hash_new_password(settings.default_password if password is None else password)
        revoked = await token_blacklist_service.revoke_all_user_tokens(
            user.id,
            reason="password_reset",
        )
        if not revoked:
            raise BusinessError("旧令牌撤销失败，密码未更新")

        user.password = hashed
        await user.save()

    async def _get_scoped_user(
        self,
        user_id: int,
        current_user: Users | None,
        permission: str = "system:users:edit",
    ) -> Users:
        """按操作者数据范围读取目标用户，不泄露越权对象是否存在。"""
        boundary = await GrantBoundary.load(current_user, permission)
        query = await apply_user_data_scope(Users.all(), boundary.actor if boundary else current_user)
        user = await query.filter(id=user_id).select_for_update().first()
        if user is None:
            raise NotFound("用户不存在")
        if boundary:
            await boundary.user(user)
        return user

    async def _validate_department_write(
        self,
        current_user: Users | None,
        dept_id: int | None,
    ) -> None:
        if await can_manage_user_department(current_user, dept_id):
            return
        raise ValidationError("目标部门超出当前用户数据范围")

    async def _resolve_roles(
        self,
        role_ids: list[int] | None,
    ) -> list[Roles]:
        """完整解析角色 ID，禁止静默忽略不存在的角色。"""
        unique_role_ids = list(dict.fromkeys(role_ids or []))
        if not unique_role_ids:
            return []
        roles = await Roles.filter(id__in=unique_role_ids).order_by("id").select_for_update()
        if len(roles) != len(unique_role_ids):
            raise ValidationError("角色不存在")
        return roles
