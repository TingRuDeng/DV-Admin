"""
核心安全模块测试
测试 security 模块的功能
"""

import base64
import hashlib
import hmac
import string

import bcrypt
import pytest

from app.core.security import (
    PBKDF2_SHA256_ITERATIONS,
    PBKDF2_SHA256_SALT_LENGTH,
    get_password_hash,
    verify_password,
)


class TestSecurity:
    """测试安全模块"""

    def test_password_hash(self):
        """测试密码哈希"""
        password = "test_password_123"
        hashed = get_password_hash(password)

        assert hashed is not None
        assert hashed != password
        assert len(hashed) > 0

    def test_verify_password_correct(self):
        """测试验证正确的密码"""
        password = "test_password_123"
        hashed = get_password_hash(password)

        assert verify_password(password, hashed) is True

    def test_verify_password_wrong(self):
        """测试验证错误的密码"""
        password = "test_password_123"
        hashed = get_password_hash(password)

        assert verify_password("wrong_password", hashed) is False

    def test_different_passwords_different_hashes(self):
        """测试不同密码生成不同的哈希"""
        password1 = "password1"
        password2 = "password2"

        hash1 = get_password_hash(password1)
        hash2 = get_password_hash(password2)

        assert hash1 != hash2

    def test_same_password_different_hashes(self):
        """测试相同密码生成不同的哈希（因为有盐值）"""
        password = "same_password"

        hash1 = get_password_hash(password)
        hash2 = get_password_hash(password)

        # 由于使用随机盐值，相同密码的哈希应该不同
        assert hash1 != hash2

    def test_empty_password(self):
        """测试空密码"""
        password = ""
        hashed = get_password_hash(password)

        assert verify_password(password, hashed) is True

    def test_long_password(self):
        """测试长密码"""
        password = "a" * 100
        hashed = get_password_hash(password)

        assert verify_password(password, hashed) is True

    def test_unusable_password_hash_never_matches(self):
        """单点登录开通账号的 "!" 哈希不可用，必须判为不匹配而不是抛异常。"""
        for unusable in ("!", "!random-unusable-secret", ""):
            assert verify_password("any-password", unusable) is False
            assert verify_password(unusable, unusable) is False

    async def test_async_verify_rejects_unusable_password_hash(self):
        from app.core.security import verify_password_async

        assert await verify_password_async("any-password", "!random-unusable-secret") is False


# 由 Django 5.2.20 的 PBKDF2PasswordHasher 使用 600000 轮与固定盐生成，验证真实 Django 向量。
DJANGO_PBKDF2_600K_VECTOR = (
    "pbkdf2_sha256$600000$abcdefghijklmnopqrstuv$"
    "PUbWbWYKw/asuK3dRTGG4/lUhgRc1omv+U7kAPepzGI="
)
# Django 5.2 默认 1,000,000 轮向量，验证任意合理旧轮次仍可登录。
DJANGO_PBKDF2_1M_VECTOR = (
    "pbkdf2_sha256$1000000$abcdefghijklmnopqrstuv$"
    "tLvJc0+fTdqlQU9W2wpTHTBGtxLRdnhla2XCNRxUrik="
)

MALFORMED_PASSWORD_HASHES = (
    "pbkdf2_sha256$600000$salt",  # 段数不足
    "pbkdf2_sha256$600000$salt$aGFzaA==$extra",  # 段数过多
    "pbkdf2_sha256$-1$salt$aGFzaA==",  # 负轮次
    "pbkdf2_sha256$+600000$salt$aGFzaA==",  # 带符号轮次
    "pbkdf2_sha256$abc$salt$aGFzaA==",  # 非数字轮次
    "pbkdf2_sha256$0$salt$aGFzaA==",  # 零轮次
    "pbkdf2_sha256$10000001$salt$aGFzaA==",  # 超限轮次
    "pbkdf2_sha256$600000$$aGFzaA==",  # 空盐
    "pbkdf2_sha256$600000$salt$",  # 空摘要
    "pbkdf2_sha256$600000$salt$not-base64!!",  # 非法 base64
    "pbkdf2_sha256$６０００００$salt$aGFzaA==",  # 非 ASCII 数字轮次
    "$2b$12$invalid",  # 损坏的 bcrypt 盐
    "$2b$broken",  # 损坏的 bcrypt 头
    "$2y$",  # 空 bcrypt
    "argon2$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA",  # 未支持的算法
    "!unusable-secret",  # 单点登录不可用密码
    "",
)


def _django_reference_verify(password: str, encoded: str) -> bool:
    """按 Django PBKDF2PasswordHasher 的算法校验哈希，避免测试依赖 Django 运行时。"""
    algorithm, iterations, salt, encoded_hash = encoded.split("$", 3)
    if algorithm != "pbkdf2_sha256":
        return False
    expected_hash = base64.b64decode(encoded_hash)
    actual_hash = hashlib.pbkdf2_hmac(
        "sha256",
        password.encode("utf-8"),
        salt.encode("utf-8"),
        int(iterations),
    )
    return hmac.compare_digest(actual_hash, expected_hash)


class TestPasswordHashCompatibility:
    """Django pbkdf2_sha256 互通与历史密码格式安全回归。"""

    def test_new_hash_matches_django_pbkdf2_format(self):
        hashed = get_password_hash("django-compatible-secret")

        algorithm, iterations, salt, encoded_hash = hashed.split("$")
        assert algorithm == "pbkdf2_sha256"
        assert iterations == str(PBKDF2_SHA256_ITERATIONS) == "600000"
        assert len(salt) == PBKDF2_SHA256_SALT_LENGTH == 22
        assert set(salt) <= set(string.ascii_letters + string.digits)
        assert len(base64.b64decode(encoded_hash, validate=True)) == 32

    def test_fastapi_hash_is_verified_by_django_reference(self):
        hashed = get_password_hash("双向互通密码")

        assert _django_reference_verify("双向互通密码", hashed) is True
        assert _django_reference_verify("双向互通密", hashed) is False

    @pytest.mark.parametrize(
        "django_hash",
        (DJANGO_PBKDF2_600K_VECTOR, DJANGO_PBKDF2_1M_VECTOR),
    )
    def test_django_generated_hashes_are_accepted(self, django_hash):
        assert verify_password(" old ", django_hash) is True
        assert verify_password("old", django_hash) is False

    @pytest.mark.parametrize("hashed", MALFORMED_PASSWORD_HASHES)
    def test_malformed_hashes_return_false_without_raising(self, hashed):
        assert verify_password("any-password", hashed) is False
        assert verify_password("", hashed) is False

    @pytest.mark.parametrize("prefix", ("$2a$", "$2b$", "$2y$"))
    def test_legacy_bcrypt_prefixes_are_supported(self, prefix):
        legacy = bcrypt.hashpw(b"old-password", bcrypt.gensalt(rounds=4)).decode("ascii")
        if prefix != "$2b$":
            legacy = prefix + legacy[4:]

        assert verify_password("old-password", legacy) is True
        assert verify_password("wrong-password", legacy) is False

    def test_legacy_bcrypt_over_72_bytes_returns_false_without_raising(self):
        legacy = bcrypt.hashpw(b"old-password", bcrypt.gensalt(rounds=4)).decode("ascii")

        assert verify_password("old-password", legacy) is True
        # bcrypt>=4 对超过 72 字节的输入抛出 ValueError，必须转换为不匹配。
        assert verify_password("x" * 73, legacy) is False
        assert verify_password("密" * 25, legacy) is False
