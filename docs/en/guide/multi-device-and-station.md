# Station Server &amp; Multi-Device Sync

Because the **Station Server (`resonare-leaf`)** is the actual client, multi-device sync and shared household/team access work cleanly out of the box.

## Two Runtime Modes

| Mode | How it runs | Access protection | Typical use |
|---|---|---|---|
| **Embedded Station** (`embedded: true`) | Starts `pkg/leafembed` inside desktop/Android builds | Open on loopback (single-user) | Personal phone or laptop |
| **Standalone Station Server** (`embedded: false`) | Persistent `resonare-leaf` daemon serving HTTP + WS JSON and optional static Web UI | Optional; **strongly recommended when shared or holding multiple licenses** | Home NAS, Raspberry Pi, shared team server |

## Managing Accounts &amp; License Isolation

Open **Me → Station Access &amp; Accounts**:

- When running standalone with **multiple licenses** and auth disabled, the UI recommends enabling access protection.
- The first account becomes `admin` and can create `user` accounts scoped to specific `allowedRoots` (licenses).
- **Strict isolation**: Non-admin users only see their authorized licenses, callsigns, relay bindings, and channels; "Create License" is hidden, and WebSocket events are filtered server-side.
- **Same relay, multiple licenses**: Two different licenses on the same Station Server can bind the **same Relay Server** simultaneously without colliding (`serverId` scopes automatically).
- **Seamless password change**: Updating your password invalidates old tokens and issues a fresh session without kicking you out.

<figure class="rsr-shot">
  <img src="../../assets/screenshots/station-auth.png" alt="Station Access & Accounts modal" />
  <figcaption>Station Access &amp; Accounts: standalone mode badge, admin account, and license-scoped guest user</figcaption>
</figure>

## Real-Time Multi-Tab / Multi-Frontend Sync

Any number of browser tabs or remote desktop thin shells connected to the same Station Server share the same SQLite truth. Mutations emit `station.state_changed` over WebSocket so other open tabs update live without reloading.

## Anonymous LAN Discovery &amp; Sync

When running **two separate Station Servers** (e.g. desktop + laptop), pass `-lan-discovery`:

1. Each station sends anonymous UDP beacons (`RSRLAN2`, port 41920) containing **no identity keys or channel names**.
2. Pair devices using a **6-character one-time code** (mutual HMAC handshake).
3. Sync incrementally by shared **License (Root)** over an encrypted tunnel without leaking unrelated licenses.

## Two Types of History Sync

<figure class="rsr-diagram">
  <img src="../../assets/diagrams/en/blind-bridge-sync.svg" alt="One-Time Sync Offer + Blind Relay Bridge" />
  <figcaption>Backfill history past relay retention via a one-time sys.sync_offer card and blind server bridge</figcaption>
</figure>

| Feature | Pull Relay Buffer (`POST /api/channels/sync`) | History Sync Offer (`sys.sync_offer`) |
|---|---|---|
| **Where** | Channel `i` inspector → **Pull Relay Buffer** | Composer `+` → **Send Card…** → `sys.sync_offer` (or archive bot) |
| **Source** | Relay rolling buffer | Online peer or **Archive Sync Bot** local DB |
| **Best for** | Short disconnects within retention window | New devices or history **past relay retention** |
| **Privacy** | Relay already buffers those messages | Relay forwards ciphertext only; receiver verifies every signature |

## Encrypted Backups &amp; Readable Archives

- **`RSONEXP2` encrypted backup**: Argon2id + XChaCha20-Poly1305 container covering licenses, callsigns, messages, QSL cards, style packs, and favorite stickers (full or single-license export).
- **Readable archive export**: Export any channel as **JSON** or **Markdown** from the inspector drawer.
