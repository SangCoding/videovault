# API 参考

- 基础路径：`/api`
- 除 `/auth/login`、`/healthz` 外均需要登录会话
- 修改类接口需要同源校验；管理员接口还需要 `admin` 角色
- 请求/响应均为 JSON（流接口除外）

## 认证

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/auth/login` | `{username,password,remember_me?}`，建立会话 |
| POST | `/auth/logout` | 退出并清除会话 |
| GET | `/auth/check` | 当前登录状态与角色 |

```bash
curl -c cookie.txt -X POST http://127.0.0.1:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<ADMIN_PASSWORD>"}'
```

## 视频库与目录

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/libraries` | 登录 | 视频库列表 |
| POST | `/libraries` | admin | `{name,path}` 添加根目录并扫描 |
| GET | `/libraries/:id/folders?path=` | 登录 | 当前目录的直接子目录 |
| GET | `/libraries/:id/folders?path=&recursive=1&keyword=` | 登录 | 递归目录（用于目录名搜索/移动目标） |
| DELETE | `/libraries/:id/folders?path=` | admin | 删除目录及其视频文件 |
| PATCH | `/libraries/:id/folders` | admin | `{path,name}` 重命名目录 |
| GET | `/libraries/:id/scan` | 登录 | 扫描状态 |
| POST | `/libraries/:id/scan` | admin | 触发增量扫描 |

目录响应中的 `video_count` 统计该目录（含子目录）下的视频数。

```json
{
  "library": {"id": 1, "name": "示例视频库"},
  "path": "产品培训",
  "parent": "",
  "breadcrumbs": [
    {"name": "示例视频库", "path": ""},
    {"name": "产品培训", "path": "产品培训"}
  ],
  "folders": [
    {"name": "EMS", "path": "产品培训/EMS", "has_children": false, "video_count": 1}
  ],
  "exists": true
}
```

## 视频

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/videos` | 登录 | 列表/搜索/排序/分页 |
| GET | `/videos/:id` | 登录 | 视频详情 |
| GET | `/videos/:id/thumbnail` | 登录 | 缩略图 JPEG |
| POST | `/videos/:id/play-ticket` | 登录 | 签发短期播放票据 |
| GET | `/videos/:id/stream?st=` | 票据 | Range 流 |
| POST | `/videos/move` | admin | `{ids:[],target:"目录相对路径"}` |
| DELETE | `/videos/:id` | admin | 物理删除文件与索引 |

### 列表参数

| 参数 | 说明 |
| --- | --- |
| `library_id` | 视频库 ID |
| `folder` | 当前目录相对路径 |
| `folder_set=1` | 只返回该目录直接视频 |
| `keyword` | 关键词，多个用空格分隔 |
| `field` | `folder` / `name` / `tag` / `all`，默认 `name` |
| `sort` | `name` / `mtime` / `duration` / `size` |
| `order` | `asc` / `desc` |
| `page` / `page_size` | 分页，`page_size` 最大 200 |

```bash
curl -b cookie.txt \
  'http://127.0.0.1:8080/api/videos?library_id=1&folder=产品培训&folder_set=1&sort=size&order=desc'
```

## 标签

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/tags` | 登录 | 标签列表（含视频数） |
| POST | `/tags` | admin | 新建标签 |
| PUT/PATCH | `/tags/:id` | admin | 修改标签 |
| DELETE | `/tags/:id` | admin | 删除标签（不删除视频） |
| GET | `/videos/:id/tags` | 登录 | 视频标签 |
| PUT/POST | `/videos/:id/tags` | 登录 | 设置/添加标签 |
| DELETE | `/videos/:id/tags/:tagId` | 登录 | 移除标签 |

## 用户与设置

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/users/me` | 登录 | 当前用户 |
| PUT | `/users/password` | 登录 | `{old_password,new_password}`，新密码至少 8 位 |

## 健康检查

`GET /healthz` 无需登录：

```json
{"db": true, "ffmpeg": true, "ffprobe": true, "status": "ok", "version": "1.0.14-dev"}
```

## 错误格式

```json
{"error": "人类可读信息", "code": "MACHINE_CODE"}
```

常见错误码：

| code | HTTP | 说明 |
| --- | --- | --- |
| `UNAUTHORIZED` | 401 | 未登录或会话失效 |
| `FORBIDDEN` | 403 | 需要管理员 |
| `BAD_PATH` | 400 | 路径非法或越界 |
| `FOLDER_NOT_FOUND` | 404 | 目录不存在 |
| `FOLDER_EXISTS` | 409 | 重命名目标已存在 |
| `MOVE_EXISTS` | 409 | 目标目录同名文件 |
| `DELETE_FAILED` | 500 | 删除失败（含只读挂载） |
| `MOVE_FAILED` | 500 | 移动失败 |
| `FOLDER_DELETE_FAILED` | 500 | 删除目录失败 |
| `FOLDER_RENAME_FAILED` | 500 | 重命名失败 |
| `WEAK_PASSWORD` | 400 | 新密码不足 8 位 |
| `OLD_PASSWORD_WRONG` | 400 | 旧密码错误 |

## 播放票据流程

1. `POST /videos/:id/play-ticket` 获取短期票据
2. 浏览器播放：使用返回的 `stream_url`（带 `st` 参数）
3. 本机播放器：使用 `videovault://play?ticket=...` 或下载的 `.m3u`
4. 票据过期或签名不符时返回 403
