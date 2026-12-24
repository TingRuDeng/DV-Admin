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
    def test_django_legacy_asgi_channels_stack_is_removed(self):
        self.assertFalse((ROOT / "backend/drf_admin/routing.py").exists())
        self.assertFalse((ROOT / "backend/drf_admin/asgi.py").exists())
        settings = (ROOT / "backend/drf_admin/settings.py").read_text()
        self.assertIn('WSGI_APPLICATION = "drf_admin.wsgi.application"', settings)
        self.assertNotIn("ASGI_APPLICATION", settings)
        self.assertNotIn("CHANNEL_LAYERS", settings)
        self.assertNotIn('"channels"', settings)
        pyproject = (ROOT / "backend/pyproject.toml").read_text()
        self.assertNotIn("channels==", pyproject)
        self.assertNotIn("channels-redis", pyproject)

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

    def test_images_pin_runtime_digests_and_go_static_production_image(self):
        versions = json.loads((ROOT / "deploy/runtime-versions.json").read_text())
        workflow = (ROOT / ".github/workflows/quality-gates.yml").read_text()
        self.assertIn(f'UV_VERSION: "{versions["uv_version"]}"', workflow)
        self.assertEqual(versions["go_version"], "1.24")
        self.assertRegex(versions["go_builder_image"], r"^golang:1\.24-.*@sha256:[0-9a-f]{64}$")
        self.assertRegex(
            versions["go_runtime_image"],
            r"^gcr\.io/distroless/static-debian12:nonroot@sha256:[0-9a-f]{64}$",
        )
        self.assertIn(versions["go_version"], workflow)
        self.assertRegex(workflow, r"golangci-lint[^\n]*v2")

        backend_dockerfile = (ROOT / "backend/docker/Dockerfile").read_text()
        self.assertIn(versions["python_image"], backend_dockerfile)
        self.assertIn(versions["uv_image"], backend_dockerfile)
        self.assertIn("uv.lock", backend_dockerfile)
        self.assertIn("README.md", backend_dockerfile)
        self.assertIn("uv sync --frozen --no-dev --no-editable", backend_dockerfile)
        self.assertNotIn("pip install", backend_dockerfile)
        self.assertIn("USER 10001:10001", backend_dockerfile)
        self.assertIn("/health/ready", backend_dockerfile)
        ignore = (ROOT / "backend/.dockerignore").read_text()
        self.assertIn(".env*", ignore)
        self.assertIn(".venv", ignore)

        go_dockerfile = (ROOT / "go-backend/Dockerfile").read_text()
        self.assertIn(versions["go_builder_image"], go_dockerfile)
        self.assertIn(versions["go_runtime_image"], go_dockerfile)
        self.assertIn(
            'CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server',
            go_dockerfile,
        )
        self.assertIn("COPY --from=builder /out/server /app/server", go_dockerfile)
        self.assertIn("USER 10001:10001", go_dockerfile)
        self.assertIn("EXPOSE 8000", go_dockerfile)
        self.assertIn('CMD ["/app/server", "healthcheck"]', go_dockerfile)
        self.assertNotIn("apt-get", go_dockerfile)
        self.assertNotIn("pip install", go_dockerfile)
        go_ignore = (ROOT / "go-backend/.dockerignore").read_text()
        self.assertIn(".env*", go_ignore)

        compose = (ROOT / "deploy/compose.go.yml").read_text()
        for snippet in (
            "APP_ENV: production",
            "MEDIA_ROOT: /data/media",
            "ALLOWED_HOSTS",
            'command: ["/app/server", "serve"]',
            'command: ["/app/server", "migrate"]',
            'command: ["/app/server", "seed"]',
            'profiles: ["ops"]',
            'restart: "no"',
        ):
            self.assertIn(snippet, compose)

    def test_deploy_examples_and_compose_passwords_reject_unsafe_defaults(self):
        """部署示例指向真实 env 文件，本地模板密码满足共享边界且非旧占位值。"""
        env_example = (ROOT / "deploy/.env.example").read_text()
        self.assertIn("--env-file deploy/.env -f deploy/compose.production.yml", env_example)
        self.assertNotIn("--env-file deploy/.env.example", env_example)

        for relative_path, password_key in (
            ("deploy/env/django.compose.env", "DEFAULT_PWD"),
            ("deploy/env/go.compose.env", "DEFAULT_PASSWORD"),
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

        go_env_text = (ROOT / "deploy/env/go.compose.env").read_text()
        self.assertNotIn("mysql://", go_env_text)
        self.assertNotIn("replace-with-", go_env_text)
        self.assertIn("migrate", go_env_text)
        self.assertIn("seed", go_env_text)
        self.assertIn("serve", go_env_text)
        self.assertIn("deploy/.env", go_env_text)

        verify_script = (ROOT / "scripts/verify_production_images.py").read_text()
        self.assertIn("def verify_fail_closed_startup(", verify_script)
        self.assertIn("verify_fail_closed_startup(backend, image)", verify_script)
        self.assertIn("def verify_go_fail_closed_startup(", verify_script)
        self.assertIn("def inspect_go_image(", verify_script)
        self.assertRegex(verify_script, r'"--entrypoint",\s*"python"')
        self.assertIn("expected_output in combined_output", verify_script)
        self.assertIn('docker("rm", "-f", container_name, check=False)', verify_script)


if __name__ == "__main__":
    unittest.main()
