# Decentralization &amp; Roadmap

People often ask: **is Resonare centralized or decentralized?**

The honest answer: **it is pragmatic decentralization (federated self-hosting) built for real networks and operator responsibility, rather than pure P2P idealism.**

## Four Layers of Decentralization

| Layer | How it works | What it solves |
|---|---|---|
| **Independent nodes** | No central vendor-run server; anyone can host `resonare-server` | No single point of shutdown or platform lock-in |
| **Identity sovereignty** | License and Callsign private keys live in your Station Server vault | Export `RSONEXP2` backups or LAN-sync freely |
| **Decentralized history** | Relays hold only rolling buffers; signed history lives on peers and **archive bots** | Low server storage burden; tamper-proof signed history |
| **Open client boundary** | Station Server decouples client state from UIs and Bot adapters | Freedom to choose any interface or Agent runtime |

### Why Thin Relays Instead of Pure P2P?

Pure P2P chat hits four real-world walls: **mobile background battery limits, tricky home NAT traversal, offline delivery, and operator accountability**. A lightweight relay with short rolling buffers and blind bridging delivers reliable UX while keeping identity and data sovereign.

---

## Roadmap

### Delivered: v1.0 Core Release

- Cryptography &amp; wire protocol (Ed25519 / X25519 / XChaCha20-Poly1305 / Argon2id, CBOR opaque-signed `SignedObject`, domain-style channel addressing)
- Relay Server (SQLite &amp; PostgreSQL, TOFU pinning, limited-use invites, quotas &amp; rate limits, S3 presigned direct media, dedupe, embedded Admin Panel)
- Unified channel primitive (open channels, private channels, anti-probe E2EE DMs, whispers, personal broadcasts with centralized subscription &amp; unsubscribe management)
- Dual-layer identity &amp; anti-correlation governance (Licenses/Callsigns, multi-callsign channels, Shadow Freeze bans, opaque root blocks)
- Station Server &amp; multi-platform clients (embedded &amp; standalone modes, multi-user license isolation, live multi-tab sync, anonymous LAN pairing/sync, Web / Desktop / Android, `RSONEXP2` backups &amp; archives)
- Customization &amp; bot ecosystem (composable style packs, declarative card sandbox, searchable Card Composer, MITNC OpenAPI 3.1 spec &amp; reference `bot-adapter`)

### Near-Term: v1.x

- **Release automation**: CI pipelines for multi-platform binaries, OCI images, and signed desktop/Android builds.
- **Moderation &amp; webhook hooks**: Build optional webhooks on top of the existing `internal/server/hooks` seam and local Station Server event bus.
- **Full interactive TUI client**: Rebuild the existing experimental `cmd/resonare-tui` REPL prototype with reconnects, history browsing, DM E2EE sending, and display names (excluded from v1.0.0 release artifacts).
- **Ecosystem adapters**: Community MITNC converters for OneBot, MCP, and popular Agent frameworks, plus additional style packs.

### Post-v1: Peer Relay Federation

The major post-v1 agenda connects independent `resonare-server` instances into a **peer federation** modeled on **LANs and VLANs**:

- **Each Relay is its own LAN**: Servers are equal peers responsible only for their own users and compliance boundary — no global super-node.
- **Licenses (Root) anchor cross-relay trust**: Cross-server user recognition relies on root keys while keeping callsigns (Leaf) private-facing.
- **Open channels stay local by default**: Like LAN broadcasts, open channels only bridge across servers when operators explicitly configure forwarding.
- **Private channels span servers like VLANs**: Built on domain-style addressing (`#slug@host` / `rson://ch/...`) and invite tokens so collaborators stay on their own home relays.

```mermaid
flowchart TB
  subgraph LAN1["Relay A · alpha.example (LAN)"]
    U1["Users & Bots (License R1)"]
    PUB1["Open #lobby@alpha.example"]
    VLAN1["Private Channel (VLAN endpoint)"]
  end

  subgraph LAN2["Relay B · beta.example (LAN)"]
    U2["Users & Bots (License R2)"]
    PUB2["Open #news@beta.example"]
    VLAN2["Private Channel (VLAN endpoint)"]
  end

  LAN1 <-->|"Peer federation routing<br/>Forward only by policy"| LAN2
  VLAN1 <-->|"Invite token + domain<br/>Cross-relay private collab"| VLAN2
```

> [!NOTE]
> Relay federation is currently **planned for post-v1** (the protocol already carries `host_server` identifiers and domain-style channel resolution). Inter-relay routing, revocation propagation, and trust scoring will ship in future iterations.
