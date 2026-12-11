"""
安全工具模块

提供 JWT 认证、密码加密等安全相关功能。
"""

import base64
import hashlib
import hmac
import secrets
import string
from datetime import datetime, timedelta, timezone
from typing import Any
from uuid import uuid4

import bcrypt
import jwt
from starlette.concurrency import run_in_threadpool

from app.core.config import settings
from app.core.exceptions import ValidationError
from app.core.password_policy import validate_new_password

# Django PBKDF2PasswordHasher 的兼容参数。
PBKDF2_SHA256_ALGORITHM = "pbkdf2_sha256"
PBKDF2_SHA256_ITERATIONS = 600_000
PBKDF2_SHA256_MAX_ITERATIONS = 10_000_000
PBKDF2_SHA256_SALT_LENGTH = 22
_BCRYPT_PREFIXES = ("$2a$", "$2b$", "$2y$")


def _verify_pbkdf2_sha256(plain_password: str, hashed_password: str) -> bool:
    """按 Django 的存储格式校验 PBKDF2-SHA256，任何畸形输入都只返回 False。"""
    try:
        algorithm, iterations_text, salt, encoded_hash = hashed_password.split("$")
        if algorithm != PBKDF2_SHA256_ALGORITHM:
            return False
        # isdigit() 也接受部分 Unicode 数字，先限定 ASCII 才是纯十进制轮次。
        if not iterations_text.isascii() or not iterations_text.isdigit():
            return False
        iterations = int(iterations_text)
        if not 1 <= iterations <= PBKDF2_SHA256_MAX_ITERATIONS:
            return False
        if not salt:
            return False
        expected_hash = base64.b64decode(encoded_hash, validate=True)
        actual_hash = hashlib.pbkdf2_hmac(
            "sha256",
            plain_password.encode("utf-8"),
            salt.encode("utf-8"),
            iterations,
        )
        return hmac.compare_digest(actual_hash, expected_hash)
    except (ValueError, TypeError):
        return False


def verify_password(plain_password: str, hashed_password: str) -> bool:
    """
    验证密码

    Args:
        plain_password: 明文密码
        hashed_password: 哈希密码

    Returns:
        验证结果；无法识别的哈希（如单点登录开通账号的 "!" 不可用密码）一律视为不匹配
    """
    if not hashed_password or hashed_password.startswith("!"):
        return False

    if hashed_password.startswith(f"{PBKDF2_SHA256_ALGORITHM}$"):
        return _verify_pbkdf2_sha256(plain_password, hashed_password)

    if hashed_password.startswith(_BCRYPT_PREFIXES):
        try:
            return bcrypt.checkpw(
                plain_password.encode("utf-8"),
                hashed_password.encode("utf-8"),
            )
        except (ValueError, TypeError):
            # bcrypt>=4 对超过 72 字节的输入或损坏的盐/密文抛出 ValueError。
            return False

    return False


def get_password_hash(password: str) -> str:
    """
    获取密码哈希

    Args:
        password: 明文密码

    Returns:
        Django 兼容的 pbkdf2_sha256 哈希
    """
    alphabet = string.ascii_letters + string.digits
    salt = "".join(secrets.choice(alphabet) for _ in range(PBKDF2_SHA256_SALT_LENGTH))
    digest = hashlib.pbkdf2_hmac(
        "sha256",
        password.encode("utf-8"),
        salt.encode("utf-8"),
        PBKDF2_SHA256_ITERATIONS,
    )
    encoded_hash = base64.b64encode(digest).decode("ascii")
    return f"{PBKDF2_SHA256_ALGORITHM}${PBKDF2_SHA256_ITERATIONS}${salt}${encoded_hash}"


async def hash_password(password: str) -> str:
    return await run_in_threadpool(get_password_hash, password)


async def hash_new_password(password: str) -> str:
    try:
        validate_new_password(password, settings.password_min_length, settings.password_max_length)
    except ValueError as exc:
        raise ValidationError(str(exc)) from exc
    return await hash_password(password)


async def verify_password_async(password: str, hashed_password: str) -> bool:
    return await run_in_threadpool(verify_password, password, hashed_password)


def create_access_token(
    subject: str | Any,
    expires_delta: timedelta | None = None,
    extra_claims: dict[str, Any] | None = None,
) -> str:
    """
    创建访问令牌

    Args:
        subject: 令牌主题（通常是用户ID）
        expires_delta: 过期时间增量
        extra_claims: 额外的声明数据

    Returns:
        JWT 令牌字符串
    """
    if expires_delta:
        expire = datetime.now(timezone.utc) + expires_delta
    else:
        expire = datetime.now(timezone.utc) + timedelta(
            minutes=settings.access_token_expire_minutes
        )

    to_encode = {
        "exp": expire,
        "sub": str(subject),
        "type": "access",
        "iat": datetime.now(timezone.utc).timestamp(),
    }

    if extra_claims:
        to_encode.update(extra_claims)

    encoded_jwt = jwt.encode(
        to_encode,
        settings.effective_secret_key,
        algorithm=settings.algorithm,
    )
    return encoded_jwt


def create_refresh_token(
    subject: str | Any,
    expires_delta: timedelta | None = None,
    *,
    session_started_at: datetime | None = None,
) -> str:
    """
    创建刷新令牌

    Args:
        subject: 令牌主题（通常是用户ID）
        expires_delta: 过期时间增量

    Returns:
        JWT 刷新令牌字符串
    """
    if expires_delta:
        expire = datetime.now(timezone.utc) + expires_delta
    else:
        expire = datetime.now(timezone.utc) + timedelta(
            days=settings.refresh_token_expire_days
        )

    to_encode = {
        "exp": expire,
        "sub": str(subject),
        "type": "refresh",
        "iat": datetime.now(timezone.utc).timestamp(),
        # 防止同一用户在同一秒内签发出完全相同的刷新令牌。
        "jti": uuid4().hex,
    }
    to_encode["session_iat"] = (
        session_started_at.timestamp() if session_started_at else to_encode["iat"]
    )

    encoded_jwt = jwt.encode(
        to_encode,
        settings.effective_secret_key,
        algorithm=settings.algorithm,
    )
    return encoded_jwt


def decode_token(token: str) -> dict[str, Any] | None:
    """
    解码令牌

    Args:
        token: JWT 令牌字符串

    Returns:
        解码后的令牌数据，如果无效则返回 None
    """
    try:
        payload = jwt.decode(
            token,
            settings.effective_secret_key,
            algorithms=[settings.algorithm],
        )
        return payload
    except jwt.PyJWTError:
        return None


def verify_token_type(payload: dict[str, Any], expected_type: str) -> bool:
    """
    验证令牌类型

    Args:
        payload: 解码后的令牌数据
        expected_type: 期望的令牌类型（access 或 refresh）

    Returns:
        类型是否匹配
    """
    token_type = payload.get("type")
    return token_type == expected_type


def get_token_subject(payload: dict[str, Any]) -> str | None:
    """
    获取令牌主题（用户ID）

    Args:
        payload: 解码后的令牌数据

    Returns:
        用户ID字符串
    """
    return payload.get("sub")


def get_token_expiration(payload: dict[str, Any]) -> datetime | None:
    """
    获取令牌过期时间

    Args:
        payload: 解码后的令牌数据

    Returns:
        过期时间
    """
    exp = payload.get("exp")
    if exp:
        return datetime.fromtimestamp(exp, tz=timezone.utc)
    return None


def get_token_issued_at(payload: dict[str, Any]) -> datetime | None:
    """
    获取令牌签发时间

    Args:
        payload: 解码后的令牌数据

    Returns:
        签发时间
    """
    iat = payload.get("iat")
    if iat:
        return datetime.fromtimestamp(iat, tz=timezone.utc)
    return None


def get_token_session_started_at(payload: dict[str, Any]) -> datetime | None:
    """刷新后保留原会话时间，兼容旧令牌的 iat，防止绕过用户级撤销。"""
    return get_token_issued_at({"iat": payload.get("session_iat", payload.get("iat"))})
