# AGENTS.md

## 隐私与脱敏要求

- 本仓库为公开开源工具。**禁止**在源码、UI 占位符、默认配置、注释、测试样例、文档或提交信息中写入任何真实公司域名、内部地址、项目 ID、真实用户名、Token 或本机路径。
- 占位符统一使用通用示例（如 `registry.example.com`）。
- 凭据与配置仅保存在用户本机（`0600`），永不入库、永不回显原始 Token。
- 提交前检查 `git diff`，确认无内部信息泄露。

## 开发约束

- HD 插件 GUI 运行在 `sandbox="allow-scripts allow-same-origin"` 的 iframe 中（无 `allow-forms`）：**禁止**依赖 `<form>` `submit`，统一使用 `type="button"` + `onClick`（并配合输入框 `Enter`）。
