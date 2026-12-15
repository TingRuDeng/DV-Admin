from app.core import oidc_policy
from scripts.oidc_policy_golden import run_golden_vectors


def test_oidc_policy_matches_shared_golden_vectors():
    count = run_golden_vectors(oidc_policy)
    assert count > 0
