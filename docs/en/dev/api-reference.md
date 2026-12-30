# Station Server API Reference

The external API specification lives in the MITNC-isolated `ecosystem/leaf-api-spec/` directory, and the latest OpenAPI 3.1.0 file is bundled right into this docs site.

- **Download OpenAPI 3.1.0**: [openapi.yaml](https://github.com/INFNYTY/Resonare/blob/main/ecosystem/leaf-api-spec/openapi.yaml) ([Raw download](https://raw.githubusercontent.com/INFNYTY/Resonare/main/ecosystem/leaf-api-spec/openapi.yaml))
- **WebSocket event spec**: `ecosystem/leaf-api-spec/events.md` ([简体中文](https://github.com/INFNYTY/Resonare/blob/main/ecosystem/leaf-api-spec/events.zh-CN.md))
- **Reference Go client (MITNC)**: `ecosystem/bot-adapter/pkg/leafclient`

## Auth &amp; Runtime Detection

1. `GET /api/health` reports `"embedded": true|false`.
2. `GET /api/auth/status` reports `"enabled": true|false`. When enabled:
   - HTTP: `Authorization: Bearer <token>`
   - WebSocket: `ws://<host>/api/ws?token=<token>`
   - Non-admin accounts are strictly scoped to `allowedRoots`.

## 62 HTTP Routes Overview

| Group | Key Paths | Purpose |
|---|---|---|
| **System** | `GET /api/health`, `GET /api/ws` | Liveness, `embedded` flag, real-time events |
| **Auth** | `/api/auth/{status,setup,login,logout,password,users,users/{username}}` | Multi-user auth, last-admin guard, seamless password rotation |
| **Identities** | `/api/roots`, `/api/leaves`, `/api/leaves/{register,profile}` | Licenses, callsigns, relay registration &amp; signed profiles |
| **Servers** | `/api/servers`, `/api/servers/{invite,connect,disconnect}` | Key pinning, invite redemption, multi-license `serverId` |
| **Channels** | `/api/channels`, `/api/channels/{resolve,join,leave,members,role,ban}` | Channels/broadcasts (`ownerLeaf`), resolution, roles &amp; Shadow Freeze |
| **Messages &amp; Cards** | `GET/POST /api/channels/messages`, `POST /api/channels/cards`, `POST /api/messages/retract` | Messages, whispers, replies, mentions, attachments, cards &amp; retracts |
| **History Sync** | `/api/channels/sync`, `/api/channels/sync/{offer,accept}` | Relay buffer pull &amp; blind-bridge `sys.sync_offer` backfill |
| **Contacts &amp; DM** | `/api/contacts{,/export,/import}`, `/api/dm{,/request,/accept,/reject,/destroy,/send}` | QSL cards and anti-probe E2EE DM lifecycle |
| **Privacy &amp; Presence** | `/api/mutes`, `/api/blocks`, `/api/presence{,/query}` | Per-callsign mutes, opaque root blocks, anti-probe presence |
| **Media &amp; Stickers** | `/api/media/{upload,download}`, `/api/stickers{,/import,/favorite,/send,/blob}` | Direct media I/O, encrypted DM blobs &amp; SHA-256 sticker cache |
| **Style Packs** | `/api/style-packs`, `/api/style-slots` | Composable style packs &amp; singular slot preferences |
| **LAN Sync** | `/api/lan/{discovered,peers,pair/start,pair/complete,sync,p2p/pair,p2p/sync}` | Anonymous LAN beacons, pairing &amp; encrypted sync |
| **Backup &amp; Archive** | `/api/export/backup`, `/api/import/backup`, `/api/export/archive` | `RSONEXP2` encrypted backups &amp; JSON/Markdown archives |

## WebSocket Events (All 10)

Every frame uses `{ "type": "<event>", "timeMs": <utc_ms>, "data": { ... } }`:

| `type` | Description |
|---|---|
| `server.connected` / `server.disconnected` | Relay WSS connection state changes |
| `channel.delta` | Incoming or sent message, whisper, card, sticker, or DM (`MessageView`) |
| `channel.synced` | Relay buffer pull or blind-bridge sync completed |
| `dm.request` / `dm.state` | DM request &amp; lifecycle transitions |
| `channel.banned` / `channel.admin_alert` | Channel ban &amp; governance alerts |
| `message.retracted` | Retract notice applied |
| `station.state_changed` | Local state mutation triggering live multi-tab refresh (filtered by `allowedRoots`) |

::: info Note on `serverId`
When multiple licenses on the same Station Server bind to the **same relay server**, the first keeps `hex(serverPub)` and subsequent bindings receive `hex(serverPub).<rootPrefix>` (never containing `:`). Always pass back the exact `serverId` returned by `GET /api/servers`.
:::
