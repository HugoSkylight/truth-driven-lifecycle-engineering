package ssotlint_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/cli"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

const goldenContractRel = "docs/contracts/order-runtime/order-core-contract.md"

func cloneGoldenRepo(t *testing.T) string {
	t.Helper()
	src := filepath.Join("golden", "valid-repo")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("clone golden repo: %v", err)
	}
	runGit(t, dst, "init", "-q", "-b", "main")
	runGit(t, dst, "add", ".")
	runGit(t, dst, "commit", "-qm", "golden baseline")
	return dst
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=Golden Test", "-c", "user.email=golden@example.invalid"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func runLintJSON(t *testing.T, args ...string) (int, report.Report, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Execute(append(args, "--json"), &stdout, &stderr)
	var rep report.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("args=%v exit=%d invalid json stdout=%q stderr=%q: %v", args, code, stdout.String(), stderr.String(), err)
	}
	if rep.Schema != report.Schema {
		t.Fatalf("args=%v schema=%q want %q", args, rep.Schema, report.Schema)
	}
	return code, rep, stderr.String()
}

func hasRule(rep report.Report, rulePrefix string) bool {
	for _, v := range rep.Violations {
		if v.Rule == rulePrefix || strings.HasPrefix(v.Rule, rulePrefix) {
			return true
		}
	}
	return false
}

func TestGoldenValidRepoPassesAllFiveCommands(t *testing.T) {
	repo := cloneGoldenRepo(t)

	for _, tc := range []struct {
		name    string
		args    []string
		wantCmd string
	}{
		{"contract", []string{"contract", "--all", "--repo", repo}, "contract"},
		{"readiness", []string{"readiness", "--verify-implementation", "--repo", repo, goldenContractRel}, "readiness"},
		{"ownership", []string{"ownership", "--repo", repo}, "ownership"},
		{"production-ownership", []string{"ownership", "--production-ownership", "--repo", repo}, "ownership"},
		{"ac-titles", []string{"ac-titles", "--repo", repo}, "ac-titles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, rep, stderr := runLintJSON(t, tc.args...)
			if code != cli.ExitOK || !rep.OK || len(rep.Violations) != 0 || rep.Command != tc.wantCmd {
				t.Fatalf("%s failed: code=%d rep=%+v stderr=%q", tc.name, code, rep, stderr)
			}
		})
	}

	t.Run("scan-weak-tests", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Execute([]string{"scan", "weak-tests", "--repo", repo}, &stdout, &stderr)
		if code != cli.ExitOK {
			t.Fatalf("scan weak-tests failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), "weak 0; @covers non-ok 0") {
			t.Fatalf("unexpected scan summary: %q", stderr.String())
		}
	})
}

func TestGoldenLegacyDocsSSOTJSONFallbackIgnoresRetiredKeys(t *testing.T) {
	repo := cloneGoldenRepo(t)
	if err := os.Remove(filepath.Join(repo, ".ssot-lint.json")); err != nil {
		t.Fatal(err)
	}
	legacy := `{
  "product_roots": ["src/"],
  "source_roots": ["src"],
  "scan_roots": ["src", "tests"],
  "design_surfaces": {"web/DESIGN.md": {"css_paths": ["retired.css"]}},
  "gitlab_issue_status_labels": {"blocked": ["retired-label"]}
}
`
	if err := os.WriteFile(filepath.Join(repo, "docs", ".ssot.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "legacy config")

	for _, args := range [][]string{
		{"contract", "--all", "--repo", repo},
		{"ownership", "--production-ownership", "--repo", repo},
	} {
		code, rep, _ := runLintJSON(t, args...)
		if code != cli.ExitOK || !rep.OK {
			t.Fatalf("legacy fallback failed for %v: code=%d rep=%+v", args, code, rep)
		}
	}
}

func TestGoldenNegativeConformanceMatrix(t *testing.T) {
	t.Run("unclaimed-ft-fails-readiness", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		p := filepath.Join(repo, "tests", "test_orders.py")
		data, _ := os.ReadFile(p)
		updated := strings.Replace(string(data), "# @covers(order-core/FT-02)\n", "", 1)
		if err := os.WriteFile(p, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runLintJSON(t, "readiness", "--verify-implementation", "--repo", repo, goldenContractRel)
		if code != cli.ExitViolations || rep.OK || !hasRule(rep, "readiness.implementation") {
			t.Fatalf("want readiness.implementation violation, got code=%d rep=%+v", code, rep)
		}
	})

	t.Run("dangling-covers-fails-contract", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		p := filepath.Join(repo, "tests", "test_orders.py")
		data, _ := os.ReadFile(p)
		extra := string(data) + "\n# @covers(order-core/FT-99)\ndef test_dangling():\n    actual = 2\n    assert actual == 2\n"
		if err := os.WriteFile(p, []byte(extra), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runLintJSON(t, "contract", "--all", "--repo", repo)
		if code != cli.ExitViolations || rep.OK || !hasRule(rep, "contract.covers_closure") {
			t.Fatalf("want contract.covers_closure violation, got code=%d rep=%+v", code, rep)
		}
	})

	t.Run("shell-test-fails-readiness-and-scan", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		p := filepath.Join(repo, "tests", "test_orders.py")
		data, _ := os.ReadFile(p)
		shell := strings.Replace(string(data),
			"def test_ft01_create_order():\n    svc = OrderService()\n    order = svc.create(100)\n    assert order[\"amount\"] == 100\n    assert len(svc.orders) == 1",
			"def test_ft01_create_order():\n    pass",
			1,
		)
		if err := os.WriteFile(p, []byte(shell), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runLintJSON(t, "readiness", "--verify-implementation", "--repo", repo, goldenContractRel)
		if code != cli.ExitViolations || rep.OK || !hasRule(rep, "readiness.implementation") {
			t.Fatalf("want readiness.implementation violation for shell test, got code=%d rep=%+v", code, rep)
		}
		var stdout, stderr bytes.Buffer
		scanCode := cli.Execute([]string{"scan", "weak-tests", "--repo", repo}, &stdout, &stderr)
		if scanCode != cli.ExitViolations || !strings.Contains(stderr.String(), "@covers non-ok 1") {
			t.Fatalf("want scan exit 1 with @covers non-ok 1, got code=%d stderr=%q", scanCode, stderr.String())
		}
	})

	t.Run("fake-pbt-without-hypothesis-fails-readiness", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		p := filepath.Join(repo, "tests", "test_orders.py")
		data, _ := os.ReadFile(p)
		fake := strings.Replace(string(data), "@given(amount=st.integers(max_value=0))\ndef test_pbt01_non_positive_never_persisted(amount: int):", "def test_pbt01_non_positive_never_persisted():\n    amount = 0", 1)
		if err := os.WriteFile(p, []byte(fake), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runLintJSON(t, "readiness", "--verify-implementation", "--repo", repo, goldenContractRel)
		if code != cli.ExitViolations || rep.OK || !hasRule(rep, "readiness.implementation") {
			t.Fatalf("want readiness.implementation violation for fake PBT, got code=%d rep=%+v", code, rep)
		}
	})

	t.Run("unowned-production-file-fails-ownership", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		orphan := filepath.Join(repo, "src", "orphan", "rogue.py")
		if err := os.MkdirAll(filepath.Dir(orphan), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(orphan, []byte("x = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, repo, "add", ".")
		code, rep, _ := runLintJSON(t, "ownership", "--production-ownership", "--repo", repo)
		if code != cli.ExitViolations || rep.OK || !hasRule(rep, "ownership.unowned-production-file") {
			t.Fatalf("want ownership.unowned-production-file violation, got code=%d rep=%+v", code, rep)
		}
	})

	t.Run("broken-seam-fails-ownership", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		p := filepath.Join(repo, "docs", "architecture", "modules", "order-runtime.md")
		data, _ := os.ReadFile(p)
		broken := string(data) + "| consumes | `protocol-adapter` | missing-seam | `protocol-adapter#does-not-exist` |\n"
		if err := os.WriteFile(p, []byte(broken), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runLintJSON(t, "ownership", "--repo", repo)
		if code != cli.ExitViolations || rep.OK || len(rep.Violations) == 0 {
			t.Fatalf("want ownership seam violation, got code=%d rep=%+v", code, rep)
		}
	})

	t.Run("drifted-ac-title-fails-and-fix-repairs", func(t *testing.T) {
		repo := cloneGoldenRepo(t)
		p := filepath.Join(repo, filepath.FromSlash(goldenContractRel))
		data, _ := os.ReadFile(p)
		drifted := strings.Replace(string(data), "US-0001/AC-01〔创建订单〕", "US-0001/AC-01〔旧标题〕", 1)
		if err := os.WriteFile(p, []byte(drifted), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runLintJSON(t, "ac-titles", "--repo", repo)
		if code != cli.ExitViolations || rep.OK || !hasRule(rep, "ac-titles.mismatch") {
			t.Fatalf("want ac-titles.mismatch violation, got code=%d rep=%+v", code, rep)
		}
		fixCode, fixRep, _ := runLintJSON(t, "ac-titles", "--fix", "--repo", repo)
		if fixCode != cli.ExitOK || !fixRep.OK {
			t.Fatalf("want ac-titles --fix to heal drift, got code=%d rep=%+v", fixCode, fixRep)
		}
	})
}
