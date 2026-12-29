# -*- coding: utf-8 -*-

from django.db import transaction
from rest_framework import serializers

from drf_admin.apps.system.models import Permissions
from drf_admin.utils.views import TreeSerializer


def _validate_parent_chain(parent_map, parent_id, self_id=None):
    """在已锁定树结构中校验父节点存在且祖先链无环。"""
    if parent_id not in parent_map:
        raise serializers.ValidationError('父菜单不存在')
    visited = set()
    cursor = parent_id
    while cursor is not None:
        if self_id is not None and cursor == self_id:
            raise serializers.ValidationError('父菜单不能为其本身或其子菜单')
        if cursor in visited:
            raise serializers.ValidationError('父菜单层级存在循环引用')
        visited.add(cursor)
        if cursor not in parent_map:
            raise serializers.ValidationError('父菜单不存在')
        cursor = parent_map[cursor]


class MenusSerializer(serializers.ModelSerializer):
    """
    菜单管理序列化器
    """
    parent_id = serializers.PrimaryKeyRelatedField(
        source='parent',
        queryset=Permissions.objects.all(),
        required=False,
        allow_null=True,
    )

    class Meta:
        model = Permissions
        fields = [
            'id',
            'name',
            'type',
            'route_name',
            'route_path',
            'component',
            'sort',
            'visible',
            'icon',
            'redirect',
            'perm',
            'keepAlive',
            'alwaysShow',
            'params',
            'parent_id',
            'desc',
            'create_time',
            'update_time',
        ]

    def create(self, validated_data):
        with transaction.atomic():
            parent_map = dict(
                Permissions.objects.select_for_update().order_by('id').values_list('id', 'parent_id')
            )
            parent = validated_data.get('parent')
            if parent is not None:
                _validate_parent_chain(parent_map, parent.id)
            return super().create(validated_data)

    def update(self, instance, validated_data):
        with transaction.atomic():
            parent_map = dict(
                Permissions.objects.select_for_update().order_by('id').values_list('id', 'parent_id')
            )
            instance.refresh_from_db()
            parent = validated_data.get('parent')
            if parent is not None:
                _validate_parent_chain(parent_map, parent.id, instance.id)
            return super().update(instance, validated_data)



class MenusTreeSerializer(TreeSerializer):
    """
    菜单数据序列化器(Element Tree)
    """
    parent_id = serializers.PrimaryKeyRelatedField(source='parent', read_only=True)
    children = serializers.ListField(read_only=True, required=False)

    class Meta:
        model = Permissions
        fields = [
            'id',
            'label',
            'children',
            'name',
            'type',
            'route_name',
            'route_path',
            'component',
            'sort',
            'visible',
            'icon',
            'redirect',
            'perm',
            'keepAlive',
            'alwaysShow',
            'params',
            'parent_id',
            'desc',
            'create_time',
            'update_time',
        ]


class MenusOptionsSerializer(TreeSerializer):
    """
    菜单选项序列化器(下拉框)
    """
    class Meta:
        model = Permissions
        fields = ['id', 'label', 'parent']
