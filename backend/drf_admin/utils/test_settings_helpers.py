from pathlib import Path

import pytest
from django.core.exceptions import ImproperlyConfigured

from drf_admin.settings_helpers import (
    DEFAULT_DB_CONN_MAX_AGE,
    LOG_FILE_BACKUP_COUNT,
    LOG_FILE_MAX_BYTES,
    build_base_api,
    build_caches,
    build_channel_layers,
    build_logging_config,
    build_redis_auth_segment,
    build_rest_framework_config,
    build_simple_jwt_config,
    build_white_list,
    is_production_environment,
    is_sqlite_database_url,
    resolve_db_conn_max_age,
    validate_production_backends,
    validate_production_configuration,
)
from drf_admin.utils.password_policy import validate_new_password

STRONG_SECRET_KEY = (
    "django-production-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
)
VALID_DEFAULT_PASSWORD = "Django production default passphrase 2026"


def production_configuration(**overrides):
    values = {
        "debug": False,
        "secret_key": STRONG_SECRET_KEY,
        "allowed_hosts": ["example.com"],
        "database_url": "postgresql://user:pass@db:5432/app",
        "redis_host": "redis",
        "redis_port": 6379,
        "default_pwd": VALID_DEFAULT_PASSWORD,
    }
    values.update(overrides)
    return values


def test_build_rest_framework_config_keeps_auth_and_camel_case_boundaries():
    """DRF 配置拆分后必须保留 RBAC、JWT 和驼峰转换边界。"""
    rest_framework = build_rest_framework_config()

    assert rest_framework["DEFAULT_PERMISSION_CLASSES"] == (
        "rest_framework.permissions.IsAuthenticated",
        "drf_admin.utils.permissions.RBACPermission",
    )
    assert rest_framework["DEFAULT_AUTHENTICATION_CLASSES"] == (
        "drf_admin.apps.oauth.authentication.RevocableJWTAuthentication",
    )
    assert "djangorestframework_camel_case.render.CamelCaseJSONRenderer" in (
        rest_framework["DEFAULT_RENDERER_CLASSES"]
    )
    assert "djangorestframework_camel_case.parser.CamelCaseJSONParser" in (
        rest_framework["DEFAULT_PARSER_CLASSES"]
    )
    assert rest_framework["DEFAULT_THROTTLE_RATES"]["client_error"] == "30/min"


def test_build_simple_jwt_config_keeps_lifetime_and_rotation_policy():
    """JWT 生命周期来自环境数值，刷新令牌轮换和黑名单策略保持不变。"""
    simple_jwt = build_simple_jwt_config(30, 1)

    assert simple_jwt["ACCESS_TOKEN_LIFETIME"].total_seconds() == 1800
    assert simple_jwt["REFRESH_TOKEN_LIFETIME"].days == 1
    assert simple_jwt["ROTATE_REFRESH_TOKENS"] is True
    assert simple_jwt["BLACKLIST_AFTER_ROTATION"] is True
    assert simple_jwt["CHECK_REVOKE_TOKEN"] is True


def test_build_base_api_keeps_versioned_and_unversioned_prefix():
    """API 前缀必须保持有版本和无版本两种历史行为。"""
    assert build_base_api("v1") == "api/v1/"
    assert build_base_api("") == "api/"


def test_build_white_list_uses_base_api_prefix_for_public_endpoints():
    """权限白名单必须继续跟随统一 API 前缀。"""
    white_list = build_white_list("api/v1/")

    assert white_list == [
        "/api/v1/oauth/login/",
        "/api/v1/oauth/logout/",
        "/api/v1/oauth/info/",
        "/api/v1/oauth/menus/routes/",
        "/api/v1/oauth/refresh-token/",
        "/api/v1/system/users/profile/",
    ]


def test_build_redis_auth_segment_keeps_empty_password_without_auth():
    """空 Redis 密码不能生成认证片段，避免改变无密码环境的连接 URL。"""
    assert build_redis_auth_segment("") == ""


def test_build_redis_auth_segment_wraps_password_for_url():
    """有 Redis 密码时保持原 settings.py 中的 URL 认证格式。"""
    assert build_redis_auth_segment("secret") == ":secret@"


def test_build_caches_uses_local_cache_when_redis_missing():
    """缺少 Redis 主机或端口时，缓存别名继续指向本地内存缓存。"""
    caches = build_caches("", None, "")

    assert caches["default"]["BACKEND"] == "django.core.cache.backends.locmem.LocMemCache"
    assert caches["default"]["LOCATION"] == "unique-default"
    assert caches["session"]["LOCATION"] == "unique-session"
    assert caches["user_info"]["LOCATION"] == "unique-user_info"
    assert caches["online_user"]["LOCATION"] == "unique-online_user"


def test_build_caches_uses_distinct_redis_databases():
    """Redis 缓存必须继续按别名分配不同 db，避免 session 与业务缓存互相污染。"""
    caches = build_caches("localhost", 6379, ":secret@")

    assert caches["default"]["LOCATION"] == "redis://:secret@localhost:6379/0"
    assert caches["session"]["LOCATION"] == "redis://:secret@localhost:6379/1"
    assert caches["user_info"]["LOCATION"] == "redis://:secret@localhost:6379/2"
    assert caches["online_user"]["LOCATION"] == "redis://:secret@localhost:6379/3"


def test_build_channel_layers_uses_memory_layer_when_redis_missing():
    """缺少 Redis 配置时，Channels 继续使用内存层。"""
    channel_layers = build_channel_layers("", None, "", "secret-key")

    assert (
        channel_layers["default"]["BACKEND"] == "channels.layers.InMemoryChannelLayer"
    )
    assert channel_layers["default"]["CONFIG"] == {"capacity": 1500, "expiry": 10}


def test_build_channel_layers_uses_redis_database_four():
    """Channels 使用独立 Redis db 4，并继续配置对称加密密钥。"""
    channel_layers = build_channel_layers("localhost", 6379, ":secret@", "secret-key")

    config = channel_layers["default"]["CONFIG"]
    assert channel_layers["default"]["BACKEND"] == "channels_redis.core.RedisChannelLayer"
    assert config["hosts"] == ["redis://:secret@localhost:6379/4"]
    assert config["symmetric_encryption_keys"] == ["secret-key"]
    assert config["capacity"] == 1500
    assert config["expiry"] == 10


def test_build_logging_config_keeps_rotating_file_handlers(tmp_path: Path):
    """日志配置拆分后必须保留原文件名、轮转大小和备份数量。"""
    logging_config = build_logging_config(tmp_path)

    handlers = logging_config["handlers"]
    assert handlers["default"]["filename"] == str(tmp_path / "admin_info.log")
    assert handlers["operation"]["filename"] == str(tmp_path / "admin_operation.log")
    assert handlers["query"]["filename"] == str(tmp_path / "admin_query.log")
    assert handlers["error"]["filename"] == str(tmp_path / "admin_error.log")
    assert handlers["default"]["maxBytes"] == LOG_FILE_MAX_BYTES
    assert handlers["default"]["backupCount"] == LOG_FILE_BACKUP_COUNT
    assert handlers["console"]["filters"] == ["require_debug_true"]
    assert handlers["error"]["level"] == "WARNING"
    assert handlers["client_error_console"] == {
        "level": "WARNING",
        "class": "logging.StreamHandler",
        "formatter": "standard",
    }
    client_error_logger = logging_config["loggers"]["client_error"]
    assert client_error_logger["handlers"] == ["error", "client_error_console"]
    assert client_error_logger["level"] == "WARNING"
    assert client_error_logger["propagate"] is False
    assert "filters" not in client_error_logger
    assert all(
        "filters" not in handlers[name]
        for name in ("error", "client_error_console")
    )


def test_production_environment_aliases():
    """生产别名都应触发失败关闭校验。"""
    assert all(is_production_environment(name) for name in ("pro", "prod", "production"))
    assert all(
        is_production_environment(name)
        for name in (" PRO ", "Prod", " Production ")
    )
    assert not is_production_environment("dev")
    assert not is_production_environment("test")
    assert not is_production_environment(" staging ")


def test_sqlite_database_url_detection():
    """SQLite 前缀识别覆盖 django-environ 的常见写法。"""
    assert is_sqlite_database_url("sqlite:///tmp/db.sqlite3")
    assert is_sqlite_database_url("sqlite3:///tmp/db.sqlite3")
    assert is_sqlite_database_url("sqlite://")
    assert not is_sqlite_database_url("postgresql://user:pass@db:5432/app")
    assert not is_sqlite_database_url("mysql://user:pass@db:3306/app")


def test_validate_production_configuration_accepts_complete_values():
    """完整生产配置通过校验。"""
    validate_production_configuration(**production_configuration())


@pytest.mark.parametrize(
    ("overrides", "expected"),
    [
        ({"secret_key": " "}, "SECRET_KEY"),
        ({"secret_key": "short-secret"}, "SECRET_KEY"),
        ({"secret_key": "a" * 40}, "SECRET_KEY"),
        ({"secret_key": "replace-with-a-generated-secret-key"}, "SECRET_KEY"),
        ({"secret_key": "change-me-use-a-generated-secret-key"}, "SECRET_KEY"),
        ({"secret_key": "compose-dev-change-me"}, "SECRET_KEY"),
        ({"debug": True}, "DEBUG"),
        ({"allowed_hosts": []}, "ALLOWED_HOSTS"),
        ({"allowed_hosts": ["  "]}, "ALLOWED_HOSTS"),
        ({"database_url": ""}, "DATABASE_URL"),
        ({"database_url": "sqlite:///data/db.sqlite3"}, "SQLite"),
        ({"redis_host": ""}, "REDIS_HOST"),
        ({"redis_port": None}, "REDIS_PORT"),
        ({"redis_port": 0}, "REDIS_PORT"),
        ({"default_pwd": "short"}, "DEFAULT_PWD"),
        (
            {"default_pwd": "Replace-with-a-compliant-default-password"},
            "DEFAULT_PWD",
        ),
        ({"access_revocation_use_locmem": True}, "ACCESS_REVOCATION_USE_LOCMEM"),
    ],
)
def test_validate_production_configuration_rejects_missing_or_local_values(
    overrides, expected
):
    """生产模式缺少关键配置或回落 SQLite 时必须拒绝启动。"""
    with pytest.raises(ImproperlyConfigured, match=expected):
        validate_production_configuration(**production_configuration(**overrides))


def test_django_compose_default_password_meets_password_policy():
    """本地 Compose 模板的默认密码必须符合共享新密码策略。"""
    compose_env = (
        Path(__file__).resolve().parents[3] / "deploy/env/django.compose.env"
    )
    values = {}
    for line in compose_env.read_text(encoding="utf-8").splitlines():
        if line and not line.lstrip().startswith("#") and "=" in line:
            key, value = line.split("=", 1)
            values[key] = value

    minimum = int(values["PASSWORD_MIN_LENGTH"])
    maximum = int(values["PASSWORD_MAX_LENGTH"])
    assert 15 <= minimum <= maximum <= 128
    assert validate_new_password(values["DEFAULT_PWD"], minimum, maximum) == values["DEFAULT_PWD"]


def test_resolve_db_conn_max_age_keeps_sqlite_at_zero():
    """SQLite 不使用连接复用，避免开发库文件锁。"""
    assert resolve_db_conn_max_age("django.db.backends.sqlite3", None) == 0
    assert resolve_db_conn_max_age("django.db.backends.sqlite3", 60) == 0


def test_resolve_db_conn_max_age_defaults_and_override_for_server_databases():
    """非 SQLite 默认复用连接并允许环境变量覆写。"""
    assert (
        resolve_db_conn_max_age("django.db.backends.postgresql", None)
        == DEFAULT_DB_CONN_MAX_AGE
    )
    assert resolve_db_conn_max_age("django.db.backends.postgresql", 120) == 120


def test_resolve_db_conn_max_age_rejects_negative_override():
    """负数连接复用时间不是合法配置。"""
    with pytest.raises(ValueError, match="DB_CONN_MAX_AGE"):
        resolve_db_conn_max_age("django.db.backends.postgresql", -1)


def test_validate_production_backends_accepts_redis_backends():
    """Redis 缓存与 Channel Layer 允许在生产环境生效。"""
    caches = build_caches("redis", 6379, "")
    channel_layers = build_channel_layers("redis", 6379, "", "secret")

    validate_production_backends(caches, channel_layers)


def test_validate_production_backends_rejects_local_cache():
    """生产环境不能静默使用 LocMemCache。"""
    caches = {
        "default": {"BACKEND": "django.core.cache.backends.locmem.LocMemCache"}
    }
    channel_layers = {
        "default": {"BACKEND": "channels_redis.core.RedisChannelLayer", "CONFIG": {}}
    }

    with pytest.raises(ImproperlyConfigured, match="LocMemCache"):
        validate_production_backends(caches, channel_layers)


def test_validate_production_backends_rejects_in_memory_channel_layer():
    """生产环境不能静默使用 InMemoryChannelLayer。"""
    caches = build_caches("redis", 6379, "")
    channel_layers = build_channel_layers("", None, "", "secret")

    with pytest.raises(ImproperlyConfigured, match="InMemoryChannelLayer"):
        validate_production_backends(caches, channel_layers)
