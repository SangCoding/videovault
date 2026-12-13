# 贡献指南

## 开发环境

- Go 1.22+
- Node.js 20+
- FFmpeg / FFprobe（缩略图与元数据）

```bash
# 后端
go build ./...
go test ./...

# 前端
cd frontend
npm ci
npm run build
```

前端开发模式会把 `/api` 代理到 `127.0.0.1:18188`，可修改 `frontend/vite.config.ts`。

## 提交改动

1. Fork 仓库并从 `main` 创建分支
2. 保持改动聚焦，避免无关格式化
3. 涉及接口或行为变更时同步更新 `docs/` 与 `CHANGELOG.md`
4. 提交前执行 `go build ./...`、`go test ./...`、`npm run build`
5. 提交 PR，说明动机、行为和验证方式

## 代码风格

- Go 使用 `gofmt`
- Vue/TS 遵循现有组合式 API、`<script setup>` 风格
- 不引入重型基础设施；保持单进程、单数据库
- 新增文件操作必须做路径校验与权限检查

## 许可证

贡献即表示同意以 MIT 许可证发布。请保留上游版权声明与许可证文本。

## 上游

本项目基于 [pureages/HideVideo](https://github.com/pureages/HideVideo) 二次开发；提交前请确认没有引入不兼容许可证的代码或资源。
