---
title: Progressive 4-Tier Adoption & Four-Layer SSOT
description: How to adopt TDLE progressively from zero-doc brownfield work (Tier A) and Contract-First slices (Tier B) up to full L1-L4 SSOT governance (Tier D).
---

# Progressive 4-Tier Adoption & Four-Layer SSOT

**TDLE never forces teams to document an entire legacy repository upfront.** Instead, it provides four progressive adoption tiers (`Tier A` through `Tier D`) that scale ceremony strictly with system complexity. `ssot-lint contract` automatically detects `Tier B`, `Tier C`, or `Tier D` from the repository directory structure—no mode flags required.

## Which TDLE adoption tier should my repository use?

| Tier | Best For | Minimum Repo Artifacts | Active Skills & Guardrails |
| :--- | :--- | :--- | :--- |
| **Tier A · Zero-Doc Engineering** | Day-1 brownfield work, bug fixes, small scripts | **0 new docs** | `clarity` · `engineering-playbooks` · `engineering-principles` · `unslop` · `code-review` · `ship-workflow` · `retro` |
| **Tier B · Contract-First Slice** | Simple services/CLIs, or strangling one high-risk legacy module | **1 contract** (`docs/contracts/<slug>-contract.md`) + `@covers(...)` in tests | `to-contract` (no `L1–L3` prerequisite) → `implement` → native CI (optional `ssot-lint contract` / `readiness`) |
| **Tier C · Story + Merged Contract** | Rule-heavy apps or monoliths with straightforward module boundaries | `docs/user-story/` + `docs/contracts/` | `to-story` → `to-contract` (`L3/L4` merged) → `implement` |
| **Tier D · Full 4-Layer Enterprise SSOT** | Multi-runtime systems, concurrent state machines, long-lived teams | `MISSION.md` + `user-story/` + `architecture/` + `contracts/` | `to-outcome` → `to-story` → `to-architecture` → `to-contract` (optional Quint/Lean) → `to-plan` → `implement` → `ux-acceptance` → `retro` |

## How does Four-Layer SSOT ownership prevent spec drift?

In full `Tier D` governance, every engineering fact belongs to exactly **one** upstream owner, and downstream layers may never silently invent or override upstream semantics:

1. **L1 Mission (`docs/MISSION.md`)**: System purpose, non-goals, and strategic boundaries.
2. **L2 Outcome, Journey, Story & UX (`docs/outcome/`, `docs/user-journey/`, `docs/user-story/`, `docs/design/`)**: Measurable outcomes, `UJ-NN.DXX` decision branches, SPIDR `Path`/`Rule` user stories with binary EARS `AC-XX` and `EX-XX` examples, and (for UI-facing products) accepted UX prototypes (`docs/design/UX-NN`, static HTML + visual design assets) co-produced and bidirectionally cross-validated (`UI/UX == US/UJ`) with `UJ`/`US` and converging with UX-driven `docs/design/DESIGN.md`.
3. **L3 Deep Module Architecture (`docs/architecture/`)**: Module ownership (`ownership.md`), 4-column bidirectional `## Seams`, cross-carrier `system-overview.md`, and optional DDD `docs/domain/`.
4. **L4 Black-Box Coding Design Contract (`docs/contracts/`)**: Public seams, invariants, Mermaid state/class/sequence diagrams, and `FT`/`PBT` verification ledgers claimed by real tests via `@covers(...)`.

When an agent discovers a missing or contradictory requirement while coding at L4, it stops and escalates **one level up** to the direct upstream owner rather than patching around the defect in code.

## What does Zero Reverse Dependency mean in practice?

- Your business repository **never installs TDLE in CI**.
- Your `AGENTS.md` **never hardcodes TDLE plugin or skill names**.
- No proprietary `docs/.ssot.json` is required (`.ssot-lint.json` is strictly optional for custom source roots).
- If you uninstall TDLE tomorrow, your repository builds, tests, and ships 100% independently.
