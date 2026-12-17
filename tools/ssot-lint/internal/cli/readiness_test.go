package cli

import (
	"strings"
	"testing"
)

func TestReadinessCurrentContractAndMainExitCodes(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel
	res := runCLI(t, "readiness", "--root", fx.root, contractArg)
	if res.code != 0 || !strings.Contains(res.out, "check-readiness: OK") ||
		!strings.Contains(res.out, "docs/contracts/sample-module/sample-contract.md: 1 ledger test(s)") {
		t.Fatalf("res=%+v", res)
	}
	res = runCLI(t, "readiness", "--root", fx.root, "--json", contractArg)
	if res.code != ExitOK {
		t.Fatalf("readiness JSON PASS res=%+v", res)
	}
	assertSingleReport(t, res.out, "readiness", true)

	fx.rewrite("View; US-", "Missing; US-")
	res = runCLI(t, "readiness", "--root", fx.root, contractArg)
	if res.code != 1 || !strings.Contains(res.err, "VIOLATION: ") ||
		!strings.Contains(res.err, "uncovered <<seam>>") ||
		!strings.Contains(res.err, "check-readiness: ") {
		t.Fatalf("res=%+v", res)
	}
}

func TestReadinessUnclaimedRowIsNotDesignGapAndLegacyShapesRejected(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel
	fx.unclaim()
	if res := runCLI(t, "readiness", "--root", fx.root, contractArg); res.code != 0 {
		t.Fatalf("unclaimed row is not a design gap, res=%+v", res)
	}

	fx.rewrite("### FT", "### E2E\n\n| ID | 覆盖 | Given / When / Then |\n|---|---|---|\n| E2E-01 | US-0001/AC-01 | 给定输入 |\n\n### FT")
	res := runCLI(t, "readiness", "--root", fx.root, contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "### E2E ledger subsection is forbidden") {
		t.Fatalf("res=%+v", res)
	}
	fx.rewrite("### E2E", "### X")
	fx.rewrite("| 规则与防线 |\n|---|---|---|", "| 规则与防线 | Test |\n|---|---|---|---|")
	res = runCLI(t, "readiness", "--root", fx.root, contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "physical Test column") {
		t.Fatalf("res=%+v", res)
	}
}

func TestReadinessCheckSelectorAndMissingPaths(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel
	res := runCLI(t, "readiness", "--root", fx.root, "--check", "FT-01", contractArg)
	if res.code != 0 {
		t.Fatalf("FT-01 selector should pass, res=%+v", res)
	}
	res = runCLI(t, "readiness", "--root", fx.root, "--check", "sample/FT-01,FT-02", contractArg)
	if res.code != 1 || !strings.Contains(res.err, "unknown scoped check FT-02") {
		t.Fatalf("unknown FT-02 selector should be violation, res=%+v", res)
	}
	res = runCLI(t, "readiness", "--root", fx.root, "--check", "FT-02..FT-01", contractArg)
	if res.code != ExitError {
		t.Fatalf("descending selector should be exit 2, res=%+v", res)
	}
	res = runCLI(t, "readiness", "--root", fx.root, "--check", "FT-02..FT-01", "--json", contractArg)
	if res.code != ExitError {
		t.Fatalf("descending selector JSON should be exit 2, res=%+v", res)
	}
	assertSingleReport(t, res.out, "readiness", false)

	fx.rewrite("Reject: 错代际", "Reject: ambiguous result at src/foo.go:42")
	res = runCLI(t, "readiness", "--root", fx.root, "--check", "FT-01", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "hardcoded source line reference src/foo.go:42") {
		t.Fatalf("hardcoded source line should fail selected row, res=%+v", res)
	}

	res = runCLI(t, "readiness", "--root", fx.root, "docs/contracts/sample-module/absent-contract.md")
	if res.code != 1 || !strings.Contains(res.err, "contract must exist below") {
		t.Fatalf("missing path should be violation not crash, res=%+v", res)
	}

	unmanagedRel := "docs/architecture/archive/sample-module/sample-contract.md"
	fx.write(unmanagedRel, fx.read(cliFixtureRel))
	res = runCLI(t, "readiness", "--root", fx.root, unmanagedRel)
	if res.code != ExitViolations || !strings.Contains(res.err, "contract must exist below docs/contracts") {
		t.Fatalf("unmanaged contract root should be rejected, res=%+v", res)
	}

	res = runCLI(t, "readiness", "--root", fx.root)
	if res.code != 2 {
		t.Fatalf("missing contracts should be usage error exit 2, res=%+v", res)
	}
	res = runCLI(t, "readiness", "--root", fx.root, "--json")
	if res.code != 2 {
		t.Fatalf("missing contracts --json should exit 2, res=%+v", res)
	}
	assertSingleReport(t, res.out, "readiness", false)
}

func TestReadinessVerifyImplementationClaimsAndStubs(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel

	fx.unclaim()
	res := runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != 1 || !strings.Contains(res.err, "no @covers(sample/FT-01) claim in any test source") {
		t.Fatalf("res=%+v", res)
	}

	fx.claim("pkg/sample/stub_test.py", "{covers}\ndef test_stub():\n    pass\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "is stub") {
		t.Fatalf("res=%+v", res)
	}

	fx.claim("pkg/sample/claim_test.py", "{covers}\ndef test_real():\n    actual = 1\n    assert actual == 1\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != 0 || !strings.Contains(res.out, "check-readiness: OK") {
		t.Fatalf("res=%+v", res)
	}
}

func TestReadinessVerifyImplementationReadsGoDeclarations(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel
	fx.claim("pkg/sample/sample.go", "package tests\n\n{covers}\nfunc Run() {\n\tprintln(1)\n}\n")
	res := runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "no @covers(sample/FT-01) claim in any test source") {
		t.Fatalf("non-test Go file should not be scanned for @covers, res=%+v", res)
	}
	fx.claim("pkg/sample/sample_test.go", "package tests\n\nimport \"testing\"\n\n{covers}\nfunc TestRun(t *testing.T) {\n\tif 1 != 1 {\n\t\tt.Fatal(\"mismatch\")\n\t}\n}\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != 0 {
		t.Fatalf("Go test decl should be ready, res=%+v", res)
	}
}

func TestReadinessVerifyImplementationRejectsHollowAndSkippedAcrossLanguages(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel

	fx.claim("pkg/sample/test_hollow.py", "{covers}\ndef test_hollow():\n    # assert 1 == 1\n    value = 1 + 1\n")
	res := runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "sample/FT-01: landing symbol test_hollow is hollow (no assertion can fail): pkg/sample/test_hollow.py") {
		t.Fatalf("py hollow res=%+v", res)
	}
	if res := runCLI(t, "readiness", "--root", fx.root, contractArg); res.code != 0 {
		t.Fatalf("hollow test is not a design gap, res=%+v", res)
	}

	for _, hollowBody := range []string{
		"\t_ = 1 + 1\n",
		"\tt.Log(\"ok\")\n",
		"\t// t.Fatalf(\"commented\")\n\t_ = 1\n",
	} {
		fx.claim("pkg/sample/hollow_test.go", "package tests\n\nimport \"testing\"\n\n{covers}\nfunc TestHollow(t *testing.T) {\n"+hollowBody+"}\n")
		res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
		if res.code != ExitViolations || !strings.Contains(res.err, "sample/FT-01: landing symbol TestHollow is hollow (no assertion can fail): pkg/sample/hollow_test.go") {
			t.Fatalf("go hollow %q res=%+v", hollowBody, res)
		}
	}

	fx.claim("pkg/sample/skip_test.go", "package tests\n\nimport \"testing\"\n\n{covers}\nfunc TestSkipped(t *testing.T) {\n\tt.Skip(\"later\")\n\tt.Fatalf(\"unreachable\")\n}\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "sample/FT-01: landing symbol TestSkipped is skipped (unconditional skip): pkg/sample/skip_test.go") {
		t.Fatalf("go skipped res=%+v", res)
	}

	for _, tc := range []struct{ body, extraDefs string }{
		{"\tif 1+1 != 2 {\n\t\tt.Fatalf(\"sum\")\n\t}\n", ""},
		{"\tassertSum(t, 2)\n", "\nfunc assertSum(t *testing.T, want int) { if got != want { t.Fatalf(\"sum\") } }\n"},
		{"\tt.Run(\"sub\", runSubtest)\n", "\nfunc runSubtest(t *testing.T) { if got != 1 { t.Fatalf(\"sub\") } }\n"},
	} {
		fx.claim("pkg/sample/real_test.go", "package tests\n\nimport \"testing\"\n\n{covers}\nfunc TestReal(t *testing.T) {\n"+tc.body+"}\n"+tc.extraDefs)
		res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
		if res.code != 0 {
			t.Fatalf("real Go body %q res=%+v", tc.body, res)
		}
	}

	fx.claim("pkg/sample/hollow.test.ts", "{covers}\nit(\"hollow_case\", () => {\n  // expect(actual).toBe(1);\n  const x = 1 + 1;\n});\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "sample/FT-01: landing symbol hollow_case is hollow (no assertion can fail): pkg/sample/hollow.test.ts") {
		t.Fatalf("ts hollow res=%+v", res)
	}
	fx.claim("pkg/sample/real.test.ts", "{covers}\nit(\"real_case\", () => {\n  expect(sum(1, 1)).toBe(2);\n});\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != 0 {
		t.Fatalf("ts real res=%+v", res)
	}
}

func TestReadinessVerifyImplementationCheckSelectorLimitsRowsAndSkipsTypeLock(t *testing.T) {
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel

	fx.rewrite("### PBT\n\n| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n",
		"### PBT\n\n| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n| PBT-02 | 读回与已提交结果一致 | input | read(input) == committed |\n")
	fx.rewrite("\n### PBT", "| FT-02 | View; US-0001/AC-01 | 未认领行；Reject: 无声明 |\n\n### PBT")
	fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\n# @covers(sample/PBT-02)\n@given(st.integers())\ndef test_pbt_ready(x):\n    assert x == x\n")

	res := runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", "--check", "FT-01", "--check", "PBT-02", contractArg)
	if res.code != 0 || !strings.Contains(res.out, "check-readiness: OK") {
		t.Fatalf("selected FT-01+PBT-02 should be ready, res=%+v", res)
	}

	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "FT-02: no @covers(sample/FT-02) claim in any test source") {
		t.Fatalf("full contract readiness must include unclaimed FT-02, res=%+v", res)
	}

	fx.write("src/sample/view.py", "def helper():\n    return None\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", "--check", "FT-01", "--check", "PBT-02", contractArg)
	if strings.Contains(res.err, "classDiagram class View is not a type declared") {
		t.Fatalf("selector must not trigger full-contract production type lock, res=%+v", res)
	}

	fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "@given(st.integers())\n", "", 1))
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", "--check", "PBT-02", contractArg)
	if res.code != ExitViolations || !strings.Contains(res.err, "PBT-02") || !strings.Contains(res.err, "not-property") {
		t.Fatalf("PBT-02 without @given should be not-property, res=%+v", res)
	}
}

func TestReadinessASTMissingAstGrepGoAndTS(t *testing.T) {
	t.Setenv("AST_GREP_BIN", "/nonexistent/sg")
	fx := newCLIFixture(t)
	contractArg := fx.root + "/" + cliFixtureRel

	fx.claim("pkg/sample/go_ok_test.go", "package sample\nimport \"testing\"\n{covers}\nfunc TestGoOK(t *testing.T) {\n\tif 1+1 != 2 { t.Fatal(\"bad\") }\n}\n")
	res := runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != 0 {
		t.Fatalf("Go readiness should pass without ast-grep, res=%+v", res)
	}

	fx.claim("pkg/sample/ts_need.test.ts", "{covers}\nit('ts_case', () => { expect(actual).toBe(1); });\n")
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", contractArg)
	if res.code != 2 || !strings.Contains(res.err, "NOT_RUN: ") {
		t.Fatalf("TS readiness should exit 2 NOT_RUN, res=%+v", res)
	}
	res = runCLI(t, "readiness", "--root", fx.root, "--verify-implementation", "--json", contractArg)
	if res.code != 2 {
		t.Fatalf("TS readiness --json should exit 2, res=%+v", res)
	}
	payload := assertSingleReport(t, res.out, "readiness", false)
	notRun, _ := payload["not_run"].([]any)
	if len(notRun) == 0 || !strings.Contains(notRun[0].(string), "NOT_RUN: ") {
		t.Fatalf("missing not_run in readiness json: %v", payload)
	}
}
