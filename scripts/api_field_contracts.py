from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class FieldContract:
    """描述一个对外响应对象的字段集合契约。"""

    key: str
    canonical: frozenset[str]
    django_only: frozenset[str] = frozenset()
    go_only: frozenset[str] = frozenset()
    converge: frozenset[str] = frozenset()
    string_array_fields: frozenset[str] = frozenset()
    django_source: str = ""
    go_source: str = ""


API_FIELD_CONTRACTS: tuple[FieldContract, ...] = (
    FieldContract(
        key="information_password_policy",
        canonical=frozenset({"minLength", "maxLength"}),
        django_source="drf_admin.apps.information.serializers.centre.PasswordPolicySerializer",
        go_source="go-backend/internal/modules/information/service.go:PasswordPolicyOut",
    ),
    FieldContract(
        key="auth_info",
        canonical=frozenset(
            {"avatar", "deptName", "email", "gender", "id", "mobile", "name", "perms", "roleNames", "roles", "username"}
        ),
        go_only=frozenset({"createdAt", "deptId", "isActive", "updatedAt"}),
        string_array_fields=frozenset({"roles", "perms"}),
        django_source="drf_admin.apps.system.models.Users.get_user_info",
        go_source="go-backend/internal/modules/oauth/models.go:UserInfo",
    ),
    FieldContract(
        key="auth_routes",
        canonical=frozenset({"children", "component", "meta", "name", "path", "redirect"}),
        django_source="drf_admin.apps.system.models.Users.get_menus",
        go_source="go-backend/internal/modules/oauth/route_adapter.go:RouteVO",
    ),
    FieldContract(
        key="information_profile",
        canonical=frozenset(
            {
                "avatar",
                "deptName",
                "email",
                "gender",
                "id",
                "mobile",
                "name",
                "roleNames",
                "username",
            }
        ),
        django_only=frozenset({"createTime"}),
        go_only=frozenset(
            {
                "createdAt",
                "deptId",
                "isActive",
                "permissions",
                "perms",
                "roles",
                "updatedAt",
            }
        ),
        django_source="drf_admin.apps.information.serializers.centre.InformationSerializer",
        go_source="go-backend/internal/modules/information/service.go:UserProfileOut",
    ),
    FieldContract(
        key="information_profile_update",
        canonical=frozenset(
            {
                "avatar",
                "deptName",
                "email",
                "gender",
                "id",
                "mobile",
                "name",
                "roleNames",
                "username",
            }
        ),
        django_only=frozenset({"createTime"}),
        go_only=frozenset(
            {
                "createdAt",
                "deptId",
                "isActive",
                "perms",
                "roles",
                "updatedAt",
            }
        ),
        django_source="drf_admin.apps.information.serializers.centre.InformationSerializer",
        go_source="go-backend/internal/modules/oauth/models.go:UserInfo",
    ),
    FieldContract(
        key="information_avatar",
        canonical=frozenset({"avatar", "url"}),
        django_source="drf_admin.apps.information.serializers.centre.AvatarInfoSerializer",
        go_source="go-backend/internal/modules/information/service.go:AvatarInfoOut",
    ),
    FieldContract(
        key="users_out",
        canonical=frozenset({"avatar", "deptId", "deptName", "email", "gender", "id", "isActive", "mobile", "name", "roleNames", "roles", "username"}),
        django_only=frozenset({"dateJoined", "isSuperuser", "rolesList"}),
        go_only=frozenset({"createdAt", "updatedAt"}),
        django_source="drf_admin.apps.system.serializers.users.UsersSerializer",
        go_source="go-backend/internal/modules/system/models.go:UserOut",
    ),
    FieldContract(
        key="users_form_out",
        canonical=frozenset({"avatar", "deptId", "deptName", "email", "gender", "id", "isActive", "mobile", "name", "roleNames", "roles", "username"}),
        django_only=frozenset({"dateJoined", "isSuperuser", "rolesList"}),
        go_only=frozenset({"createdAt", "updatedAt"}),
        django_source="drf_admin.apps.system.serializers.users.UsersSerializer",
        go_source="go-backend/internal/modules/system/models.go:UserOut",
    ),
    FieldContract(
        key="user_option",
        canonical=frozenset(
            {"id", "value", "label", "username", "namePinyin", "namePinyinInitials"}
        ),
        django_source="drf_admin.apps.system.serializers.users.UsersOptionsSerializer",
        go_source="go-backend/internal/modules/system/models.go:UserOption",
    ),
    FieldContract(
        key="encoded_file",
        canonical=frozenset({"filename", "content", "contentType"}),
        django_source="drf_admin.apps.system.services.user_import_export._encoded_file",
        go_source="go-backend/internal/modules/system/user_import_export.go:EncodedFile",
    ),
    FieldContract(
        key="user_import_result",
        canonical=frozenset({"validCount", "skippedCount", "invalidCount", "messageList"}),
        django_source="drf_admin.apps.system.services.user_import_export.import_users",
        go_source="go-backend/internal/modules/system/user_import_export.go:UserImportResult",
    ),
    FieldContract(
        key="roles_out",
        canonical=frozenset(
            {
                "code",
                "createTime",
                "dataScope",
                "deptIds",
                "desc",
                "id",
                "isDefault",
                "name",
                "permissions",
                "sort",
                "status",
                "updateTime",
            }
        ),
        django_source="drf_admin.apps.system.serializers.roles.RolesSerializer",
        go_source="go-backend/internal/modules/system/models.go:RoleOut",
    ),
    FieldContract(
        key="roles_with_permissions",
        canonical=frozenset(
            {
                "code",
                "createTime",
                "dataScope",
                "deptIds",
                "desc",
                "id",
                "isDefault",
                "name",
                "permissions",
                "sort",
                "status",
                "updateTime",
            }
        ),
        django_source="drf_admin.apps.system.serializers.roles.RolesSerializer",
        go_source="go-backend/internal/modules/system/models.go:RoleOut",
    ),
    FieldContract(
        key="menus_out",
        canonical=frozenset(
            {
                "alwaysShow",
                "component",
                "createTime",
                "desc",
                "icon",
                "id",
                "keepAlive",
                "name",
                "params",
                "parentId",
                "perm",
                "redirect",
                "routeName",
                "routePath",
                "sort",
                "type",
                "updateTime",
                "visible",
            }
        ),
        django_source="drf_admin.apps.system.serializers.permissions.MenusSerializer",
        go_source="go-backend/internal/modules/system/models.go:MenuOut",
    ),
    FieldContract(
        key="menus_tree",
        canonical=frozenset(
            {
                "alwaysShow",
                "component",
                "desc",
                "icon",
                "id",
                "keepAlive",
                "name",
                "params",
                "children",
                "createTime",
                "label",
                "parentId",
                "perm",
                "redirect",
                "routeName",
                "routePath",
                "sort",
                "type",
                "updateTime",
                "visible",
            }
        ),
        django_source="drf_admin.apps.system.serializers.permissions.MenusTreeSerializer",
        go_source="go-backend/internal/modules/system/models.go:MenuTree",
    ),


    FieldContract(
        key="depts_out",
        canonical=frozenset({"createTime", "id", "name", "parentId", "sort", "status", "updateTime"}),
        django_source="drf_admin.apps.system.serializers.departments.DepartmentsSerializer",
        go_source="go-backend/internal/modules/system/models.go:DeptOut",
    ),
    FieldContract(
        key="depts_tree",
        canonical=frozenset({"children", "createTime", "id", "label", "name", "parentId", "sort", "status", "updateTime"}),
        django_source="drf_admin.apps.system.serializers.departments.DepartmentsTreeSerializer",
        go_source="go-backend/internal/modules/system/models.go:DeptTree",
    ),
    FieldContract(
        key="notices_page",
        canonical=frozenset(
            {
                "content",
                "createTime",
                "id",
                "level",
                "publishStatus",
                "publishTime",
                "publisherId",
                "publisherName",
                "revokeTime",
                "targetType",
                "targetUserIds",
                "title",
                "type",
                "updateTime",
            }
        ),
        django_source="drf_admin.apps.system.serializers.notices.NoticesSerializer",
        go_source="go-backend/internal/modules/system/notice_service.go:NoticeOut",
    ),
    FieldContract(
        key="notices_form",
        canonical=frozenset(
            {"content", "id", "level", "targetType", "targetUserIds", "title", "type"}
        ),
        django_only=frozenset(
            {
                "createTime",
                "publishStatus",
                "publishTime",
                "publisherId",
                "publisherName",
                "revokeTime",
                "updateTime",
            }
        ),
        django_source="drf_admin.apps.system.serializers.notices.NoticesSerializer",
        go_source="go-backend/internal/modules/system/notice_service.go:NoticeFormOut",
    ),
    FieldContract(
        key="notices_detail",
        canonical=frozenset(
            {
                "content",
                "id",
                "level",
                "publishStatus",
                "publishTime",
                "publisherName",
                "title",
                "type",
            }
        ),
        django_only=frozenset(
            {
                "createTime",
                "publisherId",
                "revokeTime",
                "targetType",
                "targetUserIds",
                "updateTime",
            }
        ),
        django_source="drf_admin.apps.system.serializers.notices.NoticesSerializer",
        go_source="go-backend/internal/modules/system/notice_service.go:NoticeDetailOut",
    ),
    FieldContract(
        key="notices_my_page",
        canonical=frozenset(
            {
                "content",
                "createTime",
                "id",
                "isRead",
                "level",
                "publishStatus",
                "publishTime",
                "publisherId",
                "publisherName",
                "revokeTime",
                "targetType",
                "targetUserIds",
                "title",
                "type",
                "updateTime",
            }
        ),
        django_source="drf_admin.apps.system.serializers.notices.NoticeMyPageSerializer",
        go_source="go-backend/internal/modules/system/notice_service.go:NoticeMyPageOut",
    ),
    FieldContract(
        key="logs_out",
        canonical=frozenset(
            {
                "browser",
                "createdAt",
                "errorMsg",
                "executionTime",
                "id",
                "ip",
                "method",
                "name",
                "operation",
                "os",
                "objectId",
                "objectType",
                "path",
                "queryParams",
                "requestBody",
                "requestId",
                "requestContext",
                "responseBody",
                "responseStatus",
                "status",
                "updatedAt",
                "userId",
                "username",
            }
        ),
        django_source="drf_admin.apps.system.serializers.logs.OperationLogSerializer",
        go_source="go-backend/internal/modules/system/log_service.go:OperationLogOut",
    ),
    FieldContract(
        key="batch_delete_result",
        canonical=frozenset(
            {
                "failedCount",
                "failures",
                "processedCount",
                "status",
                "successCount",
                "successItems",
                "totalCount",
            }
        ),
        django_source="drf_admin.apps.system.serializers.batch_delete.BatchDeleteResultSerializer",
        go_source="go-backend/internal/modules/system/models.go:BatchDeleteResult",
    ),
)

ENDPOINT_FIELD_CONTRACTS: dict[str, str] = {
    "information_password_policy": "information_password_policy",
    "auth_info": "auth_info",
    "auth_routes": "auth_routes",
    "information_profile": "information_profile",
    "information_profile_update": "information_profile_update",
    "information_avatar": "information_avatar",
    "users_page": "users_out",
    "users_options": "user_option",
    "users_form": "users_form_out",
    "users_create": "users_out",
    "users_update": "users_out",
    "users_template": "encoded_file",
    "users_import": "user_import_result",
    "users_export": "encoded_file",
    "users_delete": "batch_delete_result",
    "users_delete_retry": "batch_delete_result",
    "roles_page": "roles_out",
    "roles_form": "roles_with_permissions",
    "roles_create": "roles_out",
    "roles_update": "roles_out",
    "roles_delete": "batch_delete_result",
    "roles_delete_retry": "batch_delete_result",
    "menus_tree": "menus_tree",
    "menus_create": "menus_out",
    "menus_update": "menus_out",
    "depts_tree": "depts_tree",
    "depts_create": "depts_out",
    "depts_update": "depts_out",
    "notices_page": "notices_page",
    "notices_create": "notices_page",
    "notices_update": "notices_page",
    "notices_delete": "batch_delete_result",
    "notices_delete_retry": "batch_delete_result",
    "notices_form": "notices_form",
    "notices_detail": "notices_detail",
    "notices_my_page": "notices_my_page",
    "logs_page": "logs_out",
    "logs_detail": "logs_out",
}

FIELD_CONTRACT_EXEMPT_ENDPOINTS = frozenset(
    {
        "auth_login",
        "auth_refresh",
        "auth_oidc_authorize",
        "auth_oidc_end_session",
        "auth_oidc_login",
        "files_upload",
    }
)


def iter_api_field_contracts() -> tuple[FieldContract, ...]:
    """返回不可变 API 字段契约目录。"""
    return API_FIELD_CONTRACTS


def iter_endpoint_field_contracts() -> tuple[tuple[str, str], ...]:
    """返回端点到字段契约的覆盖关系。"""
    return tuple(ENDPOINT_FIELD_CONTRACTS.items())


def iter_read_endpoint_field_contracts() -> tuple[tuple[str, str], ...]:
    """返回端点到字段契约的覆盖关系，保留旧入口兼容测试。"""
    return iter_endpoint_field_contracts()


def iter_field_contract_exempt_endpoints() -> frozenset[str]:
    """返回不适用双后端字段契约的端点。"""
    return FIELD_CONTRACT_EXEMPT_ENDPOINTS


def iter_field_contract_exempt_read_endpoints() -> frozenset[str]:
    """返回不适用双后端字段契约的端点，保留旧入口兼容测试。"""
    return iter_field_contract_exempt_endpoints()


def iter_api_field_converge_items() -> tuple[tuple[str, str], ...]:
    """返回所有待收敛字段，用于技术债看板和验证脚本展示。"""
    return tuple(
        (contract.key, field)
        for contract in API_FIELD_CONTRACTS
        for field in sorted(contract.converge)
    )


def assert_api_field_contract_catalog() -> None:
    """校验字段契约目录自身一致性，避免无效清单进入门禁。"""
    keys = {contract.key for contract in API_FIELD_CONTRACTS}
    assert len(keys) == len(API_FIELD_CONTRACTS)
    for contract in API_FIELD_CONTRACTS:
        _assert_field_contract(contract)
    for field_contract_key in ENDPOINT_FIELD_CONTRACTS.values():
        assert field_contract_key in keys


def _assert_field_contract(contract: FieldContract) -> None:
    """校验单个字段契约的基础结构。"""
    assert contract.key
    assert contract.canonical
    assert contract.django_source
    assert contract.go_source
    assert contract.string_array_fields <= contract.canonical
    assert contract.canonical.isdisjoint(contract.django_only)
    assert contract.canonical.isdisjoint(contract.go_only)
    assert contract.django_only.isdisjoint(contract.go_only)
    allowed_drift = contract.django_only | contract.go_only
    assert contract.converge <= allowed_drift
