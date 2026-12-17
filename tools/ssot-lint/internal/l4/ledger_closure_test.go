package l4

import (
	"slices"
	"strings"
	"testing"
)

func verifyFixture(t *testing.T, fx *repoFixture) []string {
	t.Helper()
	c, err := ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	errs, err := VerifyContract(fx.root, c, VerifyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

func requireOrphanAC01(t *testing.T, fx *repoFixture) {
	t.Helper()
	errs, err := OrphanAcceptanceViolations(fx.root)
	want := []string{"US-0001/AC-01: no Contract FT/PBT row proves this User Story acceptance"}
	if err != nil || !slices.Equal(errs, want) {
		t.Fatalf("got %v, %v", errs, err)
	}
}

func TestLedgerDerivedAcceptanceClosure(t *testing.T) {
	t.Run("ledger row referencing nonexistent AC is rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-0001/AC-01;", "View; US-0001/AC-99;")
		if errs := verifyFixture(t, fx); !slices.Contains(errs, "sample: unresolved User Story acceptance US-0001/AC-99") {
			t.Fatalf("got %v", errs)
		}
	})

	t.Run("contract without ledger AC is rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-0001/AC-01;", "View;")
		if errs := verifyFixture(t, fx); !slices.Contains(errs, "sample: FT/PBT ledger rows must anchor at least one US/AC") {
			t.Fatalf("got %v", errs)
		}
		requireOrphanAC01(t, fx)
	})

	t.Run("legacy row in another contract is not proof", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-0001/AC-01; sample-module#read-view", "View; sample-module#read-view")
		fx.write("docs/contracts/sample-module/peer-contract.md", "# Peer\n\n## 3. 验证账本\n\n### FT\n\n| ID | Seam 与上游锚点 | 规则与防线 | Test |\n|---|---|---|---|\n| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效；Reject: 错代际 | pkg/sample/peer_test.py :: test_peer |\n")
		requireOrphanAC01(t, fx)
	})

	t.Run("design blocked only in PBT hold is not proof", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-0001/AC-01; sample-module#read-view", "View; sample-module#read-view")
		fx.rewrite("| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|", "| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n| PBT-01 | US-0001/AC-01 | 任意输入 | `design_blocked`：读回一致 |")
		requireOrphanAC01(t, fx)
	})

	t.Run("derived title backticks do not add anchor identifiers", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-0001/AC-01; sample-module#read-view", "`US-0001/AC-01`〔`View` 与 `RecoveryState` 读回〕; sample-module#read-view")
		errs := verifyFixture(t, fx)
		if !slices.Contains(errs, "sample: uncovered <<seam>> class View; name it in an FT row") {
			t.Fatalf("got %v", errs)
		}
		for _, err := range errs {
			if strings.Contains(err, "anchor `") {
				t.Fatalf("unexpected anchor identifier error: %v", errs)
			}
		}
	})

	t.Run("derived titles in assertion hold and prose are inert", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("有效输入读回提交结果；Reject: 错代际", "覆盖 US-0001/AC-01〔包含 Reject: 的规则名〕")
		errs := verifyFixture(t, fx)
		if !slices.Contains(errs, "sample: FT-01 规则与防线 must include `Reject: <wrong candidate>`") {
			t.Fatalf("got %v", errs)
		}
		fx.rewrite("覆盖 US-0001/AC-01〔包含 Reject: 的规则名〕", "覆盖 US-0001/AC-01〔含 design_blocked 的规则名〕；Reject: 错代际")
		if errs := verifyFixture(t, fx); len(errs) != 0 {
			t.Fatalf("got %v", errs)
		}
		if errs, err := OrphanAcceptanceViolations(fx.root); err != nil || len(errs) != 0 {
			t.Fatalf("got %v, %v", errs, err)
		}
	})

	t.Run("canonical C3 AC table excludes illustrative tables", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/user-story/US-0001-sample.md", "# US-0001 示例\n\n## 1. C1 Card\n\n| AC ID | 说明 |\n|---|---|\n| AC-98 | 节外示意 |\n\n## 3. C3 Confirmation\n\n| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |\n|---|---|---|---|---|\n| AC-01 | 读回一致 | 已就绪 | 请求 | 读回一致 |\n\n| AC ID | 规则名 | 备注 |\n|---|---|---|\n| AC-99 | 节内示意 | 仅说明 |\n")
		if errs, err := OrphanAcceptanceViolations(fx.root); err != nil || len(errs) != 0 {
			t.Fatalf("got %v, %v", errs, err)
		}
		fx.rewrite("View; US-0001/AC-01;", "View; US-0001/AC-01; US-0001/AC-98; US-0001/AC-99;")
		errs := verifyFixture(t, fx)
		for _, want := range []string{"sample: unresolved User Story acceptance US-0001/AC-98", "sample: unresolved User Story acceptance US-0001/AC-99"} {
			if !slices.Contains(errs, want) {
				t.Fatalf("missing %q in %v", want, errs)
			}
		}
	})

	t.Run("prefixed and extended AC tokens are not proof", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("View; US-0001/AC-01; sample-module#read-view", "View; XUS-0001/AC-01; US-0001/AC-010; US-0001/AC-01０; sample-module#read-view")
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.AcceptedACs) != 0 || len(ProvedAcceptances(c)) != 0 {
			t.Fatalf("accepted=%v proved=%v", c.AcceptedACs, ProvedAcceptances(c))
		}
		requireOrphanAC01(t, fx)
		refs := ACReferences("US-0001/AC-01; AC-02; US-0002/AC-01; AC-03")
		want := []string{"US-0001/AC-01", "US-0001/AC-02", "US-0002/AC-01", "US-0002/AC-03"}
		if !slices.Equal(sortedSetKeys(refs), want) {
			t.Fatalf("got %v", sortedSetKeys(refs))
		}
	})

	t.Run("EX parent cell prose keeps bare parent", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/user-story/US-0001-sample.md", "# US-0001 示例\n\n| AC ID | 场景类型 | 验收 |\n|---|---|---|\n| AC-01 | 主路径 | 读回一致 |\n| AC-02 | 分支 | 拒绝一致 |\n\n| EX ID | AC | 示例 |\n|---|---|---|\n| EX-01 | AC-02（US-East 区域恢复） | 失败读回 |\n")
		inv, err := StoryIndex(fx.root)
		if err != nil {
			t.Fatal(err)
		}
		if parents := inv.Examples["US-0001/EX-01"]; len(parents) != 1 {
			t.Fatalf("parents=%v", parents)
		} else if _, ok := parents["US-0001/AC-02"]; !ok {
			t.Fatalf("parents=%v", parents)
		}
		fx.rewrite("FT-01 | View; US-0001/AC-01;", "FT-01 | View; US-0001/AC-01; US-0001/AC-02; US-0001/EX-01;")
		if errs := verifyFixture(t, fx); len(errs) != 0 {
			t.Fatalf("got %v", errs)
		}
		fx.rewrite("US-0001/AC-01; US-0001/AC-02; US-0001/EX-01;", "US-0001/AC-01; US-0001/EX-01;")
		want := "sample: FT-01 cites US-0001/EX-01 without its parent US-0001/AC-02 on the same row"
		if errs := verifyFixture(t, fx); !slices.Contains(errs, want) {
			t.Fatalf("got %v", errs)
		}
	})

	t.Run("derived titles in sequence and state diagrams are inert", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("## 3. 验证账本", "### 时序图\n\n```mermaid\nsequenceDiagram\n    participant A\n    participant B\n    alt US-0001/AC-01〔读回一致〕\n        A->>B: read\n    end\n```\n\n### 状态图\n\n```mermaid\nstateDiagram-v2\n    [*] --> Ready\n    Ready --> Ready: T-01 retry\n    Ready --> Done: T-02 US-0001/AC-01〔含 T-01 规则名〕\n    Done --> [*]\n```\n\n## 3. 验证账本")
		fx.rewrite("View; US-0001/AC-01; sample-module#read-view", "View; alt: US-0001/AC-01〔读回一致〕; T-01; T-02; sample-module#read-view")
		if errs := verifyFixture(t, fx); len(errs) != 0 {
			t.Fatalf("got %v", errs)
		}
	})

	t.Run("legacy acceptance metadata is forbidden", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.rewrite("- **L3 module**: `sample-module`", "- **L3 module**: `sample-module`\n- **User Story acceptance** : `US-0001/AC-01`")
		want := "sample: User Story acceptance metadata is forbidden; AC anchors derive from FT/PBT ledger rows"
		if errs := verifyFixture(t, fx); !slices.Contains(errs, want) {
			t.Fatalf("got %v", errs)
		}
	})
}
