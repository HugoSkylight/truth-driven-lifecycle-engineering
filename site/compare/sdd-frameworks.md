---
title: TDLE vs GitHub Spec Kit vs BMAD-METHOD vs OpenSpec
description: Objective comparison of Spec-Driven Development (SDD) frameworks for AI coding agents across brownfield adoption, CI coupling, anti-fake-green verification, cross-model review, and rule hygiene.
---

# TDLE vs GitHub Spec Kit vs BMAD-METHOD vs OpenSpec

**Spec-Driven Development (SDD)** frameworks like **GitHub Spec Kit**, **BMAD-METHOD**, and **OpenSpec** each solve different parts of AI-assisted software engineering. **TDLE (Truth-Driven Lifecycle Engineering)** focuses specifically on **zero-lock-in production governance, mechanical anti-fake-green AST verification, cross-model-family peer review, and negative-entropy rule pruning** across both brownfield and greenfield repositories.

## Side-by-Side Comparison Matrix

| Dimension | **TDLE** | **GitHub Spec Kit** | **BMAD-METHOD** | **OpenSpec** |
| :--- | :--- | :--- | :--- | :--- |
| **Core Philosophy** | Progressive 4-tier SSOT governance + mechanical verification | Structured linear pipeline (`Constitution → Spec → Plan → Tasks`) | Enterprise multi-agent agile simulation (PM / Architect / Dev / QA) | Lightweight, change-centric delta specs (`Propose → Apply → Archive`) |
| **Brownfield / Legacy Entry** | **Tier A (0 docs)** or **Tier B (1 module contract)**; scales to `L1–L4` only when needed | Medium; best suited for greenfield or structured new features | High ceremony; upfront PRD / role setup is heavy for small fixes | **Very low friction**; built specifically for iterative brownfield deltas |
| **Repo & CI Coupling** | **Zero Reverse Dependency** (repo builds & passes CI without TDLE; optional neutral `ssot-lint`) | Markdown templates + CLI workflow artifacts in repo | Role prompts and agile tracking artifacts in repo | Lightweight delta & archive directories in repo |
| **Anti-Fake-Green Verification** | **Mechanical AST linting (`ssot-lint`)**: blocks unclaimed `@covers`, assertion-free tests, fake PBT | Prompt-guided review & analyze loops | Role-based QA agent review | Agent self-check against change delta |
| **Cross-Model Review** | **Native (`ssotctl peer`)**: live ACP/CLI probe, auto-excludes same-model-family self-review | Single-host / manual | Multi-persona (often same underlying model unless manually wired) | Single-host / manual |
| **Rule Bloat / Context Hygiene** | **Negative-entropy `retro`**: cross-harness log mining + `PRUNE / PROMOTE` + Holdout check | Static `constitution.md` (manual maintenance) | Comprehensive role docs (manual maintenance) | Archiving keeps active delta small |
| **Post-Deploy UX Verification** | **Built-in (`ux-acceptance`)**: 5–10 isolated Personas in real browsers + HTML visual report | Not built-in | Not built-in | Not built-in |
| **Best Fit** | Production monorepos, high-reliability services, and teams preventing spec drift & test gaming | Teams wanting a clean, standardized spec-to-task template pipeline | Large enterprise teams mirroring full agile Scrum/PRD ceremonies | Solo devs or fast-moving teams wanting minimal-overhead change specs |

## When should I choose TDLE over other SDD frameworks?

Choose **TDLE** if your team faces any of these four production pain points:

1. **You cannot afford tool lock-in**: You want an agent workflow that leaves zero proprietary dependency in your repository or CI pipeline.
2. **Agents game your test suite ("fake green")**: Prompt-based QA misses assertion-free tests, skipped checks, or mocked-out property tests. You want static AST enforcement (`ssot-lint`) that fails CI mechanically.
3. **You need independent cross-model review**: Reviewing Claude code with Claude (or GPT code with GPT) creates correlated blind spots. `ssotctl peer` probes installed harnesses and excludes same-model-family self-review automatically.
4. **Your `AGENTS.md` keeps growing into contradictory rules**: `retro` mines local session logs across harnesses to delete obsolete rules (`PRUNE`) or promote recurring rules into linters (`PROMOTE`), validated against Holdout cases.

## When is another SDD framework a better fit?

- Choose **OpenSpec** if you want the lightest possible delta-spec workflow for solo or small-team brownfield iterations without contract ledgers or AST linters.
- Choose **GitHub Spec Kit** if your organization prefers a straightforward, standardized `Constitution → Spec → Plan → Tasks` template pipeline.
- Choose **BMAD-METHOD** if you explicitly want to simulate a full agile Scrum team with dedicated PM, Architect, Developer, and QA agent personas.
