from __future__ import annotations

import re
import sys
from dataclasses import dataclass, field
from pathlib import Path

MIGRATION_PATH = "go-backend/internal/db/migrations/00001_init.sql"
SQLC_MODELS_PATH = "go-backend/internal/db/sqlcgen/models.go"
IMPORTDJANGO_BUNDLE_PATH = "go-backend/internal/importdjango/bundle.go"


@dataclass(frozen=True)
class MigrationColumn:
    name: str
    sql_type: str
    nullable: bool
    default: str | None
    max_length: int
    unique: bool
    primary_key: bool


@dataclass
class MigrationTable:
    name: str
    columns: dict[str, MigrationColumn] = field(default_factory=dict)
    indexes: set[tuple[str, ...]] = field(default_factory=set)
    unique_constraints: set[tuple[str, ...]] = field(default_factory=set)


@dataclass(frozen=True)
class ImportColumn:
    name: str
    nullable: bool
    max_length: int
    is_id: bool


@dataclass
class ImportTable:
    name: str
    columns: dict[str, ImportColumn] = field(default_factory=dict)
    is_relation: bool = False
    unique_columns: set[tuple[str, ...]] = field(default_factory=set)


def parse_migration_sql(text: str) -> dict[str, MigrationTable]:
    """解析 goose Up 段的建表与索引定义。"""
    up_text = text.split("-- +goose Down", 1)[0]
    tables: dict[str, MigrationTable] = {}
    for match in re.finditer(r"CREATE TABLE\s+(\w+)\s*\((.*?)\n\);", up_text, re.S):
        table_name, body = match.group(1), match.group(2)
        table = MigrationTable(name=table_name)
        for raw_line in body.splitlines():
            line = raw_line.strip().rstrip(",")
            if not line:
                continue
            unique_match = re.match(r"^UNIQUE\s*\(([^)]+)\)$", line, re.I)
            if unique_match:
                columns = tuple(
                    item.strip().strip('"') for item in unique_match.group(1).split(",")
                )
                table.unique_constraints.add(columns)
                continue
            column_match = re.match(r'^"?(\w+)"?\s+(.+)$', line)
            if not column_match:
                continue
            column_name, rest = column_match.group(1), column_match.group(2)
            type_match = re.match(r"^([a-z]+(?:\(\d+\))?)", rest, re.I)
            sql_type = type_match.group(1).lower() if type_match else rest.split()[0].lower()
            upper = rest.upper()
            primary_key = "PRIMARY KEY" in upper
            nullable = "NOT NULL" not in upper and not primary_key
            default_match = re.search(r"\bDEFAULT\s+(.+)$", rest, re.I)
            default = default_match.group(1).strip() if default_match else None
            if default is not None and default.upper() == "NULL":
                default = None
            length_match = re.match(r"varchar\((\d+)\)", sql_type)
            max_length = int(length_match.group(1)) if length_match else 0
            inline_unique = bool(re.search(r"\bUNIQUE\b", upper))
            table.columns[column_name] = MigrationColumn(
                name=column_name,
                sql_type=sql_type,
                nullable=nullable,
                default=default,
                max_length=max_length,
                unique=inline_unique,
                primary_key=primary_key,
            )
            if inline_unique:
                table.unique_constraints.add((column_name,))
        tables[table_name] = table
    for match in re.finditer(
        r"CREATE INDEX\s+(\w+)\s+ON\s+(\w+)\s*\(([^)]+)\);", up_text, re.I
    ):
        table_name, columns_text = match.group(2), match.group(3)
        columns = tuple(item.strip().strip('"') for item in columns_text.split(","))
        if table_name in tables:
            tables[table_name].indexes.add(columns)
    return tables


def parse_sqlc_models(text: str) -> dict[str, dict[str, str]]:
    """解析 sqlcgen/models.go 的 struct 字段类型。"""
    structs: dict[str, dict[str, str]] = {}
    for match in re.finditer(r"(?ms)^type\s+(\w+)\s+struct\s*\{(.*?)^\}", text):
        struct_name, body = match.group(1), match.group(2)
        fields: dict[str, str] = {}
        for raw_line in body.splitlines():
            line = raw_line.strip()
            if not line or line.startswith("//"):
                continue
            field_match = re.match(r"^(\w+)\s+([^\s]+)$", line)
            if field_match:
                fields[field_match.group(1)] = field_match.group(2)
        structs[struct_name] = fields
    return structs


def parse_importdjango_bundle(text: str) -> dict[str, ImportTable]:
    """解析 importdjango/bundle.go 的 TableSchema 表与列声明。"""
    aliases: dict[str, tuple[str, bool, int, bool]] = {}
    for match in re.finditer(
        r"(\w+)\s*:=\s*columnSchema\(\"([^\"]+)\",\s*kind\w+,\s*(true|false),\s*(\d+),\s*(true|false)\)",
        text,
    ):
        aliases[match.group(1)] = (
            match.group(2),
            match.group(3) == "true",
            int(match.group(4)),
            match.group(5) == "true",
        )
    marker = "schemas := []TableSchema{"
    start = text.find(marker)
    if start < 0:
        return {}
    brace_start = text.find("{", start)
    depth = 0
    end = None
    for index in range(brace_start, len(text)):
        char = text[index]
        if char == "{":
            depth += 1
        elif char == "}":
            depth -= 1
            if depth == 0:
                end = index
                break
    if end is None:
        return {}
    body = text[brace_start + 1 : end]
    entries: list[str] = []
    depth = 0
    entry_start = None
    for index, char in enumerate(body):
        if char == "{":
            if depth == 0:
                entry_start = index
            depth += 1
        elif char == "}":
            depth -= 1
            if depth == 0 and entry_start is not None:
                entries.append(body[entry_start : index + 1])
                entry_start = None
    tables: dict[str, ImportTable] = {}
    for entry in entries:
        name_match = re.search(r'Name:\s*"([^"]+)"', entry)
        if not name_match:
            continue
        name = name_match.group(1)
        table = ImportTable(name=name, is_relation="IsRelation:    true" in entry or "IsRelation: true" in entry)
        column_block_match = re.search(r"Columns:\s*\[\]ColumnSchema\{(.*?)\n\t\t\t\},", entry, re.S)
        column_block = column_block_match.group(1) if column_block_match else entry
        for line in column_block.splitlines():
            stripped = line.strip().rstrip(",")
            call_match = re.match(
                r'columnSchema\("([^"]+)",\s*kind\w+,\s*(true|false),\s*(\d+),\s*(true|false)\)',
                stripped,
            )
            if call_match:
                table.columns[call_match.group(1)] = ImportColumn(
                    name=call_match.group(1),
                    nullable=call_match.group(2) == "true",
                    max_length=int(call_match.group(3)),
                    is_id=call_match.group(4) == "true",
                )
            elif stripped in aliases:
                col_name, nullable, max_length, is_id = aliases[stripped]
                table.columns[col_name] = ImportColumn(
                    name=col_name,
                    nullable=nullable,
                    max_length=max_length,
                    is_id=is_id,
                )
        unique_marker = entry.find("UniqueColumns:")
        if unique_marker >= 0:
            open_brace = entry.find("{", unique_marker)
            unique_body, _ = extract_braced_content(entry, open_brace)
            for item in re.findall(r"\{([^}]*)\}", unique_body):
                columns = tuple(
                    part.strip().strip('"') for part in item.split(",") if part.strip()
                )
                if columns:
                    table.unique_columns.add(columns)
        tables[name] = table
    return tables


def extract_braced_content(text: str, open_index: int) -> tuple[str, int]:
    """提取从指定左花括号开始到配对右花括号之间的内容。"""
    if open_index < 0 or open_index >= len(text) or text[open_index] != "{":
        return "", open_index
    depth = 0
    for index in range(open_index, len(text)):
        if text[index] == "{":
            depth += 1
        elif text[index] == "}":
            depth -= 1
            if depth == 0:
                return text[open_index + 1 : index], index + 1
    return "", open_index


def parse_import_order(text: str) -> list[str]:
    """读取 importOrder 中声明的表顺序。"""
    match = re.search(r"var importOrder = \[\]string\{(.*?)\n\}", text, re.S)
    if not match:
        return []
    return re.findall(r'"([^"]+)"', match.group(1))


def snake_to_go_field(name: str) -> str:
    """将数据库 snake_case 字段转换为 sqlc 生成的 Go 字段名。"""
    parts = [part for part in name.split("_") if part]
    return "".join("ID" if part.lower() == "id" else part.capitalize() for part in parts)


def load_go_model_data(root: Path):
    """加载迁移、sqlc 模型与 importdjango schema 解析结果。"""
    migration = parse_migration_sql(read_text(root / MIGRATION_PATH))
    sqlc_models = parse_sqlc_models(read_text(root / SQLC_MODELS_PATH))
    bundle_text = read_text(root / IMPORTDJANGO_BUNDLE_PATH)
    import_tables = parse_importdjango_bundle(bundle_text)
    import_order = parse_import_order(bundle_text)
    return migration, sqlc_models, import_tables, import_order


def validate_go_model_tables(root: Path) -> list[str]:
    """校验 Go 迁移表、sqlc 模型与 importdjango 表声明和共享契约一致。"""
    contracts = load_contracts(root)
    migration, sqlc_models, import_tables, import_order = load_go_model_data(root)
    issues: list[str] = []
    for contract in contracts:
        if contract.go_model not in sqlc_models:
            issues.append(f"{SQLC_MODELS_PATH}: 缺少 Go 模型 {contract.go_model}")
        table = migration.get(contract.go_table)
        if table is None:
            issues.append(f"{MIGRATION_PATH}: 缺少 Go 表 {contract.go_table}")
            continue
        if contract.go_table != contract.django_table:
            issues.append(f"{contract.go_model}: Go 表名与 Django 表名不一致")
        if contract.go_table not in import_tables:
            issues.append(f"{IMPORTDJANGO_BUNDLE_PATH}: 缺少 importdjango 表 {contract.go_table}")
    migration_tables = set(migration)
    import_table_names = set(import_tables)
    if migration_tables != import_table_names:
        issues.append(
            f"{IMPORTDJANGO_BUNDLE_PATH}: 表集合与迁移不一致 "
            f"missing={sorted(migration_tables - import_table_names)} "
            f"extra={sorted(import_table_names - migration_tables)}"
        )
    if set(import_order) != migration_tables:
        issues.append(
            f"{IMPORTDJANGO_BUNDLE_PATH}: importOrder 与迁移表集合不一致 "
            f"missing={sorted(migration_tables - set(import_order))} "
            f"extra={sorted(set(import_order) - migration_tables)}"
        )
    return issues


def validate_go_alias_target_fields(root: Path) -> list[str]:
    """校验模型契约声明的字段别名目标真实存在于 Go sqlc 模型。"""
    issues: list[str] = []
    _, sqlc_models, _, _ = load_go_model_data(root)
    for contract, target_fields in load_alias_targets(root):
        actual_fields = sqlc_models.get(contract.go_model, {})
        if not actual_fields:
            issues.append(f"{SQLC_MODELS_PATH}: 缺少 Go 模型 {contract.go_model}")
            continue
        for field_name in target_fields:
            if field_name not in actual_fields:
                issues.append(
                    f"{SQLC_MODELS_PATH}: {contract.go_model} 缺少字段 {field_name}"
                )
    return issues


def validate_go_relation_through_tables(root: Path) -> list[str]:
    """校验 Go 多对多 through 表、列名与 sqlc 关系模型和共享契约一致。"""
    issues: list[str] = []
    migration, sqlc_models, import_tables, _ = load_go_model_data(root)
    for contract in load_relation_contracts(root):
        table = migration.get(contract.go_through_table)
        if table is None:
            issues.append(f"{MIGRATION_PATH}: 缺少多对多表 {contract.go_through_table}")
            continue
        if contract.go_through_table != contract.django_through_table:
            issues.append(
                f"{contract.django_model}.{contract.django_field} through 表应为 "
                f"{contract.django_through_table}，实际为 {contract.go_through_table}"
            )
        for key in (contract.go_backward_key, contract.go_forward_key):
            if key not in table.columns:
                issues.append(
                    f"{MIGRATION_PATH}: {contract.go_through_table} 缺少关联列 {key}"
                )
        expected_pair = (contract.go_backward_key, contract.go_forward_key)
        if expected_pair not in table.unique_constraints:
            issues.append(
                f"{MIGRATION_PATH}: {contract.go_through_table} 缺少唯一约束 {expected_pair}"
            )
        go_fields = sqlc_models.get(contract.go_model, {})
        if not go_fields:
            issues.append(f"{SQLC_MODELS_PATH}: 缺少关系模型 {contract.go_model}")
        else:
            for key in (contract.go_backward_key, contract.go_forward_key):
                if snake_to_go_field(key) not in go_fields:
                    issues.append(
                        f"{SQLC_MODELS_PATH}: {contract.go_model} 缺少字段 {snake_to_go_field(key)}"
                    )
        import_table = import_tables.get(contract.go_through_table)
        if import_table is None:
            issues.append(
                f"{IMPORTDJANGO_BUNDLE_PATH}: 缺少多对多表 {contract.go_through_table}"
            )
        elif not import_table.is_relation:
            issues.append(
                f"{IMPORTDJANGO_BUNDLE_PATH}: {contract.go_through_table} 必须标记为关系表"
            )
    return issues


def validate_go_field_metadata(root: Path) -> list[str]:
    """校验 Go 字段元数据契约的类型、可空与默认值与迁移/sqlc 一致。"""
    issues: list[str] = []
    migration, sqlc_models, _, _ = load_go_model_data(root)
    contracts = load_go_field_metadata_contracts(root)
    model_tables = {contract.go_model: contract.go_table for contract in load_contracts(root)}
    no_default = load_no_default(root)
    for contract in contracts:
        table_name = model_tables.get(contract.go_model)
        if table_name is None or table_name not in migration:
            issues.append(f"{MIGRATION_PATH}: 缺少字段所属表 {contract.go_model}")
            continue
        column = migration[table_name].columns.get(contract.field_name)
        if column is None:
            issues.append(
                f"{MIGRATION_PATH}: {table_name} 缺少字段 {contract.field_name}"
            )
            continue
        if column.nullable != contract.null:
            issues.append(
                f"{MIGRATION_PATH}: {table_name}.{contract.field_name} 可空应为 "
                f"{contract.null}，实际为 {column.nullable}"
            )
        if contract.default is not no_default and column.default != contract.default:
            issues.append(
                f"{MIGRATION_PATH}: {table_name}.{contract.field_name} 默认值应为 "
                f"{contract.default!r}，实际为 {column.default!r}"
            )
        go_field = snake_to_go_field(contract.field_name)
        go_type = sqlc_models.get(contract.go_model, {}).get(go_field)
        if go_type is None:
            issues.append(
                f"{SQLC_MODELS_PATH}: {contract.go_model} 缺少字段 {go_field}"
            )
        elif go_type != contract.field_type:
            issues.append(
                f"{SQLC_MODELS_PATH}: {contract.go_model}.{go_field} 类型应为 "
                f"{contract.field_type}，实际为 {go_type}"
            )
    return issues


def validate_go_field_constraints(root: Path) -> list[str]:
    """校验 Go 字段长度、唯一约束、迁移列与 sqlc 字段和共享契约一致。"""
    issues: list[str] = []
    migration, sqlc_models, import_tables, _ = load_go_model_data(root)
    model_tables = {contract.go_model: contract.go_table for contract in load_contracts(root)}
    no_default = load_no_default(root)
    for contract in load_go_field_constraint_contracts(root):
        table_name = model_tables.get(contract.go_model)
        if table_name is None or table_name not in migration:
            issues.append(f"{MIGRATION_PATH}: 缺少字段所属表 {contract.go_model}")
            continue
        column = migration[table_name].columns.get(contract.field_name)
        if column is None:
            issues.append(
                f"{MIGRATION_PATH}: {table_name} 缺少字段 {contract.field_name}"
            )
            continue
        if contract.max_length is not no_default and column.max_length != contract.max_length:
            issues.append(
                f"{MIGRATION_PATH}: {table_name}.{contract.field_name} max_length 应为 "
                f"{contract.max_length}，实际为 {column.max_length}"
            )
        if contract.unique is not no_default:
            actual_unique = column.unique or (contract.field_name,) in migration[
                table_name
            ].unique_constraints
            if actual_unique != contract.unique:
                issues.append(
                    f"{MIGRATION_PATH}: {table_name}.{contract.field_name} unique 应为 "
                    f"{contract.unique}，实际为 {actual_unique}"
                )
        go_field = snake_to_go_field(contract.field_name)
        if go_field not in sqlc_models.get(contract.go_model, {}):
            issues.append(f"{SQLC_MODELS_PATH}: {contract.go_model} 缺少字段 {go_field}")
        import_column = import_tables.get(table_name, ImportTable(table_name)).columns.get(
            contract.field_name
        )
        if import_column is None:
            issues.append(
                f"{IMPORTDJANGO_BUNDLE_PATH}: {table_name} 缺少字段 {contract.field_name}"
            )
        elif (
            contract.max_length is not no_default
            and import_column.max_length != contract.max_length
        ):
            issues.append(
                f"{IMPORTDJANGO_BUNDLE_PATH}: {table_name}.{contract.field_name} "
                f"max_length 应为 {contract.max_length}，实际为 {import_column.max_length}"
            )
    return issues


def validate_go_model_indexes(root: Path) -> list[str]:
    """校验 Go 迁移索引与共享索引契约一致。"""
    issues: list[str] = []
    migration, _, _, _ = load_go_model_data(root)
    model_tables = {contract.go_model: contract.go_table for contract in load_contracts(root)}
    for contract in load_go_index_contracts(root):
        table_name = model_tables.get(contract.go_model)
        table = migration.get(table_name or "")
        if table is None:
            issues.append(f"{MIGRATION_PATH}: 缺少索引所属表 {contract.go_model}")
            continue
        for index_fields in contract.indexes:
            if index_fields not in table.indexes:
                issues.append(
                    f"{MIGRATION_PATH}: {table_name} 缺少索引 {index_fields}"
                )
    return issues


def validate_go_unique_together(root: Path) -> list[str]:
    """校验 Go 迁移唯一组合约束与共享契约一致。"""
    issues: list[str] = []
    migration, _, _, _ = load_go_model_data(root)
    model_tables = {contract.go_model: contract.go_table for contract in load_contracts(root)}
    for contract in load_go_unique_together_contracts(root):
        table_name = model_tables.get(contract.go_model)
        table = migration.get(table_name or "")
        if table is None:
            issues.append(f"{MIGRATION_PATH}: 缺少唯一约束所属表 {contract.go_model}")
            continue
        if contract.fields not in table.unique_constraints:
            issues.append(
                f"{MIGRATION_PATH}: {table_name} 缺少唯一组合约束 {contract.fields}"
            )
    return issues


def validate_go_import_schema(root: Path) -> list[str]:
    """校验 importdjango 的列名、可空与长度声明和迁移 SQL 完全一致。"""
    issues: list[str] = []
    migration, _, import_tables, _ = load_go_model_data(root)
    for table_name, table in migration.items():
        import_table = import_tables.get(table_name)
        if import_table is None:
            issues.append(f"{IMPORTDJANGO_BUNDLE_PATH}: 缺少表 {table_name}")
            continue
        migration_columns = set(table.columns)
        import_columns = set(import_table.columns)
        if migration_columns != import_columns:
            issues.append(
                f"{IMPORTDJANGO_BUNDLE_PATH}: {table_name} 列集合不一致 "
                f"missing={sorted(migration_columns - import_columns)} "
                f"extra={sorted(import_columns - migration_columns)}"
            )
        for column_name, column in table.columns.items():
            import_column = import_table.columns.get(column_name)
            if import_column is None:
                continue
            if import_column.nullable != column.nullable:
                issues.append(
                    f"{IMPORTDJANGO_BUNDLE_PATH}: {table_name}.{column_name} nullable 应为 "
                    f"{column.nullable}，实际为 {import_column.nullable}"
                )
            if import_column.max_length != column.max_length:
                issues.append(
                    f"{IMPORTDJANGO_BUNDLE_PATH}: {table_name}.{column_name} max_length 应为 "
                    f"{column.max_length}，实际为 {import_column.max_length}"
                )
        if table.unique_constraints != import_table.unique_columns:
            issues.append(
                f"{IMPORTDJANGO_BUNDLE_PATH}: {table_name} 唯一约束不一致 "
                f"migration={sorted(table.unique_constraints)} "
                f"import={sorted(import_table.unique_columns)}"
            )
    return issues


def load_contracts(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import (
        assert_model_contract_catalog,
        iter_django_go_model_contracts,
    )

    assert_model_contract_catalog()
    return iter_django_go_model_contracts()


def load_alias_targets(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import iter_go_alias_targets

    return iter_go_alias_targets()


def load_relation_contracts(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import iter_go_relation_contracts

    return iter_go_relation_contracts()


def load_go_field_metadata_contracts(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import iter_go_field_metadata_contracts

    return iter_go_field_metadata_contracts()


def load_go_field_constraint_contracts(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import iter_go_field_constraint_contracts

    return iter_go_field_constraint_contracts()


def load_go_index_contracts(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import iter_go_model_index_contracts

    return iter_go_model_index_contracts()


def load_go_unique_together_contracts(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import iter_go_unique_together_contracts

    return iter_go_unique_together_contracts()


def load_no_default(root: Path):
    root_text = str(root)
    if root_text not in sys.path:
        sys.path.insert(0, root_text)
    from scripts.model_contracts import NO_DEFAULT

    return NO_DEFAULT


def read_text(path: Path) -> str:
    return path.read_text(encoding="utf-8")
