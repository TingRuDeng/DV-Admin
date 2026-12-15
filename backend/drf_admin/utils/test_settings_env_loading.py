"""settings.py 必须在加载 .env 文件之后再读取依赖它的配置。"""

import os
import shutil
import subprocess
import sys
from pathlib import Path

BACKEND_DIR = Path(__file__).resolve().parents[2]
PRINT_PROXY_IPS = (
    "import runpy, sys; "
    "namespace = runpy.run_path(sys.argv[1]); "
    "print(namespace['TRUSTED_PROXY_IPS'])"
)


def _settings_value_with_env_file(
    tmp_path: Path, extra_line: str, **env_overrides: str
) -> str:
    settings_dir = tmp_path / "drf_admin"
    settings_dir.mkdir(parents=True)
    tmp_settings = settings_dir / "settings.py"
    shutil.copyfile(BACKEND_DIR / "drf_admin" / "settings.py", tmp_settings)

    env_file = tmp_path / ".env.proxycheck"
    env_file.write_text(
        (BACKEND_DIR / ".env.test").read_text(encoding="utf-8") + f"\n{extra_line}\n",
        encoding="utf-8",
    )
    log_dir = tmp_path / "logs"
    log_dir.mkdir(parents=True, exist_ok=True)

    env = {k: v for k, v in os.environ.items() if k != "TRUSTED_PROXY_IPS"}
    env.update(
        {
            "ENVIRONMENT": "proxycheck",
            "LOGS_DIR": str(log_dir),
            **env_overrides,
        }
    )
    result = subprocess.run(
        [sys.executable, "-c", PRINT_PROXY_IPS, str(tmp_settings)],
        cwd=BACKEND_DIR,
        env=env,
        capture_output=True,
        text=True,
        timeout=60,
        check=True,
    )
    return result.stdout.strip().splitlines()[-1]


def test_trusted_proxy_ips_is_read_from_env_file(tmp_path):
    assert (
        _settings_value_with_env_file(tmp_path, "TRUSTED_PROXY_IPS=10.0.0.0/8")
        == "10.0.0.0/8"
    )


def test_process_environment_still_overrides_env_file(tmp_path):
    value = _settings_value_with_env_file(
        tmp_path,
        "TRUSTED_PROXY_IPS=10.0.0.0/8",
        TRUSTED_PROXY_IPS="192.168.1.1",
    )
    assert value == "192.168.1.1"


def test_production_settings_rejects_locmem_access_revocation():
    strong_secret = (
        "django-production-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
    )
    base_env = {
        key: value
        for key, value in os.environ.items()
        if key not in {"ENVIRONMENT", "DJANGO_SETTINGS_MODULE"}
    }
    production_env = {
        **base_env,
        "ENVIRONMENT": "pro",
        "DEBUG": "False",
        "SECRET_KEY": strong_secret,
        "ALLOWED_HOSTS": "example.com",
        "DATABASE_URL": "postgresql://user:pass@db:5432/app",
        "REDIS_HOST": "redis",
        "REDIS_PORT": "6379",
        "DEFAULT_PWD": "Django production default passphrase 2026",
    }

    ok = subprocess.run(
        [sys.executable, "-c", "import drf_admin.settings"],
        cwd=BACKEND_DIR,
        env={**production_env, "ACCESS_REVOCATION_USE_LOCMEM": "false"},
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert ok.returncode == 0, ok.stderr

    rejected = subprocess.run(
        [sys.executable, "-c", "import drf_admin.settings"],
        cwd=BACKEND_DIR,
        env={**production_env, "ACCESS_REVOCATION_USE_LOCMEM": "true"},
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert rejected.returncode != 0
    assert "ACCESS_REVOCATION_USE_LOCMEM" in rejected.stderr
