# ssot-lint is frozen (TDLE 2.0)

`tools/ssot-lint/` is the **deterministic structural baseline**.

## Allowed

- Bug fixes that restore existing golden / conformance behavior
- Minimal config parsing for `.ssot-lint.json` field `high_risk_paths` (glob/prefix list) and matching helpers
- Docs clarifying frozen status

## Not allowed

- New Go lint rules, new diagnostics, or new structural heuristics
- Expanding ssot-lint into semantic / LLM-backed analysis (that belongs in loosely coupled `alint`)
- Building a persistent local workflow state machine inside ssot-lint

Semantic L1–L4 verification moves to declarative `alint` rules + CLI exit codes. Orchestration and approval state live in the external task layer, not here.
