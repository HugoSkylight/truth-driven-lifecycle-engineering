package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIPeerWorkflowEndToEnd(t *testing.T) {
	cfgDir := t.TempDir()
	priorsPath := filepath.Join(t.TempDir(), "priors.json")
	if err := os.WriteFile(priorsPath, []byte(`{
		"schema": "tdle-priors/v1",
		"fetched_at": "2026-12-15T00:00:00Z",
		"ttl_days": 14,
		"entries": [
			{"harness": "custom-acp", "model_family": "demo", "dimension": "independent-review", "score": 0.88, "source_url": "https://www.swebench.com/"}
		]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (int, map[string]any) {
		t.Helper()
		var out, errBuf bytes.Buffer
		full := append([]string{"peer", "--config-dir", cfgDir, "--json"}, args...)
		code := Execute(full, &out, &errBuf)
		var parsed map[string]any
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("args=%v invalid JSON (code=%d stderr=%q): %q", args, code, errBuf.String(), out.String())
		}
		return code, parsed
	}

	// 1. priors set -> valid succeeds, invalid rejected with ExitViolations.
	code, res := run("priors", "set", "--from", priorsPath)
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("priors set failed: code=%d res=%v", code, res)
	}

	badPriors := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(badPriors, []byte(`{"fetched_at":"2026-12-15T00:00:00Z","entries":[{"harness":"x","model_family":"y","dimension":"z","score":0.5,"source_url":"http://insecure.example.com"}]}`), 0o644)
	code, _ = run("priors", "set", "--from", badPriors)
	if code != ExitViolations {
		t.Fatalf("expected ExitViolations on bad priors, got %d", code)
	}

	// 2. register + trust grant + discover + rank + feedback + stats.
	code, res = run("register", "custom-acp", "--transport", "acp", "--cmd", "sh", "--model-family", "demo")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("register failed: code=%d res=%v", code, res)
	}
	code, res = run("trust", "grant", "custom-acp", "--mode", "read-only", "--scope", "global")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("trust grant failed: code=%d res=%v", code, res)
	}
	code, res = run("discover", "--self", "none")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("discover failed: code=%d res=%v", code, res)
	}
	code, res = run("rank", "--dimension", "independent-review", "--mode", "read-only", "--self", "none")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("rank failed: code=%d res=%v", code, res)
	}
	code, res = run("feedback", "--peer", "custom-acp", "--dimension", "independent-review", "--passed-first-try=true", "--friction", "0")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("feedback failed: code=%d res=%v", code, res)
	}
	code, res = run("stats", "--dimension", "independent-review", "--days", "14", "--repo-only")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("stats failed: code=%d res=%v", code, res)
	}
	stats, _ := res["stats"].([]any)
	if len(stats) != 1 {
		t.Fatalf("expected 1 stat row, got %v", res["stats"])
	}
	row, _ := stats[0].(map[string]any)
	if row["feedback_runs"] != float64(1) || row["failed_runs"] != float64(0) || row["high_friction_runs"] != float64(0) {
		t.Fatalf("unexpected RSI stat fields: %v", row)
	}
	code, _ = run("stats", "--days", "-1")
	if code != ExitError {
		t.Fatalf("expected ExitError for negative --days, got %d", code)
	}
}
