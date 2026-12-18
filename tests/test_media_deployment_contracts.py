import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class MediaDeploymentContracts(unittest.TestCase):
    def test_production_paths_and_readonly_proxy_are_explicit(self):
        settings = (ROOT / "backend/drf_admin/settings.py").read_text()
        self.assertIn('env.str("MEDIA_ROOT"', settings)
        dockerfile = (ROOT / "backend/docker/Dockerfile").read_text()
        self.assertIn("MEDIA_ROOT=/data/media", dockerfile)
        self.assertIn("/data/media", dockerfile)
        self.assertIn("bootstrap_default_media.py", dockerfile)
        self.assertIn("assets/default-avatar.png", dockerfile)
        entrypoint = (ROOT / "backend/docker/entrypoint.sh").read_text()
        self.assertIn("bootstrap_default_media.py", entrypoint)
        self.assertIn('exec "$@"', entrypoint)
        self.assertNotIn("migrate", entrypoint)
        self.assertNotIn("mkdir", entrypoint)

        go_dockerfile = (ROOT / "go-backend/Dockerfile").read_text()
        self.assertIn("MEDIA_ROOT=/data/media", go_dockerfile)
        self.assertIn("COPY --from=builder --chown=10001:10001 /out/media /data/media", go_dockerfile)
        self.assertIn("USER 10001:10001", go_dockerfile)
        self.assertIn('ENTRYPOINT ["/app/server"]', go_dockerfile)
        go_main = (ROOT / "go-backend/cmd/server/main.go").read_text()
        self.assertIn("media.EnsureDefaultAvatar(cfg.MediaRoot)", go_main)
        go_media = (ROOT / "go-backend/internal/platform/media/default_avatar.go").read_text()
        self.assertIn("//go:embed default_avatar.png", go_media)
        self.assertIn("func EnsureDefaultAvatar(mediaRoot string) error", go_media)
        self.assertIn("原子替换默认头像失败", go_media)

        compose = (ROOT / "deploy/compose.production.yml").read_text()
        self.assertIn("media:/data/media:ro", compose)
        self.assertIn("media:/data/media", compose)
        self.assertIn("HTTP_BIND:-127.0.0.1", compose)
        self.assertIn("deploy/compose.go.yml", compose)
        nginx = (ROOT / "deploy/nginx/nginx.conf.template").read_text()
        self.assertIn("location ^~ /media/", nginx)
        self.assertIn("alias /data/media/;", nginx)
        docs = (ROOT / "docs/MEDIA_DEPLOYMENT.md").read_text()
        self.assertIn("10001", docs)
        self.assertIn("不会自动修权限", docs)

    def test_default_avatar_is_byte_identical_between_django_and_go_embed(self):
        """Go 内嵌默认头像必须与 Django 媒体目录中的默认头像逐字节一致。"""
        django_avatar = ROOT / "backend/drf_admin/media/avatar/default.png"
        go_avatar = ROOT / "go-backend/internal/platform/media/default_avatar.png"
        self.assertEqual(django_avatar.read_bytes(), go_avatar.read_bytes())
        go_test = (
            ROOT / "go-backend/internal/platform/media/default_avatar_test.go"
        ).read_text()
        self.assertIn("backend", go_test)
        self.assertIn("default.png", go_test)
        self.assertIn("EnsureDefaultAvatar", go_test)


if __name__ == "__main__":
    unittest.main()
