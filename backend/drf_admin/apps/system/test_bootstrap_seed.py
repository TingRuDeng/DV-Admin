import json
from io import StringIO
from unittest.mock import patch

import pytest
from django.core.management import call_command
from django.core.management.base import CommandError

from drf_admin.apps.system.management.commands.bootstrap_seed import (
    default_seed_path,
    has_seed_data,
    load_fixture_models,
    sync_postgresql_sequences,
)
from drf_admin.apps.system.models import Departments, Roles


class FakeCursor:
    def __init__(self):
        self.statements = []

    def __enter__(self):
        return self

    def __exit__(self, *_args):
        return False

    def execute(self, statement):
        self.statements.append(statement)


class FakeOperations:
    def sequence_reset_sql(self, _style, _models):
        return ["ALTER SEQUENCE one RESTART WITH 1", "ALTER SEQUENCE two RESTART WITH 1"]


class FakeConnection:
    vendor = "postgresql"
    ops = FakeOperations()

    def __init__(self):
        self.cursor_instance = FakeCursor()

    def cursor(self):
        return self.cursor_instance


def _department_fixture(tmp_path):
    fixture = tmp_path / "seed.json"
    fixture.write_text(
        json.dumps(
            [
                {
                    "model": "system.departments",
                    "pk": 101,
                    "fields": {
                        "create_time": "2025-01-01T00:00:00.000Z",
                        "update_time": "2025-01-01T00:00:00.000Z",
                        "name": "测试部门",
                        "parent": None,
                        "status": 1,
                        "sort": 1,
                    },
                }
            ],
            ensure_ascii=False,
        ),
        encoding="utf-8",
    )
    return fixture


@pytest.mark.django_db
def test_seed_guard_uses_users_and_permissions():
    """种子判定只关注会被初始化数据覆盖的用户与权限记录。"""
    assert not has_seed_data()


@pytest.mark.django_db
def test_bootstrap_seed_imports_fixture_on_sqlite(tmp_path):
    """SQLite 上按路径导入种子数据，不触发序列同步。"""
    fixture = _department_fixture(tmp_path)
    output = StringIO()

    call_command("bootstrap_seed", file=str(fixture), stdout=output)

    assert Departments.objects.filter(pk=101).exists()
    assert "种子数据导入完成" in output.getvalue()


@pytest.mark.django_db
def test_bootstrap_seed_refuses_non_empty_database_without_force(tmp_path):
    """fixture 目标模型已有记录时必须显式 --force 才继续。"""
    Departments.objects.create(name="已有部门", status=1, sort=1)
    fixture = _department_fixture(tmp_path)

    with pytest.raises(CommandError, match="--force"):
        call_command("bootstrap_seed", file=str(fixture), stdout=StringIO())


@pytest.mark.django_db
def test_bootstrap_seed_force_imports_and_syncs_postgresql_sequences(tmp_path):
    """--force 允许重复导入，PostgreSQL 分支执行序列同步。"""
    fixture = _department_fixture(tmp_path)

    with patch(
        "drf_admin.apps.system.management.commands.bootstrap_seed.sync_postgresql_sequences",
        return_value=2,
    ) as sync:
        call_command(
            "bootstrap_seed",
            file=str(fixture),
            force=True,
            stdout=StringIO(),
        )

    sync.assert_called_once()


def test_sync_postgresql_sequences_executes_reset_statements():
    """PostgreSQL 序列同步使用 sequence_reset_sql 生成的语句。"""
    connection = FakeConnection()

    assert sync_postgresql_sequences(connection) == 2
    assert connection.cursor_instance.statements == [
        "ALTER SEQUENCE one RESTART WITH 1",
        "ALTER SEQUENCE two RESTART WITH 1",
    ]


def test_sync_postgresql_sequences_is_noop_for_sqlite():
    """SQLite 不执行 PostgreSQL 序列语句。"""

    class SqliteConnection:
        vendor = "sqlite"

    assert sync_postgresql_sequences(SqliteConnection()) == 0


def test_default_seed_path_prefers_image_location(tmp_path, monkeypatch):
    """镜像内优先使用 /app/init_data.json，而不是 site-packages 相邻路径。"""
    import drf_admin.apps.system.management.commands.bootstrap_seed as command_module

    container_seed = tmp_path / "init_data.json"
    container_seed.write_text("[]", encoding="utf-8")
    monkeypatch.setattr(command_module, "CONTAINER_SEED_PATH", container_seed)

    assert default_seed_path() == container_seed


def test_default_seed_path_falls_back_to_backend_directory(tmp_path, monkeypatch):
    """容器路径不存在时回退到开发目录的 init_data.json。"""
    import drf_admin.apps.system.management.commands.bootstrap_seed as command_module

    backend_dir = tmp_path / "backend"
    package_dir = backend_dir / "drf_admin"
    package_dir.mkdir(parents=True)
    seed = backend_dir / "init_data.json"
    seed.write_text("[]", encoding="utf-8")
    monkeypatch.setattr(command_module, "CONTAINER_SEED_PATH", tmp_path / "missing.json")
    monkeypatch.setattr(command_module.settings, "BASE_DIR", package_dir)

    assert default_seed_path() == seed


def _department_role_fixture(tmp_path):
    fixture = tmp_path / "seed-department-role.json"
    fixture.write_text(
        json.dumps(
            [
                {
                    "model": "system.departments",
                    "pk": 101,
                    "fields": {
                        "create_time": "2025-01-01T00:00:00.000Z",
                        "update_time": "2025-01-01T00:00:00.000Z",
                        "name": "种子部门",
                        "parent": None,
                        "status": 1,
                        "sort": 1,
                    },
                },
                {
                    "model": "system.roles",
                    "pk": 201,
                    "fields": {
                        "create_time": "2025-01-01T00:00:00.000Z",
                        "update_time": "2025-01-01T00:00:00.000Z",
                        "name": "种子角色",
                        "code": "SEED",
                        "status": 1,
                        "sort": 1,
                        "is_default": 0,
                        "desc": "",
                        "permissions": [],
                    },
                },
            ],
            ensure_ascii=False,
        ),
        encoding="utf-8",
    )
    return fixture


@pytest.mark.django_db
def test_load_fixture_models_extracts_unique_model_labels(tmp_path):
    """从 fixture 提取实际模型标签并去重。"""
    fixture = _department_role_fixture(tmp_path)

    assert load_fixture_models(fixture) == ("system.departments", "system.roles")


@pytest.mark.django_db
def test_load_fixture_models_rejects_invalid_json(tmp_path):
    """无法解析的 fixture 必须抛出明确 CommandError。"""
    fixture = tmp_path / "broken.json"
    fixture.write_text("{not-json", encoding="utf-8")

    with pytest.raises(CommandError, match="无法解析种子文件"):
        load_fixture_models(fixture)


@pytest.mark.django_db
def test_load_fixture_models_rejects_unknown_model(tmp_path):
    """fixture 声明不存在的模型时必须拒绝。"""
    fixture = tmp_path / "unknown.json"
    fixture.write_text(
        json.dumps([{"model": "system.not_a_model", "pk": 1, "fields": {}}]),
        encoding="utf-8",
    )

    with pytest.raises(CommandError, match="无效模型名"):
        load_fixture_models(fixture)


@pytest.mark.django_db
def test_has_seed_data_checks_actual_fixture_models():
    """守卫只检查 fixture 实际声明的模型。"""
    Departments.objects.create(name="已有部门", status=1, sort=1)

    assert has_seed_data(("system.departments",))
    assert not has_seed_data(("system.roles",))


@pytest.mark.django_db
def test_bootstrap_seed_refuses_existing_department_without_force(tmp_path):
    """仅已有 Departments 时，含部门/角色的 fixture 不得覆盖原记录。"""
    existing = Departments.objects.create(name="原部门", status=1, sort=9)
    fixture = _department_role_fixture(tmp_path)

    with pytest.raises(CommandError, match="--force"):
        call_command("bootstrap_seed", file=str(fixture), stdout=StringIO())

    existing.refresh_from_db()
    assert existing.name == "原部门"
    assert not Departments.objects.filter(pk=101).exists()
    assert not Roles.objects.filter(pk=201).exists()


@pytest.mark.django_db
def test_bootstrap_seed_refuses_existing_role_without_force(tmp_path):
    """仅已有 Roles 时同样拒绝覆盖固定主键记录。"""
    existing = Roles.objects.create(name="原角色", code="OLD", status=1, sort=1)
    fixture = _department_role_fixture(tmp_path)

    with pytest.raises(CommandError, match="--force"):
        call_command("bootstrap_seed", file=str(fixture), stdout=StringIO())

    assert Roles.objects.filter(pk=existing.pk).exists()
    assert not Departments.objects.filter(pk=101).exists()
    assert not Roles.objects.filter(pk=201).exists()


@pytest.mark.django_db
def test_bootstrap_seed_sequence_failure_rolls_back_loaddata(tmp_path):
    """序列同步异常时 fixture 导入必须整体回滚。"""
    fixture = _department_role_fixture(tmp_path)

    with patch(
        "drf_admin.apps.system.management.commands.bootstrap_seed.sync_postgresql_sequences",
        side_effect=RuntimeError("sequence reset failed"),
    ):
        with pytest.raises(RuntimeError, match="sequence reset failed"):
            call_command(
                "bootstrap_seed",
                file=str(fixture),
                force=True,
                stdout=StringIO(),
            )

    assert not Departments.objects.filter(pk=101).exists()
    assert not Roles.objects.filter(pk=201).exists()
