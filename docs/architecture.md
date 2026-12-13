# 技术架构设计

> 基线：HideVideo `main@10c8f3f7`，单体 Go + Gin + GORM + SQLite，前端 Vue 3。
> 原则：复用优先、最小改动、不引入新中间件、不修改原始视频目录、不默认转码。
> 本文描述目标架构与主要模块边界。

## 1. 架构决策

| 决策 | 结论 | 理由 |
| --- | --- | --- |
| 服务形态 | 单个 Go 二进制 + SQLite 文件，同进程托管前端静态资源 | 满足「单体优先」，部署最简；不引入 Redis/独立搜索 |
| 索引数据源 | 文件系统为权威，SQLite 仅存索引与业务元数据 | 需求 §5.1；避免目录被「虚构分类」 |
| 目录浏览 | 实时 `Readdir`，按需加载，不用数据库缓存目录 | 空目录、新增目录必须立刻可见（R02） |
| 视频传输 | `http.ServeContent`（Range/206/416/HEAD），**不转码** | 需求 §5.6；大文件零内存加载 |
| 元数据 | `ffprobe -print_format json`，`context` 超时，失败降级入库 | 失败不得阻断扫描（§5.2） |
| 缩略图 | 后台队列 + 有限并发 + 重试 + 状态字段 + 内容指纹命名 | R04；浏览请求不触发 ffmpeg |
| 本地播放 | 播放票据 + 客户端协议 `companyvideo://` + 独立 Launcher | R03；播放器无法继承 Cookie |
| 前端 | 新建 Vue 3 + Vite 源码工程，产出 `frontend/dist` | 上游无源码，T12 必须满足 |
| 迁移 | AutoMigrate 增列 + 显式唯一索引 + 版本记录表 | 不重建、不清库（§12） |

## 2. 目标模块图

```mermaid
flowchart TD
  B[PC / 手机浏览器<br/>Vue 3 SPA] -->|REST + Cookie| API[Gin 路由]
  L[客户端 Launcher<br/>companyvideo://] -->|交换票据| API
  L -->|启动| P[VLC / mpv / PotPlayer]
  P -->|Range 请求 + 流票据| API

  subgraph 服务端
    API --> AUTH[auth 中间件<br/>会话 + 角色]
    API --> BROWSE[browse 目录浏览<br/>实时 Readdir]
    API --> SCAN[scanner 扫描任务<br/>增量 + 错误隔离]
    API --> META[metadata ffprobe<br/>超时 + JSON 解析]
    API --> THUMB[thumbnail 队列<br/>并发 2 / 重试 3]
    API --> TAG[tag 标签<br/>CRUD + 关联]
    API --> TICKET[ticket 票据<br/>HMAC + 单次交换]
    API --> STREAM[stream 传输<br/>ServeContent]
  end

  BROWSE --> FS[(视频根目录 只读)]
  STREAM --> FS
  SCAN --> FS
  SCAN --> DB[(SQLite)]
  META --> DB
  THUMB --> CACHE[(缩略图缓存目录)]
  THUMB --> DB
  TAG --> DB
  TICKET --> DB
  SCAN -->|exec 参数数组| FF[ffprobe]
  THUMB -->|exec 参数数组| FM[ffmpeg]
```

## 3. 目录与文件规划（相对上游的实际路径）

保持上游扁平结构，不重排包；新增文件按下表落位。

```text
.
├── main.go                       # 路由注册：新增 HEAD、thumbnail、ticket、browse、scan 状态、healthz
├── config/config.go              # 改为环境变量驱动（保留原结构体以减小改动面）
├── database/
│   ├── database.go               # 打开 DB + WAL + busy_timeout + 迁移调用
│   └── migrate.go                # 新增：显式索引/回填/版本记录
├── models/models.go              # Video 增列与索引标签；新增 ScanJob / ThumbJob / PlayTicket
├── handlers/
│   ├── auth.go                   # 加固：密钥来自环境、Cookie 安全属性、Origin 校验、限流
│   ├── library.go                # 扫描改为异步任务；封面接口移除或改内部调用
│   ├── video.go                  # 列表改用 relative_path；删除/重命名 handler 保留但不注册
│   ├── tag.go                    # 补 trim/规范化、PUT 覆盖式更新、批量
│   ├── browse.go                 # 新增：实时目录浏览、面包屑
│   ├── thumbnail.go              # 新增：缩略图读取（鉴权）+ 状态查询
│   ├── ticket.go                 # 新增：票据签发与交换
│   └── stream.go                 # 新增：视频流（从 video.go 迁出并重写）
├── utils/
│   ├── safepath.go               # 新增：根目录内相对路径解析（防穿越/符号链接）
│   ├── meta.go                   # 新增：ffprobe 超时 + JSON 结构化解析（替代正则）
│   ├── thumbnail.go              # 新增：抽帧实现（被队列调用）
│   ├── scanner.go                # 新增：遍历 + 增量判定 + 任务状态
│   └── search.go                 # 保留
├── frontend/                     # 新建 Vue 3 源码工程（上游仅剩 dist）
│   ├── package.json
│   ├── vite.config.ts
│   ├── index.html
│   └── src/
│       ├── main.ts / App.vue
│       ├── api/client.ts
│       ├── stores/session.ts
│       ├── views/{Login,Folder,Tag,Search,Settings}.vue
│       └── components/{FolderTree,Breadcrumbs,VideoGrid,VideoCard,TagEditor,TagSidebar,PlayerDialog,EmptyState}.vue
├── launcher/                     # 独立 Go module：客户端启动器
│   ├── go.mod
│   ├── main.go
│   ├── config.go                 # 允许的服务器/播放器白名单
│   └── platform/{windows,linux,darwin}.go
├── deploy/
│   ├── Dockerfile
│   ├── docker-compose.yml
│   ├── .env.example
│   └── systemd/company-video.service
└── docs/                         # 本文档目录
```

**实际落地差异（第一轮）**：

- 前端实际结构为 `frontend/src/{api.ts,session.ts,store.ts,router.ts,styles.css}`、`components/{Icon,FolderNode,FolderTree,VideoCard,TagEditor,TagManager,PlayerDialog}.vue`、`views/{Login,Browse,Settings}View.vue`；`stores/` 目录未使用（会话与全局状态用 `reactive` 单例）。
- `launcher/` 尚未创建（票据链路已完成，启动器属于 M4）。
- `frontend/dist` 已从 Git 移除并加入 `.gitignore`，由 `npm run build` 或 Docker 镜像生成。

## 4. 关键设计

### 4.1 路径安全（`utils/safepath.go`）

所有「库内路径」一律使用**相对路径 + 正斜杠**，客户端绝不出现在 URL 中的绝对路径。

```go
// Resolve 把库内相对路径解析为可安全打开的真实路径
func Resolve(root, rel string) (string, error)
```

规则（按顺序）：

1. `rel` 为 `""` 表示库根；否则必须不是绝对路径（拒绝 `/`、`\`、Windows 盘符）。
2. 以 `/` 拆分，拒绝 `.`、`..`、空段（除根）、含 `\x00` 的段。
3. `filepath.Join(root, rel)` 后再次确认 `strings.HasPrefix(joined, root+string(os.PathSeparator))`。
4. 逐段 `os.Lstat`，若为符号链接则拒绝（默认不跟随，§5.1）；需要时通过配置开关放开，但放开后必须 `filepath.EvalSymlinks` 并重新做前缀校验。
5. 返回错误统一为 `ErrPathEscape`，由 handler 映射为 `404`（不泄漏服务器路径）。

`Video` 记录不再依赖 `filepath` 列做访问控制；`filepath` 仅作调试/兼容保留，不参与鉴权判断。

### 4.2 目录浏览（`handlers/browse.go`）

`GET /api/libraries/:id/folders?path=<rel>`

- 实时 `os.ReadDir`，一次只返回**直接子目录**（按需加载，避免大目录全量渲染）。
- 子目录附带 `has_children`（`ReadDir` 一次判断）与 `video_count`（DB 统计直接子项，可关闭）。
- 库根返回库名作为根节点；面包屑由请求路径生成，不依赖索引。
- 空目录返回 `folders: []`、`videos: []` 与 `exists: true`，前端显示「空目录」而非错误。
- 排序：目录名 `strings.ToLower` 升序，中文按字节序稳定排序（与文件管理器一致）。

```json
{
  "library": {"id": 1, "name": "示例视频库"},
  "path": "产品培训/EMS",
  "parent": "产品培训",
  "breadcrumbs": [{"name": "示例视频库", "path": ""}, {"name": "产品培训", "path": "产品培训"}],
  "folders": [{"name": "2024年度", "path": "产品培训/EMS/2024年度", "has_children": true}],
  "videos_total": 2
}
```

### 4.3 索引与扫描（`utils/scanner.go`）

状态机：`pending → running → done | failed | canceled`，每个库同时只允许一个任务。

触发方式：管理员在界面「视频库」旁点击 **+** 添加根目录后自动触发（`POST /api/libraries` 内部调用同一扫描器）；也可在设置页手动重新扫描。启动时不再依据环境变量自动建库。

`POST /api/libraries/:id/scan` → 立即返回 `202 {"job_id": 12, "state":"running"}`；`GET /api/libraries/:id/scan` → 最近一次任务进度。

单文件处理流程：

1. `WalkDir` 遍历（不跟随符号链接），按扩展名过滤：`.mp4 .mkv .mov .avi .ts .m4v .webm`（可配置追加 `.wmv .flv`）。
2. 计算 `relative_path`，查 `(library_id, relative_path)`。
3. 已存在且 `size`、`mtime` 均未变 → `skipped++`，不调用 ffprobe。
4. 新增或变化 → `ffprobe`（15s 超时）：
   - 成功：写入 `duration/width/height/codec`、`status=ok`，投递缩略图任务。
   - 无视频流：`status=no_video_stream`，不投递缩略图。
   - 超时/损坏/权限：`status=probe_error|probe_timeout|unreadable`，**仍然入库**，错误写入 `status_detail`；不中断任务。
5. 单个文件 panic/错误只累计 `failed` 与 `errors[]`（最多保留 200 条），任务继续。
6. 遍历结束后，本库未出现的记录标记 `status=missing`（不删除、不丢标签）；管理端「清理索引」为独立操作（P1）。

`ScanJob` 字段：`id, library_id, state, total, added, updated, skipped, failed, error_count, started_at, finished_at, detail`。
定时增量扫描（P1）：进程内 `time.Ticker`（默认关闭，`SCAN_INTERVAL=0`）。

### 4.4 元数据（`utils/meta.go`）

```go
type ProbeResult struct {
    Duration float64
    Width, Height int
    Codec, Format string
    HasVideoStream bool
}
func Probe(ctx context.Context, path string) (ProbeResult, error)
```

- `exec.CommandContext(ctx, "ffprobe", "-v","error","-print_format","json","-show_format","-show_streams","--",path)`，**参数数组**，路径前加 `--` 防参数注入。
- JSON 结构化解析（替代上游正则），只取 `streams[]` 中第一个 `codec_type=="video"` 与 `format.duration`。
- 找不到 `ffprobe`（`exec.ErrNotFound`）→ 全局标记 `metadata_unavailable`，任务仍完成，前端提示「元数据不可用」。

### 4.5 缩略图（队列）

- 表 `thumb_jobs(id, video_id, state, attempts, last_error, created_at, updated_at)`；`Video.thumb_status` 为冗余快照便于列表查询。
- 队列实现：有界 channel（容量 1024）+ `THUMB_CONCURRENCY`（默认 2）worker；启动时把 `thumb_status IN ('pending','failed') AND thumb_retry < 3` 的记录重新入队（重启复用缓存、失败可重试）。
- 抽帧：`t = duration*0.2`，夹取到 `[1, duration-1]`；`duration<=1` 用 `0`；首次失败换 `t=0` 重试一次。
- 命令：`ffmpeg -y -ss <t> -i <abs> -frames:v 1 -vf scale=320:180:force_original_aspect_ratio=decrease -q:v 4 <cache>/<key>.jpg`，30s 超时，`stderr` 截断 500 字符存 `thumb_error`。
- 缓存键：`thumb_{videoID}_{size}_{mtimeUnix}.jpg`，文件内容变化即换键，旧文件由「缓存清理」任务回收（P1）；缓存目录与视频目录分离。
- 浏览接口：`GET /api/videos/:id/thumbnail` → 校验会话/票据 → 命中则 `ServeContent`（带 `ETag`、`Cache-Control: private, max-age=86400`）；未就绪返回 `202` + `Retry-After`，前端显示占位图。
- 禁止把缩略图写进视频根目录。

### 4.6 标签

复用 `Tag` + `VideoTag`（复合主键即唯一约束），仅做行为加固：

- 名称 `strings.TrimSpace`，禁止空，长度 ≤ 50，长度按 rune 计；查重不限大小写（`COLLATE NOCASE` 仅对 ASCII 生效，中文靠精确匹配）。
- 新增 `PUT /api/videos/:id/tags` 覆盖式设置（事务内比对差集，避免并发重复），保留原有 `POST/DELETE` 兼容。
- 删除标签：先删 `video_tags` 关联再软删标签；不触碰文件。
- 标签列表附 `video_count`（子查询），供侧栏展示（P1 可开关）。

### 4.7 播放票据（`handlers/ticket.go`）

目标：外部播放器无法携带会话 Cookie，需可撤销、有时效的 URL。

```mermaid
sequenceDiagram
  participant W as Web(已登录)
  participant S as 服务
  participant L as Launcher
  participant P as 播放器
  W->>S: POST /api/videos/42/play-ticket
  S-->>W: {ticket, expires_in: 600}
  W->>L: 打开 companyvideo://play?s=srv1&t=<ticket>
  L->>S: POST /api/play/exchange {server, ticket}
  S-->>L: {stream_url: ".../api/videos/42/stream?st=<token>", expires_in: 14400}
  L->>P: vlc <stream_url>
  P->>S: 多次 Range 请求
  S-->>P: 206 分片
```

- `ticket`：32 字节随机 + HMAC，落库 `play_tickets(ticket_hash, video_id, user_id, expires_at, used_at)`；10 分钟有效、**单次交换**，哈希入库（不存明文）。
- `st`（流令牌）：`base64url(payload) + "." + HMAC(secret)`，`payload={v:videoID, exp, iat, n:nonce}`，4 小时有效、允许多次 Range；校验只看签名与过期，不查库，避免每片 Range 查库。
- 撤销：改密/登出时可清空 `play_tickets`；`st` 依赖 `TICKET_SECRET` 轮换失效（轮换需重启，文档说明）。
- 密钥来源：`TICKET_SECRET` 环境变量，未设置时启动生成一次并写入数据目录（`ticket.secret`，权限 0600），避免硬编码。
- 不记录完整 token 到日志；日志只记 `video_id` 与令牌前 6 字符。

### 4.8 视频传输（`handlers/stream.go`）

```go
func StreamVideo(c *gin.Context) {
    // 1) 认证：会话 Cookie 或 ?st=<stream token>
    // 2) 取库根 + relative_path → safepath.Resolve
    // 3) os.Open + Stat
    // 4) http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), f)
}
```

- 显式注册 `GET` 与 `HEAD`（gin 不会为 GET 自动挂 HEAD，这是上游 D5 的根因）。
- 该路由**不放在** `AuthMiddleware` 分组内，由 handler 自行校验「会话 Cookie 或 `st` 流令牌」；否则外部播放器永远无法通过。
- `ServeContent` 自动处理 `Range`、`206`、`416`、`Content-Range`、`Content-Length`、`If-*` 条件请求；不读取整文件。
- `Content-Type` 按扩展名映射（mp4/mkv/webm/mov/avi/ts/m4v），无法识别用 `application/octet-stream`。
- 附加头：`Accept-Ranges: bytes`（ServeContent 自动）、`X-Content-Type-Options: nosniff`、`Cache-Control: private, no-store`（避免代理缓存原始资料）。
- 不设置 `Content-Disposition: attachment`，播放器按 URL 处理。
- 4GB+：`os.File` + `Seek` 天然支持；不涉及 `io.ReadAll`。测试用例见 `test-report.md`。
- 明确移除转码分支；如需 Web 兼容转码单独立项。

### 4.9 认证与授权

- 会话：`gin-contrib/sessions` + Cookie store，密钥来自 `SESSION_SECRET`；Cookie 设置 `HttpOnly`、`SameSite=Lax`、`Secure`（`SESSION_SECURE=true` 或检测到 TLS 时）。
- 密码：bcrypt（保留）；**删除 `PasswordPlain` 字段的写入**（迁移保留字段但不写入，注释标记废弃）。
- 角色：`admin` / `member`。`admin`：库管理、扫描、用户管理；`member`：浏览、标签编辑、播放。
- 变更类请求（POST/PUT/PATCH/DELETE）增加 `Origin`/`Referer` 同源校验中间件，弥补 SameSite 在部分浏览器的差异。
- 登录限流：内存计数（IP + 用户名），5 次失败锁 10 分钟（复用上游 `LoginAttempt` 结构，默认开启）。
- 首启口令：`ADMIN_INIT_PASSWORD` 未设置时随机生成并打印到 stdout 一次（不写入仓库、不再使用 `admin123`）。
- API 级移除（不注册路由）：`DELETE /api/videos/:id`、`PUT /api/videos/:id/filename`、`/actors/*`、`/comments/*`、`PUT /api/videos/:id/rating`、`POST /api/libraries`、`DELETE /api/libraries/:id` 之外的写操作按角色限制。

## 5. 数据模型变更

保留上游表名与主键；只做**追加**，不重建。

### 5.1 `videos` 追加列

| 列 | 类型 | 说明 |
| --- | --- | --- |
| `relative_path` | TEXT NOT NULL DEFAULT '' | 相对库根，正斜杠，唯一性组成 |
| `size` | INTEGER DEFAULT 0 | 字节 |
| `mtime` | INTEGER DEFAULT 0 | Unix 秒，用于增量判断 |
| `status` | TEXT DEFAULT 'ok' | `ok/missing/unreadable/no_video_stream/probe_error/probe_timeout` |
| `status_detail` | TEXT | 错误摘要（≤500 字符） |
| `thumb_status` | TEXT DEFAULT 'pending' | `pending/ok/failed/skipped` |
| `thumb_path` | TEXT | 缓存相对路径 |
| `thumb_updated_at` | DATETIME | 生成时间 |
| `thumb_error` | TEXT | 最近一次失败原因 |
| `thumb_retry` | INTEGER DEFAULT 0 | 重试次数 |
| `content_hash` | TEXT | 体积+首尾分块哈希，P1 移动识别用 |

索引：

```sql
CREATE UNIQUE INDEX IF NOT EXISTS idx_videos_lib_relpath ON videos(library_id, relative_path);
CREATE INDEX IF NOT EXISTS idx_videos_thumb_status ON videos(thumb_status);
CREATE INDEX IF NOT EXISTS idx_videos_lib_status ON videos(library_id, status);
```

迁移步骤（`database/migrate.go`，事务内执行，先备份）：

1. `AutoMigrate` 追加列（GORM 只加不删）。
2. 回填 `relative_path`：对 `relative_path=''` 的记录，用所属库 `path` 前缀裁剪 `filepath`；失败则置 `status='probe_error'` 并在日志告警。
3. 去重：同一 `(library_id, relative_path)` 保留 ID 最小者，其余标记 `status='missing'`（不物理删除，避免误伤标签）。
4. 建唯一索引。
5. 写入 `schema_migrations(version, applied_at)` 记录版本号。

### 5.2 新表

| 表 | 关键字段 | 用途 |
| --- | --- | --- |
| `scan_jobs` | id, library_id, state, total, added, updated, skipped, failed, detail, started_at, finished_at | 扫描进度与诊断 |
| `thumb_jobs` | id, video_id(uniq), state, attempts, last_error, updated_at | 缩略图队列持久化 |
| `play_tickets` | id, ticket_hash(uniq), video_id, user_id, expires_at, used_at | 票据单次交换 |
| `schema_migrations` | version, applied_at | 迁移版本 |

`Folder` 表保留但不再作为目录树数据源（避免与真实文件系统不一致）；`actors/video_actors/comments` 保留表结构，路由不注册，UI 不展示。

## 6. API 映射（现有 → 目标）

| 方法 | 路径 | 状态 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/auth/login` | 复用+加固 | 限流、Secure Cookie、去除明文密码 |
| GET | `/api/auth/check` | 复用 | 返回 `{is_login,username,role}` |
| POST | `/api/auth/logout` | 复用 | 清会话 |
| GET | `/api/libraries` | 复用+收敛 | `member` 不返回 `path` 绝对路径 |
| POST | `/api/libraries` | **新增（管理员）** | 添加根目录：校验绝对路径存在且为目录，写入后立即触发扫描 |
| GET | `/api/libraries/:id/folders` | **新增** | 实时目录浏览（替代 `/api/videos/folders`） |
| GET | `/api/videos` | 改造 | `library_id`、`folder`（相对路径）、`recursive`（P1）、`tag_ids`、`keyword`、分页、排序 |
| GET | `/api/videos/:id` | 复用+加固 | 返回 `tags`、`relative_path`、`status` |
| GET | `/api/videos/:id/thumbnail` | **新增** | 鉴权缩略图（替代 `/covers/*`） |
| POST | `/api/videos/:id/play-ticket` | **新增** | 签发 10 分钟单次票据 |
| POST | `/api/play/exchange` | **新增** | 无会话，凭票据换取 4 小时流令牌 |
| GET/HEAD | `/api/videos/:id/stream` | 重写 | ServeContent + 会话或 `st` 令牌；显式 HEAD |
| GET | `/api/tags` | 复用+增强 | 附 `video_count` |
| POST | `/api/tags` | 复用+加固 | trim、去重、长度校验 |
| PATCH | `/api/tags/:id` | 新增别名 | 与 `PUT /api/tags/:id` 等价（需求示例用 PATCH） |
| DELETE | `/api/tags/:id` | 复用 | 仅删关联与标签 |
| GET | `/api/videos/:id/tags` | 复用 | — |
| PUT | `/api/videos/:id/tags` | **新增** | 覆盖式设置（事务） |
| POST/DELETE | `/api/videos/:id/tags[/:tagId]` | 复用 | 兼容单条增删 |
| POST | `/api/libraries/:id/scan` | 改造 | 异步，返回 `202 + job_id` |
| GET | `/api/libraries/:id/scan` | **新增** | 最近任务状态 |
| GET | `/api/healthz` | **新增** | 存活 + DB ping + ffmpeg/ffprobe 可用性（不暴露路径） |
| DELETE | `/api/videos/:id` | **移除** | 禁止修改原始资料（§8.1） |
| PUT | `/api/videos/:id/filename` | **移除** | 同上 |
| `/api/actors/*`、`/api/comments/*`、`PUT /:id/rating` | 移除 | 非目标 |
| `/covers/*` | **移除** | 改为鉴权 thumbnail 接口 |

统一错误体：`{"error": "用户可读信息", "code": "MACHINE_CODE"}`；`401` 未登录、`403` 无权限、`404` 不存在或路径越界、`416` Range 越界（由 ServeContent 产生）、`503` 元数据工具缺失。

## 7. 前端设计（新建源码工程）

- 技术栈：Vue 3 `<script setup>` + TypeScript + Vite 5 + Vue Router 4；不引入 UI 框架，使用原生 CSS（体积小、无额外依赖风险）。
- 布局：顶栏（库名、搜索、用户菜单）+ 左栏（目录树 / 标签页签切换）+ 主区（面包屑 + 缩略图网格）。
- 移动端（`<768px`）：左栏折叠为抽屉，视频卡片两列，按钮触控高度 ≥ 44px。
- 数据流：`api/client.ts` 统一封装 `fetch`（`credentials: 'include'`）+ 401 跳登录 + 错误提示；不引 Pinia，会话状态用 `reactive` 单例。
- 目录树：懒加载（展开时请求 `folders?path=`），缓存已加载节点；空目录显示图标而非空白。
- 视频卡片：缩略图（`image` + `loading="lazy"`，`202` 时轮询一次后退化为占位）、文件名（两行截断 + `title` 全文）、时长/格式/分辨率、标签 chips、「本地播放」「标签」按钮。
- 本地播放：点击 → `POST play-ticket` → 尝试 `window.location = 'companyvideo://play?s=<alias>&t=<ticket>'` → 同时弹出「未安装启动器？复制链接」对话框（5 秒内未失焦视为未安装，给出回退）。
- Web 回退播放：`<video controls>` 指向 `stream` 接口；`error` 事件提示「该格式浏览器不支持，请使用本地播放器」。
- 标签编辑：抽屉内多选 + 新建输入框（回车提交），移动端全宽按钮。
- 状态反馈：骨架屏（加载）、空目录/无搜索结果、请求失败重试按钮。
- 构建产物：`vite build` 输出到 `frontend/dist`，与现有 `main.go` 的托管路径一致，无需改服务端静态目录。

## 8. 非目标与关闭项

- 不实现转码、上传、删除、重命名、移动、影视刮削、演员、评分、评论、公开分享。
- 不做多租户与细粒度目录权限（P2）。
- 不引入 Nginx（除非压测证明需要，届时用 `X-Accel-Redirect` 且内部路径不可外达）。
- 不改动上游 `models.Folder`/`Actor`/`Comment` 表结构，仅不使用。

## 9. 性能与容量假设

- 目标：10,000 视频、5 层目录、单库；扫描全量 < 10 分钟（含 ffprobe），增量 < 1 分钟（无变化时仅 stat）。
- 传输：单流 4GB 文件拖动无整文件内存占用；10 路并发以 `ServeContent` 零拷贝发送，主要瓶颈为磁盘与带宽。
- SQLite：`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA synchronous=NORMAL;`，写操作短事务；缩略图状态更新批量提交（每 50 条或 1s）。
- 缩略图：2 并发、30s 超时，10,000 个视频预计 2–6 小时生成完毕（取决于磁盘与 CPU），不阻塞浏览。

> 以上为设计目标，不是实测数据；压测结果将写入 `test-report.md`。
