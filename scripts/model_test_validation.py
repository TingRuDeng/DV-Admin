from __future__ import annotations

from pathlib import Path


GO_TEST_PATH = "go-backend/internal/importdjango/bundle_test.go"
DJANGO_TEST_PATH = "backend/drf_admin/utils/test_model_contracts.py"

GO_REQUIRED_SNIPPETS = (
    "TestChecksumRowsDeterministicSortedByKey",
    "TestParseAndNormalizeRowValidation",
    "TestLoadBundlePreflightManifestAndFileChecks",
    "LoadBundle",
    "TestReportString",
)

DJANGO_REQUIRED_SNIPPETS = (
    "iter_django_model_table_contracts",
    "iter_django_field_metadata_contracts",
    "iter_django_field_constraint_contracts",
    "iter_django_relation_through_contracts",
    "test_django_model_tables_match_shared_contracts",
    "test_django_field_metadata_matches_shared_contracts",
    "test_django_field_constraints_match_shared_contracts",
    "test_django_relation_through_tables_match_shared_contracts",
)


def validate_tests(root: Path) -> list[str]:
    """校验 Django/Go 模型契约测试引用共享契约目录。"""
    issues = validate_required_snippets(root, GO_TEST_PATH, GO_REQUIRED_SNIPPETS)
    issues.extend(validate_required_snippets(root, DJANGO_TEST_PATH, DJANGO_REQUIRED_SNIPPETS))
    return issues


def validate_required_snippets(root: Path, relative_path: str, snippets: tuple[str, ...]) -> list[str]:
    """校验指定测试文件包含所有必须的契约测试片段。"""
    text = read_text(root / relative_path)
    return [
        f"{relative_path}: 缺少模型契约测试片段 {snippet}"
        for snippet in snippets
        if snippet not in text
    ]


def read_text(path: Path) -> str:
    """按仓库约定读取 UTF-8 文本。"""
    return path.read_text(encoding="utf-8")
