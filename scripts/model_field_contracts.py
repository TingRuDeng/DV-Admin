from __future__ import annotations

from dataclasses import dataclass

from scripts.model_contract_sentinel import NO_DEFAULT
from scripts.model_field_constraint_contracts import (
    assert_field_constraint_contract_catalog,
    iter_go_field_constraint_contracts,
)


@dataclass(frozen=True)
class GoFieldMetadataContract:
    """Go 字段元数据契约，锁定关键字段类型、可空性与迁移默认值。"""

    go_model: str
    field_name: str
    field_type: str
    null: bool
    default: object = NO_DEFAULT


@dataclass(frozen=True)
class DjangoFieldMetadataContract:
    """Django 字段元数据契约，锁定关键字段类型、null 和 default。"""

    django_model: str
    field_name: str
    field_type: str
    null: bool
    default: object = NO_DEFAULT


GO_FIELD_METADATA_CONTRACTS: tuple[GoFieldMetadataContract, ...] = (
    GoFieldMetadataContract(
        go_model="SystemPermission",
        field_name="created_at",
        field_type="pgtype.Timestamptz",
        null=False,
        default="CURRENT_TIMESTAMP",
    ),
    GoFieldMetadataContract(
        go_model="SystemPermission",
        field_name="updated_at",
        field_type="pgtype.Timestamptz",
        null=False,
        default="CURRENT_TIMESTAMP",
    ),
    GoFieldMetadataContract(
        go_model="SystemPermission",
        field_name="keep_alive",
        field_type="*bool",
        null=True,
        default=None,
    ),
    GoFieldMetadataContract(
        go_model="SystemPermission",
        field_name="always_show",
        field_type="*bool",
        null=True,
        default=None,
    ),
)

DJANGO_FIELD_METADATA_CONTRACTS: tuple[DjangoFieldMetadataContract, ...] = (
    DjangoFieldMetadataContract(
        django_model="system.permissions",
        field_name="keepAlive",
        field_type="BooleanField",
        null=True,
    ),
    DjangoFieldMetadataContract(
        django_model="system.permissions",
        field_name="alwaysShow",
        field_type="BooleanField",
        null=True,
    ),
)


def iter_go_field_metadata_contracts() -> tuple[GoFieldMetadataContract, ...]:
    """返回只读 Go 字段元数据契约目录。"""
    return GO_FIELD_METADATA_CONTRACTS


def iter_django_field_metadata_contracts() -> tuple[DjangoFieldMetadataContract, ...]:
    """返回只读 Django 字段元数据契约目录。"""
    return DJANGO_FIELD_METADATA_CONTRACTS


def assert_field_contract_catalog() -> None:
    """校验字段契约目录自身完整，避免无效契约进入验证门禁。"""
    metadata_keys = {
        (contract.go_model, contract.field_name)
        for contract in GO_FIELD_METADATA_CONTRACTS
    }
    django_metadata_keys = {
        (contract.django_model, contract.field_name)
        for contract in DJANGO_FIELD_METADATA_CONTRACTS
    }
    assert len(metadata_keys) == len(GO_FIELD_METADATA_CONTRACTS)
    assert len(django_metadata_keys) == len(DJANGO_FIELD_METADATA_CONTRACTS)
    assert_field_constraint_contract_catalog()
    for contract in GO_FIELD_METADATA_CONTRACTS:
        assert contract.go_model
        assert contract.field_name
        assert contract.field_type
    for contract in DJANGO_FIELD_METADATA_CONTRACTS:
        assert contract.django_model.startswith(("system.", "oauth."))
        assert contract.field_name
        assert contract.field_type.endswith("Field")


__all__ = [
    "DJANGO_FIELD_METADATA_CONTRACTS",
    "GO_FIELD_METADATA_CONTRACTS",
    "GoFieldMetadataContract",
    "DjangoFieldMetadataContract",
    "NO_DEFAULT",
    "assert_field_contract_catalog",
    "iter_django_field_metadata_contracts",
    "iter_go_field_metadata_contracts",
    "iter_go_field_constraint_contracts",
]
