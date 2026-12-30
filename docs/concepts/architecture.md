# 总体架构与平权模型

如果你只记住一句话来理解 Resonare 的架构，那就是：

> **前端 UI 不是客户端；电台服务器（Station Server / `resonare-leaf`）才是客户端的本体。**

传统聊天软件常常把网络长连接、加密解密、本地数据库全塞进界面进程里，结果 Web、桌面、移动端和 Bot 各自一套实现，同步困难、接口分裂。Resonare 直接把“客户端后端”抽出来成为独立实体，叫做 **电台服务器（Station Server）**。

<figure class="rsr-diagram">
  <img src="../assets/diagrams/architecture-overview.svg" alt="Resonare 三层解耦总体架构" />
  <figcaption>三层解耦：所有终端形态与 Bot 适配器均通过 HTTP + WS JSON 连接到电台服务器</figcaption>
</figure>

## 三层各自负责什么？

### 第一层：终端与生态层（薄外壳）

无论你打开浏览器、桌面软件、Android App，还是运行一个 AI Agent 适配器（以及后续规划中的 TUI 终端客户端），它们都**不直接连接中继台**，而是统一通过标准的 **HTTP + WebSocket JSON API** 与电台服务器通信：

- **Web 静态应用（`apps/web`）**：React + TypeScript + 外部 Store，纯静态托管即可使用。
- **桌面与 Android 薄壳（`apps/mygo-app`）**：基于 `egoist/mygo` 的轻外壳，提供两种发行形态：
  - **一体化内嵌包**：内置 `pkg/leafembed`，开机即用，零额外配置（单人模式，免强制登录）。
  - **远程直连包（`-tags remote`）**：连接你在 NAS / 家用主机上常驻的独立电台服务器。
- **TUI 终端原型（`cmd/resonare-tui`，v1.x 规划）**：仓库内已保留极简命令行 REPL 原型，暂不包含在 v1.0.0 首发包中，完整交互式 TUI 计划在后续版本完善。
- **Bot 适配器（`ecosystem/bot-adapter`）**：MITNC 协议转换器，与人类 UI 走完全相同的 API。

### 第二层：电台服务器（客户端本体）

`resonare-leaf` 负责一切“真正属于你自己”的状态：

- **本地加密保险库**：用 Argon2id + XChaCha20-Poly1305 密封保存所有执照（Root）与呼号（Leaf）的私钥。
- **本地 SQLite 数据库**：持久化历史消息、已保存通联卡、已安装样式包和 SHA-256 表情包缓存。
- **多中继台并发连接**：同一台电台服务器可同时接入多个中继台；若多个不同执照同时绑定**同一个中继台**，会自动分配互不冲突的 `serverId`（不会产生覆盖）。
- **多人访问控制**：部署为独立共享服务时，可开启轻量账号鉴权，按执照（`allowedRoots`）严格隔离 API 与 WebSocket 事件流。
- **多端实时状态同步**：任何终端修改频道、呼号、样式包、表情或联系人时，电台服务器都会广播 `station.state_changed` 事件，所有打开的标签页自动刷新。

### 第三层：中继台服务端（薄中继 + 缓冲区）

`resonare-server` 刻意保持克制与轻量：

- **CBOR 线协议 + 外层原始字节签名（Opaque Payload Signing）**：消息体由发送端编码原始字节后签名，中继台原样转发与归档，不做破坏性重编码。
- **窄 `Store` 接口**：默认提供 SQLite（单机零依赖）与 PostgreSQL（多节点或高并发）两套适配器，通过统一契约测试保证行为一致。
- **可挂接对象存储**：多媒体优先走 S3 兼容私有桶的**预签名 URL 直传直下**，避免大文件流量压垮中继台带宽；也支持本地目录回退。
- **盲搭桥（Blind Bridge）**：帮助两个客户端在 NAT 背后完成端到端加密历史补齐，中继台只转发密文。

## 一切都是“频道原语”

Resonare 没有为群聊、私聊、个人动态分别堆砌三套割裂的消息系统。它们在底层都是**同一个频道原语**加上不同的可见性与转发规则：

```mermaid
flowchart LR
  P["频道原语 (Channel)"] --> PUB["公开频道 (public)\n可通过 #slug@host 解析加入"]
  P --> PRIV["私密频道 (private)\n需携带 joinToken 调频加入"]
  P --> DM["私信频道 (dm)\n双方 E2EE + 防探测生命周期"]
  P --> BC["个人广播 (personal)\n每呼号默认 1 个，支持成员评论"]
  PUB --> W["频道内轻语 (targetLeaf)\n同群仅目标呼号可见"]
```

这种统一原语带来了一个非常清爽的结果：引用、@提及、撤回、表情包、附件与声明式消息卡片只需实现一次，就能在所有会话类型里自然工作。

## 人机平权为什么“天生干净”？

在 Resonare 中继台的视角里，没有 `HumanUser` 和 `BotAccount` 两张表——**一切消息发送者都只是一个持有签名私钥的呼号**。

如果某个中继台部署者基于合规或社区治理需要了解谁是自动化程序，可以在管理面板开启 `requireBotDeclaration`（**约定上报，非密码学强制**），让规范的 Bot 适配器主动声明自身属性。整个生态因此同时兼顾了自由度与部署者透明度。
