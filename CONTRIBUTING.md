# Contributing to Resonare

## 分支与开发模式

- 仓库采用**单一 `main` 线性开发**，不维护长期特性分支。
- 重要阶段完成后在 `main` 上打附注标签记录里程碑（例如 `v0.0.0-phase0`、`v0.1.0-phase1`、`v1.0.0`）。

## 提交信息格式

```text
<type>(<scope>): <简短动词开头中文摘要>

[可选正文：仅在“为什么改 / 关键取舍 / 破坏性变更”不明显时填写]
```

### 允许的 `<type>`

- `feat`：新功能或新协议能力
- `fix`：缺陷修复
- `refactor`：不改变外部行为的内部重构
- `docs`：对外文档、规范、README
- `test`：补充或调整测试与契约测试套件
- `style`：UI 样式、Design Token、排版或代码格式化
- `perf`：性能优化
- `chore`：工程杂项（`flake.nix`、`Makefile`、依赖更新、CI）

### 常用 `<scope>`

`protocol` / `crypto` / `server` / `store` / `media` / `leaf` / `web` / `admin` / `mygo` / `tui` / `ecosystem` / `deploy` / `docs` / `dev`（跨模块可省略）。

### 示例

- `feat(protocol): 实现 CBOR 外层字节签名与 req_id 帧路由`
- `fix(web): 修复暗色滚动条并调整头像顶端对齐`
- `chore(ecosystem): 初始化 MITNC 协议规范与 Bot 适配器隔离区`

## 五条提交卫生原则

1. **Green Main**：每笔提交前确认受影响模块通过 `go test ./...` 或 `pnpm --dir apps/web build`。
2. **原子提交**：一笔提交只完成一件独立的事，不混杂无关改动。
3. **许可边界分离**：`ecosystem/`（MITNC 隔离区）的改动必须单独提交，严禁与 AGPL 主体混在同一提交中。
4. **禁止脏物入库**：不要提交私钥、`.env`、`*.db`、`build/`、`node_modules/`、`apps/mygo-app/webdist/*` 或本地 `dev_doc/`。
5. **标签标记里程碑**：不在长分支上堆积未合并改动，使用 `git tag -a` 记录验收节点。

## NixOS 开发环境

```bash
nix develop
```

如遇 GitHub API 无法访问，可临时覆盖本地系统 `nixpkgs`：

```bash
nix develop --override-input nixpkgs flake:nixpkgs
```
