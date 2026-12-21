# -*- coding: utf-8 -*-

import re

import django_filters
from django.db.models import Exists, OuterRef
from rest_framework.exceptions import ValidationError

from drf_admin.apps.system.models import Departments, Users
from drf_admin.common.models import get_child_ids

_INTEGER_PATTERN = re.compile(r"^[+-]?\d+$")


def parse_strict_role_id_text(raw):
    """严格解析查询参数中的角色 ID，拒绝空值、小数和非整数文本。"""
    if not isinstance(raw, str):
        raise ValidationError("roleId 必须为整数")
    text = raw.strip()
    if not text or _INTEGER_PATTERN.fullmatch(text) is None:
        raise ValidationError("roleId 必须为整数")
    return int(text)


def validate_role_id_query_params(query_params):
    """出现 roleId / role_id 查询键时立即校验，避免被过滤器静默忽略。"""
    for key in ("roleId", "role_id"):
        if key in query_params:
            parse_strict_role_id_text(query_params.get(key))


def filter_users_by_role(queryset, role_id):
    """用 EXISTS 过滤拥有指定角色的用户，避免多对多连接产生重复行。"""
    if role_id is None:
        return queryset
    role_links = Users.roles.through.objects.filter(
        users_id=OuterRef("pk"),
        roles_id=role_id,
    )
    return queryset.filter(Exists(role_links))


class UsersFilter(django_filters.rest_framework.FilterSet):
    """自定义用户管理过滤器"""
    dept_id = django_filters.rest_framework.NumberFilter(method='dept_service_filter')
    role_id = django_filters.rest_framework.NumberFilter(method='role_service_filter')

    class Meta:
        model = Users
        fields = ['is_active', 'dept_id', 'role_id']

    def dept_service_filter(self, queryset, name, value):
        """过滤该部门及所有子部门下的用户"""
        return queryset.filter(dept_id__in=get_child_ids(value, Departments))

    def role_service_filter(self, queryset, name, value):
        """过滤拥有该角色的用户，保持与数据范围叠加。"""
        return filter_users_by_role(queryset, value)
