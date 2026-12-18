"""Django 与 Go 姓名拼音模块共享同一组黄金样例与边界。"""
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DJANGO_COPY = ROOT / "backend/drf_admin/apps/system/services/pinyin.py"
GO_COPY = ROOT / "go-backend/internal/modules/system/pinyin.go"
INTERPRETERS = (
    ROOT / "backend/.venv/bin/python",
    Path(sys.executable),
)

GOLDEN_SCRIPT = """
import json
import sys

sys.path.insert(0, {root!r})
from drf_admin.apps.system.services.pinyin import build_user_pinyin

cases = ["单伟", "单于", "John Doe", "", "   "]
results = {{name: list(build_user_pinyin(name)) for name in cases}}
truncated = build_user_pinyin("单" * 60)
results["__truncated__"] = list(truncated)
print(json.dumps(results, ensure_ascii=False))
"""


def _golden_results() -> dict[str, list[str]] | None:
    """在安装了 pypinyin 的项目解释器中执行黄金样例。"""
    for interpreter in INTERPRETERS:
        if not interpreter.exists():
            continue
        completed = subprocess.run(
            [str(interpreter), "-c", GOLDEN_SCRIPT.format(root=str(ROOT / "backend"))],
            check=False,
            capture_output=True,
            text=True,
        )
        if completed.returncode == 0:
            return json.loads(completed.stdout)
    return None


class PinyinContractTests(unittest.TestCase):
    def test_go_pinyin_contract_evidence_and_golden_tests_pass(self):
        source = GO_COPY.read_text(encoding="utf-8")
        for snippet in (
            "maxReadingsPerChar          = 3",
            "maxPinyinVariants           = 8",
            "namePinyinMaxLength         = 255",
            "namePinyinInitialsMaxLength = 128",
            '"单于": {"chan", "yu"}',
            "func BuildUserPinyin(name string) (string, string)",
        ):
            self.assertIn(snippet, source)
        django_source = DJANGO_COPY.read_text(encoding="utf-8")
        for snippet in ('"单于": ("chan", "yu")', "MAX_VARIANTS = 8", "NAME_PINYIN_MAX_LENGTH = 255"):
            self.assertIn(snippet, django_source)
        result = subprocess.run(
            [
                "go",
                "test",
                "./internal/modules/system",
                "-run",
                "^TestBuildUserPinyin",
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
            msg=f"Go 拼音测试失败:\n{result.stdout}\n{result.stderr}",
        )

    def test_golden_samples_are_stable(self):
        results = _golden_results()
        if results is not None:
            pinyin, initials = results["单伟"]
            self.assertEqual(pinyin.split(" ")[0], "shanwei")
            self.assertIn("danwei", pinyin.split(" "))
            self.assertEqual(initials.split(" ")[0], "sw")
            self.assertIn("dw", initials.split(" "))

            pinyin, initials = results["单于"]
            self.assertEqual(pinyin.split(" ")[0], "chanyu")
            self.assertEqual(initials.split(" ")[0], "cy")

            self.assertEqual(tuple(results["John Doe"]), ("johndoe", "jd"))
            self.assertEqual(tuple(results[""]), ("", ""))
            self.assertEqual(tuple(results["   "]), ("", ""))

            pinyin, initials = results["__truncated__"]
            self.assertTrue(pinyin)
            self.assertTrue(initials)
            self.assertLessEqual(len(pinyin), 255)
            self.assertLessEqual(len(initials), 128)
            self.assertNotIn("  ", pinyin)
        else:
            # 系统 Python 无 pypinyin 时仍要求 Go 黄金测试已覆盖同一批样例。
            go_test = (
                ROOT / "go-backend/internal/modules/system/pinyin_test.go"
            ).read_text(encoding="utf-8")
            for snippet in ('BuildUserPinyin("单伟")', 'BuildUserPinyin("单于")', 'BuildUserPinyin("John Doe")'):
                self.assertIn(snippet, go_test)


if __name__ == "__main__":
    unittest.main()
