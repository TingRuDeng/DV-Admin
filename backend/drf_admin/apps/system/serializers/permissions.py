# -*- coding: utf-8 -*-

from rest_framework import serializers

from drf_admin.apps.system.models import Permissions
from drf_admin.common.models import get_child_ids
from drf_admin.utils.views import TreeSerializer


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

    def update(self, instance, validated_data):
        parent = validated_data.get('parent')
        if parent is not None and parent.id in get_child_ids(instance.id, Permissions):
            raise serializers.ValidationError('父菜单不能为其本身或其子菜单')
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
