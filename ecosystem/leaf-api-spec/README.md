# Resonare Station Server (Leaf) API Specification (v2.1)

**English** | [简体中文](./README.zh-CN.md)

License: **MIT-No Claude (MITNC)** — strictly isolated from the AGPL core.

External UIs, CLIs, Bot adapters, and AI Agent frameworks integrate with a running `resonare-leaf` daemon (**电台服务器 / Station Server**) exclusively over standard **HTTP + WebSocket JSON**.

## Files in This Spec

- [openapi.yaml](./openapi.yaml) — Complete OpenAPI 3.1.0 schema covering every HTTP endpoint, request/response model, and auth rule.
- [events.md](./events.md) — WebSocket `/api/ws` real-time event catalog (all 10 events), license-scoped filtering, and reference Bot Adapter HTTP bridge contract.

## Authentication & Modes

- **Embedded single-user mode** (`GET /api/health` returns `"embedded": true`): open on loopback by default.
- **Standalone multi-user mode** (`GET /api/auth/status` returns `"enabled": true`):
  - HTTP requests: `Authorization: Bearer <token>`
  - WebSocket stream: `ws://<host>/api/ws?token=<token>`
- Non-admin accounts are strictly scoped to their `allowedRoots` (licenses).

## Endpoint Matrix

| Group | Method | Path | Auth | Purpose |
|---|---|---|---|---|
| System | `GET` | `/api/health` | Public | Liveness & `embedded` runtime flag |
| System | `GET` | `/api/ws` | Token query | Real-time JSON event stream |
| Auth | `GET` | `/api/auth/status` | Public | Auth mode & active session context |
| Auth | `POST` | `/api/auth/setup` | Public (1st) | Initialize first admin account |
| Auth | `POST` | `/api/auth/login` | Public | Sign in and obtain bearer token |
| Auth | `POST` | `/api/auth/logout` | Session | Invalidate current bearer token |
| Auth | `POST` | `/api/auth/password` | Session | Change password & rotate token seamlessly |
| Auth | `GET/POST` | `/api/auth/users` | Admin | List or create local accounts |
| Auth | `PUT/DELETE` | `/api/auth/users/{username}` | Admin | Update role/licenses or delete account (guards last admin) |
| Identities | `GET/POST` | `/api/roots` | Scoped / Admin | List or create licenses (`rootPub`) |
| Identities | `GET/POST` | `/api/leaves` | Scoped | List or create callsigns (`leafPub`) |
| Identities | `POST` | `/api/leaves/register` | Scoped | Register callsign on a relay server |
| Identities | `POST` | `/api/leaves/profile` | Scoped | Update signed display name |
| Servers | `GET` | `/api/servers` | Scoped | List bound relay servers & signed policies |
| Servers | `POST` | `/api/servers/invite` | Scoped | Pin relay key & redeem invite code |
| Servers | `POST` | `/api/servers/connect` | Scoped | Reconnect bound relay server |
| Servers | `POST` | `/api/servers/disconnect` | Scoped | Disconnect bound relay server |
| Channels | `GET/POST` | `/api/channels` | Scoped | List joined channels or create open/private/personal channel |
| Channels | `POST` | `/api/channels/resolve` | Scoped | Resolve `#slug@host` or `rson://ch/...` |
| Channels | `POST` | `/api/channels/join` | Scoped | Join resolved channel |
| Channels | `POST` | `/api/channels/leave` | Scoped | Leave channel |
| Channels | `GET` | `/api/channels/members` | Scoped | List cached channel members & roles |
| Channels | `POST` | `/api/channels/role` | Scoped | Update member role (`owner`/`admin`/`member`) |
| Channels | `POST` | `/api/channels/ban` | Scoped | Shadow-freeze root-level ban |
| Messages | `GET/POST` | `/api/channels/messages` | Scoped | List or send messages (supports whisper, reply, mentions, attachments) |
| Messages | `POST` | `/api/channels/cards` | Scoped | Send declarative card (`sys.*` / `bot.*`) |
| Messages | `POST` | `/api/messages/retract` | Scoped | Gentleman's-agreement retract notice |
| Sync | `POST` | `/api/channels/sync` | Scoped | Pull missing relay buffer deltas |
| Sync | `POST` | `/api/channels/sync/offer` | Scoped | Issue one-time `sys.sync_offer` E2E history card |
| Sync | `POST` | `/api/channels/sync/accept` | Scoped | Accept `sys.sync_offer` via blind relay bridge |
| Contacts/DM | `GET` | `/api/contacts` | Session | List saved QSL cards |
| Contacts/DM | `POST` | `/api/contacts/export` | Scoped | Export signed `RSON-CARD-2:` QSL card |
| Contacts/DM | `POST` | `/api/contacts/import` | Scoped | Verify & save `RSON-CARD-2:` QSL card |
| Contacts/DM | `GET` | `/api/dm` | Scoped | List DM sessions |
| Contacts/DM | `POST` | `/api/dm/request` | Scoped | Initiate DM session |
| Contacts/DM | `POST` | `/api/dm/accept` | Scoped | Accept DM request |
| Contacts/DM | `POST` | `/api/dm/reject` | Scoped | Reject (optionally silently) DM request |
| Contacts/DM | `POST` | `/api/dm/destroy` | Scoped | Destroy DM session & wipe key |
| Contacts/DM | `POST` | `/api/dm/send` | Scoped | Send E2EE DM (explicit opt-in if relay forbids E2EE) |
| Privacy | `GET/POST` | `/api/mutes` | Session | List or toggle local per-callsign mute |
| Privacy | `POST` | `/api/blocks` | Scoped | Add/remove opaque root-level block |
| Privacy | `POST` | `/api/presence` | Scoped | Set client-controlled presence mode |
| Privacy | `POST` | `/api/presence/query` | Scoped | Anti-probe presence query |
| Media | `POST` | `/api/media/upload` | Scoped | Upload (optionally client-encrypted) media |
| Media | `GET` | `/api/media/download` | Scoped | Download (auto-decrypts cached DM media) |
| Stickers | `GET` | `/api/stickers` | Session | List favorite cached stickers |
| Stickers | `POST` | `/api/stickers/import` | Session | Import image into SHA-256 cache (max 2 MiB) |
| Stickers | `POST` | `/api/stickers/favorite` | Session | Toggle sticker favorite flag |
| Stickers | `POST` | `/api/stickers/send` | Scoped | Send sticker with fingerprint deduplication |
| Stickers | `GET` | `/api/stickers/blob` | Scoped/Opt | Fetch sticker blob (cache hit/miss header) |
| Styles | `GET/POST/DELETE` | `/api/style-packs` | Session | Manage installed style packs |
| Styles | `GET/POST` | `/api/style-slots` | Session | Manage singular slot priorities (`colors`/`typography`/`layout`) |
| LAN Sync | `GET` | `/api/lan/discovered` | Session | List anonymous LAN beacons |
| LAN Sync | `GET` | `/api/lan/peers` | Session | List paired LAN peers |
| LAN Sync | `POST` | `/api/lan/pair/start` | Admin | Start 6-char pairing session |
| LAN Sync | `POST` | `/api/lan/pair/complete` | Admin | Complete mutual LAN pairing |
| LAN Sync | `POST` | `/api/lan/sync` | Admin | Trigger encrypted root-anchored LAN sync |
| LAN Sync | `POST` | `/api/lan/p2p/pair` | HMAC | Internal P2P pairing handshake |
| LAN Sync | `POST` | `/api/lan/p2p/sync` | HMAC | Internal P2P encrypted sync bundle |
| Backup | `POST` | `/api/export/backup` | Admin/Scoped | Export `RSONEXP2` encrypted CBOR backup |
| Backup | `POST` | `/api/import/backup` | Admin | Import & merge `RSONEXP2` backup |
| Backup | `GET` | `/api/export/archive` | Scoped | Export readable JSON or Markdown channel archive |

## Quick Example

```bash
curl -s http://127.0.0.1:8080/api/health

curl -s -X POST http://127.0.0.1:8080/api/channels/messages \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "serverId": "<serverId>",
    "channelId": "<channelId>",
    "senderLeaf": "<leafPub>",
    "text": "Hello from an external agent!"
  }'
```
