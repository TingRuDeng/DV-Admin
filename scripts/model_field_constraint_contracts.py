from __future__ import annotations

from dataclasses import dataclass

from scripts.model_contract_sentinel import NO_DEFAULT


@dataclass(frozen=True)
class GoFieldConstraintContract:
    """Go 字段约束契约，锁定迁移 SQL 的长度、唯一性和 Go 模型字段。"""

    go_model: str
    field_name: str
    max_length: object = NO_DEFAULT
    unique: object = NO_DEFAULT
    index: object = NO_DEFAULT


@dataclass(frozen=True)
class DjangoFieldConstraintContract:
    """Django 字段约束契约，锁定长度、唯一性和索引声明。"""

    django_model: str
    field_name: str
    max_length: object = NO_DEFAULT
    unique: object = NO_DEFAULT
    index: object = NO_DEFAULT


GO_FIELD_CONSTRAINT_CONTRACTS: tuple[GoFieldConstraintContract, ...] = (
    GoFieldConstraintContract(
        go_model="SystemPermission",
        field_name="name",
        max_length=30,
    ),
    GoFieldConstraintContract(
        go_model="SystemPermission",
        field_name="route_path",
        max_length=200,
    ),
    GoFieldConstraintContract(
        go_model="SystemPermission",
        field_name="perm",
        max_length=200,
    ),
    GoFieldConstraintContract(
        go_model="SystemRole",
        field_name="name",
        max_length=32,
        unique=True,
    ),
    GoFieldConstraintContract(
        go_model="SystemUser",
        field_name="username",
        max_length=150,
        unique=True,
    ),
    GoFieldConstraintContract(
        go_model="SystemUser",
        field_name="mobile",
        max_length=11,
        unique=True,
    ),
    GoFieldConstraintContract(
        go_model="SystemUser",
        field_name="email",
        max_length=254,
    ),
)

DJANGO_FIELD_CONSTRAINT_CONTRACTS: tuple[DjangoFieldConstraintContract, ...] = (
    DjangoFieldConstraintContract(
        django_model="system.permissions",
        field_name="name",
        max_length=30,
    ),
    DjangoFieldConstraintContract(
        django_model="system.permissions",
        field_name="route_path",
        max_length=200,
    ),
    DjangoFieldConstraintContract(
        django_model="system.permissions",
        field_name="perm",
        max_length=200,
    ),
    DjangoFieldConstraintContract(
        django_model="system.roles",
        field_name="name",
        max_length=32,
        unique=True,
    ),
    DjangoFieldConstraintContract(
        django_model="system.users",
        field_name="username",
        max_length=150,
        unique=True,
    ),
    DjangoFieldConstraintContract(
        django_model="system.users",
        field_name="mobile",
        max_length=11,
        unique=True,
    ),
    DjangoFieldConstraintContract(
        django_model="system.users",
        field_name="email",
        max_length=254,
    ),
)


def iter_go_field_constraint_contracts() -> tuple[GoFieldConstraintContract, ...]:
    """返回只读 Go 字段约束契约目录。"""
    return GO_FIELD_CONSTRAINT_CONTRACTS


def iter_django_field_constraint_contracts() -> tuple[DjangoFieldConstraintContract, ...]:
    """返回只读 Django 字段约束契约目录。"""
    return DJANGO_FIELD_CONSTRAINT_CONTRACTS


def assert_field_constraint_contract_catalog() -> None:
    """校验字段约束契约目录自身完整。"""
    constraint_keys = {
        (contract.go_model, contract.field_name)
        for contract in GO_FIELD_CONSTRAINT_CONTRACTS
    }
    django_constraint_keys = {
        (contract.django_model, contract.field_name)
        for contract in DJANGO_FIELD_CONSTRAINT_CONTRACTS
    }
    assert len(constraint_keys) == len(GO_FIELD_CONSTRAINT_CONTRACTS)
    assert len(django_constraint_keys) == len(DJANGO_FIELD_CONSTRAINT_CONTRACTS)
    for contract in GO_FIELD_CONSTRAINT_CONTRACTS:
        assert contract.go_model
        assert contract.field_name
        assert has_field_constraint(contract)
    for contract in DJANGO_FIELD_CONSTRAINT_CONTRACTS:
        assert contract.django_model.startswith(("system.", "oauth."))
        assert contract.field_name
        assert has_field_constraint(contract)


def has_field_constraint(contract) -> bool:
    """判断字段约束契约至少声明一种约束。"""
    return (
        contract.max_length is not NO_DEFAULT
        or contract.unique is not NO_DEFAULT
        or contract.index is not NO_DEFAULT
    )
