from django.db import migrations, models

from drf_admin.apps.system.services.pinyin import build_user_pinyin

BATCH_SIZE = 500


def backfill_user_pinyin(apps, schema_editor):
    """按主键分批回填历史用户姓名拼音。"""
    users = apps.get_model("system", "Users")
    alias = schema_editor.connection.alias
    last_id = 0
    while True:
        batch = list(
            users.objects.using(alias)
            .filter(id__gt=last_id)
            .order_by("id")[:BATCH_SIZE]
        )
        if not batch:
            break
        for user in batch:
            name_pinyin, name_pinyin_initials = build_user_pinyin(user.name)
            users.objects.using(alias).filter(pk=user.pk).update(
                name_pinyin=name_pinyin,
                name_pinyin_initials=name_pinyin_initials,
            )
        last_id = batch[-1].pk


class Migration(migrations.Migration):
    dependencies = [("system", "0009_remove_dictionary_module")]

    operations = [
        migrations.AddField(
            model_name="users",
            name="name_pinyin",
            field=models.CharField(
                blank=True,
                db_default="",
                default="",
                editable=False,
                max_length=255,
                verbose_name="姓名全拼",
            ),
        ),
        migrations.AddField(
            model_name="users",
            name="name_pinyin_initials",
            field=models.CharField(
                blank=True,
                db_default="",
                default="",
                editable=False,
                max_length=128,
                verbose_name="姓名拼音首字母",
            ),
        ),
        migrations.RunPython(backfill_user_pinyin, migrations.RunPython.noop),
    ]
