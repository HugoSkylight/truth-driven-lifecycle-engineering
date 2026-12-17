package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const cliSampleContract = `# 示例 L4 Contract

## 1. 契约边界

- **Contract slug**: ` + "`sample`" + `
- **L3 module**: ` + "`sample-module`" + `
- **Seams**: ` + "`sample-module#read-view`" + `

## 2. 设计图

` + "```mermaid" + `
classDiagram
    class View {
        <<seam>>
        +read() Result
    }
` + "```" + `

## 3. 验证账本

### FT

| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |
| FT-02 | View; US-0001/AC-01 | 拒绝重复提交；Reject: 重复写入 |
`

const cliSampleModule = `# 示例模块

- **Carrier**: ` + "`sample-module`" + `

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | external:caller | read-view | 当前读回 |
`

const cliValidDraft = `# Delivery Plan

## Design baseline

- Target: ` + "`master@0123456789abcdef0123456789abcdef01234567`" + `
- Contracts:
- ` + "`docs/contracts/sample-module/sample-contract.md`" + `

## Delivery DAG

| Unit | Modules | Write surface | Contract / checks | Depends on | Track (!MR or #Child) |
|---|---|---|---|---|---|
| U-01 | ` + "`sample-module`" + ` | ` + "`tests/`" + ` | ` + "`sample/FT-01`" + ` | none | !1 |
`

func newCLIPlanFixture(t *testing.T) (repo string, draftPath string) {
	t.Helper()
	repo = t.TempDir()
	files := map[string]string{
		"docs/contracts/sample-module/sample-contract.md": cliSampleContract,
		"docs/architecture/modules/sample-module.md":      cliSampleModule,
		"parent.md": cliValidDraft,
	}
	for rel, body := range files {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo, filepath.Join(repo, "parent.md")
}

func TestPlanFrontierDraftTextJSONAndFlagReset(t *testing.T) {
	repo, draftPath := newCLIPlanFixture(t)

	var out, errBuf bytes.Buffer
	code := Execute([]string{"plan", "frontier", "--draft-parent", draftPath, "--root", repo}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("unexpected stderr: %q", errBuf.String())
	}
	wantOut := "DEFERRED: sample: ledger - claimed: FT-02\nplan-frontier: DRAFT STRUCTURE OK (1 Unit(s))\n"
	if out.String() != wantOut {
		t.Fatalf("stdout=%q want=%q", out.String(), wantOut)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", draftPath, "--repo", repo, "--json"}, &out, &errBuf)
	if code != ExitOK || errBuf.Len() != 0 {
		t.Fatalf("json exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if payload["schema"] != "ssotctl/v1" || payload["command"] != "plan frontier" || payload["ok"] != true {
		t.Fatalf("unexpected envelope: %v", payload)
	}
	deferred, _ := payload["deferred"].(map[string]any)
	if len(deferred) != 1 {
		t.Fatalf("expected deferred sample entry: %v", payload)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("expected exit 2 when neither flag given (checks flag reset), got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", draftPath, "--plan", "42", "--root", repo}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("expected exit 2 when both flags given, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", filepath.Join(repo, "missing.md"), "--root", repo}, &out, &errBuf)
	if code != ExitError || !strings.HasPrefix(out.String(), "plan-frontier: ERROR (") {
		t.Fatalf("expected ERROR exit 2, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", filepath.Join(repo, "missing.md"), "--root", repo, "--json"}, &out, &errBuf)
	if code != ExitError || errBuf.Len() != 0 {
		t.Fatalf("expected JSON exit 2 with empty stderr, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var errPayload map[string]any
	if err := json.Unmarshal(out.Bytes(), &errPayload); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if errPayload["ok"] != false || errPayload["error"] == "" {
		t.Fatalf("expected ok=false with error: %v", errPayload)
	}

	badDraft := filepath.Join(repo, "bad.md")
	if err := os.WriteFile(badDraft, []byte(strings.Replace(cliValidDraft, "`sample-module`", "`unknown`", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", badDraft, "--root", repo}, &out, &errBuf)
	if code != ExitViolations || !strings.Contains(out.String(), "VIOLATION: U-01: Modules must name existing modules") || !strings.Contains(out.String(), "plan-frontier: FAIL (1 violation(s))") {
		t.Fatalf("bad draft exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", badDraft, "--root", repo, "--json"}, &out, &errBuf)
	if code != ExitViolations {
		t.Fatalf("bad draft JSON exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	assertSingleReport(t, out.String(), "plan frontier", false)
}

func TestPlanFrontierLiveWithFakeGlabOnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim test")
	}
	repo, _ := newCLIPlanFixture(t)
	binDir := t.TempDir()
	fakeGlab := filepath.Join(binDir, "glab")
	issueJSON, err := json.Marshal(map[string]any{
		"iid":         10,
		"description": cliValidDraft,
		"labels":      []string{},
		"state":       "opened",
	})
	if err != nil {
		t.Fatal(err)
	}
	issueFile := filepath.Join(binDir, "issue10.json")
	if err := os.WriteFile(issueFile, issueJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
shift
if [ "$1" = "--paginate" ]; then shift; fi
case "$1" in
  "projects/42")
    printf '%s' '{"id":42,"default_branch":"master"}'
    ;;
  "projects/42/issues/10")
    cat "` + issueFile + `"
    ;;
  "projects/42/merge_requests/1")
    printf '{"iid":1,"state":"closed","source_project_id":42,"target_project_id":42}'
    ;;
  "projects/99/issues/10")
    echo "glab api failed" >&2
    exit 1
    ;;
  *)
    echo "unexpected $1" >&2
    exit 1
    ;;
esac
`
	if err := os.WriteFile(fakeGlab, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var out, errBuf bytes.Buffer
	code := Execute([]string{"plan", "frontier", "--plan", "10", "--project", "42", "--root", repo}, &out, &errBuf)
	if code != ExitOK || errBuf.Len() != 0 {
		t.Fatalf("live exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	want := "DEFERRED: sample: ledger - claimed: FT-02\nU-01\trunnable\tdependencies done and no live blocker\nplan-frontier: RUNNABLE U-01\n"
	if out.String() != want {
		t.Fatalf("stdout=%q want=%q", out.String(), want)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--plan", "10", "--project", "42", "--root", repo, "--json"}, &out, &errBuf)
	if code != ExitOK || errBuf.Len() != 0 {
		t.Fatalf("live json exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if payload["schema"] != "ssotctl/v1" || payload["command"] != "plan frontier" || payload["ok"] != true || payload["mode"] != "plan" {
		t.Fatalf("unexpected live json payload: %v", payload)
	}

	if err := os.WriteFile(filepath.Join(repo, "docs", ".ssot.json"), []byte(`{"gitlab_issue_status_labels":{"blocked":["work::halted"],"running":["work::active"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	issueJSON, err = json.Marshal(map[string]any{
		"iid":         10,
		"description": cliValidDraft,
		"labels":      []string{"work::active"},
		"state":       "opened",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(issueFile, issueJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--plan", "10", "--project", "42", "--root", repo}, &out, &errBuf)
	if code != ExitOK || errBuf.Len() != 0 {
		t.Fatalf("configured live exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	want = "DEFERRED: sample: ledger - claimed: FT-02\nU-01\trunning\tissue active\nplan-frontier: RUNNABLE none\n"
	if out.String() != want {
		t.Fatalf("configured stdout=%q want=%q", out.String(), want)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--plan", "10", "--project", "99", "--root", repo}, &out, &errBuf)
	if code != ExitError || !strings.HasPrefix(out.String(), "plan-frontier: ERROR (") {
		t.Fatalf("glab failure expected exit 2, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"plan", "frontier", "--draft-parent", filepath.Join(repo, "parent.md"), "--root", repo}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("subsequent draft after --plan failed (flag leak?): exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestPlanFrontierHelpDocumentsRawProjectPath(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := Execute([]string{"plan", "frontier", "--help"}, &out, &errBuf)
	if code != ExitOK || !strings.Contains(out.String(), "numeric ID or raw group/project path") || strings.Contains(out.String(), "URL-encoded path") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestPlanFrontierRunsGlabInResolvedRepo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim test")
	}
	repo, _ := newCLIPlanFixture(t)
	binDir := t.TempDir()
	issueFile := filepath.Join(binDir, "issue.json")
	issueJSON, err := json.Marshal(map[string]any{"iid": 10, "description": cliValidDraft, "labels": []string{}, "state": "opened"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(issueFile, issueJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	pwdFile := filepath.Join(binDir, "pwd")
	script := "#!/bin/sh\npwd > " + pwdFile + "\nshift\nif [ \"$1\" = \"--paginate\" ]; then shift; fi\ncase \"$1\" in\n  projects/:id) printf '%s' '{\"id\":42,\"default_branch\":\"master\"}' ;;\n  projects/:id/issues/10) cat " + issueFile + " ;;\n  projects/:id/merge_requests/1) printf '%s' '{\"iid\":1,\"state\":\"closed\",\"source_project_id\":42,\"target_project_id\":42}' ;;\n  *) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(binDir, "glab"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out, errBuf bytes.Buffer
	code := Execute([]string{"plan", "frontier", "--plan", "10", "--root", repo}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	pwd, err := os.ReadFile(pwdFile)
	if err != nil {
		t.Fatal(err)
	}
	resolvedRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(pwd)) != resolvedRepo {
		t.Fatalf("glab cwd=%q want=%q", pwd, resolvedRepo)
	}
}

func TestPlanFrontierPrintsDeferredBeforeLaterError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim test")
	}
	repo, _ := newCLIPlanFixture(t)
	binDir := t.TempDir()
	issueFile := filepath.Join(binDir, "issue.json")
	issueJSON, err := json.Marshal(map[string]any{"iid": 10, "description": cliValidDraft, "labels": []string{}, "state": "opened"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(issueFile, issueJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nshift\ncase \"$1\" in\n  projects/42) printf '%s' '{\"id\":42,\"default_branch\":\"master\"}' ;;\n  projects/42/issues/10) cat " + issueFile + " ;;\n  projects/42/merge_requests/1) echo 'simulated failure' >&2; exit 1 ;;\n  *) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(binDir, "glab"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out, errBuf bytes.Buffer
	code := Execute([]string{"plan", "frontier", "--plan", "10", "--project", "42", "--root", repo}, &out, &errBuf)
	wantPrefix := "DEFERRED: sample: ledger - claimed: FT-02\nplan-frontier: ERROR ("
	if code != ExitError || !strings.HasPrefix(out.String(), wantPrefix) {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestPlanFrontierRejectsInvalidPlanIID(t *testing.T) {
	repo, _ := newCLIPlanFixture(t)
	for _, value := range []string{"0", "-3", "abc"} {
		var out, errBuf bytes.Buffer
		args := []string{"plan", "frontier", "--plan", value, "--root", repo}
		code := Execute(args, &out, &errBuf)
		if code != ExitError || out.Len()+errBuf.Len() == 0 {
			t.Fatalf("plan=%s code=%d stdout=%q stderr=%q", value, code, out.String(), errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		code = Execute(append(args, "--json"), &out, &errBuf)
		if code != ExitError {
			t.Fatalf("plan=%s JSON code=%d stdout=%q stderr=%q", value, code, out.String(), errBuf.String())
		}
		assertSingleReport(t, out.String(), "plan frontier", false)
	}
}

func TestPlanFrontierConfigErrorsUseTextAndJSONContracts(t *testing.T) {
	repo, _ := newCLIPlanFixture(t)
	if err := os.WriteFile(filepath.Join(repo, "docs", ".ssot.json"), []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"plan", "frontier", "--plan", "10", "--project", "42", "--root", repo}
	var out, errBuf bytes.Buffer
	code := Execute(args, &out, &errBuf)
	if code != ExitError || !strings.HasPrefix(out.String(), "plan-frontier: ERROR (") || errBuf.Len() != 0 {
		t.Fatalf("text code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	code = Execute(append(args, "--json"), &out, &errBuf)
	if code != ExitError || errBuf.Len() != 0 {
		t.Fatalf("JSON code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	assertSingleReport(t, out.String(), "plan frontier", false)
}
