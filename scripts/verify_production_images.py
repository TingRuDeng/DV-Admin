"""Build and exercise the shipped images against disposable services, never host data."""

from __future__ import annotations

import argparse
import io
import json
import os
import subprocess
import tarfile
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

from production_media_probe import assert_media_read, upload_media

ROOT = Path(__file__).resolve().parents[1]
POSTGRES_IMAGE = "postgres:16-alpine"
FRONTEND_IMAGE = "dv-admin-frontend:audit"
POSTGRES_DB = "dv_admin"
POSTGRES_USER = "dv_admin"
ECHO_SERVER = """
import json
from http.server import BaseHTTPRequestHandler, HTTPServer


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        payload = json.dumps(dict(self.headers)).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *args):
        pass


HTTPServer(("0.0.0.0", 8000), Handler).serve_forever()
"""


def docker(*args: str, check: bool = True, timeout: int | None = None) -> str:
    if timeout is None:
        timeout = 1800 if args[0] in {"build", "pull"} else 300 if args[0] == "run" else 90
    try:
        result = subprocess.run(
            ["docker", *args], text=True, capture_output=True, timeout=timeout
        )
    except subprocess.TimeoutExpired:
        if check:
            raise
        return ""
    if check and result.returncode:
        raise RuntimeError(
            f"docker {args[0]} failed: {result.stderr[-5000:]} {result.stdout[-5000:]}"
        )
    return result.stdout.strip()


def wait_status(url: str, expected: int, timeout: int = 90) -> None:
    deadline = time.monotonic() + timeout
    status = None
    while time.monotonic() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=5) as response:
                status = response.status
        except urllib.error.HTTPError as error:
            status = error.code
        except (OSError, TimeoutError):
            status = None
        if status == expected:
            return
        time.sleep(0.5)
    raise AssertionError(f"{url}: expected {expected}, last status {status}")


def read_response(url: str, headers: dict[str, str] | None = None) -> tuple[int, bytes]:
    request = urllib.request.Request(url, headers=headers or {})
    try:
        with urllib.request.urlopen(request, timeout=10) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as error:
        return error.code, error.read()


def wait_postgres(container: str) -> None:
    deadline = time.monotonic() + 120
    while time.monotonic() < deadline:
        result = subprocess.run(
            ["docker", "exec", container, "pg_isready", "-U", POSTGRES_USER, "-d", POSTGRES_DB],
            capture_output=True,
            text=True,
        )
        if result.returncode == 0:
            return
        time.sleep(0.5)
    raise AssertionError("PostgreSQL 16 did not become ready")


def wait_redis(container: str) -> None:
    deadline = time.monotonic() + 60
    while time.monotonic() < deadline:
        result = subprocess.run(
            ["docker", "exec", container, "redis-cli", "ping"],
            capture_output=True,
            text=True,
        )
        if result.returncode == 0 and "PONG" in result.stdout:
            return
        time.sleep(0.5)
    raise AssertionError("Redis did not become ready")


def compose_environment() -> dict[str, str]:
    ignored = {"DATABASE_URL", "POSTGRES_DB", "POSTGRES_USER", "POSTGRES_PASSWORD"}
    environment = {key: value for key, value in os.environ.items() if key not in ignored}
    environment.update(
        {
            "SECRET_KEY": "isolated-compose-config-check-key-0123456789abcdef",
            "DEFAULT_PWD": "Isolated config passphrase",
            "DEFAULT_PASSWORD": "Isolated config passphrase",
            "POSTGRES_PASSWORD": "isolated-config-check-password",
        }
    )
    return environment


def verify_compose_configuration(backend: str) -> dict:
    variant = "django" if backend == "backend" else "go" if backend == "go" else "fastapi"
    config = subprocess.run(
        [
            "docker",
            "compose",
            *(["--profile", "ops"] if backend in {"backend", "go"} else []),
            "-f",
            str(ROOT / "deploy/compose.production.yml"),
            "-f",
            str(ROOT / f"deploy/compose.{variant}.yml"),
            "config",
            "--format",
            "json",
        ],
        env=compose_environment(),
        text=True,
        capture_output=True,
        check=True,
        timeout=60,
    )
    services = json.loads(config.stdout)["services"]

    assert services["postgres"]["image"] == POSTGRES_IMAGE
    for name in ("postgres", "redis", "api"):
        assert not services[name].get("ports"), f"{name} must not publish host ports"
    assert any(
        volume["target"] == "/data/media" and volume.get("read_only")
        for volume in services["nginx"]["volumes"]
    )
    assert any(
        volume["target"] == "/data/media" and not volume.get("read_only")
        for volume in services["api"]["volumes"]
    )
    assert (
        services["api"]["depends_on"]["migrate"]["condition"]
        == "service_completed_successfully"
    )
    assert services["api"]["depends_on"]["postgres"]["condition"] == "service_healthy"
    assert services["api"]["depends_on"]["redis"]["condition"] == "service_healthy"
    assert services["migrate"]["depends_on"]["postgres"]["condition"] == "service_healthy"
    assert services["nginx"]["depends_on"]["api"]["condition"] == "service_healthy"
    assert services["nginx"]["build"]["dockerfile"] == "deploy/frontend/Dockerfile"
    assert services["nginx"]["environment"]["TRUSTED_PROXY_CIDRS"] == ""
    assert services["api"]["environment"].get("ALLOWED_HOSTS")
    assert "postgres:5432" in services["api"]["environment"]["DATABASE_URL"]
    if backend == "backend":
        init_data = services["init-data"]
        assert init_data["profiles"] == ["ops"]
        assert init_data["restart"] == "no"
        assert "bootstrap_seed" in init_data["command"]
        assert services["api"]["environment"]["ENVIRONMENT"] == "pro"
    elif backend == "go":
        api_environment = services["api"]["environment"]
        assert api_environment["PORT"] == "8000"
        assert api_environment["APP_ENV"] == "production"
        assert api_environment["DEBUG"] == "false"
        assert api_environment["MEDIA_ROOT"] == "/data/media"
        for key in (
            "ALLOWED_HOSTS",
            "CORS_ALLOWED_ORIGINS",
            "DATABASE_URL",
            "REDIS_URL",
            "REDIS_PASSWORD",
            "SECRET_KEY",
            "DEFAULT_PASSWORD",
            "TRUSTED_PROXY_IPS",
            "MAX_UPLOAD_SIZE",
            "CAPTCHA_ENABLED",
            "OIDC_ENABLED",
            "OIDC_ISSUER",
            "OIDC_CLIENT_ID",
            "OIDC_CLIENT_SECRET",
            "OIDC_REDIRECT_URI",
        ):
            assert key in api_environment, f"go api missing environment {key}"
        assert api_environment["ALLOWED_HOSTS"]
        assert services["api"]["command"] == ["/app/server", "serve"]
        assert services["api"]["build"]["context"].endswith("go-backend")
        assert services["api"]["build"]["dockerfile"] == "Dockerfile"
        assert services["migrate"]["command"] == ["/app/server", "migrate"]
        assert set(services["migrate"]["environment"]) == {"DATABASE_URL"}
        seed = services["seed"]
        assert seed["profiles"] == ["ops"]
        assert seed["restart"] == "no"
        assert seed["command"] == ["/app/server", "seed"]
        assert seed["depends_on"]["migrate"]["condition"] == "service_completed_successfully"
        assert seed["depends_on"]["postgres"]["condition"] == "service_healthy"
    else:
        assert services["api"]["environment"]["APP_ENV"] == "production"
        assert "tortoise" in services["migrate"]["command"]
    return services


def inspect_image(backend: str, image: str, build: bool) -> dict:
    versions = json.loads((ROOT / "deploy/runtime-versions.json").read_text())
    if backend == "go":
        dockerfile = ROOT / "go-backend/Dockerfile"
        context = ROOT / "go-backend"
        if build:
            print(f"Building {image}", flush=True)
            docker("build", "-f", str(dockerfile), "-t", image, str(context))
        inspect = json.loads(docker("image", "inspect", image))[0]
        inspect_go_image(image, inspect)
        return inspect
    if build:
        print(f"Building {image}", flush=True)
        docker(
            "build",
            "-f",
            str(ROOT / backend / "docker/Dockerfile"),
            "-t",
            image,
            str(ROOT / backend),
        )
    inspect = json.loads(docker("image", "inspect", image))[0]
    assert inspect["Config"]["User"] == "10001:10001"
    package = "app.core" if backend == "fastapi" else "drf_admin.utils"
    distribution = "dv-admin-fastapi" if backend == "fastapi" else "backend"
    probe = (
        "import os,sys,json,importlib.util; from importlib import metadata; "
        "assert os.getuid()==10001; assert sys.version_info[:2]==(3,11); "
        "assert importlib.util.find_spec('pytest') is None; "
        "assert importlib.util.find_spec('ruff') is None; "
        f"d=metadata.distribution('{distribution}'); "
        "assert not json.loads(d.read_text('direct_url.json')).get('dir_info',{}).get('editable'); "
        f"assert d.locate_file('{package.replace('.', '/')}/data/common-passwords.txt').is_file(); "
        f"assert d.locate_file('{package.replace('.', '/')}/data/LICENSE.seclists').is_file(); "
        "print('non-root, Python 3.11, noneditable wheel, no dev tools, packaged password data: OK')"
    )
    try:
        assert (
            docker(
                "run",
                "--rm",
                "--name",
                f"{image.split(':')[0]}-version",
                image,
                "uv",
                "--version",
            ).split()[1]
            == versions["uv_version"]
        )
        print(
            docker(
                "run",
                "--rm",
                "--name",
                f"{image.split(':')[0]}-wheel",
                "--workdir",
                "/tmp",
                image,
                "python",
                "-c",
                probe,
            ),
            flush=True,
        )
    finally:
        docker(
            "rm",
            "-f",
            f"{image.split(':')[0]}-version",
            f"{image.split(':')[0]}-wheel",
            check=False,
        )
    return inspect


def inspect_go_image(image: str, inspect: dict) -> None:
    """验证 Go 生产镜像静态属性、无 shell/源码/工具链且默认二进制可执行。"""
    config = inspect["Config"]
    assert config["User"] == "10001:10001", config["User"]
    assert config.get("Entrypoint") == ["/app/server"], config.get("Entrypoint")
    assert config.get("Cmd") == ["serve"], config.get("Cmd")
    assert "8000/tcp" in (config.get("ExposedPorts") or {}), config.get("ExposedPorts")
    environment = dict(
        item.split("=", 1) for item in config.get("Env", []) if "=" in item
    )
    assert environment.get("PORT") == "8000"
    assert environment.get("APP_ENV") == "production"
    assert environment.get("MEDIA_ROOT") == "/data/media"
    health = config["Healthcheck"]["Test"]
    assert health == ["CMD", "/app/server", "healthcheck"], health

    container_name = f"{image.split(':', 1)[0]}-surface"
    container_name = container_name.replace("/", "-")
    try:
        docker("create", "--name", container_name, image)
        exported = subprocess.run(
            ["docker", "export", container_name],
            capture_output=True,
            timeout=180,
        )
        if exported.returncode:
            raise RuntimeError(
                f"docker export failed: {exported.stderr.decode(errors='replace')[-2000:]}"
            )
        with tarfile.open(fileobj=io.BytesIO(exported.stdout), mode="r:") as archive:
            members = {member.name.lstrip("./"): member for member in archive.getmembers()}
        server_member = members.get("app/server")
        assert server_member is not None, "runtime image missing /app/server"
        assert server_member.mode & 0o111, "/app/server is not executable"
        assert any(name == "data/media" or name.startswith("data/media/") for name in members), (
            "runtime image missing writable /data/media directory"
        )
        forbidden = sorted(
            name
            for name in members
            if name == "bin/sh"
            or name.startswith("usr/local/go")
            or name.startswith("src/")
            or name.endswith("go.mod")
            or name.endswith(".go")
        )
        assert not forbidden, f"runtime image leaks shell/toolchain/source: {forbidden[:10]}"
    finally:
        docker("rm", "-f", container_name, check=False)

    usage = subprocess.run(
        ["docker", "run", "--rm", "--entrypoint", "/app/server", image, "unknown"],
        text=True,
        capture_output=True,
        timeout=60,
    )
    assert usage.returncode == 2 and "用法" in usage.stderr + usage.stdout, (
        f"/app/server executable probe failed: {usage.returncode} "
        f"{usage.stderr[-500:]} {usage.stdout[-500:]}"
    )
    shell = subprocess.run(
        ["docker", "run", "--rm", "--entrypoint", "/bin/sh", image, "-c", "true"],
        text=True,
        capture_output=True,
        timeout=60,
    )
    assert shell.returncode != 0, "runtime image must not include /bin/sh"
    toolchain = subprocess.run(
        ["docker", "run", "--rm", "--entrypoint", "/usr/local/go/bin/go", image, "version"],
        text=True,
        capture_output=True,
        timeout=60,
    )
    assert toolchain.returncode != 0, "runtime image must not include Go toolchain"
    print("go: non-root, static binary, no shell/toolchain/source, healthcheck command: OK", flush=True)


def image_environment(backend: str, database_url: str, redis_container: str) -> dict[str, str]:
    common = {
        "SECRET_KEY": "isolated-image-verification-key-not-a-deployment-secret-2026",
        "DEBUG": "False",
        "DATABASE_URL": database_url,
    }
    if backend == "go":
        common.update(
            APP_ENV="production",
            PORT="8000",
            DEFAULT_PASSWORD="Isolated image test passphrase",
            MEDIA_ROOT="/data/media",
            ALLOWED_HOSTS="127.0.0.1,localhost,api",
            CORS_ALLOWED_ORIGINS="http://localhost:9527",
            REDIS_URL=f"redis://{redis_container}:6379/0",
            REDIS_PASSWORD="",
            MAX_UPLOAD_SIZE="10485760",
            CAPTCHA_ENABLED="false",
            OIDC_ENABLED="false",
        )
    elif backend == "fastapi":
        common.update(
            APP_ENV="production",
            DEFAULT_PASSWORD="Isolated image test passphrase",
            UPLOAD_DIR="/data/media",
            REDIS_URL=f"redis://{redis_container}:6379/0",
            ALLOWED_HOSTS="127.0.0.1,localhost,api",
        )
    else:
        common.update(
            ENVIRONMENT="pro",
            DEFAULT_PWD="Isolated image test passphrase",
            MEDIA_ROOT="/data/media",
            ALLOWED_HOSTS="127.0.0.1,localhost,api",
            REDIS_HOST=redis_container,
            REDIS_PORT="6379",
        )
    return common


def verify_fail_closed_startup(backend: str, image: str) -> None:
    """Prove an image rejects unsafe production configuration before serving."""
    if backend == "go":
        verify_go_fail_closed_startup(image)
        return
    base_environment = image_environment(
        backend,
        "postgresql://user:pass@postgres:5432/dv_admin",
        "redis",
    )
    cases = [
        ("DEBUG=True", {"DEBUG": "True"}, "DEBUG"),
        (
            "placeholder SECRET_KEY",
            {"SECRET_KEY": "replace-with-a-generated-secret-key"},
            "SECRET_KEY",
        ),
    ]
    if backend == "fastapi":
        cases.extend(
            [
                (
                    "APP_ENV=prod with DEBUG=True",
                    {"APP_ENV": "prod", "DEBUG": "True"},
                    "DEBUG",
                ),
                (
                    "SQLite DATABASE_URL",
                    {"DATABASE_URL": "sqlite:///tmp/prod.db"},
                    "SQLite",
                ),
            ]
        )

    if backend == "fastapi":
        probe_code = "from app.core.config import Settings; Settings(_env_file=None)"
    else:
        probe_code = "from drf_admin.settings import ENVIRONMENT; print(ENVIRONMENT)"

    for label, overrides, expected_output in cases:
        environment = {**base_environment, **overrides}
        container_name = (
            f"{image.split(':', 1)[0]}-fail-closed-{uuid.uuid4().hex[:12]}"
        )
        arguments = [
            "docker",
            "run",
            "--rm",
            "--name",
            container_name,
            "--entrypoint",
            "python",
        ]
        for key, value in environment.items():
            arguments.extend(["-e", f"{key}={value}"])
        arguments.extend([image, "-c", probe_code])
        try:
            result = subprocess.run(
                arguments,
                text=True,
                capture_output=True,
                timeout=90,
            )
        finally:
            docker("rm", "-f", container_name, check=False)
        combined_output = result.stderr + result.stdout
        assert result.returncode != 0, (
            f"{backend}: {label} unexpectedly started; "
            f"returncode={result.returncode} output={combined_output[-1000:]}"
        )
        assert expected_output in combined_output, (
            f"{backend}: {label} did not reject with {expected_output!r}; "
            f"returncode={result.returncode} output={combined_output[-1000:]}"
        )
        print(f"{backend}: {label} fail-closed startup: OK", flush=True)


def verify_go_fail_closed_startup(image: str) -> None:
    """逐项验证 Go 生产配置弱项在开始服务前非零退出并输出明确错误。"""
    base_environment = image_environment(
        "go",
        "postgresql://user:pass@postgres:5432/dv_admin",
        "redis",
    )
    cases = [
        ("DEBUG=true", {"DEBUG": "true"}, "DEBUG"),
        ("missing SECRET_KEY", {"SECRET_KEY": None}, "SECRET_KEY"),
        (
            "placeholder SECRET_KEY",
            {"SECRET_KEY": "replace-with-a-generated-secret-key"},
            "SECRET_KEY",
        ),
        ("short SECRET_KEY", {"SECRET_KEY": "short-secret-key"}, "SECRET_KEY"),
        ("missing DEFAULT_PASSWORD", {"DEFAULT_PASSWORD": None}, "DEFAULT_PASSWORD"),
        (
            "weak DEFAULT_PASSWORD",
            {"DEFAULT_PASSWORD": "change-me-production-passphrase-2026"},
            "DEFAULT_PASSWORD",
        ),
        ("short DEFAULT_PASSWORD", {"DEFAULT_PASSWORD": "short"}, "DEFAULT_PASSWORD"),
        ("overlong DEFAULT_PASSWORD", {"DEFAULT_PASSWORD": "A" * 129}, "DEFAULT_PASSWORD"),
        (
            "SQLite DATABASE_URL",
            {"DATABASE_URL": "sqlite:///tmp/prod.db"},
            "DATABASE_URL",
        ),
        (
            "MySQL DATABASE_URL",
            {"DATABASE_URL": "mysql://root:pass@mysql:3306/dv_admin"},
            "DATABASE_URL",
        ),
        ("missing REDIS_URL", {"REDIS_URL": None}, "REDIS_URL"),
        ("invalid REDIS_URL", {"REDIS_URL": "http://redis:6379/0"}, "REDIS_URL"),
        ("relative MEDIA_ROOT", {"MEDIA_ROOT": "media"}, "MEDIA_ROOT"),
        ("missing ALLOWED_HOSTS", {"ALLOWED_HOSTS": None}, "ALLOWED_HOSTS"),
        ("empty ALLOWED_HOSTS", {"ALLOWED_HOSTS": ""}, "ALLOWED_HOSTS"),
        ("wildcard ALLOWED_HOSTS", {"ALLOWED_HOSTS": "*"}, "ALLOWED_HOSTS"),
        (
            "partial wildcard ALLOWED_HOSTS",
            {"ALLOWED_HOSTS": "localhost,*.example.com"},
            "ALLOWED_HOSTS",
        ),
        ("wildcard CORS", {"CORS_ALLOWED_ORIGINS": "*"}, "CORS_ALLOWED_ORIGINS"),
        (
            "OIDC missing issuer",
            {
                "OIDC_ENABLED": "true",
                "OIDC_CLIENT_ID": "dv-admin",
                "OIDC_REDIRECT_URI": "https://admin.example.test/oidc/callback",
            },
            "OIDC_",
        ),
        (
            "OIDC http issuer",
            {
                "OIDC_ENABLED": "true",
                "OIDC_ISSUER": "http://idp.example.test/realms/dv",
                "OIDC_CLIENT_ID": "dv-admin",
                "OIDC_REDIRECT_URI": "https://admin.example.test/oidc/callback",
            },
            "OIDC_",
        ),
        (
            "OIDC http redirect",
            {
                "OIDC_ENABLED": "true",
                "OIDC_ISSUER": "https://idp.example.test/realms/dv",
                "OIDC_CLIENT_ID": "dv-admin",
                "OIDC_REDIRECT_URI": "http://admin.example.test/oidc/callback",
            },
            "OIDC_",
        ),
        ("PASSWORD_MIN_LENGTH below 15", {"PASSWORD_MIN_LENGTH": "14"}, "password bounds"),
        ("PASSWORD_MAX_LENGTH above 128", {"PASSWORD_MAX_LENGTH": "129"}, "password bounds"),
    ]
    for label, overrides, expected_output in cases:
        environment = {**base_environment}
        for key, value in overrides.items():
            if value is None:
                environment.pop(key, None)
            else:
                environment[key] = value
        container_name = f"{image.split(':', 1)[0]}-fail-closed-{uuid.uuid4().hex[:12]}"
        arguments = [
            "docker",
            "run",
            "--rm",
            "--name",
            container_name,
        ]
        for key, value in environment.items():
            arguments.extend(["-e", f"{key}={value}"])
        arguments.append(image)
        try:
            result = subprocess.run(
                arguments,
                text=True,
                capture_output=True,
                timeout=90,
            )
        finally:
            docker("rm", "-f", container_name, check=False)
        combined_output = result.stderr + result.stdout
        assert result.returncode != 0, (
            f"go: {label} unexpectedly started; returncode={result.returncode} "
            f"output={combined_output[-1000:]}"
        )
        assert expected_output in combined_output, (
            f"go: {label} did not reject with {expected_output!r}; "
            f"returncode={result.returncode} output={combined_output[-1000:]}"
        )
        print(f"go: {label} fail-closed startup: OK", flush=True)


def run_arguments(
    network: str,
    media_volume: str,
    environment: dict[str, str],
) -> list[str]:
    arguments = [
        "--network",
        network,
        "-v",
        f"{media_volume}:/data/media",
    ]
    for key, value in environment.items():
        arguments.extend(["-e", f"{key}={value}"])
    return arguments


def verify_forwarded_proto(
    name: str, api_image: str, nginx_image: str
) -> None:
    """Prove the shipped proxy only trusts X-Forwarded-Proto from configured CIDRs."""
    network = f"{name}-proto"
    echo = f"{name}-proto-echo"
    untrusted_nginx = f"{name}-proto-untrusted"
    trusted_nginx = f"{name}-proto-trusted"
    containers = [echo, untrusted_nginx, trusted_nginx]
    try:
        docker("network", "create", network)
        docker(
            "run",
            "-d",
            "--name",
            echo,
            "--network",
            network,
            "--network-alias",
            "api",
            api_image,
            "python",
            "-c",
            ECHO_SERVER,
        )
        network_info = json.loads(docker("network", "inspect", network))[0]
        subnet = network_info["IPAM"]["Config"][0]["Subnet"]

        def start_proxy(container: str, trusted_cidrs: str) -> int:
            docker(
                "run",
                "-d",
                "--name",
                container,
                "--network",
                network,
                "-e",
                f"TRUSTED_PROXY_CIDRS={trusted_cidrs}",
                "-p",
                "127.0.0.1::80",
                nginx_image,
            )
            info = json.loads(docker("inspect", container))[0]
            return info["NetworkSettings"]["Ports"]["80/tcp"][0]["HostPort"]

        port = start_proxy(untrusted_nginx, "")
        wait_status(f"http://127.0.0.1:{port}/nginx-health", 200)
        status, body = read_response(
            f"http://127.0.0.1:{port}/api/probe",
            {"X-Forwarded-Proto": "https", "Host": "external.example:8443"},
        )
        assert status == 200
        echoed = json.loads(body)
        assert echoed.get("X-Forwarded-Proto") == "http"
        assert echoed.get("Host") == "external.example:8443"
        docker("rm", "-f", untrusted_nginx)
        print(f"{name}: untrusted X-Forwarded-Proto is ignored; Host keeps external port: OK", flush=True)

        port = start_proxy(trusted_nginx, subnet)
        wait_status(f"http://127.0.0.1:{port}/nginx-health", 200)
        status, body = read_response(
            f"http://127.0.0.1:{port}/api/probe",
            {"X-Forwarded-Proto": "https", "Host": "external.example:8443"},
        )
        assert status == 200
        echoed = json.loads(body)
        assert echoed.get("X-Forwarded-Proto") == "https"
        print(f"{name}: configured proxy CIDR forwards X-Forwarded-Proto: OK", flush=True)
    finally:
        for container in containers:
            docker("rm", "-f", container, check=False)
        docker("network", "rm", network, check=False)


def verify(backend: str, build: bool) -> None:
    name = "dv-image-test-" + uuid.uuid4().hex[:12]
    image = f"dv-admin-{backend}:audit"
    media_volume = f"{name}-media"
    postgres_volume = f"{name}-postgres"
    verify_compose_configuration(backend)

    inspect = inspect_image(backend, image, build)
    verify_fail_closed_startup(backend, image)
    if build:
        print(f"Building {FRONTEND_IMAGE}", flush=True)
        docker(
            "build",
            "-f",
            str(ROOT / "deploy/frontend/Dockerfile"),
            "-t",
            FRONTEND_IMAGE,
            str(ROOT),
        )
    else:
        docker("image", "inspect", FRONTEND_IMAGE)

    database_password = uuid.uuid4().hex
    database_url = (
        f"postgresql://{POSTGRES_USER}:{database_password}"
        f"@postgres:5432/{POSTGRES_DB}"
    )
    environment = image_environment(backend, database_url, f"{name}-redis")
    containers = [
        f"{name}-postgres",
        f"{name}-redis",
        f"{name}-api",
        f"{name}-nginx",
        f"{name}-migrate",
        f"{name}-seed",
        f"{name}-seed-probe",
    ]
    try:
        docker("network", "create", name)
        docker("volume", "create", media_volume)
        docker("volume", "create", postgres_volume)
        docker(
            "run",
            "-d",
            "--name",
            f"{name}-postgres",
            "--network",
            name,
            "--network-alias",
            "postgres",
            "-e",
            f"POSTGRES_DB={POSTGRES_DB}",
            "-e",
            f"POSTGRES_USER={POSTGRES_USER}",
            "-e",
            f"POSTGRES_PASSWORD={database_password}",
            "-v",
            f"{postgres_volume}:/var/lib/postgresql/data",
            POSTGRES_IMAGE,
        )
        wait_postgres(f"{name}-postgres")

        arguments = run_arguments(name, media_volume, environment)
        if backend == "go":
            migration = ["migrate"]
        elif backend == "fastapi":
            migration = [
                "python",
                "-m",
                "tortoise",
                "-c",
                "app.db.migration_config.TORTOISE_ORM",
                "migrate",
            ]
        else:
            migration = ["python", "/app/manage.py", "migrate", "--env", "pro", "--noinput"]
        # No Redis exists yet: migration must remain an offline database-only entry point.
        docker(
            "run", "--rm", "--name", f"{name}-migrate", *arguments, image, *migration
        )
        print(f"{backend}: PostgreSQL 16 migration without Redis: OK", flush=True)

        if backend == "backend":
            docker(
                "run",
                "--rm",
                "--name",
                f"{name}-seed",
                *arguments,
                image,
                "python",
                "/app/manage.py",
                "bootstrap_seed",
                "--env",
                "pro",
            )
            create_after_seed = (
                "import os,django;"
                "os.environ['DJANGO_SETTINGS_MODULE']='drf_admin.settings';"
                "django.setup();"
                "from drf_admin.apps.system.models import Departments;"
                "record=Departments.objects.create(name='post-seed-probe', sort=999);"
                "print(record.pk)"
            )
            created_pk = int(
                docker(
                    "run",
                    "--rm",
                    "--name",
                    f"{name}-seed-probe",
                    *arguments,
                    image,
                    "python",
                    "-c",
                    create_after_seed,
                ).splitlines()[-1]
            )
            assert created_pk >= 2, f"unexpected post-seed primary key {created_pk}"
            print(
                f"{backend}: bootstrap_seed imports and PostgreSQL sequences continue: OK",
                flush=True,
            )

        docker(
            "run",
            "-d",
            "--name",
            f"{name}-redis",
            "--network",
            name,
            "--network-alias",
            "redis",
            "redis:7-alpine",
        )
        wait_redis(f"{name}-redis")

        api_arguments = [
            "run",
            "-d",
            "--name",
            f"{name}-api",
            "--network-alias",
            "api",
            *arguments,
            "-p",
            "127.0.0.1::8000",
            image,
        ]
        docker(*api_arguments)
        info = json.loads(docker("inspect", f"{name}-api"))[0]
        port = info["NetworkSettings"]["Ports"]["8000/tcp"][0]["HostPort"]
        api_url = f"http://127.0.0.1:{port}"
        wait_status(api_url + "/health/live", 200)
        wait_status(api_url + "/health/ready", 200)
        if backend == "fastapi":
            _, body = read_response(api_url + "/health/ready")
            assert b'"postgresql"' in body

        docker(
            "create",
            "--name",
            f"{name}-nginx",
            "--network",
            name,
            "-e",
            "TRUSTED_PROXY_CIDRS=",
            "-v",
            f"{media_volume}:/data/media:ro",
            "-p",
            "127.0.0.1::80",
            FRONTEND_IMAGE,
        )
        docker("start", f"{name}-nginx")
        proxy = json.loads(docker("inspect", f"{name}-nginx"))[0]
        proxy_port = proxy["NetworkSettings"]["Ports"]["80/tcp"][0]["HostPort"]
        proxy_url = f"http://127.0.0.1:{proxy_port}"
        wait_status(proxy_url + "/nginx-health", 200)
        wait_status(proxy_url + "/health/ready", 200)
        for path in ("/", "/login"):
            status, body = read_response(proxy_url + path)
            assert status == 200, f"{path} returned {status}"
            assert b"<html" in body.lower()
        assert_media_read(
            proxy_url,
            "/media/avatar/default.png",
            (ROOT / "backend/drf_admin/media/avatar/default.png").read_bytes(),
        )
        status, body = read_response(proxy_url + "/api/v1/oauth/info/")
        assert status in {400, 401, 403}, f"proxy did not reach API: {status}"
        assert "code" in json.loads(body)
        status, _ = read_response(
            proxy_url + "/api/v1/oauth/info/",
            {"Host": "evil.example.invalid"},
        )
        assert status == 400, f"forged Host header was not rejected: {status}"
        print(
            f"{backend}: SPA fallback, default media, /api/v1 passthrough, forged Host 400: OK",
            flush=True,
        )

        docker(
            "exec",
            f"{name}-nginx",
            "sh",
            "-c",
            "if touch /data/media/should-not-exist; then exit 1; else exit 0; fi",
        )
        health = inspect["Config"]["Healthcheck"]["Test"]
        if backend == "go":
            assert health == ["CMD", "/app/server", "healthcheck"]
            docker("exec", f"{name}-api", "/app/server", "healthcheck")
            path = "/media/avatar/default.png"
            content = (ROOT / "backend/drf_admin/media/avatar/default.png").read_bytes()
            assert_media_read(proxy_url, path, content)
        else:
            path, content = upload_media(backend, f"{name}-api", proxy_url, docker)
            assert_media_read(proxy_url, path, content)
            assert health[0] == "CMD-SHELL"
            docker("exec", f"{name}-api", "sh", "-c", health[1])

        docker("stop", f"{name}-redis")
        wait_status(api_url + "/health/ready", 503)
        wait_status(proxy_url + "/health/ready", 503)
        wait_status(api_url + "/health/live", 200)
        if backend == "go":
            unhealthy = subprocess.run(
                ["docker", "exec", f"{name}-api", "/app/server", "healthcheck"],
                text=True,
                capture_output=True,
                timeout=30,
            )
            assert unhealthy.returncode != 0, "Go healthcheck must fail while Redis is down"
        docker("start", f"{name}-redis")
        wait_status(api_url + "/health/ready", 200)
        wait_status(proxy_url + "/health/ready", 200)

        docker("rm", "-f", f"{name}-api")
        docker(*api_arguments)
        info = json.loads(docker("inspect", f"{name}-api"))[0]
        port = info["NetworkSettings"]["Ports"]["8000/tcp"][0]["HostPort"]
        wait_status(f"http://127.0.0.1:{port}/health/ready", 200)
        docker("restart", f"{name}-nginx")
        proxy = json.loads(docker("inspect", f"{name}-nginx"))[0]
        proxy_port = proxy["NetworkSettings"]["Ports"]["80/tcp"][0]["HostPort"]
        proxy_url = f"http://127.0.0.1:{proxy_port}"
        wait_status(proxy_url + "/health/ready", 200)
        assert_media_read(proxy_url, path, content)
        print(
            f"{backend}: read-only media, upload persistence, Redis outage 503/live 200: OK",
            flush=True,
        )

        if backend != "go":
            verify_forwarded_proto(name, image, FRONTEND_IMAGE)

        print(
            f"{backend}: actual workers, Docker probe, PostgreSQL 16 chain: OK; image={inspect['Id']}",
            flush=True,
        )
    except Exception:
        print(docker("logs", "--tail", "60", f"{name}-api", check=False), flush=True)
        print(docker("logs", "--tail", "60", f"{name}-nginx", check=False), flush=True)
        print(docker("logs", "--tail", "60", f"{name}-migrate", check=False), flush=True)
        raise
    finally:
        for container in containers:
            docker("rm", "-f", container, check=False)
        docker("volume", "rm", f"{postgres_volume}", check=False)
        docker("volume", "rm", f"{media_volume}", check=False)
        docker("network", "rm", name, check=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--backend", choices=("backend", "fastapi", "go", "all"), default="all")
    parser.add_argument("--skip-build", action="store_true")
    args = parser.parse_args()
    for project in ("backend", "go") if args.backend == "all" else (args.backend,):
        verify(project, not args.skip_build)
