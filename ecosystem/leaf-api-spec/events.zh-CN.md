# WebSocket 事件与 Bot 适配器桥接规范

[English](./events.md) | **简体中文**

许可证：**MIT-No Claude (MITNC)**

## 1. WebSocket 事件流（`/api/ws`）

连接到 `ws://<station-host>/api/ws`。当电台服务器开启了多人访问保护（`GET /api/auth/status` 返回 `enabled: true`）时，在查询参数中附带 `?token=<bearer_token>`。

每一帧均为统一 JSON 信封：

```json
{
  "type": "channel.delta",
  "timeMs": 1798524801905,
  "data": { ... }
}
```

### 多用户执照隔离规则

对于非管理员账号，电台服务器会在服务端对推送事件做严格过滤：

- 绑定到特定 `serverId` 的事件（如 `channel.delta`、`server.connected`、`dm.request`）**仅**在调用者拥有对应执照（`rootPub`）访问权限时下发。
- `station.state_changed` 事件若属于全局作用域（`stickers`、`styles`、`contacts`、`mutes`），会下发给所有已登录会话；若携带 `rootPub` 或 `serverId`，则严格按 `allowedRoots` 过滤。

### 事件目录（全部 10 类）

| 事件 `type` | 载荷 `data` | 触发时机 |
|---|---|---|
| `server.connected` | `{ "serverId": "...", "serverPub": "..." }` | 中继台 WSS 握手与公钥固定校验成功 |
| `server.disconnected` | `{ "serverId": "...", "serverPub": "..." }` | 中继台 WSS 连接断开或关闭 |
| `channel.delta` | `MessageView` | 收到或发出频道消息、轻语、表情、卡片或私信 |
| `channel.synced` | `{ "serverId": "...", "channelId": "...", "atSeq": 42, "inserted": 5 }` | 中继缓冲拉取或盲搭桥历史同步完成 |
| `dm.request` | `{ "serverId": "...", "channelId": "...", "peerLeaf": "...", "expiresAtMs": ... }` | 收到新的私信建联请求 |
| `dm.state` | `{ "serverId": "...", "channelId": "...", "state": "active|rejected|expired|destroyed" }` | 私信会话状态机变更 |
| `channel.banned` | `{ "serverId": "...", "channelId": "...", "leafPub": "..." }` | 呼号在频道内被封禁或静默冻结 |
| `channel.admin_alert` | `{ "serverId": "...", "channelId": "...", ... }` | 来自中继台治理机制的管理提醒 |
| `message.retracted` | `{ "serverId": "...", "channelId": "...", "messageId": "..." }` | 君子协定撤回通知已应用 |
| `station.state_changed` | `{ "scope": "roots|leaves|servers|channels|contacts|mutes|stickers|styles", "serverId": "...", "rootPub": "..." }` | 本地状态变更完成，驱动其他打开的前端实时刷新 |

### `channel.delta` 帧示例

```json
{
  "type": "channel.delta",
  "timeMs": 1798524801905,
  "data": {
    "serverId": "ed54a59fb1ac3a51...",
    "channelId": "01a2c06e9371701a9933957ac7c04b45",
    "messageId": "01a2c06e93807e94bf860536f4ad0b96",
    "channelSeq": 12,
    "serverTimeMs": 1798524801905,
    "senderLeaf": "5176ee3a63...",
    "kind": "card",
    "text": "v1.0.0 发布构建完成",
    "card": {
      "cardType": "bot.deploy_status.v1",
      "version": 1,
      "data": {
        "title": "发布构建完成",
        "summary": "Linux、Windows 与 Android 产物已验证通过。",
        "node": "ci-runner-01",
        "version": "v1.0.0",
        "status": "OK"
      },
      "fallbackText": "v1.0.0 发布构建完成"
    }
  }
}
```

### `station.state_changed` 帧示例

```json
{
  "type": "station.state_changed",
  "timeMs": 1798524802100,
  "data": {
    "scope": "channels",
    "serverId": "ed54a59fb1ac3a51...",
    "rootPub": ""
  }
}
```

## 2. 参考 Bot 适配器本地 HTTP 桥接接口（`cmd/bot-adapter`）

独立的 MITNC Bot 适配器通过 `pkg/leafclient` 连接电台服务器，自动过滤自身回声消息与已撤回消息，可按需将收到的 `MessageView` 推送至 `-webhook-url`，同时暴露极简本地 HTTP 桥接接口：

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/v1/health` | 存活检查（`{ "ok": true, "adapter": "resonare-bot-adapter" }`） |
| `POST` | `/v1/send` | 转发至 `POST /api/channels/messages`（默认 `senderLeaf` 为 `-bot-leaf`） |
| `POST` | `/v1/card` | 转发至 `POST /api/channels/cards`（默认 `senderLeaf` 为 `-bot-leaf`） |
| `POST` | `/v1/sync-offer` | 转发至 `POST /api/channels/sync/offer`（默认 `providerLeaf` 为 `-bot-leaf`） |

### Outbound Webhook 载荷

配置 `-webhook-url` 后，每收到一条非撤回、非自身发出的 `channel.delta` 消息，适配器都会发送一次 `POST` 请求（`Content-Type: application/json`），请求体为完整的 `MessageView` JSON 对象。
