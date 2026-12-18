# -*- coding: utf-8 -*-

import json
import logging
import re
import time
from typing import Any

from django.http import HttpRequest, HttpResponse, JsonResponse
from django.utils.deprecation import MiddlewareMixin
from django.utils.translation import gettext_lazy as _
from django_redis import get_redis_connection
from redis.exceptions import RedisError
from rest_framework import status
from rest_framework.response import Response

from drf_admin.apps.oauth.utils import get_request_ip
from drf_admin.utils.audit import (
    build_request_context,
    get_audit_object,
    serialize_query_params,
)
from drf_admin.utils.request_id import get_request_id

SENSITIVE_KEYWORDS = ["password", "token", "secret", "key", "authorization"]
MAX_LOG_LENGTH = 4096
# 只持久化写操作，避免 GET 轮询淹没审计表
PERSISTED_METHODS = {"POST", "PUT", "PATCH", "DELETE"}
# 前端异常上报只写运行日志，不能污染管理员操作日志表。
CLIENT_ERROR_REPORT_PATH = "/api/v1/system/client-errors/"


def is_client_error_report_path(path) -> bool:
    return str(path or "").rstrip("/") == CLIENT_ERROR_REPORT_PATH.rstrip("/")


def mask_sensitive_data(data: Any, depth: int = 0) -> Any:
    """
    Recursively mask sensitive fields in data structure.
    """
    if depth > 10:
        return "***MAX_DEPTH***"

    if isinstance(data, dict):
        masked = {}
        for k, v in data.items():
            if any(re.search(keyword, k, re.IGNORECASE) for keyword in SENSITIVE_KEYWORDS):
                masked[k] = "******"
            else:
                masked[k] = mask_sensitive_data(v, depth + 1)
        return masked
    elif isinstance(data, (list, tuple)):
        return [mask_sensitive_data(item, depth + 1) for item in data]
    else:
        return data


def summarize_error_response(data: Any, status_code: int) -> str:
    """从统一错误响应中提取适合审计检索的简短摘要。"""
    if isinstance(data, dict):
        for key in ("message", "msg", "errors", "detail", "error"):
            value = data.get(key)
            if value not in (None, "", [], {}):
                return str(value)[:1000]
    if data not in (None, "", [], {}):
        return str(data)[:1000]
    return f"HTTP {status_code}"


class OperationLogMiddleware:
    """
    操作日志记录中间件
    """

    def __init__(self, get_response):
        self.get_response = get_response
        self.operation_logger = logging.getLogger("operation")
        self.query_logger = logging.getLogger("query")

    def __call__(self, request: HttpRequest) -> HttpResponse:
        # 前端异常上报只进入 client_error 日志，完全不进入操作日志文本或数据库。
        if is_client_error_report_path(request.path):
            return self.get_response(request)
        request_body = self._parse_request_body(request)

        if request.method == "GET":
            request_body.update(dict(request.GET))
            logger = self.query_logger
        else:
            request_body.update(dict(request.POST))
            logger = self.operation_logger

        request_body = mask_sensitive_data(request_body)

        start = time.perf_counter()
        response = self.get_response(request)
        execution_time = int((time.perf_counter() - start) * 1000)

        try:
            response_body = self._extract_response_body(response)
            response_body = mask_sensitive_data(response_body)
        except Exception as e:
            logging.error(f"日志敏感信息覆写失败: {e}, 请求URL：{request.path}")
            response_body = {}

        # 结构化上下文必须在 endpoint 返回后构造，才能包含 endpoint 显式登记的对象 ID。
        try:
            request_context = build_request_context(request)
        except Exception as exc:  # noqa: BLE001 - 审计上下文失败不能影响主请求
            logging.error(f"结构化审计上下文构造失败: {exc}, 请求URL：{request.path}")
            request_context = {}

        request_ip = get_request_ip(request)
        request_id = get_request_id() or "-"

        log_info = (
            f"[{request.user}@{request_ip} "
            f"[RequestId: {request_id}] "
            f"[Request: {request.method} {request.path} {self._truncate_log(request_body)}] "
            f"[Response: {response.status_code} {response.reason_phrase} "
            f"{self._truncate_log(response_body)}]]"
        )

        if response.status_code >= 500:
            logger.error(log_info)
        elif response.status_code >= 400:
            logger.warning(log_info)
        else:
            logger.info(log_info)

        self._persist_operation_log(
            request,
            response,
            request_body,
            response_body,
            request_ip,
            request_id,
            execution_time,
            request_context,
        )

        return response

    def _persist_operation_log(
        self,
        request: HttpRequest,
        response: HttpResponse,
        request_body: Any,
        response_body: Any,
        request_ip: str,
        request_id: str,
        execution_time: int,
        request_context: dict,
    ) -> None:
        """将写操作落库到 OperationLog；任何失败都不得影响主请求。"""
        if request.method not in PERSISTED_METHODS:
            return
        if is_client_error_report_path(request.path):
            return
        if not request.path.startswith("/api/"):
            return
        try:
            from drf_admin.apps.system.models import OperationLog

            user = getattr(request, "user", None)
            authenticated = bool(user and getattr(user, "is_authenticated", False))
            user_agent = getattr(request, "user_agent", None)
            browser = getattr(getattr(user_agent, "browser", None), "family", "") or ""
            os_family = getattr(getattr(user_agent, "os", None), "family", "") or ""

            OperationLog.objects.create(
                user_id=getattr(user, "id", None) if authenticated else None,
                username=getattr(user, "username", "") if authenticated else "",
                name=getattr(user, "name", "") if authenticated else "",
                method=request.method,
                path=request.path[:500],
                request_id=request_id[:64],
                object_type=(get_audit_object(request) or {}).get("type", "")[:100],
                object_id=(get_audit_object(request) or {}).get("id", "")[:255],
                query_params=self._truncate_log(serialize_query_params(request.GET)),
                request_context=request_context,
                request_body=self._truncate_log(request_body),
                response_status=response.status_code,
                response_body=(
                    self._truncate_log(response_body) if response.status_code >= 400 else ""
                ),
                ip=(request_ip or "")[:50],
                browser=browser[:100],
                os=os_family[:100],
                execution_time=execution_time,
                status=1 if response.status_code < 400 else 0,
                error_msg=(
                    summarize_error_response(response_body, response.status_code)
                    if response.status_code >= 400
                    else ""
                ),
            )
        except Exception as exc:  # noqa: BLE001  审计落库失败不能影响业务请求
            logging.error(f"操作日志落库失败: {exc}, 请求URL：{request.path}")

    def _parse_request_body(self, request: HttpRequest) -> dict:
        """解析请求体"""
        request_body = {}
        content_type = request.META.get("CONTENT_TYPE", "")
        try:
            if "application/json" in content_type and request.body != b"":
                request_body = json.loads(request.body)
                if not isinstance(request_body, dict):
                    request_body = {}
        except Exception as e:
            logging.error(f"JSON解析请求体失败: {e}，请求url：{request.path}")
        return request_body

    def _extract_response_body(self, response: HttpResponse) -> Any:
        """提取响应体"""
        if hasattr(response, "data"):
            return response.data
        return {}

    def _truncate_log(self, data: Any) -> str:
        """截断日志防止过大"""
        log_str = str(data)
        if len(log_str) > MAX_LOG_LENGTH:
            return log_str[:MAX_LOG_LENGTH] + "...***TRUNCATED***"
        return log_str


class ResponseMiddleware(MiddlewareMixin):
    """
    统一响应格式中间件
    """

    def process_request(self, request):
        pass

    def process_view(self, request, view_func, view_args, view_kwargs):
        pass

    def process_exception(self, request, exception):
        pass

    def process_response(self, request, response):
        if not isinstance(response, Response):
            return response

        content_type = response.get("content-type", "")
        if "application/json" not in content_type:
            return response

        if response.status_code >= 400:
            msg = _("请求失败")
            code = 40000
            detail = None
            data = {}

            if isinstance(response.data, dict):
                # 检查 response.data 的结构
                # 可能是 {'detail': {'code': 'token_not_valid', ...}} 或 {'code': 'token_not_valid', ...}
                detail_data = response.data.get("detail")
                
                if isinstance(detail_data, dict):
                    # 结构是 {'detail': {'code': 'token_not_valid', ...}}
                    error_code = detail_data.get("code")
                else:
                    # 结构是 {'code': 'token_not_valid', ...}
                    error_code = response.data.get("code")
                
                # 将 ErrorDetail 转换为字符串进行比较
                error_code_str = str(error_code) if error_code else None
                
                # Access/Refresh Token 使用不同错误码，避免前端进入错误的恢复分支。
                if error_code_str == "token_not_valid":
                    code = 40001
                    # 直接使用 detail_data 作为 errors，避免多一层嵌套
                    detail = detail_data if isinstance(detail_data, dict) else response.data
                elif error_code_str == "refresh_token_not_valid":
                    code = 40002
                    detail = detail_data if isinstance(detail_data, dict) else response.data
                else:
                    code = 40000
                    detail = response.data.get("detail")
            elif isinstance(response.data, (str, list)):
                detail = str(response.data)

            if response.status_code in {429, 503}:
                code = response.status_code

        elif response.status_code in [200, 201, 202]:
            data = response.data

            if isinstance(data, dict) and set(data.keys()) == {"code", "msg", "errors", "data"}:
                return response

            code = 20000
            msg = _("成功")
            detail = None
        else:
            return response

        response.data = {"msg": msg, "errors": detail, "code": code, "data": data}
        response.content = response.rendered_content
        return response


class IpBlackListMiddleware(MiddlewareMixin):
    """
    IP黑名单校验中间件
    """

    def process_request(self, request):
        if request.path in {"/health", "/health/live", "/health/ready"}:
            return None
        request_ip = get_request_ip(request)
        from django.conf import settings
        from django.core.cache import cache

        redis_host = getattr(settings, "REDIS_HOST", None)
        redis_port = getattr(settings, "REDIS_PORT", None)

        if redis_host and redis_port:
            try:
                conn = get_redis_connection("user_info")
                blocked = conn.sismember("ip_black_list", request_ip)
            except RedisError:
                return JsonResponse({"code": 503, "msg": "访问保护暂不可用，请稍后重试", "data": {}}, status=503)
            if blocked:
                return HttpResponse(
                    _("IP已被拉入黑名单, 请联系管理员"), status=status.HTTP_400_BAD_REQUEST
                )
        else:
            if cache.get(f"ip_black_list:{request_ip}"):
                return HttpResponse(
                    _("IP已被拉入黑名单, 请联系管理员"), status=status.HTTP_400_BAD_REQUEST
                )
