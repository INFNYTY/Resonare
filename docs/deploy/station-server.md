# 部署独立电台服务器

如果你想在家里 NAS、树莓派或团队内网服务器上常驻一个客户端本体，让手机、电脑、浏览器与 AI Bot 共享同一套数据，推荐部署独立的 **`resonare-leaf`（电台服务器）**。

## 方式一：单二进制运行（带静态 Web 前端）

```bash
export RESONARE_LEAF_KEY=$(openssl rand -hex 32)

./resonare-leaf \
  -addr 0.0.0.0:8080 \
  -data-dir /var/lib/resonare-station \
  -web-dir ./apps/web/dist \
  -lan-discovery
```

浏览器打开 `http://<你的内网IP>:8080` 即可直接进入完整的 Web 客户端。

> [!WARNING]
> 若 `-addr` 监听在非 `127.0.0.1` 的局域网或公网地址，**请务必立即在「我 → 电台访问与账号」中开启多人访问保护**，或放在带鉴权 / VPN 的反向代理之后。

## 方式二：Docker 运行

参考仓库内的 [deploy/leaf.Containerfile](https://github.com/INFNYTY/resonare/blob/main/deploy/leaf.Containerfile) 与 [deploy/compose.example.yml](https://github.com/INFNYTY/resonare/blob/main/deploy/compose.example.yml)：

```bash
docker run -d --name resonare-station \
  -e RESONARE_LEAF_KEY="$(openssl rand -hex 32)" \
  -p 8080:8080 \
  -v station-data:/data \
  resonare-leaf:latest
```

## 启动参数一览

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-addr` | `127.0.0.1:8080` | Leaf API 与可选静态 Web 的监听地址 |
| `-data-dir` | `./leaf-data` | SQLite、保险库元数据与表情缓存目录 |
| `-passphrase` | 空 | 当未设置 `RESONARE_LEAF_KEY` 时用于派生保险库密钥 |
| `-web-dir` | 空 | 可选静态 Web 客户端目录（留空则仅提供 API） |
| `-lan-discovery` | `false` | 开启匿名薄广播局域网发现（UDP 41920） |
| `-lan-port` | `41920` | 局域网 UDP 发现端口 |

## 静态前端与 S3 托管文档联动

`resonare-leaf` 的 `/api/*` 与 WebSocket `/api/ws` 均为标准 HTTP 接口，你也可以把 `apps/web/dist` 托管到任意静态服务器或内网 Nginx，并将 `/api/` 反向代理到电台服务器。

## 备份建议

只需定期备份 `-data-dir` 目录，或调用 **备份与恢复** 界面导出 `.rsonexp2` 加密备份文件即可。若你使用 `RESONARE_LEAF_KEY` 加密本地保险库，请务必将该密钥与数据目录分开妥善保存。
