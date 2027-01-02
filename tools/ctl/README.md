# `ctl` — TDLE 2.0 Blood binary

Ultra-thin unified CLI built with [Blood](https://github.com/anomalyco/blood) `0.0.30`.

Commands: `gate` · `peer` · `retro` · `setup` · `version`

## Build

```bash
export PATH="$HOME/.blood/bin:$PATH"
cd tools/ctl
blood check
blood test    # must report skipped=0
blood build -o ../../bin/ctl
```

## `ctl gate` (stateless)

Aggregates four checks and exits non-zero on any `Fail`:

| Check | Pass | Skipped / Unavailable |
| :--- | :--- | :--- |
| `ssot-lint` | exit 0 | binary missing → Unavailable |
| `alint --dirty` | exit 0 when configured | no config → Skipped; CLI missing → Unavailable |
| project tests | `go test` / `npm test` exit 0, no `NOT_RUN`, no `skipped!=0` | no test surface → Unavailable |
| blind review evidence | `.tdle/review-evidence.json` has 0 blockers and fingerprint matches | missing file → Unavailable |

Fingerprint: `git:` + `HEAD` SHA, or `dirsha256:` + deterministic workspace SHA-256 when `.git` is absent.

## Blood notes (honest)

Verified on Linux VM with Blood **0.0.30**:

- `std.sys.Process.run` / `std.sys.MemFs` / `needs`+`caps` work and are used
- stdlib has **Blake3**, not SHA-256 → content fingerprint shells out to `python3` `hashlib.sha256`
- `std.os.args()[0]` is the first **user** argument (program name already stripped)
- `ctl peer` delegates to legacy `ssotctl peer run` so Go sandbox hardening stays single-sourced during transition

Do not claim features that fail `blood check` / `blood test` on this toolchain.
