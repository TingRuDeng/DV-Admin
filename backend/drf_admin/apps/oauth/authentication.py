"""可撤销 Access Token 的 JWT 认证入口。"""

from rest_framework_simplejwt.authentication import JWTAuthentication
from rest_framework_simplejwt.exceptions import InvalidToken

from drf_admin.apps.oauth.access_revocation import is_access_revoked


class RevocableJWTAuthentication(JWTAuthentication):
    def get_validated_token(self, raw_token):
        token = super().get_validated_token(raw_token)
        if is_access_revoked(token):
            raise InvalidToken("访问令牌已撤销")
        return token
