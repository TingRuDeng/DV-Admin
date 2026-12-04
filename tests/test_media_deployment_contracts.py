import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class MediaDeploymentContracts(unittest.TestCase):
    def test_production_paths_and_readonly_proxy_are_explicit(self):
        settings = (ROOT / "backend/drf_admin/settings.py").read_text()
        self.assertIn('env.str("MEDIA_ROOT"', settings)
        for backend, variable in (("backend", "MEDIA_ROOT"), ("fastapi", "UPLOAD_DIR")):
            dockerfile = (ROOT / backend / "docker/Dockerfile").read_text()
            self.assertIn(f"{variable}=/data/media", dockerfile)
            self.assertIn("/data/media", dockerfile)
            self.assertIn("bootstrap_default_media.py", dockerfile)
            self.assertIn("assets/default-avatar.png", dockerfile)
        for backend in ("backend", "fastapi"):
            entrypoint = (ROOT / backend / "docker/entrypoint.sh").read_text()
            self.assertIn("bootstrap_default_media.py", entrypoint)
            self.assertIn('exec "$@"', entrypoint)
            self.assertNotIn("migrate", entrypoint)
            self.assertNotIn("mkdir", entrypoint)
        compose = (ROOT / "deploy/compose.production.yml").read_text()
        self.assertIn("media:/data/media:ro", compose)
        self.assertIn("media:/data/media", compose)
        self.assertIn("HTTP_BIND:-127.0.0.1", compose)
        nginx = (ROOT / "deploy/nginx/nginx.conf.template").read_text()
        self.assertIn("location ^~ /media/", nginx)
        self.assertIn("alias /data/media/;", nginx)
        docs = (ROOT / "docs/MEDIA_DEPLOYMENT.md").read_text()
        self.assertIn("10001", docs)
        self.assertIn("不会自动修权限", docs)

    def test_default_avatar_and_initializer_stay_identical(self):
        """FastAPI 镜像使用与 Django 同源的默认头像和非覆盖初始化工具。"""
        django_avatar = ROOT / "backend/drf_admin/media/avatar/default.png"
        fastapi_avatar = ROOT / "fastapi/docker/default-avatar.png"
        self.assertEqual(django_avatar.read_bytes(), fastapi_avatar.read_bytes())
        self.assertEqual(
            (ROOT / "backend/docker/bootstrap_default_media.py").read_bytes(),
            (ROOT / "fastapi/docker/bootstrap_default_media.py").read_bytes(),
        )
