# -*- coding: utf-8 -*-

import logging

from django.conf import settings
from django.core.cache import cache
from django.db import transaction
from django.db.models.signals import m2m_changed, post_save, pre_delete, pre_save
from django.dispatch import receiver
from django_redis import get_redis_connection

from drf_admin.apps.system.models import Permissions, Roles, Users
from drf_admin.apps.system.services.pinyin import build_user_pinyin

logger = logging.getLogger('error')


def clear_user_permission_cache(user_id):
    """清除单个用户的 RBAC 权限缓存，兼容 Redis 与本地缓存后端。"""
    try:
        if settings.REDIS_HOST and settings.REDIS_PORT:
            conn = get_redis_connection('user_info')
            conn.hdel(f'user_info_{user_id}', 'perms')
        else:
            cache.delete(f'user_info_{user_id}_perms')
    except NotImplementedError:
        cache.delete(f'user_info_{user_id}_perms')
    except Exception as e:
        logger.error(f"清除用户 {user_id} 权限缓存失败: {str(e)}")


@receiver(pre_save, sender=Users)
def populate_user_pinyin_on_raw_save(sender, instance, raw=False, **kwargs):
    """loaddata 等 raw 保存缺少拼音列时按姓名补齐。"""
    if not raw:
        return
    if instance.name and not instance.name_pinyin and not instance.name_pinyin_initials:
        instance.name_pinyin, instance.name_pinyin_initials = build_user_pinyin(instance.name)


@receiver(post_save, sender=Users)
def assign_default_role(sender, instance, created, **kwargs):
    if created:
        default_role = Roles.objects.filter(is_default=True, status=1).first()
        if default_role:
            instance.roles.add(default_role)


@receiver(post_save, sender=Roles)
def role_saved(sender, instance, created, **kwargs):
    if not created:
        user_ids = list(Users.objects.filter(roles=instance).values_list("id", flat=True))
        for user_id in user_ids:
            clear_user_permission_cache(user_id)
        transaction.on_commit(lambda: [clear_user_permission_cache(uid) for uid in user_ids])


@receiver(m2m_changed, sender=Roles.permissions.through)
def role_permissions_changed(sender, instance, **kwargs):
    try:
        user_ids = Users.objects.filter(roles=instance).values_list('id', flat=True)
        for user_id in user_ids:
            clear_user_permission_cache(user_id)
    except Exception as e:
        logger.error(f"处理角色权限变更信号时出错: {str(e)}")


@receiver(m2m_changed, sender=Users.roles.through)
def user_roles_changed(sender, instance, **kwargs):
    clear_user_permission_cache(instance.id)


@receiver(pre_delete, sender=Roles)
def role_deleting(sender, instance, **kwargs):
    """角色删除前清除关联用户缓存，避免级联删除绕过 m2m_changed。"""
    try:
        user_ids = Users.objects.filter(roles=instance).values_list('id', flat=True)
        for user_id in user_ids:
            clear_user_permission_cache(user_id)
    except Exception as e:
        logger.error(f"处理角色删除信号时出错: {str(e)}")


@receiver(post_save, sender=Permissions)
def permission_saved(sender, instance, created, **kwargs):
    """权限码变更后清除所有关联用户缓存。"""
    if created:
        return
    try:
        user_ids = (
            Users.objects.filter(roles__permissions=instance)
            .values_list('id', flat=True)
            .distinct()
        )
        for user_id in user_ids:
            clear_user_permission_cache(user_id)
    except Exception as e:
        logger.error(f"处理权限更新信号时出错: {str(e)}")


@receiver(pre_delete, sender=Permissions)
def permission_deleting(sender, instance, **kwargs):
    """权限对象删除前清除关联用户缓存，避免级联删除绕过 m2m_changed。"""
    try:
        user_ids = Users.objects.filter(roles__permissions=instance).values_list('id', flat=True).distinct()
        for user_id in user_ids:
            clear_user_permission_cache(user_id)
    except Exception as e:
        logger.error(f"处理权限删除信号时出错: {str(e)}")
