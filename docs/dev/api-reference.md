# Station Server API 参考

Resonare 的外部接口规范位于 MITNC 隔离区 `ecosystem/leaf-api-spec/`，本文档站已内置最新 OpenAPI 3.1.0 文件供直接下载或导入 Swagger / Postman / Apifox。

- **下载 OpenAPI 3.1.0 规范**：[openapi.yaml](https://github.com/INFNYTY/Resonare/blob/main/ecosystem/leaf-api-spec/openapi.yaml)（[Raw 直链下载](https://raw.githubusercontent.com/INFNYTY/Resonare/main/ecosystem/leaf-api-spec/openapi.yaml)）
- **WebSocket 事件协议源码**：`ecosystem/leaf-api-spec/events.zh-CN.md`（[English](https://github.com/INFNYTY/Resonare/blob/main/ecosystem/leaf-api-spec/events.md)）
- **参考 Go 客户端（MITNC）**：`ecosystem/bot-adapter/pkg/leafclient`

## 鉴权与运行模式

1. 先请求 `GET /api/health` 查看运行模式：
   - `"embedded": true`：内嵌单人模式，回环默认免登录。
   - `"embedded": false`：独立电台服务器。
2. 再请求 `GET /api/auth/status` 判断是否开启了多人访问保护：
   - 若 `"enabled": true`，HTTP 请求携带请求头 `Authorization: Bearer <token>`；WebSocket 连接携带查询参数 `ws://<host>/api/ws?token=<token>`。
   - 非管理员账号仅能访问 `allowedRoots` 内的执照、呼号、中继台与频道。

## 62 个 HTTP 路由分组速览

| 分组 | 核心路径 | 说明 |
|---|---|---|
| **System** | `GET /api/health`、`GET /api/ws` | 存活检查、`embedded` 标记与实时事件流 |
| **Auth** | `/api/auth/{status,setup,login,logout,password,users,users/{username}}` | 多人鉴权、末位管理员保护、改密无缝轮换令牌 |
| **Identities** | `/api/roots`、`/api/leaves`、`/api/leaves/{register,profile}` | 执照与呼号创建、向中继台注册与签名资料更新 |
| **Servers** | `/api/servers`、`/api/servers/{invite,connect,disconnect}` | 公钥固定核销邀请码、同中继多执照独立 `serverId` |
| **Channels** | `/api/channels`、`/api/channels/{resolve,join,leave,members,role,ban}` | 频道/广播创建、域名解析调频、角色管理与 Shadow Freeze |
| **Messages & Cards** | `GET/POST /api/channels/messages`、`POST /api/channels/cards`、`POST /api/messages/retract` | 消息、轻语、引用、@、附件、声明式卡片与撤回 |
| **History Sync** | `/api/channels/sync`、`/api/channels/sync/{offer,accept}` | 中继缓冲拉取与盲搭桥 `sys.sync_offer` 历史补齐 |
| **Contacts & DM** | `/api/contacts{,/export,/import}`、`/api/dm{,/request,/accept,/reject,/destroy,/send}` | 通联卡与防探测 E2EE 私信生命周期 |
| **Privacy & Presence** | `/api/mutes`、`/api/blocks`、`/api/presence{,/query}` | 呼号本地屏蔽、根级不透明拉黑与抗探测在线状态 |
| **Media & Stickers** | `/api/media/{upload,download}`、`/api/stickers{,/import,/favorite,/send,/blob}` | 附件直传直下、DM 加密媒体与 SHA-256 表情缓存 |
| **Style Packs** | `/api/style-packs`、`/api/style-slots` | 可组合样式包 CRUD 与唯一槽位优先级 |
| **LAN Sync** | `/api/lan/{discovered,peers,pair/start,pair/complete,sync,p2p/pair,p2p/sync}` | 局域网匿名薄广播配对与加密按执照同步 |
| **Backup & Archive** | `/api/export/backup`、`/api/import/backup`、`/api/export/archive` | `RSONEXP2` 加密备份与 JSON/Markdown 可读归档 |

## WebSocket 事件目录（10 类）

所有帧均遵循 `{ "type": "<event>", "timeMs": <utc_ms>, "data": { ... } }`：

| 事件 `type` | 说明 |
|---|---|
| `server.connected` / `server.disconnected` | 中继台连接状态变更 |
| `channel.delta` | 收到或发出消息、轻语、卡片、表情或私信（载荷为 `MessageView`） |
| `channel.synced` | 缓冲区拉取或盲搭桥同步完成 |
| `dm.request` / `dm.state` | 私信建联请求与状态机流转 |
| `channel.banned` / `channel.admin_alert` | 频道封禁与治理通知 |
| `message.retracted` | 收到撤回通知并更新本地状态 |
| `station.state_changed` | 本地状态变更广播，驱动多标签页实时同步（按 `allowedRoots` 过滤） |

::: info 关于 `serverId` 的重要提示
当同一台电台服务器上有多个不同执照分别绑定到**同一个中继台**时，第一个绑定的 `serverId` 等于 `hex(serverPub)`，后续绑定会自动生成 `hex(serverPub).<rootPrefix>`（绝不包含冒号 `:`）。外部调用方请始终原样透传 `GET /api/servers` 返回的 `serverId`，切勿自行拼接或假设其长度固定为 64。
:::
