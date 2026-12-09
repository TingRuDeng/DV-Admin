"""员工姓名拼音派生、持久化与迁移回填。"""
import importlib
import json
import tempfile
from pathlib import Path
from types import SimpleNamespace

from django.apps import apps as django_apps
from django.core.cache import cache
from django.core.management import call_command
from django.test import TestCase
from rest_framework import status
from rest_framework.test import APIClient

from drf_admin.apps.system.models import Users
from drf_admin.apps.system.services.pinyin import MAX_VARIANTS, build_user_pinyin
from drf_admin.apps.system.test_helpers import create_admin_user

INIT_DATA_PATH = Path(__file__).resolve().parents[3] / "init_data.json"


class BuildUserPinyinTests(TestCase):
    def test_empty_and_whitespace_names_return_empty_pair(self):
        for value in (None, "", "   ", "\u3000\t"):
            with self.subTest(value=value):
                self.assertEqual(build_user_pinyin(value), ("", ""))

    def test_full_pinyin_and_initials_are_lowercase_without_tones(self):
        pinyin, initials = build_user_pinyin("张伟")
        self.assertEqual(pinyin.split(" ")[0], "zhangwei")
        self.assertEqual(initials.split(" ")[0], "zw")
        self.assertIn("zhangwei", pinyin.split(" "))
        self.assertIn("zw", initials.split(" "))

    def test_polyphonic_surnames_keep_priority_readings_and_variants(self):
        cases = (
            ("单伟", "shanwei", "danwei", "sw", "dw"),
            ("曾明", "zengming", "cengming", "zm", "cm"),
            ("解敏", "xiemin", "jiemin", "xm", "jm"),
        )
        for name, expected, alternate, expected_initials, alternate_initials in cases:
            with self.subTest(name=name):
                pinyin, initials = build_user_pinyin(name)
                self.assertEqual(pinyin.split(" ")[0], expected)
                self.assertIn(alternate, pinyin.split(" "))
                self.assertIn(expected_initials, initials.split(" "))
                self.assertIn(alternate_initials, initials.split(" "))

    def test_compound_surnames_apply_to_first_two_characters_only(self):
        pinyin, initials = build_user_pinyin("单于")
        self.assertEqual(pinyin.split(" ")[0], "chanyu")
        self.assertEqual(initials.split(" ")[0], "cy")
        pinyin, _ = build_user_pinyin("尉迟")
        self.assertEqual(pinyin.split(" ")[0], "yuchi")

    def test_english_and_mixed_names_are_preserved_and_tokenised(self):
        self.assertEqual(build_user_pinyin("John"), ("john", "j"))
        self.assertEqual(build_user_pinyin("John Doe"), ("johndoe", "jd"))
        self.assertEqual(build_user_pinyin("A1"), ("a1", "a"))
        self.assertEqual(build_user_pinyin("张John"), ("zhangjohn", "zj"))
        self.assertEqual(build_user_pinyin("张 三"), ("zhangsan", "zs"))

    def test_variants_are_capped_per_character_and_in_total(self):
        pinyin, initials = build_user_pinyin("单重秘盖折种")
        self.assertLessEqual(len(pinyin.split(" ")), MAX_VARIANTS)
        self.assertLessEqual(len(initials.split(" ")), MAX_VARIANTS)
        self.assertEqual(len(set(pinyin.split(" "))), len(pinyin.split(" ")))

    def test_oversized_variants_are_truncated_on_word_boundaries(self):
        pinyin, initials = build_user_pinyin("单" * 60)
        self.assertLessEqual(len(pinyin), 255)
        self.assertLessEqual(len(initials), 128)
        self.assertNotIn("  ", pinyin)
        self.assertTrue(pinyin)


class UserPinyinPersistenceTests(TestCase):
    def test_create_and_update_compute_pinyin_columns(self):
        user = Users.objects.create_user(username="pinyin-create", password="x", name="单伟")
        self.assertEqual(user.name_pinyin.split(" ")[0], "shanwei")
        self.assertIn("danwei", user.name_pinyin.split(" "))
        self.assertIn("sw", user.name_pinyin_initials.split(" "))

        user.name = "曾明"
        user.save(update_fields=["name"])
        user.refresh_from_db()
        self.assertEqual(user.name_pinyin.split(" ")[0], "zengming")
        self.assertIn("cengming", user.name_pinyin.split(" "))
        self.assertIn("cm", user.name_pinyin_initials.split(" "))

    def test_update_fields_without_name_keeps_existing_pinyin(self):
        user = Users.objects.create_user(username="pinyin-keep", password="x", name="解敏")
        original = (user.name_pinyin, user.name_pinyin_initials)
        user.mobile = "13800000001"
        user.save(update_fields=["mobile"])
        user.refresh_from_db()
        self.assertEqual((user.name_pinyin, user.name_pinyin_initials), original)

    def test_empty_name_clears_pinyin_columns(self):
        user = Users.objects.create_user(username="pinyin-clear", password="x", name="张伟")
        user.name = ""
        user.save(update_fields=["name"])
        user.refresh_from_db()
        self.assertEqual((user.name_pinyin, user.name_pinyin_initials), ("", ""))


class UserPinyinBackfillMigrationTests(TestCase):
    def test_backfill_is_idempotent(self):
        migration = importlib.import_module(
            "drf_admin.apps.system.migrations.0010_users_name_pinyin"
        )
        schema_editor = SimpleNamespace(connection=SimpleNamespace(alias="default"))
        user = Users.objects.create_user(username="pinyin-backfill", password="x", name="")
        Users.objects.filter(pk=user.pk).update(name="单伟", name_pinyin="", name_pinyin_initials="")

        migration.backfill_user_pinyin(django_apps, schema_editor)
        user.refresh_from_db()
        first = (user.name_pinyin, user.name_pinyin_initials)
        self.assertIn("shanwei", first[0].split(" "))

        migration.backfill_user_pinyin(django_apps, schema_editor)
        user.refresh_from_db()
        self.assertEqual((user.name_pinyin, user.name_pinyin_initials), first)


class InitDataPinyinTests(TestCase):
    def test_seed_users_pinyin_match_derived_values(self):
        users = [
            item
            for item in json.loads(INIT_DATA_PATH.read_text(encoding="utf-8"))
            if item["model"] == "system.users"
        ]
        self.assertTrue(users)
        for item in users:
            with self.subTest(username=item["fields"]["username"]):
                expected = build_user_pinyin(item["fields"]["name"])
                self.assertEqual(
                    (item["fields"]["name_pinyin"], item["fields"]["name_pinyin_initials"]),
                    expected,
                )


class UserPinyinLoaddataTests(TestCase):
    def test_loaddata_backfills_missing_pinyin_columns(self):
        fixture = [
            {
                "model": "system.users",
                "pk": 9901,
                "fields": {
                    "password": "legacy-password-hash",
                    "last_login": None,
                    "is_superuser": False,
                    "username": "legacy_fixture_user",
                    "first_name": "",
                    "last_name": "",
                    "email": "",
                    "is_staff": False,
                    "date_joined": "2026-07-25T12:00:00Z",
                    "name": "张三",
                    "mobile": None,
                    "image": "avatar/default.png",
                    "dept": None,
                    "gender": 0,
                    "is_active": 1,
                    "groups": [],
                    "user_permissions": [],
                    "roles": [],
                },
            }
        ]
        with tempfile.TemporaryDirectory() as temp_dir:
            fixture_path = Path(temp_dir) / "legacy_users.json"
            fixture_path.write_text(json.dumps(fixture, ensure_ascii=False), encoding="utf-8")
            call_command("loaddata", str(fixture_path), verbosity=0)

        user = Users.objects.get(username="legacy_fixture_user")
        self.assertEqual(user.name_pinyin, build_user_pinyin("张三")[0])
        self.assertEqual(user.name_pinyin_initials, build_user_pinyin("张三")[1])

        cache.clear()
        client = APIClient()
        client.force_authenticate(user=create_admin_user())
        response = client.get("/api/v1/system/users/", {"search": "zhangsan"})
        self.assertEqual(response.status_code, status.HTTP_200_OK)
        data = response.data["data"]
        self.assertEqual(data["total"], 1)
        self.assertEqual([item["id"] for item in data["list"]], [user.id])
