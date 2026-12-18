"""Django 130 向量测试与 Go Golden 测试共同校验 OIDC 策略。"""
from __future__ import annotations

import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FIXTURE = ROOT / "tests/fixtures/oidc_policy_golden.json"
DJANGO_GOLDEN_TEST = ROOT / "backend/drf_admin/apps/oauth/test_oidc_policy_golden.py"
GO_GOLDEN_TEST = ROOT / "go-backend/internal/modules/oauth/oidc_policy_golden_test.go"
GO_BACKEND = ROOT / "go-backend"


class OidcPolicyContractTests(unittest.TestCase):
    def test_django_golden_vector_suite_keeps_130_cases(self):
        fixture = json.loads(FIXTURE.read_text(encoding="utf-8"))
        self.assertEqual(fixture.get("version"), 1)
        self.assertEqual(len(fixture.get("cases", [])), 130)
        text = DJANGO_GOLDEN_TEST.read_text(encoding="utf-8")
        self.assertIn("run_golden_vectors(oidc_policy)", text)
        self.assertIn("test_oidc_policy_matches_shared_golden_vectors", text)

    def test_go_golden_vector_test_exists_and_passes(self):
        text = GO_GOLDEN_TEST.read_text(encoding="utf-8")
        self.assertIn("const goldenVectorCount = 130", text)
        self.assertIn("func TestOIDCPolicyGoldenVectors(t *testing.T)", text)
        self.assertIn("tests/fixtures/oidc_policy_golden.json", text)
        result = subprocess.run(
            [
                "go",
                "test",
                "./internal/modules/oauth",
                "-run",
                "^TestOIDCPolicyGoldenVectors$",
                "-count=1",
            ],
            cwd=GO_BACKEND,
            capture_output=True,
            text=True,
            timeout=180,
        )
        self.assertEqual(
            result.returncode,
            0,
            msg=f"Go OIDC golden 测试失败:\n{result.stdout}\n{result.stderr}",
        )


if __name__ == "__main__":
    unittest.main()
