package l4

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const graphA = "stateDiagram-v2\n" +
	"    [*] --> Idle\n" +
	"    Idle --> Inner2\n" +
	"    Idle --> Active\n" +
	"    state Active {\n" +
	"        [*] --> Inner1\n" +
	"        Inner1 --> Done\n" +
	"        Inner2 --> Done\n" +
	"    }\n" +
	"    Active --> [*]"

const unicodeChoiceChart = "stateDiagram-v2\n" +
	"    [*] --> 空闲\n" +
	"    空闲 : 等待用户发起\n" +
	"    空闲 --> 判定 : T-01 / T-02 merged\n" +
	"    state 判定 <<choice>>\n" +
	"    判定 --> 运行 : T-03 允许\n" +
	"    判定 --> 失败 : T-04 拒绝\n" +
	"    state 运行 {\n" +
	"        [*] --> 甲\n" +
	"        --\n" +
	"        [*] --> 乙\n" +
	"    }\n" +
	"    运行 --> [*]\n" +
	"    失败 --> [*]"

func writeTopoContract(t *testing.T, slug, invariants, stateDiagram, ledgerRows string) Contract {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "contracts", "demo-module")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, slug+"-contract.md")
	body := "# Demo Contract\n\n" +
		"## 1. 契约边界\n\n" +
		"- **Contract slug**: `" + slug + "`\n" +
		"- **L3 module**: `demo-module`\n" +
		"- **Seams**: `demo-module#seam-a`\n" +
		"- **Non-goals**: 无。\n" +
		"- **Implementation freedom**: 内部结构自由。\n\n" +
		"### 不变量与禁止漂移\n\n" +
		invariants + "\n\n" +
		"## 2. 设计图\n\n" +
		"```mermaid\nclassDiagram\n    class Demo {\n        <<seam>>\n    }\n```\n\n" +
		"```mermaid\n" + stateDiagram + "\n```\n\n" +
		"## 3. 验证账本\n\n" +
		"| ID | Seam 与上游锚点 | 规则与防线 |\n" +
		"| --- | --- | --- |\n" +
		ledgerRows + "\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := ParseContract(p)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func verifyTopoContract(t *testing.T, c Contract) []string {
	t.Helper()
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(c.Path))))
	errs, err := VerifyContract(root, c, VerifyOptions{
		Claims: map[string][]ClaimPair{},
		Stories: &StoryInventory{
			Acceptances:     map[string]struct{}{"US-0101/AC-01": {}},
			Examples:        map[string]map[string]struct{}{},
			RuleAcceptances: map[string]struct{}{},
		},
		Modules:   map[string]string{"demo-module": ""},
		Prefixes:  map[string][]string{},
		SeamNames: map[string]map[string]struct{}{"demo-module": {"seam-a": {}}},
		Index:     map[string]map[string]struct{}{c.Slug: CheckIDs(c)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

func TestAcceptsReachableTerminatingAndCompositeChartsWithCoveredIDs(t *testing.T) {
	c := writeTopoContract(
		t,
		"valid-demo",
		"- `INV-01`：运行态单调前进。",
		strings.Join([]string{
			"stateDiagram-v2",
			"    [*] --> Idle",
			"    Idle --> Active : T-01 start",
			"    state Active {",
			"        [*] --> Connecting",
			"        Connecting --> Connected : T-02 up",
			"    }",
			"    Active --> Stopped : T-03 stop",
			"    Stopped --> [*]",
		}, "\n"),
		"| `FT-01` | `US-0101/AC-01`、`Demo`、`T-01`、`T-02`、`T-03`、`INV-01` | Reject: 野边 |",
	)
	if errs := verifyTopoContract(t, c); len(errs) != 0 {
		t.Fatalf("expected no violations, got %v", errs)
	}
}

func TestRejectsUnreachableSelfLoopTrapDuplicateAndUncoveredIDs(t *testing.T) {
	c := writeTopoContract(
		t,
		"broken-demo",
		"- `INV-01`：主不变量。\n- `INV-01`：重复声明。\n- `INV-02`：未覆盖不变量。",
		strings.Join([]string{
			"stateDiagram-v2",
			"    [*] --> Checking",
			"    Checking --> ResultUnknown : T-01 lost lock",
			"    ResultUnknown --> ResultUnknown : T-01 self loop only",
			"    Orphan --> Checking : T-02 never entered",
		}, "\n"),
		"| `FT-01` | `US-0101/AC-01`、`Demo`、`T-01`、`INV-01` | Reject: 卡死 |",
	)
	rep := AnalyzeContract(c)
	if !slices.Equal(rep.Unreachable, []string{"Orphan"}) {
		t.Fatalf("unreachable: got %v", rep.Unreachable)
	}
	if !slices.Contains(rep.DeadEnds, "ResultUnknown") {
		t.Fatalf("dead ends missing ResultUnknown: %v", rep.DeadEnds)
	}
	if !slices.Equal(rep.DuplicateIDs, []string{"INV-01", "T-01"}) {
		t.Fatalf("duplicates: got %v", rep.DuplicateIDs)
	}
	if !slices.Equal(rep.UncoveredEdges, []string{"T-02"}) {
		t.Fatalf("uncovered edges: got %v", rep.UncoveredEdges)
	}
	if !slices.Equal(rep.UncoveredInvariants, []string{"INV-02"}) {
		t.Fatalf("uncovered invariants: got %v", rep.UncoveredInvariants)
	}
	errs := verifyTopoContract(t, c)
	for _, want := range []string{"unreachable state `Orphan`", "dead-end state `ResultUnknown`", "duplicate formal identifier `INV-01`"} {
		if !containsSubstring(errs, want) {
			t.Fatalf("expected %q in %v", want, errs)
		}
	}
}

func TestRejectsDiagramMissingRootInitialTransition(t *testing.T) {
	c := writeTopoContract(
		t,
		"no-init",
		"- 无编号不变量。",
		"stateDiagram-v2\n    Alpha --> Beta\n    Beta --> [*]",
		"| `FT-01` | `US-0101/AC-01`、`Demo` | Reject: 空初态 |",
	)
	rep := AnalyzeContract(c)
	if !slices.Equal(rep.MissingInitialCharts, []int{1}) {
		t.Fatalf("missing initial charts: got %v", rep.MissingInitialCharts)
	}
	if errs := verifyTopoContract(t, c); !containsSubstring(errs, "without an initial") {
		t.Fatalf("expected missing initial violation, got %v", errs)
	}
}

func TestAcceptsOrthogonalTopLevelCompositesAndIgnoresCrossRefINV(t *testing.T) {
	c := writeTopoContract(
		t,
		"orthogonal-demo",
		"- `INV-01`：主不变量。\n- 补充说明引用 `INV-01` 不算重复声明。",
		strings.Join([]string{
			"stateDiagram-v2",
			`    state "订单子机" as Order {`,
			"        [*] --> Pending",
			"        Pending --> Confirmed",
			"        Confirmed --> [*]",
			"    }",
			`    state "库存子机" as Stock {`,
			"        [*] --> Available",
			"        Available --> Reserved",
			"        Reserved --> Available",
			"        Ghost --> Available",
			"    }",
			"    note right of Stock",
			"        说明文本",
			"    end note",
		}, "\n"),
		"| `FT-01` | `US-0101/AC-01`、`Demo`、`INV-01` | Reject: 孤立态 |",
	)
	rep := AnalyzeContract(c)
	if len(rep.MissingInitialCharts) != 0 || len(rep.DuplicateIDs) != 0 {
		t.Fatalf("unexpected missing/dup: %+v", rep)
	}
	if !slices.Equal(rep.Unreachable, []string{"Ghost"}) {
		t.Fatalf("unreachable: got %v", rep.Unreachable)
	}
}

func TestReachabilityDeterministicWhenDescendantPrecedesCompositeEntry(t *testing.T) {
	chart := ParseStateDiagram(graphA, 1)
	for range 12 {
		unreach := sortedSetKeys(setDifference(chart.States, ReachableStates(chart)))
		if len(unreach) != 0 {
			t.Fatalf("expected all states reachable, got unreachable %v", unreach)
		}
	}
}

func TestStateScopingRules(t *testing.T) {
	cases := []struct {
		name        string
		diagram     string
		wantParents map[string]string
	}{
		{
			name: "root state referenced inside composite keeps root scope",
			diagram: strings.Join([]string{
				"stateDiagram-v2",
				"    [*] --> Idle",
				"    Idle --> Active",
				"    state Active {",
				"        [*] --> Working",
				"        Working --> Idle",
				"    }",
				"    Active --> Stopped",
				"    Stopped --> [*]",
			}, "\n"),
			wantParents: map[string]string{"Working": "Active"},
		},
		{
			name: "explicit state declared inside composite keeps composite scope",
			diagram: strings.Join([]string{
				"stateDiagram-v2",
				"    [*] --> Outer",
				"    Outer --> Inner",
				"    state Outer {",
				"        state Inner",
				"        [*] --> Inner",
				"    }",
				"    Outer --> [*]",
			}, "\n"),
			wantParents: map[string]string{"Inner": "Outer"},
		},
		{
			name: "implicit state referenced in composite then root hoists to root",
			diagram: strings.Join([]string{
				"stateDiagram-v2",
				"    [*] --> Active",
				"    state Active {",
				"        [*] --> Working",
				"        Working --> Idle",
				"    }",
				"    Idle --> Active",
				"    Idle --> [*]",
			}, "\n"),
			wantParents: map[string]string{"Working": "Active"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chart := ParseStateDiagram(tc.diagram, 1)
			if !reflect.DeepEqual(chart.Parents, tc.wantParents) {
				t.Fatalf("parents: got %v, want %v", chart.Parents, tc.wantParents)
			}
		})
	}
}

func TestAcceptsUnicodeIDsDescriptionsRegionsChoiceAndMultiEdgeIDs(t *testing.T) {
	c := writeTopoContract(
		t,
		"unicode-demo",
		"- 无编号不变量。",
		unicodeChoiceChart,
		"| `FT-01` | `US-0101/AC-01`、`Demo`、`T-01`、`T-02`、`T-03`、`T-04` | Reject: 野边 |",
	)
	if errs := verifyTopoContract(t, c); len(errs) != 0 {
		t.Fatalf("expected no violations, got %v", errs)
	}
	chart := ChartStateDiagrams(c)[0]
	if len(chart.UnparsedLines) != 0 {
		t.Fatalf("unexpected unparsed lines: %v", chart.UnparsedLines)
	}
	if _, ok := chart.ChoiceStates["判定"]; !ok || len(chart.ChoiceStates) != 1 {
		t.Fatalf("choice states: got %v", chart.ChoiceStates)
	}
	if !slices.Equal(chart.Transitions[0].EdgeIDs, []string{"T-01", "T-02"}) || chart.Transitions[0].EdgeID != "T-01" {
		t.Fatalf("first transition: %+v", chart.Transitions[0])
	}
}

func TestSecondAndBoundaryEdgeIDsCountForCoverageAndDuplicates(t *testing.T) {
	c := writeTopoContract(
		t,
		"multi-id",
		"- 无编号不变量。",
		strings.Join([]string{
			"stateDiagram-v2",
			"    [*] --> A : T-01 boot",
			"    A --> B : T-02 / T-03",
			"    B --> [*] : T-02 / T-09",
			"    classDef bad fill:#f00,color:white",
			"    class B bad",
			"    style A fill:#0f0",
		}, "\n"),
		"| `FT-01` | `US-0101/AC-01`、`Demo`、`T-01`、`T-02` | Reject: 野边 |",
	)
	rep := AnalyzeContract(c)
	if len(rep.UnparsedLines) != 0 {
		t.Fatalf("unexpected unparsed lines: %v", rep.UnparsedLines)
	}
	if !slices.Equal(rep.UncoveredEdges, []string{"T-03", "T-09"}) {
		t.Fatalf("uncovered edges: got %v", rep.UncoveredEdges)
	}
	if !slices.Equal(rep.DuplicateIDs, []string{"T-02"}) {
		t.Fatalf("duplicate IDs: got %v", rep.DuplicateIDs)
	}
}

func TestRejectsUnrecognizedLinesAndSemicolonTruncatedLabels(t *testing.T) {
	c := writeTopoContract(
		t,
		"garbage",
		"- 无编号不变量。",
		strings.Join([]string{
			"stateDiagram-v2",
			"    [*] --> Idle",
			"    Idle -> Active",
			"    stat Busy {",
			"    Idle --> Done : first; second",
			"    Done --> [*] : escaped #59; entity",
		}, "\n"),
		"| `FT-01` | `US-0101/AC-01`、`Demo` | Reject: 垃圾行 |",
	)
	chart := ChartStateDiagrams(c)[0]
	wantUnparsed := []LineFinding{{Line: 3, Text: "Idle -> Active"}, {Line: 4, Text: "stat Busy {"}}
	if !reflect.DeepEqual(chart.UnparsedLines, wantUnparsed) {
		t.Fatalf("unparsed: got %v, want %v", chart.UnparsedLines, wantUnparsed)
	}
	wantSemi := []LineFinding{{Line: 5, Text: "first; second"}}
	if !reflect.DeepEqual(chart.SemicolonLabels, wantSemi) {
		t.Fatalf("semicolons: got %v, want %v", chart.SemicolonLabels, wantSemi)
	}
	viols := verifyTopoContract(t, c)
	if !slices.Contains(viols, "garbage: stateDiagram #1:3 unrecognized syntax `Idle -> Active`") {
		t.Fatalf("missing line 3 violation: %v", viols)
	}
	if !slices.Contains(viols, "garbage: stateDiagram #1:4 unrecognized syntax `stat Busy {`") {
		t.Fatalf("missing line 4 violation: %v", viols)
	}
	if !containsSubstring(viols, "#1:5") || !containsSubstring(viols, "`;`") {
		t.Fatalf("missing semicolon violation: %v", viols)
	}
	if len(viols) != 3 {
		t.Fatalf("expected 3 violations, got %d: %v", len(viols), viols)
	}
}
