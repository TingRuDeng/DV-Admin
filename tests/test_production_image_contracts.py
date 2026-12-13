"""Cheap guards complement, rather than replace, production image smoke tests."""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def read_environment(path: Path) -> dict[str, str]:
    values = {}
    for line in path.read_text().splitlines():
        stripped = line.strip()
        if stripped and not stripped.startswith("#") and "=" in stripped:
            key, value = stripped.split("=", 1)
            values[key] = value
    return values


class ProductionImageContracts(unittest.TestCase):
    def test_django_asgi_channels_entry_is_present_and_explicit(self):
        routing = (ROOT / "backend/drf_admin/routing.py").read_text()
        asgi = (ROOT / "backend/drf_admin/asgi.py").read_text()
        settings = (ROOT / "backend/drf_admin/settings.py").read_text()
        self.assertIn('ASGI_APPLICATION = "drf_admin.routing.application"', settings)
        self.assertIn('"http": django_asgi_app', routing)
        self.assertIn('"websocket": AuthMiddlewareStack(URLRouter([]))', routing)
        self.assertIn("from drf_admin.routing import application", asgi)

    def test_django_gunicorn_concurrency_uses_configurable_bounded_defaults(self):
        """Django 生产镜像从配置模块读取有界并发，编排层允许环境变量覆盖。"""
        dockerfile = (ROOT / "backend/docker/Dockerfile").read_text()
        self.assertIn("--config", dockerfile)
        self.assertIn("python:drf_admin.gunicorn_conf", dockerfile)
        self.assertNotIn('"--workers"', dockerfile)
        self.assertIn(
            'CMD ["gunicorn", "drf_admin.wsgi:application", "--config", '
            '"python:drf_admin.gunicorn_conf", "--bind", "0.0.0.0:8000", '
            '"--access-logfile", "-", "--error-logfile", "-"]',
            dockerfile,
        )

        compose = (ROOT / "deploy/compose.django.yml").read_text()
        env_example = (ROOT / "deploy/.env.example").read_text()
        for content, label in ((compose, "compose"), (env_example, ".env.example")):
            with self.subTest(file=label):
                self.assertIn("GUNICORN_WORKERS", content)
                self.assertIn("GUNICORN_THREADS", content)
        self.assertIn("GUNICORN_WORKERS: ${GUNICORN_WORKERS:-2}", compose)
        self.assertIn("GUNICORN_THREADS: ${GUNICORN_THREADS:-4}", compose)
        self.assertIn("GUNICORN_WORKERS=2", env_example)
        self.assertIn("GUNICORN_THREADS=4", env_example)

    def test_images_install_the_same_frozen_noneditable_runtime(self):
        versions = json.loads((ROOT / "deploy/runtime-versions.json").read_text())
        workflow = (ROOT / ".github/workflows/quality-gates.yml").read_text()
        self.assertIn(f'UV_VERSION: "{versions["uv_version"]}"', workflow)
        for backend in ("backend", "fastapi"):
            with self.subTest(backend=backend):
                dockerfile = (ROOT / backend / "docker/Dockerfile").read_text()
                self.assertIn(versions["python_image"], dockerfile)
                self.assertIn(versions["uv_image"], dockerfile)
                self.assertIn("uv.lock", dockerfile)
                self.assertIn("README.md", dockerfile)
                self.assertIn("uv sync --frozen --no-dev --no-editable", dockerfile)
                self.assertNotIn("pip install", dockerfile)
                self.assertIn("USER 10001:10001", dockerfile)
                self.assertIn("/health/ready", dockerfile)
                ignore = (ROOT / backend / ".dockerignore").read_text()
                self.assertIn(".env*", ignore)
                self.assertIn(".venv", ignore)
        fastapi_dockerfile = (ROOT / "fastapi/docker/Dockerfile").read_text()
        self.assertIn("apt-get install -y --no-install-recommends gcc libc6-dev", fastapi_dockerfile)
        self.assertIn('"asyncmy>=0.2.0"', (ROOT / "fastapi/pyproject.toml").read_text())

    def test_deploy_examples_and_compose_passwords_reject_unsafe_defaults(self):
        """部署示例指向真实 env 文件，本地模板密码满足共享边界且非旧占位值。"""
        env_example = (ROOT / "deploy/.env.example").read_text()
        self.assertIn("--env-file deploy/.env -f deploy/compose.production.yml", env_example)
        self.assertNotIn("--env-file deploy/.env.example", env_example)

        for relative_path, password_key in (
            ("deploy/env/django.compose.env", "DEFAULT_PWD"),
            ("deploy/env/fastapi.compose.env", "DEFAULT_PASSWORD"),
        ):
            with self.subTest(file=relative_path):
                values = read_environment(ROOT / relative_path)
                minimum = int(values["PASSWORD_MIN_LENGTH"])
                maximum = int(values["PASSWORD_MAX_LENGTH"])
                self.assertLessEqual(15, minimum)
                self.assertLessEqual(minimum, maximum)
                self.assertLessEqual(maximum, 128)
                self.assertNotEqual(values[password_key], "ChangeMe!2026")
                self.assertGreaterEqual(len(values[password_key]), minimum)

        verify_script = (ROOT / "scripts/verify_production_images.py").read_text()
        self.assertIn("def verify_fail_closed_startup(", verify_script)
        self.assertIn("verify_fail_closed_startup(backend, image)", verify_script)
        self.assertRegex(verify_script, r'"--entrypoint",\s*"python"')
        self.assertIn("expected_output in combined_output", verify_script)
        self.assertIn('docker("rm", "-f", container_name, check=False)', verify_script)
