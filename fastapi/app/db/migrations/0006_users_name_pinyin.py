from tortoise import fields, migrations
from tortoise.migrations import operations as ops

from app.services.system.pinyin import build_user_pinyin

BATCH_SIZE = 500


async def async_backfill(apps, schema_editor):
    """按主键分批回填历史用户姓名拼音。"""
    users = apps.get_model("models", "Users")
    client = schema_editor.client
    last_id = 0
    while True:
        batch = await (
            users.filter(id__gt=last_id)
            .using_db(client)
            .order_by("id")
            .limit(BATCH_SIZE)
        )
        if not batch:
            break
        for user in batch:
            name_pinyin, name_pinyin_initials = build_user_pinyin(user.name)
            await users.filter(pk=user.pk).using_db(client).update(
                name_pinyin=name_pinyin,
                name_pinyin_initials=name_pinyin_initials,
            )
        last_id = batch[-1].pk


class Migration(migrations.Migration):
    dependencies = [("models", "0005_remove_dictionary_module")]

    initial = False

    operations = [
        ops.AddField(
            model_name="Users",
            name="name_pinyin",
            field=fields.CharField(
                default="",
                db_default="",
                description="姓名全拼",
                max_length=255,
            ),
        ),
        ops.AddField(
            model_name="Users",
            name="name_pinyin_initials",
            field=fields.CharField(
                default="",
                db_default="",
                description="姓名拼音首字母",
                max_length=128,
            ),
        ),
        ops.RunPython(async_backfill, reverse_code=ops.RunPython.noop),
    ]
