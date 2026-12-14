# -*- coding: utf-8 -*-
"""Django Gunicorn 生产并发配置。

固定克制的 2×4 默认值，仅允许通过显式环境变量调整；不按宿主机核数自动放大。
"""

import os

DEFAULT_WORKERS = 2
DEFAULT_THREADS = 4


def resolve_positive_int(name: str, raw: str | None, default: int) -> int:
    """解析正整数环境变量；未设置或空白回退默认值，非法值拒绝启动。"""
    if raw is None or not raw.strip():
        return default
    try:
        value = int(raw.strip())
    except ValueError as exc:
        raise ValueError(f"{name} 必须为正整数") from exc
    if value <= 0:
        raise ValueError(f"{name} 必须为正整数")
    return value


workers = resolve_positive_int(
    "GUNICORN_WORKERS",
    os.getenv("GUNICORN_WORKERS"),
    DEFAULT_WORKERS,
)
threads = resolve_positive_int(
    "GUNICORN_THREADS",
    os.getenv("GUNICORN_THREADS"),
    DEFAULT_THREADS,
)

# 每个 worker 内使用线程执行请求，显式声明而不依赖 Gunicorn 因 threads > 1 隐式切换
worker_class = "gthread"
