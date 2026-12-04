#!/bin/sh
set -eu

media_root="${UPLOAD_DIR:-/data/media}"
python /app/docker/bootstrap_default_media.py \
    --media-root "${media_root}" \
    --source /app/assets/default-avatar.png

exec "$@"
