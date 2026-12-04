"""
OAuth schema tests.
"""

import pytest
from pydantic import ValidationError

from app.schemas.oauth import UserInfo, UserProfile


class TestUserSchemas:
    """Test oauth user schemas."""

    def test_user_info_accepts_role_code_list(self):
        user_info = UserInfo(
            id=1,
            username="admin",
            created_at="2024-01-01T00:00:00Z",
            updated_at="2024-01-01T00:00:00Z",
            roles=["admin", "ROOT"],
        )

        assert user_info.roles == ["admin", "ROOT"]

    def test_user_info_rejects_bare_role_string(self):
        with pytest.raises(ValidationError):
            UserInfo(
                id=1,
                username="admin",
                created_at="2024-01-01T00:00:00Z",
                updated_at="2024-01-01T00:00:00Z",
                roles='["admin"]',
            )

    def test_user_profile_accepts_roles_list(self):
        user_profile = UserProfile(
            id=1,
            username="admin",
            created_at="2024-01-01T00:00:00Z",
            updated_at="2024-01-01T00:00:00Z",
            roles=[{"id": 1, "name": "管理员", "code": "admin"}],
        )

        assert user_profile.roles == [{"id": 1, "name": "管理员", "code": "admin"}]
