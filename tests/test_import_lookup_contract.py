"""Django 与 Go 的导入键收集、分批与行数边界保持同一契约。"""

from __future__ import annotations

import importlib.util
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "backend/drf_admin/utils/import_lookup.py"
GO_SOURCE = ROOT / "go-backend/internal/modules/system/user_import_export.go"
spec = importlib.util.spec_from_file_location("import_lookup_contract", SOURCE)
lookup = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = lookup
spec.loader.exec_module(lookup)


class ImportLookupContractTests(unittest.TestCase):
    def test_go_import_lookup_and_boundaries_match_and_pass(self):
        source = GO_SOURCE.read_text(encoding="utf-8")
        for snippet in (
            "importQueryBatchSize   = 500",
            "maxImportDataRows      = 500",
            "parseImportWorkbook",
            "ImportUsers",
            "已存在，已跳过",
        ):
            self.assertIn(snippet, source)
        result = subprocess.run(
            [
                "go",
                "test",
                "./internal/modules/system",
                "-run",
                "^TestImportTemplateAndWorkbookParsing$",
                "-count=1",
            ],
            cwd=ROOT / "go-backend",
            capture_output=True,
            text=True,
            timeout=180,
        )
        self.assertEqual(
            result.returncode,
            0,
            msg=f"Go 导入解析测试失败:\n{result.stdout}\n{result.stderr}",
        )

    def test_batches_are_bounded_and_ordered(self):
        self.assertEqual([len(batch) for batch in lookup.query_batches(range(1001))], [500, 500, 1])
        self.assertEqual(list(lookup.query_batches(set())), [])
        self.assertEqual(list(lookup.query_batches({4, 2, 1})), [[1, 2, 4]])

    def test_django_declares_and_uses_max_import_data_rows(self):
        self.assertEqual(lookup.MAX_IMPORT_DATA_ROWS, 500)
        self.assertTrue(lookup.row_is_empty((None, "", "   ")))
        self.assertFalse(lookup.row_is_empty((None, "姓名", "")))
        source = SOURCE.read_text(encoding="utf-8")
        self.assertIn("MAX_IMPORT_DATA_ROWS = 500", source)
        service_source = (
            ROOT / "backend/drf_admin/apps/system/services/user_import_export.py"
        ).read_text(encoding="utf-8")
        for snippet in (
            "MAX_IMPORT_DATA_ROWS",
            "row_is_empty",
            "导入数据行数不能超过 500 行",
        ):
            self.assertIn(snippet, service_source)

    def test_collects_only_references_without_replacing_row_validation(self):
        keys = lookup.collect_import_keys(
            [(" user ", " 13900000000 ", "7", "3, 4,3"), (None, None, "invalid", "bad"), ("user", "", 8, None)],
            username=0, mobile=1, dept=2, role=3, default_dept=9,
        )
        self.assertEqual(keys.usernames, {"user"})
        self.assertEqual(keys.mobiles, {"13900000000"})
        self.assertEqual(keys.departments, {7, 8, 9})
        self.assertEqual(keys.roles, {3, 4})


if __name__ == "__main__":
    unittest.main()
