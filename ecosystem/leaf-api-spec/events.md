# WebSocket Events & Bot Adapter Bridge Spec

**English** | [简体中文](./events.zh-CN.md)

License: **MIT-No Claude (MITNC)**

## 1. WebSocket Event Stream (`/api/ws`)

Connect to `ws://<station-host>/api/ws`. When Station Server multi-user auth is enabled (`GET /api/auth/status` reports `enabled: true`), append `?token=<bearer_token>`.

Every frame is a JSON envelope:

```json
{
  "type": "channel.delta",
  "timeMs": 1798524801905,
  "data": { ... }
}
```

### Multi-User License Isolation

For non-admin accounts, the Station Server filters WebSocket frames server-side:

- Events tied to a `serverId` (such as `channel.delta`, `server.connected`, `dm.request`) are delivered **only** when the caller has access to the bound license (`rootPub`).
- `station.state_changed` events with global scopes (`stickers`, `styles`, `contacts`, `mutes`) are delivered to all authenticated sessions; events carrying `rootPub` or `serverId` are filtered by `allowedRoots`.

### Event Catalog (All 10 Events)

| Event `type` | Payload `data` | When Emitted |
|---|---|---|
| `server.connected` | `{ "serverId": "...", "serverPub": "..." }` | Relay WSS handshake and pin verification succeeded |
| `server.disconnected` | `{ "serverId": "...", "serverPub": "..." }` | Relay WSS connection lost or closed |
| `channel.delta` | `MessageView` | New channel message, whisper, sticker, card, or DM received/sent |
| `channel.synced` | `{ "serverId": "...", "channelId": "...", "atSeq": 42, "inserted": 5 }` | Relay buffer pull or blind-bridge sync completed |
| `dm.request` | `{ "serverId": "...", "channelId": "...", "peerLeaf": "...", "expiresAtMs": ... }` | Incoming direct message request received |
| `dm.state` | `{ "serverId": "...", "channelId": "...", "state": "active|rejected|expired|destroyed" }` | Direct message lifecycle state changed |
| `channel.banned` | `{ "serverId": "...", "channelId": "...", "leafPub": "..." }` | Callsign removed or shadow-frozen in a channel |
| `channel.admin_alert` | `{ "serverId": "...", "channelId": "...", ... }` | Administrative notice from relay governance |
| `message.retracted` | `{ "serverId": "...", "channelId": "...", "messageId": "..." }` | Gentleman's-agreement retract notice applied |
| `station.state_changed` | `{ "scope": "roots|leaves|servers|channels|contacts|mutes|stickers|styles", "serverId": "...", "rootPub": "..." }` | Local mutation succeeded; other open UI tabs refresh affected state |

### Example `channel.delta` Frame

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
    "text": "v1.0.0 build completed",
    "card": {
      "cardType": "bot.deploy_status.v1",
      "version": 1,
      "data": {
        "title": "Build Ready",
        "summary": "Linux, Windows, Android artifacts verified.",
        "node": "ci-runner-01",
        "version": "v1.0.0",
        "status": "OK"
      },
      "fallbackText": "v1.0.0 build completed"
    }
  }
}
```

### Example `station.state_changed` Frame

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

## 2. Reference Bot Adapter Local HTTP Bridge (`cmd/bot-adapter`)

The standalone MITNC Bot Adapter connects to a Station Server via `pkg/leafclient`, filters out self-echo and retracted messages, optionally forwards incoming `MessageView` events to `-webhook-url`, and exposes a simplified local HTTP bridge:

| Method | Path | Description |
|---|---|---|
| `GET` | `/v1/health` | Adapter liveness (`{ "ok": true, "adapter": "resonare-bot-adapter" }`) |
| `POST` | `/v1/send` | Forward to `POST /api/channels/messages` (defaults `senderLeaf` to `-bot-leaf`) |
| `POST` | `/v1/card` | Forward to `POST /api/channels/cards` (defaults `senderLeaf` to `-bot-leaf`) |
| `POST` | `/v1/sync-offer` | Forward to `POST /api/channels/sync/offer` (defaults `providerLeaf` to `-bot-leaf`) |

### Outbound Webhook Payload

When `-webhook-url` is configured, each non-retracted, non-self `channel.delta` triggers an HTTP `POST` with `Content-Type: application/json` whose body is the exact `MessageView` JSON object.
