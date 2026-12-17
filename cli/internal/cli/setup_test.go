package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

var setupStrippedEnvKeys = []string{
	"SSOT_RUNTIME",
	"PLUGIN_ROOT",
	"CODEX_THREAD_ID",
	"CODEX_SANDBOX",
	"CODEX_CI",
	"CODEX_HOME",
	"CLAUDE_PROJECT_DIR",
	"CLAUDECODE",
	"CLAUDE_CODE_ENTRYPOINT",
	"CLAUDE_PLUGIN_ROOT",
	"CLAUDE_CONFIG_DIR",
	"OPENCODE",
	"OPENCODE_CLIENT",
	"OMP_AGENT_DIR",
	"OMP_SESSION_ID",
}

func setupCLIFixture(t *testing.T) (baseDir, repoDir string) {
	t.Helper()
	rawBase := t.TempDir()
	base, err := filepath.EvalSymlinks(rawBase)
	if err != nil {
		base = rawBase
	}
	home := filepath.Join(base, "home")
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, k := range setupStrippedEnvKeys {
		t.Setenv(k, "")
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "xdg"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)

	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.invalid"},
		{"commit", "-q", "--allow-empty", "-m", "fixture"},
	} {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return base, repo
}

func runSetupCLI(t *testing.T, wantCode int, args ...string) map[string]any {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Execute(args, &out, &errBuf)
	if code != wantCode {
		t.Fatalf("args=%v exit=%d want=%d stdout=%q stderr=%q", args, code, wantCode, out.String(), errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("args=%v expected empty stderr, got %q", args, errBuf.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("args=%v invalid JSON %q: %v", args, out.String(), err)
	}
	return payload
}

func TestSetupFlagsBeforeAfterSubcommandAndRepoAliasAndJSON(t *testing.T) {
	base, repo := setupCLIFixture(t)

	before := runSetupCLI(t, ExitOK, "setup", "--root", repo, "--runtime", "omp", "check")
	after := runSetupCLI(t, ExitOK, "setup", "check", "--root", repo, "--runtime", "omp")
	mixed := runSetupCLI(t, ExitOK, "setup", "--root", repo, "check", "--runtime", "omp")
	viaRepo := runSetupCLI(t, ExitOK, "setup", "check", "--repo", repo, "--runtime", "omp")
	withJSON := runSetupCLI(t, ExitOK, "setup", "check", "--root", repo, "--runtime", "omp", "--json")
	globalJSON := runSetupCLI(t, ExitOK, "--json", "--repo", repo, "setup", "--runtime", "omp", "check")

	if before["runtime"] != "omp" {
		t.Fatalf("runtime=%v, want omp", before["runtime"])
	}
	if _, wrapped := withJSON["schema"]; wrapped {
		t.Fatalf("--json must not double-wrap setup payload: %v", withJSON)
	}
	for name, got := range map[string]map[string]any{
		"after":      after,
		"mixed":      mixed,
		"viaRepo":    viaRepo,
		"withJSON":   withJSON,
		"globalJSON": globalJSON,
	} {
		if !reflect.DeepEqual(got, before) {
			t.Fatalf("%s differed from before:\ngot=%v\nwant=%v", name, got, before)
		}
	}

	docPath := filepath.Join(base, "input.md")
	doc := "# ssot model configuration\n\ndesign: vendor/designer @high\n"
	if err := os.WriteFile(docPath, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgAfter := runSetupCLI(t, ExitOK, "setup", "configure-models", "--document", docPath, "--root", repo, "--runtime", "omp")
	if cfgAfter["runtime"] != "omp" || cfgAfter["changed"] != true {
		t.Fatalf("cfgAfter=%v", cfgAfter)
	}
	cfgBefore := runSetupCLI(t, ExitOK, "setup", "--runtime", "omp", "--root", repo, "configure-models", "--document", docPath, "--json")
	if cfgBefore["runtime"] != "omp" || cfgBefore["changed"] != false {
		t.Fatalf("cfgBefore=%v", cfgBefore)
	}
	if _, wrapped := cfgBefore["schema"]; wrapped {
		t.Fatalf("configure-models --json must not double-wrap: %v", cfgBefore)
	}
}

func TestSetupErrorExitsTwoWithValidFalsePayload(t *testing.T) {
	base, repo := setupCLIFixture(t)

	missing := runSetupCLI(t, ExitError, "setup", "check", "--root", filepath.Join(base, "missing"))
	if missing["valid"] != false {
		t.Fatalf("expected valid=false: %v", missing)
	}
	if _, wrapped := missing["schema"]; wrapped {
		t.Fatalf("unexpected wrapper: %v", missing)
	}

	missingJSON := runSetupCLI(t, ExitError, "setup", "check", "--root", filepath.Join(base, "missing"), "--json")
	if !reflect.DeepEqual(missingJSON, missing) {
		t.Fatalf("--json error differed: %v vs %v", missingJSON, missing)
	}

	badRuntime := runSetupCLI(t, ExitError, "setup", "check", "--root", repo, "--runtime", "bogus")
	if badRuntime["valid"] != false {
		t.Fatalf("expected valid=false for bogus runtime: %v", badRuntime)
	}

	docPath := filepath.Join(base, "bad.md")
	if err := os.WriteFile(docPath, []byte("# ssot model configuration\n\ndesign: inherit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badDoc := runSetupCLI(t, ExitError, "setup", "configure-models", "--document", docPath, "--root", repo)
	if badDoc["valid"] != false {
		t.Fatalf("expected valid=false for bad doc: %v", badDoc)
	}
}
