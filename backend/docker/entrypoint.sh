#!/bin/sh
set -eu

media_root="${MEDIA_ROOT:-/data/media}"
python /app/docker/bootstrap_default_media.py \
    --media-root "${media_root}" \
    --source /app/assets/default-avatar.png

exec "$@"
