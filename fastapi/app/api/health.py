"""
健康检查路由模块

提供服务健康检查、就绪检查和存活检查端点。
"""

import inspect
from datetime import datetime
from typing import Any

from fastapi import APIRouter, Response, status
from loguru import logger
from pydantic import BaseModel
from tortoise import Tortoise

from app.core.config import settings

router = APIRouter(tags=["健康检查"])


class HealthResponse(BaseModel):
    """健康检查响应模型"""

    status: str
    version: str
    timestamp: str
    app_name: str
    environment: str


class ReadyResponse(BaseModel):
    """就绪检查响应模型"""

    status: str
    version: str
    timestamp: str
    checks: dict[str, Any]


class LiveResponse(BaseModel):
    """存活检查响应模型"""

    status: str
    timestamp: str


def database_type() -> str:
    """按实际驱动上报数据库类型，避免把 PostgreSQL 误报为 MySQL。"""
    if settings.is_sqlite:
        return "sqlite"
    if settings.is_postgres:
        return "postgresql"
    return "mysql"


async def check_database() -> dict[str, Any]:
    """
    检查数据库连接状态

    Returns:
        包含数据库状态信息的字典
    """
    try:
        # 使用 Tortoise ORM 执行简单查询测试连接
        conn = Tortoise.get_connection("default")
        await conn.execute_query("SELECT 1")

        return {
            "status": "healthy",
            "type": database_type(),
            "message": "数据库连接正常",
        }
    except Exception as e:
        logger.error(f"数据库连接检查失败: {e}")
        return {
            "status": "unhealthy",
            "type": database_type(),
            "message": "数据库连接不可用",
        }


async def check_redis() -> dict[str, Any] | None:
    """
    检查 Redis 连接状态

    Returns:
        包含 Redis 状态信息的字典，如果未配置则返回 None
    """
    if not settings.redis_url:
        return {
            "status": "not_configured",
            "message": "Redis 未配置",
        }

    client = None
    try:
        # 尝试导入 Redis 客户端
        import redis.asyncio as redis

        # 创建 Redis 客户端
        client = redis.from_url(
            settings.redis_url,
            password=settings.redis_password,
            encoding="utf-8",
            decode_responses=True,
            socket_connect_timeout=2,
            socket_timeout=2,
        )

        # Redis 新旧类型标注存在差异，运行时只等待真正的异步结果。
        ping_result = client.ping()
        if inspect.isawaitable(ping_result):
            await ping_result

        return {
            "status": "healthy",
            "message": "Redis 连接正常",
        }
    except ImportError:
        return {
            "status": "unavailable",
            "message": "Redis 库未安装",
        }
    except Exception as e:
        logger.error(f"Redis 连接检查失败: {e}")
        return {
            "status": "unhealthy",
            "message": "Redis 连接不可用",
        }
    finally:
        if client is not None:
            await client.aclose()


@router.get(
    "/health",
    response_model=HealthResponse,
    status_code=status.HTTP_200_OK,
    summary="基本健康检查",
    description="返回服务基本健康状态信息",
)
async def health_check() -> HealthResponse:
    """
    基本健康检查端点

    返回服务的基本健康状态，包括版本号和环境信息。
    此端点用于快速检查服务是否运行。
    """
    return HealthResponse(
        status="healthy",
        version=settings.version,
        timestamp=datetime.utcnow().isoformat() + "Z",
        app_name=settings.app_name,
        environment=settings.app_env,
    )


@router.get(
    "/health/ready",
    response_model=ReadyResponse,
    status_code=status.HTTP_200_OK,
    summary="就绪检查",
    description="检查服务是否已准备好接收请求（包括数据库、Redis 等依赖）",
)
async def readiness_check(response: Response) -> ReadyResponse:
    """
    就绪检查端点

    检查服务是否已准备好接收请求，包括：
    - 数据库连接状态
    - Redis 连接状态（如果配置了）

    如果所有关键依赖都正常，返回 200 状态码。
    如果有关键依赖失败，返回 503 状态码。
    """
    checks: dict[str, Any] = {}

    # 检查数据库
    db_status = await check_database()
    checks["database"] = db_status

    # 检查 Redis
    redis_status = await check_redis()
    if redis_status:
        checks["redis"] = redis_status

    # 判断整体状态
    # 数据库是关键依赖，必须健康
    all_healthy = db_status["status"] == "healthy"

    if settings.is_production:
        all_healthy = all_healthy and bool(redis_status and redis_status["status"] == "healthy")
    elif redis_status and redis_status["status"] == "unhealthy":
        all_healthy = False

    overall_status = "ready" if all_healthy else "not_ready"
    response.status_code = status.HTTP_200_OK if all_healthy else status.HTTP_503_SERVICE_UNAVAILABLE

    return ReadyResponse(
        status=overall_status,
        version=settings.version,
        timestamp=datetime.utcnow().isoformat() + "Z",
        checks=checks,
    )


@router.get(
    "/health/live",
    response_model=LiveResponse,
    status_code=status.HTTP_200_OK,
    summary="存活检查",
    description="检查服务进程是否存活",
)
async def liveness_check() -> LiveResponse:
    """
    存活检查端点

    检查服务进程是否存活。
    如果此端点返回 200，说明服务正在运行。
    此端点用于 Kubernetes 等容器编排系统的存活探针。
    """
    return LiveResponse(
        status="alive",
        timestamp=datetime.utcnow().isoformat() + "Z",
    )
