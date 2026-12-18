import re
from collections.abc import Sequence
from datetime import timedelta
from pathlib import Path
from typing import Any

from django.core.exceptions import ImproperlyConfigured

from drf_admin.apps.oauth.oidc_policy import settings_errors
from drf_admin.utils.password_policy import validate_new_password

PRODUCTION_ENVIRONMENTS = frozenset({"pro", "prod", "production"})
MIN_SECRET_KEY_LENGTH = 32
MIN_SECRET_KEY_UNIQUE_CHARS = 8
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
DEFAULT_PWD_PLACEHOLDERS = (
    "replace-with",
    "replace_with",
    "change-me",
    "change_me",
    "changeme",
    "compose-dev-",
)
DEFAULT_DB_CONN_MAX_AGE = 60
CACHE_ALIASES = {
    "default": 0,
    "session": 1,
    "user_info": 2,
    "online_user": 3,
}
LOCAL_CACHE_LOCATIONS = {
    "default": "unique-default",
    "session": "unique-session",
    "user_info": "unique-user_info",
    "online_user": "unique-online_user",
}
LOG_FILE_MAX_BYTES = 1024 * 1024 * 50
LOG_FILE_BACKUP_COUNT = 5


def build_rest_framework_config() -> dict[str, Any]:
    """集中构建 DRF 配置，避免认证、分页和驼峰转换配置散落在 settings.py。"""
    return {
        "EXCEPTION_HANDLER": "drf_admin.utils.exceptions.exception_handler",
        "DEFAULT_PAGINATION_CLASS": "drf_admin.utils.pagination.GlobalPagination",
        "DEFAULT_PERMISSION_CLASSES": (
            "rest_framework.permissions.IsAuthenticated",
            "drf_admin.utils.permissions.RBACPermission",
        ),
        "DEFAULT_AUTHENTICATION_CLASSES": (
            "drf_admin.apps.oauth.authentication.RevocableJWTAuthentication",
        ),
        "DEFAULT_SCHEMA_CLASS": "rest_framework.schemas.coreapi.AutoSchema",
        "DEFAULT_THROTTLE_RATES": {
            "anon": "10/min",
            "client_error": "30/min",
        },
        "DEFAULT_RENDERER_CLASSES": (
            "djangorestframework_camel_case.render.CamelCaseJSONRenderer",
            "djangorestframework_camel_case.render.CamelCaseBrowsableAPIRenderer",
        ),
        "DEFAULT_PARSER_CLASSES": (
            "djangorestframework_camel_case.parser.CamelCaseJSONParser",
            "djangorestframework_camel_case.parser.CamelCaseFormParser",
            "djangorestframework_camel_case.parser.CamelCaseMultiPartParser",
        ),
        "DEFAULT_FILTER_BACKENDS": ("django_filters.rest_framework.DjangoFilterBackend",),
    }


def build_simple_jwt_config(access_minutes: int, refresh_days: int) -> dict[str, Any]:
    """根据环境变量数值构建 JWT 生命周期，保持 refresh token 轮换策略不变。"""
    return {
        "ACCESS_TOKEN_LIFETIME": timedelta(minutes=access_minutes),
        "REFRESH_TOKEN_LIFETIME": timedelta(days=refresh_days),
        "ROTATE_REFRESH_TOKENS": True,
        "BLACKLIST_AFTER_ROTATION": True,
        # 密码哈希变化后，SimpleJWT 自动拒绝旧 access/refresh token。
        "CHECK_REVOKE_TOKEN": True,
    }


def build_base_api(api_version: str) -> str:
    """生成项目 API 前缀，保持版本为空时退回 api/ 的历史行为。"""
    if api_version:
        return f"api/{api_version}/"
    return "api/"


def build_white_list(base_api: str) -> list[str]:
    """按统一 API 前缀构建权限白名单。"""
    return [
        f"/{base_api}oauth/login/",
        f"/{base_api}oauth/logout/",
        f"/{base_api}oauth/info/",
        f"/{base_api}oauth/menus/routes/",
        f"/{base_api}oauth/refresh-token/",
        f"/{base_api}system/users/profile/",
    ]


def is_production_environment(environment: str) -> bool:
    return environment.strip().lower() in PRODUCTION_ENVIRONMENTS


def is_sqlite_database_url(database_url: str) -> bool:
    """识别 SQLite URL；生产启动不接受任何 SQLite 形式。"""
    normalized = database_url.strip().lower()
    return normalized.startswith(("sqlite:", "sqlite3:"))


def validate_production_configuration(
    *,
    debug: bool = False,
    secret_key: str,
    allowed_hosts: Sequence[str],
    database_url: str,
    redis_host: str,
    redis_port: int | None,
    default_pwd: str,
    password_min_length: int = 15,
    password_max_length: int = 128,
    access_revocation_use_locmem: bool = False,
) -> None:
    """生产环境缺少关键配置时拒绝启动，避免静默回落到本地开发依赖。"""
    errors: list[str] = []
    if debug:
        errors.append("生产环境 DEBUG 必须为 false")
    errors.extend(_secret_key_errors(secret_key))
    if not [host for host in allowed_hosts if str(host).strip()]:
        errors.append("ALLOWED_HOSTS 必须显式配置")
    if not database_url.strip():
        errors.append("DATABASE_URL 必须显式配置")
    elif is_sqlite_database_url(database_url):
        errors.append("DATABASE_URL 不能指向 SQLite")
    if not redis_host.strip():
        errors.append("REDIS_HOST 必须显式配置")
    if redis_port is None or redis_port <= 0:
        errors.append("REDIS_PORT 必须显式配置")
    errors.extend(
        _default_pwd_errors(
            default_pwd,
            password_min_length=password_min_length,
            password_max_length=password_max_length,
        )
    )
    if access_revocation_use_locmem:
        errors.append("生产环境不能启用 ACCESS_REVOCATION_USE_LOCMEM")
    if errors:
        raise ImproperlyConfigured("生产环境配置无效：" + "；".join(errors))


def _secret_key_errors(secret_key: str) -> list[str]:
    candidate = secret_key.strip()
    if not candidate:
        return ["SECRET_KEY 必须显式配置"]

    errors: list[str] = []
    if len(candidate) < MIN_SECRET_KEY_LENGTH:
        errors.append(
            f"SECRET_KEY 长度必须至少 {MIN_SECRET_KEY_LENGTH} 个字符"
        )
    normalized = candidate.lower()
    if any(fragment in normalized for fragment in WEAK_SECRET_KEY_FRAGMENTS) or any(
        re.match(pattern, candidate, re.IGNORECASE)
        for pattern in WEAK_SECRET_KEY_PATTERNS
    ):
        errors.append("SECRET_KEY 不能使用模板或弱密钥")
    if len(set(candidate)) < MIN_SECRET_KEY_UNIQUE_CHARS:
        errors.append(
            f"SECRET_KEY 至少需要 {MIN_SECRET_KEY_UNIQUE_CHARS} 种不同字符"
        )
    return errors


def _default_pwd_errors(
    default_pwd: str, *, password_min_length: int, password_max_length: int
) -> list[str]:
    normalized = default_pwd.strip().lower()
    if any(placeholder in normalized for placeholder in DEFAULT_PWD_PLACEHOLDERS):
        return ["DEFAULT_PWD 不能使用模板占位值"]
    try:
        validate_new_password(
            default_pwd,
            min_length=password_min_length,
            max_length=password_max_length,
        )
    except ValueError as exc:
        return [f"DEFAULT_PWD 不符合密码策略：{exc}"]
    return []


def validate_production_backends(
    caches: dict[str, Any], channel_layers: dict[str, Any]
) -> None:
    """生产环境禁止本地内存缓存和内存 Channel Layer 静默生效。"""
    local_cache = "django.core.cache.backends.locmem.LocMemCache"
    if any(config.get("BACKEND") == local_cache for config in caches.values()):
        raise ImproperlyConfigured("生产环境缓存不能回落到 LocMemCache")
    if (
        channel_layers["default"].get("BACKEND")
        == "channels.layers.InMemoryChannelLayer"
    ):
        raise ImproperlyConfigured("生产环境 Channel Layer 不能回落到 InMemoryChannelLayer")


def resolve_db_conn_max_age(
    database_engine: str, configured_value: int | None
) -> int:
    """SQLite 保持零连接复用；其他数据库默认复用连接以降低建连开销。"""
    if "sqlite" in database_engine.lower():
        return 0
    if configured_value is None:
        return DEFAULT_DB_CONN_MAX_AGE
    if configured_value < 0:
        raise ValueError("DB_CONN_MAX_AGE 不能为负数")
    return configured_value


def validate_oidc_startup(
    enabled: bool, issuer: str, client_id: str, redirect_uri: str, environment: str
) -> None:
    """生产环境启用单点登录但配置无效时拒绝启动；非生产环境延迟到请求时报错。"""
    if not enabled or not is_production_environment(environment):
        return
    errors = settings_errors(issuer, client_id, redirect_uri, production=True)
    if errors:
        raise ImproperlyConfigured("单点登录配置无效: " + "，".join(errors))


def build_redis_auth_segment(redis_pwd: str) -> str:
    """按 Django Redis URL 规则构建密码片段，保持空密码不写入认证段。"""
    if redis_pwd:
        return f":{redis_pwd}@"
    return ""


def build_caches(redis_host: str, redis_port: int | None, redis_auth: str) -> dict[str, Any]:
    """根据 Redis 配置构建 Django 缓存，缺少主机或端口时保持本地缓存行为。"""
    if not redis_host or not redis_port:
        return _build_local_caches()

    return {
        alias: _build_redis_cache(redis_host, redis_port, redis_auth, db_index)
        for alias, db_index in CACHE_ALIASES.items()
    }


def build_channel_layers(
    redis_host: str, redis_port: int | None, redis_auth: str, secret_key: str
) -> dict[str, Any]:
    """根据 Redis 配置构建 Channels 层，缺少配置时使用内存层。"""
    if not redis_host or not redis_port:
        return {
            "default": {
                "BACKEND": "channels.layers.InMemoryChannelLayer",
                "CONFIG": {"capacity": 1500, "expiry": 10},
            }
        }

    return {
        "default": {
            "BACKEND": "channels_redis.core.RedisChannelLayer",
            "CONFIG": {
                "hosts": [f"redis://{redis_auth}{redis_host}:{redis_port}/4"],
                "symmetric_encryption_keys": [secret_key],
                "capacity": 1500,
                "expiry": 10,
            },
        }
    }


def build_logging_config(logs_dir: Path) -> dict[str, Any]:
    """构建 Django 日志配置，日志目录由 settings 负责提前创建。"""
    return {
        "version": 1,
        "disable_existing_loggers": False,
        "formatters": _build_log_formatters(),
        "filters": _build_log_filters(),
        "handlers": _build_log_handlers(logs_dir),
        "loggers": _build_loggers(),
    }


def _build_redis_cache(
    redis_host: str, redis_port: int, redis_auth: str, db_index: int
) -> dict[str, Any]:
    return {
        "BACKEND": "django_redis.cache.RedisCache",
        "LOCATION": f"redis://{redis_auth}{redis_host}:{redis_port}/{db_index}",
        "OPTIONS": {
            "CLIENT_CLASS": "django_redis.client.DefaultClient",
            "SOCKET_CONNECT_TIMEOUT": 2,
            "SOCKET_TIMEOUT": 2,
        },
    }


def _build_local_caches() -> dict[str, Any]:
    return {
        alias: {
            "BACKEND": "django.core.cache.backends.locmem.LocMemCache",
            "LOCATION": location,
        }
        for alias, location in LOCAL_CACHE_LOCATIONS.items()
    }


def _build_log_formatters() -> dict[str, Any]:
    return {
        "standard": {
            "format": "[%(asctime)s][%(levelname)s][%(filename)s:%(lineno)d]==>[%(message)s]"
        },
        "simple": {"format": "[%(asctime)s][%(levelname)s]==>[%(message)s]"},
    }


def _build_log_filters() -> dict[str, Any]:
    return {
        "require_debug_true": {
            "()": "django.utils.log.RequireDebugTrue",
        },
    }


def _build_log_handlers(logs_dir: Path) -> dict[str, Any]:
    return {
        "default": _build_rotating_handler(logs_dir, "admin_info.log", "INFO", "standard"),
        "console": {
            "level": "DEBUG",
            "filters": ["require_debug_true"],
            "class": "logging.StreamHandler",
            "formatter": "standard",
        },
        "operation": _build_rotating_handler(
            logs_dir, "admin_operation.log", "INFO", "simple"
        ),
        "query": _build_rotating_handler(logs_dir, "admin_query.log", "INFO", "simple"),
        # error logger 仍为 ERROR；接受 WARNING 是为了让 client_error 上报同时落入 admin_error.log。
        "error": _build_rotating_handler(logs_dir, "admin_error.log", "WARNING", "standard"),
        "client_error_console": {
            "level": "WARNING",
            "class": "logging.StreamHandler",
            "formatter": "standard",
        },
    }


def _build_rotating_handler(
    logs_dir: Path, filename: str, level: str, formatter: str
) -> dict[str, Any]:
    return {
        "level": level,
        "class": "logging.handlers.RotatingFileHandler",
        "filename": str(logs_dir / filename),
        "maxBytes": LOG_FILE_MAX_BYTES,
        "backupCount": LOG_FILE_BACKUP_COUNT,
        "formatter": formatter,
        "encoding": "utf-8",
    }


def _build_loggers() -> dict[str, Any]:
    return {
        "info": {
            "handlers": ["default", "console"],
            "level": "INFO",
            "propagate": True,
        },
        "operation": {
            "handlers": ["operation"],
            "level": "INFO",
            "propagate": True,
        },
        "query": {
            "handlers": ["query", "console"],
            "level": "INFO",
            "propagate": True,
        },
        "error": {
            "handlers": ["error", "console"],
            "level": "ERROR",
            "propagate": True,
        },
        "client_error": {
            "handlers": ["error", "client_error_console"],
            "level": "WARNING",
            "propagate": False,
        },
    }
