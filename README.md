# Truth-Driven Lifecycle Engineering (TDLE)
<!-- TDLE-2.0-BANNER -->

> **TDLE 2.0**: progressively thinner hot path, loosely-coupled [`alint`](docs/tdle-2.0/alint/SETUP.md), frozen `ssot-lint`, and Blood [`ctl`](tools/ctl/README.md). Decision Card: [`docs/tdle-2.0/decision-card.md`](docs/tdle-2.0/decision-card.md). Playbooks/principles are opt-in archives.

[![CI](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/actions/workflows/ci.yml/badge.svg)](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/HugoSkylight/truth-driven-lifecycle-engineering)](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

English | [简体中文](README.zh-CN.md)

**Truth-Driven Lifecycle Engineering (TDLE)** is an open-source, zero-lock-in **Spec-Driven Development (SDD)** and AI engineering governance framework for **Claude Code, OpenAI Codex, OpenCode, and multi-agent coding workflows**—designed as a structural counterpart to traditional SDLC.

Traditional SDLC assumes the same human team holds implicit context across requirements, architecture, code, and tests. When coding agents become primary executors, four failure modes compound rapidly: implicit context vanishes between sessions, specs drift from implementation, agents pass gates with hollow or tautological tests ("fake green"), and `AGENTS.md` files accumulate conflicting prose patches over time.

TDLE replaces prose wishful thinking with explicit Single-Source-of-Truth (SSOT) ownership, **zero reverse dependency** on your repository, a pure-Go local multi-harness runtime (`ssotctl`), an optional standalone multi-language contract and anti-hollow-test verifier ([`tools/ssot-lint/`](tools/ssot-lint/)), and a closed set of **16 lifecycle skills**, **31 engineering principles**, and **13 execution playbooks**. Delete TDLE anytime and your repository continues to build and pass CI 100% independently.

![TDLE Architecture Overview](assets/tdle-architecture.png)

---

## Why TDLE Is Different

- **Zero Reverse Dependency**: TDLE adapts to your repository; your repository never depends on TDLE. Consumer repositories do not need TDLE installed in CI, do not need proprietary config files, and continue to build and pass CI 100% independently if TDLE is removed.
- **Progressive 4-Tier Adoption (Brownfield & Greenfield)**: Start with zero new docs on legacy code (`Tier A`) or a single 25-line black-box contract for one risky module (`Tier B`), then scale up to full `L1–L4` governance (`Tier D`) only when system complexity warrants it.
- **Mechanical Anti-Fake-Green**: Contracts declare explicit `Reject:` failure candidates and reverse-claim real tests via `@covers(...)`. `ssot-lint` uses Go `go/ast` and `ast-grep` to block unclaimed checks, assertion-free shell tests, unconditional skips, and fake property-based tests lacking native PBT runners (`rapid`, `hypothesis`, `fast-check`, `proptest!`).
- **Stateless Multi-Harness ACP Dispatch (`ssotctl peer`)**: Probes installed agent harnesses in real time (`claude`, `codex`, `opencode`, `antigravity`, `gemini`, `omp`, custom ACP peers), excludes same-model-family self-review based on the live active model, and enforces TOFU trust plus read-only or isolated `git worktree` boundaries.
- **Negative-Entropy Harness Evolution (`retro` Dreaming + Holdout RSI)**: Indexes cross-harness local session logs (`ssotctl retro sessions`) for exploration thrash and tool friction, prioritizes rule subtraction (`PRUNE` / `MERGE` / `PROMOTE` to lint and delete prose / `TUNE`), and requires `Trigger + Holdout` validation to prevent prompt overfitting.

---

## How TDLE Compares to Other Spec-Driven Development (SDD) Frameworks

Spec-Driven Development frameworks such as **GitHub Spec Kit**, **BMAD-METHOD**, and **OpenSpec** each address different parts of the AI coding workflow. **TDLE** focuses on **zero-lock-in production governance, mechanical anti-fake-green verification, cross-model peer review, and long-term rule hygiene** across both brownfield and greenfield codebases.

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

---

## Lifecycle & Progressive Adoption

```mermaid
flowchart LR
    Intent["Ambiguous Intent"] --> Clarity["clarity<br/>(Domain Naming & Premises)"]
    Clarity --> TierSelect{"Adoption Tier"}

    TierSelect -->|"Tier A: Zero Docs"| Playbooks["engineering-playbooks<br/>bug-fix / perf / unslop"]
    TierSelect -->|"Tier B: Contract-First"| L4["to-contract (L4)<br/>Seams + FT/PBT + Reject"]
    TierSelect -->|"Tier C / D: Full SSOT"| L12["to-outcome & to-story<br/>(L1 Mission / L2 US-AC-EX)"]

    L12 --> L3["to-architecture (L3)<br/>Deep Modules & Seams"]
    L3 --> L4
    L4 --> Plan["to-plan<br/>(Optional Multi-Unit DAG)"]
    L4 --> Impl["implement<br/>(Red-First + 3-Layer Proof)"]
    Plan --> Impl
    Playbooks --> Review["code-review & unslop<br/>(Independent Review + L1-L5 Safety Ladder)"]
    Impl --> Review
    Review --> Ship["ship-workflow & ux-acceptance<br/>(PR/MR + Persona Browser Audit)"]
    Ship --> Retro["retro (Harness RSI)<br/>Dreaming Prune + Holdout Check"]
```

| Tier | Best For | Minimum Repo Artifacts | Active Skills & Guardrails |
| :--- | :--- | :--- | :--- |
| **Tier A · Zero-Doc Engineering** | Day-1 brownfield work, bug fixes, small scripts | **0 new docs** | `clarity` · `engineering-playbooks` · `engineering-principles` · `unslop` · `code-review` · `ship-workflow` · `retro` |
| **Tier B · Contract-First Slice** | Simple services/CLIs, or strangling one high-risk legacy module | **1 contract** (`docs/contracts/<slug>-contract.md`) + `@covers(...)` in tests | `to-contract` (no `L1–L3` prerequisite) → `implement` → native CI (optional `ssot-lint contract` / `readiness`) |
| **Tier C · Story + Merged Contract** | Medium monoliths with complex business rules and obvious module boundaries | `docs/user-story/` + `docs/contracts/` | `to-story` → `to-contract` (`L3/L4` merged) → `implement` |
| **Tier D · Full 4-Layer SSOT** | Multi-runtime systems, concurrent state machines, long-lived teams | `MISSION.md` + `user-story/` + `architecture/` + `contracts/` | Full `to-outcome` → `to-story` → `to-architecture` → `to-contract` (optional Quint/Lean) → `to-plan` → `implement` → `ux-acceptance` → `retro` |

`ssot-lint contract` auto-detects your repository's tier from disk layout—no mode flag or config file required.

---

## 3-Minute Tour: Contract-First & Anti-Fake-Green (`Tier B`)

In any new or existing repository, create a single black-box contract for the slice you are building or refactoring—no upfront architecture manuals required:

**1. Define invariants, public seams, and `Reject:` targets (`docs/contracts/order-core-contract.md`):**

````markdown
# Order Core L4 Contract

## 1. Contract Boundary
- **Contract slug**: `order-core`
- **Non-goals**: Transport protocol parsing.
- **Implementation freedom**: Internal storage structure and ID generation.

### Invariants & Non-Negotiables
- `INV-01`: Persisted order amounts must be strictly positive; non-positive inputs must never mutate state.

## 2. Design Diagrams
### Class Diagram
```mermaid
classDiagram
    class OrderService {
        <<seam>>
        +create(amount int) Order
    }
```

## 3. Verification Ledger
### FT
| ID | Seam & Upstream Anchors | Rules & Rejects |
|---|---|---|
| `FT-01` | `OrderService` | Positive amount creates an order and reads back the exact amount. Reject: returns zero amount or drops write |
| `FT-02` | `OrderService` | Zero or negative amount raises an error without mutating state. Reject: silently accepts non-positive amount |

### PBT
| ID | Invariant Anchor | ForAll | Hold |
|---|---|---|---|
| `PBT-01` | `INV-01` | Any integer `amount <= 0` | `OrderService.create(amount)` rejects and ledger length stays unchanged |
````

> Both English (`1. Contract Boundary` / `2. Design Diagrams` / `3. Verification Ledger`) and Chinese (`1. 契约边界` / `2. 设计图` / `3. 验证账本`) canonical contract headings are natively supported by `ssot-lint`.

**2. Claim ledger entries directly from real tests (`tests/test_orders.py`):**

```python
from hypothesis import given, strategies as st
from src.orders import OrderService

# @covers(order-core/FT-01)
def test_create_order_persists_positive_amount():
    svc = OrderService()
    order = svc.create(100)
    assert order["amount"] == 100
    assert len(svc.orders) == 1

# @covers(order-core/PBT-01)
@given(amount=st.integers(max_value=0))
def test_non_positive_amounts_never_persist(amount: int):
    svc = OrderService()
    try:
        svc.create(amount)
        raised = False
    except ValueError:
        raised = True
    assert raised is True
    assert len(svc.orders) == 0
```

**3. Verify closure mechanically (blocks hollow tests & missing claims):**

```bash
ssot-lint readiness --verify-implementation docs/contracts/order-core-contract.md
```

If an agent leaves `FT-02` unclaimed, points `@covers(...)` at a non-existent ID, writes `def test_ft02(): pass` with no failing assertion, or claims `PBT-01` without a real property generator (`@given` / `rapid` / `fc.assert` / `proptest!`), `ssot-lint` exits `1` with an exact rule code.

![ssot-lint catching fake-green tests and passing after real assertions](assets/tdle-anti-fake-green-demo.gif)

---

## Installation (Zero Compile, Prebuilt Public Binaries)

Prebuilt static binaries for **macOS, Linux, and Windows (`amd64` & `arm64`)** are published on [GitHub Releases](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest) and verified against `SHA256SUMS`. **Users never need Go installed.**

### Option 1: One-Line Binary Installer (Zero Go / Zero Node)

**macOS & Linux (`arm64` / `amd64`):**

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

# Install skills into your current project (--scope project) or home directory (--scope user)
cd /path/to/your-project
ssotctl init
```

**Windows PowerShell (`amd64` / `arm64`):**

```powershell
irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex

cd C:\path\to\your-project
ssotctl init
```

- `--scope project`: Writes the 16 embedded TDLE skills to `<repo>/.agents/skills/` (read directly by Codex, OpenCode, OMP) and links `.claude/skills/<skill>` (copies on Windows) for team-wide Git sharing. Tracks SHA-256 digests in `.agents/skills/.tdle-manifest.json` so upgrades never silently overwrite local edits.
- `--scope user`: Installs the same layout under `~` across all local repositories.
- Restricted network environments can pass `--proxy <host:port>` to `install.sh` or set `TDLE_PROXY` / `SSOTCTL_PROXY` / `HTTPS_PROXY`.

### Option 2: `skills.sh` or `npx` One-Liner (Node.js 18+)

Install all 16 lifecycle skills into Claude Code, Codex, Cursor, OpenCode, or Antigravity via the [skills.sh directory](https://www.skills.sh/hugoskylight/truth-driven-lifecycle-engineering):

```bash
npx skills add HugoSkylight/truth-driven-lifecycle-engineering
```

Or download the matching prebuilt `ssotctl` binary from GitHub Releases, verify `SHA256SUMS`, and initialize TDLE directly:

```bash
cd /path/to/your-project
npx -y -p "git+https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git" ssotctl init
```

### Option 3: Coding Host Plugin Marketplaces

#### Claude Code

```bash
claude plugin marketplace add "https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git#main"
claude plugin install tdle@tdle-marketplace
```

#### OpenAI Codex

```bash
codex plugin marketplace add https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git --ref main
codex plugin add tdle@tdle-marketplace
```

#### OpenCode

See [.opencode/INSTALL.md](./.opencode/INSTALL.md).

> **How the plugin launcher works (`bin/ssotctl.mjs`)**: In repositories containing `docs/contracts/`, `docs/user-story/`, `docs/architecture/`, `docs/MISSION.md`, or `.ssot-lint.json`, the `SessionStart` hook injects a minimal routing card (completely silent in non-SSOT repos) and prefetches the platform `ssotctl` binary into `~/.cache/ssotctl/<version>/` with `crypto.timingSafeEqual` SHA-256 verification. Override with `SSOTCTL_BIN=/path/to/ssotctl` for offline use or `SSOTCTL_NO_PREFETCH=1` to disable background prefetch.

---

## Day-1 Prompts in Your Agent

Once installed, TDLE routes automatically through `truth-mode` or explicit skill invocation:

- **Clarify a vague idea before writing specs or code (`clarity`)**:
  > *"Use `clarity`: we want agents to retry failed webhook deliveries without duplicate side effects, challenge our premises and help define acceptance criteria."*
- **Harden a legacy module without boiling the ocean (`Tier B` Strangler Truth)**:
  > *"Survey `internal/billing/settlement` read-only with `unslop`, then draft a standalone Contract-First L4 contract (`to-contract`) for its idempotency invariants before we touch the code."*
- **Implement a contract with Red-first & 3-layer proof (`implement`)**:
  > *"Implement `docs/contracts/order-core-contract.md` with `implement`: land `@covers` red tests first, make them pass, run local code unslop, and report Static / Behavior / Live proof."*
- **Run cross-family independent review or prune rule bloat (`code-review` / `retro`)**:
  > *"Run `code-review` against `origin/main` using an independent model family via `ssotctl peer probe`."*
  > *"Run `retro` in Dreaming mode over the last 7 days of sessions (`ssotctl retro sessions`) and propose `PRUNE` / `PROMOTE` candidates with Holdout checks."*

---

## Skill Matrix (16 Closed-Set Skills)

| Phase | Skill | Responsibility |
| :--- | :--- | :--- |
| **Routing & Mode** | [`truth-mode`](skills/truth-mode/SKILL.md) | Single entry router: SSOT layer ownership check, 2×2 progressive adoption ([`adoption.md`](skills/truth-mode/references/adoption.md)), 8 multi-model workflow cards (`council`, `interrogate`, `arena`, `swarm`, etc.), [`worker.md`](skills/truth-mode/worker.md) brief protocol, and ACP peer dispatch ([`dispatch.md`](skills/truth-mode/references/dispatch.md)) |
| **Pre-Spec Clarity** | [`clarity`](skills/clarity/SKILL.md) | Sharpens ambiguous requests with domain terminology, premise falsification, decision-tree branching, and external acceptance criteria (`candidate` output only) |
| **Design & Plan** | [`to-outcome`](skills/to-outcome/SKILL.md) | `L1` Mission and `L2` Outcome / User Journey (`UJ-NN.DXX` decision flowcharts) |
| | [`to-story`](skills/to-story/SKILL.md) | `L2` SPIDR `Path` / `Rule` User Stories with binary EARS `AC-XX` and `EX-XX` examples |
| | [`to-architecture`](skills/to-architecture/SKILL.md) | `L3` deep-module ownership (`ownership.md`), 4-column `## Seams` closure, `system-overview.md`, and optional DDD `docs/domain/` |
| | [`to-contract`](skills/to-contract/SKILL.md) | `L4` black-box Coding Design Contracts (UML/state/sequence + `FT/PBT` ledgers + optional Quint/Lean models); supports standalone Contract-First mode |
| | [`to-plan`](skills/to-plan/SKILL.md) | Delivery Plan DAG and write-disjoint atomic Unit decomposition |
| | [`to-design`](skills/to-design/SKILL.md) | `L2` UX accepted prototypes (`docs/design/UX-NN`, renderable static HTML + visual design assets) and UX-context-driven UI design contract (`DESIGN.md` + CSS `:root`); bidirectional `UI/UX == US/UJ` cross-validation, static style checks, and live browser geometry verification |
| **Execute, Review & Evolve** | [`implement`](skills/implement/SKILL.md) | Red-first Unit execution, readiness preflight, risk-triggered mutation testing, and Static / Behavior / Live proof |
| | [`engineering-principles`](skills/engineering-principles/SKILL.md) | 31 single-hop engineering judgment principles (read 0–2 on real trade-offs; never bulk-loaded) |
| | [`engineering-playbooks`](skills/engineering-playbooks/SKILL.md) | 13 tactical execution playbooks (`bug-fix`, `perf-issue`, `hillclimb`, `runtime-forensics`, `prototype`, `babysit`, `chain-audit`, `eval`, etc.) |
| | [`unslop`](skills/unslop/SKILL.md) | Single-hop anti-slop router across `writing` (clear prose), `code` (diff simplification & read-only debt survey), and `design` (anti-boilerplate UI/architecture) |
| | [`code-review`](skills/code-review/SKILL.md) | Independent high-reasoning spec & safety review (with bounded incremental re-review on confirmed fixes) and the `L1–L5` safety confidence ladder (`nit` items are dismissed, preventing scope creep) |
| | [`ship-workflow`](skills/ship-workflow/SKILL.md) | Dual-axis Code Forge (GitHub / GitLab) × Work Tracker (Issues / Linear / Jira / Notion) delivery topology, hard confirmation gates, and post-write read-back |
| | [`ux-acceptance`](skills/ux-acceptance/SKILL.md) | Post-deploy walkthrough by 5–10 isolated Personas in real browsers with mechanical record audit and self-contained HTML visual reports |
| | [`retro`](skills/retro/SKILL.md) | Cross-harness session retrospective and periodic Dreaming rule pruning (`PRUNE / MERGE / PROMOTE / TUNE`) gated by `Trigger + Holdout` verification |

---

## CLI Reference

### Local Agent Runtime: `ssotctl`

```text
ssotctl init [--scope project|user] [--force] [--bin-dir <dir>] [--no-bin]
ssotctl peer discover | probe | register | trust | run
ssotctl retro sessions [--days 7] [--all-repos] [--harness claude,codex,omp,antigravity] [--extra-dir label=dir]
ssotctl setup check
ssotctl setup configure-models --document <file>
ssotctl version
```

All commands accept `--repo <dir>` and `--json`.

### Standalone Neutral Contract Linter: `ssot-lint` (Optional Tier 3)

Consumer CI pipelines do **not** need TDLE or `ssotctl` (see [Zero-Coupling CI Guardrails](skills/implement/references/ci-guardrails.md)). Repositories adopting multi-contract `Tier 3` verification can install the standalone `ssot-lint` binary directly in CI:

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --only-lint
```

> Go test scanning uses built-in `go/ast` with zero external dependencies. Scanning TypeScript, JavaScript, Python, or Rust symbols and hollow tests requires [`@ast-grep/cli`](https://ast-grep.github.io/) on `PATH` (`npm i -g @ast-grep/cli`).

```text
ssot-lint contract [paths... | --all | --against <base>]
ssot-lint readiness [--check <ID> ...] [--verify-implementation] <contract paths...>
ssot-lint ownership [--against <base>] [--production-ownership]
ssot-lint ac-titles [--against <base>] [--fix]
ssot-lint scan weak-tests
ssot-lint version
```

<details>
<summary><strong>Optional <code>.ssot-lint.json</code> Configuration (Zero-Config Defaults)</strong></summary>

`ssot-lint` runs with zero configuration out of the box. Add `.ssot-lint.json` at your repository root only when overriding non-standard source roots or tracking legacy allowlists (legacy `docs/.ssot.json` remains read-compatible; see [`project.md`](skills/truth-mode/references/project.md) and [`VERIFICATION-SPEC.md`](tools/ssot-lint/spec/VERIFICATION-SPEC.md)):

```json
{
  "product_roots": ["apps/", "services/", "pkg/", "api/", "src/", "cmd/", "internal/"],
  "non_production_roots": [],
  "unowned_exempt_roots": {},
  "unowned_pending": {},
  "source_roots": ["apps", "services", "pkg", "src", "cmd", "internal", "lib", "api", "tools", "gen"],
  "parsed_anchor_markers": [],
  "scan_roots": ["apps", "services", "pkg", "src", "cmd", "internal", "lib", "api", "tools", "deploy", "tests", "e2e"],
  "shared_prefixes": ["pkg/**", "gen/**", "tools/**", "deploy/**", "tests/**", "e2e/**"],
  "e2e_proto_service_map": {},
  "e2e_runtime_peer_patterns": {},
  "e2e_harness_runtimes": []
}
```

</details>

---

## Frequently Asked Questions

### What is Truth-Driven Lifecycle Engineering (TDLE)?
Truth-Driven Lifecycle Engineering (TDLE) is an open-source Spec-Driven Development (SDD) and software engineering governance framework for AI coding agents such as Claude Code, OpenAI Codex, and OpenCode. It combines progressive 4-tier SSOT contracts, a pure-Go local multi-harness runtime (`ssotctl`), and an optional standalone AST verifier (`ssot-lint`) to prevent context loss, spec drift, hollow "fake green" tests, and `AGENTS.md` rule bloat.

### Does TDLE lock in my repository or CI pipeline?
No. TDLE enforces **Zero Reverse Dependency**: consumer repositories do not need TDLE installed in CI, do not hardcode TDLE in `AGENTS.md`, and do not require proprietary config files. Teams adopting multi-contract verification can optionally run the standalone, agent-agnostic `ssot-lint` binary in CI, or rely purely on native language linters and test suites.

### Can I use TDLE on an existing brownfield codebase?
Yes. TDLE is designed for progressive adoption across 4 tiers. You can start at **Tier A** with zero new documentation (using `clarity`, `engineering-playbooks`, `unslop`, and `code-review` immediately), or **Tier B** by adding a single black-box L4 contract (`docs/contracts/<slug>-contract.md`) for one high-risk legacy module without documenting the rest of the repository.

### How does TDLE stop AI agents from writing hollow ("fake green") tests?
TDLE contracts declare explicit `Reject:` failure scenarios and require real tests to claim them via `@covers(<contract>/<ID>)`. The standalone `ssot-lint` tool statically inspects Go (`go/ast`) and TypeScript/JavaScript/Python/Rust (`ast-grep`) test files to fail CI on unclaimed checks, assertion-free tests, unconditional skips, or fake property-based tests missing native PBT runners (`rapid`, `hypothesis`, `fast-check`, `proptest!`).

---

## Repository Structure

```text
truth-driven-lifecycle-engineering/
├── .claude-plugin/       # Claude Code plugin & marketplace manifests
├── .codex-plugin/        # OpenAI Codex plugin manifest
├── .agents/plugins/      # Codex marketplace manifest
├── .opencode/            # OpenCode plugin entry & install guide
├── .github/workflows/    # CI & automated 6-platform public GitHub Release workflow
├── hooks/                # SessionStart hook (SSOT repo detection & ssotctl prefetch)
├── bin/                  # Node launcher (public-first CDN download, proxy support, SHA-256 check)
├── scripts/              # Zero-compile public binary installers (install.sh / install.ps1)
├── cli/                  # Pure-Go ssotctl local multi-harness runtime
├── tools/ssot-lint/      # Standalone neutral contract linter, spec & Golden conformance fixtures
├── skills/               # 16 closed-set lifecycle engineering skills
├── test/                 # Mechanical skill-graph, zero-leak & installer contract tests
└── LICENSE / NOTICE.md   # MIT License & upstream attribution
```

---

## Contributor Development

Toolchains below are required **only when modifying TDLE itself**:

```bash
test -z "$(gofmt -l .)"
go vet ./... && go test -count=1 ./...
(cd tools/ssot-lint && go vet ./... && go test -count=1 ./...)

./cli/build.sh --version 1.0.4
./tools/ssot-lint/build.sh --version 1.0.4

npm install && npm test
```

---

## License & Attribution

Released under the **[MIT License](LICENSE)**, Copyright (c) 2026 Hugo Light (`HugoSkylight`).

Provenance and attribution for upstream MIT-licensed inspirations (`pstack`, `cursor-team-kit`, `pstack-claude`, and `mattpocock/skills`) are documented in **[NOTICE.md](NOTICE.md)**.
