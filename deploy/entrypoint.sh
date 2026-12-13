#!/bin/sh
set -e

for tool in ffmpeg ffprobe; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "[entrypoint] 警告：未找到 $tool，缩略图或元数据将不可用" >&2
  fi
done

mkdir -p "${DATA_DIR:-/app/data}" "${CACHE_DIR:-/app/cache/thumbnails}"
exec /app/hidevideo
