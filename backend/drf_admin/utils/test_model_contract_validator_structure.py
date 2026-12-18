from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]


def test_model_contract_test_validation_is_split_from_cli_entrypoint():
    """模型契约主入口只负责编排，测试片段校验必须独立维护。"""
    entrypoint = read_text("scripts/validate_model_contracts.py")
    assert "from model_test_validation import validate_tests" in entrypoint
    assert "GO_REQUIRED_SNIPPETS =" not in entrypoint
    assert "DJANGO_REQUIRED_SNIPPETS =" not in entrypoint
    assert (ROOT / "scripts/model_test_validation.py").exists()


def test_model_field_constraints_are_split_from_metadata_contracts():
    """字段约束契约必须独立维护，避免字段契约入口继续膨胀。"""
    field_contracts = read_text("scripts/model_field_contracts.py")
    assert "from scripts.model_field_constraint_contracts import" in field_contracts
    assert "GO_FIELD_CONSTRAINT_CONTRACTS =" not in field_contracts
    assert "DJANGO_FIELD_CONSTRAINT_CONTRACTS =" not in field_contracts
    assert (ROOT / "scripts/model_field_constraint_contracts.py").exists()


def test_go_model_validation_is_split_from_cli_entrypoint():
    """Go 模型校验必须独立维护，避免模型契约 CLI 继续膨胀。"""
    entrypoint = read_text("scripts/validate_model_contracts.py")
    assert "from model_go_validation import" in entrypoint
    assert "def validate_go_model_tables(" not in entrypoint
    assert "def validate_go_field_metadata(" not in entrypoint
    assert "def load_field_metadata_contracts(" not in entrypoint
    assert (ROOT / "scripts/model_go_validation.py").exists()


def test_go_import_mapping_validation_uses_split_config_module():
    """Go 导入映射校验必须使用独立模块，避免入口文件重新膨胀。"""
    entrypoint = read_text("scripts/validate_model_contracts.py")
    go_validation = read_text("scripts/model_go_validation.py")
    assert "IMPORTDJANGO_BUNDLE_PATH" in entrypoint
    assert "IMPORTDJANGO_BUNDLE_PATH =" in go_validation
    assert 'read_text(root / "go-backend/internal/importdjango/bundle.go")' not in entrypoint


def test_legacy_schema_validation_is_split_from_cli_entrypoint():
    """历史结构哨兵必须独立维护，避免旧迁移边界散落在入口。"""
    entrypoint = read_text("scripts/validate_model_contracts.py")
    assert "from model_legacy_schema_validation import validate_legacy_schema_markers" in entrypoint
    assert "system_dict_data" not in entrypoint
    assert "system_users_roles" not in entrypoint
    assert (ROOT / "scripts/model_legacy_schema_validation.py").exists()


def read_text(relative_path: str) -> str:
    """读取仓库内文本文件。"""
    return (ROOT / relative_path).read_text(encoding="utf-8")
