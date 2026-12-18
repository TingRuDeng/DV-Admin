from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class GoModelIndexContract:
    """Go 迁移模型索引契约，锁定 migration CREATE INDEX 声明。"""

    go_model: str
    indexes: tuple[tuple[str, ...], ...]


@dataclass(frozen=True)
class GoUniqueTogetherContract:
    """Go 迁移模型唯一组合契约，锁定 migration UNIQUE 约束。"""

    go_model: str
    fields: tuple[str, ...]


GO_MODEL_INDEX_CONTRACTS: tuple[GoModelIndexContract, ...] = (
    GoModelIndexContract(
        go_model="SystemPermission",
        indexes=(
            ("type",),
            ("route_name",),
            ("visible",),
            ("parent_id", "sort"),
        ),
    ),
    GoModelIndexContract(
        go_model="SystemRole",
        indexes=(
            ("code",),
            ("status",),
            ("is_default",),
            ("data_scope",),
        ),
    ),
    GoModelIndexContract(
        go_model="SystemDepartment",
        indexes=(
            ("status",),
            ("parent_id", "sort"),
        ),
    ),
    GoModelIndexContract(
        go_model="SystemNotice",
        indexes=(
            ("publish_status",),
            ("publisher_id",),
            ("publish_status", "publish_time"),
        ),
    ),
    GoModelIndexContract(
        go_model="SystemNoticeRead",
        indexes=(("user_id",),),
    ),
    GoModelIndexContract(
        go_model="SystemUser",
        indexes=(
            ("username",),
            ("mobile",),
            ("email",),
            ("is_active",),
            ("dept_id", "is_active"),
        ),
    ),
    GoModelIndexContract(
        go_model="OauthOidcIdentity",
        indexes=(("user_id",),),
    ),
)

GO_UNIQUE_TOGETHER_CONTRACTS: tuple[GoUniqueTogetherContract, ...] = (
    GoUniqueTogetherContract(
        go_model="SystemNoticeRead",
        fields=("notice_id", "user_id"),
    ),
    GoUniqueTogetherContract(
        go_model="OauthOidcIdentity",
        fields=("issuer", "subject"),
    ),
)


def iter_go_model_index_contracts() -> tuple[GoModelIndexContract, ...]:
    """返回只读 Go 模型索引契约目录。"""
    return GO_MODEL_INDEX_CONTRACTS


def iter_go_unique_together_contracts() -> tuple[GoUniqueTogetherContract, ...]:
    """返回只读 Go 模型唯一组合契约目录。"""
    return GO_UNIQUE_TOGETHER_CONTRACTS


def assert_model_index_contract_catalog() -> None:
    """校验模型索引契约目录自身完整。"""
    model_names = {contract.go_model for contract in GO_MODEL_INDEX_CONTRACTS}
    assert len(model_names) == len(GO_MODEL_INDEX_CONTRACTS)
    unique_model_names = {contract.go_model for contract in GO_UNIQUE_TOGETHER_CONTRACTS}
    assert len(unique_model_names) == len(GO_UNIQUE_TOGETHER_CONTRACTS)
    for contract in GO_MODEL_INDEX_CONTRACTS:
        assert contract.go_model
        assert contract.indexes
        for index_fields in contract.indexes:
            assert index_fields
            assert all(field_name for field_name in index_fields)
    for contract in GO_UNIQUE_TOGETHER_CONTRACTS:
        assert contract.go_model
        assert contract.fields
        assert all(field_name for field_name in contract.fields)
