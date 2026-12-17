package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIRetroSessionsJSONAndFilters(t *testing.T) {
	repoDir := t.TempDir()
	extraDir := t.TempDir()
	sessFile := filepath.Join(extraDir, "custom-1.jsonl")
	content := fmt.Sprintf(`{"type":"session","id":"c1","cwd":%q}
{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"bash"}]}}
{"type":"message","message":{"role":"toolResult","isError":true}}
`, repoDir)
	if err := os.WriteFile(sessFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Execute([]string{
		"--repo", repoDir, "--json",
		"retro", "sessions",
		"--harness", "demo-harness",
		"--extra-dir", "demo-harness=" + extraDir,
		"--days", "7",
	}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d stderr=%q out=%q", code, errBuf.String(), out.String())
	}

	var parsed map[string]any
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if parsed["ok"] != true || parsed["command"] != "retro sessions" {
		t.Fatalf("unexpected report envelope: %v", parsed)
	}
	sessions, _ := parsed["sessions"].([]any)
	if len(sessions) != 1 {
		t.Fatalf("expected 1 matched session, got %v", parsed["sessions"])
	}
	row, _ := sessions[0].(map[string]any)
	if row["harness"] != "demo-harness" || row["tool_errors"] != float64(1) {
		t.Fatalf("unexpected session row: %v", row)
	}

	// Reject malformed --extra-dir.
	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"retro", "sessions", "--extra-dir", "badformat"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("expected ExitError on bad --extra-dir, got %d", code)
	}
}
