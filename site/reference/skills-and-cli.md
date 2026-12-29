---
title: 16 Lifecycle Skills & CLI Reference (ssotctl & ssot-lint)
description: Complete reference for TDLE's 16 closed-set lifecycle engineering skills, the pure-Go ssotctl local multi-harness runtime, and the standalone ssot-lint AST contract verifier.
---

# 16 Lifecycle Skills & CLI Reference

TDLE ships a **closed set of 16 skills** paired with two focused Go binaries: `ssotctl` (local developer/agent orchestration) and `ssot-lint` (optional, standalone CI contract and anti-fake-green verifier).

## The 16 Closed-Set Skills

| Phase | Skill | Responsibility |
| :--- | :--- | :--- |
| **Routing & Mode** | `truth-mode` | Single entry router: SSOT layer ownership check, 4-tier progressive adoption, 8 multi-model workflow cards (`council`, `interrogate`, `arena`, `swarm`), and ACP peer dispatch |
| **Pre-Spec Clarity** | `clarity` | Sharpens ambiguous requests with domain terminology, premise falsification, decision-tree branching, and external acceptance criteria |
| **Design & Plan** | `to-outcome` | `L1` Mission and `L2` Outcome / User Journey (`UJ-NN.DXX` decision flowcharts) |
| | `to-story` | `L2` SPIDR `Path` / `Rule` User Stories with binary EARS `AC-XX` and `EX-XX` examples |
| | `to-architecture` | `L3` deep-module ownership (`ownership.md`), 4-column `## Seams` closure, `system-overview.md`, and optional DDD `docs/domain/` |
| | `to-contract` | `L4` black-box Coding Design Contracts (UML/state/sequence + `FT/PBT` ledgers + optional Quint/Lean); supports standalone Contract-First mode |
| | `to-plan` | Delivery Plan DAG and write-disjoint atomic Unit decomposition |
| | `to-design` | `L2` accepted UX prototypes (`docs/design/UX-NN`, static HTML + visual design assets, co-produced and cross-validated with `UJ`/`US`) and UX-driven 7-key `docs/design/DESIGN.md` token contracts, native token tests / `stylelint`, and live browser geometry checks |
| **Execute, Review & Evolve** | `implement` | Red-first Unit execution, readiness preflight, risk-triggered mutation testing, and Static / Behavior / Live proof |
| | `engineering-principles` | 31 single-hop engineering judgment principles (read 0–2 on real trade-offs; never bulk-loaded) |
| | `engineering-playbooks` | 12 tactical execution playbooks (`bug-fix`, `perf-issue`, `hillclimb`, `runtime-forensics`, `prototype`, `babysit`, `eval`) |
| | `unslop` | Single-hop anti-slop router across `writing` (clear prose), `code` (diff simplification & debt survey), and `design` (anti-boilerplate UI/architecture) |
| | `code-review` | Single-pass independent high-reasoning spec & safety review with the `L1–L5` safety confidence ladder |
| | `ship-workflow` | Dual-axis Code Forge (GitHub / GitLab) × Work Tracker (Issues / Linear / Jira / Notion) delivery topology and hard confirmation gates |
| | `ux-acceptance` | Post-deploy walkthrough by 5–10 isolated Personas in real browsers with mechanical record audit and self-contained HTML visual reports |
| | `retro` | Cross-harness session retrospective and periodic Dreaming rule pruning (`PRUNE / MERGE / PROMOTE / TUNE`) gated by `Trigger + Holdout` verification |

## Local Agent Runtime: `ssotctl`

```text
ssotctl init [--scope project|user] [--force] [--bin-dir <dir>] [--no-bin]
ssotctl peer discover | probe | register | trust | run
ssotctl retro sessions [--days 7] [--all-repos] [--harness claude,codex,omp,antigravity] [--extra-dir label=dir]
ssotctl setup check
ssotctl setup configure-models --document <file>
ssotctl version
```

All commands accept `--repo <dir>` and `--json`.

## Standalone Neutral Contract Linter: `ssot-lint`

`ssot-lint` has zero dependency on TDLE or any AI agent plugin. Go test scanning uses built-in `go/ast`; TypeScript, JavaScript, Python, and Rust scanning uses `@ast-grep/cli`.

```text
ssot-lint contract [paths... | --all | --against <base>]
ssot-lint readiness [--check <ID> ...] [--verify-implementation] <contract paths...>
ssot-lint ownership [--against <base>] [--production-ownership]
ssot-lint ac-titles [--against <base>] [--fix]
ssot-lint scan weak-tests
ssot-lint version
```
