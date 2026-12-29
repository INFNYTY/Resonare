# Resonare

面向人类与 AI Agent 平权共存的轻量化、可自部署、高定制在线聊天系统。

> **电台服务器（Station Server / `resonare-leaf`）才是客户端本体**；Web、桌面、Android、TUI 与 AI Bot 适配器均通过标准 HTTP + WebSocket JSON API 平权接入。

<p align="center">
  <img src="./docs/public/diagrams/architecture-overview.svg" alt="Resonare 三层解耦总体架构" width="880" />
</p>

## 核心特性

- **人机平权**：中继台不区分人类与 Bot，Bot 通过独立的 MITNC `bot-adapter` 接入标准 API，可发消息、轻语、声明式卡片与历史同步凭证。
- **双层身份与防关联**：**执照（Root）**仅用户与中继台可见，**呼号（Leaf）**对外独立存在、同群共存；支持 Shadow Freeze 静默冻结、不透明拉黑与单聊 E2EE。
- **轻量化薄中继**：CBOR 线协议 + 外层原始字节签名，SQLite / PostgreSQL 双存储，S3 兼容私有桶预签名直传直下，过期历史走一次性同步卡盲搭桥 E2E 补齐。
- **多端与多人共享**：支持内嵌电台（开箱即用）与独立电台服务器（多前端实时同步、按执照隔离多人鉴权、局域网匿名薄广播配对）。
- **可组合样式包**：`colors` / `typography` / `layout` 唯一边界槽位 + 可无限叠加的声明式安全卡片模板（默认粉 `#FA86C4` + 蓝 `#87CEEB`）。

## 文档站点（可静态托管至 S3）

完整文档（含架构设计、信任模型、快速上手、部署指南、样式包与 Bot 教程、真实界面截图与 SVG/Mermaid 图表）位于 `docs/`：

```bash
pnpm --dir docs dev
pnpm --dir docs build
```

构建产物位于 `docs/.vitepress/dist/`，保持标准 `.html` 路由，可直接上传至 S3 / MinIO / R2 / Cloudflare Pages 静态网站托管。

若挂载在子路径（如 `/docs/`），构建时指定环境变量：

```bash
DOCS_BASE=/docs/ pnpm --dir docs build
```

## 快速构建与发行包（NixOS）

```bash
nix develop
go test -race ./...
make release-packages
```

构建 Android APK / AAB：

```bash
nix develop .#android
make mygo-build-android
```

## 相关链接

- **API 规范（MITNC）**：[ecosystem/leaf-api-spec/README.md](./ecosystem/leaf-api-spec/README.md) · [openapi.yaml](./ecosystem/leaf-api-spec/openapi.yaml)
- **Bot 适配器（MITNC）**：[ecosystem/bot-adapter/README.md](./ecosystem/bot-adapter/README.md)
- **Docker Compose 示例**：[deploy/compose.example.yml](./deploy/compose.example.yml)
- **贡献规范**：[CONTRIBUTING.md](./CONTRIBUTING.md) · **Agent 协作指南**：[AGENTS.md](./AGENTS.md)

## 许可证与部署者责任声明

| 范围 | 许可证 | 说明 |
|---|---|---|
| Resonare 主体（`pkg/`、`internal/`、`cmd/`、`apps/`） | **AGPL-3.0-or-later** | 强 Copyleft 完全开源 |
| 外部生态隔离区（`ecosystem/`） | **MIT-No Claude (MITNC)** | 独立目录与模块，零 AGPL 代码依赖，允许自由二次开发与闭源集成 |

> **部署者责任告知（非限制性声明）**：本项目为非商业开源软件，开发者不运营中心化商业服务。各部署节点需自行确认并遵守所在司法辖区的适用法律法规，并独立承担对应运营与合规责任。本声明不构成对开源许可证权利的附加限制。
