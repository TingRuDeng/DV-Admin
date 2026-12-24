"""drf_admin URL Configuration

The `urlpatterns` list routes URLs to views. For more information please see:
    https://docs.djangoproject.com/en/2.2/topics/http/urls/
Examples:
Function views
    1. Add an import:  from my_app import views
    2. Add a URL to urlpatterns:  path('', views.home, name='home')
Class-based views
    1. Add an import:  from other_app.views import Home
    2. Add a URL to urlpatterns:  path('', Home.as_view(), name='home')
Including another URLconf
    1. Import the include() function: from django.urls import include, path
    2. Add a URL to urlpatterns:  path('blog/', include('blog.urls'))
"""
from django.conf import settings
from django.conf.urls.static import static
from django.urls import include, path

from drf_admin.apps.system.views.health import health_check, liveness_check, readiness_check
from drf_admin.settings import env

base_api = settings.BASE_API

urlpatterns = [
    path('health', health_check, name='health'),
    path('health/', health_check, name='health-slash'),
    path('health/live', liveness_check, name='health-live'),
    path('health/live/', liveness_check, name='health-live-slash'),
    path('health/ready', readiness_check, name='health-ready'),
    path('health/ready/', readiness_check, name='health-ready-slash'),
    # 加载项目模块
    path(f'{base_api}oauth/', include('drf_admin.apps.oauth.urls')),  # 用户鉴权模块
    path(f'{base_api}system/', include('drf_admin.apps.system.urls')),  # 系统管理模块
    path(f'{base_api}information/', include('drf_admin.apps.information.urls')),  # 个人中心模块
    path(f'{base_api}files/', include('drf_admin.apps.files.urls')),  # 通用文件模块
]

EXTRA_ROUTES = [path(f'{base_api}{route}/', include(f'drf_admin.apps.{route}.urls')) for route in env.list('EXTRA_INSTALLED_APPS', default=[])]

# 添加额外的路由到 urlpatterns
urlpatterns.extend(EXTRA_ROUTES)

urlpatterns += static(settings.MEDIA_URL, document_root=settings.MEDIA_ROOT)
