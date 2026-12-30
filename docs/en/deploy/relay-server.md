# Deploy Relay Server (Docker / Binary)

`resonare-server` is the lightweight message relay and buffer node, with the Web Admin Panel (`apps/admin-web`) embedded directly inside.

## Option 1: Docker Compose (Recommended)

Use [deploy/compose.example.yml](https://github.com/INFNYTY/Resonare/blob/main/deploy/compose.example.yml):

### 1. Generate three independent secrets

```bash
export RESONARE_SERVER_KEY=$(openssl rand -hex 32)
export RESONARE_MASTER_KEY=$(openssl rand -hex 32)
export RESONARE_ADMIN_TOKEN=$(openssl rand -hex 24)
export RESONARE_HOST="chat.example.com"
```

> [!IMPORTANT]
> Back up `RESONARE_SERVER_KEY` (defines the relay's Ed25519 identity; changing it breaks pinned clients) and `RESONARE_MASTER_KEY` (at-rest DB encryption key).

### 2. Launch

```bash
docker compose -f deploy/compose.example.yml up -d --build
```

- WebSocket endpoint: `ws://<host>:8443/ws` (put behind TLS/WSS in production)
- Admin Panel: `http://<host>:8443/admin/` (sign in with `RESONARE_ADMIN_TOKEN`)

### 3. Issue your first invite code

```bash
curl -X POST http://127.0.0.1:8443/admin/api/invites \
  -H "Authorization: Bearer $RESONARE_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "maxUses": 5,
    "ttlSeconds": 86400,
    "addressHint": "wss://chat.example.com/ws"
  }'
```

## Option 2: Single Binary

```bash
RESONARE_SERVER_KEY=... \
RESONARE_MASTER_KEY=... \
RESONARE_ADMIN_TOKEN=... \
./resonare-server \
  -addr 0.0.0.0:8443 \
  -host chat.example.com \
  -db-driver sqlite \
  -dsn /var/lib/resonare/server.db \
  -media-dir /var/lib/resonare/media \
  -public-url https://chat.example.com \
  -print-invite 1 \
  -invite-addr wss://chat.example.com/ws
```

### Switching to PostgreSQL

```bash
./resonare-server \
  -db-driver postgres \
  -dsn "postgres://resonare:password@127.0.0.1:5432/resonare?sslmode=disable" \
  ...
```

## Key Flags

| Flag | Default | Description |
|---|---|---|
| `-addr` | `127.0.0.1:8443` | HTTP / WS / Admin listen address |
| `-host` | `localhost` | Domain identifier used in `#slug@host` addressing |
| `-public-url` | empty | Public HTTP base URL for local media tickets |
| `-db-driver` | `sqlite` | Database adapter (`sqlite` or `postgres`) |
| `-dsn` | `resonare-server.db` | SQLite path or PostgreSQL DSN |
| `-media-dir` | empty | Local media buffer directory (when S3 is unset) |
| `-admin-token` | empty | Bearer token for Admin Panel API |
| `-tls-cert` / `-tls-key` | empty | Optional built-in TLS cert and key |
| `-print-invite` | `0` | Print a limited-use invite code on startup |

## Reverse Proxy Example (Caddy)

```txt
chat.example.com {
    reverse_proxy 127.0.0.1:8443
}
```

## Operator Responsibility Notice

Resonare is non-commercial open-source software. Each node operator is independently responsible for configuring policies and complying with applicable local laws. This notice does not add restrictions to the open-source licenses.
