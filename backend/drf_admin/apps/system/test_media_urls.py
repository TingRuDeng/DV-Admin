"""媒体路由注册测试。"""

from importlib import reload

from django.test import override_settings

import drf_admin.urls


@override_settings(DEBUG=True)
def test_media_urls_registered_when_debug():
    """开发环境注册媒体路由。"""
    urls = reload(drf_admin.urls)
    try:
        patterns = [str(pattern.pattern) for pattern in urls.urlpatterns]
        assert any("media/" in pattern for pattern in patterns)
    finally:
        reload(drf_admin.urls)
