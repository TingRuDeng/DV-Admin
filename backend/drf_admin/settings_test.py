# Django 测试配置
# 默认使用 SQLite 内存数据库；真实浏览器 smoke 使用临时文件数据库
import os
import tempfile
from pathlib import Path

# 设置环境变量
os.environ.setdefault('ENVIRONMENT', 'test')

# 现在导入 settings
from drf_admin.settings import *

# 覆盖数据库配置：默认使用 SQLite 内存数据库；设置 TEST_DATABASE_URL 时
# 改用显式提供的 PostgreSQL/MySQL 数据库，复用同一套迁移与测试用例。
test_database_url = os.environ.get("TEST_DATABASE_URL")
if test_database_url:
    import environ

    DATABASES = {"default": environ.Env().db_url_config(test_database_url)}
else:
    DATABASES = {
        "default": {
            "ENGINE": "django.db.backends.sqlite3",
            "NAME": ":memory:",
            "TEST": {
                "NAME": (
                    str(
                        Path(tempfile.gettempdir())
                        / f"dv_admin_django_live_smoke_{os.getpid()}.sqlite3"
                    )
                    if os.environ.get("RUN_REAL_BACKEND_PLAYWRIGHT") == "1"
                    else ":memory:"
                ),
            },
        }
    }

# 关闭调试模式
DEBUG = False

# 单元测试没有独立 Redis 进程，显式启用 LocMem 撤销存储；生产校验会拒绝该开关。
ACCESS_REVOCATION_USE_LOCMEM = True

# 简化权限检查 - 测试时允许所有请求
REST_FRAMEWORK["DEFAULT_PERMISSION_CLASSES"] = [
    "rest_framework.permissions.AllowAny",
]
# 测试运行器
TEST_RUNNER = "django.test.runner.DiscoverRunner"

# 简化密码哈希（加快测试速度）
PASSWORD_HASHERS = [
    "django.contrib.auth.hashers.MD5PasswordHasher",
]
