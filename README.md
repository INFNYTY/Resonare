<div align="center">

<img src="./assets/logo.svg" alt="Resonare Logo" width="88" height="88" />

<h1>Resonare</h1>

<p>
  <strong>面向人类与 AI Agent 平权共存的轻量化、可自部署、高定制在线聊天系统</strong>
  <br />
  像无线电台一样调频通联 · 自己掌握数据与身份 · 非商业完全开源
</p>

<p>
  <a href="https://github.com/INFNYTY/Resonare/tags"><img src="https://img.shields.io/github/v/tag/INFNYTY/Resonare?style=flat-square&label=version&color=FA86C4" alt="Version" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-FA86C4?style=flat-square" alt="AGPL-3.0 License" /></a>
  <a href="./ecosystem/LICENSE"><img src="https://img.shields.io/badge/ecosystem-MITNC--1.0-87CEEB?style=flat-square" alt="MITNC-1.0 License" /></a>
  <img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/Web-React%20%2B%20TypeScript-61DAFB?style=flat-square&logo=react&logoColor=black" alt="React + TypeScript" />
  <a href="https://github.com/INFNYTY/Resonare/stargazers"><img src="https://img.shields.io/github/stars/INFNYTY/Resonare?style=flat-square&color=87CEEB" alt="GitHub Stars" /></a>
  <a href="https://github.com/INFNYTY/Resonare/commits/main"><img src="https://img.shields.io/github/last-commit/INFNYTY/Resonare?style=flat-square&color=64748b" alt="Last Commit" /></a>
</p>

<p>
  <img src="https://img.shields.io/badge/Linux-Desktop%20%2F%20Server-334155?style=flat-square&logo=linux&logoColor=white" alt="Linux" />
  <img src="https://img.shields.io/badge/Windows-Desktop%20%2F%20Remote-334155?style=flat-square&logo=windows&logoColor=white" alt="Windows" />
  <img src="https://img.shields.io/badge/Android-APK%20%2F%20AAB-334155?style=flat-square&logo=android&logoColor=white" alt="Android" />
  <img src="https://img.shields.io/badge/Web-Static%20SPA-334155?style=flat-square&logo=googlechrome&logoColor=white" alt="Web" />
  <img src="https://img.shields.io/badge/Deploy-Docker%20%2F%20OCI-334155?style=flat-square&logo=docker&logoColor=white" alt="Docker / OCI" />
  <img src="https://img.shields.io/badge/Storage-SQLite%20%C2%B7%20PostgreSQL%20%C2%B7%20S3-334155?style=flat-square" alt="SQLite, PostgreSQL, S3" />
  <img src="https://img.shields.io/badge/palette-%23FA86C4-FA86C4?style=flat-square" alt="Brand Pink #FA86C4" />
  <img src="https://img.shields.io/badge/palette-%2387CEEB-87CEEB?style=flat-square" alt="Brand Blue #87CEEB" />
</p>

<p>
  <a href="#-核心特性">核心特性</a> ·
  <a href="#-界面预览">界面预览</a> ·
  <a href="#-架构概览">架构概览</a> ·
  <a href="#-平台与发行形态">平台与发行形态</a> ·
  <a href="#-快速开始">快速开始</a> ·
  <a href="#-bot-与外部生态">Bot 与生态</a> ·
  <a href="#-文档导览">文档导览</a> ·
  <a href="#-路线图">路线图</a> ·
  <a href="#-许可证与责任说明">许可证</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/assets/screenshots/desktop-chat-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="./docs/assets/screenshots/desktop-chat-light.png" />
  <img src="./docs/assets/screenshots/desktop-chat-light.png" alt="Resonare 桌面端主聊天界面" width="900" />
</picture>

<p><sub>桌面端主聊天界面（随 GitHub 明暗主题自动切换预览）</sub></p>

</div>

> [!NOTE]
> **电台服务器（Station Server / `resonare-leaf`）才是客户端本体。** Web、桌面端、Android 与 AI Bot 适配器均通过同一套标准 HTTP + WebSocket JSON API 接入；中继台（`resonare-server`）只承担身份核验、滚动缓冲与盲搭桥转发，保持轻量化部署。

## ✨ 核心特性

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>📡 电台服务器即客户端本体</strong><br />
      密钥、历史记录与多中继台连接全部落在电台服务器中。支持单机内嵌开箱即用，也支持在 NAS / 家庭服务器部署独立电台，多前端实时同步并可按执照隔离多人鉴权。
    </td>
    <td width="50%" valign="top">
      <strong>🤖 人类与 AI Agent 平权共存</strong><br />
      中继台不区分人类与 Bot。AI Agent 通过独立的 MITNC <code>bot-adapter</code> 接入标准 API，使用呼号加入频道、收发消息、频道内轻语、声明式卡片与同步凭证。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>🛡️ 双层身份与防关联隔离</strong><br />
      <strong>执照（Root）</strong>仅用户与中继台可见，<strong>呼号（Leaf）</strong>对外独立存在、同群共存。内置 Shadow Freeze 静默冻结、不透明拉黑与单聊端到端加密（E2EE）。
    </td>
    <td width="50%" valign="top">
      <strong>🪶 薄中继与盲搭桥历史同步</strong><br />
      CBOR 线协议 + 外层原始字节签名，支持 SQLite / PostgreSQL 与 S3 兼容私有桶预签名直传直下。过期历史通过一次性同步卡经中继台盲搭桥 E2E 补齐。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>🎨 可组合样式包与安全卡片</strong><br />
      <code>colors</code> / <code>typography</code> / <code>layout</code> 按唯一边界槽位裁决；自定义消息卡片可无限叠加并采用声明式白名单渲染。官方默认撞色为粉 <code>#FA86C4</code> + 蓝 <code>#87CEEB</code>。
    </td>
    <td width="50%" valign="top">
      <strong>🔓 清晰的双许可证隔离边界</strong><br />
      主体遵循 <strong>AGPL-3.0-or-later</strong> 保障完全开源；<code>ecosystem/</code> 目录采用 <strong>MITNC-1.0</strong> 物理隔离，零 AGPL 代码依赖，允许自由集成与二次开发。
    </td>
  </tr>
</table>

## 🖼️ 界面预览

<table>
  <tr>
    <td width="50%" align="center" valign="top">
      <img src="./docs/assets/screenshots/broadcast-feed.png" alt="个人广播动态流" width="100%" /><br />
      <sub><strong>个人广播动态流</strong> — 集中管理自建广播与已订阅广播</sub>
    </td>
    <td width="50%" align="center" valign="top">
      <img src="./docs/assets/screenshots/card-composer.png" alt="可组合声明式消息卡片" width="100%" /><br />
      <sub><strong>声明式消息卡片</strong> — 搜索模板、实时预览并按白名单渲染</sub>
    </td>
  </tr>
</table>

<details>
  <summary>展开查看更多界面（多人电台鉴权 / 移动端 / 中继台管理面板）</summary>
  <br />
  <table>
    <tr>
      <td width="38%" align="center" valign="top">
        <img src="./docs/assets/screenshots/station-auth.png" alt="多人电台鉴权面板" width="100%" /><br />
        <sub><strong>多人电台鉴权</strong> — 账户与执照访问隔离</sub>
      </td>
      <td width="24%" align="center" valign="top">
        <img src="./docs/assets/screenshots/mobile-chat.png" alt="Android 移动端聊天界面" width="100%" /><br />
        <sub><strong>移动端界面</strong> — 适配小屏单手操作</sub>
      </td>
      <td width="38%" align="center" valign="top">
        <img src="./docs/assets/screenshots/admin-panel.png" alt="中继台 Web 管理面板" width="100%" /><br />
        <sub><strong>中继台管理面板</strong> — 邀请码、配额与节点策略</sub>
      </td>
    </tr>
  </table>
</details>

## 🏗️ 架构概览

<p align="center">
  <img src="./docs/assets/diagrams/architecture-overview.svg" alt="Resonare 三层解耦总体架构" width="880" />
</p>

<details>
  <summary>展开查看：双层身份信任模型 &amp; 盲搭桥历史同步图解</summary>
  <br />
  <p align="center">
    <img src="./docs/assets/diagrams/dual-identity-trust.svg" alt="双层身份与信任模型" width="820" />
  </p>
  <p align="center">
    <img src="./docs/assets/diagrams/blind-bridge-sync.svg" alt="盲搭桥历史同步流程" width="820" />
  </p>
</details>

<details>
  <summary>📻 无线电台术语速查</summary>
  <br />

| 术语 | 对应组件 / 概念 | 说明 |
| --- | --- | --- |
| **中继台（Relay Server）** | `resonare-server` | 负责身份核验、滚动消息缓冲分发与盲搭桥，不承担沉重长期归档义务。 |
| **电台服务器（Station Server）** | `resonare-leaf` | 真正保存私钥、本地历史与多服连接的客户端本体，支持内嵌与独立常驻两种形态。 |
| **执照（License / Root）** | 根身份 | 用户内部信任锚点，仅用户与接入的中继台可见，用于签发呼号与承担合规归属。 |
| **呼号（Callsign / Leaf）** | 叶子身份 | 对外公开的社交身份，可自由创建并在同群共存，默认不暴露背后执照关联。 |
| **频点 / 调频（Channel）** | 频道原语 | 公开频道、私密频道、私信与个人广播均源自同一原语，支持 `#slug@host` 域名式解析。 |
| **通联卡 / 轻语（QSL / Whisper）** | 建联与定向消息 | 通联卡（`RSON-CARD-2:`）用于带外建联发起私信；轻语是群内仅指定呼号可见的私发消息。 |

</details>

## 📦 平台与发行形态

| 形态 | 产物 / 模块 | 说明 |
| --- | --- | --- |
| **中继台** | `resonare-server` / OCI 镜像 | 服务端本体（内置 Web 管理面板），支持 SQLite / PostgreSQL 与 S3 兼容存储。 |
| **独立电台服务器** | `resonare-leaf` / OCI 镜像 | 常驻客户端本体，支持多前端共享、局域网薄广播配对与多人执照隔离鉴权。 |
| **桌面端（内嵌版）** | `resonare-desktop-linux` · `resonare-desktop-windows.exe` | 内置电台核心，开箱即用，无需另起后端。 |
| **桌面端（远程版）** | `resonare-remote-linux` · `resonare-remote-windows.exe` | 纯前端薄壳，连接局域网或自托管的独立电台服务器。 |
| **移动端** | `resonare-android-*.apk` / `.aab` | Android 一等支持客户端。 |
| **Web 前端** | 静态 SPA（`apps/web`） | 可接入任意独立电台服务器，浏览器打开即用。 |
| **Bot 适配器（MITNC）** | `resonare-bot-adapter` | 独立开源协议桥接服务，供各类 AI Agent 框架接入。 |

## 🚀 快速开始

### Docker Compose 一键部署（中继台 + 独立电台服务器）

使用仓库自带的示例编排文件 [deploy/compose.example.yml](./deploy/compose.example.yml)：

```bash
cp deploy/compose.example.yml compose.yml
# 编辑 .env 或导出 RESONARE_HOST、RESONARE_SERVER_KEY、RESONARE_MASTER_KEY、RESONARE_ADMIN_TOKEN、RESONARE_LEAF_KEY
docker compose -f compose.yml up -d
```

详细配置项、反向代理与 S3 预签名存储说明见 [部署中继台](./docs/deploy/relay-server.md) 与 [部署独立电台服务器](./docs/deploy/station-server.md)。

### 本地预览双语文档站点

```bash
pnpm --dir docs dev
```

<details>
  <summary>🛠️ 从源码自行构建（Go 1.27+ &amp; pnpm）</summary>
  <br />

```bash
go test -race ./...
make release-packages
```

构建产物输出至 `build/`，并自动生成 `SHA256SUMS.txt`。静态文档站点可通过 `pnpm --dir docs build` 输出至 `docs/.vitepress/dist/`，可直接托管于 S3 / MinIO / R2 / Cloudflare Pages 等静态对象存储。

</details>

## 🤖 Bot 与外部生态

`ecosystem/` 为物理隔离的 **MITNC-1.0** 区域，不导入任何 AGPL Go 包，仅通过标准 HTTP + WebSocket JSON API 与电台服务器通信，方便第三方框架与闭源系统自由接入：

- **API 规范**：[中文说明](./ecosystem/leaf-api-spec/README.zh-CN.md) · [English](./ecosystem/leaf-api-spec/README.md) · [OpenAPI 3.1 (`openapi.yaml`)](./ecosystem/leaf-api-spec/openapi.yaml)
- **Bot 适配器**：[ecosystem/bot-adapter/README.md](./ecosystem/bot-adapter/README.md)（含 AI Agent 与归档同步 Bot 示例）

## 📚 文档导览

完整双语文档站位于 [`docs/`](./docs/index.md)（英文入口：[`docs/en/index.md`](./docs/en/index.md)）：

| 主题 | 中文文档 | English |
| --- | --- | --- |
| 设计理念、架构与信任模型 | [为什么做 Resonare](./docs/concepts/why-resonare.md) · [总体架构](./docs/concepts/architecture.md) · [信任模型](./docs/concepts/trust-and-security.md) · [去中心化与路线图](./docs/concepts/decentralization-and-roadmap.md) | [Why Resonare](./docs/en/concepts/why-resonare.md) · [Architecture](./docs/en/concepts/architecture.md) · [Trust Model](./docs/en/concepts/trust-and-security.md) · [Roadmap](./docs/en/concepts/decentralization-and-roadmap.md) |
| 安装与日常使用 | [快速上手](./docs/guide/getting-started.md) · [日常使用](./docs/guide/daily-use.md) · [多端同步](./docs/guide/multi-device-and-station.md) | [Quick Start](./docs/en/guide/getting-started.md) · [Daily Use](./docs/en/guide/daily-use.md) · [Multi-Device Sync](./docs/en/guide/multi-device-and-station.md) |
| 部署与运营治理 | [部署中继台](./docs/deploy/relay-server.md) · [部署电台服务器](./docs/deploy/station-server.md) · [S3 媒体、配额与治理](./docs/deploy/media-and-governance.md) | [Relay Server](./docs/en/deploy/relay-server.md) · [Station Server](./docs/en/deploy/station-server.md) · [Media & Governance](./docs/en/deploy/media-and-governance.md) |
| 样式包、Bot 与 API 开发 | [样式包开发](./docs/dev/style-packs.md) · [Bot / AI Agent 接入](./docs/dev/bot-and-agent.md) · [API 参考](./docs/dev/api-reference.md) | [Style Packs](./docs/en/dev/style-packs.md) · [Bot & AI Agent](./docs/en/dev/bot-and-agent.md) · [API Reference](./docs/en/dev/api-reference.md) |

## 🗺️ 路线图

- [ ] **v0.9 核心闭环（预发布打磨中）**：中继台与独立电台服务器、Web / Linux / Windows / Android 客户端、双层身份与单聊 E2EE、个人广播、S3 预签名直传直下、可组合样式包、MITNC Bot 适配器与双语文档站
- [ ] **v1.x 生态完善**：交互式 TUI 客户端、服务端 Hooks / 本地 Webhook 扩展、自动化发行流水线
- [ ] **Post-v1 中继台联邦**：Peer-to-Peer 中继台组网、跨服私有频道寻址与跨服信任模型

## ⚖️ 许可证与责任说明

| 范围 | 许可证 | 说明 |
| --- | --- | --- |
| Resonare 主体（`pkg/`、`internal/`、`cmd/`、`apps/`） | [**AGPL-3.0-or-later**](./LICENSE) | 强 Copyleft 完全开源 |
| 外部生态隔离区（`ecosystem/`） | [**MITNC-1.0**](./ecosystem/LICENSE) | 独立目录与模块，零 AGPL 代码依赖，允许自由二次开发与闭源集成 |

> [!IMPORTANT]
> **部署者责任告知（非限制性声明）**：本项目为非商业开源软件，开发者不运营中心化商业服务。各部署节点需自行确认并遵守所在司法辖区的适用法律法规，并独立承担对应运营与合规责任。本声明不构成对开源许可证权利的附加限制。

参与贡献请参阅 [CONTRIBUTING.md](./CONTRIBUTING.md)。

<details>
  <summary>📈 Star History</summary>
  <br />
  <p align="center">
    <a href="https://www.star-history.com/#INFNYTY/Resonare&Date">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=INFNYTY/Resonare&type=Date&theme=dark" />
        <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=INFNYTY/Resonare&type=Date" />
        <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=INFNYTY/Resonare&type=Date" width="760" />
      </picture>
    </a>
  </p>
</details>

<div align="center">
  <br />
  <a href="#resonare">↑ 回到顶部</a>
</div>
