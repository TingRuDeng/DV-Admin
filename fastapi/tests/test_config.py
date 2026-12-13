"""
配置模块测试
测试 config 模块的功能
"""

import os
from pathlib import Path

import pytest
from pydantic import ValidationError

from app.core.config import Settings, settings
from app.core.password_policy import validate_new_password
from app.core.security_validator import SecurityValidationError
from app.main import get_api_docs_config, get_root_payload

ROOT = Path(__file__).resolve().parents[2]
PRODUCTION_DATABASE_URL = "postgresql://user:pass@postgres:5432/dv_admin"
STRONG_SECRET_KEY = (
    "fastapi-production-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
)
VALID_DEFAULT_PASSWORD = "FastAPI production default passphrase 2026"


def production_settings(**overrides) -> Settings:
    values = {
        "_env_file": None,
        "APP_ENV": "production",
        "DEBUG": False,
        "SECRET_KEY": STRONG_SECRET_KEY,
        "DEFAULT_PASSWORD": VALID_DEFAULT_PASSWORD,
        "DATABASE_URL": PRODUCTION_DATABASE_URL,
        "ALLOWED_HOSTS": "localhost,127.0.0.1",
    }
    values.update(overrides)
    return Settings(**values)


def clear_app_env_environment(monkeypatch) -> None:
    for key in list(os.environ):
        if key.casefold() == "app_env":
            monkeypatch.delenv(key, raising=False)


class TestConfig:
    """测试配置模块"""

    def test_settings_exists(self):
        """测试配置存在"""
        assert settings is not None

    def test_app_name(self):
        """测试应用名称"""
        assert hasattr(settings, "app_name")
        assert settings.app_name is not None

    def test_app_version(self):
        """测试应用版本"""
        assert hasattr(settings, "version")
        assert settings.version is not None

    def test_debug_mode(self):
        """测试调试模式"""
        assert hasattr(settings, "debug")

    def test_database_url(self):
        """测试数据库 URL"""
        assert hasattr(settings, "database_url")
        assert settings.database_url is not None

    def test_secret_key(self):
        """测试密钥"""
        assert hasattr(settings, "secret_key")
        # secret_key 可以为 None（开发环境自动生成）
        # 但 _actual_secret_key 应该总是有值
        assert settings._actual_secret_key is not None

    def test_access_token_expire_minutes(self):
        """测试访问令牌过期时间"""
        assert hasattr(settings, "access_token_expire_minutes")
        assert settings.access_token_expire_minutes > 0

    def test_max_upload_size_must_be_positive(self):
        """上传上限配置不能为零或负数，否则所有非空文件都会被拒绝。"""
        with pytest.raises(ValidationError, match="MAX_UPLOAD_SIZE"):
            Settings(
                _env_file=None,
                DEFAULT_PASSWORD="ChangeMe!2026",
                MAX_UPLOAD_SIZE=0,
            )

    def test_allowed_origins(self):
        """测试允许的源"""
        assert hasattr(settings, "allowed_origins")
        assert isinstance(settings.allowed_origins, list)

    def test_default_allowed_origins_match_frontend_dev_port(self):
        """默认 CORS 来源应匹配前端开发端口。"""
        default_settings = Settings(
            _env_file=None,
            ALLOWED_ORIGINS="",
            DEFAULT_PASSWORD="ChangeMe!2026",
        )

        assert default_settings.allowed_origins == [
            "http://localhost:9527",
            "http://127.0.0.1:9527",
        ]

    def test_default_password_requires_explicit_configuration(self, monkeypatch):
        """默认密码必须由环境或配置文件显式提供，避免代码内置弱口令。"""
        monkeypatch.delenv("DEFAULT_PASSWORD", raising=False)

        with pytest.raises(ValidationError, match="DEFAULT_PASSWORD"):
            Settings(_env_file=None)

    def test_tortoise_config(self):
        """测试 Tortoise 配置"""
        assert hasattr(settings, "tortoise_orm_config")
        config = settings.tortoise_orm_config
        assert "connections" in config
        assert "apps" in config

    def test_is_sqlite(self):
        """测试 SQLite 检测"""
        assert hasattr(settings, "is_sqlite")
        assert isinstance(settings.is_sqlite, bool)

    def test_is_mysql(self):
        """测试 MySQL 检测"""
        assert hasattr(settings, "is_mysql")
        assert isinstance(settings.is_mysql, bool)

    def test_is_development(self):
        """测试开发环境检测"""
        assert hasattr(settings, "is_development")
        assert isinstance(settings.is_development, bool)

    def test_is_production(self):
        """测试生产环境检测"""
        assert hasattr(settings, "is_production")
        assert isinstance(settings.is_production, bool)

    def test_api_docs_config_enabled_outside_production(self):
        """非生产环境保留 API 文档入口，便于本地联调。"""
        assert get_api_docs_config(is_production=False) == {
            "docs_url": "/api/swagger/",
            "redoc_url": "/api/redoc/",
            "openapi_url": "/api/openapi.json",
        }

    def test_api_docs_config_disabled_in_production(self):
        """生产环境不暴露 Swagger、Redoc 和 OpenAPI JSON。"""
        assert get_api_docs_config(is_production=True) == {
            "docs_url": None,
            "redoc_url": None,
            "openapi_url": None,
        }

    def test_root_payload_hides_docs_hint_in_production(self):
        """生产环境根路径不提示已关闭的 API 文档入口。"""
        payload = get_root_payload(
            app_name="DV-Admin",
            version="1.0.0",
            is_production=True,
        )

        assert payload == {
            "name": "DV-Admin",
            "version": "1.0.0",
            "docs": None,
        }

    def test_root_payload_keeps_docs_hint_outside_production(self):
        """非生产环境根路径保留 API 文档入口提示。"""
        payload = get_root_payload(
            app_name="DV-Admin",
            version="1.0.0",
            is_production=False,
        )

        assert payload == {
            "name": "DV-Admin",
            "version": "1.0.0",
            "docs": "/api/swagger/",
        }

    def test_fastapi_compose_environment_loads_with_policy_compliant_password(
        self, monkeypatch
    ):
        """本地 Compose 模板可直接加载，默认密码满足共享新密码策略。"""
        for key in (
            "APP_ENV",
            "DEBUG",
            "DATABASE_URL",
            "SECRET_KEY",
            "DEFAULT_PASSWORD",
            "PASSWORD_MIN_LENGTH",
            "PASSWORD_MAX_LENGTH",
            "ALLOWED_HOSTS",
            "REDIS_URL",
            "REDIS_PASSWORD",
            "UPLOAD_DIR",
        ):
            monkeypatch.delenv(key, raising=False)

        configured = Settings(
            _env_file=ROOT / "deploy/env/fastapi.compose.env",
        )

        assert configured.app_env == "development"
        assert 15 <= configured.password_min_length <= configured.password_max_length <= 128
        assert configured.default_password == "compose-dev-local-passphrase"
        assert (
            validate_new_password(
                configured.default_password,
                configured.password_min_length,
                configured.password_max_length,
            )
            == configured.default_password
        )


class TestEnvironmentValidation:
    """APP_ENV 只接受显式白名单，并归一化生产与开发别名。"""

    @pytest.mark.parametrize(
        ("raw_environment", "expected"),
        [
            ("pro", "production"),
            (" PRO ", "production"),
            ("prod", "production"),
            ("Production", "production"),
            (" production ", "production"),
        ],
    )
    def test_production_aliases_are_normalized(self, raw_environment, expected):
        configured = production_settings(APP_ENV=raw_environment)

        assert configured.app_env == expected
        assert configured.is_production is True

    @pytest.mark.parametrize(
        ("raw_environment", "expected"),
        [
            ("dev", "development"),
            (" DEVELOPMENT ", "development"),
            ("test", "test"),
            ("testing", "testing"),
        ],
    )
    def test_development_and_test_names_are_retained(self, raw_environment, expected):
        configured = Settings(
            _env_file=None,
            APP_ENV=raw_environment,
            SECRET_KEY=STRONG_SECRET_KEY,
            DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
        )

        assert configured.app_env == expected
        assert configured.is_development is (expected == "development")

    @pytest.mark.parametrize("raw_environment", ["staging", "prodction", "   ", ""])
    def test_unknown_environment_is_rejected_at_startup(self, raw_environment):
        with pytest.raises(ValidationError, match="APP_ENV"):
            Settings(
                _env_file=None,
                APP_ENV=raw_environment,
                SECRET_KEY=STRONG_SECRET_KEY,
                DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
            )

    def test_explicit_empty_process_app_env_is_rejected(self, monkeypatch):
        clear_app_env_environment(monkeypatch)
        monkeypatch.setenv("APP_ENV", "")

        with pytest.raises(ValidationError, match="APP_ENV 必须是"):
            Settings(_env_file=None, DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD)

    def test_explicit_empty_dotenv_app_env_is_rejected(self, monkeypatch, tmp_path):
        clear_app_env_environment(monkeypatch)
        env_file = tmp_path / ".env"
        env_file.write_text("APP_ENV=\n", encoding="utf-8")

        with pytest.raises(ValidationError, match="APP_ENV 必须是"):
            Settings(_env_file=env_file, DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD)

    def test_process_app_env_production_overrides_empty_dotenv(self, monkeypatch, tmp_path):
        clear_app_env_environment(monkeypatch)
        monkeypatch.setenv("APP_ENV", "production")
        env_file = tmp_path / ".env"
        env_file.write_text("APP_ENV=\n", encoding="utf-8")

        configured = Settings(
            _env_file=env_file,
            DEBUG=False,
            SECRET_KEY=STRONG_SECRET_KEY,
            DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
            DATABASE_URL=PRODUCTION_DATABASE_URL,
            ALLOWED_HOSTS="localhost,127.0.0.1",
        )

        assert configured.app_env == "production"

    def test_empty_process_app_env_is_not_backfilled_by_dotenv(self, monkeypatch, tmp_path):
        clear_app_env_environment(monkeypatch)
        monkeypatch.setenv("APP_ENV", "")
        env_file = tmp_path / ".env"
        env_file.write_text("APP_ENV=production\n", encoding="utf-8")

        with pytest.raises(ValidationError, match="APP_ENV 必须是"):
            Settings(
                _env_file=env_file,
                DEBUG=False,
                SECRET_KEY=STRONG_SECRET_KEY,
                DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
                DATABASE_URL=PRODUCTION_DATABASE_URL,
                ALLOWED_HOSTS="localhost,127.0.0.1",
            )

    def test_explicit_argument_overrides_empty_process_app_env(self, monkeypatch):
        clear_app_env_environment(monkeypatch)
        monkeypatch.setenv("APP_ENV", "")

        configured = production_settings()

        assert configured.app_env == "production"

    def test_explicit_empty_argument_overrides_process_app_env(self, monkeypatch):
        clear_app_env_environment(monkeypatch)
        monkeypatch.setenv("APP_ENV", "production")

        with pytest.raises(ValidationError, match="APP_ENV 必须是"):
            production_settings(APP_ENV="")

    def test_missing_app_env_keeps_development_default(self, monkeypatch):
        clear_app_env_environment(monkeypatch)

        configured = Settings(_env_file=None, DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD)

        assert configured.app_env == "development"

    @pytest.mark.parametrize(
        ("app_env", "is_production"),
        [("production", True), (" PROD ", True), ("development", False)],
    )
    def test_environment_properties_follow_runtime_mutation(
        self, monkeypatch, app_env, is_production
    ):
        monkeypatch.setattr(settings, "app_env", app_env)

        assert settings.is_production is is_production
        assert settings.is_development is (app_env.strip().lower() == "development")


class TestProductionFailClosed:
    """生产配置只接受显式安全值，任何弱配置都拒绝应用构建。"""

    def test_debug_is_rejected_in_production(self):
        with pytest.raises(SecurityValidationError, match="DEBUG"):
            production_settings(DEBUG=True)

    @pytest.mark.parametrize(
        "database_url",
        [
            "sqlite:///tmp/prod.db",
            "sqlite3:///tmp/prod.db",
            "SQLITE:///tmp/prod.db",
        ],
    )
    def test_sqlite_is_rejected_in_production(self, database_url):
        with pytest.raises(ValueError, match="SQLite"):
            production_settings(DATABASE_URL=database_url)

    def test_invalid_database_protocol_is_rejected_in_production(self):
        with pytest.raises(ValueError, match="PostgreSQL 或 MySQL"):
            production_settings(DATABASE_URL="oracle://db:1521/dv_admin")

    @pytest.mark.parametrize(
        "secret_key",
        [
            "short-secret",
            "a" * 40,
            "replace-with-a-generated-secret-key",
            "change-me-use-a-generated-secret-key",
            "compose-dev-change-me",
        ],
    )
    def test_weak_or_placeholder_secret_key_is_rejected(self, secret_key):
        with pytest.raises(SecurityValidationError, match="SECRET_KEY"):
            production_settings(SECRET_KEY=secret_key)

    @pytest.mark.parametrize(
        "default_password",
        [
            "short",
            "replace-with-a-compliant-default-password",
            "ChangeMe!2026",
            "compose-dev-local-passphrase",
        ],
    )
    def test_invalid_or_placeholder_default_password_is_rejected(self, default_password):
        with pytest.raises(SecurityValidationError, match="DEFAULT_PASSWORD"):
            production_settings(DEFAULT_PASSWORD=default_password)


class TestPostgresqlConfiguration:
    """PostgreSQL URL 与 asyncpg 连接池契约。"""

    @pytest.mark.parametrize(
        "database_url",
        [
            "postgres://user:pass@postgres:5432/dv_admin",
            "postgresql://user:pass@postgres:5432/dv_admin",
            "postgresql+asyncpg://user:pass@postgres:5432/dv_admin",
        ],
    )
    def test_postgres_urls_are_detected_and_normalized(self, database_url):
        """三种 PostgreSQL URL 都归一为 postgres:// 并交给 asyncpg。"""
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY="test-secret",
            DEFAULT_PASSWORD="ChangeMe!2026",
            DATABASE_URL=database_url,
        )

        assert configured.is_postgres is True
        assert configured.is_mysql is False
        credentials = configured.tortoise_orm_config["connections"]["default"][
            "credentials"
        ]
        assert credentials["min_size"] == 1
        assert credentials["max_size"] == 10
        assert "minsize" not in credentials
        assert "maxsize" not in credentials

    def test_postgres_pool_uses_asyncpg_size_keys(self):
        """连接池参数遵循 asyncpg 的 min_size/max_size 契约。"""
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY="test-secret",
            DEFAULT_PASSWORD="ChangeMe!2026",
            DATABASE_URL="postgresql://user:pass@postgres:5432/dv_admin",
            DATABASE_MIN_CONNECTIONS=2,
            DATABASE_MAX_CONNECTIONS=8,
        )
        connection = configured.tortoise_orm_config["connections"]["default"]

        assert connection["engine"] == "tortoise.backends.asyncpg"
        assert connection["credentials"]["min_size"] == 2
        assert connection["credentials"]["max_size"] == 8

    def test_mysql_pool_uses_aiomysql_size_keys(self):
        """MySQL 连接池继续使用 aiomysql 的 minsize/maxsize 契约。"""
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY="test-secret",
            DEFAULT_PASSWORD="ChangeMe!2026",
            DATABASE_URL="mysql://user:pass@mysql:3306/dv_admin",
            DATABASE_MIN_CONNECTIONS=2,
            DATABASE_MAX_CONNECTIONS=8,
        )
        credentials = configured.tortoise_orm_config["connections"]["default"][
            "credentials"
        ]

        assert configured.is_postgres is False
        assert configured.is_mysql is True
        assert credentials["minsize"] == 2
        assert credentials["maxsize"] == 8
        assert "min_size" not in credentials
        assert "max_size" not in credentials

    def test_sqlite_is_not_postgres(self):
        """SQLite 不应被识别为 PostgreSQL。"""
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY="test-secret",
            DEFAULT_PASSWORD="ChangeMe!2026",
            DATABASE_URL="sqlite://./test.db",
        )

        assert configured.is_postgres is False
        assert configured.is_sqlite is True

    @pytest.mark.parametrize(
        "database_url",
        [
            "MYSQL://user:pass@mysql:3306/dv_admin",
            "mysql+aiomysql://user:pass@mysql:3306/dv_admin",
            "mysql+asyncmy://user:pass@mysql:3306/dv_admin",
        ],
    )
    def test_mysql_urls_are_detected_case_insensitively(self, database_url):
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY="test-secret",
            DEFAULT_PASSWORD="ChangeMe!2026",
            DATABASE_URL=database_url,
        )

        assert configured.is_mysql is True
