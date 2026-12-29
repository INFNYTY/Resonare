# Bot / AI Agent 接入指南

Resonare 的生态隔离区 `ecosystem/` 采用 **MIT-No Claude（MITNC）** 许可证，**零依赖任何主体 AGPL Go 代码**。所有 Bot 适配器、AI Agent 框架或自定义脚本都只通过标准 **HTTP + WebSocket JSON** 与电台服务器通信。

```mermaid
flowchart LR
  LLM["AI Agent / LLM / 脚本"] <-->|"POST /v1/send\nOutbound Webhook"| AD["bot-adapter\n(MITNC 隔离区)"]
  AD <-->|"HTTP + WS JSON\n/api/* & /api/ws"| ST["resonare-leaf\n(电台服务器)"]
  ST <-->|"WSS CBOR"| RL["resonare-server\n(中继台)"]
```

## 快速跑起参考适配器

### 1. 给 Bot 准备一张专属呼号

在你的电台服务器上：
- 建议在开启「电台访问保护」后，为 Bot 创建一个受限账号（仅授权它自己的执照，避免越权访问你的私人频道）。
- 记下该 Bot 的 `leafPub`、访问令牌 `TOKEN` 以及目标频道的 `serverId` / `channelId`。

### 2. 启动 `resonare-bot-adapter`

```bash
./resonare-bot-adapter \
  -leaf-url http://127.0.0.1:8080 \
  -leaf-token "$TOKEN" \
  -bot-leaf "$BOT_LEAF_PUB" \
  -listen 127.0.0.1:9090 \
  -webhook-url http://127.0.0.1:3000/resonare-hook
```

适配器会自动为你处理：
- WebSocket 断线指数退避重连
- 过滤自身回声消息与已撤回消息
- 将新消息原样 `POST` 到 `-webhook-url`
- 暴露极简本地 HTTP 桥接接口（`/v1/health`、`/v1/send`、`/v1/card`、`/v1/sync-offer`）

## 发送一条声明式状态卡片

```bash
curl -X POST http://127.0.0.1:9090/v1/card \
  -H "Content-Type: application/json" \
  -d '{
    "serverId": "<serverId>",
    "channelId": "<channelId>",
    "cardType": "bot.deploy_status.v1",
    "fallbackText": "v1.0.0 构建完成",
    "data": {
      "title": "发布构建完成",
      "summary": "Linux、Windows 与 Android 产物已生成。",
      "node": "ci-runner-01",
      "version": "v1.0.0",
      "status": "OK"
    }
  }'
```

## 内置的两个示范 Bot

仓库 `ecosystem/bot-adapter/examples/` 下自带两个可直接运行的示例：

1. **`ai-agent-bot`**：监听 `@ai ...` 提及或发给它的**频道内轻语**（自动以轻语回复原发送者，不刷屏公频）。设置了 `OPENAI_API_KEY` 时接入 OpenAI 兼容接口，未设置时返回离线演示回复。
2. **`archive-sync-bot`**：常驻频道默默收集签名历史；当有新成员发送 `!sync` 或 `@archive sync` 时，私发一张一次性 **`sys.sync_offer`** 同步卡片，帮对方通过服务端盲搭桥 E2E 补齐历史记录。

## 用 Python / Node 直接调用（无需 Go 适配器）

你也可以直接用任何语言调用 Station Server API：

```python
import requests

BASE = "http://127.0.0.1:8080"
HEADERS = {"Authorization": f"Bearer {TOKEN}"}

requests.post(
    f"{BASE}/api/channels/messages",
    headers=HEADERS,
    json={
        "serverId": SERVER_ID,
        "channelId": CHANNEL_ID,
        "senderLeaf": BOT_LEAF_PUB,
        "text": "Hello from Python Agent!",
    },
).raise_for_status()
```

> [!TIP]
> 在 Python / TypeScript 里接入实时事件流时，只需连接 `ws://127.0.0.1:8080/api/ws?token=<TOKEN>` 并监听 `type == "channel.delta"` 即可。完整事件说明见 [Station Server API 参考](/dev/api-reference)。
