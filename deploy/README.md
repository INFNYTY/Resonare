# Resonare 部署清单

本目录包含两条相互独立的部署路径：**中继台（`resonare-server`）** 与 **电台服务器（`resonare-leaf`，纯后端）**。独立静态 Web 前端（`apps/web/dist` / `resonare-web-dist.tar.gz`）单独构建托管，也可通过 `-web-dir` 挂载。

## 文件说明

| 文件 | 用途 |
| --- | --- |
| `quickstart.sh` | 一键启动脚本（`server` / `leaf` / `docker`），首次启动自动生成密钥与默认配置 |
| `server.Containerfile` | 中继台 OCI 镜像（内置管理面板 + `ca-certificates` + 健康检查） |
| `leaf.Containerfile` | 电台服务器 OCI 镜像（纯 Go 后端 + `ca-certificates`） |
| `compose.example.yml` | Docker Compose 示例（中继台 + 默认仅监听回环的电台服务器） |

## 快速启动

```bash
chmod +x deploy/quickstart.sh
./deploy/quickstart.sh server
./deploy/quickstart.sh leaf
./deploy/quickstart.sh docker
```

## 配置文件说明

- **中继台**：`<dataDir>/server.json`（监听地址、域名、媒体目录、TLS、S3 配置）；首次无环境变量启动自动生成 `<dataDir>/server-secrets.json`（含 `serverKey`、`masterKey` 与 `adminToken`）。
- **电台服务器**：`<dataDir>/station.json`（监听地址、`allowedOrigins`、`trustProxy`、`allowedMediaHosts`、`lanDiscovery`、`tlsCert`/`tlsKey`/`caCert`）；首次无密钥启动自动生成 `<dataDir>/vault.key`。

> 若独立托管静态 Web 前端并跨域接入电台服务器，请在电台服务器 `station.json` 或客户端「我 → 电台网络与跨域配置」中将 Web 页面 Origin 加入 `allowedOrigins`。
