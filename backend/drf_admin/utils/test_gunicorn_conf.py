"""Gunicorn 并发配置解析测试。"""

import importlib
import os
import subprocess
import sys
from pathlib import Path

import pytest

from drf_admin import gunicorn_conf

BACKEND_ROOT = Path(__file__).resolve().parents[2]


def reload_config(monkeypatch, workers, threads):
    """按指定环境变量重新加载配置模块。"""
    for name, value in (
        ("GUNICORN_WORKERS", workers),
        ("GUNICORN_THREADS", threads),
    ):
        if value is None:
            monkeypatch.delenv(name, raising=False)
        else:
            monkeypatch.setenv(name, value)
    return importlib.reload(gunicorn_conf)


@pytest.mark.parametrize(
    ("raw", "expected"),
    [
        (None, 2),
        ("", 2),
        ("   ", 2),
        ("3", 3),
        (" 8 ", 8),
    ],
)
def test_resolve_positive_int_accepts_default_or_override(raw, expected):
    """未设置、空白回退默认值，合法数字按原值解析。"""
    resolved = gunicorn_conf.resolve_positive_int("GUNICORN_WORKERS", raw, 2)

    assert resolved == expected


@pytest.mark.parametrize("raw", ["0", "-1", "abc", "1.5"])
def test_resolve_positive_int_rejects_invalid_values(raw):
    """显式非整数或非正数必须抛清晰的 ValueError。"""
    with pytest.raises(ValueError, match="GUNICORN_WORKERS 必须为正整数"):
        gunicorn_conf.resolve_positive_int("GUNICORN_WORKERS", raw, 2)


def test_module_defaults_to_two_workers_and_four_threads(monkeypatch):
    """未配置环境变量时使用克制的 2×4 默认值。"""
    module = reload_config(monkeypatch, None, None)

    assert module.workers == 2
    assert module.threads == 4
    assert module.worker_class == "gthread"


def test_module_reads_environment_overrides(monkeypatch):
    """环境变量可覆盖 workers/threads。"""
    module = reload_config(monkeypatch, "3", "8")

    assert module.workers == 3
    assert module.threads == 8


def test_module_rejects_invalid_worker_environment(monkeypatch):
    """模块导入时拒绝非法 workers 配置，避免静默启动。"""
    monkeypatch.setenv("GUNICORN_WORKERS", "0")
    monkeypatch.delenv("GUNICORN_THREADS", raising=False)

    with pytest.raises(ValueError, match="GUNICORN_WORKERS 必须为正整数"):
        importlib.reload(gunicorn_conf)


def test_module_rejects_invalid_thread_environment(monkeypatch):
    """模块导入时拒绝非法 threads 配置，避免静默启动。"""
    monkeypatch.delenv("GUNICORN_WORKERS", raising=False)
    monkeypatch.setenv("GUNICORN_THREADS", "-1")

    with pytest.raises(ValueError, match="GUNICORN_THREADS 必须为正整数"):
        importlib.reload(gunicorn_conf)


def test_gunicorn_resolves_module_workers_and_threads():
    """Gunicorn 通过 python: 配置模块真实解析 workers/threads/worker_class。"""
    env = {
        **os.environ,
        "GUNICORN_WORKERS": "3",
        "GUNICORN_THREADS": "8",
        "DJANGO_SETTINGS_MODULE": "drf_admin.settings_test",
    }
    result = subprocess.run(
        [
            sys.executable,
            "-m",
            "gunicorn",
            "drf_admin.wsgi:application",
            "--config",
            "python:drf_admin.gunicorn_conf",
            "--print-config",
        ],
        cwd=BACKEND_ROOT,
        env=env,
        capture_output=True,
        text=True,
        timeout=120,
    )

    assert result.returncode == 0, result.stderr
    resolved = {}
    for line in result.stdout.splitlines():
        if "=" not in line:
            continue
        key, value = line.split("=", 1)
        resolved[key.strip()] = value.strip()
    assert resolved["workers"] == "3"
    assert resolved["threads"] == "8"
    assert resolved["worker_class"] == "gthread"
