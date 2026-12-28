# AGENTS.md

本文件面向接手 Resonare 仓库的 AI Agent，帮助快速理解项目边界与开发纪律。

## 项目定位与架构地图

Resonare 是一个非商业、完全开源、可自部署的轻量化在线聊天系统，核心目标是**人类与 AI Agent 平权共存**。内部设计稿存放在本地已忽略的 `dev_doc/` 目录中（如存在可优先查阅）。

- `pkg/crypto`：标准库与 `golang.org/x/crypto` 密码学原语、域分隔签名、ECIES 与行绑定 AEAD。
- `pkg/protocol`：服务端与叶子服务共享的 CBOR 线协议、外层 `SignedObject` 包裹签名、控制面/数据面帧、类域名频道寻址与邀请码。
- `internal/server`：中继服务端领域逻辑、窄 `store` 接口（SQLite 默认 + PostgreSQL）、`media`（S3 兼容 / 本地回退）、`hooks` 扩展接缝。
- `internal/leaf`：叶子服务（客户端本体），承载多服连接、多根身份、本地 SQLite、局域网薄广播配对与 HTTP+WS JSON Leaf API。
- `cmd/resonare-server`、`cmd/resonare-leaf`、`cmd/resonare-tui`：服务端、叶子服务与可选 TUI 入口。
- `apps/web`：React + TypeScript + Vite 静态前端（`useSyncExternalStore` 外部状态层）。
- `apps/admin-web`：服务端管理面板（构建后经 `embed.FS` 嵌入服务端）。
- `apps/mygo-app`：独立 `go.mod` 的 `egoist/mygo` 薄壳（Linux / Windows / Android），严禁业务绑定 `mygo.Bind`。
- `ecosystem/`：**MIT-No Claude (MITNC)** 物理隔离区，严禁导入任何主体 AGPL Go 包，仅通过 HTTP + WS JSON Leaf API 交互。

## 编程纪律（Agent 必须遵守）

1. **不写注释**：不编写解释性代码注释（仅允许 `//go:embed` 等真实编译器指令）。如代码需要注释才能读懂，应通过重构命名、拆小函数和清晰路径表达意图。
2. **高内聚、低耦合**：每个文件与包只承担单一清晰职责；领域逻辑只依赖窄接口，不耦合具体数据库、传输或壳框架。
3. **常量集中**：魔数、尺寸、域分隔标签、协议方法名、错误码、默认参数统一收口在包内 `constants.go`（或前端对应常量模块）。
4. **声明式配置**：通过结构体/选项配置表达协议参数、编码模式与策略默认值，避免散落的条件分支。
5. **不过度工程化**：只实现当前阶段需要的最小闭环，不为未落地的远期功能堆砌重型运行时或空壳抽象。

## 前端与 UI 纪律

- **少写 `useEffect`**：WebSocket、重连、订阅与状态归约统一放在外部 Store，React 组件只做纯订阅与声明式渲染。
- **零硬编码色值**：一律消费 `--rsr-*` Style Pack Token；官方撞色为 `#FA86C4` + `#87CEEB`，克制点缀。
- **严格本地化（i18n）**：前端组件严禁硬编码自然语言文本，全部走 `apps/web/src/i18n/` 强类型字典（首轮 `zh-CN` / `en`，编译期校验键名 100% 对齐）。
- **渐进披露**：主聊天界面保持低信息密度与高专注；加密算法、服务端可见性、公钥 Pin 状态、留存策略集中收敛于按需打开的详情面板，仅在异常或降级时主动提醒。
- **视觉细节**：消息行头像与消息体顶端对齐；根节点与明暗模式同步 `color-scheme` 并使用自定义细圆角透明轨道滚动条。

## 协议与安全不变量

- **外层原始字节签名（Opaque Payload Signing）**：发送方编码 `payload` 原始字节后签名；中继、归档与接收方均原样转发与验签，不做 Protobuf 式规范化解析。
- **数据库即唯一真相源**：服务端重启后频道元数据、成员、`channel_seq`、封禁与单聊状态零丢失。
- **非阻塞扇出**：不在持频道锁期间做网络写入；每个连接维护独立有界发送队列。
- **双层身份严格隔离**：根身份仅用户与服务端（及未来联邦服务端）可见；名片、单聊、群聊对外一律使用叶子身份。
- **防关联封禁与拉黑**：Ban 叶子触发根级封禁，但同群其余叶子走 Shadow Freeze 静默冻结（绝不同步广播踢出），高权限根身份免疫低权限者根级封禁；用户拉黑直达根身份但绝不向拉黑方通知拦截结果。
- **先验服再核销**：首次接入先验证并固定服务端 Ed25519 公钥，再提交邀请码口令。

## 提交与环境纪律

- 单一 `main` 线性开发，提交格式遵循 `CONTRIBUTING.md`：`<type>(<scope>): <中文摘要>`；`ecosystem/` 改动必须单独提交。
- 提交前保证 `go test ./...` 与（如有前端改动）`pnpm --dir apps/web build` 全绿。
- NixOS 环境使用 `nix develop`（若 GitHub API TLS 不通则用 `nix develop --override-input nixpkgs flake:nixpkgs`）。
- 若默认 `sum.golang.google.cn` 返回 EOF，使用 `GOSUMDB=sum.golang.org`。
