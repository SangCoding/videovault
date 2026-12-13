# 本地播放器调用方案（Launcher）

> 目标：在**访问 Web 的电脑/手机**上启动已安装的播放器（VLC/mpv/PotPlayer/IINA 等）播放服务器原始视频，不由服务器解码。
> 约束：浏览器不能直接执行本地程序；必须由用户点击触发自定义协议；不得绕过浏览器/系统安全提示；不得拼接 shell 命令。

## 1. 为什么不直接给播放器一个 URL

外部播放器不携带浏览器 Cookie，直接使用 `/api/videos/:id/stream` 会 401。若把会话 Cookie 放进 URL，等于把长期凭据泄漏到播放器日志、命令历史、播放列表。

因此采用**两段式授权**：

1. Web 会话申请一张**短时、单次**票据；
2. Launcher 用票据兑换**限时、可多次 Range** 的流 URL。

## 2. 协议规范

```text
companyvideo://play?s=<server-alias>&t=<ticket>
```

| 参数 | 规则 | 说明 |
| --- | --- | --- |
| scheme | 固定 `companyvideo` | Windows/macOS/Linux 注册同一 scheme |
| host | 固定 `play` | 其他 host 一律拒绝 |
| `s` | `[a-z0-9_-]{1,32}` | **服务器别名**，取值为 Launcher 配置中的 key；URI 中不出现真实 URL，避免开放重定向 |
| `t` | `[A-Za-z0-9_-]{20,128}` | 票据，由 `POST /api/videos/:id/play-ticket` 签发，10 分钟有效、单次使用 |

不接受任何其他参数。`t` 只允许出现在 query，禁止出现在 path。

## 3. 时序

```mermaid
sequenceDiagram
  actor U as 用户
  participant W as Web 页面
  participant S as 服务端
  participant L as Launcher
  participant P as VLC/mpv/PotPlayer

  U->>W: 点击「本地播放」
  W->>S: POST /api/videos/42/play-ticket（Cookie 会话）
  S-->>W: {ticket:"...", expires_in:600}
  W->>U: 触发 companyvideo://play?s=srv1&t=...
  U->>L: 系统按协议启动 Launcher
  L->>L: 校验 scheme/host/别名/票据格式
  L->>S: POST /api/play/exchange {"ticket":"..."}
  S->>S: 校验哈希、未使用、未过期 → 标记已用
  S-->>L: {stream_url:"https://host/api/videos/42/stream?st=...", expires_in:14400, filename:"..."}
  L->>L: 校验 stream_url 与配置 base_url 同源
  L->>P: 参数数组启动：vlc <stream_url>
  P->>S: GET/HEAD + 多次 Range
  S-->>P: 206 Partial Content / 416
```

要点：

- 票据**单次**使用，防止被录制后重放；流令牌**多次**使用，因为播放器会发几十次 Range。
- 流令牌 4 小时有效，覆盖长视频与暂停；过期后播放器重新请求会 401，用户回到页面重新点击即可。
- 服务端不信任 `s`：交换接口只认票据，令牌中已绑定 `video_id`，不接受客户端指定视频。

## 4. 服务端接口

### 4.1 签发票据

```http
POST /api/videos/42/play-ticket
Cookie: hidevideo_session=...
```

```json
{"ticket": "Q2xvdWQyMDI2...", "expires_in": 600, "video_id": 42}
```

- 仅登录用户；`member` 即可（播放不需要管理员）。
- 每用户每分钟最多 20 次签发（防刷库）。

### 4.2 兑换

```http
POST /api/play/exchange
Content-Type: application/json

{"ticket": "Q2xvdWQyMDI2..."}
```

```json
{"stream_url": "https://video.example.internal/api/videos/42/stream?st=eyJ2Ijo0Mn0.signature", "expires_in": 14400, "filename": "EMS系统介绍.mp4"}
```

失败：`401 {"error":"票据无效或已使用","code":"TICKET_INVALID"}`；`410` 过期；`429` 频率限制。
该接口**不需要 Cookie**，但只接受票据，且交换后票据立即失效。

### 4.3 流令牌校验

`GET/HEAD /api/videos/42/stream?st=...`：

- 校验 HMAC 签名与 `exp`，并确认 `v == :id`，否则 `401`。
- 不查库（避免每片 Range 一次 SQLite 写/读）。
- 与 Cookie 会话二选一，二者都无则 `401`。

## 5. Launcher 设计

独立 Go module（`launcher/`），不依赖服务端代码，可交叉编译 Windows/macOS/Linux。

### 5.1 配置

`launcher.json`（Windows：`%APPDATA%\CompanyVideo\launcher.json`；macOS：`~/Library/Application Support/CompanyVideo/`；Linux：`~/.config/companyvideo/`）：

```json
{
  "servers": {
    "srv1": {
      "name": "示例视频库",
      "base_url": "https://video.example.internal",
      "insecure_tls": false
    }
  },
  "players": {
    "vlc": {
      "path": "C:\\Program Files\\VideoLAN\\VLC\\vlc.exe",
      "args": ["{url}"]
    },
    "mpv": {
      "path": "C:\\Program Files\\mpv\\mpv.exe",
      "args": ["{url}"]
    }
  },
  "default_player": "vlc"
}
```

规则：

- `servers` 是唯一可信来源；URI 只能引用其 key。
- `args` 只允许 `{url}` 占位符，运行时替换为校验后的 URL；不允许 URI 注入额外参数。
- `base_url` 必须是 `https://`；`http://` 仅当显式 `allow_http: true` 且为私有网段（10/8、172.16/12、192.168/16）时可用。

### 5.2 处理流程与校验

```text
argv[1] → url.Parse
  必须 scheme=companyvideo && host=play
  s 必须匹配 ^[a-z0-9_-]{1,32}$ 且存在于 config.servers
  t 必须匹配 ^[A-Za-z0-9_-]{20,128}$
→ POST {base_url}/api/play/exchange（10s 超时，禁止重定向）
→ 校验返回的 stream_url：
    scheme 与 base_url 相同
    host 与 base_url 相同（含端口）
    path 以 /api/videos/ 开头
→ 启动播放器
```

- 进程启动：`exec.Command(player.Path, player.Args...)`，**参数数组**，绝不经过 shell（`cmd /c`、`sh -c` 一律禁用）。
- 播放器路径必须是绝对路径且文件存在、可执行。
- 不把票据写日志；日志记录 `ticket[:6]+"…"`、时间、结果码。

### 5.3 错误码与用户可见提示

| 码 | 含义 | 提示 |
| --- | --- | --- |
| 100 | URI 格式非法 | 「播放链接无效，请回到网页重新点击」 |
| 101 | 未知服务器别名 | 「未配置该服务器，请检查 launcher.json」 |
| 102 | 票据无效/已使用 | 「授权已失效，请重新点击播放」 |
| 103 | 网络失败/超时 | 「无法连接服务器，请检查网络或 VPN」 |
| 104 | 播放器不存在 | 「未找到 VLC，请安装或在配置中指定路径」 |
| 105 | 播放器启动失败 | 「播放器启动失败，详见日志」 |

错误弹窗提供「打开配置文件」「查看日志」按钮，避免用户无从下手。

### 5.4 协议注册

| 平台 | 方式 | 卸载 |
| --- | --- | --- |
| Windows | `HKCU\Software\Classes\companyvideo`：`URL Protocol=""`，`shell\open\command="<abs>\launcher.exe" "%1"` | 删除该注册表键 |
| macOS | `.app` 包内 `Info.plist` 增加 `CFBundleURLTypes`（scheme `companyvideo`） | 删除 app |
| Linux | `~/.local/share/applications/companyvideo.desktop` 含 `MimeType=x-scheme-handler/companyvideo;` + `xdg-mime default companyvideo.desktop x-scheme-handler/companyvideo` | 删除 desktop 文件并 `update-desktop-database` |

Windows 使用 `HKCU` 无需管理员权限；首次点击协议会弹出浏览器「是否打开」确认，属于正常行为，不绕过。

## 6. 移动端方案

浏览器对自定义协议的限制因浏览器而异，不能假定「点击即拉起」。分两档：

### 6.1 方案 A：轻量 Android 客户端（推荐，需确认）

- Kotlin 单 Activity，注册 `companyvideo` scheme，逻辑与桌面 Launcher 一致（交换票据→ `Intent.ACTION_VIEW` + `setDataAndType(uri, "video/*")`）。
- 由系统播放器选择器让用户选 MX Player / VLC / mpv，不绑定单一 App。
- 未安装客户端：网页复制流链接（4 小时有效）或使用内置播放器。
- 验收需覆盖：Chrome/Edge/国产浏览器对 scheme 的拦截、未安装播放器、切后台中断。

### 6.2 方案 B：直接 Intent（不推荐作为唯一方案）

`intent://...#Intent;scheme=https;type=video/mp4;end` 只能打开 HTTP URL，无法携带票据交换，且无法保证播放器支持 Range 与格式。仅作为方案 A 不可行时的补充。

### 6.3 iOS/iPadOS

- 不假定第三方播放器可被 scheme 直接调用；需实机验证目标播放器（如 VLC 的 `vlc-x-callback://`、Infuse 的 `infuse://`）是否支持网络 URL 与 Range。
- 若终端包含 iOS 且为首版必需，需先确认可安装的播放器清单，再决定是否提供专用客户端或「下载到本地播放」的回退。
- 回退路径：Safari 内置播放（仅 H.264/HEVC 且容器兼容时）+「复制链接」。

## 7. 安全清单（对照需求 §5.5 / §8.1）

| 要求 | 实现 |
| --- | --- |
| 只允许预配置服务器 | URI 只带别名，`base_url` 来自配置 |
| 只允许预配置播放器 | `players` 白名单，路径绝对、存在性校验 |
| 拒绝任意命令/路径/shell 拼接 | `exec.Command` 参数数组；`args` 仅 `{url}` 占位 |
| 无长期凭据进 URL | 票据 10 分钟单次；流令牌 4 小时且不含用户身份明文 |
| 不记录完整 Token | 日志截断到前 6 字符 |
| 过期/撤销有明确处理 | 102/103 错误码 + 重新申请入口 |
| HTTPS 优先 | `base_url` 强制 https，`http` 需显式开关且限私有网段 |
| 未安装播放器有提示 | 104 + 打开配置文件指引 |

## 8. 验收用例（T07）

| 编号 | 场景 | 通过标准 |
| --- | --- | --- |
| L1 | Windows + VLC 正常播放 | 点击后 3 秒内拉起 VLC 并开始播放 |
| L2 | 播放中拖动到任意位置 | 进度条拖动 10 次均正常（多次 Range） |
| L3 | 票据过期（>10 分钟后再点） | 弹「授权已失效」并可从网页重新播放 |
| L4 | 票据重放（同一 URI 二次点击） | 第二次被拒绝（单次使用） |
| L5 | 播放器未安装 | 弹 104 提示，不静默失败 |
| L6 | 非法 URI（改 `s`/注入参数） | 拒绝并记录，不发起任何请求 |
| L7 | 网络中断后恢复 | 播放器自行重连 Range；令牌未过期时可继续 |
| L8 | Android 实机 | 点击后由系统选择器拉起已装播放器；未装客户端有复制链接回退 |

> L1–L7 为设计验收项，尚未实机执行（无设备环境），执行结果记录到 `test-report.md`。
