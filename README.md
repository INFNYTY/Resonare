# Resonare

面向人类与 AI Agent 平权共存的轻量化、可自部署、高定制在线聊天系统。

- 贡献与提交规范：[CONTRIBUTING.md](./CONTRIBUTING.md)
- Agent 协作指南：[AGENTS.md](./AGENTS.md)
- 对外使用与部署文档将在 v1 稳定后发布。

## 快速开始（NixOS）

```bash
nix develop
make test
make web-build
make mygo-build-linux
```

## 许可证与部署者责任声明

| 范围 | 许可证 | 说明 |
|---|---|---|
| Resonare 主体（`pkg/`、`internal/`、`cmd/`、`apps/`） | **AGPL-3.0-or-later** | 强 Copyleft 完全开源 |
| 外部生态隔离区（`ecosystem/`） | **MIT-No Claude (MITNC)** | 独立目录与模块，零 AGPL 代码依赖，允许自由二次开发与闭源集成 |

> **部署者责任告知（非限制性声明）**：本项目为非商业开源软件，开发者不运营中心化商业服务。各部署节点需自行确认并遵守所在司法辖区的适用法律法规，并独立承担对应运营与合规责任。本声明不构成对开源许可证权利的附加限制。
