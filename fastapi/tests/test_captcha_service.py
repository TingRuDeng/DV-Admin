"""
验证码服务测试
测试 CaptchaService 的所有方法
"""
import asyncio

import pytest
from redis.asyncio import Redis

from app.services.captcha_cache import RedisCaptchaCache
from app.services.captcha_service import CaptchaService, MemoryCaptchaCache, get_captcha_service


class TestCaptchaService:
    """测试验证码服务"""

    @pytest.mark.asyncio
    async def test_generate_captcha(self, db):
        """测试生成验证码"""
        service = get_captcha_service()
        key, base64_image = await service.create()

        assert key is not None
        assert base64_image is not None
        assert isinstance(key, str)
        assert isinstance(base64_image, str)
        assert len(key) > 0
        assert len(base64_image) > 0

    @pytest.mark.asyncio
    async def test_verify_captcha_wrong(self, db):
        """测试验证错误的验证码"""
        service = get_captcha_service()
        # 生成验证码
        key, _ = await service.create()

        # 验证错误的答案
        result = await service.verify(key, "wrong_answer")
        assert result is False

    @pytest.mark.asyncio
    async def test_verify_captcha_expired(self, db):
        """测试验证过期的验证码"""
        service = get_captcha_service()
        # 使用不存在的 key
        result = await service.verify("nonexistent_key", "any_answer")
        assert result is False

    @pytest.mark.asyncio
    async def test_generate_multiple_captchas(self, db):
        """测试生成多个验证码"""
        service = get_captcha_service()
        keys = set()
        for _ in range(5):
            key, _ = await service.create()
            keys.add(key)

        # 每个验证码的 key 应该是唯一的
        assert len(keys) == 5

    @pytest.mark.asyncio
    async def test_verify_captcha_is_case_insensitive_and_one_time(self):
        """测试验证码大小写不敏感，且默认验证后删除。"""
        cache = MemoryCaptchaCache()
        service = CaptchaService(cache)

        await cache.set("case-key", "AbC1", 60)

        assert await service.verify("case-key", "abc1") is True
        assert await cache.get("case-key") is None

    @pytest.mark.asyncio
    async def test_verify_captcha_can_keep_code_when_delete_disabled(self):
        """测试关闭删除开关时，验证码验证后仍保留。"""
        cache = MemoryCaptchaCache()
        service = CaptchaService(cache)

        await cache.set("keep-key", "1234", 60)

        assert await service.verify("keep-key", "1234", delete=False) is True
        assert await cache.get("keep-key") == "1234"

    @pytest.mark.asyncio
    async def test_memory_cache_removes_expired_code(self):
        """测试内存缓存会拒绝并删除过期验证码。"""
        cache = MemoryCaptchaCache()

        await cache.set("expired-key", "1234", -1)

        assert await cache.get("expired-key") is None
        assert "expired-key" not in cache._cache

    @pytest.mark.asyncio
    async def test_memory_cache_concurrent_consume_only_succeeds_once(self):
        """并发消费同一验证码时严格只有一次返回 True。"""
        cache = MemoryCaptchaCache()
        service = CaptchaService(cache)
        await cache.set("concurrent-key", "1234", 60)

        results = await asyncio.gather(
            *(service.verify("concurrent-key", "1234") for _ in range(10))
        )

        assert results.count(True) == 1
        assert results.count(False) == 9

    @pytest.mark.asyncio
    async def test_redis_cache_concurrent_consume_only_succeeds_once(self, login_redis_server):
        """真实 Redis 下 Lua 原子消费同样只允许一次成功。"""
        cache = RedisCaptchaCache(login_redis_server.url)
        service = CaptchaService(cache)
        await cache.set("redis-concurrent-key", "5678", 60)

        results = await asyncio.gather(
            *(service.verify("redis-concurrent-key", "5678") for _ in range(10))
        )

        assert results.count(True) == 1
        assert results.count(False) == 9

        client = Redis.from_url(login_redis_server.url, decode_responses=True)
        try:
            assert await client.get("captcha:redis-concurrent-key") is None
        finally:
            await client.aclose()
            await cache._redis.aclose()
