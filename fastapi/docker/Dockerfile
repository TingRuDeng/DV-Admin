ARG PYTHON_IMAGE=python:3.11-slim-bookworm@sha256:528257d48c1da0dcecc2e725d1ae34498d60c965f1241e39cd6a85a8859bdf84
FROM ${PYTHON_IMAGE} AS builder
RUN apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ghcr.io/astral-sh/uv:0.8.13@sha256:4de5495181a281bc744845b9579acf7b221d6791f99bcc211b9ec13f417c2853 /uv /usr/local/bin/uv
ENV UV_PROJECT_ENVIRONMENT=/opt/venv UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
WORKDIR /build
COPY pyproject.toml uv.lock README.md ./
COPY app ./app
RUN uv sync --frozen --no-dev --no-editable

FROM ${PYTHON_IMAGE}
ENV PATH="/opt/venv/bin:$PATH" VIRTUAL_ENV=/opt/venv UPLOAD_DIR=/data/media \
    PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /opt/venv /opt/venv
COPY --from=builder /usr/local/bin/uv /usr/local/bin/uv
COPY docker/default-avatar.png ./assets/default-avatar.png
COPY docker/bootstrap_default_media.py ./docker/bootstrap_default_media.py
COPY docker/entrypoint.sh ./docker/entrypoint.sh
RUN groupadd -g 10001 appgroup && useradd -u 10001 -g appgroup appuser \
    && mkdir -p /app/uploads /app/logs /data/db /data/media \
    && chmod 0755 /app/docker/entrypoint.sh /app/docker/bootstrap_default_media.py \
    && chown 10001:10001 /app/uploads /app/logs /data/db /data/media
USER 10001:10001
EXPOSE 8000
HEALTHCHECK --interval=10s --timeout=6s --start-period=10s --retries=3 \
    CMD python -c "import urllib.request; urllib.request.urlopen('http://localhost:8000/health/ready', timeout=5)" || exit 1
ENTRYPOINT ["/app/docker/entrypoint.sh"]
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000", "--workers", "4", "--no-proxy-headers"]
