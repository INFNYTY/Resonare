# 部署中继台（Docker / 二进制）

`resonare-server` 是整个 Resonare 网络的消息中继与缓冲区节点，内嵌管理面板（`apps/admin-web`）。

## 方式一：Docker Compose（推荐）

仓库内已提供开箱即用的清单：[deploy/compose.example.yml](https://github.com/INFNYTY/resonare/blob/main/deploy/compose.example.yml)。

### 1. 生成三把独立密钥

```bash
export RESONARE_SERVER_KEY=$(openssl rand -hex 32)
export RESONARE_MASTER_KEY=$(openssl rand -hex 32)
export RESONARE_ADMIN_TOKEN=$(openssl rand -hex 24)
export RESONARE_HOST="chat.example.com"
```

> [!IMPORTANT]
> 请务必妥善备份 `RESONARE_SERVER_KEY`（决定中继台 Ed25519 公钥指纹，丢失后所有已固定公钥的客户端都会拒绝重连）和 `RESONARE_MASTER_KEY`（数据库落盘加密主密钥）。

### 2. 一键启动

```bash
docker compose -f deploy/compose.example.yml up -d --build
```

启动后：
- WebSocket 入口：`ws://你的域名:8443/ws`（生产环境建议前置反向代理开启 HTTPS / WSS）
- Web 管理面板：`http://你的域名:8443/admin/`（使用 `RESONARE_ADMIN_TOKEN` 登录）

### 3. 签发第一张邀请码

你可以直接打开管理面板生成邀请码，也可以通过命令行或 Admin API 创建：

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

## 方式二：单二进制直接运行

从 Release 下载对应平台的 `resonare-server`（自带嵌入式管理面板，零外部依赖）：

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

### 切换到 PostgreSQL

当社区规模变大或需要统一数据库运维时，只需切换两个启动参数：

```bash
./resonare-server \
  -db-driver postgres \
  -dsn "postgres://resonare:password@127.0.0.1:5432/resonare?sslmode=disable" \
  ...
```

> [!TIP]
> Resonare 服务端的 SQLite 与 PostgreSQL 适配器通过同一套契约测试验证，重启后频道元数据、`channel_seq`、封禁状态与单聊生命周期零丢失。

## 常见启动参数

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-addr` | `127.0.0.1:8443` | HTTP / WS / 管理面板监听地址 |
| `-host` | `localhost` | 中继台域名标识（用于 `#slug@host` 寻址） |
| `-public-url` | 空 | 本地媒体票据使用的公网 HTTP 基地址 |
| `-db-driver` | `sqlite` | 数据库适配器（`sqlite` 或 `postgres`） |
| `-dsn` | `resonare-server.db` | SQLite 文件路径或 PostgreSQL 连接串 |
| `-media-dir` | 空 | 本地媒体缓冲目录（未配置 S3 时启用） |
| `-admin-token` | 空 | 管理面板 API Bearer 口令（留空则关闭管理 API） |
| `-tls-cert` / `-tls-key` | 空 | 可选内置 TLS 证书与私钥 |
| `-print-invite` | `0` | 启动时自动签发并打印一张限次邀请码 |

## Nginx / Caddy 反向代理示例

以 Caddy 为例（自动签发 HTTPS 证书并透传 WebSocket）：

```txt
chat.example.com {
    reverse_proxy 127.0.0.1:8443
}
```

## 部署者责任告知

本项目为非商业开源软件，开发者不运营中心化商业服务。各部署节点需自行确认并遵守所在司法辖区的适用法律法规，独立承担运营、留存策略与合规责任。本声明不构成对开源许可证权利的附加限制。
