"""双后端姓名拼音模块必须逐字节一致，并共享同一组黄金样例。"""
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FASTAPI_COPY = ROOT / "fastapi/app/services/system/pinyin.py"
DJANGO_COPY = ROOT / "backend/drf_admin/apps/system/services/pinyin.py"
INTERPRETERS = (
    ROOT / "backend/.venv/bin/python",
    ROOT / "fastapi/.venv/bin/python",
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
    def test_backend_pinyin_copies_match_bytes(self):
        self.assertEqual(FASTAPI_COPY.read_bytes(), DJANGO_COPY.read_bytes())

    def test_golden_samples_are_stable(self):
        results = _golden_results()
        if results is None:
            self.skipTest("未找到安装 pypinyin 的项目虚拟环境")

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


if __name__ == "__main__":
    unittest.main()
