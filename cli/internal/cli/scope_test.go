package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupScopeGitFixture(t *testing.T) (string, string) {
	t.Helper()
	root := setupGraphFixture(t)
	runGit := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q", "-b", "master")
	runGit("add", ".")
	runGit("commit", "-qm", "base")
	base := runGit("rev-parse", "HEAD")
	return root, base
}

func TestScopeCLIExitCodesAndFlagsAndReset(t *testing.T) {
	root, base := setupScopeGitFixture(t)

	var out, errBuf bytes.Buffer
	code := Execute([]string{"scope", "--root", root}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("missing --against expected exit 2, got %d", code)
	}
	if !strings.HasPrefix(errBuf.String(), "ssot-review-scope: ") {
		t.Fatalf("unexpected stderr on missing --against: %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"scope", "--root", root, "--against", base, "--anchor", "US-0001/AC-01", "--path", "docs/architecture/modules/sample-module.md"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("complete scope expected exit 0, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid scope JSON: %v", err)
	}
	if rep["scope_status"] != "complete" {
		t.Fatalf("scope_status=%v", rep["scope_status"])
	}
	manual, _ := rep["manual"].([]any)
	if len(manual) != 2 {
		t.Fatalf("expected 2 manual seeds, got %v", manual)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"scope", "--repo", root, "--against", base, "--json"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("clean scope with --json expected exit 0, got %d stderr=%q", code, errBuf.String())
	}
	var cleanRep map[string]any
	if err := json.Unmarshal(out.Bytes(), &cleanRep); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := cleanRep["schema"]; wrapped {
		t.Fatalf("--json must not double-wrap scope payload")
	}
	if cleanManual, _ := cleanRep["manual"].([]any); len(cleanManual) != 0 {
		t.Fatalf("stale --anchor/--path leaked across Execute calls: %v", cleanManual)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"scope", "--root", root, "--against", "no-such-ref"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("bad ref expected exit 2, got %d", code)
	}
	if !strings.HasPrefix(errBuf.String(), "ssot-review-scope: ") {
		t.Fatalf("unexpected bad-ref stderr: %q", errBuf.String())
	}

	orphanDoc := filepath.Join(root, "docs/user-story/US-0002-orphan.md")
	if err := os.WriteFile(orphanDoc, []byte("# US-0002 孤立\n\n参见 US-9999/AC-99。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"scope", "--root", root, "--against", base}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("incomplete scope expected exit 1, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var incRep map[string]any
	if err := json.Unmarshal(out.Bytes(), &incRep); err != nil {
		t.Fatal(err)
	}
	if incRep["scope_status"] != "incomplete" {
		t.Fatalf("expected scope_status=incomplete, got %v", incRep["scope_status"])
	}
}

func TestScopeJSONErrorsEmitReport(t *testing.T) {
	root, _ := setupScopeGitFixture(t)
	for name, args := range map[string][]string{
		"missing-against": {"scope", "--root", root, "--json"},
		"bad-ref":         {"scope", "--root", root, "--against", "no-such-ref", "--json"},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := Execute(args, &out, &errBuf); code != ExitError {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
			if errBuf.Len() != 0 {
				t.Fatalf("stderr=%q", errBuf.String())
			}
			requireErrorReport(t, out.Bytes(), "scope")
		})
	}
}
