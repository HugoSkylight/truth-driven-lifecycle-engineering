package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCLIPeerWorkflowEndToEnd(t *testing.T) {
	cfgDir := t.TempDir()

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

	// 1. register + trust grant + trust list + discover + probe.
	code, res := run("register", "custom-cli", "--transport", "cli", "--cmd", "sh", "--model-family", "demo")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("register failed: code=%d res=%v", code, res)
	}
	code, res = run("trust", "grant", "custom-cli", "--mode", "read-only", "--scope", "global")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("trust grant failed: code=%d res=%v", code, res)
	}
	code, res = run("trust", "list")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("trust list failed: code=%d res=%v", code, res)
	}
	code, res = run("discover", "--self", "none")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("discover failed: code=%d res=%v", code, res)
	}
	code, res = run("probe", "--self", "none", "--timeout", "5")
	if code != ExitOK || res["ok"] != true {
		t.Fatalf("probe failed: code=%d res=%v", code, res)
	}
	peers, _ := res["peers"].([]any)
	foundCustom := false
	for _, raw := range peers {
		m, _ := raw.(map[string]any)
		if m["id"] == "custom-cli" && m["ok"] == true && m["trust"] == "read-only" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("expected custom-cli to appear ready in probe output: %v", res["peers"])
	}
}
