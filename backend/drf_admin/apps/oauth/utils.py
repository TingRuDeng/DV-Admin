import re

from django.conf import settings
from django.contrib.auth.backends import ModelBackend

from drf_admin.apps.oauth.login_throttle_policy import trusted_client_ip
from drf_admin.apps.system.models import Users


class UsernameMobileAuthBackend(ModelBackend):
    """ "重写Django原有的验证方法"""

    def authenticate(self, request, username=None, password=None, **kwargs):
        # 增加手机号登录
        try:
            if re.match(r"^1[3-9]\d{9}$", username):
                # 判断是手机号
                user = Users.objects.get(mobile=username)
            else:
                user = Users.objects.get(username=username)
        except Users.DoesNotExist:
            user = None

        # 校验密码
        if user is not None and user.check_password(password):
            return user


def get_request_ip(request):
    """
    获取请求用户IP
    :param request: request请求对象
    :return: ip
    """
    return trusted_client_ip(
        request.META.get("REMOTE_ADDR", ""),
        request.META.get("HTTP_X_FORWARDED_FOR", ""),
        settings.TRUSTED_PROXY_IPS,
    )
