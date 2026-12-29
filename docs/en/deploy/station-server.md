# Deploy Standalone Station Server

Run a persistent **`resonare-leaf` (Station Server)** on a NAS, Raspberry Pi, or home lab so your phone, laptop, browsers, and bots share one always-on client core.

## Option 1: Single Binary with Static Web UI

```bash
export RESONARE_LEAF_KEY=$(openssl rand -hex 32)

./resonare-leaf \
  -addr 0.0.0.0:8080 \
  -data-dir /var/lib/resonare-station \
  -web-dir ./apps/web/dist \
  -lan-discovery
```

Visit `http://<lan-ip>:8080` to use the full Web client.

> [!WARNING]
> When binding `-addr` to a non-loopback interface, **enable multi-user access protection immediately** under **Me → Station Access &amp; Accounts**, or place it behind an authenticated VPN/proxy.

## Option 2: Docker

```bash
docker run -d --name resonare-station \
  -e RESONARE_LEAF_KEY="$(openssl rand -hex 32)" \
  -p 8080:8080 \
  -v station-data:/data \
  resonare-leaf:latest
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-addr` | `127.0.0.1:8080` | Leaf API &amp; optional static Web listen address |
| `-data-dir` | `./leaf-data` | SQLite DB, vault metadata, and sticker cache directory |
| `-passphrase` | empty | Vault passphrase when `RESONARE_LEAF_KEY` is unset |
| `-web-dir` | empty | Optional static Web client directory |
| `-lan-discovery` | `false` | Enable anonymous LAN discovery beacons (UDP 41920) |
| `-lan-port` | `41920` | LAN UDP discovery port |

## Backups

Back up `-data-dir` regularly or export encrypted `.rsonexp2` containers from the UI. Store `RESONARE_LEAF_KEY` separately from the data directory.
