# 部署与运维手册（Ubuntu）

> 目标：可重复部署、数据可备份可恢复、重启后状态保留；启用删除/移动时视频目录需可写。
> 上游 `Dockerfile` 只把已编译二进制拷进 `debian:stable-slim`，**不含 ffmpeg、不含前端构建**，必须替换（见 §2）。
> 文中路径与端口为设计值，标识为「待确认」的需按服务器实际情况替换。

## 1. 部署拓扑

```text
/srv/company-videos/          # 视频根目录：启用删除/移动时以 :rw 挂载；不需要管理功能可改 :ro
/opt/company-video/
├── config/.env               # 部署配置（权限 600，不入 Git）
├── data/                     # SQLite、票据密钥、迁移版本
├── cache/thumbnails/         # 缩略图缓存（可重建）
└── logs/                     # 应用日志
```

- 单容器单进程，端口 `8080`（待确认），不默认暴露公网。
- 数据库、缓存、日志与视频目录**必须分离**，避免对视频目录任何写操作。

## 2. 镜像构建（多阶段）

`deploy/Dockerfile`（已实测构建成功）：

```dockerfile
# 无法直连 Docker Hub 时：--build-arg REGISTRY=docker.m.daocloud.io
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
```

说明：

- `ffmpeg` 与 `ffprobe` 随镜像安装，无需进入容器手工安装（需求 §8.2）。
- 前端在镜像内构建，`dist` 不依赖手工产物（T12）。
- 非 root 运行（UID 10001），只对 `data/cache/logs` 有写权限。
- `entrypoint.sh` 只做启动前检查（目录可写、`ffmpeg -version`、`ffprobe -version`），失败则打印原因并退出非零。

## 3. Compose

`deploy/docker-compose.yml`：

```yaml
name: videovault

services:
  company-video:
    build:
      context: ..
      dockerfile: deploy/Dockerfile
      args:
        REGISTRY: ${REGISTRY:-docker.io}
    image: company-video:1.0.0
    restart: unless-stopped
    env_file:
      - ../config/.env
    ports:
      - "8080:8080"
    environment:
      APP_PORT: "8080"
    volumes:
      - /srv/company-videos:/srv/company-videos:rw      # 原视频：管理功能需可写
      - /opt/company-video/data:/app/data
      - /opt/company-video/cache:/app/cache
      - /opt/company-video/logs:/app/logs
    read_only: true
    tmpfs:
      - /tmp
    security_opt:
      - no-new-privileges:true
    healthcheck:
      test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8080/api/healthz"]
      interval: 30s
      timeout: 5s
      retries: 3
```

写操作约束：

1. 视频目录用 `:ro` 挂载时，系统层拒绝写入，删除/移动/重命名会返回明确错误。
2. 需要管理功能时改为 `:rw`，并确保容器运行用户对目标目录有写权限。
3. API 层不提供上传/转码覆盖能力；删除/移动/重命名仅管理员可用（`docs/architecture.md` §6）。

## 4. 配置项（环境变量）

`deploy/.env.example`：

```ini
APP_PORT=8080
APP_LOG_LEVEL=info
APP_BASE_URL=https://video.example.internal      # 生成播放链接用；无 HTTPS 时填 http://IP:8080

# 数据与缓存（容器内路径，对应卷）
DATA_DIR=/app/data
CACHE_DIR=/app/cache/thumbnails

# 安全
SESSION_SECRET=<32字节随机值，openssl rand -hex 32>
SESSION_SECURE=false                              # 启用 HTTPS 后改 true
TICKET_SECRET=<32字节随机值，openssl rand -hex 32>
ADMIN_INIT_PASSWORD=<首启管理员口令，首次登录后立即修改>
TRUSTED_PROXIES=172.16.0.0/12                      # 反代网段；直连留空

# 缩略图
THUMB_CONCURRENCY=2
THUMB_TIMEOUT_SECONDS=30

# 扫描（P1 定时增量，0 表示关闭）
SCAN_INTERVAL_MINUTES=0
```

> 视频库根目录不再通过环境变量配置：部署后由管理员在「影仓」界面左侧「视频库」旁的 **+** 添加服务器绝对路径，系统会立即扫描其子目录。容器部署时，需要删除/移动时以可写方式挂载视频目录；只需浏览播放可用只读挂载。填写**容器内路径**。

约定：

- 密钥只存在于 `.env` 与容器环境，不写仓库、不写镜像（需求 §8.1）。
- 首次启动若 `ADMIN_INIT_PASSWORD` 为空，应用随机生成并**仅打印一次**到 stdout；已存在用户则忽略该变量。
- 修改 `SESSION_SECRET` 会使所有会话失效；修改 `TICKET_SECRET` 会使未过期播放链接失效（属预期）。

## 5. 首次部署步骤

```bash
# 1) 获取代码
#    git clone <仓库地址> /opt/company-video   或直接拷贝整个项目目录
cd /opt/company-video

# 2) 数据目录（镜像内运行用户 UID=10001，组为 root）
sudo mkdir -p /opt/company-video/{config,data,cache/thumbnails,logs}
sudo chown -R 10001:0 /opt/company-video/data /opt/company-video/cache /opt/company-video/logs
sudo chown root:root /opt/company-video/config
sudo chmod 700 /opt/company-video/config

# 3) 配置
cp deploy/.env.example /opt/company-video/config/.env
chmod 600 /opt/company-video/config/.env
# 编辑 .env：APP_BASE_URL、两枚密钥、初始口令

# 4) 挂载方式：需要删除/移动则确认可写；只浏览可改回 :ro
sudo -u '#10001' touch /srv/company-videos/.write-test && echo "可写：管理功能可用" || echo "只读：删除/移动不可用"

# 5) 构建与启动（Docker Hub 不通时指定镜像源）
sudo env REGISTRY=docker.m.daocloud.io \
  docker compose -f deploy/docker-compose.yml up -d --build

# 6) 健康检查
curl -fsS http://127.0.0.1:8080/api/healthz
# {"db":true,"ffmpeg":true,"ffprobe":true,"status":"ok",...}

# 7) 添加视频目录：登录后点击左侧「视频库」旁的 +，
#    填写容器内路径（例如 /srv/company-videos），系统会自动扫描子目录
```

## 5.1 部署到另一台设备（离线镜像）

服务器没有外网/无法拉取基础镜像时，用镜像归档：

```bash
# A 机（已有镜像）
sudo docker save company-video:1.0.0 | gzip -1 > company-video-1.0.0.tar.gz
ls -lh company-video-1.0.0.tar.gz      # 实测约 198MB

# 传到 B 机
scp company-video-1.0.0.tar.gz user@192.168.1.10:/tmp/

# B 机：导入镜像
gunzip -c /tmp/company-video-1.0.0.tar.gz | sudo docker load
sudo docker images company-video

# B 机：准备目录（UID 10001）
sudo mkdir -p /opt/company-video/{data,cache/thumbnails,logs}
sudo chown -R 10001:0 /opt/company-video

# B 机：启动
sudo docker run -d --name videovault \
  -p 8080:8080 \
  -e APP_BASE_URL=http://192.168.1.10:8080 \
  -e SESSION_SECRET="$(openssl rand -hex 32)" \
  -e TICKET_SECRET="$(openssl rand -hex 32)" \
  -e ADMIN_INIT_PASSWORD='<ADMIN_PASSWORD>' \
  -v /srv/company-videos:/srv/company-videos:rw \
  -v /opt/company-video/data:/app/data \
  -v /opt/company-video/cache:/app/cache \
  -v /opt/company-video/logs:/app/logs \
  --read-only --tmpfs /tmp --security-opt no-new-privileges:true \
  company-video:1.0.0
```

注意：

- 镜像为**服务器构建架构**（本机测试为 linux/amd64）。ARM 设备请在 ARM 机器上构建，或使用 buildx 并解决 CGO 交叉编译。
- `SESSION_SECRET`、`TICKET_SECRET` 必须固定且妥善保存，否则重启/升级后会话与播放链接失效。
- 视频目录默认可写（管理功能需要）；若只浏览播放，可改回只读挂载。界面添加根目录时填写**容器内路径**。
- 升级：`docker load` 新镜像后 `docker rm -f videovault`，再执行同一 `docker run`（`data/cache` 卷保留）。

### 实测结果（Ubuntu 26.04 / Docker 29.10）

| 项 | 结果 |
| --- | --- |
| 构建 | `docker build` 成功，镜像 783MB（含 ffmpeg） |
| 离线包 | `docker save + gzip` 约 198MB |
| 启动 | 容器 Up，健康检查 `db/ffmpeg/ffprobe` 全绿 |
| 扫描 | 7 个真实视频，`added=7, failed=0` |
| 缩略图 | 容器内生成并返回 200 `image/jpeg` |
| 传输 | HEAD 200、Range 206 |
| 重启 | 库、标签、缩略图缓存保留，容器健康 |

## 6. 备份

**必须**使用 SQLite 一致性备份，不能只拷主库文件（会丢 WAL 内容）。

```bash
#!/usr/bin/env bash
# /opt/company-video/backup.sh
set -euo pipefail
STAMP=$(date +%F-%H%M)
DEST=/backup/company-video/$STAMP
mkdir -p "$DEST"

# 应用容器内执行在线备份（sqlite3 .backup 使用备份 API）
docker compose -f /opt/company-video/deploy/docker-compose.yml exec -T company-video \
  sh -c 'command -v sqlite3 >/dev/null || exit 42'
# 若镜像未装 sqlite3，用宿主机对只读副本备份：
docker compose -f /opt/company-video/deploy/docker-compose.yml pause company-video || true
sqlite3 /opt/company-video/data/hidevideo.db ".backup '$DEST/hidevideo.db'"
docker compose -f /opt/company-video/deploy/docker-compose.yml unpause company-video || true

cp /opt/company-video/config/.env "$DEST/env.bak"
find "$DEST" -type f -exec sha256sum {} \; > "$DEST/SHA256SUMS"

# 保留 14 天
find /backup/company-video -mindepth 1 -maxdepth 1 -type d -mtime +14 -exec rm -rf {} +
```

- 缩略图缓存**不必备份**（可按需重建），是否备份取决于生成成本。
- 备份文件放在与数据盘不同的物理盘/网络位置。
- 校验：`sqlite3 backup.db "PRAGMA integrity_check;"` 必须返回 `ok`。

## 7. 恢复

```bash
docker compose -f /opt/company-video/deploy/docker-compose.yml down
cp /backup/company-video/<STAMP>/hidevideo.db /opt/company-video/data/hidevideo.db
rm -f /opt/company-video/data/hidevideo.db-wal /opt/company-video/data/hidevideo.db-shm
docker compose -f /opt/company-video/deploy/docker-compose.yml up -d
curl -fsS http://127.0.0.1:8080/api/healthz
```

恢复后校验：登录、标签列表、任意视频 Range 播放、缩略图命中（未命中会自动重新生成）。

## 8. 升级

```bash
# 1) 备份（§6）
# 2) 拉取代码并构建新镜像
git pull && docker compose -f deploy/docker-compose.yml build
# 3) 滚动替换（单实例即短暂停机）
docker compose -f deploy/docker-compose.yml up -d
# 4) 检查迁移与健康
curl -fsS http://127.0.0.1:8080/api/healthz
docker compose logs --tail=100 company-video
```

- 迁移为「加列 + 建索引 + 回填」，向前兼容；若迁移失败会回滚事务并保持旧库可用（先备份）。
- 回滚：`docker compose down` → 还原备份 → 用旧镜像 `up -d`。

## 9. 替代方案：Go 二进制 + systemd

不要求 Docker 时：

```ini
# /etc/systemd/system/company-video.service
[Unit]
Description=影仓 VideoVault
After=network.target

[Service]
User=companyvideo
Group=companyvideo
WorkingDirectory=/opt/company-video/app
EnvironmentFile=/opt/company-video/config/.env
ExecStart=/opt/company-video/app/hidevideo
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadOnlyPaths=/srv/company-videos
ReadWritePaths=/opt/company-video/data /opt/company-video/cache /opt/company-video/logs
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

需自行安装 `ffmpeg`（Ubuntu：`apt install ffmpeg`）。

## 10. HTTPS（局域网）

- 推荐在容器前加 Caddy/Nginx 反向代理做 TLS，`APP_BASE_URL` 填 `https://域名`，`SESSION_SECURE=true`，`TRUSTED_PROXIES` 填反代网段。
- 反向代理必须透传 `Range`/`If-Range` 头，并**不要**压缩视频响应。
- 若使用 Nginx 且压测表明需要由它发送文件，使用 `X-Accel-Redirect` 内部转发，真实路径通过 `internal` 保护，不得直接暴露（需求 §5.6）。

## 11. 故障排查

| 现象 | 可能原因 | 处理 |
| --- | --- | --- |
| `/api/healthz` 返回 `ffmpeg:false` | 镜像未装 ffmpeg | 重建镜像，确认 Dockerfile 运行时阶段安装 |
| 扫描 `total>0, added=0` | 无 ffprobe 或权限不足 | 查看扫描任务 `detail`；修复工具或目录权限 |
| 缩略图全部失败 | 视频格式无视频流/损坏 | `thumb_status=failed` + `thumb_error` 定位；确认磁盘可写 |
| 播放 401 | 链接过期（默认 4 小时） | 重新从页面申请 |
| 播放 416 | 播放器请求了超出文件范围的字节 | 正常表现；若持续发生检查文件是否被替换 |
| 中文名乱码 | 反向代理未透传原始 URI | 关闭 `merge_slashes`/重写，保持原始编码 |
| 重启后重复生成缩略图 | 缓存键不含 `size/mtime` | 检查缓存键实现（`architecture.md` §4.5） |
| 磁盘增长快 | 旧缩略图未回收 | 运行缓存清理（P1）或按视频 ID 前缀清理 |
| `docker build` 拉取超时（Docker Hub） | 无法访问 registry-1.docker.io | 构建加 `--build-arg REGISTRY=docker.m.daocloud.io`，或在 `/etc/docker/daemon.json` 配置 `registry-mirrors` |
| `permission denied ... docker.sock` | 当前用户不在 docker 组 | 使用 `sudo docker ...`，或 `sudo usermod -aG docker $USER` 后重新登录 |
| 构建卡在 `apt-get install ffmpeg` | Debian 官方源慢/IPv6 | 当前 Dockerfile 已切清华源并强制 IPv4；仍慢时检查容器 DNS |
| 容器启动报 `/app/data` 权限拒绝 | 宿主机卷属主不是 UID 10001 | `sudo chown -R 10001:0 /opt/company-video/{data,cache,logs}` |

日志：结构化 JSON 输出到 stdout（容器日志）与 `logs/app.log`；不记录完整播放令牌与密码。

## 12. 本地开发运行

不依赖 Docker 的最小验证方式（需 Go 1.21+ 与 Node 18+）：

```bash
# 1) 前端构建（产物 frontend/dist，已被 .gitignore 忽略）
cd frontend && npm ci && npm run build && cd ..

# 2) 后端运行（不需要预置视频库，登录后在界面添加）
APP_PORT=18189 \
DATA_DIR=$PWD/.run/data \
CACHE_DIR=$PWD/.run/cache \
SESSION_SECRET=dev-session-secret-0123456789 \
TICKET_SECRET=dev-ticket-secret-0123456789 \
ADMIN_INIT_PASSWORD=<ADMIN_PASSWORD> \
go run .

# 3) 打开 http://127.0.0.1:18189 ，用 admin / <ADMIN_PASSWORD> 登录
# 4) 点击「视频库」旁的 +，填写服务器绝对路径（如 /tmp/hv-videos），系统自动扫描子目录
```

- `frontend/vite.config.ts` 的代理目标默认为 `http://127.0.0.1:18188`，如端口不同需同步修改。
- 本机若缺少 ffmpeg/ffprobe：索引仍可建立，缩略图显示占位图，`/api/healthz` 会返回 `ffmpeg:false`。

