"""Verify the controlled Nginx template renderer without a host Nginx install."""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TEMPLATE = ROOT / "deploy/nginx/nginx.conf.template"
RENDERER = ROOT / "deploy/nginx/render-nginx-conf.sh"


def render(trusted_proxy_cidrs: str, max_body_size: str | None = None) -> subprocess.CompletedProcess[str]:
    with tempfile.TemporaryDirectory(prefix="dv-nginx-render-") as directory:
        output = Path(directory) / "default.conf"
        environment = {
            **os.environ,
            "NGINX_TEMPLATE": str(TEMPLATE),
            "NGINX_OUTPUT": str(output),
            "NGINX_VALIDATE": "0",
            "TRUSTED_PROXY_CIDRS": trusted_proxy_cidrs,
        }
        if max_body_size is not None:
            environment["NGINX_CLIENT_MAX_BODY_SIZE"] = max_body_size
        else:
            environment.pop("NGINX_CLIENT_MAX_BODY_SIZE", None)
        result = subprocess.run(
            [shutil.which("sh") or "sh", str(RENDERER)],
            env=environment,
            text=True,
            capture_output=True,
            timeout=30,
        )
        rendered = output.read_text() if output.exists() else ""
        return subprocess.CompletedProcess(
            result.args, result.returncode, rendered, result.stderr
        )


class NginxRenderTests(unittest.TestCase):
    def test_empty_trusted_cidrs_force_connection_scheme(self):
        result = render("")

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("geo $trusted_proxy {", result.stdout)
        self.assertIn("default 0;", result.stdout)
        self.assertNotIn(" 1;", result.stdout.split("geo $trusted_proxy {", 1)[1])
        self.assertIn("map $trusted_proxy $forwarded_proto", result.stdout)
        self.assertIn("default $scheme;", result.stdout)
        self.assertIn("1       $upstream_forwarded_proto;", result.stdout)

    def test_configured_cidrs_only_trust_matching_proxies(self):
        result = render("10.0.0.0/8, 192.168.0.0/16")

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("    10.0.0.0/8 1;", result.stdout)
        self.assertIn("    192.168.0.0/16 1;", result.stdout)

    def test_space_separated_cidrs_are_supported(self):
        result = render("172.16.0.0/12 2001:db8::/32")

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("    172.16.0.0/12 1;", result.stdout)
        self.assertIn("    2001:db8::/32 1;", result.stdout)

    def test_api_media_and_spa_routes_are_preserved(self):
        result = render("10.0.0.0/8")

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("location /api/ {", result.stdout)
        self.assertIn("proxy_pass $api_upstream;", result.stdout)
        self.assertIn("location ^~ /media/ {", result.stdout)
        self.assertIn("alias /data/media/;", result.stdout)
        self.assertIn("try_files $uri $uri/ /index.html;", result.stdout)
        self.assertNotIn("location /ws/", result.stdout)
        self.assertNotIn("connection_upgrade", result.stdout)

    def test_proxy_locations_resolve_api_through_docker_dns_variable(self):
        result = render("10.0.0.0/8")

        self.assertEqual(result.returncode, 0, result.stderr)
        rendered = result.stdout
        self.assertIn("resolver 127.0.0.11 valid=10s ipv6=off;", rendered)
        self.assertIn("set $api_upstream http://api:8000;", rendered)
        self.assertLess(
            rendered.index("client_max_body_size 10m;"),
            rendered.index("resolver 127.0.0.11 valid=10s ipv6=off;"),
        )
        self.assertNotIn("proxy_pass http://api:8000;", rendered)
        self.assertEqual(rendered.count("proxy_pass $api_upstream;"), 4)

        for marker in (
            "location = /health/live {",
            "location = /health/ready {",
            "location = /api/v1/system/notices/stream {",
            "location /api/ {",
        ):
            with self.subTest(location=marker):
                block = rendered.split(marker, 1)[1].split("}", 1)[0]
                self.assertIn("proxy_pass $api_upstream;", block)

    def test_notice_sse_location_precedes_api_and_disables_buffering(self):
        result = render("10.0.0.0/8")

        self.assertEqual(result.returncode, 0, result.stderr)
        rendered = result.stdout
        sse_marker = "location = /api/v1/system/notices/stream {"
        api_marker = "location /api/ {"
        self.assertIn(sse_marker, rendered)
        self.assertLess(rendered.index(sse_marker), rendered.index(api_marker))
        sse_block = rendered.split(sse_marker, 1)[1].split("}", 1)[0]
        self.assertIn("proxy_pass $api_upstream;", sse_block)
        self.assertIn("proxy_http_version 1.1;", sse_block)
        self.assertIn("proxy_buffering off;", sse_block)
        self.assertIn("proxy_cache off;", sse_block)
        self.assertIn("gzip off;", sse_block)
        self.assertIn("proxy_read_timeout 86400;", sse_block)
        self.assertIn("proxy_send_timeout 86400;", sse_block)
        self.assertIn("add_header X-Accel-Buffering no;", sse_block)
        self.assertIn("proxy_set_header Host $http_host;", sse_block)
        self.assertIn("proxy_set_header X-Real-IP $remote_addr;", sse_block)
        self.assertIn("proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;", sse_block)
        self.assertIn("proxy_set_header X-Forwarded-Proto $forwarded_proto;", sse_block)

    def test_gzip_compresses_static_assets_but_not_event_stream(self):
        result = render("10.0.0.0/8")

        self.assertEqual(result.returncode, 0, result.stderr)
        rendered = result.stdout
        self.assertIn("gzip on;", rendered)
        self.assertIn("gzip_vary on;", rendered)
        self.assertIn("gzip_comp_level 5;", rendered)
        self.assertIn("gzip_min_length 1024;", rendered)
        self.assertNotIn("gzip_proxied", rendered)
        self.assertLess(rendered.index("gzip on;"), rendered.index("server {"))

        gzip_types_block = rendered.split("gzip_types", 1)[1].split(";", 1)[0]
        for mime_type in (
            "text/css",
            "application/javascript",
            "text/javascript",
            "application/json",
            "image/svg+xml",
        ):
            self.assertIn(mime_type, gzip_types_block)
        self.assertNotIn("text/event-stream", gzip_types_block)

    def test_entry_html_no_cache_and_missing_hashed_assets_return_404(self):
        result = render("10.0.0.0/8")

        self.assertEqual(result.returncode, 0, result.stderr)
        rendered = result.stdout
        index_marker = "location = /index.html {"
        asset_marker = "location ~* ^/(js|css|fonts|img)/ {"
        spa_marker = "location / {"

        self.assertIn(index_marker, rendered)
        self.assertIn(asset_marker, rendered)
        index_block = rendered.split(index_marker, 1)[1].split("}", 1)[0]
        self.assertIn("root /usr/share/nginx/html;", index_block)
        self.assertIn('add_header Cache-Control "no-cache";', index_block)

        asset_block = rendered.split(asset_marker, 1)[1].split("}", 1)[0]
        self.assertIn("root /usr/share/nginx/html;", asset_block)
        self.assertIn("try_files $uri =404;", asset_block)
        self.assertIn(
            'add_header Cache-Control "public, max-age=31536000, immutable";', asset_block
        )

        # 入口 HTML 与静态分片规则必须位于 SPA 回退之前，避免被 /index.html 兜底吞掉。
        self.assertLess(rendered.index(index_marker), rendered.index(spa_marker))
        self.assertLess(rendered.index(asset_marker), rendered.index(spa_marker))
        spa_block = rendered.split(spa_marker, 1)[1].split("}", 1)[0]
        self.assertIn("try_files $uri $uri/ /index.html;", spa_block)
        self.assertIn("location ^~ /media/ {", rendered)
        self.assertIn("alias /data/media/;", rendered)

    def test_invalid_cidr_is_rejected(self):
        result = render("10.0.0.0/8;include")

        self.assertNotEqual(result.returncode, 0)
        self.assertIn("非法字符", result.stderr)
        self.assertEqual(result.stdout, "")

    def test_default_client_max_body_size(self):
        result = render("")

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("client_max_body_size 10m;", result.stdout)
        self.assertNotIn("__CLIENT_MAX_BODY_SIZE__", result.stdout)

    def test_custom_valid_client_max_body_size(self):
        for value in ("25m", "10485760"):
            with self.subTest(value=value):
                result = render("", max_body_size=value)

                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn(f"client_max_body_size {value};", result.stdout)

    def test_invalid_or_injected_client_max_body_size_is_rejected(self):
        for value in ("10m;include", "0m", "abc"):
            with self.subTest(value=value):
                result = render("", max_body_size=value)

                self.assertNotEqual(result.returncode, 0)
                self.assertIn("NGINX_CLIENT_MAX_BODY_SIZE", result.stderr)
                self.assertEqual(result.stdout, "")


if __name__ == "__main__":
    unittest.main()
