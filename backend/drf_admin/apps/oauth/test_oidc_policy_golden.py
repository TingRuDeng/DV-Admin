from scripts.oidc_policy_golden import run_golden_vectors

from drf_admin.apps.oauth import oidc_policy


def test_oidc_policy_matches_shared_golden_vectors():
    count = run_golden_vectors(oidc_policy)
    assert count > 0
