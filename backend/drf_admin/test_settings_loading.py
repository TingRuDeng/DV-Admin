import os
import subprocess
import sys
from pathlib import Path

import pytest

BACKEND_DIR = Path(__file__).resolve().parents[1]
SETTINGS_KEYS = {
    "ENVIRONMENT",
    "DEBUG",
    "SECRET_KEY",
    "ALLOWED_HOSTS",
    "DATABASE_URL",
    "REDIS_HOST",
    "REDIS_PORT",
    "REDIS_PWD",
    "DEFAULT_PWD",
    "DB_CONN_MAX_AGE",
    "ENABLE_SWAGGER",
    "EXTRA_INSTALLED_APPS",
}


def _run_settings(environment: dict[str, str]) -> subprocess.CompletedProcess[str]:
    clean_environment = {
        key: value for key, value in os.environ.items() if key not in SETTINGS_KEYS
    }
    clean_environment.update(environment)
    return subprocess.run(
        [
            sys.executable,
            "-c",
            (
                "from drf_admin.settings import DATABASES;"
                "print(DATABASES['default']['ENGINE']);"
                "print(DATABASES['default']['CONN_MAX_AGE'])"
            ),
        ],
        cwd=BACKEND_DIR,
        env=clean_environment,
        capture_output=True,
        text=True,
        timeout=60,
    )


def _production_environment(**overrides: str | None) -> dict[str, str]:
    environment = {
        "ENVIRONMENT": "pro",
        "DEBUG": "false",
        "SECRET_KEY": "isolated-production-settings-key",
        "ALLOWED_HOSTS": "example.com",
        "DATABASE_URL": "postgresql://user:password@postgres:5432/dv_admin",
        "REDIS_HOST": "redis",
        "REDIS_PORT": "6379",
        "DEFAULT_PWD": "Isolated production passphrase",
    }
    for key, value in overrides.items():
        if value is None:
            environment.pop(key, None)
        else:
            environment[key] = value
    return environment


@pytest.mark.skipif(
    (BACKEND_DIR / ".env.pro").exists(),
    reason="本地存在 backend/.env.pro 时无法证明纯环境变量加载",
)
def test_production_settings_load_without_disk_env_file():
    """生产模式只依赖进程环境变量即可完成设置加载。"""
    result = _run_settings(_production_environment())

    assert result.returncode == 0, result.stderr
    assert result.stdout.splitlines() == ["django.db.backends.postgresql", "60"]


@pytest.mark.skipif(
    (BACKEND_DIR / ".env.pro").exists(),
    reason="本地存在 backend/.env.pro 时无法证明失败关闭来自缺失环境变量",
)
@pytest.mark.parametrize(
    ("overrides", "expected"),
    [
        ({"SECRET_KEY": ""}, "SECRET_KEY"),
        ({"ALLOWED_HOSTS": ""}, "ALLOWED_HOSTS"),
        ({"DATABASE_URL": ""}, "DATABASE_URL"),
        (
            {"DATABASE_URL": "sqlite:///data/db.sqlite3"},
            "DATABASE_URL 不能指向 SQLite",
        ),
        ({"REDIS_HOST": ""}, "REDIS_HOST"),
        ({"REDIS_PORT": None}, "REDIS_PORT"),
    ],
)
def test_production_settings_reject_missing_or_sqlite_configuration(overrides, expected):
    """生产环境缺失关键项或回落 SQLite 时导入设置直接失败。"""
    result = _run_settings(_production_environment(**overrides))

    assert result.returncode != 0
    assert expected in result.stderr


def test_development_settings_keep_sqlite_zero_cost_defaults():
    """非生产环境继续使用 SQLite 且不启用连接复用。"""
    result = _run_settings(
        {
            "ENVIRONMENT": "test",
            "SECRET_KEY": "test-secret-key",
            "DEBUG": "false",
            "ALLOWED_HOSTS": "127.0.0.1,localhost",
            "DATABASE_URL": "sqlite:///./settings-loading-test.sqlite3",
            "REDIS_HOST": "",
            "REDIS_PORT": "",
            "DEFAULT_PWD": "Isolated test passphrase",
        }
    )

    assert result.returncode == 0, result.stderr
    assert result.stdout.splitlines() == ["django.db.backends.sqlite3", "0"]
