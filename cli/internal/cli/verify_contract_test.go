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

const cliFixtureRel = "docs/contracts/sample-module/sample-contract.md"

type cliFixture struct {
	t        *testing.T
	root     string
	contract string
	claimed  string
}

func newCLIFixture(t *testing.T) *cliFixture {
	t.Helper()
	root := t.TempDir()
	f := &cliFixture{
		t:        t,
		root:     root,
		contract: filepath.Join(root, filepath.FromSlash(cliFixtureRel)),
	}
	f.write(cliFixtureRel, `# 示例 L4 Contract

## 1. 契约边界

- **Contract slug**: `+"`sample`"+`
- **L3 module**: `+"`sample-module`"+`
- **Seams**: `+"`sample-module#read-view`"+`
- **Non-goals**: 不实现 `+"`peer-module`"+` 的写入面。
- **Implementation freedom**: 内部数据结构自由。

### 不变量与禁止漂移

- 读回与已提交结果一致。

## 2. 设计图

### 类图

`+"```mermaid"+`
classDiagram
    class View {
        <<seam>>
        +read() Result
    }
`+"```"+`

## 3. 验证账本

### FT

| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
`)
	f.write("docs/architecture/modules/sample-module.md", `# 示例模块

- **Carrier**: `+"`sample-module`"+`

## Ownership

| 类型 | 路径前缀 |
|---|---|
| owned | `+"`src/**`"+` |
| owned | `+"`pkg/sample/**`"+` |

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | external:caller | read-view | 当前读回 |
`)
	f.write("docs/user-story/US-0001-sample.md", "# US-0001 示例\n\n| AC ID | 场景类型 | 验收 |\n|---|---|---|\n| AC-01 | Path | 读回一致 |\n")
	f.write("src/sample/view.py", "class View:\n    def read(self):\n        return None\n")
	f.write("pkg/sample/test_sample.py", "# @covers(sample/FT-01)\ndef test_full_mock_e2e():\n    actual = 1\n    assert actual == 1\n")
	return f
}

func (f *cliFixture) write(rel, body string) string {
	f.t.Helper()
	full := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", rel, err)
	}
	return full
}

func (f *cliFixture) read(rel string) string {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func (f *cliFixture) rewrite(oldStr, newStr string) {
	f.t.Helper()
	body := f.read(cliFixtureRel)
	if !strings.Contains(body, oldStr) {
		f.t.Fatalf("contract does not contain %q", oldStr)
	}
	f.write(cliFixtureRel, strings.Replace(body, oldStr, newStr, 1))
}

func (f *cliFixture) unclaim() {
	f.t.Helper()
	f.write("pkg/sample/test_sample.py", strings.ReplaceAll(f.read("pkg/sample/test_sample.py"), "# @covers(sample/FT-01)\n", ""))
	if f.claimed != "" {
		_ = os.Remove(f.claimed)
		f.claimed = ""
	}
}

func (f *cliFixture) claim(rel, source string) {
	f.t.Helper()
	f.unclaim()
	marker := "#"
	ext := filepath.Ext(rel)
	if ext == ".go" || ext == ".rs" || ext == ".ts" || ext == ".tsx" || ext == ".js" {
		marker = "//"
	}
	f.claimed = f.write(rel, strings.ReplaceAll(source, "{covers}", marker+" @covers(sample/FT-01)"))
}

func (f *cliFixture) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Harness Test", "-c", "user.email=harness@example.invalid"}, args...)...)
	cmd.Dir = f.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *cliFixture) baseline() string {
	f.t.Helper()
	f.git("init", "-q", "-b", "master")
	f.git("add", ".")
	f.git("commit", "-qm", "fixture")
	return f.git("rev-parse", "HEAD")
}

type cliResult struct {
	code int
	out  string
	err  string
}

func runCLI(t *testing.T, args ...string) cliResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Execute(args, &out, &errBuf)
	return cliResult{code: code, out: out.String(), err: errBuf.String()}
}

func assertSingleReport(t *testing.T, raw, wantCommand string, wantOK bool) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(raw))
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		t.Fatalf("invalid json report: %v\n%s", err, raw)
	}
	if dec.More() {
		t.Fatalf("trailing json data after report: %s", raw)
	}
	if payload["schema"] != "ssotctl/v1" || payload["command"] != wantCommand {
		t.Fatalf("unexpected envelope: %v", payload)
	}
	if ok, _ := payload["ok"].(bool); ok != wantOK {
		t.Fatalf("report ok=%v, want %v: %v", payload["ok"], wantOK, payload)
	}
	return payload
}

func TestVerifyContractCurrentPassAndFlagErrors(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel
	res := runCLI(t, "verify", "contract", "--root", fx.root, contractArg)
	if res.code != 0 || !strings.Contains(res.out, "verify-contract: PASS (1 Contract(s), 0 unclaimed or unready FT/PBT row(s))") {
		t.Fatalf("res=%+v", res)
	}

	for _, badArgs := range [][]string{
		{"--all", contractArg},
		{"--all", "--against", "HEAD"},
		{contractArg, "--against", "HEAD"},
	} {
		r := runCLI(t, append([]string{"verify", "contract", "--root", fx.root}, badArgs...)...)
		if r.code != 2 || !strings.Contains(r.out, "verify-contract:") {
			t.Fatalf("args=%v res=%+v", badArgs, r)
		}
		jsonArgs := append([]string{"verify", "contract", "--root", fx.root, "--json"}, badArgs...)
		r = runCLI(t, jsonArgs...)
		if r.code != ExitError {
			t.Fatalf("JSON args=%v res=%+v", badArgs, r)
		}
		assertSingleReport(t, r.out, "verify contract", false)
	}

	r := runCLI(t, "verify", "contract", "--root", fx.root, "--json", contractArg)
	payload := assertSingleReport(t, r.out, "verify contract", true)
	if payload["violations"] == nil {
		t.Fatalf("missing violations: %v", payload)
	}
}

func TestVerifyContractAgainstGraphScopeAndAudit(t *testing.T) {
	fx := newCLIFixture(t)
	base := fx.baseline()
	fx.rewrite("Reject: 错代际", "Reject: 读回过期订单版本")
	res := runCLI(t, "verify", "contract", "--root", fx.root, "--against", base)
	if res.code != 0 || !strings.Contains(res.out, "verify-contract: GRAPH SCOPE PASS; semantic acceptance and executable design proof UNVERIFIED") {
		t.Fatalf("expected GRAPH SCOPE PASS, res=%+v", res)
	}
	res = runCLI(t, "verify", "contract", "--root", fx.root, "--json", "--against", base)
	if res.code != ExitOK {
		t.Fatalf("expected JSON GRAPH SCOPE PASS, res=%+v", res)
	}
	assertSingleReport(t, res.out, "verify contract", true)

	fx.rewrite("sample-module#read-view", "sample/C-01")
	res = runCLI(t, "verify", "contract", "--root", fx.root, "--against", base)
	if res.code != 1 || !strings.Contains(res.out, "VIOLATION: ") || !strings.Contains(res.out, "verify-contract: GRAPH SCOPE FAIL; semantic acceptance and executable design proof UNVERIFIED") {
		t.Fatalf("expected GRAPH SCOPE FAIL, res=%+v", res)
	}

	res = runCLI(t, "verify", "contract", "--root", fx.root, "--json", "--against", base)
	if res.code != 1 {
		t.Fatalf("expected exit 1, res=%+v", res)
	}
	assertSingleReport(t, res.out, "verify contract", false)

	res = runCLI(t, "verify", "contract", "--root", fx.root, "--all")
	if res.code != 1 || !strings.Contains(res.out, "VIOLATION: ") || !strings.Contains(res.out, "verify-contract: FAIL (") {
		t.Fatalf("audit should report contract design violations, res=%+v", res)
	}
}

func TestStrictContractLandingPolicy(t *testing.T) {
	const cfg = "docs/.ssot.json"
	const missing = "sample/FT-01: no @covers(sample/FT-01) claim"
	t.Run("full audit classifies missing claims, stale exceptions and hollow tests", func(t *testing.T) {
		fx := newCLIFixture(t)
		audit := func() cliResult { return runCLI(t, "verify", "contract", "--root", fx.root, "--all") }
		fx.unclaim()
		fx.write(cfg, `{"legacy_unclaimed_allowlist":[]}`)
		if res := audit(); res.code != ExitViolations || !strings.Contains(res.out, "VIOLATION: "+missing) {
			t.Fatalf("unlisted missing claim must fail: %+v", res)
		}
		fx.write(cfg, `{"legacy_unclaimed_allowlist":["sample/FT-01"]}`)
		if res := audit(); res.code != ExitOK || !strings.Contains(res.out, "WARNING: "+missing) {
			t.Fatalf("listed missing claim must warn: %+v", res)
		}
		fx.claim("pkg/sample/test_hollow.py", "{covers}\ndef test_hollow():\n    assert True\n")
		if res := audit(); res.code != ExitViolations || !strings.Contains(res.out, "sample/FT-01: stale") || !strings.Contains(res.out, "VIOLATION: sample/FT-01: landing symbol test_hollow is hollow") {
			t.Fatalf("allowlist must not hide an existing hollow claim: %+v", res)
		}
	})

	t.Run("production change only inherits listed unclaimed rows", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.unclaim()
		base := fx.baseline()
		fx.write("src/sample/view.py", strings.Replace(fx.read("src/sample/view.py"), "return None", "return 42", 1))
		check := func() cliResult { return runCLI(t, "verify", "contract", "--root", fx.root, "--against", base) }
		fx.write(cfg, `{"legacy_unclaimed_allowlist":[]}`)
		if res := check(); res.code != ExitViolations || !strings.Contains(res.out, missing) {
			t.Fatalf("unlisted inherited row must fail on a production change: %+v", res)
		}
		fx.write(cfg, `{"legacy_unclaimed_allowlist":["sample/FT-01"]}`)
		if res := check(); res.code != ExitOK {
			t.Fatalf("listed inherited row must pass: %+v", res)
		}
	})
}

func TestVerifyContractDesignRulesAndWarnings(t *testing.T) {
	t.Run("uncovered seam class fails", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.rewrite("View; US-", "Missing; US-")
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 1 || !strings.Contains(res.out, "uncovered <<seam>>") {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("sequence diagram branch coverage is enforced", func(t *testing.T) {
		fx := newCLIFixture(t)
		seq := "\n### 时序图\n\n```mermaid\nsequenceDiagram\n    participant A\n    participant B\n    alt stock unavailable\n        A->>B: reject\n    end\n```\n"
		fx.rewrite("## 3. 验证账本", seq+"\n## 3. 验证账本")
		fx.rewrite("FT-01 | View;", "FT-01 | View; alt: stock status unknown;")
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 1 || !strings.Contains(res.out, `uncovered sequenceDiagram alt branch "stock unavailable"`) {
			t.Fatalf("res=%+v", res)
		}
		fx.rewrite("FT-01 | View; alt: stock status unknown;", "FT-01 | View; alt: stock unavailable;")
		res = runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 0 {
			t.Fatalf("expected pass after branch anchored, res=%+v", res)
		}
	})

	t.Run("explicit contract path reports unclaimed row warnings and count", func(t *testing.T) {
		fx := newCLIFixture(t)
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if !strings.Contains(res.out, "0 unclaimed or unready FT/PBT row(s)") {
			t.Fatalf("res=%+v", res)
		}
		fx.unclaim()
		res = runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 0 ||
			!strings.Contains(res.out, "WARNING: sample/FT-01: no @covers(sample/FT-01) claim in any test source") ||
			!strings.Contains(res.out, "1 unclaimed or unready FT/PBT row(s)") {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("audit all surfaces hollow and skipped landings as warnings", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.claim("pkg/sample/test_hollow.py", "{covers}\ndef test_hollow():\n    assert True\n")
		res := runCLI(t, "verify", "contract", "--root", fx.root, "--all")
		if res.code != 0 || !strings.Contains(res.out, "WARNING: sample/FT-01: landing symbol test_hollow is hollow (no assertion can fail): pkg/sample/test_hollow.py") {
			t.Fatalf("res=%+v", res)
		}
		fx.claim("pkg/sample/test_skipped.py", "{covers}\n@pytest.mark.skip\ndef test_skipped():\n    assert actual == 1\n")
		res = runCLI(t, "verify", "contract", "--root", fx.root, "--all")
		if res.code != 0 || !strings.Contains(res.out, "WARNING: sample/FT-01: landing symbol test_skipped is skipped (unconditional skip): pkg/sample/test_skipped.py") {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("forbidden source packages er diagram and retired ledger forms fail", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.rewrite("- **L3 module**: `sample-module`", "- **L3 module**: `sample-module`\n- **Source packages**: `src/sample`")
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != ExitViolations || !strings.Contains(res.out, "Source packages metadata is forbidden") {
			t.Fatalf("res=%+v", res)
		}
		fx.rewrite("- **L3 module**: `sample-module`\n- **Source packages**: `src/sample`", "- **L3 module**: `sample-module`")
		fx.rewrite("## 3. 验证账本", "### 存储模型\n\n```mermaid\nerDiagram\n    T {\n        int id\n    }\n```\n\n## 3. 验证账本")
		res = runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if !strings.Contains(res.out, "存储模型 and erDiagram are forbidden") || res.code != ExitViolations {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("legacy E2E ledger subsection and physical Test column are rejected", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.rewrite("### FT", "### E2E\n\n| ID | 覆盖 | Given / When / Then |\n|---|---|---|\n| E2E-01 | US-0001/AC-01 | 给定输入，提交后读回一致 |\n\n### FT")
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != ExitViolations || !strings.Contains(res.out, "### E2E ledger subsection is forbidden") || !strings.Contains(res.out, "E2E rows are forbidden in the ledger") {
			t.Fatalf("res=%+v", res)
		}
		fx.rewrite("| ID | Seam 与上游锚点 | 规则与防线 |\n|---|---|---|\n| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |",
			"| ID | Seam 与上游锚点 | 规则与防线 | Test |\n|---|---|---|---|\n| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 | `pkg/sample/test_sample.py :: test_full_mock_e2e` |")
		res = runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != ExitViolations || !strings.Contains(res.out, "ledger tables must not carry a physical Test column") {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("empty header text fails", func(t *testing.T) {
		for _, tc := range []struct{ label, value string }{
			{"Non-goals", ""},
			{"Non-goals", "-"},
			{"Implementation freedom", ""},
		} {
			fx := newCLIFixture(t)
			var original string
			for _, line := range strings.Split(fx.read(cliFixtureRel), "\n") {
				if strings.HasPrefix(line, "- **"+tc.label+"**:") {
					original = line
					break
				}
			}
			fx.rewrite(original, strings.TrimRight("- **"+tc.label+"**: "+tc.value, " "))
			res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
			if res.code != 1 || !strings.Contains(res.out, tc.label+" must not be empty") {
				t.Fatalf("%s %q res=%+v", tc.label, tc.value, res)
			}
		}
	})
}

func TestVerifyContractLandingPrefixes(t *testing.T) {
	t.Run("landing outside declared prefixes and claim outside prefixes fail", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.write("docs/architecture/modules/sample-module.md", `# 示例模块

- **Carrier**: `+"`sample-module`"+`

## Ownership

| 类别 | 前缀 | 说明 |
|---|---|---|
| owned | `+"`src/**`"+` | 生产 |

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | external:caller | read-view | 当前读回 |
`)
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != ExitViolations || !strings.Contains(res.out, "sample: landing pkg/sample/test_sample.py outside module owned/shared prefixes") {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("ownership root derives allowed landings", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.write("docs/architecture/ownership.md", "# Ownership\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n| order-service | `services/orders` | Orders |\n| inventory-service | `services/inventory` | Inventory |\n\n## 承载登记表\n\n| Carrier | Context | Capability | Runtime | Backing Components | External Providers |\n|---|---|---|---|---|---|\n| sample-module | sample | - | order-service | none | none |\n| peer-module | peer | - | inventory-service | none | none |\n")
		fx.write("docs/architecture/modules/sample-module.md", "# 示例模块\n\n- **Carrier**: `sample-module`\n\n## Ownership\n\n- **Owns**: 示例\n\n## Seams\n\n| Direction | Peer carrier | Seam | Value / Fact |\n|---|---|---|---|\n| produces | external:caller | read-view | 当前读回 |\n| consumes | peer-module | read-peer | peer-module#peer-view |\n")
		source := "{covers}\ndef test_full_mock_e2e():\n    actual = 1\n    assert actual == 1\n"
		fx.claim("services/orders/internal/sample/view_test.py", source)
		if res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel); res.code != 0 {
			t.Fatalf("order-service landing should pass: %+v", res)
		}
		fx.claim("services/inventory/internal/peer/peer_test.py", source)
		if res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel); res.code != 0 {
			t.Fatalf("inventory-service landing should pass: %+v", res)
		}
		fx.claim("services/unowned/other_test.py", source)
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != ExitViolations || !strings.Contains(res.out, "sample: landing services/unowned/other_test.py outside module owned/shared prefixes") {
			t.Fatalf("res=%+v", res)
		}
	})
}

func TestVerifyContractASTSymbolChecks(t *testing.T) {
	t.Run("TS comment-only symbol is missing while real test decl is clean", func(t *testing.T) {
		fx := newCLIFixture(t)
		fx.write("pkg/sample/comment_only.test.ts", "// @covers(sample/FT-01)\nit('real_case', () => { expect(actual).toBe(1); });\n// it('ghost_case', () => { expect(actual).toBe(1); });\n")
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 0 || strings.Contains(res.out, "WARNING:") {
			t.Fatalf("real_case TS test should pass design verify cleanly, res=%+v", res)
		}
	})

	t.Run("missing ast-grep passes Go contract and returns NOT_RUN exit 2 on TS", func(t *testing.T) {
		t.Setenv("AST_GREP_BIN", "/nonexistent/sg")
		fx := newCLIFixture(t)
		fx.claim("pkg/sample/go_ok_test.go", "package sample\nimport \"testing\"\n{covers}\nfunc TestGoOK(t *testing.T) {\n\tif 1+1 != 2 { t.Fatal(\"bad\") }\n}\n")
		res := runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 0 {
			t.Fatalf("Go contract should pass without ast-grep, res=%+v", res)
		}

		fx.claim("pkg/sample/ts_need.test.ts", "{covers}\nit('ts_case', () => { expect(actual).toBe(1); });\n")
		res = runCLI(t, "verify", "contract", "--root", fx.root, cliFixtureRel)
		if res.code != 2 || !strings.Contains(res.err, "NOT_RUN: ") {
			t.Fatalf("TS contract should exit 2 NOT_RUN, res=%+v", res)
		}
		res = runCLI(t, "verify", "contract", "--root", fx.root, "--json", cliFixtureRel)
		if res.code != 2 {
			t.Fatalf("TS --json should exit 2, res=%+v", res)
		}
		payload := assertSingleReport(t, res.out, "verify contract", false)
		notRun, _ := payload["not_run"].([]any)
		if len(notRun) == 0 || !strings.Contains(notRun[0].(string), "NOT_RUN: ") {
			t.Fatalf("missing not_run in json report: %v", payload)
		}
	})
}

func TestRepeatedExecuteHasZeroFlagLeakage(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel

	if res := runCLI(t, "verify", "contract", "--root", fx.root, "--all"); res.code != 0 || !strings.Contains(res.out, "verify-contract: AUDIT (") {
		t.Fatalf("--all invocation failed: %+v", res)
	}
	if res := runCLI(t, "verify", "contract", "--root", fx.root, contractArg); res.code != 0 || !strings.Contains(res.out, "verify-contract: PASS (1 Contract(s), 0 unclaimed or unready FT/PBT row(s))") {
		t.Fatalf("--all flag leaked into explicit path invocation: %+v", res)
	}
	if res := runCLI(t, "readiness", "--root", fx.root, "--check", "FT-01", "--verify-implementation", contractArg); res.code != 0 {
		t.Fatalf("readiness invocation failed: %+v", res)
	}
	if res := runCLI(t, "readiness", "--root", fx.root, contractArg); res.code != 0 {
		t.Fatalf("--check/--verify-implementation leaked across invocations: %+v", res)
	}
}

func TestVerifyContractNormalizesCRLF(t *testing.T) {
	fx := newCLIFixture(t)
	args := []string{"verify", "contract", "--root", fx.root, fx.contract}
	before := runCLI(t, args...)
	raw, err := os.ReadFile(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fx.contract, bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	after := runCLI(t, args...)
	if before.code != ExitOK || after != before {
		t.Fatalf("LF=%+v CRLF=%+v", before, after)
	}
}

func TestVerifyContractRejectsInvalidUTF8(t *testing.T) {
	fx := newCLIFixture(t)
	if err := os.WriteFile(fx.contract, []byte{0xff}, 0o644); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t, "verify", "contract", "--root", fx.root, fx.contract)
	if res.code != ExitError || !strings.Contains(res.err, fx.contract+": invalid UTF-8 byte sequence") {
		t.Fatalf("res=%+v", res)
	}
}

func TestVerifyContractDoesNotReadOutsideExplicitPath(t *testing.T) {
	fx := newCLIFixture(t)
	outside := filepath.Join(t.TempDir(), "outside-contract.md")
	body := strings.Replace(fx.read(cliFixtureRel), "`sample`", "`outside`", 1)
	if err := os.WriteFile(outside, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t, "verify", "contract", "--root", fx.root, outside)
	if res.code != ExitViolations || strings.Count(res.out, "VIOLATION: ") != 1 || !strings.Contains(res.out, "contract must exist below docs/contracts") {
		t.Fatalf("res=%+v", res)
	}
	if strings.Contains(res.out, "WARNING: outside/") {
		t.Fatalf("outside contract was read by landing checks: %+v", res)
	}
}

func TestVerifyContractEnvironmentErrorsTextAndJSON(t *testing.T) {
	fx := newCLIFixture(t)
	fx.baseline()
	missingRepo := filepath.Join(fx.root, "missing-repo")
	for _, args := range [][]string{
		{"verify", "contract", "--repo", missingRepo},
		{"verify", "contract", "--root", fx.root, "--against", "no-such-ref"},
	} {
		res := runCLI(t, args...)
		if res.code != ExitError || res.err == "" {
			t.Fatalf("text args=%v res=%+v", args, res)
		}
		jsonArgs := append(append([]string{}, args...), "--json")
		res = runCLI(t, jsonArgs...)
		if res.code != ExitError {
			t.Fatalf("JSON args=%v res=%+v", args, res)
		}
		payload := assertSingleReport(t, res.out, "verify contract", false)
		if payload["error"] == "" {
			t.Fatalf("missing error payload: %v", payload)
		}
	}
}
