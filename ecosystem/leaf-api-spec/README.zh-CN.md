# Resonare 电台服务器（Leaf）API 规范（v2.1）

[English](./README.md) | **简体中文**

许可证：**MIT-No Claude (MITNC)** — 与 AGPL 主体核心完全物理隔离。

外部界面、命令行工具、Bot 适配器与 AI Agent 框架均统一且仅通过标准 **HTTP + WebSocket JSON** 与运行中的 `resonare-leaf` 守护进程（**电台服务器 / Station Server**）交互。

## 规范文件

- [openapi.yaml](./openapi.yaml) — 完整的 OpenAPI 3.1.0 接口定义，覆盖全部 62 条真实 HTTP 路由、请求/响应模型与鉴权规则。
- [events.zh-CN.md](./events.zh-CN.md)（[English](./events.md)）— WebSocket `/api/ws` 全部 10 类实时事件、按执照隔离过滤规则，以及参考 Bot 适配器本地桥接协议。

## 鉴权与运行模式

- **内嵌单人模式**（`GET /api/health` 返回 `"embedded": true`）：默认仅监听回环地址且免登录。
- **独立多人模式**（`GET /api/auth/status` 返回 `"enabled": true`）：
  - HTTP 请求：`Authorization: Bearer <token>`
  - WebSocket 连接：`ws://<host>/api/ws?token=<token>`
- 非管理员账号严格受限于其被授权的 `allowedRoots`（执照列表）。

## 完整接口矩阵

| 分组 | 方法 | 路径 | 权限 | 用途 |
|---|---|---|---|---|
| 系统 | `GET` | `/api/health` | 公开 | 存活检查与 `embedded` 运行模式标识 |
| 系统 | `GET` | `/api/ws` | 查询参数令牌 | 实时 JSON 事件流 |
| 鉴权 | `GET` | `/api/auth/status` | 公开 | 查询鉴权模式与当前会话 |
| 鉴权 | `POST` | `/api/auth/setup` | 首次公开 | 初始化首位管理员账号 |
| 鉴权 | `POST` | `/api/auth/login` | 公开 | 登录并获取 Bearer 令牌 |
| 鉴权 | `POST` | `/api/auth/logout` | 会话 | 注销当前会话令牌 |
| 鉴权 | `POST` | `/api/auth/password` | 会话 | 修改当前账号口令并无缝轮换令牌 |
| 鉴权 | `GET/POST` | `/api/auth/users` | 管理员 | 列出或创建本地账号 |
| 鉴权 | `PUT/DELETE` | `/api/auth/users/{username}` | 管理员 | 更新角色/执照授权或删除账号（保护末位管理员） |
| 身份 | `GET/POST` | `/api/roots` | 授权/管理员 | 列出或创建执照（`rootPub`） |
| 身份 | `GET/POST` | `/api/leaves` | 授权 | 列出或创建呼号（`leafPub`） |
| 身份 | `POST` | `/api/leaves/register` | 授权 | 向指定中继台注册呼号 |
| 身份 | `POST` | `/api/leaves/profile` | 授权 | 更新呼号签名资料与昵称 |
| 中继台 | `GET` | `/api/servers` | 授权 | 列出已绑定的中继台与签名策略 |
| 中继台 | `POST` | `/api/servers/invite` | 授权 | 固定中继台公钥并核销邀请码 |
| 中继台 | `POST` | `/api/servers/connect` | 授权 | 重连已绑定中继台 |
| 中继台 | `POST` | `/api/servers/disconnect` | 授权 | 断开已绑定中继台 |
| 频道 | `GET/POST` | `/api/channels` | 授权 | 列出已加入频道或创建公开/私密/个人广播 |
| 频道 | `POST` | `/api/channels/resolve` | 授权 | 解析 `#slug@host` 或 `rson://ch/...`（含 `ownerLeaf`） |
| 频道 | `POST` | `/api/channels/join` | 授权 | 以指定呼号加入/订阅已解析频道 |
| 频道 | `POST` | `/api/channels/leave` | 授权 | 退出频道或取消订阅个人广播 |
| 频道 | `GET` | `/api/channels/members` | 授权 | 列出已缓存的频道成员与角色 |
| 频道 | `POST` | `/api/channels/role` | 授权 | 调整成员角色（`owner`/`admin`/`member`） |
| 频道 | `POST` | `/api/channels/ban` | 授权 | Shadow Freeze 根级防关联封禁 |
| 消息 | `GET/POST` | `/api/channels/messages` | 授权 | 查询或发送消息（支持轻语、引用、@、附件） |
| 消息 | `POST` | `/api/channels/cards` | 授权 | 发送声明式卡片（`sys.*` / `bot.*`） |
| 消息 | `POST` | `/api/messages/retract` | 授权 | 发送君子协定撤回通知 |
| 同步 | `POST` | `/api/channels/sync` | 授权 | 拉取中继台滚动缓冲增量消息 |
| 同步 | `POST` | `/api/channels/sync/offer` | 授权 | 签发一次性 `sys.sync_offer` 历史同步凭证 |
| 同步 | `POST` | `/api/channels/sync/accept` | 授权 | 通过中继台盲搭桥接受同步凭证并验签入库 |
| 联系/私信 | `GET` | `/api/contacts` | 会话 | 列出已保存的通联卡 |
| 联系/私信 | `POST` | `/api/contacts/export` | 授权 | 导出签名 `RSON-CARD-2:` 通联卡 |
| 联系/私信 | `POST` | `/api/contacts/import` | 授权 | 验签并保存 `RSON-CARD-2:` 通联卡 |
| 联系/私信 | `GET` | `/api/dm` | 授权 | 列出私信会话 |
| 联系/私信 | `POST` | `/api/dm/request` | 授权 | 发起私信建联请求 |
| 联系/私信 | `POST` | `/api/dm/accept` | 授权 | 接受私信请求 |
| 联系/私信 | `POST` | `/api/dm/reject` | 授权 | 拒绝（可选静默延迟）私信请求 |
| 联系/私信 | `POST` | `/api/dm/destroy` | 授权 | 销毁私信会话并擦除本地密钥 |
| 联系/私信 | `POST` | `/api/dm/send` | 授权 | 发送 E2EE 私信（禁止静默降级） |
| 隐私 | `GET/POST` | `/api/mutes` | 会话 | 查询或切换呼号本地屏蔽 |
| 隐私 | `POST` | `/api/blocks` | 授权 | 添加/移除根级不透明拉黑 |
| 隐私 | `POST` | `/api/presence` | 授权 | 设置客户端主导的在线状态模式 |
| 隐私 | `POST` | `/api/presence/query` | 授权 | 防探测在线状态查询 |
| 媒体 | `POST` | `/api/media/upload` | 授权 | 上传媒体（支持 S3 直传与客户端加密） |
| 媒体 | `GET` | `/api/media/download` | 授权 | 下载媒体（自动解密已缓存私信媒体） |
| 表情 | `GET` | `/api/stickers` | 会话 | 列出本地收藏的表情包 |
| 表情 | `POST` | `/api/stickers/import` | 会话 | 导入图片至 SHA-256 缓存（上限 2 MiB） |
| 表情 | `POST` | `/api/stickers/favorite` | 会话 | 切换表情收藏状态 |
| 表情 | `POST` | `/api/stickers/send` | 授权 | 发送表情并启用指纹去重 |
| 表情 | `GET` | `/api/stickers/blob` | 授权/可选 | 获取表情图像（响应头标识缓存命中） |
| 样式 | `GET/POST/DELETE` | `/api/style-packs` | 会话 | 管理已安装样式包 |
| 样式 | `GET/POST` | `/api/style-slots` | 会话 | 管理唯一边界槽位优先级（`colors`/`typography`/`layout`） |
| 局域网 | `GET` | `/api/lan/discovered` | 会话 | 列出局域网匿名薄广播发现的节点 |
| 局域网 | `GET` | `/api/lan/peers` | 会话 | 列出已配对局域网电台节点 |
| 局域网 | `POST` | `/api/lan/pair/start` | 管理员 | 发起 6 位短码局域网配对 |
| 局域网 | `POST` | `/api/lan/pair/complete` | 管理员 | 完成双向 HMAC 配对握手 |
| 局域网 | `POST` | `/api/lan/sync` | 管理员 | 触发按执照加密局域网增量同步 |
| 局域网 | `POST` | `/api/lan/p2p/pair` | HMAC | 内部节点间配对握手端点 |
| 局域网 | `POST` | `/api/lan/p2p/sync` | HMAC | 内部节点间加密同步端点 |
| 备份 | `POST` | `/api/export/backup` | 管理员/授权 | 导出 `RSONEXP2` 加密 CBOR 备份 |
| 备份 | `POST` | `/api/import/backup` | 管理员 | 导入并合并 `RSONEXP2` 备份 |
| 备份 | `GET` | `/api/export/archive` | 授权 | 导出可读 JSON 或 Markdown 频道归档 |

## 快速示例

```bash
curl -s http://127.0.0.1:8080/api/health

curl -s -X POST http://127.0.0.1:8080/api/channels/messages \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "serverId": "<serverId>",
    "channelId": "<channelId>",
    "senderLeaf": "<leafPub>",
    "text": "来自外部 Agent 的问候！"
  }'
```
