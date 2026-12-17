package l4

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

const (
	scopePendingPy = "{covers}\ndef test_pending():\n    pass\n"
	scopeFT01Row   = "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
)

func setContains(s map[string]struct{}, key string) bool {
	_, ok := s[key]
	return ok
}

func debtContains(s map[ClaimPair]struct{}, p, sym string) bool {
	_, ok := s[ClaimPair{Path: p, Symbol: sym}]
	return ok
}

func TestScopeDependencyAndAuthority(t *testing.T) {
	t.Run("source change selects referencing tests", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\nx = 1\n")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sortedSetKeys(calc.Authored()), []string{"sample/FT-01"}) {
			t.Fatalf("authored = %v, want [sample/FT-01]", sortedSetKeys(calc.Authored()))
		}
		if !setContains(calc.Selected(), "sample/FT-01") {
			t.Fatalf("expected sample/FT-01 in selected %v", sortedSetKeys(calc.Selected()))
		}
	})

	t.Run("production change requires its carrier checks", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		const rel = "src/sample/view.py"
		fx.write(rel, strings.Replace(fx.read(rel), "return None", "return 42", 1))
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, checks := range []map[string]struct{}{calc.Selected(), calc.Authored()} {
			if !slices.Equal(sortedSetKeys(checks), []string{"sample/FT-01"}) {
				t.Fatalf("checks for owned production change = %v, want [sample/FT-01]", sortedSetKeys(checks))
			}
		}
		issues, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{
			Texts: map[string]string{
				"pkg/sample/test_sample.py": "# @covers(sample/FT-01)\ndef test_full_mock_e2e():\n    pass\n",
			},
		})
		if err != nil || !containsSubstring(issues, "sample/FT-01: landing symbol test_full_mock_e2e is stub") {
			t.Fatalf("production change did not run carrier readiness: %v, %v", issues, err)
		}
	})

	t.Run("retired claim removal is design only", func(t *testing.T) {
		fx := newRepoFixture(t)
		const rel = "pkg/sample/test_sample.py"
		ledger := fx.read(fixtureRelContract)
		fx.write(fixtureRelContract, strings.Replace(ledger, scopeFT01Row, scopeFT01Row+"\n"+strings.Replace(scopeFT01Row, "FT-01", "FT-02", 1), 1))
		body := fx.read(rel)
		fx.write(rel, strings.Replace(body, "@covers(sample/FT-01)", "@covers(sample/FT-01, sample/FT-02)", 1))
		claimedBody := fx.read(rel)
		base := fx.baseline()
		fx.write(fixtureRelContract, ledger)
		fx.write(rel, body)
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		issues, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil || len(issues) != 0 {
			t.Fatalf("retirement with matching claim removal rejected: %v, %v", issues, err)
		}
		fx.write(rel, body+"\nx = 1\n")
		calc, err = CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		issues, err = VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil || !containsSubstring(issues, "must not delete base check") {
			t.Fatalf("retirement with source change should be rejected: %v, %v", issues, err)
		}
		for _, tc := range []struct {
			name string
			body string
		}{
			{name: "adding a retired claim", body: strings.Replace(claimedBody, "    def test_result(self):", "    # @covers(sample/FT-02)\n    def test_result(self):", 1)},
			{name: "migrating a retired claim", body: strings.Replace(body, "    def test_result(self):", "    # @covers(sample/FT-02)\n    def test_result(self):", 1)},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fx.write(rel, tc.body)
				calc, err := CalculateScope(fx.root, base, ScopeOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if !calc.MixedCodeDelivery {
					t.Fatalf("%s must not be treated as design-only", tc.name)
				}
			})
		}
	})

	t.Run("module change reaches contract tests", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		mod := fx.read("docs/architecture/modules/sample-module.md")
		fx.write("docs/architecture/modules/sample-module.md", strings.Replace(mod, "当前读回", "当前结果读回", 1))
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !setContains(calc.Selected(), "sample/FT-01") {
			t.Fatalf("expected sample/FT-01 selected, got %v", sortedSetKeys(calc.Selected()))
		}
		if v := AlignmentViolations(calc); len(v) != 0 {
			t.Fatalf("unexpected alignment violations: %v", v)
		}
	})

	t.Run("changed ledger row is authored", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.rewrite("Reject: 错代际", "Reject: 过期代际")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sortedSetKeys(calc.Authored()), []string{"sample/FT-01"}) {
			t.Fatalf("authored = %v", sortedSetKeys(calc.Authored()))
		}
	})

	t.Run("deleted contract rows are not selected as checks", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		if err := os.Remove(fx.contract); err != nil {
			t.Fatal(err)
		}
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for node := range calc.Selected() {
			if strings.HasPrefix(node, "sample/") {
				t.Fatalf("unexpected deleted sample check selected: %s", node)
			}
		}
	})

	t.Run("deleted ledger row is not a scoped check", func(t *testing.T) {
		fx := newRepoFixture(t)
		body := fx.read(fixtureRelContract)
		fx.write(fixtureRelContract, strings.Replace(body, scopeFT01Row, scopeFT01Row+"\n"+strings.Replace(scopeFT01Row, "FT-01", "FT-02", 1), 1))
		base := fx.baseline()
		fx.write(fixtureRelContract, body)
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if setContains(calc.Changed, "sample/FT-02") || setContains(calc.Selected(), "sample/FT-02") {
			t.Fatalf("deleted row FT-02 should not be selected: changed=%v selected=%v", sortedSetKeys(calc.Changed), sortedSetKeys(calc.Selected()))
		}
		errs, err := VerifyCalculated(fx.root, calc, "", VerifyCalculatedOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected clean verify, got %v, %v", errs, err)
		}
	})

	t.Run("deleted contract still selects surviving checks", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.baseline()
		testBody := fx.read("pkg/sample/test_sample.py")
		fx.write("pkg/sample/test_sample.py", strings.Replace(testBody, "@covers(sample/FT-01)", "@covers(sample/FT-01, survivor/FT-01)", 1))
		fx.write("docs/contracts/sample-module/survivor-contract.md", strings.Replace(fx.read(fixtureRelContract), "`sample`", "`survivor`", 1))
		fx.git("add", ".")
		fx.git("commit", "-qm", "survivor")
		base := fx.git("rev-parse", "HEAD")
		if err := os.Remove(fx.contract); err != nil {
			t.Fatal(err)
		}
		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\nx = 1\n")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !setContains(calc.Selected(), "survivor/FT-01") {
			t.Fatalf("expected survivor/FT-01 selected, got %v", sortedSetKeys(calc.Selected()))
		}
		for node := range calc.Selected() {
			if strings.HasPrefix(node, "sample/") {
				t.Fatalf("unexpected sample check selected: %s", node)
			}
		}
	})

	t.Run("journey domain and registry reach contract tests", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/user-journey/01-sample.md", "# UJ-01\n")
		fx.write("docs/user-story/US-0001-sample.md", fx.read("docs/user-story/US-0001-sample.md")+"\n## 2. 旅程锚点与切分类型\n\n| 切分类型 | 锚点 |\n|---|---|\n| `Path` | [`UJ-01`](../user-journey/01-sample.md) |\n")
		fx.write("docs/architecture/modules/sample-module.md", strings.Replace(fx.read("docs/architecture/modules/sample-module.md"), "- **Carrier**: `sample-module`", "- **Carrier**: `sample-module`\n- **Context**: `sample-context`", 1))
		fx.write("docs/domain/sample-context.md", "# Sample Context\n")
		fx.write("docs/architecture/ownership.md", "# 登记\n\n| Carrier | Context |\n|---|---|\n| sample-module | sample-context |\n")
		fx.write("docs/architecture/system-overview.md", "# 总览\n")
		base := fx.baseline()
		for _, rel := range []string{
			"docs/user-journey/01-sample.md",
			"docs/domain/sample-context.md",
			"docs/architecture/ownership.md",
			"docs/architecture/system-overview.md",
		} {
			fx.write(rel, fx.read(rel)+"\n补充。\n")
		}
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if v := AlignmentViolations(calc); len(v) != 0 {
			t.Fatalf("unexpected alignment violations: %v", v)
		}
		if !setContains(calc.Selected(), "sample/FT-01") {
			t.Fatalf("expected sample/FT-01 selected")
		}
	})

	t.Run("unlinked retired and deleted authority documents", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/domain/orphan.md", "# Orphan\n")
		fx.write("docs/domain/retired.md", "# Retired\n")
		fx.write("docs/domain/retired-context.md", "# Retired\n\n类别:**退役 Context**\n")
		base := fx.baseline()

		fx.write("docs/domain/orphan.md", "# Orphan\n\n改。\n")
		if err := os.Remove(filepath.Join(fx.root, "docs/domain/retired.md")); err != nil {
			t.Fatal(err)
		}
		fx.write("docs/domain/retired-context.md", "# Retired\n\n类别:**退役 Context**。已迁出。\n")

		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(AlignmentViolations(calc), []string{"docs/domain/orphan.md: no downstream ledger checks for changed authority"}) {
			t.Fatalf("alignment = %v", AlignmentViolations(calc))
		}
		if len(calc.Unresolved) != 0 {
			t.Fatalf("unresolved = %v", calc.Unresolved)
		}
	})

	t.Run("deleted document still referenced is rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/architecture/modules/sample-module.md", strings.Replace(fx.read("docs/architecture/modules/sample-module.md"), "- **Carrier**: `sample-module`", "- **Carrier**: `sample-module`\n- **Context**: `retired`", 1))
		fx.write("docs/domain/retired.md", "# Retired\n")
		base := fx.baseline()
		if err := os.Remove(filepath.Join(fx.root, "docs/domain/retired.md")); err != nil {
			t.Fatal(err)
		}
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calc.Unresolved, []string{"docs/domain/retired.md: removed authority is still referenced by carrier:sample-module"}) {
			t.Fatalf("unresolved = %v", calc.Unresolved)
		}
		if !setContains(calc.Selected(), "sample/FT-01") {
			t.Fatalf("expected sample/FT-01 selected")
		}
	})
}

func TestScopeContractDirectoryMigration(t *testing.T) {
	const legacyRoot = "docs/architecture/archive"
	const legacyRel = legacyRoot + "/sample-module/sample-contract.md"

	setupMigration := func(t *testing.T) (*repoFixture, string) {
		t.Helper()
		fx := newRepoFixture(t)
		body := fx.read(fixtureRelContract)
		fx.claim("pkg/sample/test_pending.py", scopePendingPy)
		fx.write("docs/.ssot.json", `{"legacy_contract_root":"`+legacyRoot+`"}`)
		fx.write(legacyRel, body)
		if err := os.Remove(fx.contract); err != nil {
			t.Fatal(err)
		}
		base := fx.baseline()
		if err := os.MkdirAll(filepath.Dir(fx.contract), 0o755); err != nil {
			t.Fatal(err)
		}
		fx.git("mv", legacyRel, fixtureRelContract)
		return fx, base
	}

	t.Run("pure directory rename authors no rows and keeps inherited debt", func(t *testing.T) {
		fx, base := setupMigration(t)
		before, err := baseContractText(fx.root, base, fixtureRelContract, "")
		if err != nil {
			t.Fatal(err)
		}
		if before != "" {
			t.Fatal("unconfigured archive root must not be read as a legacy contract")
		}
		configured, err := GitContractText(fx.root, base, fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		if configured != fx.read(fixtureRelContract) {
			t.Fatal("configured archive root was not read as the base contract")
		}
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(calc.Changed) != 0 || len(calc.Authored()) != 0 || len(calc.Unresolved) != 0 {
			t.Fatalf("unexpected changed/authored/unresolved: %v / %v / %v", calc.Changed, calc.Authored(), calc.Unresolved)
		}
		if !debtContains(calc.InheritedDebt, "pkg/sample/test_pending.py", "test_pending") {
			t.Fatalf("expected inherited debt for test_pending, got %v", calc.InheritedDebt)
		}
		errs, err := VerifyCalculated(fx.root, calc, "", VerifyCalculatedOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected clean verify, got %v, %v", errs, err)
		}
	})

	t.Run("rows edited after rename are authored", func(t *testing.T) {
		fx, base := setupMigration(t)
		fx.rewrite("Reject: 错代际", "Reject: 过期代际")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sortedSetKeys(calc.Authored()), []string{"sample/FT-01"}) {
			t.Fatalf("authored = %v", sortedSetKeys(calc.Authored()))
		}
	})

	t.Run("retired root in current tree is ignored", func(t *testing.T) {
		fx, base := setupMigration(t)
		fx.write(legacyRel, strings.Replace(fx.read(fixtureRelContract), "Reject: 错代际", "Reject: 过期代际", 1))
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(calc.Authored()) != 0 {
			t.Fatalf("expected no authored checks, got %v", sortedSetKeys(calc.Authored()))
		}
	})
}

func TestScopeInheritedDebt(t *testing.T) {
	t.Run("rewritten row keeps base stub as debt and new stub rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.claim("pkg/sample/test_pending.py", scopePendingPy)
		base := fx.baseline()

		fx.rewrite("Reject: 错代际", "Reject: 重写为新格式")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyCalculated(fx.root, calc, "", VerifyCalculatedOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if containsSubstring(errs, "landing") {
			t.Fatalf("expected no landing errors for inherited debt, got %v", errs)
		}

		fx.claim("pkg/sample/test_other.py", strings.ReplaceAll(scopePendingPy, "test_pending", "test_other"))
		calc, err = CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err = VerifyCalculated(fx.root, calc, "", VerifyCalculatedOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !containsSubstring(errs, "sample/FT-01: landing symbol test_other is stub") {
			t.Fatalf("expected new stub error, got %v", errs)
		}
	})

	t.Run("base ready landing that breaks is rejected and moved ready dir passes", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.claim("pkg/sample/sub/test_sample.py", "{covers}\ndef test_pending():\n    actual = 1\n    assert actual == 1\n")
		base := fx.baseline()
		fx.git("mv", "pkg/sample/sub", "pkg/sample/moved")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyCalculated(fx.root, calc, "", VerifyCalculatedOptions{})
		if err != nil || containsSubstring(errs, "landing") {
			t.Fatalf("expected clean moved dir, got %v, %v", errs, err)
		}

		fx.write("pkg/sample/moved/test_sample.py", "# @covers(sample/FT-01)\ndef test_pending():\n    pass\n")
		calc, err = CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err = VerifyCalculated(fx.root, calc, "", VerifyCalculatedOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(errs, "sample/FT-01: landing symbol test_pending is stub: pkg/sample/moved/test_sample.py") {
			t.Fatalf("expected broken ready landing error, got %v", errs)
		}
	})

	t.Run("base hollow and skipped untouched are inherited debt", func(t *testing.T) {
		cases := []struct {
			label string
			rel   string
			body  string
			sym   string
		}{
			{"py-hollow", "pkg/sample/test_legacy.py", "{covers}\ndef test_legacy():\n    assert True\n", "test_legacy"},
			{"py-skipped", "pkg/sample/test_legacy.py", "{covers}\n@pytest.mark.skip\ndef test_legacy():\n    assert actual == 1\n", "test_legacy"},
			{"go-hollow-rapid", "pkg/sample/legacy_test.go", "package sample\nimport \"pgregory.net/rapid\"\n{covers}\nfunc TestLegacy(t *testing.T) { rapid.Check(t, func(t *rapid.T) {}) }\n", "TestLegacy"},
			{"go-skipped", "pkg/sample/legacy_test.go", "package sample\nimport \"testing\"\n{covers}\nfunc TestLegacy(t *testing.T) { t.Skip(\"wip\"); t.Fatal(\"x\") }\n", "TestLegacy"},
			{"ts-skipped", "pkg/sample/legacy.test.ts", "{covers}\nit.skip(\"legacy_case\", () => { expect(actual).toBe(1); });\n", "legacy_case"},
			{"rs-hollow", "pkg/sample/legacy.rs", "{covers}\n#[test]\nfn test_legacy() { let _ = 1; }\n", "test_legacy"},
		}
		for _, tc := range cases {
			t.Run(tc.label, func(t *testing.T) {
				fx := newRepoFixture(t)
				fx.claim(tc.rel, tc.body)
				base := fx.baseline()
				fx.rewrite("Reject: 错代际", "Reject: 重写说明")
				calc, err := CalculateScope(fx.root, base, ScopeOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if !debtContains(calc.InheritedDebt, tc.rel, tc.sym) {
					t.Fatalf("expected (%s, %s) in inherited_debt %v", tc.rel, tc.sym, calc.InheritedDebt)
				}
				errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
				if err != nil || len(errs) != 0 {
					t.Fatalf("expected clean verify, got %v, %v", errs, err)
				}
			})
		}
	})

	t.Run("base hollow and skipped touched files are judged strictly", func(t *testing.T) {
		cases := []struct {
			label    string
			rel      string
			baseBody string
			editBody string
			sym      string
			want     string
		}{
			{
				"py-hollow-edited",
				"pkg/sample/test_legacy.py",
				"{covers}\ndef test_legacy():\n    assert True\n",
				"# @covers(sample/FT-01)\n# touched\ndef test_legacy():\n    assert True\n",
				"test_legacy",
				"sample/FT-01: landing symbol test_legacy is hollow (no assertion can fail): pkg/sample/test_legacy.py",
			},
			{
				"py-skipped-edited",
				"pkg/sample/test_legacy.py",
				"{covers}\n@pytest.mark.skip\ndef test_legacy():\n    assert actual == 1\n",
				"# @covers(sample/FT-01)\n# touched\n@pytest.mark.skip\ndef test_legacy():\n    assert actual == 1\n",
				"test_legacy",
				"sample/FT-01: landing symbol test_legacy is skipped (unconditional skip): pkg/sample/test_legacy.py",
			},
			{
				"go-hollow-edited",
				"pkg/sample/legacy_test.go",
				"package sample\nimport \"testing\"\n{covers}\nfunc TestLegacy(t *testing.T) { _ = 1 }\n",
				"package sample\nimport \"testing\"\n// touched\n// @covers(sample/FT-01)\nfunc TestLegacy(t *testing.T) { _ = 2 }\n",
				"TestLegacy",
				"sample/FT-01: landing symbol TestLegacy is hollow (no assertion can fail): pkg/sample/legacy_test.go",
			},
			{
				"ts-skipped-edited",
				"pkg/sample/legacy.test.ts",
				"{covers}\nit.skip(\"legacy_case\", () => { expect(actual).toBe(1); });\n",
				"// touched\n// @covers(sample/FT-01)\nit.skip(\"legacy_case\", () => { expect(actual).toBe(1); });\n",
				"legacy_case",
				"sample/FT-01: landing symbol legacy_case is skipped (unconditional skip): pkg/sample/legacy.test.ts",
			},
		}
		for _, tc := range cases {
			t.Run(tc.label, func(t *testing.T) {
				fx := newRepoFixture(t)
				fx.claim(tc.rel, tc.baseBody)
				base := fx.baseline()
				fx.write(tc.rel, tc.editBody)
				calc, err := CalculateScope(fx.root, base, ScopeOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if debtContains(calc.InheritedDebt, tc.rel, tc.sym) {
					t.Fatalf("touched file should not remain in inherited_debt")
				}
				errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(errs, tc.want) {
					t.Fatalf("expected %q in %v", tc.want, errs)
				}
			})
		}
	})

	t.Run("turning ok landing hollow or skipped fails", func(t *testing.T) {
		for _, tc := range []struct {
			label string
			body  string
			want  string
		}{
			{"py-to-hollow", "# @covers(sample/FT-01)\ndef test_full_mock_e2e():\n    assert True\n", "sample/FT-01: landing symbol test_full_mock_e2e is hollow (no assertion can fail): pkg/sample/test_sample.py"},
			{"py-to-skipped", "# @covers(sample/FT-01)\ndef test_full_mock_e2e():\n    pytest.skip(\"later\")\n    assert actual == 1\n", "sample/FT-01: landing symbol test_full_mock_e2e is skipped (unconditional skip): pkg/sample/test_sample.py"},
		} {
			t.Run(tc.label, func(t *testing.T) {
				fx := newRepoFixture(t)
				base := fx.baseline()
				fx.write("pkg/sample/test_sample.py", tc.body)
				calc, err := CalculateScope(fx.root, base, ScopeOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if debtContains(calc.InheritedDebt, "pkg/sample/test_sample.py", "test_full_mock_e2e") {
					t.Fatalf("ok landing must not enter inherited_debt")
				}
				errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(errs, tc.want) {
					t.Fatalf("expected %q in %v", tc.want, errs)
				}
			})
		}
	})
}

func TestScopeBaseClaimRemovalAndPureE2ECovers(t *testing.T) {
	checkErrors := func(t *testing.T, fx *repoFixture, base string) []string {
		t.Helper()
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return errs
	}

	t.Run("removing covers directive and deleting claim file fail", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "# @covers(sample/FT-01)\n", "", 1))
		if errs := checkErrors(t, fx, base); !slices.Contains(errs, "sample/FT-01: no @covers(sample/FT-01) claim in any test source") {
			t.Fatalf("got %v", errs)
		}

		fx.write("pkg/sample/test_sample.py", "# @covers(sample/FT-01)\ndef test_full_mock_e2e():\n    pass\n")
		if errs := checkErrors(t, fx, base); !slices.Contains(errs, "sample/FT-01: landing symbol test_full_mock_e2e is stub: pkg/sample/test_sample.py") {
			t.Fatalf("got %v", errs)
		}

		if err := os.Remove(filepath.Join(fx.root, "pkg/sample/test_sample.py")); err != nil {
			t.Fatal(err)
		}
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !setContains(calc.Selected(), "sample/FT-01") {
			t.Fatalf("expected sample/FT-01 selected")
		}
		errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil || !slices.Contains(errs, "sample/FT-01: no @covers(sample/FT-01) claim in any test source") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})

	t.Run("hollowing assertions fails on test-only diff across languages", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.write("pkg/sample/test_sample.py", "# @covers(sample/FT-01)\ndef test_full_mock_e2e():\n    # assert 1 == 1\n    value = 1 + 1\n")
		if errs := checkErrors(t, fx, base); !slices.Contains(errs, "sample/FT-01: landing symbol test_full_mock_e2e is hollow (no assertion can fail): pkg/sample/test_sample.py") {
			t.Fatalf("py hollow got %v", errs)
		}
		fx.write("pkg/sample/test_sample.py", "import unittest\n\nclass S(unittest.TestCase):\n    # @covers(sample/FT-01)\n    def test_full_mock_e2e(self):\n        actual = 1 + 1\n        self.assertEqual(actual, 2)\n")
		if errs := checkErrors(t, fx, base); len(errs) != 0 {
			t.Fatalf("py unittest ok got %v", errs)
		}
		fx.write("pkg/sample/test_sample.py", "def helper():\n    return 1\n")
		fx.write("pkg/sample/sample_test.go", "package sample\n\nimport \"testing\"\n\n// @covers(sample/FT-01)\nfunc TestSample(t *testing.T) {\n\t_ = 1 + 1\n}\n")
		if errs := checkErrors(t, fx, base); !slices.Contains(errs, "sample/FT-01: landing symbol TestSample is hollow (no assertion can fail): pkg/sample/sample_test.go") {
			t.Fatalf("go hollow got %v", errs)
		}
		fx.write("pkg/sample/sample_test.go", "package sample\n\nimport \"testing\"\n\n// @covers(sample/FT-01)\nfunc TestSample(t *testing.T) {\n\tif 1+1 != 2 {\n\t\tt.Fatalf(\"sum\")\n\t}\n}\n")
		if errs := checkErrors(t, fx, base); len(errs) != 0 {
			t.Fatalf("go ok got %v", errs)
		}
		_ = os.Remove(filepath.Join(fx.root, "pkg/sample/sample_test.go"))
		fx.write("pkg/sample/sample.test.ts", "// @covers(sample/FT-01)\nit(\"checks_sum\", () => {\n  const x = 1 + 1;\n});\n")
		if errs := checkErrors(t, fx, base); !slices.Contains(errs, "sample/FT-01: landing symbol checks_sum is hollow (no assertion can fail): pkg/sample/sample.test.ts") {
			t.Fatalf("ts hollow got %v", errs)
		}
		fx.write("pkg/sample/sample.test.ts", "// @covers(sample/FT-01)\nit(\"checks_sum\", () => {\n  expect(sum(1, 1)).toBe(2);\n});\n")
		if errs := checkErrors(t, fx, base); len(errs) != 0 {
			t.Fatalf("ts ok got %v", errs)
		}
	})

	t.Run("removing one of two claims passes until last removed", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.baseline()
		extra := fx.write("pkg/sample/test_extra.py", "# @covers(sample/FT-01)\ndef test_extra():\n    actual = 2\n    assert actual == 2\n")
		fx.git("add", "-A")
		fx.git("commit", "-qm", "second claim")
		base := fx.git("rev-parse", "HEAD")

		if err := os.Remove(extra); err != nil {
			t.Fatal(err)
		}
		if errs := checkErrors(t, fx, base); len(errs) != 0 {
			t.Fatalf("expected clean with remaining claim, got %v", errs)
		}
		fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "# @covers(sample/FT-01)\n", "", 1))
		if errs := checkErrors(t, fx, base); !slices.Contains(errs, "sample/FT-01: no @covers(sample/FT-01) claim in any test source") {
			t.Fatalf("expected unclaimed error, got %v", errs)
		}
	})

	t.Run("pure e2e covers comment edit does not mark mixed code delivery", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "# @covers(sample/FT-01)\n", "# @covers(E2E-01, sample/FT-01)\n", 1))
		base := fx.baseline()

		fx.rewrite(scopeFT01Row, scopeFT01Row+"\n| FT-02 | View; US-0001/AC-01; sample-module#read-view | 新增检查；Reject: 空输入 |")
		fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "# @covers(E2E-01, sample/FT-01)\n", "# @covers(sample/FT-01)\n", 1))
		sc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(sc.Authored()) == 0 || sc.MixedCodeDelivery {
			t.Fatalf("expected authored non-empty and mixed_code_delivery=false, got authored=%v mixed=%v", sortedSetKeys(sc.Authored()), sc.MixedCodeDelivery)
		}
	})

	t.Run("moving non-e2e covers or editing code keeps mixed_code_delivery true", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("pkg/sample/test_sample.py", "# @covers(E2E-01, sample/FT-01)\ndef test_sample():\n    return 1\n\ndef test_other():\n    return 2\n")
		base := fx.baseline()
		fx.rewrite(scopeFT01Row, scopeFT01Row+"\n| FT-02 | View; US-0001/AC-01; sample-module#read-view | 新增检查；Reject: 空输入 |")

		fx.write("pkg/sample/test_sample.py", "def test_sample():\n    return 1\n\n# @covers(sample/FT-01)\ndef test_other():\n    return 2\n")
		sc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil || !sc.MixedCodeDelivery {
			t.Fatalf("expected mixed=true on moved non-e2e covers, got %v, %v", sc.MixedCodeDelivery, err)
		}

		fx.write("pkg/sample/test_sample.py", "# @covers(sample/FT-01)\ndef test_sample():\n    sql = \"\"\"\n# @covers(E2E-01)\n\"\"\"\n    return 1\n\ndef test_other():\n    return 2\n")
		sc, err = CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil || !sc.MixedCodeDelivery {
			t.Fatalf("expected mixed=true on code edit, got %v, %v", sc.MixedCodeDelivery, err)
		}
	})
}

func TestRowTextAndGitRead(t *testing.T) {
	t.Run("RowText strips legacy test cell identically for backticked and plain IDs", func(t *testing.T) {
		legacy := "| `FT-01` | View; US-0001/AC-01 | Reject: 错代际 | `pkg/sample/test_sample.py :: test_x` |"
		plain := "| FT-01 | View; US-0001/AC-01 | Reject: 错代际 | `pkg/sample/test_sample.py :: test_x` |"
		current := "| FT-01 | View; US-0001/AC-01 | Reject: 错代际 |"
		if RowText(legacy) != RowText(plain) || RowText(legacy) != RowText(current) {
			t.Fatalf("mismatch: %q vs %q vs %q", RowText(legacy), RowText(plain), RowText(current))
		}
		if got := RowText("| `PBT-01` | x | y | z | `pkg/sample/test_sample.py :: test_y` |"); got != "|PBT-01|x|y|z|" {
			t.Fatalf("PBT RowText = %q", got)
		}
	})
	t.Run("RowText and contractRemainder ignore derived titles", func(t *testing.T) {
		bare := "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
		titled := "| FT-01 | View; US-0001/AC-01〔读回一致〕; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
		edited := "| FT-01 | View; US-0001/AC-01〔读回一致〕; sample-module#read-view; T-01 | 有效输入读回提交结果；Reject: 错代际 |"
		if RowText(bare) != RowText(titled) || RowText(bare) == RowText(edited) {
			t.Fatalf("derived title must not change RowText: %q vs %q vs %q", RowText(bare), RowText(titled), RowText(edited))
		}
		body := "# C\n\n## 1. 契约边界\n\n### 不变量与禁止漂移\n\n- 按 US-0001/AC-01〔读回一致〕 读回一致。\n\n## 3. 验证账本\n\n" + bare + "\n"
		if got := contractRemainder(body); strings.Contains(got, "〔") || !strings.Contains(got, "按 US-0001/AC-01 读回一致。") {
			t.Fatalf("contractRemainder must strip derived titles: %q", got)
		}
	})

	t.Run("gitText reads UTF-8, rejects invalid UTF-8, returns empty for absent, fails on unknown rev", func(t *testing.T) {
		fx := newRepoFixture(t)
		gbkRel := "docs/contracts/sample-module/gbk-contract.md"
		gbkFull := filepath.Join(fx.root, filepath.FromSlash(gbkRel))
		if err := os.WriteFile(gbkFull, []byte{0x23, 0x20, 0xd6, 0xd0, 0xce, 0xc4, 0x0a}, 0o644); err != nil {
			t.Fatal(err)
		}
		base := fx.baseline()

		text, err := gitText(fx.root, base, fixtureRelContract)
		if err != nil || text != fixtureContract {
			t.Fatalf("gitText base contract err=%v match=%v", err, text == fixtureContract)
		}

		_, err = gitText(fx.root, base, gbkRel)
		var gre *GitReadError
		if !errors.As(err, &gre) || !strings.Contains(gre.Error(), "UTF-8") || !strings.Contains(gre.Error(), base+":"+gbkRel) {
			t.Fatalf("expected UTF-8 GitReadError, got %v", err)
		}

		absent, err := gitText(fx.root, base, "docs/contracts/sample-module/absent-contract.md")
		if err != nil || absent != "" {
			t.Fatalf("expected empty for absent path, got %q, %v", absent, err)
		}

		_, err = gitText(fx.root, "definitely-not-a-revision", "docs/contracts/sample-module/absent-contract.md")
		if !errors.As(err, &gre) || !strings.Contains(gre.Error(), "git show") || !strings.Contains(gre.Error(), "definitely-not-a-revision") {
			t.Fatalf("expected GitReadError on unknown revision, got %v", err)
		}

		_, err = baseContractNames(fx.root, "no-such-revision", "")
		if !errors.As(err, &gre) || !strings.Contains(err.Error(), "git --literal-pathspecs ls-tree") || !strings.Contains(err.Error(), "no-such-revision") {
			t.Fatalf("expected GitReadError on ls-tree, got %v", err)
		}

		fx.write("本地草稿.md", "# 草稿\n")
		paths, err := ChangedPaths(fx.root, base)
		if err != nil || !setContains(paths, "本地草稿.md") {
			t.Fatalf("expected untracked UTF-8 filename in ChangedPaths, got %v, %v", paths, err)
		}
	})
}

func TestScopeMixedContractCodeDelivery(t *testing.T) {
	checkAgainst := func(t *testing.T, fx *repoFixture, base string) (ScopeMap, []string) {
		t.Helper()
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return calc, errs
	}

	t.Run("IsCodeDeliveryPath classification", func(t *testing.T) {
		for _, nonCode := range []string{
			"Makefile",
			"package.json",
			"docs/contracts/sample-module/sample-contract.md",
			"docs/contracts/sample-module/sample.qnt",
			".agents/rules/guide.md",
			"tools/lint/check.py",
			"apps/storefront/server/configs/config.yaml",
			"services/inventory/uv.lock",
		} {
			if IsCodeDeliveryPath(nonCode) {
				t.Errorf("IsCodeDeliveryPath(%q) = true, want false", nonCode)
			}
		}
		for _, code := range []string{
			"src/sample/view.py",
			"pkg/sample/test_sample.py",
			"services/inventory/internal/store.go",
			"apps/storefront/ui/src/App.svelte",
		} {
			if !IsCodeDeliveryPath(code) {
				t.Errorf("IsCodeDeliveryPath(%q) = false, want true", code)
			}
		}
	})

	t.Run("mixed change enforces strict readiness on new rows and allows untouched debt", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.claim("pkg/sample/test_pending.py", scopePendingPy)
		base := fx.baseline()

		fx.write("src/sample/view.py", fx.read("src/sample/view.py")+"\nclass StockAvailability:\n    def check(self):\n        return True\n")
		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\n# @covers(sample/FT-02)\ndef test_stock_availability():\n    actual = 1\n    assert actual == 1\n")
		fx.rewrite("    class View {\n        <<seam>>\n        +read() Result\n    }", "    class View {\n        <<seam>>\n        +read() Result\n    }\n    class StockAvailability {\n        <<seam>>\n        +check() bool\n    }")
		fx.rewrite(scopeFT01Row, scopeFT01Row+"\n| FT-02 | StockAvailability; US-0001/AC-01; sample-module#read-view | 库存充足时允许预留；Reject: 无库存时允许预留 |")
		calc, errs := checkAgainst(t, fx, base)
		if !calc.MixedCodeDelivery || !slices.Equal(sortedSetKeys(calc.RowAuthored), []string{"sample/FT-02"}) || len(errs) != 0 {
			t.Fatalf("mixed=%v row_authored=%v errs=%v", calc.MixedCodeDelivery, sortedSetKeys(calc.RowAuthored), errs)
		}

		fx.write("pkg/sample/stub_new_test.py", "# @covers(sample/FT-02)\ndef test_new():\n    pass\n")
		_, stubErrs := checkAgainst(t, fx, base)
		if !slices.Contains(stubErrs, "sample/FT-02: landing symbol test_new is stub: pkg/sample/stub_new_test.py") {
			t.Fatalf("expected stub error, got %v", stubErrs)
		}

		fx.write("pkg/sample/stub_new_test.py", "# @covers(sample/FT-02)\ndef test_new():\n    actual = 1\n    assert actual == 1\n\n# @covers(sample/PBT-01)\ndef test_pbt_plain():\n    actual = 2\n    assert actual == 2\n")
		fx.rewrite("| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|", "| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n| PBT-01 | View | x | read(x) == x |")
		_, pbtErrs := checkAgainst(t, fx, base)
		if !containsSubstring(pbtErrs, "not-property") {
			t.Fatalf("expected not-property error, got %v", pbtErrs)
		}
	})

	t.Run("mixed change blocks deleting seam check invariant and contract or emptying PBT Hold", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("- 读回与已提交结果一致。", "- 读回与已提交结果一致。\n- 订单修订号单调递增。")
		fx.rewrite("    class View {\n        <<seam>>\n        +read() Result\n    }", "    class View {\n        <<seam>>\n        +read() Result\n    }\n    class OrderRevision {\n        <<seam>>\n        +verify() bool\n    }")
		fx.rewrite(scopeFT01Row, scopeFT01Row+"\n| FT-02 | OrderRevision; US-0001/AC-01; sample-module#read-view | 拒绝过期的订单更新；Reject: 旧版本覆盖已提交订单 |")
		fx.rewrite("| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|", "| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n| PBT-01 | View | x | read(x) == x |")
		base := fx.baseline()

		fx.write("src/sample/view.py", fx.read("src/sample/view.py")+"\nx = 1\n")
		fx.rewrite("\n    class OrderRevision {\n        <<seam>>\n        +verify() bool\n    }", "")
		fx.rewrite("\n| FT-02 | OrderRevision; US-0001/AC-01; sample-module#read-view | 拒绝过期的订单更新；Reject: 旧版本覆盖已提交订单 |", "")
		fx.rewrite("\n- 订单修订号单调递增。", "")
		fx.rewrite("| PBT-01 | View | x | read(x) == x |", "| PBT-01 | View | x |  |")
		calc, errs := checkAgainst(t, fx, base)
		if !calc.MixedCodeDelivery {
			t.Fatalf("expected mixed_code_delivery=true")
		}
		for _, want := range []string{
			"sample: mixed contract+code change must not delete base <<seam>> class OrderRevision; use a standalone Design Amendment MR",
			"sample: mixed contract+code change must not delete base check FT-02; use a standalone Design Amendment MR",
			"sample: mixed contract+code change must not drop base 不变量与禁止漂移 entries (2 -> 1); use a standalone Design Amendment MR",
			"sample: mixed contract+code change must not empty PBT Hold on PBT-01; use a standalone Design Amendment MR",
		} {
			if !slices.Contains(errs, want) {
				t.Errorf("missing %q in %v", want, errs)
			}
		}

		if err := os.Remove(fx.contract); err != nil {
			t.Fatal(err)
		}
		_, delErrs := checkAgainst(t, fx, base)
		if !slices.Contains(delErrs, "sample: mixed contract+code change must not delete base contract docs/contracts/sample-module/sample-contract.md; use a standalone Design Amendment MR") {
			t.Fatalf("expected base contract deletion error, got %v", delErrs)
		}
	})

	t.Run("README under source stays design-only and batch ignores trees", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		got, err := gitBatchTexts(fx.root, base, []string{"src/sample", "src/missing.py"})
		if err != nil || got["src/sample"] != "" || got["src/missing.py"] != "" {
			t.Fatalf("gitBatchTexts tree/missing = %v, %v", got, err)
		}
		fx.write("src/sample/README.md", "# Package docs\n")
		fx.rewrite("- 读回与已提交结果一致。", "- 读回与已提交结果一致。\n- 新增设计约束。")
		calc, errs := checkAgainst(t, fx, base)
		if calc.MixedCodeDelivery || len(errs) != 0 {
			t.Fatalf("expected design-only clean, got mixed=%v errs=%v", calc.MixedCodeDelivery, errs)
		}
	})

	t.Run("diverged target uses merge-base and rejects invalid ref", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.baseline()
		defaultBranch := fx.git("rev-parse", "--abbrev-ref", "HEAD")
		fx.git("checkout", "-qb", "feature")
		fx.write("README.md", "# branch note\n")
		fx.git("add", "README.md")
		fx.git("commit", "-qm", "branch note")

		fx.git("checkout", "-q", defaultBranch)
		fx.rewrite("- 读回与已提交结果一致。", "- 读回与已提交结果一致。\n- 主干新增不变量。")
		fx.write("upstream_only.txt", "upstream\n")
		fx.git("add", ".")
		fx.git("commit", "-qm", "unrelated master change")

		fx.git("checkout", "-q", "feature")
		calc, errs := checkAgainst(t, fx, defaultBranch)
		if len(calc.Selected()) != 0 || len(errs) != 0 {
			t.Fatalf("expected empty scope on README-only branch, got selected=%v errs=%v", sortedSetKeys(calc.Selected()), errs)
		}

		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\nx = 2\n")
		dirtyScope, err := CalculateScope(fx.root, defaultBranch, ScopeOptions{})
		if err != nil || !slices.Equal(sortedSetKeys(dirtyScope.Authored()), []string{"sample/FT-01"}) {
			t.Fatalf("expected sample/FT-01 authored, got %v, %v", sortedSetKeys(dirtyScope.Authored()), err)
		}
		if _, err := CalculateScope(fx.root, "no-such-ref", ScopeOptions{}); err == nil {
			t.Fatalf("expected error for invalid ref")
		}
	})
}

func TestSymbolCacheASTAndNotRun(t *testing.T) {
	if _, err := symbols.FindAstGrep(); err != nil {
		t.Fatalf("expected ast-grep to be installed: %v", err)
	}

	t.Run("AST declarations detect comment-only TS symbol", func(t *testing.T) {
		cache := NewSymbolCache()
		tsCommentOnly := "// export function commentOnly() { expect(actual).toBe(1); }\nexport function realHelper() { expect(actual).toBe(1); }\n"
		ok, err := cache.Lookup("pkg/sample/a.test.ts", tsCommentOnly, "commentOnly")
		if err != nil || ok {
			t.Fatalf("commentOnly = (%v, %v), want (false, nil)", ok, err)
		}
		ok, err = cache.Lookup("pkg/sample/a.test.ts", tsCommentOnly, "realHelper")
		if err != nil || !ok {
			t.Fatalf("realHelper = (%v, %v), want (true, nil)", ok, err)
		}

		tsUpdated := tsCommentOnly + "export function addedDecl() { expect(actual).toBe(1); }\n"
		ok, err = cache.Lookup("pkg/sample/a.test.ts", tsUpdated, "addedDecl")
		if err != nil || !ok {
			t.Fatalf("addedDecl = (%v, %v), want (true, nil)", ok, err)
		}
	})

	t.Run("VerifyImplementationReadiness with AST lookup rejects comment-only TS and accepts real decl", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("pkg/sample/comment_only.test.ts", "// export function targetCheck() { expect(actual).toBe(1); }\n")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		claims := map[string][]ClaimPair{
			"sample/FT-01": {{Path: "pkg/sample/comment_only.test.ts", Symbol: "targetCheck"}},
		}
		errs, err := VerifyImplementationReadiness(fx.root, c, ReadinessOptions{
			Claims:       claims,
			SymbolLookup: NewCachedSymbolLookup(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(errs, "sample/FT-01: landing symbol targetCheck is missing: pkg/sample/comment_only.test.ts") {
			t.Fatalf("expected missing violation for comment-only TS symbol, got %v", errs)
		}

		fx.write("pkg/sample/comment_only.test.ts", "export function targetCheck() { expect(actual).toBe(1); }\n")
		errs, err = VerifyImplementationReadiness(fx.root, c, ReadinessOptions{
			Claims:       claims,
			SymbolLookup: NewCachedSymbolLookup(),
		})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected clean readiness for real TS decl, got %v, %v", errs, err)
		}
	})

	t.Run("Rust proptest macro body accepted while commented macro body rejected", func(t *testing.T) {
		cache := NewSymbolCache()
		rsReal := "proptest! {\n    #[test]\n    fn test_prop_ok(x in 0..10i32) { prop_assert!(x >= 0); }\n}\n"
		ok, err := cache.Lookup("pkg/sample/prop.rs", rsReal, "test_prop_ok")
		if err != nil || !ok {
			t.Fatalf("proptest real = (%v, %v), want (true, nil)", ok, err)
		}
		rsCommented := "proptest! {\n    // fn test_prop_fake(x in 0..10i32) { prop_assert!(x >= 0); }\n}\n"
		ok, err = cache.Lookup("pkg/sample/prop.rs", rsCommented, "test_prop_fake")
		if err != nil || ok {
			t.Fatalf("proptest commented = (%v, %v), want (false, nil)", ok, err)
		}
	})

	t.Run("missing ast-grep passes Go and returns NotRunError on TS", func(t *testing.T) {
		t.Setenv("AST_GREP_BIN", "/nonexistent/sg")
		fx := newRepoFixture(t)
		fx.claim("pkg/sample/go_ok_test.go", "package sample\nimport \"testing\"\n{covers}\nfunc TestGoOK(t *testing.T) {\n\tif 1+1 != 2 { t.Fatal(\"bad\") }\n}\n")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyImplementationReadiness(fx.root, c, ReadinessOptions{SymbolLookup: NewCachedSymbolLookup()})
		if err != nil || len(errs) != 0 {
			t.Fatalf("Go contract should pass without ast-grep, got %v, %v", errs, err)
		}

		fx.claim("pkg/sample/ts_need.test.ts", "{covers}\nit(\"ts_case\", () => { expect(actual).toBe(1); });\n")
		_, err = VerifyImplementationReadiness(fx.root, c, ReadinessOptions{SymbolLookup: NewCachedSymbolLookup()})
		var nr *symbols.NotRunError
		if !errors.As(err, &nr) {
			t.Fatalf("TS contract expected *symbols.NotRunError, got %v", err)
		}
	})
}

func TestScopePureDesignNewRowsAndFutureSeams(t *testing.T) {
	const ft02Row = "| FT-02 | View; US-0001/AC-01; sample-module#read-view | 新增边界规则；Reject: 忽略边界 |"
	const pbt02Row = "| PBT-02 | View; US-0001/AC-01 | 任意合法输入序列 | 状态单调且无越界 |"

	errorsAgainst := func(t *testing.T, fx *repoFixture, base string) []string {
		t.Helper()
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return errs
	}

	addFT02 := func(fx *repoFixture, row string) {
		fx.write(fixtureRelContract, strings.Replace(fx.read(fixtureRelContract), "\n### PBT", row+"\n\n### PBT", 1))
	}

	t.Run("pure design new FT and PBT rows pass without covers", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		addFT02(fx, ft02Row)
		fx.write(fixtureRelContract, fx.read(fixtureRelContract)+pbt02Row+"\n")
		if errs := errorsAgainst(t, fx, base); len(errs) != 0 {
			t.Fatalf("expected clean pure design additions, got %v", errs)
		}
	})

	t.Run("pure design new contract file passes without covers", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.write("docs/contracts/sample-module/extra-contract.md", strings.Replace(fx.read(fixtureRelContract), "`sample`", "`extra`", 1))
		if errs := errorsAgainst(t, fx, base); len(errs) != 0 {
			t.Fatalf("expected clean new pure design contract, got %v", errs)
		}
	})

	t.Run("mixed new contract and code delivery still requires covers", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.write("docs/contracts/sample-module/extra-contract.md", strings.Replace(fx.read(fixtureRelContract), "`sample`", "`extra`", 1))
		fx.write("pkg/sample/view.py", "def read():\n    return 1\n")
		if errs := errorsAgainst(t, fx, base); !slices.Contains(errs, "extra/FT-01: no @covers(extra/FT-01) claim in any test source") {
			t.Fatalf("expected mixed new contract covers error, got %v", errs)
		}
	})

	t.Run("pure design new row still rejects structural violation", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		addFT02(fx, "| FT-02 | View; US-0001/AC-01; sample-module#read-view | 缺少拒绝防线 |")
		if errs := errorsAgainst(t, fx, base); !containsSubstring(errs, "Reject") {
			t.Fatalf("expected structural Reject error, got %v", errs)
		}
	})

	t.Run("pure design new row rejects preexisting stub covers", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\n# @covers(sample/FT-02)\ndef test_stub_ft02():\n    pass\n")
		base := fx.baseline()
		addFT02(fx, ft02Row)
		if errs := errorsAgainst(t, fx, base); !slices.Contains(errs, "sample/FT-02: landing symbol test_stub_ft02 is stub: pkg/sample/test_sample.py") {
			t.Fatalf("expected preexisting stub error, got %v", errs)
		}
	})

	t.Run("mixed new row and code delivery requires covers", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		addFT02(fx, ft02Row)
		fx.write("pkg/sample/view.py", "def read():\n    return 1\n")
		if errs := errorsAgainst(t, fx, base); !slices.Contains(errs, "sample/FT-02: no @covers(sample/FT-02) claim in any test source") {
			t.Fatalf("expected mixed new row covers error, got %v", errs)
		}
	})

	t.Run("mixed edit removing existing covers rejects old and new rows", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		addFT02(fx, ft02Row)
		fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "# @covers(sample/FT-01)\n", "", 1))
		errs := errorsAgainst(t, fx, base)
		for _, want := range []string{
			"sample/FT-01: no @covers(sample/FT-01) claim in any test source",
			"sample/FT-02: no @covers(sample/FT-02) claim in any test source",
		} {
			if !slices.Contains(errs, want) {
				t.Errorf("missing %q in %v", want, errs)
			}
		}
	})

	t.Run("new covers on preexisting unclaimed stub is not inherited debt", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\ndef test_legacy_stub():\n    pass\n")
		base := fx.baseline()
		addFT02(fx, strings.Replace(ft02Row, "FT-02", "FT-02", 1))
		fx.write("pkg/sample/test_sample.py", strings.Replace(fx.read("pkg/sample/test_sample.py"), "def test_legacy_stub():", "# @covers(sample/FT-02)\ndef test_legacy_stub():", 1))
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if debtContains(calc.InheritedDebt, "pkg/sample/test_sample.py", "test_legacy_stub") {
			t.Fatalf("new claim on preexisting stub must not be inherited debt")
		}
		errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
		if err != nil || !slices.Contains(errs, "sample/FT-02: landing symbol test_legacy_stub is stub: pkg/sample/test_sample.py") {
			t.Fatalf("expected strict new claim stub error, got %v, %v", errs, err)
		}
	})

	t.Run("zero debt future seam skips production type check", func(t *testing.T) {
		fx := newRepoFixture(t)
		base := fx.baseline()
		fx.rewrite("    class View {\n        <<seam>>\n        +read() Result\n    }", "    class View {\n        <<seam>>\n        +read() Result\n    }\n    class FutureSeam {\n        <<seam>>\n        +plan() Result\n    }")
		fx.rewrite("View; US-0001/AC-01; sample-module#read-view", "View; FutureSeam; US-0001/AC-01; sample-module#read-view")
		calc, err := CalculateScope(fx.root, base, ScopeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(calc.InheritedDebt) != 0 || !setContains(calc.Authored(), "sample/FT-01") {
			t.Fatalf("unexpected debt/authored: %v / %v", calc.InheritedDebt, sortedSetKeys(calc.Authored()))
		}
		if errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{}); err != nil || len(errs) != 0 {
			t.Fatalf("expected zero-debt future seam pass, got %v, %v", errs, err)
		}
	})

	t.Run("pure design new row requires allowlist registration when allowlist configured", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/.ssot.json", `{"legacy_unclaimed_allowlist": []}`+"\n")
		base := fx.baseline()
		addFT02(fx, ft02Row)
		errs := errorsAgainst(t, fx, base)
		if len(errs) != 1 || !containsSubstring(errs, "sample/FT-02") || !containsSubstring(errs, "legacy_unclaimed_allowlist") {
			t.Fatalf("expected one registration violation for sample/FT-02, got %v", errs)
		}
		fx.write("docs/.ssot.json", `{"legacy_unclaimed_allowlist": ["sample/FT-02"]}`+"\n")
		if errs := errorsAgainst(t, fx, base); len(errs) != 0 {
			t.Fatalf("registered design row must pass, got %v", errs)
		}
	})

	t.Run("pure design new row already claimed by real test passes when allowlist configured", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/.ssot.json", `{"legacy_unclaimed_allowlist": []}`+"\n")
		fx.write("pkg/sample/test_sample.py", fx.read("pkg/sample/test_sample.py")+"\n# @covers(sample/FT-02)\ndef test_ft02_real():\n    actual = 2\n    assert actual == 2\n")
		base := fx.baseline()
		addFT02(fx, ft02Row)
		if errs := errorsAgainst(t, fx, base); len(errs) != 0 {
			t.Fatalf("expected claimed design row to pass without allowlist entry, got %v", errs)
		}
	})
}

func TestScopeEscapedPipeLastCellChangeRequiresStrictReadiness(t *testing.T) {
	fx := newRepoFixture(t)
	fx.claim("pkg/sample/test_pending.py", scopePendingPy)
	oldRow := "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 \\| 保留 |"
	newRow := "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 \\| 更改 |"
	fx.rewrite(scopeFT01Row, oldRow)
	base := fx.baseline()
	fx.rewrite(oldRow, newRow)
	fx.write("src/sample/unrelated.py", "value = 1\n")
	calc, err := CalculateScope(fx.root, base, ScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	errs, err := VerifyCalculated(fx.root, calc, base, VerifyCalculatedOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !setContains(calc.RowAuthored, "sample/FT-01") || !containsSubstring(errs, "sample/FT-01: landing symbol test_pending") {
		t.Fatalf("rowAuthored=%v errs=%v", calc.RowAuthored, errs)
	}
}

func TestScopeRecoversBaseClaimsWhenScanRootsChange(t *testing.T) {
	fx := newRepoFixture(t)
	fx.write("docs/.ssot.json", "{\"scan_roots\":[\"pkg\"]}\n")
	base := fx.baseline()
	fx.write("docs/.ssot.json", "{\"scan_roots\":[\"src\"]}\n")
	if err := os.Remove(filepath.Join(fx.root, "pkg/sample/test_sample.py")); err != nil {
		t.Fatal(err)
	}
	calc, err := CalculateScope(fx.root, base, ScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !setContains(calc.SourceAffected, "sample/FT-01") {
		t.Fatalf("SourceAffected=%v", calc.SourceAffected)
	}
}
