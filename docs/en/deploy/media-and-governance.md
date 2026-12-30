# S3 Media, Quotas &amp; Governance

Operators are first-class citizens in Resonare. Control bandwidth, disk usage, anti-abuse quotas, and compliance policies via environment variables or the embedded **Web Admin Panel (`/admin/`)**.

<figure class="rsr-shot">
  <img src="../../assets/screenshots/admin-panel.png" alt="Resonare Relay Web Admin Panel" />
  <figcaption>Embedded Web Admin Panel: live overview, invites, license audit, compliance policies, and logs</figcaption>
</figure>

## Offload Media Bandwidth with S3 Presigned Direct I/O

Configure any S3-compatible private bucket (MinIO, Cloudflare R2, AWS S3, RustFS) to enable **`s3-direct` mode** so binary uploads and downloads bypass the relay server:

```mermaid
sequenceDiagram
  participant C as Station Server
  participant R as Relay Server
  participant S3 as Private S3 / MinIO / R2
  C->>R: 1. Request upload/download (with SHA-256 fingerprint)
  alt Dedupe hit
    R-->>C: Return existing objectId immediately (zero upload)
  else Cache miss
    R-->>C: Issue short-lived presigned PUT/GET URL
    C->>S3: 2. Upload / download bytes directly
  end
```

### S3 Environment Variables

| Variable | Required | Description |
|---|---|---|
| `RESONARE_S3_ENDPOINT` | Yes | Internal endpoint for server signing (e.g. `http://minio:9000`) |
| `RESONARE_S3_PUBLIC_ENDPOINT` | Recommended | Public endpoint returned to clients (e.g. `https://s3.example.com`) |
| `RESONARE_S3_BUCKET` | Yes | Private bucket name |
| `RESONARE_S3_REGION` | No | Bucket region (`auto` / `us-east-1`) |
| `RESONARE_S3_ACCESS_KEY` | Yes | Access key |
| `RESONARE_S3_SECRET_KEY` | Yes | Secret key |

## Quotas, Rate Limits &amp; Signed Policies

Defaults can be set via environment variables or updated live in the Admin Panel (re-signed and pushed to connected clients as `ServerPolicy`):

| Variable | Description |
|---|---|
| `RESONARE_ALLOW_DM_E2EE` | Allow DM E2EE (default `true`; disabling never causes silent downgrade) |
| `RESONARE_REQUIRE_BOT_DECLARATION` | Ask bots to declare themselves (convention, not cryptographic) |
| `RESONARE_ALLOW_PUBLIC_CREATE` | Allow creating open channels |
| `RESONARE_ALLOW_PRIVATE_CREATE` | Allow creating private channels |
| `RESONARE_BUFFER_RETENTION` | Rolling message buffer retention (e.g. `168h`) |
| `RESONARE_MEDIA_RETENTION` | Media expiration TTL |
| `RESONARE_MAX_MEDIA_MB` | Max upload size per file (MB) |
| `RESONARE_MAX_LEAVES_PER_ROOT` | Max callsigns per license |
| `RESONARE_MAX_CHANNELS_PER_ROOT` | Max channels per license |
| `RESONARE_MAX_PERSONAL_PER_LEAF` | Max personal broadcasts per callsign (default `1`) |
| `RESONARE_CHANNEL_RATE_PER_HOUR` | Max channels created per license per hour |
