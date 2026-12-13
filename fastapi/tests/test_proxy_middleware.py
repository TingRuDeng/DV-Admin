"""受信代理协议还原与 Host 白名单回归测试。"""

from io import BytesIO

import pytest
from fastapi import FastAPI, Request
from starlette.testclient import TestClient
from starlette.websockets import WebSocketDisconnect

from app.core.config import Settings, settings
from app.middleware.proxy import (
    TrustedForwardedProtoMiddleware,
    TrustedHostMiddleware,
)

PRODUCTION_SECRET_KEY = (
    "proxy-production-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
)
VALID_DEFAULT_PASSWORD = "Proxy production default passphrase 2026"
PRODUCTION_DATABASE_URL = "postgresql://user:pass@postgres:5432/dv_admin"


def _host_client(monkeypatch, allowed_hosts: str) -> TestClient:
    monkeypatch.setattr(settings, "allowed_hosts_str", allowed_hosts)
    app = FastAPI()
    app.add_middleware(TrustedHostMiddleware)

    @app.get("/")
    def root():
        return {"ok": True}

    @app.websocket("/ws")
    async def websocket_endpoint(websocket):
        await websocket.accept()

    return TestClient(app, client=("127.0.0.1", 50000))


def _scheme_client(monkeypatch, trusted_proxy_ips: str, client_address: tuple[str, int]):
    monkeypatch.setattr(settings, "trusted_proxy_ips", trusted_proxy_ips)
    app = FastAPI()
    app.add_middleware(TrustedForwardedProtoMiddleware)

    @app.post("/api/v1/files/")
    def files(request: Request):
        return {
            "scheme": request.scope["scheme"],
            "base_url": str(request.base_url),
        }

    return TestClient(app, client=client_address)


class TestAllowedHostsConfiguration:
    def test_default_non_production_adds_testserver(self, monkeypatch):
        monkeypatch.delenv("ALLOWED_HOSTS", raising=False)
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY=PRODUCTION_SECRET_KEY,
            DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
        )

        assert configured.allowed_hosts == ["localhost", "127.0.0.1", "testserver"]

    def test_explicit_allowed_hosts_does_not_add_testserver(self):
        configured = Settings(
            _env_file=None,
            APP_ENV="testing",
            SECRET_KEY=PRODUCTION_SECRET_KEY,
            DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
            ALLOWED_HOSTS="API.Example.com, [::1]",
        )

        assert configured.allowed_hosts == ["api.example.com", "[::1]"]

    def test_production_rejects_empty_allowed_hosts(self):
        with pytest.raises(ValueError, match="ALLOWED_HOSTS"):
            Settings(
                _env_file=None,
                APP_ENV="production",
                DEBUG=False,
                SECRET_KEY=PRODUCTION_SECRET_KEY,
                DEFAULT_PASSWORD=VALID_DEFAULT_PASSWORD,
                DATABASE_URL=PRODUCTION_DATABASE_URL,
                ALLOWED_HOSTS=" , ",
            )


class TestTrustedHostMiddleware:
    def test_exact_and_subdomain_hosts_are_allowed(self, monkeypatch):
        client = _host_client(monkeypatch, "api.example.com,.example.com")

        assert client.get("/", headers={"Host": "api.example.com"}).status_code == 200
        assert (
            client.get("/", headers={"Host": "deep.api.example.com"}).status_code
            == 200
        )
        assert (
            client.get("/", headers={"Host": "*.example.com"}).status_code
            == 400
        )

    def test_wildcard_subdomain_and_case_are_allowed(self, monkeypatch):
        client = _host_client(monkeypatch, "*.example.com")

        response = client.get("/", headers={"Host": "API.Example.COM.:8443"})

        assert response.status_code == 200

    def test_ipv6_with_port_is_allowed(self, monkeypatch):
        client = _host_client(monkeypatch, "[::1]")

        response = client.get("/", headers={"Host": "[::1]:8088"})

        assert response.status_code == 200

    def test_wildcard_allows_any_host(self, monkeypatch):
        client = _host_client(monkeypatch, "*")

        assert client.get("/", headers={"Host": "anything.invalid"}).status_code == 200

    @pytest.mark.parametrize(
        "host",
        [
            "evil.example.invalid",
            "user@example.com",
            "api.example.com:99999",
            "api.example.com:abc",
            "api.example.com bad",
            "api.example.com/path",
            "api.example.com\\path",
            "",
        ],
    )
    def test_invalid_hosts_are_rejected(self, monkeypatch, host):
        client = _host_client(monkeypatch, "api.example.com")

        response = client.get("/", headers={"Host": host})

        assert response.status_code == 400
        assert response.text == "Invalid host header"

    def test_multiple_host_headers_are_rejected(self, monkeypatch):
        client = _host_client(monkeypatch, "api.example.com")

        response = client.get(
            "/",
            headers=[("Host", "api.example.com"), ("Host", "evil.example.invalid")],
        )

        assert response.status_code == 400

    def test_invalid_websocket_host_closes_with_policy_violation(self, monkeypatch):
        client = _host_client(monkeypatch, "api.example.com")

        with pytest.raises(WebSocketDisconnect) as failure:
            with client.websocket_connect("/ws", headers={"Host": "evil.invalid"}):
                pass

        assert failure.value.code == 1008


class TestTrustedForwardedProtoMiddleware:
    def test_trusted_proxy_sets_https_scheme_and_base_url(self, monkeypatch):
        client = _scheme_client(
            monkeypatch, "127.0.0.1/32", ("127.0.0.1", 50000)
        )

        response = client.post(
            "/api/v1/files/", headers={"X-Forwarded-Proto": "https"}
        )

        assert response.status_code == 200
        assert response.json()["scheme"] == "https"
        assert response.json()["base_url"] == "https://testserver/"

    def test_untrusted_client_keeps_original_scheme(self, monkeypatch):
        client = _scheme_client(
            monkeypatch, "10.0.0.0/8", ("192.0.2.10", 50000)
        )

        response = client.post(
            "/api/v1/files/", headers={"X-Forwarded-Proto": "https"}
        )

        assert response.json()["scheme"] == "http"

    def test_unconfigured_trusted_proxies_keep_original_scheme(self, monkeypatch):
        client = _scheme_client(monkeypatch, "", ("127.0.0.1", 50000))

        response = client.post(
            "/api/v1/files/", headers={"X-Forwarded-Proto": "https"}
        )

        assert response.json()["scheme"] == "http"

    def test_invalid_protocol_is_ignored(self, monkeypatch):
        client = _scheme_client(
            monkeypatch, "127.0.0.1/32", ("127.0.0.1", 50000)
        )

        response = client.post(
            "/api/v1/files/", headers={"X-Forwarded-Proto": "ftp"}
        )

        assert response.json()["scheme"] == "http"

    def test_first_forwarded_protocol_segment_is_used(self, monkeypatch):
        client = _scheme_client(
            monkeypatch, "127.0.0.1/32", ("127.0.0.1", 50000)
        )

        response = client.post(
            "/api/v1/files/", headers={"X-Forwarded-Proto": "https, http"}
        )

        assert response.json()["scheme"] == "https"


def test_trusted_forwarded_proto_on_real_file_upload(
    trusted_proxy_client, test_user_with_role, monkeypatch
):
    """真实上传接口在受信代理下返回 https 绝对 URL。"""
    monkeypatch.setattr(settings, "allowed_hosts_str", "testserver")
    login = trusted_proxy_client.post(
        "/api/v1/oauth/login/",
        json={
            "username": test_user_with_role["username"],
            "password": test_user_with_role["password"],
        },
    )
    token = login.json()["data"]["accessToken"]
    response = trusted_proxy_client.post(
        "/api/v1/files/",
        files={"file": ("test.txt", BytesIO(b"content"), "text/plain")},
        headers={
            "Authorization": f"Bearer {token}",
            "X-Forwarded-Proto": "https",
        },
    )

    assert response.status_code == 200
    assert response.json()["data"]["url"].startswith("https://testserver/media/")


def test_untrusted_forwarded_proto_on_real_file_upload(
    trusted_proxy_client, test_user_with_role, monkeypatch
):
    """非受信来源伪造协议头时真实上传接口仍返回 http URL。"""
    monkeypatch.setattr(settings, "allowed_hosts_str", "testserver")
    monkeypatch.setattr(settings, "trusted_proxy_ips", "10.0.0.0/8")
    login = trusted_proxy_client.post(
        "/api/v1/oauth/login/",
        json={
            "username": test_user_with_role["username"],
            "password": test_user_with_role["password"],
        },
    )
    token = login.json()["data"]["accessToken"]
    response = trusted_proxy_client.post(
        "/api/v1/files/",
        files={"file": ("test.txt", BytesIO(b"content"), "text/plain")},
        headers={
            "Authorization": f"Bearer {token}",
            "X-Forwarded-Proto": "https",
        },
    )

    assert response.status_code == 200
    assert response.json()["data"]["url"].startswith("http://testserver/media/")
