# 多阶段构建：Vue 3 → Go → 运行时
# 无法直连 Docker Hub 时用：--build-arg REGISTRY=docker.m.daocloud.io
ARG REGISTRY=docker.io

FROM ${REGISTRY}/library/node:20-bookworm-slim AS web
WORKDIR /web
COPY frontend/package*.json ./
RUN npm ci --registry=https://registry.npmmirror.com
COPY frontend/ ./
RUN npm run build

FROM ${REGISTRY}/library/golang:1.22-bookworm AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/hidevideo .

FROM ${REGISTRY}/library/debian:bookworm-slim
ENV DEBIAN_FRONTEND=noninteractive
# 国内网络访问 deb.debian.org 较慢，构建阶段切换到清华源并强制 IPv4
RUN set -eux; \
    if [ -f /etc/apt/sources.list.d/debian.sources ]; then \
        sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g' /etc/apt/sources.list.d/debian.sources; \
    fi; \
    apt-get -o Acquire::ForceIPv4=true update; \
    apt-get -o Acquire::ForceIPv4=true install -y --no-install-recommends \
        ffmpeg ca-certificates tzdata curl; \
    rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=build /out/hidevideo /app/hidevideo
COPY --from=web /web/dist /app/frontend/dist
COPY deploy/entrypoint.sh /app/entrypoint.sh

RUN chmod +x /app/hidevideo /app/entrypoint.sh \
    && useradd -r -u 10001 -g root app \
    && mkdir -p /app/data /app/cache/thumbnails /app/logs \
    && chown -R 10001:0 /app/data /app/cache /app/logs

USER 10001
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/api/healthz || exit 1

ENTRYPOINT ["/app/entrypoint.sh"]
