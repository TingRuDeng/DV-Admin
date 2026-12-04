"""测试数据库生命周期夹具。"""

import asyncio
import os
import uuid
from pathlib import Path
from tempfile import gettempdir

import pytest_asyncio
from tortoise import Tortoise
from tortoise.exceptions import ConfigurationError

TEST_DATABASE_URL = os.environ.get("TEST_DATABASE_URL", "")
TEST_DB_PATH = Path(gettempdir()) / f"dv_admin_fastapi_test_{uuid.uuid4().hex}.sqlite3"


def _database_config() -> dict:
    """默认使用 SQLite；显式设置 TEST_DATABASE_URL 时切到真实数据库。"""
    if TEST_DATABASE_URL:
        from app.core.config import Settings

        test_settings = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY=os.environ.get("SECRET_KEY", "test-secret-key"),
            DEFAULT_PASSWORD=os.environ.get(
                "DEFAULT_PASSWORD", "Test-only initial passphrase"
            ),
            DATABASE_URL=TEST_DATABASE_URL,
        )
        return test_settings.tortoise_orm_config

    return {
        "connections": {
            "default": {
                "engine": "tortoise.backends.sqlite",
                "credentials": {"file_path": str(TEST_DB_PATH)},
            }
        },
        "apps": {
            "models": {
                "models": [
                    "app.db.models.oauth",
                    "app.db.models.system",
                ],
                "default_connection": "default",
            }
        },
        "use_tz": False,
        "timezone": "Asia/Shanghai",
    }


async def ensure_test_db_initialized() -> None:
    """确保测试数据库上下文可用。"""
    try:
        Tortoise.get_connection("default")
        return
    except (ConfigurationError, RuntimeError):
        pass

    await Tortoise.init(config=_database_config(), _enable_global_fallback=True)

    if TEST_DATABASE_URL or not TEST_DB_PATH.exists():
        await Tortoise.generate_schemas()

    from app.core.cache import cache_service

    await cache_service.init()


async def reset_test_db_state() -> None:
    """清空测试库中的业务表，并重置缓存。"""
    connection = Tortoise.get_connection("default")
    if TEST_DATABASE_URL:
        tables = await connection.execute_query_dict(
            "SELECT tablename FROM pg_tables WHERE schemaname = 'public'"
        )
        statements = [
            f'TRUNCATE TABLE "{row["tablename"]}" RESTART IDENTITY CASCADE;'
            for row in tables
        ]
        for statement in statements:
            await connection.execute_script(statement)
    else:
        tables = await connection.execute_query_dict(
            """
            SELECT name
            FROM sqlite_master
            WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
            """
        )
        table_names = [row["name"] for row in tables]

        statements = ["PRAGMA foreign_keys=OFF;"]
        statements.extend(f'DELETE FROM "{table_name}";' for table_name in table_names)

        sqlite_sequence = await connection.execute_query_dict(
            "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'sqlite_sequence'"
        )
        if sqlite_sequence:
            statements.append("DELETE FROM sqlite_sequence;")

        statements.append("PRAGMA foreign_keys=ON;")
        await connection.execute_script("\n".join(statements))

    from app.core.cache import cache_service
    from app.core.redis import redis_manager
    from app.services.token_blacklist import token_blacklist_service
    from app.services.token_blacklist_memory import TokenBlacklistMemoryStore

    await cache_service._memory_cache.clear()
    cache_service._redis_cache._redis = None
    cache_service._backend = cache_service._memory_cache
    cache_service._use_redis = False
    redis_manager._client = None
    redis_manager._pool = None
    token_blacklist_service._redis = None
    token_blacklist_service._memory_store = TokenBlacklistMemoryStore()


@pytest_asyncio.fixture(scope="session", autouse=True)
async def init_test_db():
    """初始化测试数据库，并在会话结束后清理临时库。"""
    if TEST_DB_PATH.exists():
        TEST_DB_PATH.unlink()
    await ensure_test_db_initialized()

    yield

    await Tortoise.close_connections()
    if TEST_DB_PATH.exists():
        TEST_DB_PATH.unlink()


@pytest_asyncio.fixture(scope="session")
async def session_loop():
    """复用当前 pytest-asyncio 会话事件循环。"""
    return asyncio.get_running_loop()


@pytest_asyncio.fixture(scope="function")
async def db():
    """确保函数级测试始终能拿到干净的数据库上下文。"""
    await ensure_test_db_initialized()
    await reset_test_db_state()
    yield
