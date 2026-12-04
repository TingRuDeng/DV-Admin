from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from django.apps import apps
from django.conf import settings
from django.core.management import call_command
from django.core.management.base import BaseCommand, CommandError
from django.core.management.color import no_style
from django.db import connection, transaction

SEED_GUARD_MODELS = (
    "system.Departments",
    "system.Permissions",
    "system.Roles",
    "system.Users",
)
CONTAINER_SEED_PATH = Path("/app/init_data.json")


def default_seed_path() -> Path:
    """优先使用镜像内固定路径，开发环境回退到 backend/init_data.json。"""
    if CONTAINER_SEED_PATH.is_file():
        return CONTAINER_SEED_PATH
    return Path(settings.BASE_DIR).parent / "init_data.json"


def load_fixture_models(fixture: Path) -> tuple[str, ...]:
    """读取 fixture 声明的实际模型标签，并拒绝无法解析的内容。"""
    try:
        data = json.loads(fixture.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as error:
        raise CommandError(f"无法解析种子文件: {fixture}") from error
    if not isinstance(data, list) or not data:
        raise CommandError("种子文件必须是非空对象数组。")

    model_labels: list[str] = []
    for item in data:
        if not isinstance(item, dict):
            raise CommandError("种子文件必须是非空对象数组。")
        label = item.get("model")
        if not isinstance(label, str) or not label.strip():
            raise CommandError("种子文件包含无效模型名。")
        label = label.strip()
        try:
            model = apps.get_model(label)
        except (LookupError, ValueError) as error:
            raise CommandError(f"种子文件包含无效模型名: {label}") from error
        if model is None:
            raise CommandError(f"种子文件包含无效模型名: {label}")
        if label not in model_labels:
            model_labels.append(label)
    return tuple(model_labels)


def has_seed_data(model_labels: tuple[str, ...] = SEED_GUARD_MODELS) -> bool:
    """判断 fixture 目标模型是否已有记录，避免覆盖固定主键数据。"""
    return any(apps.get_model(label).objects.exists() for label in model_labels)


def sync_postgresql_sequences(db_connection: Any = connection) -> int:
    """按 PostgreSQL 当前最大主键重排自增序列，修复显式主键导入后的冲突。"""
    if db_connection.vendor != "postgresql":
        return 0
    statements = db_connection.ops.sequence_reset_sql(no_style(), apps.get_models())
    with db_connection.cursor() as cursor:
        for statement in statements:
            cursor.execute(statement)
    return len(statements)


class Command(BaseCommand):
    help = "导入 init_data.json 初始化数据，并在 PostgreSQL 上同步自增序列。"

    def add_arguments(self, parser):
        parser.add_argument(
            "--file",
            default=str(default_seed_path()),
            help="种子 JSON 路径，默认镜像内 /app/init_data.json 或 backend/init_data.json。",
        )
        parser.add_argument(
            "--force",
            action="store_true",
            help="数据库已有种子数据时仍然导入，可能覆盖既有记录。",
        )

    def handle(self, *args, **options):
        fixture = Path(options["file"])
        if not fixture.is_file():
            raise CommandError(f"未找到种子文件: {fixture}")
        model_labels = load_fixture_models(fixture)

        with transaction.atomic():
            if not options["force"] and has_seed_data(model_labels):
                raise CommandError("数据库已有种子数据；确认覆盖时显式传入 --force。")

            call_command("loaddata", str(fixture), verbosity=options.get("verbosity", 1))
            reset_count = sync_postgresql_sequences()
            if reset_count:
                self.stdout.write(
                    self.style.SUCCESS(f"已同步 PostgreSQL 自增序列: {reset_count} 条")
                )
            self.stdout.write(self.style.SUCCESS("种子数据导入完成。"))
