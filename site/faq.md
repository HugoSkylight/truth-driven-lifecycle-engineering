---
title: Frequently Asked Questions (FAQ)
description: Direct answers to common questions about Truth-Driven Lifecycle Engineering (TDLE), repository lock-in, brownfield adoption, anti-fake-green verification, and multi-harness support.
---

# Frequently Asked Questions

## What is Truth-Driven Lifecycle Engineering (TDLE)?

**Truth-Driven Lifecycle Engineering (TDLE)** is an open-source Spec-Driven Development (SDD) and software engineering governance framework for AI coding agents such as Claude Code, OpenAI Codex, and OpenCode. It combines progressive 4-tier SSOT contracts, a pure-Go local multi-harness runtime (`ssotctl`), and an optional standalone AST verifier (`ssot-lint`) to prevent context loss, spec drift, hollow "fake green" tests, and `AGENTS.md` rule bloat.

## Does TDLE lock in my repository or CI pipeline?

No. TDLE enforces **Zero Reverse Dependency**: consumer repositories do not need TDLE installed in CI, do not hardcode TDLE in `AGENTS.md`, and do not require proprietary config files. Teams adopting multi-contract verification can optionally run the standalone, agent-agnostic `ssot-lint` binary in CI, or rely purely on native language linters and test suites.

## Can I use TDLE on an existing brownfield codebase?

Yes. TDLE is designed for progressive adoption across 4 tiers. You can start at **Tier A** with zero new documentation (using `clarity`, `engineering-playbooks`, `unslop`, and `code-review` immediately), or **Tier B** by adding a single black-box L4 contract (`docs/contracts/<slug>-contract.md`) for one high-risk legacy module without documenting the rest of the repository.

## How does TDLE stop AI agents from writing hollow ("fake green") tests?

TDLE contracts declare explicit `Reject:` failure scenarios and require real tests to claim them via `@covers(<contract>/<ID>)`. The standalone `ssot-lint` tool statically inspects Go (`go/ast`) and TypeScript/JavaScript/Python/Rust (`ast-grep`) test files to fail CI on unclaimed checks, assertion-free tests, unconditional skips, or fake property-based tests missing native PBT runners (`rapid`, `hypothesis`, `fast-check`, `proptest!`).

## Does `ssot-lint` support English L4 contracts?

Yes. `ssot-lint` natively accepts both canonical English headings (`1. Contract Boundary`, `2. Design Diagrams`, `3. Verification Ledger`, `### Invariants & Non-Negotiables`, and English FT/PBT ledger headers) and canonical Chinese headings (`1. 契约边界`, `2. 设计图`, `3. 验证账本`, `### 不变量与禁止漂移`).

## How does TDLE prevent `AGENTS.md` from growing into a messy pile of conflicting rules?

TDLE includes a negative-entropy `retro` skill backed by `ssotctl retro sessions`. Instead of endlessly appending new prose rules after every mistake, `retro` scans local session logs across harnesses to identify friction and prioritizes subtraction: `PRUNE` obsolete rules, `MERGE` duplicates, or `PROMOTE` enforceable rules into mechanical linters and delete the prose—gated by `Trigger + Holdout` validation to prevent overfitting.
