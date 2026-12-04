import errno
import importlib.util
import sys
from pathlib import Path

import pytest

MODULE_PATH = Path(__file__).resolve().parents[1] / "docker/bootstrap_default_media.py"
spec = importlib.util.spec_from_file_location("backend_bootstrap_default_media", MODULE_PATH)
bootstrap_module = importlib.util.module_from_spec(spec)
assert spec and spec.loader
spec.loader.exec_module(bootstrap_module)


@pytest.fixture
def source(tmp_path):
    avatar = tmp_path / "source.png"
    avatar.write_bytes(b"default-avatar-bytes")
    return avatar


def test_bootstrap_writes_default_when_absent(tmp_path, source):
    """目标不存在时写入默认头像并保留字节内容。"""
    media_root = tmp_path / "media"

    target = bootstrap_module.bootstrap_default_media(media_root, source)

    assert target == media_root / "avatar" / "default.png"
    assert target.read_bytes() == b"default-avatar-bytes"
    assert target.stat().st_mode & 0o777 == 0o644
    assert not list(target.parent.glob(".default-avatar-*"))


def test_bootstrap_never_overwrites_existing_default(tmp_path, source):
    """目标已存在时保持原文件内容和时间戳。"""
    target = tmp_path / "media" / "avatar" / "default.png"
    target.parent.mkdir(parents=True)
    target.write_bytes(b"custom-avatar")
    before = target.stat()

    bootstrap_module.bootstrap_default_media(tmp_path / "media", source)

    assert target.read_bytes() == b"custom-avatar"
    assert target.stat().st_mtime_ns == before.st_mtime_ns


def test_bootstrap_missing_source_fails_without_partial_target(tmp_path):
    """源文件缺失时返回失败且不留下半成品。"""
    media_root = tmp_path / "media"

    with pytest.raises(FileNotFoundError, match="默认头像源文件不存在"):
        bootstrap_module.bootstrap_default_media(media_root, tmp_path / "missing.png")

    assert not (media_root / "avatar" / "default.png").exists()
    assert not list((media_root / "avatar").glob(".default-avatar-*"))


def test_cli_returns_nonzero_when_source_missing(tmp_path, monkeypatch):
    """命令行入口在失败时返回非零，便于 entrypoint 中止容器启动。"""
    monkeypatch.setattr(
        sys,
        "argv",
        [
            "bootstrap_default_media.py",
            "--media-root",
            str(tmp_path / "media"),
            "--source",
            str(tmp_path / "missing.png"),
        ],
    )

    assert bootstrap_module.main() == 1

def test_bootstrap_rejects_symlink_source(tmp_path):
    """源文件为符号链接时失败关闭。"""
    real_source = tmp_path / "real.png"
    real_source.write_bytes(b"real")
    source_link = tmp_path / "source-link.png"
    source_link.symlink_to(real_source)
    media_root = tmp_path / "media"

    with pytest.raises(bootstrap_module.UnsafeMediaPathError):
        bootstrap_module.bootstrap_default_media(media_root, source_link)

    assert not (media_root / "avatar" / "default.png").exists()


def test_bootstrap_rejects_symlink_media_root(tmp_path, source):
    """媒体根目录为符号链接时失败关闭。"""
    real_media = tmp_path / "real-media"
    real_media.mkdir()
    media_link = tmp_path / "media"
    media_link.symlink_to(real_media, target_is_directory=True)

    with pytest.raises(bootstrap_module.UnsafeMediaPathError):
        bootstrap_module.bootstrap_default_media(media_link, source)

    assert not (real_media / "avatar").exists()


def test_bootstrap_rejects_symlink_avatar_directory(tmp_path, source):
    """avatar 目录为符号链接时不跟随写入。"""
    media_root = tmp_path / "media"
    media_root.mkdir()
    real_avatar = tmp_path / "real-avatar"
    real_avatar.mkdir()
    (media_root / "avatar").symlink_to(real_avatar, target_is_directory=True)

    with pytest.raises(bootstrap_module.UnsafeMediaPathError):
        bootstrap_module.bootstrap_default_media(media_root, source)

    assert not (real_avatar / "default.png").exists()


def test_bootstrap_rejects_regular_file_at_avatar_path(tmp_path, source):
    """avatar 路径是普通文件时失败关闭。"""
    media_root = tmp_path / "media"
    media_root.mkdir()
    (media_root / "avatar").write_bytes(b"not-a-directory")

    with pytest.raises(bootstrap_module.UnsafeMediaPathError):
        bootstrap_module.bootstrap_default_media(media_root, source)


@pytest.mark.parametrize("dangling", [False, True])
def test_bootstrap_rejects_symlink_target(tmp_path, source, dangling):
    """default.png 为有效或悬空符号链接时绝不覆盖目标。"""
    media_root = tmp_path / "media"
    avatar_dir = media_root / "avatar"
    avatar_dir.mkdir(parents=True)
    target = avatar_dir / "default.png"
    outside = tmp_path / "outside.png"
    if dangling:
        target.symlink_to(outside)
    else:
        outside.write_bytes(b"outside")
        target.symlink_to(outside)

    with pytest.raises(bootstrap_module.UnsafeMediaPathError):
        bootstrap_module.bootstrap_default_media(media_root, source)

    assert target.is_symlink()
    assert not outside.exists() or outside.read_bytes() == b"outside"


def test_bootstrap_rejects_directory_target(tmp_path, source):
    """default.png 为目录时失败关闭。"""
    target = tmp_path / "media" / "avatar" / "default.png"
    target.mkdir(parents=True)

    with pytest.raises(bootstrap_module.UnsafeMediaPathError):
        bootstrap_module.bootstrap_default_media(tmp_path / "media", source)

    assert target.is_dir()


@pytest.mark.parametrize("link_error", [errno.EXDEV, errno.EPERM])
def test_bootstrap_hardlink_failure_fails_closed_without_residue(
    tmp_path, source, monkeypatch, link_error
):
    """文件系统不支持硬链接时直接失败，不回退写入半成品。"""
    media_root = tmp_path / "media"

    def failing_link(_source, _target):
        raise OSError(link_error, "hard link unsupported")

    monkeypatch.setattr(bootstrap_module.os, "link", failing_link)

    with pytest.raises(OSError):
        bootstrap_module.bootstrap_default_media(media_root, source)

    avatar_dir = media_root / "avatar"
    assert not (avatar_dir / "default.png").exists()
    assert not list(avatar_dir.glob(".default-avatar-*"))

