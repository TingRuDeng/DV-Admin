#!/usr/bin/env python3
"""Place the bundled default avatar without ever overwriting an existing file."""

from __future__ import annotations

import argparse
import os
import shutil
import stat
import sys
import tempfile
from pathlib import Path

DEFAULT_MEDIA_ROOT = Path(os.environ.get("MEDIA_ROOT", "/data/media"))
DEFAULT_SOURCE = Path("/app/assets/default-avatar.png")


class UnsafeMediaPathError(RuntimeError):
    """媒体路径不是预期常规文件/目录时失败关闭。"""


def _lstat(path: Path) -> os.stat_result | None:
    try:
        return os.lstat(path)
    except FileNotFoundError:
        return None


def _require_directory(path: Path, label: str) -> None:
    """校验路径为非符号链接目录；缺失时创建后再校验。"""
    info = _lstat(path)
    if info is None:
        path.mkdir(parents=True)
        info = os.lstat(path)
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISDIR(info.st_mode):
        raise UnsafeMediaPathError(f"{label} 必须是常规目录: {path}")


def _require_regular_file(path: Path, label: str) -> os.stat_result:
    info = _lstat(path)
    if info is None:
        raise FileNotFoundError(f"{label}不存在: {path}")
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
        raise UnsafeMediaPathError(f"{label} 必须是常规文件: {path}")
    return info


def bootstrap_default_media(media_root: Path, source: Path) -> Path:
    """Create avatar/default.png from source only when the target is absent."""
    _require_regular_file(source, "默认头像源文件")
    _require_directory(media_root, "媒体根目录")

    avatar_dir = media_root / "avatar"
    _require_directory(avatar_dir, "头像目录")

    target = avatar_dir / "default.png"
    existing = _lstat(target)
    if existing is not None:
        if stat.S_ISLNK(existing.st_mode) or not stat.S_ISREG(existing.st_mode):
            raise UnsafeMediaPathError(f"默认头像目标必须是常规文件: {target}")
        return target

    descriptor, temporary_name = tempfile.mkstemp(
        prefix=".default-avatar-", dir=avatar_dir
    )
    temporary = Path(temporary_name)
    try:
        with os.fdopen(descriptor, "wb") as output, source.open("rb") as input_file:
            shutil.copyfileobj(input_file, output)
            output.flush()
            os.fsync(output.fileno())
        os.chmod(temporary, 0o644)
        try:
            os.link(temporary, target)
        except FileExistsError:
            existing = os.lstat(target)
            if stat.S_ISLNK(existing.st_mode) or not stat.S_ISREG(existing.st_mode):
                raise UnsafeMediaPathError(
                    f"默认头像目标必须是常规文件: {target}"
                ) from None
        return target
    finally:
        temporary.unlink(missing_ok=True)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--media-root", type=Path, default=DEFAULT_MEDIA_ROOT)
    parser.add_argument("--source", type=Path, default=DEFAULT_SOURCE)
    arguments = parser.parse_args()
    try:
        bootstrap_default_media(arguments.media_root, arguments.source)
    except Exception as error:
        print(f"默认头像初始化失败: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
