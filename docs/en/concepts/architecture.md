# Architecture & Human-Agent Parity

If you remember just one sentence about Resonare's architecture, make it this:

> **The UI is not the client; the Station Server (`resonare-leaf`) is the real client.**

Most chat apps cram persistent connections, cryptography, and local databases directly into each GUI process, forcing web, desktop, mobile, and bot clients to diverge. Resonare extracts the client backend into a first-class entity called the **Station Server**.

<figure class="rsr-diagram">
  <img src="../../assets/diagrams/en/architecture-overview.svg" alt="Resonare Three-Tier Decoupled Architecture" />
  <figcaption>Three-tier decoupling: every UI shell and Bot adapter connects to the Station Server over HTTP + WS JSON</figcaption>
</figure>

## Responsibilities of Each Tier

### Tier 1: Clients &amp; Ecosystem (Thin Shells)

Browser apps, desktop shells, Android apps, and AI Agent adapters **never connect directly to a Relay Server**. They all talk to a Station Server over standard **HTTP + WebSocket JSON**:

- **Web static app (`apps/web`)**: React + TypeScript + external store, deployable as plain static assets.
- **Desktop &amp; Android thin shell (`apps/mygo-app`)**: Built with `egoist/mygo` in two packaging modes:
  - **Embedded edition**: Bundles `pkg/leafembed` for zero-config single-user startup.
  - **Remote edition (`-tags remote`)**: Connects to a standalone Station Server on your NAS or home server.
- **Bot adapter (`ecosystem/bot-adapter`)**: MITNC protocol bridge using the exact same API as human UIs.
- **TUI prototype (`cmd/resonare-tui`, planned for v1.x)**: Minimal command-line REPL prototype kept in-repo; excluded from v1.0.0 release packages until a full interactive TUI ships in v1.x.

### Tier 2: Station Server (The Real Client)

`resonare-leaf` owns everything that belongs to you:

- **Encrypted local vault**: Seals all License (Root) and Callsign (Leaf) private keys with Argon2id + XChaCha20-Poly1305.
- **Local SQLite database**: Stores message history, saved QSL cards, installed style packs, and SHA-256 sticker cache.
- **Multi-relay concurrency**: Connects to multiple Relay Servers at once. When different licenses on the same Station Server bind to the **same relay**, each receives a unique `serverId` so bindings never collide.
- **Multi-user access control**: Optional lightweight auth for shared standalone stations, strictly isolating HTTP APIs and WebSocket streams by `allowedRoots`.
- **Live multi-tab sync**: Mutations emit `station.state_changed` over WebSocket so every connected tab updates automatically.

### Tier 3: Relay Server (Thin Relay &amp; Buffer)

`resonare-server` stays deliberately lightweight:

- **CBOR wire protocol + Opaque Payload Signing**: Senders sign raw encoded payload bytes; relays forward and archive verbatim without canonicalizing re-encoding.
- **Narrow `Store` interface**: Ships with **SQLite** (zero-dependency single node) and **PostgreSQL** adapters verified against the same contract test suite.
- **S3-compatible object storage**: Uses **presigned URLs for direct upload/download** so large media skips relay bandwidth, with local directory fallback.
- **Blind bridge**: Lets peers behind NAT exchange encrypted historical bundles without exposing plaintext to the relay.

## One Unified Channel Primitive

Open channels, private channels, direct messages, and personal broadcasts are all the **same channel primitive** with different visibility and forwarding rules:

```mermaid
flowchart LR
  P["Channel Primitive"] --> PUB["Open Channel (public)<br/>#slug@host"]
  P --> PRIV["Private Channel (private)<br/>joinToken"]
  P --> DM["Direct Chat (dm)<br/>E2EE + anti-probe"]
  P --> BC["Personal Broadcast<br/>1 / callsign + comments"]
  PUB --> W["Channel Whisper<br/>recipient only"]
```

Replies, `@` mentions, retractions, stickers, attachments, and declarative cards only need to be implemented once to work across every conversation type.

## Why Human-Agent Parity Is Clean

To a Resonare Relay, there are no separate `HumanUser` and `BotAccount` tables — **every sender is simply a callsign holding a signing key**. When an operator needs transparency, they can enable `requireBotDeclaration` (a voluntary ecosystem convention, not cryptographically enforceable) so compliant adapters declare themselves.
