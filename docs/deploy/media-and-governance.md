# S3 媒体存储、配额与治理

中继台部署者是 Resonare 生态里的一等主体。你完全可以用环境变量或内嵌 **Web 管理面板（`/admin/`）** 精细控制带宽、磁盘、防滥用配额与隐私合规开关。

<figure class="rsr-shot">
  <img src="../assets/screenshots/admin-panel.png" alt="Resonare 服务端 Web 管理面板" />
  <figcaption>嵌入式 Web 管理面板：统一管理策略开关、执照/呼号配额、邀请码、审计日志与 S3 状态</figcaption>
</figure>

## 避免大流量压垮中继台：S3 预签名直传直下

如果所有聊天图片与表情包都经由中继台代理转发，服务器出网带宽很快就会变成瓶颈。配置 S3 兼容私有桶（MinIO、Cloudflare R2、AWS S3、RustFS 等）后，Resonare 自动切换到 **`s3-direct` 模式**：

```mermaid
sequenceDiagram
  participant C as 电台服务器
  participant R as 中继台服务端
  participant S3 as S3 / MinIO / R2 私有桶
  C->>R: 1. 请求上传/下载（携带文件 SHA-256 指纹）
  alt 命中指纹去重
    R-->>C: 立即返回已有 objectId（零流量上传）
  else 未命中
    R-->>C: 签发短时预签名 PUT/GET URL（不代理字节）
    C->>S3: 2. 客户端直传 / 直下媒体字节
  end
```

### S3 环境变量

| 环境变量 | 必填 | 说明 |
|---|---|---|
| `RESONARE_S3_ENDPOINT` | 是 | 服务端访问对象存储的内部端点（如 `http://minio:9000`） |
| `RESONARE_S3_PUBLIC_ENDPOINT` | 推荐 | 返回给客户端直传/直下用的公网端点（如 `https://s3.example.com`） |
| `RESONARE_S3_BUCKET` | 是 | 私有桶名称（无需开放公共读权限） |
| `RESONARE_S3_REGION` | 否 | 区域名称（MinIO / R2 可填 `auto` 或 `us-east-1`） |
| `RESONARE_S3_ACCESS_KEY` | 是 | 对象存储 Access Key |
| `RESONARE_S3_SECRET_KEY` | 是 | 对象存储 Secret Key |

> [!TIP]
> 表情包与重复图片会自动做 **SHA-256 指纹去重**，配合客户端本地磁盘缓存与 S3 滚动过期清理，可显著降低存储成本与公网带宽。

## 配额、限流与合规策略（环境变量）

以下策略既可通过启动环境变量设置默认值，也可以在管理面板实时热更新并**重新签名下发给在线客户端**（`ServerPolicy`）：

| 环境变量 | 说明 |
|---|---|
| `RESONARE_ALLOW_DM_E2EE` | 是否允许单聊端到端加密（默认 `true`；关闭后客户端绝不会静默降级） |
| `RESONARE_REQUIRE_BOT_DECLARATION` | 是否要求接入的 Bot 上报标识（约定上报，非密码学强制） |
| `RESONARE_ALLOW_PUBLIC_CREATE` | 是否允许普通执照创建公开频道 |
| `RESONARE_ALLOW_PRIVATE_CREATE` | 是否允许普通执照创建私密频道 |
| `RESONARE_BUFFER_RETENTION` | 消息滚动缓冲保留时间（如 `168h` = 7 天） |
| `RESONARE_MEDIA_RETENTION` | 媒体文件过期清理周期 |
| `RESONARE_MAX_MEDIA_MB` | 单文件上传大小上限（MB） |
| `RESONARE_MAX_LEAVES_PER_ROOT` | 单张执照最多允许注册多少个呼号 |
| `RESONARE_MAX_CHANNELS_PER_ROOT` | 单张执照最多允许创建多少个频道 |
| `RESONARE_MAX_PERSONAL_PER_LEAF` | 每个呼号允许开通的个人广播数（默认 `1`） |
| `RESONARE_CHANNEL_RATE_PER_HOUR` | 每张执照每小时允许创建的频道数（防刷频点） |

## 邀请码与执照吊销

- **限次数 / 限有效期邀请码**：按需发码，发现滥用时可在管理面板一键吊销（`revoked`）。
- **执照审计**：中继台可以查看已接入执照列表与封禁记录，但**不会向普通群友泄露执照与呼号之间的对应关系**。
