from __future__ import annotations

from scripts.api_endpoint_contract_types import ContractEvidence, EndpointContract


INFORMATION_ENDPOINT_CONTRACTS: tuple[EndpointContract, ...] = (
    EndpointContract(
        key="information_password_policy",
        method="GET",
        path="/api/v1/information/password-policy",
        auth_required=True,
        response_fields=("minLength", "maxLength"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/information/handler.go", ("/api/v1/information/password-policy", "information_password_policy")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/information/password-policy:", 'x-contract-key: "information_password_policy"')),
            ContractEvidence(
                "backend/drf_admin/apps/information/urls.py",
                ("password-policy", "PasswordPolicyAPIView"),
            ),
            ContractEvidence(
                "frontend/src/api/information-api.ts",
                ("getPasswordPolicy", "/password-policy", "minLength", "maxLength"),
            ),
        ),
    ),
    EndpointContract(
        key="information_profile",
        method="GET",
        path="/api/v1/information/profile/",
        auth_required=True,
        response_fields=("id", "username", "name", "avatar", "gender"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/information/handler.go", ("/api/v1/information/profile/", "information_profile")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/information/profile/:", 'x-contract-key: "information_profile"')),
            ContractEvidence(
                "backend/drf_admin/apps/information/urls.py",
                ("profile/", "CentreAPIView"),
            ),
            ContractEvidence(
                "frontend/src/api/information-api.ts",
                ("getProfile", "/profile/"),
            ),
        ),
    ),
    EndpointContract(
        key="information_profile_update",
        method="PUT",
        path="/api/v1/information/profile/",
        auth_required=True,
        request_fields=("name", "email", "mobile", "gender"),
        response_fields=("id", "username", "name"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/information/handler.go", ("/api/v1/information/profile/", "information_profile_update")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/information/profile/:", 'x-contract-key: "information_profile_update"')),
            ContractEvidence(
                "backend/drf_admin/apps/information/views/centre.py",
                ("class CentreAPIView", "def put"),
            ),
            ContractEvidence(
                "frontend/src/api/information-api.ts",
                ("updateProfile", 'method: "put"'),
            ),
        ),
    ),
    EndpointContract(
        key="information_password",
        method="PUT",
        path="/api/v1/information/password",
        auth_required=True,
        request_fields=("oldPassword", "newPassword", "confirmPassword"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/information/handler.go", ("/api/v1/information/password", "information_password")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/information/password:", 'x-contract-key: "information_password"')),
            ContractEvidence(
                "backend/drf_admin/apps/information/urls.py",
                ("password", "ChangePasswordAPIView"),
            ),
            ContractEvidence(
                "frontend/src/api/information-api.ts",
                ("changePassword", "/password", "oldPassword"),
            ),
        ),
    ),
    EndpointContract(
        key="information_avatar",
        method="POST",
        path="/api/v1/information/change-avatar/",
        auth_required=True,
        request_fields=("file",),
        response_fields=("avatar", "url"),
        evidence=(
            ContractEvidence("go-backend/internal/modules/information/handler.go", ("/api/v1/information/change-avatar/", "information_avatar")),
            ContractEvidence("go-backend/openapi.yaml", ("/api/v1/information/change-avatar/:", 'x-contract-key: "information_avatar"')),
            ContractEvidence(
                "backend/drf_admin/apps/information/views/centre.py",
                ("class ChangeAvatarAPIView", 'request.data.get("file")'),
            ),
            ContractEvidence(
                "frontend/src/api/information-api.ts",
                ("updateAvatar", 'formData.append("file"'),
            ),
        ),
    ),
)
