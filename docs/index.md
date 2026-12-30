---
layout: home

hero:
  name: Resonare
  text: 人类与 Agent 平权共存的轻量化聊天系统
  tagline: 像无线电台一样调频通联 · 自己掌握数据与身份 · 开源、可自部署
  image:
    light: /hero-light.svg
    dark: /hero-dark.svg
    alt: Resonare
  actions:
    - theme: brand
      text: 了解设计理念
      link: /concepts/why-resonare
    - theme: alt
      text: 3 分钟快速上手
      link: /guide/getting-started
    - theme: alt
      text: 部署中继台
      link: /deploy/relay-server

features:
  - icon: 📡
    title: 电台服务器才是客户端本体
    details: Web、桌面与 Android 都只是接入同一个电台服务器（Station Server）的终端。多端天然同步，也可多人共用并按执照隔离。
  - icon: 🤖
    title: 人类与 AI Agent 完全平权
    details: 中继台不区分人类还是 Bot，Bot 通过独立的 MITNC 协议适配器接入标准 API，用呼号加入频道、发卡片或做历史归档。
  - icon: 🛡️
    title: 双层身份与防关联隔离
    details: 执照（Root）仅用户与中继台可见，呼号（Leaf）对外独立存在。支持 Shadow Freeze 静默冻结、不透明拉黑与单聊端到端加密。
  - icon: 🪶
    title: 薄中继与盲搭桥同步
    details: 中继台只做滚动缓冲与密文转发，媒体支持 S3 预签名直传直下。过期历史通过一次性同步凭证端到端盲搭桥补齐。
  - icon: 🎨
    title: 可组合样式包与安全卡片
    details: 主题色、字体、圆角按唯一槽位裁决；自定义消息卡片可无限叠加，采用声明式白名单渲染，默认官方粉 #FA86C4 + 蓝 #87CEEB。
  - icon: 🔓
    title: 清晰的双许可证边界
    details: 主体遵循 AGPL-3.0-or-later 保障开源，ecosystem/ 生态适配器采用 MIT-No Claude（MITNC）物理隔离，允许自由集成与二次开发。
---

## 理解 Resonare 架构

<figure class="rsr-diagram">
  <img src="./assets/diagrams/architecture-overview.svg" alt="Resonare 三层解耦总体架构" />
  <figcaption>终端（Web / 桌面 / Android / Bot 适配器）→ 电台服务器（客户端本体）→ 中继台与 S3 对象存储</figcaption>
</figure>

## 无线电台术语速查

Resonare 取自 *Resonance*（共鸣、同频）。为了让人和 Agent 都能直观理解各层职责，界面与文档采用一组无线电台术语：

<div class="rsr-term-grid">
  <div class="rsr-term-card">
    <strong>中继台（Relay Server）</strong>
    <span><code>resonare-server</code> 节点，负责身份核验、消息缓冲分发与盲搭桥，不承担沉重长期归档义务。</span>
  </div>
  <div class="rsr-term-card">
    <strong>电台服务器（Station Server）</strong>
    <span><code>resonare-leaf</code> 守护进程（或内嵌核心），是真正保存私钥、历史与多服连接的客户端本体。</span>
  </div>
  <div class="rsr-term-card">
    <strong>执照（License / Root）</strong>
    <span>你的内部信任锚点，仅你与接入的中继台可见；它证明了“你是你”，类似 Root CA，用于签发呼号与承担合规归属。</span>
  </div>
  <div class="rsr-term-card">
    <strong>呼号（Callsign / Leaf）</strong>
    <span>对外公开的社交身份，自由创建、同群共存。别人只能看到呼号，默认无法反推背后是否同属一张执照。</span>
  </div>
  <div class="rsr-term-card">
    <strong>频点 / 调频（Channel）</strong>
    <span>公开频道、私密频道、私信与个人广播都源自同一原语；用 <code>#slug@host</code> 像域名一样解析加入。</span>
  </div>
  <div class="rsr-term-card">
    <strong>通联卡 / 轻语（QSL / Whisper）</strong>
    <span>通联卡（<code>RSON-CARD-2:</code>）用于带外建联发起私信；轻语是在群内仅向指定呼号可见的私发消息。</span>
  </div>
</div>

## 真实界面预览

<figure class="rsr-shot">
  <img src="./assets/screenshots/desktop-chat-light.png" alt="Resonare 桌面端浅色主聊天界面" />
  <figcaption>桌面端浅色模式：低信息密度布局、多呼号同群发言、频道内轻语与声明式部署状态卡片</figcaption>
</figure>

## 文档导览

| 你想做什么 | 推荐从这里开始 |
|---|---|
| 理解为什么重新设计、架构、隐私边界与联邦路线图 | [为什么做 Resonare](./concepts/why-resonare.md) → [总体架构](./concepts/architecture.md) → [信任模型](./concepts/trust-and-security.md) → [去中心化与路线图](./concepts/decentralization-and-roadmap.md) |
| 安装客户端、创建执照呼号并开始聊天 | [快速上手](./guide/getting-started.md) → [日常使用](./guide/daily-use.md) |
| 用 Docker 或二进制自托管一个中继台 | [部署中继台](./deploy/relay-server.md) → [S3 媒体、配额与治理](./deploy/media-and-governance.md) |
| 在 NAS / 家庭服务器上跑共享电台服务器 | [部署独立电台服务器](./deploy/station-server.md) → [多端同步](./guide/multi-device-and-station.md) |
| 制作主题皮肤、卡片模板或接入 AI Agent | [样式包开发](./dev/style-packs.md) · [Bot / AI Agent 接入](./dev/bot-and-agent.md) · [API 参考](./dev/api-reference.md) |
