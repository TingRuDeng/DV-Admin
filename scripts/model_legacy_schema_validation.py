from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class LegacySchemaMarker:
    """历史多对多表结构哨兵，防止旧表名回流到 Go 迁移与导入约束。"""

    relative_path: str
    snippet: str
    reason: str


LEGACY_SCHEMA_MARKERS: tuple[LegacySchemaMarker, ...] = (
    LegacySchemaMarker(
        "go-backend/internal/db/migrations/00001_init.sql",
        "system_roles_permissions",
        "角色权限关联表已统一为 Django 表名 system_roles_to_system_permissions",
    ),
    LegacySchemaMarker(
        "go-backend/internal/db/migrations/00001_init.sql",
        "system_users_roles",
        "用户角色关联表已统一为 Django 表名 system_users_to_system_roles",
    ),
    LegacySchemaMarker(
        "go-backend/internal/db/sqlcgen/models.go",
        "RoleID",
        "角色权限关联字段已统一为 roles_id",
    ),
    LegacySchemaMarker(
        "go-backend/internal/db/sqlcgen/models.go",
        "PermissionID",
        "角色权限关联字段已统一为 permissions_id",
    ),
    LegacySchemaMarker(
        "go-backend/internal/importdjango/bundle.go",
        "system_roles_permissions",
        "导入约束表集合不得回流旧关联表名",
    ),
)


def validate_legacy_schema_markers(root: Path) -> list[str]:
    """校验 Go 迁移、sqlc 模型与导入约束没有重新引入历史旧结构。"""
    issues: list[str] = []
    for marker in LEGACY_SCHEMA_MARKERS:
        path = root / marker.relative_path
        if not path.exists():
            issues.append(f"{marker.relative_path}: 缺少历史结构哨兵目标文件")
            continue
        if marker.snippet in path.read_text(encoding="utf-8"):
            issues.append(f"{marker.relative_path}: 发现历史旧结构 {marker.snippet!r}，{marker.reason}")
    return issues
