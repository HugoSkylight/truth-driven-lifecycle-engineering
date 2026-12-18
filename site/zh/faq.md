---
title: 常见问题（FAQ）
description: 关于 TDLE（事实驱动生命周期开发工程）的高频问答：零反向依赖、存量项目接入、防假绿测试、英文契约支持与 AGENTS.md 膨胀治理。
---

# 常见问题（FAQ）

## 什么是 Truth-Driven Lifecycle Engineering（TDLE）？

**Truth-Driven Lifecycle Engineering（TDLE，事实驱动生命周期开发工程）** 是一套开源的 Spec-Driven Development（SDD）与 AI 工程治理体系，适配 Claude Code、OpenAI Codex、OpenCode 等多编码宿主。它通过渐进式四档 SSOT 契约、纯 Go 本地多宿主运行时（`ssotctl`）以及可选的独立 AST 检查器（`ssot-lint`），根治跨会话失忆、规范漂移、空壳“假绿”测试与 `AGENTS.md` 规则膨胀。

## 接入 TDLE 会锁死业务仓库或 CI 流水线吗？

不会。TDLE 严格遵循**零反向依赖原则**：业务仓库无需在 CI 安装 TDLE、无需在 `AGENTS.md` 硬编码插件名，也不强制维护私有配置文件。需要多契约强闭合校验的团队可按需在 CI 中独立引入中立二进制 `ssot-lint`，或完全沿用语言原生 Linter 与测试套件。

## 存量老项目（Brownfield）没有文档，可以直接用 TDLE 吗？

可以。TDLE 支持四档渐进接入：老项目可以从**档 A（零新增文档）**当天起步，直接使用 `clarity`、`engineering-playbooks`、`unslop` 和 `code-review`；也可以用**档 B（Contract-First）**只为单个高危模块补 1 份黑盒 L4 契约，完全不必停产补历史文档债。

## TDLE 如何阻止 AI Agent 写出“假绿”空壳测试？

L4 契约强制为每条检查声明 `Reject:` 失败防线，并要求真实测试通过 `@covers(<contract>/<ID>)` 反向认领。独立工具 `ssot-lint` 通过 Go `go/ast` 与 `ast-grep` 对测试代码做静态检查，一旦发现漏认领检查、无断言空壳测试、无条件跳过或缺少原生属性测试框架（`rapid` / `hypothesis` / `fast-check` / `proptest!`）的伪 PBT，直接阻断 CI。

## `ssot-lint` 支持纯英文 L4 契约吗？

支持。`ssot-lint` 原生兼容中文规范标题（`1. 契约边界`、`2. 设计图`、`3. 验证账本`、`### 不变量与禁止漂移`）与英文规范标题（`1. Contract Boundary`、`2. Design Diagrams`、`3. Verification Ledger`、`### Invariants & Non-Negotiables` 及对应英文 FT/PBT 表头）。

## TDLE 如何防止 `AGENTS.md` 越堆越乱？

TDLE 内置负熵演进技能 `retro`（底层由 `ssotctl retro sessions` 驱动）。它不会在每次踩坑后盲目追加新规则，而是索引跨宿主本地会话日志提取真实摩擦，优先执行减法：`PRUNE` 删除过时规则、`MERGE` 合并重复条款、`PROMOTE` 将可机械化规则升格为 Linter 后删除原散文，并用 `Trigger + Holdout` 留出样本防止提示词过拟合。
