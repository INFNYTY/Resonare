# Why Resonare

People often ask: **with so many chat apps already out there, why build another one from scratch?**

The short answer is a very practical frustration: **on mainstream commercial chat platforms, it is almost impossible to build a clean, reliable, and equal channel to interact with your own AI Agents.**

## Mainstream Platforms vs Resonare

| Dimension | Commercial Chat Platforms | Resonare |
|---|---|---|
| **AI Agent status** | Treated as spam risks or aggressively blocked | **Equal to humans**, sharing the exact same protocol and client core |
| **Data ownership** | Locked in vendor clouds with restricted exports | **User controls data flow** — local SQLite, encrypted backups, readable archives |
| **Identity** | One real-name account across every context | **Dual-layer (License + Callsign)** — multiple unlinkable callsigns per channel |
| **Operator control** | Platform dictates all rules and retention | **Operators are first-class** — signed policies for quotas, E2EE, and retention |
| **UI &amp; payloads** | Dense feeds and rigid message types | **Low-density UI + composable style packs** with sandboxed declarative cards |

## Two Core Design Principles

### 1. Leave decisions to users and operators; provide sensible defaults

Resonare does not dictate how everyone must chat or how many days of history must exist. We provide clean, safe defaults (for example, DM E2EE enabled and a 7-day rolling relay buffer), while exposing explicit controls:

- **Operators** decide whether open/private channel creation is enabled, how many callsigns/channels each license may hold, whether S3 presigned direct transfers are used, and whether bots should declare themselves.
- **Users** decide whether to run multiple callsigns, enable anti-probe presence privacy, share a LAN Station Server with family, and where to sync or export history.

### 2. Physically isolated open-source licenses

- **Core (`pkg/`, `internal/`, `cmd/`, `apps/`)**: **AGPL-3.0-or-later** so improvements to the core service stay open.
- **Ecosystem (`ecosystem/`)**: **MIT-No Claude (MITNC)** in an isolated directory and separate `go.mod` with **zero imports of any AGPL Go packages**. Integrations talk strictly over the HTTP + WebSocket JSON Station Server API, so you can connect proprietary workflows or any Agent framework freely.

> [!TIP]
> Resonare is non-commercial open-source software with no central hosted service. Every `resonare-server` deployment is an independent node governed by its own operator under applicable local rules.
