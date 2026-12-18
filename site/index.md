---
layout: home
title: Truth-Driven Lifecycle Engineering (TDLE)
description: Zero-lock-in Spec-Driven Development (SDD) and AI engineering governance for Claude Code, OpenAI Codex, and OpenCode. Mechanical anti-fake-green ssot-lint + multi-harness ssotctl.

hero:
  name: "TDLE"
  text: "Truth-Driven Lifecycle Engineering"
  tagline: Zero-lock-in Spec-Driven Development (SDD) & AI engineering governance for Claude Code, OpenAI Codex, and OpenCode.
  actions:
    - theme: brand
      text: 3-Minute Quick Start
      link: /guide/quick-start
    - theme: alt
      text: Compare SDD Frameworks
      link: /compare/sdd-frameworks
    - theme: alt
      text: View on GitHub
      link: https://github.com/HugoSkylight/truth-driven-lifecycle-engineering

features:
  - title: Zero Reverse Dependency
    details: TDLE adapts to your repository; your repository never depends on TDLE. Remove the plugin anytime and your builds and CI pass 100% independently.
  - title: Mechanical Anti-Fake-Green
    details: Contracts declare explicit Reject targets claimed via @covers(...). Standalone ssot-lint blocks hollow tests, assertion-free shells, and fake property tests via AST inspection.
  - title: Progressive 4-Tier Adoption
    details: Start with zero new docs on legacy code (Tier A) or a single 25-line black-box contract for one risky module (Tier B), scaling to full L1-L4 SSOT only when warranted.
  - title: Multi-Harness & Negative-Entropy Retro
    details: Probe Claude Code, Codex, OpenCode, and ACP peers via ssotctl peer for cross-family review, and prune AGENTS.md rule bloat with retro Dreaming + Holdout validation.
---

## What is Truth-Driven Lifecycle Engineering (TDLE)?

**Truth-Driven Lifecycle Engineering (TDLE)** is an open-source, zero-lock-in **Spec-Driven Development (SDD)** and software engineering governance framework for AI coding agents including **Claude Code, OpenAI Codex, OpenCode**, and custom ACP harnesses.

When AI coding agents become primary executors in real repositories, four failure modes compound quickly: implicit context vanishes between sessions, specs drift from code, agents pass gates with hollow or tautological tests ("fake green"), and `AGENTS.md` files grow into contradictory patch piles. TDLE solves all four with explicit Single-Source-of-Truth (SSOT) ownership, a pure-Go local multi-harness runtime (`ssotctl`), a standalone multi-language AST verifier (`ssot-lint`), and a closed set of **16 lifecycle skills**, **31 engineering principles**, and **12 execution playbooks**.

## Install in 30 Seconds (Zero Go / Zero Node Required)

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

cd /path/to/your-project
ssotctl init
```

- **Windows PowerShell**: `irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex`
- **CI-only neutral linter (`ssot-lint`)**: `curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --only-lint`
