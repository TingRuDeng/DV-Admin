from __future__ import annotations

from dataclasses import dataclass, field
from types import MappingProxyType
from typing import Mapping

from scripts.model_field_contracts import (
    NO_DEFAULT,
    assert_field_contract_catalog,
    iter_django_field_metadata_contracts,
    iter_go_field_constraint_contracts,
    iter_go_field_metadata_contracts,
)
from scripts.model_field_constraint_contracts import (
    iter_django_field_constraint_contracts,
)
from scripts.model_index_contracts import (
    assert_model_index_contract_catalog,
    iter_go_model_index_contracts,
    iter_go_unique_together_contracts,
)


COMMON_DJANGO_FIELD_ALIASES = MappingProxyType(
    {
        "create_time": "CreatedAt",
        "update_time": "UpdatedAt",
    }
)


@dataclass(frozen=True)
class DjangoGoModelContract:
    """Django 到 Go 的模型映射契约，集中声明迁移边界差异。"""

    django_model: str
    go_model: str
    django_table: str
    go_table: str
    field_aliases: Mapping[str, str] = field(default_factory=dict)


@dataclass(frozen=True)
class DjangoGoRelationContract:
    """Django 到 Go 的多对多关联契约，集中声明 through 表结构。"""

    django_model: str
    django_field: str
    django_through_table: str
    django_backward_key: str
    django_forward_key: str
    go_model: str
    go_through_table: str
    go_backward_key: str
    go_forward_key: str


# 模型契约只覆盖系统模块与认证模块的表，与 AGENTS.md 的表名前缀约定一致。
MODEL_APP_PREFIXES = ("system", "oauth")


def _has_app_prefix(value: str, separator: str) -> bool:
    return any(value.startswith(f"{prefix}{separator}") for prefix in MODEL_APP_PREFIXES)


def merged_aliases(*aliases: Mapping[str, str]) -> Mapping[str, str]:
    """合并字段别名，返回只读映射，避免调用方修改共享契约。"""
    result: dict[str, str] = {}
    for alias in aliases:
        result.update(alias)
    return MappingProxyType(result)


DJANGO_GO_MODEL_CONTRACTS: tuple[DjangoGoModelContract, ...] = (
    DjangoGoModelContract(
        django_model="system.departments",
        go_model="SystemDepartment",
        django_table="system_departments",
        go_table="system_departments",
        field_aliases=COMMON_DJANGO_FIELD_ALIASES,
    ),
    DjangoGoModelContract(
        django_model="system.permissions",
        go_model="SystemPermission",
        django_table="system_permissions",
        go_table="system_permissions",
        field_aliases=merged_aliases(
            COMMON_DJANGO_FIELD_ALIASES,
            {
                "keepAlive": "KeepAlive",
                "alwaysShow": "AlwaysShow",
            },
        ),
    ),
    DjangoGoModelContract(
        django_model="system.roles",
        go_model="SystemRole",
        django_table="system_roles",
        go_table="system_roles",
        field_aliases=COMMON_DJANGO_FIELD_ALIASES,
    ),
    DjangoGoModelContract(
        django_model="system.users",
        go_model="SystemUser",
        django_table="system_users",
        go_table="system_users",
        field_aliases=COMMON_DJANGO_FIELD_ALIASES,
    ),
    DjangoGoModelContract(
        django_model="system.notices",
        go_model="SystemNotice",
        django_table="system_notices",
        go_table="system_notices",
        field_aliases=COMMON_DJANGO_FIELD_ALIASES,
    ),
    DjangoGoModelContract(
        django_model="system.noticereads",
        go_model="SystemNoticeRead",
        django_table="system_notice_reads",
        go_table="system_notice_reads",
        field_aliases=COMMON_DJANGO_FIELD_ALIASES,
    ),
    DjangoGoModelContract(
        django_model="oauth.oidcidentity",
        go_model="OauthOidcIdentity",
        django_table="oauth_oidc_identities",
        go_table="oauth_oidc_identities",
        field_aliases=COMMON_DJANGO_FIELD_ALIASES,
    ),
)

DJANGO_GO_RELATION_CONTRACTS: tuple[DjangoGoRelationContract, ...] = (
    DjangoGoRelationContract(
        django_model="system.roles",
        django_field="permissions",
        django_through_table="system_roles_to_system_permissions",
        django_backward_key="roles_id",
        django_forward_key="permissions_id",
        go_model="SystemRolesToSystemPermission",
        go_through_table="system_roles_to_system_permissions",
        go_backward_key="roles_id",
        go_forward_key="permissions_id",
    ),
    DjangoGoRelationContract(
        django_model="system.roles",
        django_field="data_depts",
        django_through_table="system_roles_to_system_departments",
        django_backward_key="roles_id",
        django_forward_key="departments_id",
        go_model="SystemRolesToSystemDepartment",
        go_through_table="system_roles_to_system_departments",
        go_backward_key="roles_id",
        go_forward_key="departments_id",
    ),
    DjangoGoRelationContract(
        django_model="system.users",
        django_field="roles",
        django_through_table="system_users_to_system_roles",
        django_backward_key="users_id",
        django_forward_key="roles_id",
        go_model="SystemUsersToSystemRole",
        go_through_table="system_users_to_system_roles",
        go_backward_key="users_id",
        go_forward_key="roles_id",
    ),
)


def iter_django_go_model_contracts() -> tuple[DjangoGoModelContract, ...]:
    """返回 Django 到 Go 的只读模型契约目录。"""
    return DJANGO_GO_MODEL_CONTRACTS


def iter_django_model_table_contracts() -> tuple[DjangoGoModelContract, ...]:
    """返回只读 Django/Go 模型表名契约目录。"""
    return DJANGO_GO_MODEL_CONTRACTS


def iter_go_alias_targets() -> tuple[tuple[DjangoGoModelContract, tuple[str, ...]], ...]:
    """返回每个模型契约声明的 Go struct 字段别名目标。"""
    return tuple(
        (contract, tuple(sorted(set(contract.field_aliases.values()))))
        for contract in DJANGO_GO_MODEL_CONTRACTS
    )


def iter_django_go_relation_contracts() -> tuple[DjangoGoRelationContract, ...]:
    """返回 Django 到 Go 的只读多对多关联表契约目录。"""
    return DJANGO_GO_RELATION_CONTRACTS


def iter_django_relation_through_contracts() -> tuple[DjangoGoRelationContract, ...]:
    """返回只读 Django 多对多 through 表契约目录。"""
    return DJANGO_GO_RELATION_CONTRACTS


def iter_go_relation_contracts() -> tuple[DjangoGoRelationContract, ...]:
    """返回只读 Go 多对多关联契约目录。"""
    return DJANGO_GO_RELATION_CONTRACTS


def assert_model_contract_catalog() -> None:
    """校验模型契约目录自身完整，避免无效契约进入验证门禁。"""
    django_models = {contract.django_model for contract in DJANGO_GO_MODEL_CONTRACTS}
    assert len(django_models) == len(DJANGO_GO_MODEL_CONTRACTS)
    relation_keys = {
        (contract.django_model, contract.django_field)
        for contract in DJANGO_GO_RELATION_CONTRACTS
    }
    assert len(relation_keys) == len(DJANGO_GO_RELATION_CONTRACTS)
    assert_field_contract_catalog()
    assert_model_index_contract_catalog()
    for contract in DJANGO_GO_MODEL_CONTRACTS:
        assert _has_app_prefix(contract.django_model, ".")
        assert contract.go_model
        assert _has_app_prefix(contract.django_table, "_")
        assert contract.go_table == contract.django_table
    for contract in DJANGO_GO_RELATION_CONTRACTS:
        assert contract.django_model.startswith("system.")
        assert contract.django_field
        assert contract.django_through_table.startswith("system_")
        assert contract.go_model
        assert contract.go_through_table == contract.django_through_table
        assert contract.go_backward_key == contract.django_backward_key
        assert contract.go_forward_key == contract.django_forward_key


__all__ = [
    "COMMON_DJANGO_FIELD_ALIASES",
    "DJANGO_GO_MODEL_CONTRACTS",
    "DJANGO_GO_RELATION_CONTRACTS",
    "DjangoGoModelContract",
    "DjangoGoRelationContract",
    "NO_DEFAULT",
    "assert_model_contract_catalog",
    "iter_django_go_model_contracts",
    "iter_django_go_relation_contracts",
    "iter_django_field_constraint_contracts",
    "iter_django_field_metadata_contracts",
    "iter_django_model_table_contracts",
    "iter_django_relation_through_contracts",
    "iter_go_alias_targets",
    "iter_go_field_constraint_contracts",
    "iter_go_field_metadata_contracts",
    "iter_go_model_index_contracts",
    "iter_go_relation_contracts",
    "iter_go_unique_together_contracts",
]
