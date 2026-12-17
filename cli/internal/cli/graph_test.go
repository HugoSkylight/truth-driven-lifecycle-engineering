package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupGraphFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/architecture/ownership.md", "# 归属\n\n## 组件表\n\n| Component | Type |\n|---|---|\n| postgresql | database |\n\n## 承载登记表\n\n| Carrier | Context | Capability | Runtime | Backing Components | External Providers |\n|---|---|---|---|---|---|\n| sample-module | sample | none | sample-service | `postgresql:sample__*` | `external:caller` |\n")
	write("docs/contracts/sample-module/sample-contract.md", "# 示例\n\n## 1. 契约边界\n\n- **Contract slug**: `sample`\n- **L3 module**: `sample-module`\n- **Seams**: `sample-module#read-view`\n\n## 3. 验证账本\n\n### FT\n\n| ID | Seam 与上游锚点 | 规则与防线 |\n|---|---|---|\n| FT-01 | View; sample-module#read-view; US-0001/AC-01 | 拒绝错代际；Reject: 错代际 |\n")
	write("docs/architecture/modules/sample-module.md", "# 示例模块\n\n- **Carrier**: `sample-module`\n\n## Seams\n\n| Direction | Peer carrier | Seam | Value / Fact |\n|---|---|---|---|\n| produces | external:caller | read-view | 当前读回 |\n")
	write("docs/user-story/US-0001-sample.md", "# US-0001 示例\n\n| AC ID | 场景类型 | 验收 |\n|---|---|---|\n| AC-01 | Path | 读回一致 |\n")
	return root
}

func TestGraphCLISummaryGapsJSONOutGlobalJSONAndFlagReset(t *testing.T) {
	root := setupGraphFixture(t)

	var out, errBuf bytes.Buffer
	if code := Execute([]string{"graph", "--root", root}, &out, &errBuf); code != ExitOK {
		t.Fatalf("default summary rc=%d stderr=%q", code, errBuf.String())
	}
	if want := "nodes=7 edges=10\nac=1 con=1 ctx=1 mod=1 seam=1 test=1 us=1\n"; out.String() != want {
		t.Fatalf("default summary=%q, want %q", out.String(), want)
	}

	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--repo", root, "--json"}, &out, &errBuf); code != ExitOK {
		t.Fatalf("--json rc=%d stderr=%q", code, errBuf.String())
	}
	var full map[string]any
	if err := json.Unmarshal(out.Bytes(), &full); err != nil {
		t.Fatalf("--json invalid json: %v\n%s", err, out.String())
	}
	if _, wrapped := full["schema"]; wrapped {
		t.Fatalf("--json must not double-wrap graph output with schema envelope")
	}
	for _, key := range []string{"V", "C", "DOC", "FILE", "T2", "RAW", "gaps"} {
		if _, ok := full[key]; !ok {
			t.Fatalf("--json missing key %q", key)
		}
	}

	jsonFile := filepath.Join(root, "out.json")
	notesFile := filepath.Join(root, "notes.json")
	if err := os.WriteFile(notesFile, []byte(`{"con:sample":{"tech":"note"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--root", root, "--json-out", jsonFile, "--annotate", notesFile}, &out, &errBuf); code != ExitOK {
		t.Fatalf("--json-out rc=%d stderr=%q", code, errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty stdout for --json-out alone, got %q", out.String())
	}
	raw, err := os.ReadFile(jsonFile)
	if err != nil {
		t.Fatal(err)
	}
	var written map[string]any
	if err := json.Unmarshal(raw, &written); err != nil {
		t.Fatal(err)
	}
	if _, hasNote := written["NOTE"]; !hasNote {
		t.Fatalf("--annotate did not populate NOTE in --json-out")
	}

	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--root", root, "--gaps"}, &out, &errBuf); code != ExitOK {
		t.Fatalf("--gaps rc=%d stderr=%q", code, errBuf.String())
	}
	var gaps map[string]any
	if err := json.Unmarshal(out.Bytes(), &gaps); err != nil {
		t.Fatalf("--gaps invalid json: %v", err)
	}
	if gaps["ac"] != float64(1) || gaps["coveredAC"] != float64(1) {
		t.Fatalf("unexpected gaps: %v", gaps)
	}

	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--root", root, "--annotate-stale", notesFile}, &out, &errBuf); code != ExitOK {
		t.Fatalf("--annotate-stale rc=%d stderr=%q", code, errBuf.String())
	}
	var stale map[string]any
	if err := json.Unmarshal(out.Bytes(), &stale); err != nil {
		t.Fatal(err)
	}
	if _, ok := stale["hashes"]; !ok {
		t.Fatalf("missing hashes in --annotate-stale output")
	}

	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--root", root}, &out, &errBuf); code != ExitOK {
		t.Fatalf("flag reset summary rc=%d stderr=%q", code, errBuf.String())
	}
	if strings.HasPrefix(strings.TrimSpace(out.String()), "{") {
		t.Fatalf("stale flags leaked into subsequent Execute call: %q", out.String())
	}
}

func TestGraphCLIHTMLMissingAndPresentMermaid(t *testing.T) {
	root := setupGraphFixture(t)
	htmlOut := filepath.Join(root, "explorer.html")

	var out, errBuf bytes.Buffer
	code := Execute([]string{"graph", "--root", root, "--html", htmlOut}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("expected exit 2 when mermaid missing, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "Mermaid bundle missing; run pnpm install" {
		t.Fatalf("unexpected missing mermaid message: stdout=%q stderr=%q", out.String(), errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr on missing mermaid, got %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--root", root, "--html", htmlOut, "--json"}, &out, &errBuf); code != ExitError {
		t.Fatalf("missing mermaid json exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("missing mermaid json stderr=%q", errBuf.String())
	}
	requireErrorReport(t, out.Bytes(), "graph")

	mermaidPath := filepath.Join(root, "node_modules/mermaid/dist/mermaid.min.js")
	if err := os.MkdirAll(filepath.Dir(mermaidPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mermaidPath, []byte("window.mermaid = {v:1};\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"graph", "--root", root, "--html", htmlOut}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0 with mermaid present, got %d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	raw, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	if strings.Contains(html, "__MERMAID_JS__") || strings.Contains(html, "__SSOT_GRAPH_DATA__") {
		t.Fatalf("unreplaced placeholders in HTML output")
	}
	if !strings.Contains(html, "window.mermaid = {v:1};") || !strings.Contains(html, `"con:sample"`) {
		t.Fatalf("HTML missing mermaid or embedded graph payload")
	}
}

func TestGraphRegistryErrorsAffectSummaryAndExit(t *testing.T) {
	root := setupGraphFixture(t)
	registry := filepath.Join(root, "docs", "architecture", "ownership.md")
	raw, err := os.ReadFile(registry)
	if err != nil {
		t.Fatal(err)
	}
	row := "| sample-module | sample | none | sample-service | `postgresql:sample__*` | `external:caller` |\n"
	if err := os.WriteFile(registry, append(raw, []byte(row)...), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := Execute([]string{"graph", "--root", root, "--summary"}, &out, &errBuf); code != ExitViolations {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "registry_errors=2") {
		t.Fatalf("stdout=%q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Execute([]string{"graph", "--root", root, "--json"}, &out, &errBuf); code != ExitViolations {
		t.Fatalf("json exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var payload struct {
		C struct {
			Errors []string `json:"errors"`
		} `json:"C"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.C.Errors) != 2 || !strings.Contains(strings.Join(payload.C.Errors, "\n"), "duplicate carrier") {
		t.Fatalf("payload=%s", out.String())
	}
}

func TestGraphRejectsNullAnnotationDocuments(t *testing.T) {
	root := setupGraphFixture(t)
	notes := filepath.Join(root, "notes.json")
	if err := os.WriteFile(notes, []byte("null\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--annotate", "--annotate-stale"} {
		var out, errBuf bytes.Buffer
		if code := Execute([]string{"graph", "--root", root, flag, notes}, &out, &errBuf); code != ExitError {
			t.Fatalf("%s exit=%d stdout=%q stderr=%q", flag, code, out.String(), errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "JSON object") {
			t.Fatalf("%s stderr=%q", flag, errBuf.String())
		}
	}
}

func TestGraphInputErrorsExitTwo(t *testing.T) {
	root := setupGraphFixture(t)
	notes := filepath.Join(root, "bad-notes.json")
	if err := os.WriteFile(notes, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing-annotations.json")
	for name, args := range map[string][]string{
		"malformed-annotations":  {"graph", "--root", root, "--annotate", notes},
		"missing-annotate":       {"graph", "--root", root, "--annotate", missing},
		"missing-annotate-stale": {"graph", "--root", root, "--annotate-stale", missing},
		"bad-root":               {"graph", "--root", filepath.Join(root, "missing")},
	} {
		t.Run(name, func(t *testing.T) {
			var textOut, textErr bytes.Buffer
			if code := Execute(args, &textOut, &textErr); code != ExitError {
				t.Fatalf("text exit=%d stdout=%q stderr=%q", code, textOut.String(), textErr.String())
			}
			jsonArgs := append(append([]string(nil), args...), "--json")
			var jsonOut, jsonErr bytes.Buffer
			if code := Execute(jsonArgs, &jsonOut, &jsonErr); code != ExitError {
				t.Fatalf("json exit=%d stdout=%q stderr=%q", code, jsonOut.String(), jsonErr.String())
			}
			if jsonErr.Len() != 0 {
				t.Fatalf("json stderr=%q", jsonErr.String())
			}
			rep := requireErrorReport(t, jsonOut.Bytes(), "graph")
			if strings.HasPrefix(name, "missing-") && (!strings.Contains(textErr.String(), missing) || !strings.Contains(rep.Error, missing)) {
				t.Fatalf("missing path not reported: text stderr=%q report=%+v", textErr.String(), rep)
			}
		})
	}
}
