package setup_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/setup"
)

func buildDoc(body, excludes, defaultEffort, sessionHook, ompTable string) string {
	lines := []string{
		"# ssot model configuration",
		"",
		"Per-role model overrides for TDLE (ssot-mode).",
		"",
	}
	if body != "" {
		lines = append(lines, strings.TrimRight(body, "\n"), "")
	}
	if defaultEffort != "" {
		lines = append(lines, "default effort: "+defaultEffort)
	}
	if excludes != "" {
		lines = append(lines, "review excludes: "+excludes)
	}
	if sessionHook != "" {
		lines = append(lines, "session hook: "+sessionHook)
	}
	if ompTable != "" {
		lines = append(lines, "", "## OMP agent bindings", "", strings.TrimRight(ompTable, "\n"))
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

func makeEnv(base map[string]string, overrides ...map[string]string) func(string) string {
	merged := make(map[string]string, len(base))
	for k, v := range base {
		merged[k] = v
	}
	for _, ov := range overrides {
		for k, v := range ov {
			merged[k] = v
		}
	}
	return func(key string) string {
		return merged[key]
	}
}

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newFixture(t *testing.T) (baseDir, homeDir, repoDir string, baseEnv map[string]string) {
	t.Helper()
	rawBase := t.TempDir()
	resolved, err := filepath.EvalSymlinks(rawBase)
	if err != nil {
		resolved = rawBase
	}
	baseDir = resolved
	homeDir = filepath.Join(baseDir, "home")
	repoDir = filepath.Join(baseDir, "repo")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repoDir, "init", "-q", "-b", "main")
	runGitCmd(t, repoDir, "config", "user.name", "Test")
	runGitCmd(t, repoDir, "config", "user.email", "test@example.invalid")
	runGitCmd(t, repoDir, "commit", "-q", "--allow-empty", "-m", "fixture")

	baseEnv = map[string]string{
		"HOME":            homeDir,
		"XDG_CONFIG_HOME": filepath.Join(baseDir, "xdg"),
	}
	return baseDir, homeDir, repoDir, baseEnv
}

func writeDocFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func encodeUTF16LEBOM(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	buf := make([]byte, 2+len(u16)*2)
	buf[0] = 0xff
	buf[1] = 0xfe
	for i, u := range u16 {
		binary.LittleEndian.PutUint16(buf[2+2*i:], u)
	}
	return buf
}

func TestRuntimeDetectionAndGlobalPathsAcrossFourHosts(t *testing.T) {
	baseDir, homeDir, repoDir, baseEnv := newFixture(t)
	cases := []struct {
		extra    map[string]string
		wantRT   string
		wantPath string
	}{
		{
			extra:    map[string]string{"ANTIGRAVITY_AGENT": "1", "CLAUDECODE": "1"},
			wantRT:   "antigravity",
			wantPath: filepath.Join(homeDir, ".gemini", "config", "ssot-models.md"),
		},
		{
			extra: map[string]string{
				"PLUGIN_ROOT": filepath.Join(homeDir, ".gemini", "config", "plugins", "agy-fast"),
				"CLAUDECODE":  "1",
			},
			wantRT:   "antigravity",
			wantPath: filepath.Join(homeDir, ".gemini", "config", "ssot-models.md"),
		},
		{
			extra:    map[string]string{"CLAUDECODE": "1"},
			wantRT:   "claude",
			wantPath: filepath.Join(homeDir, ".claude", "ssot-models.md"),
		},
		{
			extra:    map[string]string{"PLUGIN_ROOT": "/plugin", "CLAUDE_PLUGIN_ROOT": "/plugin"},
			wantRT:   "codex",
			wantPath: filepath.Join(homeDir, ".codex", "ssot-models.md"),
		},
		{
			extra:    map[string]string{"OPENCODE": "1"},
			wantRT:   "opencode",
			wantPath: filepath.Join(baseDir, "xdg", "opencode", "ssot-models.md"),
		},
		{
			extra:    map[string]string{"OMP_SESSION_ID": "s1"},
			wantRT:   "omp",
			wantPath: filepath.Join(homeDir, ".omp", "agent", "ssot-models.md"),
		},
		{
			extra:    map[string]string{},
			wantRT:   "claude",
			wantPath: filepath.Join(homeDir, ".claude", "ssot-models.md"),
		},
	}

	for _, tc := range cases {
		res, err := setup.Check(repoDir, "auto", makeEnv(baseEnv, tc.extra))
		if err != nil {
			t.Fatalf("runtime %s check failed: %v", tc.wantRT, err)
		}
		if res.Runtime != tc.wantRT {
			t.Fatalf("got runtime %q, want %q", res.Runtime, tc.wantRT)
		}
		if res.Paths["models"] != tc.wantPath {
			t.Fatalf("runtime %s: got path %q, want %q", tc.wantRT, res.Paths["models"], tc.wantPath)
		}
		if strings.Contains(res.Paths["models"], "workspaces") {
			t.Fatalf("path %q should not contain workspaces", res.Paths["models"])
		}
	}

	if _, err := setup.Check(repoDir, "bogus", makeEnv(baseEnv)); err == nil {
		t.Fatal("expected error for unknown runtime")
	}
	if _, err := setup.Check(repoDir, "auto", makeEnv(baseEnv, map[string]string{"CLAUDE_CONFIG_DIR": "relative/dir"})); err == nil {
		t.Fatal("expected error for relative CLAUDE_CONFIG_DIR")
	}
	if _, err := setup.Check(repoDir, "antigravity", makeEnv(baseEnv, map[string]string{"ANTIGRAVITY_CONFIG_DIR": "relative/dir"})); err == nil {
		t.Fatal("expected error for relative ANTIGRAVITY_CONFIG_DIR")
	}
}

func TestGitDiscoveryStripsCredentialsAndWorksOutsideGit(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	runGitCmd(t, repoDir, "remote", "add", "origin", "https://user:supersecretpass@gitlab.example.invalid/group/project.git")

	checked, err := setup.Check(repoDir, "auto", makeEnv(baseEnv))
	if err != nil {
		t.Fatal(err)
	}
	rawJSON, err := json.Marshal(checked)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawJSON, []byte("supersecretpass")) {
		t.Fatalf("credentials leaked into JSON: %s", rawJSON)
	}
	if checked.Repository == nil {
		t.Fatal("expected non-nil repository")
	}
	if checked.Repository.Root != repoDir || checked.Repository.Forge != "gitlab" {
		t.Fatalf("unexpected repository: %+v", checked.Repository)
	}
	if checked.Repository.DefaultBranch == nil || *checked.Repository.DefaultBranch != "main" {
		t.Fatalf("unexpected default branch: %+v", checked.Repository.DefaultBranch)
	}
	if checked.Models.Present || !checked.Models.Valid || checked.Models.DefaultEffort != "session" || checked.Models.SessionHook != "on" {
		t.Fatalf("unexpected default models: %+v", checked.Models)
	}

	linked := filepath.Join(baseDir, "linked")
	runGitCmd(t, repoDir, "worktree", "add", "-q", "-b", "work", linked)
	other, err := setup.Check(linked, "auto", makeEnv(baseEnv))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(other.Paths, checked.Paths) {
		t.Fatalf("linked worktree paths %v != %v", other.Paths, checked.Paths)
	}
	if other.Repository == nil || other.Repository.Root != linked {
		t.Fatalf("linked repository mismatch: %+v", other.Repository)
	}

	outside := filepath.Join(baseDir, "plain")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	nonGit, err := setup.Check(outside, "auto", makeEnv(baseEnv))
	if err != nil {
		t.Fatal(err)
	}
	if !nonGit.Valid || nonGit.Repository != nil || nonGit.Capabilities.Git {
		t.Fatalf("unexpected non-git check result: %+v", nonGit)
	}
	if nonGit.Paths["models"] != checked.Paths["models"] {
		t.Fatalf("non-git models path mismatch: %q != %q", nonGit.Paths["models"], checked.Paths["models"])
	}

	missingRoot := filepath.Join(baseDir, "does-not-exist")
	if _, err := setup.Check(missingRoot, "auto", makeEnv(baseEnv)); err == nil {
		t.Fatal("expected error for missing root directory")
	}

	ghRepo := filepath.Join(baseDir, "gh-repo")
	if err := os.MkdirAll(ghRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, ghRepo, "init", "-q", "-b", "custom")
	runGitCmd(t, ghRepo, "remote", "add", "origin", "git@github.com:org/repo.git")
	ghRes, err := setup.Check(ghRepo, "auto", makeEnv(baseEnv))
	if err != nil {
		t.Fatal(err)
	}
	if ghRes.Repository == nil || ghRes.Repository.Forge != "github" || ghRes.Repository.DefaultBranch != nil {
		t.Fatalf("unexpected github repo discovery: %+v", ghRes.Repository)
	}
}

func TestConfigureModelsAcceptsKVColonGroupedRolesPanelsAliasesAndOMPTable(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	lines := strings.Join([]string{
		"feature, refactoring: magpie/group/coder",
		"bug-fix: magpie/group/coder-deep",
		"perf-issue: magpie/group/coder-deep",
		"hillclimb: magpie/group/coder-new",
		"how: magpie/group/fast @low",
		"arena: magpie/group/coder-deep, inherit-parent, auto",
		"swarm: magpie/group/coder",
		"knowledge: magpie/group/coder",
		"design: magpie/group/architect",
		"review: magpie/group/review-logic @xhigh, magpie/group/review-arch",
		"arbitration: magpie/group/architect @max",
	}, "\n")
	ompTable := strings.Join([]string{
		"| Model and effort | Agent | Notes |",
		"| --- | --- | --- |",
		"| magpie/group/coder @high | task (omit `agent`) | default coding group |",
		"| magpie/group/coder-deep @high | coder-deep | deep refactor -> `sub/opus` |",
		"| magpie/group/coder-new @high | coder-new | standalone module |",
		"| magpie/group/fast @low | scout | read-only scout |",
		"| magpie/group/architect @high | pstack-architect | architecture |",
		"| magpie/group/architect @max | pstack-architect | arbitration |",
		"| magpie/group/review-logic @xhigh | review-logic | logic review |",
		"| magpie/group/review-arch @high | review-arch | arch review |",
	}, "\n")
	sheet := buildDoc(lines, "mini, flash", "high", "off", ompTable)
	docPath := writeDocFile(t, filepath.Join(baseDir, "input.md"), sheet)

	res, err := setup.ConfigureModels(repoDir, docPath, "omp", makeEnv(baseEnv))
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed == nil || !*res.Changed {
		t.Fatalf("expected changed=true, got %v", res.Changed)
	}
	if len(res.Models.Bindings) != len(setup.Roles) {
		t.Fatalf("expected %d roles, got %d", len(setup.Roles), len(res.Models.Bindings))
	}
	if res.Models.DefaultEffort != "high" || res.Models.SessionHook != "off" {
		t.Fatalf("unexpected settings: %+v", res.Models)
	}
	if !reflect.DeepEqual(res.Models.ReviewExcludes, []string{"mini", "flash"}) {
		t.Fatalf("unexpected review_excludes: %v", res.Models.ReviewExcludes)
	}
	wantFeature := setup.Binding{Model: "magpie/group/coder", Effort: "high"}
	if !reflect.DeepEqual(res.Models.Bindings["feature"], wantFeature) {
		t.Fatalf("feature binding=%+v, want %+v", res.Models.Bindings["feature"], wantFeature)
	}
	if !reflect.DeepEqual(res.Models.Bindings["refactoring"], wantFeature) {
		t.Fatalf("refactoring binding=%+v, want %+v", res.Models.Bindings["refactoring"], wantFeature)
	}
	wantBugFix := setup.Binding{Model: "magpie/group/coder-deep", Effort: "high", Agent: "coder-deep"}
	if !reflect.DeepEqual(res.Models.Bindings["bug-fix"], wantBugFix) {
		t.Fatalf("bug-fix binding=%+v, want %+v", res.Models.Bindings["bug-fix"], wantBugFix)
	}
	wantHow := setup.Binding{Model: "magpie/group/fast", Effort: "low", Agent: "scout"}
	if !reflect.DeepEqual(res.Models.Bindings["how"], wantHow) {
		t.Fatalf("how binding=%+v, want %+v", res.Models.Bindings["how"], wantHow)
	}
	wantArena := []setup.Binding{
		{Model: "magpie/group/coder-deep", Effort: "high", Agent: "coder-deep"},
		{Model: "inherit-parent", Effort: "high"},
		{Model: "auto", Effort: "high"},
	}
	if !reflect.DeepEqual(res.Models.Bindings["arena"], wantArena) {
		t.Fatalf("arena binding=%+v, want %+v", res.Models.Bindings["arena"], wantArena)
	}
	wantReview := []setup.Binding{
		{Model: "magpie/group/review-logic", Effort: "xhigh", Agent: "review-logic"},
		{Model: "magpie/group/review-arch", Effort: "high", Agent: "review-arch"},
	}
	if !reflect.DeepEqual(res.Models.Bindings["review"], wantReview) {
		t.Fatalf("review binding=%+v, want %+v", res.Models.Bindings["review"], wantReview)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(res.Paths["models"])
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("expected 0600 perm, got %o", info.Mode().Perm())
		}
	}

	rerun, err := setup.ConfigureModels(repoDir, docPath, "omp", makeEnv(baseEnv))
	if err != nil {
		t.Fatal(err)
	}
	if rerun.Changed == nil || *rerun.Changed {
		t.Fatalf("expected changed=false on identical rerun, got %v", rerun.Changed)
	}
}

func TestReviewExcludesEnforcedWithWordBoundaries(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	docPath := filepath.Join(baseDir, "input.md")

	for _, model := range []string{"vendor/LOW-tier-5", "low-tier", "vendor:low-tier"} {
		writeDocFile(t, docPath, buildDoc("review: "+model, "low-tier", "", "", ""))
		if _, err := setup.ConfigureModels(repoDir, docPath, "auto", makeEnv(baseEnv)); err == nil {
			t.Fatalf("expected exclusion rejection for model %q", model)
		}
	}

	writeDocFile(t, docPath, buildDoc("review: vendor/slow-tier-5\ndesign: vendor/low-tier-5", "low-tier, other", "", "", ""))
	accepted, err := setup.ConfigureModels(repoDir, docPath, "auto", makeEnv(baseEnv))
	if err != nil {
		t.Fatalf("unexpected rejection: %v", err)
	}
	if !reflect.DeepEqual(accepted.Models.ReviewExcludes, []string{"low-tier", "other"}) {
		t.Fatalf("unexpected excludes: %v", accepted.Models.ReviewExcludes)
	}
	if got := accepted.Models.Bindings["design"].(setup.Binding).Model; got != "vendor/low-tier-5" {
		t.Fatalf("design model=%q, want vendor/low-tier-5", got)
	}

	badExcludes := []string{
		"review excludes: ",
		"review excludes: low|tier",
		"review excludes: secret=1",
		"review excludes: low-tier, LOW-TIER",
		"review excludes: a,,b",
	}
	for _, line := range badExcludes {
		writeDocFile(t, docPath, "# ssot model configuration\n\nreview: vendor/reviewer\n"+line+"\n")
		if _, err := setup.ConfigureModels(repoDir, docPath, "auto", makeEnv(baseEnv)); err == nil {
			t.Fatalf("expected error for %q", line)
		}
	}
}

func TestCodexDualWritesHooksFeatureFlagsIdempotently(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	codexHome := filepath.Join(baseDir, "codex-home")
	env := makeEnv(baseEnv, map[string]string{"CODEX_HOME": codexHome})
	docPath := writeDocFile(t, filepath.Join(baseDir, "input.md"), buildDoc("design: gpt-5.4 @high", "", "", "on", ""))

	res, err := setup.ConfigureModels(repoDir, docPath, "codex", env)
	if err != nil {
		t.Fatal(err)
	}
	if res.CodexConfigChanged == nil || !*res.CodexConfigChanged {
		t.Fatalf("expected codex_config_changed=true")
	}
	if res.Capabilities.CodexHooksEnabled == nil || !*res.Capabilities.CodexHooksEnabled {
		t.Fatalf("expected codex_hooks_enabled=true")
	}
	cfgPath := filepath.Join(codexHome, "config.toml")
	cfgTextBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfgText := string(cfgTextBytes)
	if !strings.Contains(cfgText, "hooks = true\ncodex_hooks = true\n") {
		t.Fatalf("unexpected config.toml: %q", cfgText)
	}

	second, err := setup.ConfigureModels(repoDir, docPath, "codex", env)
	if err != nil {
		t.Fatal(err)
	}
	if second.CodexConfigChanged == nil || *second.CodexConfigChanged {
		t.Fatalf("expected codex_config_changed=false on second run")
	}
	afterSecond, err := os.ReadFile(cfgPath)
	if err != nil || string(afterSecond) != cfgText {
		t.Fatalf("config.toml changed unexpectedly: %q vs %q", afterSecond, cfgText)
	}

	existing := "model = \"gpt-5.4\"\n\n[features]\nmulti_agent = true\ncodex_hooks = false\n\n[projects]\ntrusted = true\n"
	if err := os.WriteFile(cfgPath, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	writeDocFile(t, docPath, buildDoc("design: gpt-5.4", "", "", "on", ""))
	updated, err := setup.ConfigureModels(repoDir, docPath, "codex", env)
	if err != nil {
		t.Fatal(err)
	}
	if updated.CodexConfigChanged == nil || !*updated.CodexConfigChanged {
		t.Fatalf("expected codex_config_changed=true")
	}
	rewrittenBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	rewritten := string(rewrittenBytes)
	if strings.Count(rewritten, "[features]") != 1 || strings.Count(rewritten, "hooks = true") != 2 {
		t.Fatalf("unexpected rewritten config.toml:\n%s", rewritten)
	}
	if !strings.Contains(rewritten, "multi_agent = true") || !strings.Contains(rewritten, "[projects]\ntrusted = true") {
		t.Fatalf("sibling keys lost in config.toml:\n%s", rewritten)
	}

	if err := os.Remove(cfgPath); err != nil {
		t.Fatal(err)
	}
	writeDocFile(t, docPath, buildDoc("", "", "", "off", ""))
	offRes, err := setup.ConfigureModels(repoDir, docPath, "codex", env)
	if err != nil {
		t.Fatal(err)
	}
	if offRes.CodexConfigChanged == nil || *offRes.CodexConfigChanged {
		t.Fatalf("expected codex_config_changed=false when session hook off")
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("expected config.toml absent when session hook off")
	}

	if err := os.WriteFile(cfgPath, []byte("[features\nhooks = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeDocFile(t, docPath, buildDoc("design: gpt-5.4", "", "", "on", ""))
	if _, err := setup.ConfigureModels(repoDir, docPath, "codex", env); err == nil {
		t.Fatal("expected error for malformed config.toml table header")
	}
}

func TestInvalidInputPreservesExistingFileAndCheckIsolatesBadModels(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	env := makeEnv(baseEnv)
	docPath := writeDocFile(t, filepath.Join(baseDir, "input.md"), buildDoc("design: vendor/designer @high", "", "", "", ""))

	first, err := setup.ConfigureModels(repoDir, docPath, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	modelsPath := first.Paths["models"]
	original, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}

	badDocs := []string{
		"",
		"# ssot model configuration\n\nPer-role model overrides only.\n",
		buildDoc("design:", "", "", "", ""),
		buildDoc("design: inherit", "", "", "", ""),
		buildDoc("design: vendor/a\ndesign: vendor/b", "", "", "", ""),
		buildDoc("design: vendor/a, vendor/b", "", "", "", ""),
		buildDoc("review: vendor/a, vendor/a", "", "", "", ""),
		buildDoc("design: vendor/a @bogus", "", "", "", ""),
		buildDoc("design: vendor/a", "", "bogus", "", ""),
		buildDoc("design: vendor/a", "", "", "maybe", ""),
		buildDoc("design: https://host/model", "", "", "", ""),
		buildDoc("design: $(touch /tmp/not-executed)", "", "", "", ""),
		buildDoc("design: token=abc", "", "", "", ""),
		buildDoc("design: <x>", "", "", "", ""),
		buildDoc("design: vendor/a`b", "", "", "", ""),
		buildDoc("design: vendor/a; rm", "", "", "", ""),
		buildDoc("design: glpat-1234567890abcdef", "", "", "", ""),
	}

	for _, bad := range badDocs {
		writeDocFile(t, docPath, bad)
		if _, err := setup.ConfigureModels(repoDir, docPath, "auto", env); err == nil {
			t.Fatalf("expected configure error for %q", bad)
		}
		after, err := os.ReadFile(modelsPath)
		if err != nil || !bytes.Equal(after, original) {
			t.Fatalf("existing models file modified on bad input %q", bad)
		}
		if err := os.WriteFile(modelsPath, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		checked, err := setup.Check(repoDir, "auto", env)
		if err != nil {
			t.Fatalf("check should isolate bad models file, got err: %v", err)
		}
		if !checked.Valid || !checked.Models.Present || checked.Models.Valid || len(checked.Models.Bindings) != 0 || len(checked.Models.Issues) == 0 {
			t.Fatalf("unexpected isolated check result for %q: %+v", bad, checked.Models)
		}
		if err := os.WriteFile(modelsPath, original, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCheckIgnoresRetiredRolesButConfigureRejectsThem(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	env := makeEnv(baseEnv)
	retired := buildDoc("how explorer: vendor/old @high\nwhy: vendor/why\nhow: vendor/how @low", "", "", "", "")

	initRes, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	modelsPath := initRes.Paths["models"]
	if err := os.MkdirAll(filepath.Dir(modelsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelsPath, []byte(retired), 0o600); err != nil {
		t.Fatal(err)
	}

	checked, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Models.Valid {
		t.Fatalf("expected valid=true for retired roles on check, issues=%v", checked.Models.Issues)
	}
	if !reflect.DeepEqual(checked.Models.IgnoredRows, []string{"how explorer", "why"}) {
		t.Fatalf("ignored_rows=%v", checked.Models.IgnoredRows)
	}
	wantHow := setup.Binding{Model: "vendor/how", Effort: "low"}
	if !reflect.DeepEqual(checked.Models.Bindings, map[string]any{"how": wantHow}) {
		t.Fatalf("bindings=%+v", checked.Models.Bindings)
	}

	for _, role := range []string{"why", "future-role"} {
		if err := os.WriteFile(modelsPath, []byte(buildDoc(role+": https://host/model", "", "", "", "")), 0o600); err != nil {
			t.Fatal(err)
		}
		bad, err := setup.Check(repoDir, "auto", env)
		if err != nil {
			t.Fatal(err)
		}
		if bad.Models.Valid {
			t.Fatalf("expected unsafe URL rejected for retired role %q", role)
		}
	}

	if err := os.WriteFile(modelsPath, []byte(retired), 0o600); err != nil {
		t.Fatal(err)
	}
	docPath := writeDocFile(t, filepath.Join(baseDir, "input.md"), retired)
	if _, err := setup.ConfigureModels(repoDir, docPath, "auto", env); err == nil {
		t.Fatal("expected configure-models to reject retired roles")
	}
	after, err := os.ReadFile(modelsPath)
	if err != nil || string(after) != retired {
		t.Fatal("existing models file modified after retired-role rejection")
	}
}

func TestUTF8UTF16LEAndSymlinkHandling(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	env := makeEnv(baseEnv)
	docPath := filepath.Join(baseDir, "input.md")

	if err := os.WriteFile(docPath, []byte{0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.ConfigureModels(repoDir, docPath, "auto", env); err == nil {
		t.Fatal("expected configure error on invalid UTF-8")
	}

	initRes, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	modelsPath := initRes.Paths["models"]
	if err := os.MkdirAll(filepath.Dir(modelsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelsPath, []byte{0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	badUTF8, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if badUTF8.Models.Valid {
		t.Fatal("expected check models.valid=false on invalid UTF-8")
	}

	utf16Text := buildDoc("design: opus @high", "", "", "", "")
	if err := os.WriteFile(modelsPath, encodeUTF16LEBOM(utf16Text), 0o600); err != nil {
		t.Fatal(err)
	}
	checkedUTF16, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if !checkedUTF16.Models.Valid {
		t.Fatalf("expected valid UTF-16LE sheet, issues=%v", checkedUTF16.Models.Issues)
	}
	wantDesign := setup.Binding{Model: "opus", Effort: "high"}
	if !reflect.DeepEqual(checkedUTF16.Models.Bindings["design"], wantDesign) {
		t.Fatalf("design=%+v, want %+v", checkedUTF16.Models.Bindings["design"], wantDesign)
	}
	if err := os.Remove(modelsPath); err != nil {
		t.Fatal(err)
	}

	if _, err := setup.DecodeBytes([]byte{0xff, 0xfe, 0x41}, "odd.md"); err == nil {
		t.Fatal("expected error for odd-length UTF-16LE")
	}
	if _, err := setup.DecodeBytes([]byte("design: a\x00b\n"), "ctrl.md"); err == nil {
		t.Fatal("expected error for control character")
	}

	writeDocFile(t, docPath, buildDoc("design: vendor/a", "", "", "", ""))
	linkPath := filepath.Join(baseDir, "link.md")
	if err := os.Symlink(docPath, linkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.ConfigureModels(repoDir, linkPath, "auto", env); err == nil {
		t.Fatal("expected error on symlink input document")
	}
	if err := os.Symlink(docPath, modelsPath); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.ConfigureModels(repoDir, docPath, "auto", env); err == nil {
		t.Fatal("expected error on symlink target models path")
	}
	after, err := os.ReadFile(docPath)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatal("symlink target source was modified")
	}
	checkedLink, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if !checkedLink.Models.Present || checkedLink.Models.Valid {
		t.Fatalf("expected symlink models present=true valid=false, got %+v", checkedLink.Models)
	}
}

func TestCheckReportsSSOTRepoAndGatesFromMakefile(t *testing.T) {
	baseDir, _, repoDir, baseEnv := newFixture(t)
	env := makeEnv(baseEnv)

	plain, err := setup.Check(repoDir, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if plain.SSOTRepo || plain.Gates.Makefile != nil || len(plain.Gates.Present) != 0 || len(plain.Gates.Missing) != 0 {
		t.Fatalf("unexpected plain gates: %+v", plain.Gates)
	}

	makefileContent := strings.Join([]string{
		".PHONY: docs-governance-check domain-check",
		"X := y",
		"Y := contract-check: decoy",
		"Z ::= lint: decoy",
		"docs-governance-check:",
		"\t@echo ok",
		"test contract-check: prereq",
		"\t@echo multi",
		"# design-check:",
		"\tlint:",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(repoDir, "Makefile"), []byte(makefileContent), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(repoDir, "pkg", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	withMakefile, err := setup.Check(nested, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if withMakefile.SSOTRepo || withMakefile.Gates.Makefile == nil || *withMakefile.Gates.Makefile != "Makefile" || len(withMakefile.Gates.Missing) != 0 {
		t.Fatalf("unexpected withMakefile: ssot=%v gates=%+v", withMakefile.SSOTRepo, withMakefile.Gates)
	}
	wantPresent := []string{"test", "docs-governance-check", "contract-check"}
	if !reflect.DeepEqual(withMakefile.Gates.Present, wantPresent) {
		t.Fatalf("present=%v, want %v", withMakefile.Gates.Present, wantPresent)
	}

	lintJSON := filepath.Join(repoDir, ".ssot-lint.json")
	if err := os.WriteFile(lintJSON, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resLintJSON, err := setup.Check(repoDir, "auto", env)
	if err != nil || !resLintJSON.SSOTRepo {
		t.Fatalf("expected ssot_repo=true with .ssot-lint.json")
	}
	if err := os.Remove(lintJSON); err != nil {
		t.Fatal(err)
	}

	missionPath := filepath.Join(repoDir, "docs", "MISSION.md")
	if err := os.MkdirAll(filepath.Dir(missionPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(missionPath, []byte("# Mission\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resMission, err := setup.Check(nested, "auto", env)
	if err != nil || !resMission.SSOTRepo {
		t.Fatalf("expected ssot_repo=true with MISSION.md: %+v err=%v", resMission, err)
	}
	if err := os.Remove(missionPath); err != nil {
		t.Fatal(err)
	}
	resNoMission, err := setup.Check(repoDir, "auto", env)
	if err != nil || resNoMission.SSOTRepo {
		t.Fatalf("expected ssot_repo=false after removing MISSION.md")
	}

	ssotJSON := filepath.Join(repoDir, "docs", ".ssot.json")
	if err := os.WriteFile(ssotJSON, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resJSON, err := setup.Check(repoDir, "auto", env)
	if err != nil || !resJSON.SSOTRepo {
		t.Fatalf("expected ssot_repo=true with .ssot.json")
	}
	if err := os.Remove(ssotJSON); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(repoDir, "docs", "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	resContracts, err := setup.Check(repoDir, "auto", env)
	if err != nil || !resContracts.SSOTRepo {
		t.Fatalf("expected ssot_repo=true with docs/contracts")
	}

	outside := filepath.Join(baseDir, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	resOutsidePlain, err := setup.Check(outside, "auto", env)
	if err != nil || resOutsidePlain.SSOTRepo {
		t.Fatalf("expected outside ssot_repo=false")
	}
	if err := os.MkdirAll(filepath.Join(outside, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "docs", "MISSION.md"), []byte("# Outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "GNUmakefile"), []byte("proto-lint:\n\t@true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideChecked, err := setup.Check(outside, "auto", env)
	if err != nil {
		t.Fatal(err)
	}
	if !outsideChecked.SSOTRepo || outsideChecked.Gates.Makefile == nil || *outsideChecked.Gates.Makefile != "GNUmakefile" {
		t.Fatalf("unexpected outsideChecked: %+v", outsideChecked)
	}
	if !reflect.DeepEqual(outsideChecked.Gates.Present, []string{"proto-lint"}) {
		t.Fatalf("outside present=%v, want [proto-lint]", outsideChecked.Gates.Present)
	}
}

func TestOMPTableAndParserEdgeCases(t *testing.T) {
	badDocs := []string{
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |\n| opus | ok"),
		buildDoc("design: opus", "", "", "", "bad | line"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |"),
		buildDoc("design: opus", "", "", "", "| Model | Agent |\n| --- | --- |\n| opus | coder |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| === | === |\n| opus | coder |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |\n| opus |  |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |\n| inherit-parent | coder |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |\n| opus | a |\n| opus | b |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |\n| opus | bad agent! |"),
		"# ssot model configuration\n\ndesign: opus\n## Other heading\n",
		"# ssot model configuration\n\ndesign: opus\n## OMP agent bindings\n## OMP agent bindings\n",
		"# ssot model configuration\n\ndefault effort: high\ndefault effort: low\n",
		"# ssot model configuration\n\nreview excludes: foo, FOO, bad|char\n",
		"# ssot model configuration\n\nreview: inherit, \n",
		buildDoc("design: opus", "", "", "", "|\n| --- | --- |\n| opus | coder |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n|\n| opus | coder |"),
		buildDoc("design: opus", "", "", "", "| Model and effort | Agent |\n| --- | --- |\n|"),
	}
	for _, doc := range badDocs {
		if _, err := setup.ParseModels(doc); err == nil {
			t.Fatalf("expected ParseModels error for:\n%s", doc)
		}
	}

	if _, err := setup.ParseModels("# ssot model configuration\n\nreview excludes: foo, FOO, bad|char\n"); err == nil || !strings.Contains(err.Error(), "comma-separated") {
		t.Fatalf("expected comma-separated precedence error, got %v", err)
	}
	if _, err := setup.ParseModels("# ssot model configuration\n\nreview: inherit, \n"); err == nil || !strings.Contains(err.Error(), "empty model entry") {
		t.Fatalf("expected empty model entry precedence error, got %v", err)
	}
}

func TestCodexConfigRenderAndInspectEdgeCases(t *testing.T) {
	dir := t.TempDir()

	cfgAppend := filepath.Join(dir, "append.toml")
	if err := os.WriteFile(cfgAppend, []byte("model = \"gpt-5.4\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rendered, err := setup.RenderCodexConfigWithHooks(cfgAppend)
	if err != nil {
		t.Fatal(err)
	}
	wantAppend := "model = \"gpt-5.4\"\n\n[features]\nhooks = true\ncodex_hooks = true\n"
	if rendered != wantAppend {
		t.Fatalf("append=%q, want %q", rendered, wantAppend)
	}

	cfgEOF := filepath.Join(dir, "eof.toml")
	if err := os.WriteFile(cfgEOF, []byte("[features]\nmulti_agent = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	renderedEOF, err := setup.RenderCodexConfigWithHooks(cfgEOF)
	if err != nil {
		t.Fatal(err)
	}
	wantEOF := "[features]\nmulti_agent = true\nhooks = true\ncodex_hooks = true\n"
	if renderedEOF != wantEOF {
		t.Fatalf("eof=%q, want %q", renderedEOF, wantEOF)
	}

	cfgBeforeSibling := filepath.Join(dir, "sibling.toml")
	if err := os.WriteFile(cfgBeforeSibling, []byte("[features]\nmulti_agent = true\n[projects]\ntrusted = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	renderedSibling, err := setup.RenderCodexConfigWithHooks(cfgBeforeSibling)
	if err != nil {
		t.Fatal(err)
	}
	wantSibling := "[features]\nmulti_agent = true\nhooks = true\ncodex_hooks = true\n[projects]\ntrusted = true\n"
	if renderedSibling != wantSibling {
		t.Fatalf("sibling=%q, want %q", renderedSibling, wantSibling)
	}

	cfgPrecedence := filepath.Join(dir, "prec.toml")
	if err := os.WriteFile(cfgPrecedence, []byte("[features]\nhooks = false\ncodex_hooks = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if setup.InspectCodexHooksFlag(cfgPrecedence) {
		t.Fatal("expected hooks=false to override legacy codex_hooks=true")
	}

	cfgLegacyOnly := filepath.Join(dir, "legacy.toml")
	if err := os.WriteFile(cfgLegacyOnly, []byte("[features]\ncodex_hooks = true # comment\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !setup.InspectCodexHooksFlag(cfgLegacyOnly) {
		t.Fatal("expected legacy codex_hooks=true to report enabled")
	}

	linkCfg := filepath.Join(dir, "link.toml")
	if err := os.Symlink(cfgLegacyOnly, linkCfg); err != nil {
		t.Fatal(err)
	}
	if setup.InspectCodexHooksFlag(linkCfg) {
		t.Fatal("expected symlink config.toml to inspect false")
	}
	if _, err := setup.RenderCodexConfigWithHooks(linkCfg); err == nil {
		t.Fatal("expected symlink config.toml render to fail")
	}
}

func TestCodexConfigAcceptsQuotedProjectPathsAndSkipsMultilineStrings(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	existing := "description = \"\"\"\n[features]\nhooks = false\n[malformed\n\"\"\"\n\n[projects.\"/Users/alice/work\"]\ntrust_level = \"trusted\"\n\n[projects.'/Users/alice/other']\ntrust_level = \"trusted\"\n"
	if err := os.WriteFile(cfgPath, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	rendered, err := setup.RenderCodexConfigWithHooks(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	want := existing + "\n[features]\nhooks = true\ncodex_hooks = true\n"
	if rendered != want {
		t.Fatalf("rendered=%q want=%q", rendered, want)
	}
}
