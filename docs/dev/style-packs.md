# 样式包与自定义卡片开发

Resonare 的外观定制围绕一个简洁原则：**能组合的就叠加，必须唯一的就划清最小边界。**

<figure class="rsr-diagram">
  <img src="../assets/diagrams/style-pack-slots.svg" alt="可组合样式包槽位与声明式卡片沙箱" />
  <figcaption>colors / typography / layout 按槽位选定唯一生效者；cards 数组可多包并行启用，声明式白名单渲染</figcaption>
</figure>

## 最小清单结构（JSON）

一个完整的样式包就是一个声明式 JSON 文件，你可以在客户端 **我 → 样式包 → 安装 / 导入** 中直接粘贴加载：

```json
{
  "id": "community.neon.radio",
  "name": "Neon Radio Theme",
  "version": "1.0.0",
  "description": "柔和高对比夜航风格 + 发布通知卡片",
  "singular": {
    "colors": {
      "light": {
        "--rsr-brand-pink": "#fa86c4",
        "--rsr-brand-blue": "#87ceeb"
      },
      "dark": {
        "--rsr-bg-canvas": "#0b1019",
        "--rsr-bg-sidebar": "#101724",
        "--rsr-brand-pink": "#fa86c4",
        "--rsr-brand-blue": "#87ceeb"
      }
    },
    "layout": {
      "--rsr-radius-bubble": "14px",
      "--rsr-radius-card": "14px"
    },
    "typography": {
      "--rsr-font-mono": "ui-monospace, 'JetBrains Mono', monospace"
    }
  },
  "cards": [
    {
      "cardType": "bot.release_note.v1",
      "title": "版本发布 · {{version}}",
      "accent": "brand",
      "blocks": [
        { "type": "markdown", "content": "{{summary}}" },
        {
          "type": "kv",
          "items": [
            { "label": "平台", "value": "{{platform}}" },
            { "label": "状态", "value": "{{status}}" }
          ]
        },
        { "type": "divider" },
        { "type": "tags", "items": ["{{channel}}", "{{version}}"] }
      ],
      "actions": [
        { "label": "复制版本号", "kind": "copy", "value": "{{version}}" },
        { "label": "触发同步", "kind": "send_command", "value": "!sync" }
      ]
    }
  ]
}
```

## 唯一边界槽位白名单

只有白名单内的 CSS 变量会被客户端应用，确保任意第三方样式包都不会破坏页面布局或遮挡操作按钮。

### `colors` 槽位
- 画布与容器：`--rsr-bg-canvas`、`--rsr-bg-rail`、`--rsr-bg-sidebar`、`--rsr-bg-surface`、`--rsr-bg-elevated`
- 消息气泡：`--rsr-bubble-peer`、`--rsr-bubble-self`
- 边框与文字：`--rsr-border-subtle`、`--rsr-border-strong`、`--rsr-text-primary`、`--rsr-text-secondary`、`--rsr-text-muted`
- 品牌与强调：`--rsr-brand-pink`、`--rsr-brand-blue`、`--rsr-brand-ink`、`--rsr-brand-soft-pink`、`--rsr-brand-soft-blue`、`--rsr-brand-grad`

### `typography` 槽位
- `--rsr-font-sans`、`--rsr-font-mono`

### `layout` 槽位
- `--rsr-radius-bubble`、`--rsr-radius-bubble-tail`、`--rsr-radius-card`、`--rsr-radius-panel`、`--rsr-radius-ctrl`、`--rsr-radius-pill`

## 声明式卡片沙箱规则

为了彻底杜绝 XSS 与任意脚本执行，卡片模板不允许写 HTML 或 JavaScript，只能使用以下 5 种受控 Block：

| Block `type` | 字段 | 渲染效果 |
|---|---|---|
| `text` | `content` | 纯文本段落 |
| `markdown` | `content` | 受控安全 Markdown 渲染 |
| `kv` | `items: [{ label, value }]` | 双列键值信息表 |
| `tags` | `items: string[]` | 圆角胶囊标签组 |
| `divider` | 无 | 细分割线 |

### 交互按钮（`actions`）
- `kind: "copy"`：点击把 `value` 复制到剪贴板。
- `kind: "send_command"`：点击以当前呼号向当前频道发送 `value` 文本（非常适合 Bot 快捷指令）。

### 与卡片发送器自动联动

只要你的样式包安装并启用，模板里的 `{{field}}` 占位符就会**自动出现在输入框 `+ → 发送卡片…` 的卡片发送器里**，生成对应表单与实时预览，人类用户也能直接手动填写发送！
