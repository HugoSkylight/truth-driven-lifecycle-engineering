---
layout: home
title: TDLE — 事实驱动生命周期开发工程（Truth-Driven Lifecycle Engineering）
description: 面向 Claude Code、OpenAI Codex、OpenCode 的开源零锁定 Spec-Driven Development（SDD）与 AI 工程治理体系，提供机械反假绿 ssot-lint 与多宿主运行时 ssotctl。

hero:
  name: "TDLE"
  text: "事实驱动生命周期开发工程"
  tagline: 面向 Claude Code、OpenAI Codex、OpenCode 的开源、零锁定规范驱动开发（SDD）与 AI 工程治理体系。
  actions:
    - theme: brand
      text: 3 分钟快速上手
      link: /zh/guide/quick-start
    - theme: alt
      text: SDD 框架横向对比
      link: /zh/compare/sdd-frameworks
    - theme: alt
      text: 访问 GitHub
      link: https://github.com/HugoSkylight/truth-driven-lifecycle-engineering

features:
  - title: 零反向依赖（Zero Lock-in）
    details: TDLE 适配业务仓库，业务仓库绝不反向锁死 TDLE。随时卸载插件，代码、测试与原生 CI 依然 100% 独立运行。
  - title: 机械级反假绿（Anti-Fake-Green）
    details: L4 契约声明 Reject 防线并由 @covers(...) 反向认领；独立中立工具 ssot-lint 基于 AST 拦截无断言空壳测试与伪属性测试。
  - title: 四档渐进接入（新旧通吃）
    details: 存量老项目可从零新增文档（档 A）或单模块 25 行黑盒契约（档 B）当天起步，仅随系统复杂度平滑升档至 L1-L4。
  - title: 多宿主协同与负熵自进化
    details: 通过 ssotctl peer 探测多编码宿主并自动排除同族模型自审；retro 扫描跨宿主日志优先做规则减法，防止 AGENTS.md 膨胀。
---

## 什么是 TDLE（Truth-Driven Lifecycle Engineering）？

**TDLE（Truth-Driven Lifecycle Engineering，事实驱动生命周期开发工程）** 是一套开源、零锁定的 **Spec-Driven Development（SDD，规范驱动开发）** 与 AI 工程治理体系，原生适配 **Claude Code、OpenAI Codex、OpenCode** 等多 Agent 编码宿主。

当编码代理成为主力执行者后，传统研发流程会出现四类系统性退化：跨会话隐含上下文丢失、设计规范与代码实现漂移、Agent 用空壳/永真断言凑“假绿”过门禁，以及 `AGENTS.md` 不断堆叠成冲突补丁集。TDLE 用清晰归属的四层 SSOT 事实治理、纯 Go 本地多宿主运行时（`ssotctl`）、可选独立中立 AST 检查器（`ssot-lint`），以及 **16 个闭集技能**、**31 条工程判断原则**与 **12 套执行剧本**系统性根治上述问题。

## 30 秒安装（免 Go / 免 Node）

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

cd /path/to/your-project
ssotctl init
```

- **Windows PowerShell**：`irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex`
- **CI 仅装中立检查器（`ssot-lint`）**：`curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --only-lint`
