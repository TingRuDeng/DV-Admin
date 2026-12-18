"""Django 与 Go 共享的授权委派代数规则测试。"""
from __future__ import annotations

import importlib.util
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "backend/drf_admin/utils/grant_policy.py"
GO_SOURCE = ROOT / "go-backend/internal/modules/system/grant_policy.go"
GO_TEST = ROOT / "go-backend/internal/modules/system/grant_policy_test.go"
spec = importlib.util.spec_from_file_location("grant_policy_contract", SOURCE)
policy = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = policy
spec.loader.exec_module(policy)


class GrantPolicyContractTests(unittest.TestCase):
    def test_go_grant_policy_evidence_and_tests_pass(self):
        source = GO_SOURCE.read_text(encoding="utf-8")
        for snippet in (
            "protectedRoleIdentifiers",
            "不能管理或授予操作者未拥有的权限",
            "不能授予超级管理员身份标识",
            "func (p *GrantPolicy) CheckUser",
        ):
            self.assertIn(snippet, source)
        go_test = GO_TEST.read_text(encoding="utf-8")
        self.assertIn("func TestGrantPolicyCannotInferAllFromCurrentDepartmentIDs", go_test)
        result = subprocess.run(
            [
                "go",
                "test",
                "./internal/modules/system",
                "-run",
                "^TestGrantPolicy",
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
            msg=f"Go 授权策略测试失败:\n{result.stdout}\n{result.stderr}",
        )

    def test_all_cannot_be_inferred_from_current_department_ids(self):
        role = policy.Role(1, frozenset({1}), 5, frozenset({10, 20}))
        actor = policy.Subject(1, 10, (role,))
        grant = policy.Role(2, frozenset({1}), 1, frozenset())
        boundary = policy.GrantPolicy(actor, {10: None, 20: None})
        with self.assertRaises(policy.GrantDenied):
            boundary.check_user(policy.Subject(2, 20, (grant,)))

    def test_self_domain_is_bound_to_identity(self):
        role = policy.Role(1, frozenset({1}), 2, frozenset())
        actor = policy.Subject(1, 10, (role,))
        boundary = policy.GrantPolicy(actor, {10: None})
        boundary.check_user(actor)
        with self.assertRaises(policy.GrantDenied):
            boundary.check_user(policy.Subject(2, 10, (role,)))

    def test_disabled_roles_cannot_supply_authority(self):
        role = policy.Role(1, frozenset({1}), 1, frozenset(), active=False)
        actor = policy.Subject(1, 10, (role,))
        boundary = policy.GrantPolicy(actor, {10: None})
        self.assertFalse(boundary.permissions)
        with self.assertRaises(policy.GrantDenied):
            boundary.check_user(actor)

    def test_reserved_frontend_root_identity_cannot_be_delegated(self):
        actor = policy.Subject(1, 10, (policy.Role(1, frozenset(), 1, frozenset()),))
        target = policy.Subject(2, 10, (policy.Role(2, frozenset(), 2, frozenset(), code="ROOT"),))
        with self.assertRaises(policy.GrantDenied):
            policy.GrantPolicy(actor, {10: None}).check_user(target)


if __name__ == "__main__":
    unittest.main()
