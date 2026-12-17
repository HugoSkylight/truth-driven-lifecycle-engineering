package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

func writeValidDesignCLIRepo(t *testing.T, root string) {
	t.Helper()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/.ssot.json", `{"design_surfaces":{"web/DESIGN.md":{"css_paths":["web/theme.css"],"source_roots":["web/src"],"color_var_map":{"background":"--bg"},"radius_var_map":{"md":"var(--radius)"}}}}`)
	write("web/theme.css", ":root { --bg: #ffffff; --radius: 8px; }\n")
	write("web/src/App.tsx", "export const App = () => null;\n")
	write("web/DESIGN.md", "---\nname: \"T\"\ndescription: \"D\"\ncolors:\n  background: \"#ffffff\"\ntypography:\n  body:\n    fontSize: \"16px\"\nrounded:\n  md: \"8px\"\nspacing:\n  sm: \"8px\"\ncomponents:\n  card:\n    backgroundColor: \"{colors.background}\"\n---\n\n## Overview\n\n## Colors\n\n## Typography\n\n## Layout\n\n## Elevation & Depth\n\n## Shapes\n\n## Components\n\n## Do's and Don'ts\n")
}

func TestVerifyDesignEmptyRootFailsWithSortedLinesAndJSON(t *testing.T) {
	root := t.TempDir()
	stray := filepath.Join(root, "stray", "DESIGN.md")
	if err := os.MkdirAll(filepath.Dir(stray), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Execute([]string{"verify", "design", "--repo", root}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr in text mode, got %q", errBuf.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) < 2 || lines[0] != "design system check failed:" {
		t.Fatalf("unexpected header: %q", out.String())
	}
	if !strings.Contains(out.String(), "stray/DESIGN.md") {
		t.Fatalf("missing unregistered path in stdout: %q", out.String())
	}
	items := lines[1:]
	for _, item := range items {
		if !strings.HasPrefix(item, "- ") {
			t.Fatalf("line missing '- ' prefix: %q", item)
		}
	}
	sorted := slices.Clone(items)
	slices.Sort(sorted)
	if !slices.Equal(items, sorted) {
		t.Fatalf("lines not sorted: %v", items)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"verify", "design", "--repo", root, "--json"}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("json exit=%d, stderr=%q", code, errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr in --json mode, got %q", errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if rep.Schema != report.Schema || rep.Command != "verify design" || rep.OK || len(rep.Violations) != len(items) {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestVerifyDesignMalformedSSOTJSONReportsCleanly(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "docs", ".ssot.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Execute([]string{"verify", "design", "--repo", root}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "invalid JSON") {
		t.Fatalf("expected invalid JSON in stdout, got %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"verify", "design", "--repo", root, "--json"}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("json exit=%d, stderr=%q", code, errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if rep.OK || len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0].Msg, "invalid JSON") {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestVerifyDesignInvalidOtherTopLevelKeyReportsConfigViolation(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "docs", ".ssot.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := `{"product_roots": null, "design_surfaces": {"web/DESIGN.md": {"css_paths": ["web/theme.css"]}}}`
	if err := os.WriteFile(cfgPath, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Execute([]string{"verify", "design", "--repo", root}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "'product_roots' must be a JSON array of strings") {
		t.Fatalf("expected product_roots error in stdout, got %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"verify", "design", "--repo", root, "--json"}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("json exit=%d, stderr=%q", code, errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr in --json mode, got %q", errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if rep.OK || len(rep.Violations) != 1 || rep.Violations[0].Rule != "design.config" {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestVerifyDesignInvalidAgainstRefReportsSingleJSON(t *testing.T) {
	root := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		cmd := exec.Command("git", full...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit("init", "-q")
	writeValidDesignCLIRepo(t, root)
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "base")

	var out, errBuf bytes.Buffer
	code := Execute([]string{"verify", "design", "--repo", root, "--against", "nonexistent-ref-u9"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errBuf.String())
	}
	if out.Len() != 0 || !strings.Contains(errBuf.String(), "cannot scan design-system diff against nonexistent-ref-u9:") {
		t.Fatalf("stdout=%q stderr=%q", out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"verify", "design", "--repo", root, "--against", "nonexistent-ref-u9", "--json"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("json exit=%d, stderr=%q", code, errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr in --json mode, got %q", errBuf.String())
	}
	dec := json.NewDecoder(bytes.NewReader(out.Bytes()))
	var rep report.Report
	if err := dec.Decode(&rep); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if dec.More() {
		t.Fatalf("expected single JSON report, got trailing data: %q", out.String())
	}
	if rep.Schema != report.Schema || rep.Command != "verify design" || rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !strings.HasPrefix(rep.Error, "cannot scan design-system diff against nonexistent-ref-u9: ") {
		t.Fatalf("unexpected error: %+v", rep)
	}
}

func requireErrorReport(t *testing.T, raw []byte, command string) report.Report {
	t.Helper()
	var rep report.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("stdout=%q: %v", raw, err)
	}
	if rep.Schema != report.Schema || rep.Command != command || rep.OK || rep.Error == "" || len(rep.Violations) != 0 {
		t.Fatalf("report=%+v", rep)
	}
	return rep
}

func TestVerifyDesignPassAndEnvironmentErrors(t *testing.T) {
	root := t.TempDir()
	writeValidDesignCLIRepo(t, root)
	var out, errBuf bytes.Buffer
	if code := Execute([]string{"verify", "design", "--repo", root}, &out, &errBuf); code != ExitOK || out.String() != "design system check passed\n" || errBuf.Len() != 0 {
		t.Fatalf("pass exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	if code := Execute([]string{"verify", "design", "--repo", root, "--json"}, &out, &errBuf); code != ExitOK {
		t.Fatalf("json pass exit=%d stderr=%q", code, errBuf.String())
	}
	var pass report.Report
	if err := json.Unmarshal(out.Bytes(), &pass); err != nil || !pass.OK || pass.Command != "verify design" {
		t.Fatalf("pass report=%+v err=%v", pass, err)
	}

	configRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(configRoot, "docs", ".ssot.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"bad-repo": filepath.Join(root, "missing"), "config-read-error": configRoot} {
		t.Run(name, func(t *testing.T) {
			var textOut, textErr bytes.Buffer
			if code := Execute([]string{"verify", "design", "--repo", target}, &textOut, &textErr); code != ExitError {
				t.Fatalf("text exit=%d stdout=%q stderr=%q", code, textOut.String(), textErr.String())
			}
			var jsonOut, jsonErr bytes.Buffer
			if code := Execute([]string{"verify", "design", "--repo", target, "--json"}, &jsonOut, &jsonErr); code != ExitError {
				t.Fatalf("json exit=%d stdout=%q stderr=%q", code, jsonOut.String(), jsonErr.String())
			}
			if jsonErr.Len() != 0 {
				t.Fatalf("json stderr=%q", jsonErr.String())
			}
			requireErrorReport(t, jsonOut.Bytes(), "verify design")
		})
	}
}
