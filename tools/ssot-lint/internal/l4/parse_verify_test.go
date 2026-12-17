package l4

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/landing"
)

func TestSeamContractClosure(t *testing.T) {
	t.Run("valid seam resolves", func(t *testing.T) {
		fx := newRepoFixture(t)
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifySeams(fx.root, c, nil)
		if err != nil || len(errs) != 0 {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
	t.Run("uncovered seam class rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-", "Missing; US-")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifySeams(fx.root, c, nil)
		if err != nil || !containsSubstring(errs, "uncovered <<seam>> class View") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
	t.Run("seam must be table definition not prose", func(t *testing.T) {
		fx := newRepoFixture(t)
		mod := strings.Replace(fx.read("docs/architecture/modules/sample-module.md"), "| produces | external:caller | read-view | 当前读回 |", "read-view is mentioned here", 1)
		fx.write("docs/architecture/modules/sample-module.md", mod)
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifySeams(fx.root, c, nil)
		if err != nil || !containsSubstring(errs, "unresolved module seam") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
	t.Run("seam after another stereotype checked", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("        <<seam>>\n", "        <<interface>>\n        <<seam>>\n")
		fx.rewrite("View; US-", "Missing; US-")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifySeams(fx.root, c, nil)
		if err != nil || !containsSubstring(errs, "uncovered <<seam>> class View") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
}

func TestLandingOwnershipAndPrefixHelpers(t *testing.T) {
	fx := newRepoFixture(t)
	c, err := ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		landing string
		valid   bool
	}{
		{"pkg/sample/test_sample.py", true},
		{"pkg/sample-other/test_sample.py", false},
		{"pkg/../outside.py", false},
	}
	for _, tc := range cases {
		claims := map[string][]ClaimPair{"sample/FT-01": {{Path: tc.landing, Symbol: "test_full_mock_e2e"}}}
		errs, err := VerifyContract(fx.root, c, VerifyOptions{Claims: claims})
		if err != nil {
			t.Fatal(err)
		}
		hasOwnershipErr := containsSubstring(errs, "outside module owned/shared prefixes")
		if tc.valid && hasOwnershipErr {
			t.Fatalf("landing %s unexpectedly failed: %v", tc.landing, errs)
		}
		if !tc.valid && !hasOwnershipErr {
			t.Fatalf("landing %s expected ownership error, got %v", tc.landing, errs)
		}
	}

	if !PrefixCovers("apps/storefront/checkout/*", "apps/storefront/checkout/config.go") {
		t.Fatal("direct child prefix should cover direct child")
	}
	if PrefixCovers("apps/storefront/checkout/*", "apps/storefront/checkout/internal/config.go") {
		t.Fatal("direct child prefix must exclude nested files")
	}
	if !PrefixesOverlap("apps/storefront/checkout/*", "apps/storefront/checkout/**") {
		t.Fatal("direct child prefix should overlap same-level recursive prefix")
	}
	if PrefixesOverlap("apps/storefront/checkout/*", "apps/storefront/checkout/internal/**") {
		t.Fatal("direct child prefix must not overlap nested recursive prefix")
	}
	if PrefixCovers("pkg/sample/**", "pkg/sample-other/test_sample.py") || !PrefixCovers("pkg/sample/**", "pkg/sample/test_sample.py") {
		t.Fatal("prefix boundary check failed")
	}
}

func TestContractShapeAndVerificationRules(t *testing.T) {
	t.Run("legacy E2E subsection and physical Test column rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("### FT", "### E2E\n\n| ID | 覆盖 | Given / When / Then |\n|---|---|---|\n| E2E-01 | US-0001/AC-01 | 给定输入 |\n\n### FT")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !containsSubstring(errs, "### E2E ledger subsection is forbidden") || !containsSubstring(errs, "E2E rows are forbidden in the ledger") {
			t.Fatalf("expected E2E errors, got %v", errs)
		}
		fx.rewrite("### E2E", "### X")
		fx.rewrite("| 规则与防线 |\n|---|---|---|", "| 规则与防线 | Test |\n|---|---|---|---|")
		c, err = ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err = VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil || !containsSubstring(errs, "physical Test column") {
			t.Fatalf("expected physical Test column error, got %v, %v", errs, err)
		}
	})

	t.Run("contract directory names its module", func(t *testing.T) {
		fx := newRepoFixture(t)
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil || containsSubstring(errs, "directory") {
			t.Fatalf("unexpected directory error: %v, %v", errs, err)
		}
		moved := filepath.Join(fx.root, "docs", "contracts", "other-module", "sample-contract.md")
		if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(fx.contract, moved); err != nil {
			t.Fatal(err)
		}
		cMoved, err := ParseContract(moved)
		if err != nil {
			t.Fatal(err)
		}
		errs, err = VerifyContract(fx.root, cMoved, VerifyOptions{})
		if err != nil || !containsSubstring(errs, "directory") {
			t.Fatalf("expected directory mismatch error, got %v, %v", errs, err)
		}
	})

	t.Run("consumer config binds a non-class anchor", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("FT-01 | View;", "FT-01 | View; `OrderCheckpoint`;")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil || !containsSubstring(errs, "anchor `OrderCheckpoint` is not a classDiagram class Id or label") {
			t.Fatalf("expected unbound anchor to be rejected, got %v, %v", errs, err)
		}
		fx.write("docs/.ssot.json", `{"parsed_anchor_markers": ["OrderCheckpoint"]}`)
		if errs, err := VerifyContract(fx.root, c, VerifyOptions{}); err != nil || len(errs) != 0 {
			t.Fatalf("expected configured anchor to pass, got %v, %v", errs, err)
		}
	})

	t.Run("sequenceDiagram alt branch, erDiagram, source line ref", func(t *testing.T) {
		fx := newRepoFixture(t)
		seq := "\n### 时序图\n\n```mermaid\nsequenceDiagram\n    participant A\n    participant B\n    alt stock unavailable\n        A->>B: reject\n    end\n```\n"
		fx.rewrite("## 3. 验证账本", seq+"\n## 3. 验证账本")
		fx.rewrite("FT-01 | View;", "FT-01 | View; alt: stock status unknown;")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil || !containsSubstring(errs, `uncovered sequenceDiagram alt branch "stock unavailable"`) {
			t.Fatalf("expected uncovered alt branch, got %v, %v", errs, err)
		}
		fx.rewrite("FT-01 | View; alt: stock status unknown;", "FT-01 | View; alt: stock unavailable;")
		c, err = ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err = VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected clean contract after citing branch, got %v, %v", errs, err)
		}

		fx.rewrite("Reject: 错代际", "Reject: ambiguous stock status at src/foo.go:42")
		fx.rewrite("## 3. 验证账本", "### 存储模型\n\n```mermaid\nerDiagram\n    T {\n        int id\n    }\n```\n\n## 3. 验证账本")
		c, err = ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err = VerifyContract(fx.root, c, VerifyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"hardcoded source line reference src/foo.go:42", "存储模型 and erDiagram are forbidden"} {
			if !containsSubstring(errs, want) {
				t.Fatalf("expected %q in %v", want, errs)
			}
		}
	})

	t.Run("ownership root derivation admits own and seam peer roots", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write(
			"docs/architecture/ownership.md",
			"# Ownership\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n"+
				"| order-service | `services/orders` | Orders |\n| inventory-service | `services/inventory` | Inventory |\n\n"+
				"## 承载登记表\n\n| Carrier | Context | Capability | Runtime | Backing Components | External Providers |\n"+
				"|---|---|---|---|---|---|\n| sample-module | sample | - | order-service | none | none |\n"+
				"| peer-module | peer | - | inventory-service | none | none |\n",
		)
		fx.write(
			"docs/architecture/modules/sample-module.md",
			"# 示例模块\n\n- **Carrier**: `sample-module`\n\n## Ownership\n\n- **Owns**: 示例\n\n"+
				"## Seams\n\n| Direction | Peer carrier | Seam | Value / Fact |\n|---|---|---|---|\n"+
				"| produces | external:caller | read-view | 当前读回 |\n"+
				"| consumes | peer-module | read-peer | peer-module#peer-view |\n",
		)
		src := "{covers}\ndef test_full_mock_e2e():\n    actual = 1\n    assert actual == 1\n"
		for _, tc := range []struct {
			rel     string
			wantErr bool
		}{
			{"services/orders/internal/sample/view_test.py", false},
			{"services/inventory/internal/peer/peer_test.py", false},
			{"services/unowned/other_test.py", true},
		} {
			fx.claim(tc.rel, src)
			c, err := ParseContract(fx.contract)
			if err != nil {
				t.Fatal(err)
			}
			errs, err := VerifyContract(fx.root, c, VerifyOptions{})
			if err != nil {
				t.Fatal(err)
			}
			got := containsSubstring(errs, "outside module owned/shared prefixes")
			if got != tc.wantErr {
				t.Fatalf("%s: wantErr=%v, got errs=%v", tc.rel, tc.wantErr, errs)
			}
		}
	})
}

func TestVerifyMixedContractCodeAndAuthoredHygiene(t *testing.T) {
	fx := newRepoFixture(t)
	fx.rewrite("- 读回与已提交结果一致。", "- 读回与已提交结果一致。\n- 订单修订号单调递增。")
	fx.rewrite(
		"    class View {\n        <<seam>>\n        +read() Result\n    }",
		"    class View {\n        <<seam>>\n        +read() Result\n    }\n    class OrderRevision {\n        <<seam>>\n        +verify() bool\n    }",
	)
	ft01 := "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
	fx.rewrite(ft01, ft01+"\n| FT-02 | OrderRevision; US-0001/AC-01; sample-module#read-view | 拒绝过期的订单更新；Reject: 旧版本覆盖已提交订单 |")
	fx.rewrite(
		"| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|",
		"| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n| PBT-01 | View | x | read(x) == x |",
	)
	base := fx.baseline()

	fx.rewrite("\n    class OrderRevision {\n        <<seam>>\n        +verify() bool\n    }", "")
	fx.rewrite("\n| FT-02 | OrderRevision; US-0001/AC-01; sample-module#read-view | 拒绝过期的订单更新；Reject: 旧版本覆盖已提交订单 |", "")
	fx.rewrite("\n- 订单修订号单调递增。", "")
	fx.rewrite("| PBT-01 | View | x | read(x) == x |", "| PBT-01 | View | x |  |")
	fx.rewrite("- **Seams**: `sample-module#read-view`", "- **Seams**: `sample-module#read-view`, `sample-module#new-unclaimed`")

	c, err := ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	hygieneErrs, err := VerifyAuthoredContractHygiene(fx.root, c, base)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(hygieneErrs, "sample: Seams entry sample-module#new-unclaimed is not anchored by any FT/PBT row") {
		t.Fatalf("expected unclaimed seam hygiene error, got %v", hygieneErrs)
	}
	mixedErrs, err := VerifyMixedContractCodeDelivery(fx.root, c, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"sample: mixed contract+code change must not delete base <<seam>> class OrderRevision; use a standalone Design Amendment MR",
		"sample: mixed contract+code change must not delete base check FT-02; use a standalone Design Amendment MR",
		"sample: mixed contract+code change must not empty PBT Hold on PBT-01; use a standalone Design Amendment MR",
		"sample: mixed contract+code change must not drop base 不变量与禁止漂移 entries (2 -> 1); use a standalone Design Amendment MR",
	} {
		if !slices.Contains(mixedErrs, want) {
			t.Fatalf("missing %q in %v", want, mixedErrs)
		}
	}

	fx.rewrite("- 读回与已提交结果一致。", "- 改写条目一。\n- 改写条目二。")
	c2, err := ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	replaceErrs, err := VerifyMixedContractCodeDelivery(fx.root, c2, base)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(replaceErrs, "sample: mixed contract+code change must not replace or delete base 不变量与禁止漂移 entries; use a standalone Design Amendment MR") {
		t.Fatalf("expected invariant replacement error, got %v", replaceErrs)
	}
}

func TestReferenceParsingAndValidationHelpers(t *testing.T) {
	ids, err := ParseCheckIDs("`FT-01..FT-03`, PBT-02, other/FT-09")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sortedSetKeys(ids), []string{"FT-01", "FT-02", "FT-03", "PBT-02"}) {
		t.Fatalf("ParseCheckIDs: got %v", sortedSetKeys(ids))
	}
	if _, err := ParseCheckIDs("FT-03..FT-01"); err == nil {
		t.Fatal("expected invalid range error")
	}

	qrefs, err := QualifiedReferences("see `orders/FT-01..FT-02, PBT-01` and `inventory/E2E-01`")
	if err != nil {
		t.Fatal(err)
	}
	wantQ := []QualifiedRef{
		{Slug: "inventory", Identity: "E2E-01"},
		{Slug: "orders", Identity: "FT-01"},
		{Slug: "orders", Identity: "FT-02"},
		{Slug: "orders", Identity: "PBT-01"},
	}
	if !slices.Equal(qrefs, wantQ) {
		t.Fatalf("QualifiedReferences: got %v, want %v", qrefs, wantQ)
	}

	acs := ACReferences("US-0001/AC-01, AC-02 and US-0002/AC-03")
	if !slices.Equal(sortedSetKeys(acs), []string{"US-0001/AC-01", "US-0001/AC-02", "US-0002/AC-03"}) {
		t.Fatalf("ACReferences: got %v", sortedSetKeys(acs))
	}
	exs := ExampleReferences("US-0001/EX-01, EX-02")
	if !slices.Equal(sortedSetKeys(exs), []string{"US-0001/EX-01", "US-0001/EX-02"}) {
		t.Fatalf("ExampleReferences: got %v", sortedSetKeys(exs))
	}
	if !IsTestPath("pkg/a/foo_test.go") || !IsTestPath("pkg/a/test_foo.py") || !IsTestPath("pkg/a/x.tests.ps1") || IsTestPath("pkg/a/foo.go") {
		t.Fatal("IsTestPath mismatch")
	}
}

func TestPesterLandingAndParameterisedEntries(t *testing.T) {
	fx := newRepoFixture(t)
	scriptRel := "pkg/sample/sample.tests.ps1"
	fx.claim(scriptRel, "{covers}\nDescribe 'TestPesterLanding' {\n    $x | Should -Be 1\n}\n")

	readiness := func() []string {
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyImplementationReadiness(fx.root, c, ReadinessOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return errs
	}

	for _, block := range []string{"Describe 'TestPesterLanding' {", `Context "TestPesterLanding" {`, "It 'TestPesterLanding' {"} {
		fx.write(scriptRel, "# @covers(sample/FT-01)\n"+block+"\n    $x | Should -Be 1\n}\n")
		if errs := readiness(); len(errs) != 0 {
			t.Fatalf("block %s expected clean readiness, got %v", block, errs)
		}
	}
	fx.write(scriptRel, "# @covers(sample/FT-01)\nDescribe 'TestPesterLanding' { }\n")
	if errs := readiness(); len(errs) == 0 || !containsSubstring(errs, "is stub") {
		t.Fatalf("expected stub error, got %v", errs)
	}
	fx.write(scriptRel, "# @covers(sample/FT-01)\nDescribe 'Other' {\n    1\n}\n")
	if errs := readiness(); len(errs) != 0 {
		t.Fatalf("expected clean readiness for Other, got %v", errs)
	}
	fx.write(scriptRel, "Describe 'Other' {\n    1\n}\n")
	if errs := readiness(); len(errs) == 0 || !strings.HasPrefix(errs[0], "sample/") || !containsSubstring(errs, "no @covers") {
		t.Fatalf("expected no @covers error naming sample/, got %v", errs)
	}

	ps1Path := filepath.Join(fx.root, "pkg", "sample", "sample.tests.ps1")
	for _, tc := range []struct {
		body string
		want string
	}{
		{"function SampleContract([switch]$PreflightOnly) {\n  Write-Output \"ran\"\n}\n", "ok"},
		{"function SampleContract {\n  Write-Output \"ran\"\n}\n", "ok"},
		{"function SampleContract([switch]$PreflightOnly) {}\n", "stub"},
		{"function OtherContract([switch]$Flag) {\n  Write-Output \"ran\"\n}\n", "missing"},
	} {
		if got := landing.TextState(ps1Path, tc.body, "SampleContract", false); got != tc.want {
			t.Fatalf("TextState(%q) = %q, want %q", tc.body, got, tc.want)
		}
	}
}

func TestDerivedTitleInvariantRefreshIsNotMixedDeliveryRewrite(t *testing.T) {
	fx := newRepoFixture(t)
	fx.rewrite("- 读回与已提交结果一致。", "- 按 US-0001/AC-01 读回与已提交结果一致。")
	base := fx.baseline()
	fx.rewrite("- 按 US-0001/AC-01 读回与已提交结果一致。", "- 按 US-0001/AC-01〔读回一致〕 读回与已提交结果一致。")
	fx.write("pkg/sample/view.py", "x = 1\n")
	c, err := ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	errs, err := VerifyMixedContractCodeDelivery(fx.root, c, base)
	if err != nil || len(errs) != 0 {
		t.Fatalf("got %v, %v", errs, err)
	}
	fx.rewrite("- 按 US-0001/AC-01〔读回一致〕 读回与已提交结果一致。", "- 按 US-0001/AC-01〔读回一致〕 放松读回要求。")
	c, err = ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	errs, err = VerifyMixedContractCodeDelivery(fx.root, c, base)
	want := "sample: mixed contract+code change must not replace or delete base 不变量与禁止漂移 entries; use a standalone Design Amendment MR"
	if err != nil || !slices.Contains(errs, want) {
		t.Fatalf("got %v, %v", errs, err)
	}
}

func TestLightweightMergedL3L4ContractVerification(t *testing.T) {
	newLightweightRepo := func(t *testing.T) (string, string) {
		t.Helper()
		root := t.TempDir()
		write := func(rel, content string) string {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}
		write("docs/user-story/US-0001-simple.md", "# US-0001\n\n## 2. 旅程锚点与切分类型\n\n| 切分类型 | 锚点 |\n|---|---|\n| Path | `UJ-01` |\n\n## 3. C3 Confirmation\n\n| ID | 规则 |\n|---|---|\n| `AC-01` | 示例规则 |\n")
		contractPath := write("docs/contracts/simple-contract.md", `# Simple L4 Contract

## 1. 契约边界

- **Contract slug**: `+"`simple`"+`
- **Non-goals**: 外部调度器不归本模块。
- **Implementation freedom**: 内部数据结构与日志格式。

### 不变量与禁止漂移

- 读回结果必须与已提交状态一致。

## 2. 设计图

### 类图

`+"```mermaid"+`
classDiagram
    class Runner {
        <<seam>>
        +Run() Result
    }
`+"```"+`

## 3. 验证账本

### FT

| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| `+"`FT-01`"+` | `+"`Runner`; `US-0001/AC-01`"+` | 执行并返回最新结果。Reject: 返回过期缓存或空结果 |

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
`)
		return root, contractPath
	}

	t.Run("valid lightweight contract without L3 passes VerifyContract and VerifyDesign", func(t *testing.T) {
		root, contractPath := newLightweightRepo(t)
		c, err := ParseContract(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		claims := map[string][]ClaimPair{"simple/FT-01": {{Path: "pkg/simple/runner_test.go", Symbol: "TestRunner"}}}
		errs, err := VerifyContract(root, c, VerifyOptions{Claims: claims})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected lightweight contract to pass, got errs=%v err=%v", errs, err)
		}
		designErrs, err := VerifyDesign(root, []string{contractPath}, DesignOptions{Claims: claims})
		if err != nil || len(designErrs) != 0 {
			t.Fatalf("expected VerifyDesign to pass in lightweight mode, got errs=%v err=%v", designErrs, err)
		}
	})

	t.Run("lightweight contract still enforces invariants, Reject, <<seam>> coverage, and path safety", func(t *testing.T) {
		root, contractPath := newLightweightRepo(t)
		raw, err := os.ReadFile(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		broken := strings.Replace(string(raw), "- 读回结果必须与已提交状态一致。", "", 1)
		broken = strings.Replace(broken, "Reject: 返回过期缓存或空结果", "忽略错误候选", 1)
		if err := os.WriteFile(contractPath, []byte(broken), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := ParseContract(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		claims := map[string][]ClaimPair{"simple/FT-01": {{Path: "../escape_test.go", Symbol: "TestEscape"}}}
		errs, err := VerifyContract(root, c, VerifyOptions{Claims: claims})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"不变量与禁止漂移",
			"Reject: <wrong candidate>",
			"outside module owned/shared prefixes",
		} {
			if !containsSubstring(errs, want) {
				t.Fatalf("expected %q in errors, got %v", want, errs)
			}
		}
	})

	t.Run("full mode with ownership.md still requires L3 module and Seams", func(t *testing.T) {
		root, contractPath := newLightweightRepo(t)
		ownPath := filepath.Join(root, "docs", "architecture", "ownership.md")
		if err := os.MkdirAll(filepath.Dir(ownPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ownPath, []byte("# Ownership\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := ParseContract(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(root, c, VerifyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"expected exactly one L3 module metadata declaration",
			"expected exactly one Seams metadata declaration",
		} {
			if !containsSubstring(errs, want) {
				t.Fatalf("expected %q in full-mode errors, got %v", want, errs)
			}
		}
	})
}

func TestContractFirstModeWithoutL2Stories(t *testing.T) {
	newContractFirstRepo := func(t *testing.T, body string) (string, string) {
		t.Helper()
		root := t.TempDir()
		contractPath := filepath.Join(root, "docs", "contracts", "retry-contract.md")
		if err := os.MkdirAll(filepath.Dir(contractPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(contractPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return root, contractPath
	}

	validBody := `# Retry 契约

## 1. 契约边界

- **Contract slug**: ` + "`retry`" + `
- **Non-goals**: 不覆盖跨服务调度
- **Implementation freedom**: 重试退避内部数据结构自由选择

### 不变量与禁止漂移

- 重试次数达到上限后必须停止并返回最后一次错误。

## 2. 设计图

### 类图

` + "```mermaid" + `
classDiagram
    class Retrier {
        <<seam>>
        +Do(fn) error
    }
` + "```" + `

## 3. 验证账本

### FT

| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| ` + "`FT-01`" + ` | ` + "`Retrier`" + ` | 超过最大重试次数停止并返回最终错误。Reject: 无限重试或吞掉最后一次错误 |

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
`

	t.Run("valid Contract-First contract without L2 or L3 passes VerifyContract and VerifyDesign", func(t *testing.T) {
		root, contractPath := newContractFirstRepo(t, validBody)
		c, err := ParseContract(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		claims := map[string][]ClaimPair{"retry/FT-01": {{Path: "pkg/retry/retry_test.go", Symbol: "TestRetrierStopsAtLimit"}}}
		errs, err := VerifyContract(root, c, VerifyOptions{Claims: claims})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected Contract-First contract to pass, got errs=%v err=%v", errs, err)
		}
		designErrs, err := VerifyDesign(root, []string{contractPath}, DesignOptions{Claims: claims})
		if err != nil || len(designErrs) != 0 {
			t.Fatalf("expected VerifyDesign to pass in Contract-First mode, got errs=%v err=%v", designErrs, err)
		}
	})

	t.Run("Contract-First rejects empty ledger and unresolved fake US/AC anchors", func(t *testing.T) {
		emptyLedger := strings.Replace(validBody, "| `FT-01` | `Retrier` | 超过最大重试次数停止并返回最终错误。Reject: 无限重试或吞掉最后一次错误 |\n", "", 1)
		root, contractPath := newContractFirstRepo(t, emptyLedger)
		c, err := ParseContract(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(root, c, VerifyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !containsSubstring(errs, "FT/PBT ledger must declare at least one FT or PBT row") {
			t.Fatalf("expected empty ledger rejection, got %v", errs)
		}

		fakeAC := strings.Replace(validBody, "`Retrier`", "`Retrier`; `US-0001/AC-99`", 1)
		root2, contractPath2 := newContractFirstRepo(t, fakeAC)
		c2, err := ParseContract(contractPath2)
		if err != nil {
			t.Fatal(err)
		}
		errs2, err := VerifyContract(root2, c2, VerifyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !containsSubstring(errs2, "unresolved User Story acceptance US-0001/AC-99") {
			t.Fatalf("expected unresolved US/AC rejection, got %v", errs2)
		}
	})

	t.Run("adding docs/user-story automatically restores strict US/AC anchor requirement", func(t *testing.T) {
		root, contractPath := newContractFirstRepo(t, validBody)
		storyPath := filepath.Join(root, "docs", "user-story", "US-0001-retry.md")
		if err := os.MkdirAll(filepath.Dir(storyPath), 0o755); err != nil {
			t.Fatal(err)
		}
		storyBody := "# US-0001 重试上限\n\n## 3. C3 Confirmation\n\n| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |\n|---|---|---|---|---|\n| AC-01 | 上限停止 | 可重试错误 | 超过上限 | 返回最终错误 |\n"
		if err := os.WriteFile(storyPath, []byte(storyBody), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := ParseContract(contractPath)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyContract(root, c, VerifyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !containsSubstring(errs, "FT/PBT ledger rows must anchor at least one US/AC") {
			t.Fatalf("expected strict US/AC requirement once stories exist, got %v", errs)
		}
	})
}
