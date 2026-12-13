"""
安全验证器模块

提供生产环境安全配置验证功能。
"""

import re
import secrets
import warnings

from app.core.password_policy import validate_new_password

DEVELOPMENT_ENVIRONMENTS = frozenset({"development", "dev"})
TEST_ENVIRONMENTS = frozenset({"test", "testing"})
PRODUCTION_ENVIRONMENTS = frozenset({"pro", "prod", "production"})
ALLOWED_ENVIRONMENTS = (
    DEVELOPMENT_ENVIRONMENTS | TEST_ENVIRONMENTS | PRODUCTION_ENVIRONMENTS
)


def normalize_app_env(app_env: str) -> str:
    """校验 APP_ENV 白名单并归一化生产、开发别名。"""
    normalized = app_env.strip().lower()
    if normalized not in ALLOWED_ENVIRONMENTS:
        raise ValueError("APP_ENV 必须是 development、test 或 production 之一")
    if normalized in PRODUCTION_ENVIRONMENTS:
        return "production"
    if normalized in DEVELOPMENT_ENVIRONMENTS:
        return "development"
    return normalized


class SecurityValidationError(Exception):
    """安全验证错误"""
    pass


class SecurityValidator:
    """安全配置验证器"""

    # 弱密码列表
    WEAK_PASSWORDS = {
        "123456",
        "password",
        "admin",
        "admin123",
        "root",
        "root123",
        "test",
        "test123",
        "qwerty",
        "abc123",
        "111111",
        "000000",
        "password123",
        "admin@123",
        "Admin123",
        "Admin@123",
    }

    # 最小密钥长度
    MIN_SECRET_KEY_LENGTH = 32

    # 推荐密钥长度
    RECOMMENDED_SECRET_KEY_LENGTH = 64

    WEAK_SECRET_KEY_FRAGMENTS = (
        "replace-with",
        "replace_with",
        "change-me",
        "change_me",
        "changeme",
        "compose-dev-",
        "change-in-production",
        "your-secret-key",
        "your-generated-secret-key",
    )

    WEAK_SECRET_KEY_PATTERNS = (
        r"^secret$",
        r"^key$",
        r"^test",
        r"^dev",
        r"^development",
        r"^\{+$",
        r"^\[+$",
    )

    DEFAULT_PASSWORD_PLACEHOLDERS = (
        "replace-with",
        "replace_with",
        "change-me",
        "change_me",
        "changeme",
        "compose-dev-",
    )

    @classmethod
    def validate_secret_key(cls, secret_key: str | None, is_production: bool) -> list[str]:
        """
        验证 SECRET_KEY 安全性

        Args:
            secret_key: 密钥值
            is_production: 是否为生产环境

        Returns:
            警告消息列表
        """
        warnings_list = []

        # 生产环境必须设置 SECRET_KEY
        if is_production and (not secret_key or not secret_key.strip()):
            raise SecurityValidationError(
                "生产环境必须设置 SECRET_KEY 环境变量！"
                "请生成一个安全的密钥并设置到环境变量中。"
            )

        # 检查密钥是否存在
        if not secret_key:
            warnings_list.append(
                "WARNING: SECRET_KEY 未设置，将使用临时生成的密钥。"
                "这会导致应用重启后所有 JWT token 失效。"
            )
            return warnings_list
        candidate = secret_key.strip()

        # 检查密钥长度
        if len(candidate) < cls.MIN_SECRET_KEY_LENGTH:
            if is_production:
                raise SecurityValidationError(
                    f"生产环境 SECRET_KEY 长度必须至少 {cls.MIN_SECRET_KEY_LENGTH} 字符！"
                    f"当前长度: {len(candidate)} 字符。"
                )
            else:
                warnings_list.append(
                    f"WARNING: SECRET_KEY 长度过短（{len(candidate)} 字符），"
                    f"建议至少 {cls.MIN_SECRET_KEY_LENGTH} 字符。"
                )

        # 检查密钥强度
        if len(candidate) < cls.RECOMMENDED_SECRET_KEY_LENGTH:
            warnings_list.append(
                f"WARNING: SECRET_KEY 长度 {len(candidate)} 字符，"
                f"推荐使用 {cls.RECOMMENDED_SECRET_KEY_LENGTH} 字符以上的密钥。"
            )

        # 检查密钥是否为常见弱密钥
        normalized_key = candidate.lower()
        is_weak = any(
            fragment in normalized_key
            for fragment in cls.WEAK_SECRET_KEY_FRAGMENTS
        ) or any(
            re.match(pattern, candidate, re.IGNORECASE)
            for pattern in cls.WEAK_SECRET_KEY_PATTERNS
        )
        if is_weak:
            if is_production:
                raise SecurityValidationError(
                    "生产环境 SECRET_KEY 不能使用默认或弱密钥！"
                    "请使用安全的随机密钥。"
                )
            warnings_list.append(
                "WARNING: SECRET_KEY 使用了默认或弱密钥模式，"
                "生产环境请务必更换为安全的随机密钥。"
            )

        # 检查密钥熵值（简单检查字符多样性）
        unique_chars = len(set(candidate))
        if unique_chars < 8:
            if is_production:
                raise SecurityValidationError(
                    f"生产环境 SECRET_KEY 字符多样性不足！"
                    f"仅包含 {unique_chars} 种不同字符，建议使用更复杂的密钥。"
                )
            else:
                warnings_list.append(
                    f"WARNING: SECRET_KEY 字符多样性较低（{unique_chars} 种字符），"
                    f"建议使用包含多种字符的复杂密钥。"
                )

        return warnings_list

    @classmethod
    def validate_password_strength(cls, password: str) -> list[str]:
        """
        验证密码强度

        Args:
            password: 密码

        Returns:
            警告消息列表
        """
        try:
            validate_new_password(password)
        except ValueError as exc:
            return [f"WARNING: 默认密码不符合新密码策略，创建/重置将被拒绝：{exc}"]
        return []

    @classmethod
    def validate_default_password(
        cls,
        password: str,
        password_min_length: int = 15,
        password_max_length: int = 128,
    ) -> None:
        """生产默认密码必须符合共享密码策略且不能是模板占位值。"""
        normalized = password.strip().lower()
        if any(
            placeholder in normalized
            for placeholder in cls.DEFAULT_PASSWORD_PLACEHOLDERS
        ):
            raise SecurityValidationError(
                "生产环境 DEFAULT_PASSWORD 不能使用模板占位值！"
            )
        try:
            validate_new_password(
                password,
                min_length=password_min_length,
                max_length=password_max_length,
            )
        except ValueError as exc:
            raise SecurityValidationError(
                f"生产环境 DEFAULT_PASSWORD 不符合密码策略：{exc}"
            ) from exc

    @classmethod
    def validate_production_settings(
        cls,
        app_env: str,
        debug: bool,
        secret_key: str | None,
        default_password: str,
        password_min_length: int = 15,
        password_max_length: int = 128,
    ) -> list[str]:
        """
        验证生产环境设置

        Args:
            app_env: 应用环境
            debug: 调试模式
            secret_key: 密钥
            default_password: 默认密码
            password_min_length: 默认密码最小长度
            password_max_length: 默认密码最大长度

        Returns:
            警告消息列表
        """
        try:
            normalized_env = normalize_app_env(app_env)
        except ValueError as exc:
            raise SecurityValidationError(f"APP_ENV 配置无效：{exc}") from exc

        warnings_list = []
        is_production = normalized_env == "production"

        # 生产环境检查
        if is_production:
            # 检查调试模式
            if debug:
                raise SecurityValidationError(
                    "生产环境不能启用 DEBUG 模式！"
                    "请设置 DEBUG=false。"
                )

            # 验证密钥
            key_warnings = cls.validate_secret_key(secret_key, is_production)
            warnings_list.extend(key_warnings)

            # 验证默认密码
            cls.validate_default_password(
                default_password,
                password_min_length=password_min_length,
                password_max_length=password_max_length,
            )

        else:
            # 开发环境警告
            dev_warnings = cls.validate_secret_key(secret_key, is_production)
            warnings_list.extend(dev_warnings)

            password_warnings = cls.validate_password_strength(default_password)
            warnings_list.extend(password_warnings)

        return warnings_list

    @classmethod
    def generate_secure_key(cls, length: int = 64) -> str:
        """
        生成安全的随机密钥

        Args:
            length: 密钥长度

        Returns:
            安全的随机密钥字符串
        """
        return secrets.token_urlsafe(length)

    @classmethod
    def print_security_warnings(cls, warnings_list: list[str]) -> None:
        """
        打印安全警告

        Args:
            warnings_list: 警告消息列表
        """
        for warning_msg in warnings_list:
            warnings.warn(warning_msg, UserWarning, stacklevel=3)
