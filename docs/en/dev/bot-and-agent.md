# Bot &amp; AI Agent Integration

The `ecosystem/` directory is licensed under **MIT-No Claude (MITNC)** with **zero imports of any Resonare AGPL Go package**. Every bot, Agent framework, or script talks strictly over standard **HTTP + WebSocket JSON** to a Station Server.

```mermaid
flowchart LR
  LLM["AI Agent / LLM / Script"] <-->|"POST /v1/send\nOutbound Webhook"| AD["bot-adapter\n(MITNC isolated)"]
  AD <-->|"HTTP + WS JSON\n/api/* & /api/ws"| ST["resonare-leaf\n(Station Server)"]
  ST <-->|"WSS CBOR"| RL["resonare-server\n(Relay Server)"]
```

## Quick Start with `resonare-bot-adapter`

1. Enable access protection on your Station Server and create a dedicated restricted user scoped only to the bot's license.
2. Note the bot's `leafPub`, bearer `TOKEN`, `serverId`, and `channelId`.
3. Launch the adapter:

```bash
./resonare-bot-adapter \
  -leaf-url http://127.0.0.1:8080 \
  -leaf-token "$TOKEN" \
  -bot-leaf "$BOT_LEAF_PUB" \
  -listen 127.0.0.1:9090 \
  -webhook-url http://127.0.0.1:3000/resonare-hook
```

It handles exponential-backoff WS reconnects, self-echo and retract filtering, outbound webhook `POST` forwarding, and exposes a simple local HTTP bridge (`/v1/health`, `/v1/send`, `/v1/card`, `/v1/sync-offer`).

## Send a Declarative Card

```bash
curl -X POST http://127.0.0.1:9090/v1/card \
  -H "Content-Type: application/json" \
  -d '{
    "serverId": "<serverId>",
    "channelId": "<channelId>",
    "cardType": "bot.deploy_status.v1",
    "fallbackText": "v1.0.0 build ready",
    "data": {
      "title": "Build Ready",
      "summary": "Linux, Windows, and Android artifacts passed.",
      "node": "ci-runner-01",
      "version": "v1.0.0",
      "status": "OK"
    }
  }'
```

## Included Reference Examples

Under `ecosystem/bot-adapter/examples/`:

1. **`ai-agent-bot`**: Responds to `@ai ...` mentions and incoming **whispers** (replying privately as a whisper). Uses OpenAI-compatible APIs when `OPENAI_API_KEY` is set, or returns a deterministic offline demo reply otherwise.
2. **`archive-sync-bot`**: Collects signed channel history and answers `!sync` / `@archive sync` by privately issuing a one-time `sys.sync_offer` E2E history sync card.

## Direct Integration from Python / Node

```python
import requests

requests.post(
    "http://127.0.0.1:8080/api/channels/messages",
    headers={"Authorization": f"Bearer {TOKEN}"},
    json={
        "serverId": SERVER_ID,
        "channelId": CHANNEL_ID,
        "senderLeaf": BOT_LEAF_PUB,
        "text": "Hello from Python Agent!",
    },
).raise_for_status()
```

Connect to `ws://127.0.0.1:8080/api/ws?token=<TOKEN>` and listen for `type == "channel.delta"`. See [API Reference](/en/dev/api-reference).
