<<<<<<< HEAD
# 影仓 · VideoVault

> 局域网优先的视频资料管理系统：不迁移、不转码，按原始目录与标签管理视频。

影仓（VideoVault）是一个轻量的自托管视频资料库。它把服务器上已有的视频目录索引成可浏览、可搜索的资料库，提供缩略图、标签、浏览器内播放和本地播放器唤起，适合团队、实验室、家庭 NAS 等局域网场景。

- **原目录即结构**：不移动、不重命名原始文件，按现有文件夹浏览
- **双入口**：目录树 + 标签，同一批视频两种组织方式
- **浏览器 / 本地播放器**：MP4/H.264 直接播放；MKV/HEVC 等可交给 VLC、mpv、PotPlayer（需安装兼容的协议启动器，或复制播放链接）
- **持久化缩略图**：FFmpeg 预生成，重启不重复生成
- **可管理**：管理员可批量移动、删除视频，重命名/删除目录（需要可写挂载）
- **单容器部署**：Go + SQLite + Vue 3，无 Redis、无外部数据库

## 功能

| 模块 | 能力 |
| --- | --- |
| 目录浏览 | 逐层进入目录；目录卡片显示包含子目录的视频总数 |
| 搜索 | 目录名 / 文件名 / 标签 / 全部；默认目录名；全部模糊匹配，支持多关键词 |
| 标签 | 多标签、标签筛选、标签管理 |
| 缩略图 | FFmpeg 生成 640×360 JPEG；缓存持久化；旧尺寸自动重建 |
| 播放 | 浏览器内播放（Range 流）；本机播放器协议唤起/复制链接（需启动器），票据授权 |
| 排序 | 文件名、修改时间、时长、大小；支持升序/降序 |
| 密度 | 紧凑 4 列 / 标准 2 列 / 大图 1 列 |
| 管理 | 管理员选择视频、移动、删除；目录长按/右键菜单：打开、重命名、删除 |
| 安全 | 登录会话、管理员权限、同源校验、路径逐段校验；支持只读部署 |

## 技术栈

- 后端：Go 1.22+、Gin、GORM、SQLite（CGO）、FFmpeg / FFprobe
- 前端：Vue 3、Vue Router、Vite、TypeScript
- 部署：单二进制 / Docker 单容器；前端静态资源由 Go 服务托管

## 快速开始

### 方式一：源码运行

要求：Go 1.22+、Node.js 20+、ffmpeg/ffprobe。

```bash
git clone https://github.com/your-org/videovault.git
cd videovault

# 构建前端
cd frontend
npm ci
npm run build
cd ..

# 运行
export APP_PORT=8080
export APP_BASE_URL=http://127.0.0.1:8080
export DATA_DIR=./data
export CACHE_DIR=./cache/thumbnails
export SESSION_SECRET="$(openssl rand -hex 32)"
export TICKET_SECRET="$(openssl rand -hex 32)"
export ADMIN_INIT_PASSWORD='请改成强密码'

go build -o videovault .
./videovault
```

打开 `http://127.0.0.1:8080`，用 `admin` 和初始化密码登录，然后在左侧「视频库」添加服务器上的视频根目录。

### 方式二：Docker

```bash
cp deploy/.env.example config/.env
# 编辑 config/.env，至少设置 SESSION_SECRET、TICKET_SECRET、ADMIN_INIT_PASSWORD

docker compose -f deploy/docker-compose.yml up -d --build
```

默认挂载：

```text
宿主机视频目录        -> /srv/company-videos   （界面添加根目录时填这个容器内路径）
/opt/company-video/data  -> /app/data          （SQLite）
/opt/company-video/cache -> /app/cache         （缩略图）
/opt/company-video/logs  -> /app/logs
```

只浏览、不管理文件时，把视频挂载改成 `:ro` 即可；删除/移动/重命名会返回明确的只读提示。

## 配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `APP_PORT` | `8080` | 监听端口 |
| `APP_BASE_URL` | `http://127.0.0.1:8080` | 对外访问地址，影响播放票据 |
| `DATA_DIR` | `./data` | SQLite 数据目录 |
| `CACHE_DIR` | `./cache/thumbnails` | 缩略图缓存目录 |
| `SESSION_SECRET` | 随机 | 会话签名密钥，重启需保持不变 |
| `TICKET_SECRET` | 随机 | 播放票据签名密钥 |
| `ADMIN_INIT_PASSWORD` | 随机并打印到日志 | 首次初始化管理员密码 |
| `THUMB_CONCURRENCY` | `2` | 缩略图并发生成数 |
| `THUMB_WIDTH` / `THUMB_HEIGHT` | `640` / `360` | 缩略图尺寸 |

> `SESSION_SECRET` 或 `TICKET_SECRET` 改动会导致登录失效、旧播放链接失效。

## 目录结构

```text
.
├── main.go                 # 入口、路由、健康检查
├── config/                 # 环境配置
├── database/               # SQLite 初始化与迁移
├── handlers/               # HTTP 接口
├── models/                 # 数据模型
├── utils/                  # 路径校验、扫描、缩略图、播放票据
├── frontend/               # Vue 3 源码（构建后由 Go 托管 dist）
├── deploy/                 # Dockerfile、compose、systemd
├── docs/                   # 架构、API、部署、设计、测试
└── release/                # 镜像包与校验值（本地交付，Git 忽略）
```

## 文档

- [架构设计](docs/architecture.md)
- [设计与关键取舍](docs/design.md)
- [API 参考](docs/api.md)
- [部署说明](docs/deployment.md)
- [本机播放器协议](docs/player-launcher.md)
- [公开测试记录](docs/test-report.md)
- [需求背景](docs/requirements.md)
- [变更记录](CHANGELOG.md)
- [安全说明](SECURITY.md)

## 安全与边界

- 所有目录/文件操作都会做路径清洗与逐段校验，禁止逃出视频库根目录
- 删除/移动/重命名仅管理员可用；删除为物理删除，需要二次确认
- 默认建议只读挂载；需要文件管理时再改 `:rw`，并确保容器运行用户对目标目录有写权限
- 系统不提供上传、转码覆盖、重命名视频文件的能力
- 详细说明见 [SECURITY.md](SECURITY.md)

## 开发

```bash
# 后端
go build ./...
go test ./...

# 前端开发（代理 /api 到 127.0.0.1:18188）
cd frontend
npm ci
npm run dev
```

## 许可证与致谢

本项目基于 [pureages/HideVideo](https://github.com/pureages/HideVideo) 二次开发，遵循 MIT 许可证，见 [LICENSE](LICENSE)。

上游版权归其作者所有；本仓库在原项目基础上完成了界面、搜索、播放、目录管理与部署等方面的改造。第三方依赖遵循各自许可证。
=======
# videovault
私有化的视频媒体中心，在浏览器访问，可根据视频库目录或者标签来播放视频。
>>>>>>> 630337106fce2ae98ad52f6789a5e1cfab6ec1e9
