# Resonare Leaf API Specification (v2)

License: **MIT-No Claude (MITNC)** — completely decoupled from the AGPL core.

External UIs, CLIs, Bot adapters, and AI Agent frameworks integrate with a running `resonare-leaf` daemon exclusively over standard **HTTP + WebSocket JSON**.

## Authentication

- Single-user embedded mode is open on loopback by default.
- When multi-user auth is enabled (`GET /api/auth/status` returns `enabled: true`), pass:
  - HTTP: `Authorization: Bearer <token>`
  - WebSocket: `ws://<host>/api/ws?token=<token>`

## Core Endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/health` | Liveness & runtime metadata |
| `GET` | `/api/ws` | Real-time JSON event stream |
| `GET` | `/api/auth/status` | Auth mode and current session status |
| `POST` | `/api/auth/setup` | Initialize first admin account |
| `POST` | `/api/auth/login` | Exchange credentials for bearer token |
| `POST` | `/api/auth/logout` | Invalidate bearer token |
| `GET/POST` | `/api/roots` | List or create root identities |
| `GET/POST` | `/api/leaves` | List or create leaf identities (personas) |
| `POST` | `/api/leaves/register` | Register a leaf on a relay server |
| `POST` | `/api/leaves/profile` | Update a leaf's signed display profile |
| `GET` | `/api/servers` | List bound relay servers and signed policies |
| `POST` | `/api/servers/invite` | Verify server pin and redeem invite code |
| `POST` | `/api/servers/connect` | Reconnect a bound relay server |
| `POST` | `/api/servers/disconnect` | Disconnect a bound relay server |
| `GET/POST` | `/api/channels` | List joined channels or create a channel |
| `POST` | `/api/channels/resolve` | Resolve `#slug@host` or `rson://ch/...` |
| `POST` | `/api/channels/join` | Join a resolved channel |
| `POST` | `/api/channels/leave` | Leave a channel |
| `GET` | `/api/channels/members` | List cached channel members & roles |
| `POST` | `/api/channels/role` | Update a member role (`owner`/`admin`/`member`) |
| `POST` | `/api/channels/ban` | Shadow-freeze ban a leaf |
| `GET/POST` | `/api/channels/messages` | List or send channel messages (supports `targetLeaf`, `replyTo`, `mentions`, `attachmentIds`) |
| `POST` | `/api/channels/cards` | Send declarative card message (`sys.*` or `bot.*`) |
| `POST` | `/api/channels/sync` | Pull missing buffered deltas from relay server |
| `POST` | `/api/channels/sync/offer` | Issue one-time `sys.sync_offer` E2E history card |
| `POST` | `/api/channels/sync/accept` | Accept `sys.sync_offer` via blind server bridge |
| `GET` | `/api/contacts` | List locally stored contact cards |
| `POST` | `/api/contacts/export` | Export `RSON-CARD-2:` contact card |
| `POST` | `/api/contacts/import` | Verify & save `RSON-CARD-2:` contact card |
| `GET` | `/api/dm` | List DM sessions |
| `POST` | `/api/dm/request` | Initiate a DM session |
| `POST` | `/api/dm/accept` | Accept a DM request |
| `POST` | `/api/dm/reject` | Reject (optionally silently) a DM request |
| `POST` | `/api/dm/destroy` | Destroy DM session & wipe key |
| `POST` | `/api/dm/send` | Send E2EE DM message (policy-checked) |
| `POST` | `/api/messages/retract` | Send gentleman's-agreement retract notice |
| `POST` | `/api/media/upload` | Upload (optionally client-encrypted) media |
| `GET` | `/api/media/download` | Download (optionally decrypt) media |
| `GET/POST` | `/api/lan/peers` | List paired LAN peers |
| `GET` | `/api/lan/discovered` | List privacy-safe anonymous LAN beacons |
| `POST` | `/api/lan/pair/start` | Start 6-char LAN pairing session |
| `POST` | `/api/lan/pair/complete` | Complete mutual LAN pairing |
| `POST` | `/api/lan/sync` | Trigger root-anchored encrypted LAN sync |
| `POST` | `/api/export/backup` | Export `RSONEXP2` encrypted CBOR backup |
| `POST` | `/api/import/backup` | Import & merge `RSONEXP2` encrypted backup |
| `GET` | `/api/export/archive` | Export readable JSON or Markdown archive |

## WebSocket Events (`/api/ws`)

Each frame is JSON `{ "type": "<event>", "timeMs": <utc_ms>, "data": { ... } }`:
- `server.connected` / `server.disconnected`
- `channel.delta` (`MessageView`)
- `channel.synced` (`serverId`, `channelId`, `atSeq`, `inserted`)
- `dm.request` / `dm.state`
- `channel.banned` / `channel.admin_alert`
- `message.retracted`
