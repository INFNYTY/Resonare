# Resonare Bot Adapter (MITNC)

Standalone protocol-converter module with **zero** imports of any Resonare AGPL Go package. Communicates exclusively with `resonare-leaf` (**Station Server / 电台服务器**) over HTTP + WebSocket JSON. See [leaf-api-spec](../leaf-api-spec/README.md) for the full OpenAPI 3.1.0 schema and event catalog.

## Included Components
- `pkg/leafclient`: HTTP + WS JSON client with exponential-backoff reconnect.
- `pkg/adapter`: Reusable runtime with self-echo filtering, outbound webhook forwarding, local HTTP bridge (`/v1/send`, `/v1/card`, `/v1/sync-offer`), `ArchiveSyncHandler`, and `AIAgentHandler`.
- `cmd/bot-adapter`: Standalone adapter daemon (`-leaf-url`, `-leaf-token`, `-bot-leaf`, `-listen`, `-webhook-url`).
- `examples/ai-agent-bot`: `@ai` mention responder (OpenAI-compatible API when `OPENAI_API_KEY` is set, offline deterministic demo otherwise).
- `examples/archive-sync-bot`: Watches channel history and responds to `!sync` by privately issuing a one-time `sys.sync_offer` E2E history sync card.
