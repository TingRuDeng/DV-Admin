# -*- coding: utf-8 -*-

from django.db import transaction
from rest_framework import serializers

from drf_admin.apps.system.models import Departments


def _validate_parent_chain(parent_map, parent_id, self_id=None):
    """在已锁定树结构中校验父节点存在且祖先链无环。"""
    if parent_id not in parent_map:
        raise serializers.ValidationError('父部门不存在')
    visited = set()
    cursor = parent_id
    while cursor is not None:
        if self_id is not None and cursor == self_id:
            raise serializers.ValidationError('父部门不能为其本身或其子部门')
        if cursor in visited:
            raise serializers.ValidationError('父部门层级存在循环引用')
        visited.add(cursor)
        if cursor not in parent_map:
            raise serializers.ValidationError('父部门不存在')
        cursor = parent_map[cursor]


class DepartmentsSerializer(serializers.ModelSerializer):
    """
    部门管理序列化器
    """
    parent_id = serializers.IntegerField(required=False, allow_null=True)

    class Meta:
        model = Departments
        fields = [
            'id',
            'name',
            'status',
            'sort',
            'parent_id',
            'create_time',
            'update_time',
        ]

    def validate_parent_id(self, value):
        if value is not None and not Departments.objects.filter(id=value).exists():
            raise serializers.ValidationError('父部门不存在')
        return value

    def update(self, instance, validated_data):
        with transaction.atomic():
            parent_map = dict(
                Departments.objects.select_for_update().order_by('id').values_list('id', 'parent_id')
            )
            instance.refresh_from_db()
            if 'parent_id' in validated_data:
                parent_id = validated_data['parent_id']
                if parent_id is not None:
                    _validate_parent_chain(parent_map, parent_id, instance.id)
            instance.name = validated_data.get('name', instance.name)
            instance.status = validated_data.get('status', instance.status)
            instance.sort = validated_data.get('sort', instance.sort)
            if 'parent_id' in validated_data:
                # 显式传 None 表示移回顶级部门
                instance.parent_id = validated_data['parent_id']
            instance.save()
        return instance

    def create(self, validated_data):
        parent_id = validated_data.pop('parent_id', None)
        with transaction.atomic():
            parent_map = dict(
                Departments.objects.select_for_update().order_by('id').values_list('id', 'parent_id')
            )
            if parent_id is not None:
                _validate_parent_chain(parent_map, parent_id)
            instance = super().create(validated_data)
            if parent_id is not None:
                instance.parent_id = parent_id
                instance.save()
        return instance


class DepartmentsTreeSerializer(serializers.ModelSerializer):
    """
    部门数据序列化器(Element Tree)
    """
    id = serializers.IntegerField()
    label = serializers.CharField(max_length=20, source='name')
    children = serializers.ListField(read_only=True, required=False)
    parent_id = serializers.IntegerField(required=False, allow_null=True)

    class Meta:
        model = Departments
        fields = [
            'id',
            'label',
            'children',
            'name',
            'status',
            'sort',
            'parent_id',
            'create_time',
            'update_time',
        ]
