# 交付物

本目录用于本地交付与 GitHub Releases，不依赖 Git 提交二进制。

| 文件 | 说明 |
| --- | --- |
| `company-video-1.0.14.tar.gz` | Docker 镜像归档（linux/amd64，约 198MB） |
| `videovault-1.0.14-src.tar.gz` | 完整源码与文档归档 |
| `SHA256SUMS` | 上述文件校验值 |

> GitHub 单文件限制 100MB，镜像包已在 `.gitignore` 中排除；发布时请上传到仓库的 **Releases**。

## 加载镜像

```bash
sha256sum -c SHA256SUMS
gunzip -c company-video-1.0.14.tar.gz | docker load
docker images | grep company-video
```

## 版本

- 应用版本：`1.0.14-dev`
- 镜像标签：`company-video:1.0.0`（沿用部署脚本）
- 镜像 ID：`sha256:e073a38132d23e85bb0a48b93eb323472b05aaeeac08d4dbc83b02cb3a7139ec`
- 镜像包 SHA256：`eb465322558ab1bbe5ad434dbf2f70ac4196cc0dd5e42ff7e8ff5d2d29b6d913`
- 源码包 SHA256：`99cd27b34a6657a0c469779266caa5d168d44a6fd3508c32e6639f09d17052f3`
