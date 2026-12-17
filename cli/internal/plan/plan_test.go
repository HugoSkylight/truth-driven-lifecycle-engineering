package plan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const (
	fixtureRelContract = "docs/contracts/sample-module/sample-contract.md"

	fixtureContract = `# 示例 L4 Contract

## 1. 契约边界

- **Contract slug**: ` + "`sample`" + `
- **L3 module**: ` + "`sample-module`" + `
- **Seams**: ` + "`sample-module#read-view`" + `
- **Non-goals**: 不实现 ` + "`peer-module`" + ` 的写入面。
- **Implementation freedom**: 内部数据结构自由。

### 不变量与禁止漂移

- 读回与已提交结果一致。

## 2. 设计图

### 类图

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
| FT-03 | View; US-0001/AC-01 | 拒绝过期提交；Reject: 过期写入 |

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
`

	fixtureModule = `# 示例模块

- **Carrier**: ` + "`sample-module`" + `

## Ownership

| 类型 | 路径前缀 |
|---|---|
| owned | ` + "`src/**`" + ` |
| owned | ` + "`pkg/sample/**`" + ` |

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | external:caller | read-view | 当前读回 |
`

	fixtureStory = `# US-0001 示例

| AC ID | 场景类型 | 验收 |
|---|---|---|
| AC-01 | Path | 读回一致 |
`

	parentPlan = `# Delivery Plan

## Design baseline

- Target: ` + "`master@0123456789abcdef0123456789abcdef01234567`" + `
- Contracts:
- ` + "`docs/contracts/sample-module/sample-contract.md`" + `

## Delivery DAG

| Unit | Modules | Write surface | Contract / checks | Depends on | Track (!MR or #Child) |
|---|---|---|---|---|---|
| U-01 | ` + "`sample-module`" + ` | ` + "`tests/`" + ` | ` + "`sample/FT-01`" + ` | none | !1 |
| U-02 | ` + "`sample-module`" + ` | ` + "`docs/`" + ` | ` + "`sample/FT-03`" + ` | U-01 | !2 |
`
)

func treePlan() string {
	s := strings.ReplaceAll(parentPlan, "master@", "feature/root@")
	s = strings.Replace(s, "## Delivery DAG", "## Delivery carrier\n\n- Scope: `US-0101`\n- Root MR: !4\n\n## Delivery DAG", 1)
	s = strings.Replace(s, "| Depends on | Track", "| Depends on | Target | Track", 1)
	s = strings.Replace(s, "|---|---|---|---|---|---|", "|---|---|---|---|---|---|---|", 1)
	s = strings.Replace(s, "| none | !1 |", "| none | `feature/parent@0123456` | !1 |", 1)
	s = strings.Replace(s, "| U-01 | !2 |", "| none | | !2 |", 1)
	return s + "| U-03 | `sample-module` | `cmd/` | `sample/FT-02` | U-01 | | !3 |\n"
}

func newPlanFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		fixtureRelContract:                           fixtureContract,
		"docs/architecture/modules/sample-module.md": fixtureModule,
		"docs/user-story/US-0001-sample.md":          fixtureStory,
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	return root
}

type shaPair struct {
	sha        string
	descendant string
}

type treeGitLab struct {
	mrs             map[int]MergeRequest
	branches        map[string]map[string]struct{}
	rootAncestors   map[string]struct{}
	description     string
	untrackedRoots  []MergeRequest
	issueErr        error
	issues          map[int]Issue
	mergeRequestsFn func(iid int) ([]MergeRequest, error)
	firstParentFn   func(sha string) (string, error)
	isAncestorFn    func(sha, descendant string) (bool, error)
	project         Project
}

func mergedMR(iid int, source, target string) MergeRequest {
	sha := fmt.Sprintf("merge-%d", iid)
	return MergeRequest{
		IID:             iid,
		State:           "merged",
		SourceProjectID: 42,
		TargetProjectID: 42,
		SourceBranch:    source,
		TargetBranch:    target,
		SHA:             sha,
		MergeCommitSHA:  sha,
		MergedAt:        fmt.Sprintf("2026-01-01T00:00:0%d+00:00", iid),
	}
}

func strSet(items ...string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, item := range items {
		m[item] = struct{}{}
	}
	return m
}

func newTreeGitLab(rootMerged bool) *treeGitLab {
	mr1 := mergedMR(1, "feature/leaf", "feature/parent")
	mr2 := mergedMR(2, "feature/parent", "feature/root")
	mr3 := mergedMR(3, "feature/peer", "feature/root")
	mr3.DiffRefs = &DiffRefs{StartSHA: "merge-2"}
	mr4 := mergedMR(4, "feature/root", "master")
	mr4.SHA = "root-head"
	if !rootMerged {
		mr4.State = "opened"
	}
	return &treeGitLab{
		mrs: map[int]MergeRequest{1: mr1, 2: mr2, 3: mr3, 4: mr4},
		branches: map[string]map[string]struct{}{
			"merge-1": strSet("feature/root"),
			"merge-2": strSet("feature/root"),
			"merge-3": strSet("feature/root"),
			"merge-4": strSet("master"),
		},
		rootAncestors: strSet("merge-1", "merge-2", "merge-3"),
		description:   treePlan(),
		project:       Project{ID: 42, DefaultBranch: "master"},
	}
}

func (g *treeGitLab) Issue(iid int) (Issue, error) {
	if g.issueErr != nil {
		return Issue{}, g.issueErr
	}
	if g.issues != nil {
		if iss, ok := g.issues[iid]; ok {
			return iss, nil
		}
	}
	return Issue{IID: iid, Description: g.description, Labels: []string{"work: started"}}, nil
}

func (g *treeGitLab) ProjectInfo() (Project, error) {
	return g.project, nil
}

func (g *treeGitLab) MergeRequest(iid int) (MergeRequest, error) {
	mr, ok := g.mrs[iid]
	if !ok {
		return MergeRequest{}, fmt.Errorf("mr !%d not found", iid)
	}
	return mr, nil
}

func (g *treeGitLab) MergeRequests(iid int) ([]MergeRequest, error) {
	if g.mergeRequestsFn != nil {
		return g.mergeRequestsFn(iid)
	}
	return nil, nil
}

func (g *treeGitLab) FindRootMRs(source, target string, projectID int) ([]MergeRequest, error) {
	var out []MergeRequest
	for _, mr := range g.untrackedRoots {
		if mr.SourceBranch == source && mr.TargetBranch == target && mr.TargetProjectID == projectID {
			out = append(out, mr)
		}
	}
	return out, nil
}

func (g *treeGitLab) CommitBranches(sha string) (map[string]struct{}, error) {
	b, ok := g.branches[sha]
	if !ok {
		return nil, fmt.Errorf("branches for %s not found", sha)
	}
	return b, nil
}

func (g *treeGitLab) defaultIsAncestor(sha, descendant string) bool {
	if sha == descendant {
		return true
	}
	if descendant == "root-head" {
		if _, ok := g.rootAncestors[sha]; ok {
			return true
		}
	}
	pairs := map[shaPair]struct{}{
		{"root-head", "merge-4"}: {},
		{"merge-1", "merge-2"}:   {},
		{"merge-1", "merge-3"}:   {},
	}
	_, ok := pairs[shaPair{sha, descendant}]
	return ok
}

func (g *treeGitLab) IsAncestor(sha, descendant string) (bool, error) {
	if g.isAncestorFn != nil {
		return g.isAncestorFn(sha, descendant)
	}
	return g.defaultIsAncestor(sha, descendant), nil
}

func (g *treeGitLab) FirstParent(sha string) (string, error) {
	if g.firstParentFn != nil {
		return g.firstParentFn(sha)
	}
	return "", nil
}

func runTreeEval(t *testing.T, root string, g *treeGitLab) (int, string) {
	t.Helper()
	issue, err := g.Issue(42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	res, err := Evaluate(root, issue.Description, true, g, issue, FrontierOptions{})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	return res.ExitCode, strings.Join(res.Lines, "\n") + "\n"
}

func hasSubstring(items []string, sub string) bool {
	for _, item := range items {
		if strings.Contains(item, sub) {
			return true
		}
	}
	return false
}

func TestCurrentPlanIsValid(t *testing.T) {
	root := newPlanFixture(t)
	errs, _, err := CheckDraftStructure(root, parentPlan)
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

func TestTemplateColumnNamesAreAccepted(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.ReplaceAll(parentPlan, "Contract / checks", "Contract checks")
	p = strings.ReplaceAll(p, "Track (!MR or #Child)", "Track")
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

func TestDeclaredContractRequiresAClaim(t *testing.T) {
	root := newPlanFixture(t)
	errs, err := CoverageViolations(root, parentPlan, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sample: declared Contract has no claimed ledger checks"}
	if !reflect.DeepEqual(errs, want) {
		t.Fatalf("got %v, want %v", errs, want)
	}
}

func TestReferenceOnlyPathsDoNotDeclareScope(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "- Contracts:", "- Reference: `docs/contracts/peer/missing-contract.md`\n- Contracts:", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

func TestUnknownModuleIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "`sample-module`", "`absent-module`", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "Modules") {
		t.Fatalf("expected Modules error, got %v", errs)
	}
}

func TestParallelWriteSurfaceOverlapIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "| U-02 | `sample-module` | `docs/` |", "| U-02 | `sample-module` | `tests/` |", 1)
	p = strings.Replace(p, "| U-01 | !2 |", "| none | !2 |", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "parallel Write surface overlap") {
		t.Fatalf("expected write surface overlap, got %v", errs)
	}
}

func TestParallelLedgerClaimOverlapIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "`sample/FT-03`", "`sample/FT-01`", 1)
	p = strings.Replace(p, "| U-01 | !2 |", "| none | !2 |", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	want := "U-01/U-02: parallel ledger claims overlap: [('sample', 'FT-01')]"
	if !hasSubstring(errs, want) {
		t.Fatalf("expected %q, got %v", want, errs)
	}
}

func TestMissingWriteSurfaceIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "| U-01 | `sample-module` | `tests/` |", "| U-01 | `sample-module` |  |", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "Write surface is required") {
		t.Fatalf("expected Write surface is required, got %v", errs)
	}
}

func TestRetiredCheckIDIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "`sample/FT-01`", "`sample/C-01`", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "invalid Contract reference 'C-01'") {
		t.Fatalf("expected invalid Contract reference, got %v", errs)
	}
}

func TestLedgerMinusClaimedIsReported(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "`sample/FT-03`", "`sample/FT-01`", 1)
	errs, units, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	def, err := DeferredChecks(root, units)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"sample": {"FT-02", "FT-03"}}
	if !reflect.DeepEqual(def, want) {
		t.Fatalf("got %v, want %v", def, want)
	}
}

func TestDraftReportsDeferredChecks(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "`sample/FT-03`", "`sample/FT-01`", 1)
	res, err := Evaluate(root, p, false, nil, Issue{}, FrontierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit=%d lines=%v", res.ExitCode, res.Lines)
	}
	if !hasSubstring(res.Lines, "DEFERRED: sample: ledger - claimed: FT-02, FT-03") {
		t.Fatalf("missing DEFERRED line: %v", res.Lines)
	}
}

func TestNestedReferenceIsNotImplementationScope(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "- `docs/contracts/sample-module/sample-contract.md`", "  - `docs/contracts/peer/missing-contract.md`", 1)
	if got := DeclaredContractPaths(p); len(got) != 0 {
		t.Fatalf("expected empty declared paths, got %v", got)
	}
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

func TestMissingDeclaredContractIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "docs/contracts/sample-module/sample-contract.md", "docs/contracts/sample-module/absent-contract.md", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "does not exist") {
		t.Fatalf("expected does not exist, got %v", errs)
	}
}

func TestLegacyDeclaredContractPathReadsMigratedContract(t *testing.T) {
	root := newPlanFixture(t)
	legacyRoot := "docs/architecture/archive"
	legacy := legacyRoot + "/sample-module/sample-contract.md"
	if err := os.WriteFile(filepath.Join(root, "docs/.ssot.json"), []byte(`{"legacy_contract_root":"`+legacyRoot+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p := strings.Replace(parentPlan, "- `docs/contracts/sample-module/sample-contract.md`", "- `"+legacy+"`", 1)
	if got := DeclaredContractPaths(p); !reflect.DeepEqual(got, []string{legacy}) {
		t.Fatalf("got %v, want [%s]", got, legacy)
	}
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

func TestLegacyDeclaredContractPathMustStillExist(t *testing.T) {
	root := newPlanFixture(t)
	legacyRoot := "docs/architecture/archive"
	legacy := legacyRoot + "/sample-module/absent-contract.md"
	if err := os.WriteFile(filepath.Join(root, "docs/.ssot.json"), []byte(`{"legacy_contract_root":"`+legacyRoot+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p := strings.Replace(parentPlan, "- `docs/contracts/sample-module/sample-contract.md`", "- `"+legacy+"`", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "does not exist") {
		t.Fatalf("expected does not exist, got %v", errs)
	}
}

func TestUnmanagedDeclaredContractPathRejectedWithoutConfiguration(t *testing.T) {
	root := newPlanFixture(t)
	legacy := "docs/architecture/archive/sample-module/sample-contract.md"
	p := strings.Replace(parentPlan, "- `docs/contracts/sample-module/sample-contract.md`", "- `"+legacy+"`", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "does not exist") {
		t.Fatalf("expected unmanaged path rejection, got %v", errs)
	}
}

func TestCycleIsRejected(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(parentPlan, "| none | !1 |", "| U-02 | !1 |", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "cycle") {
		t.Fatalf("expected cycle error, got %v", errs)
	}
}

func TestLiveFrontierSurfacesEnvironmentErrors(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.issueErr = errors.New("no network")
	g.description = strings.Replace(parentPlan, "!1", "#10", 1)
	issue := Issue{IID: 42, Description: g.description, Labels: []string{}}
	if _, err := Evaluate(root, g.description, true, g, issue, FrontierOptions{}); err == nil || !strings.Contains(err.Error(), "no network") {
		t.Fatalf("expected Evaluate environment error, got %v", err)
	}
}

func TestConfiguredIssueStatusLabels(t *testing.T) {
	custom := map[string][]string{
		"blocked": {"work::halted"},
		"running": {"work::active", "work::started"},
	}
	tests := []struct {
		name       string
		labels     []string
		configured map[string][]string
		childState string
		want       string
	}{
		{name: "empty configuration ignores unbound labels", labels: []string{"triage: deferred", "work: started"}, want: "runnable"},
		{name: "custom blocked label", labels: []string{"work::halted"}, configured: custom, want: "blocked"},
		{name: "custom running alias", labels: []string{"work::started"}, configured: custom, want: "running"},
		{name: "custom configuration ignores unbound labels", labels: []string{"triage: deferred", "work: started"}, configured: custom, want: "runnable"},
		{name: "closed child remains blocked without labels", configured: custom, childState: "closed", want: "blocked"},
		{name: "closed child overrides configured running label", labels: []string{"work::active"}, configured: custom, childState: "closed", want: "blocked"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newTreeGitLab(false)
			unit := Unit{Identity: "U-01"}
			issue := Issue{IID: 42, State: "opened", Labels: tc.labels}
			if tc.childState != "" {
				unit.ChildIID = 10
				issue.IID = 10
				issue.State = tc.childState
				g.issues = map[int]Issue{10: issue}
			}
			states, err := CurrentStates(g, []Unit{unit}, "main", nil, nil, 42, issue, tc.configured)
			if err != nil {
				t.Fatal(err)
			}
			if len(states) != 1 || states[0].State != tc.want {
				t.Fatalf("states=%+v want=%s", states, tc.want)
			}
		})
	}
}

func TestCustomStatusConfigKeepsNativeMRStatesOnNonMasterDefault(t *testing.T) {
	root := newPlanFixture(t)
	oneUnitPlan := parentPlan[:strings.Index(parentPlan, "| U-02 |")]
	for _, tc := range []struct {
		mrState string
		want    string
	}{
		{mrState: "closed", want: "runnable"},
		{mrState: "merged", want: "done"},
	} {
		t.Run(tc.mrState, func(t *testing.T) {
			g := newTreeGitLab(false)
			g.description = strings.ReplaceAll(oneUnitPlan, "master@", "main@")
			g.project.DefaultBranch = "main"
			mr := g.mrs[1]
			mr.State = tc.mrState
			mr.TargetBranch = "main"
			g.mrs[1] = mr
			g.branches["merge-1"] = strSet("main")
			issue := Issue{IID: 42, Description: g.description, State: "opened"}
			res, err := Evaluate(root, g.description, true, g, issue, FrontierOptions{GitLabIssueStatusLabels: map[string][]string{
				"blocked": {"work::halted"},
				"running": {"work::active"},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Units) != 1 || res.Units[0].State != tc.want {
				t.Fatalf("units=%+v want=%s lines=%v", res.Units, tc.want, res.Lines)
			}
		})
	}
}

func TestMRTreeIntegratesBeforeRootDelivery(t *testing.T) {
	root := newPlanFixture(t)
	code, out := runTreeEval(t, root, newTreeGitLab(false))
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tdone\t", "U-02\tdone\t", "U-03\tdone\t", "CARRIER\treview\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestNestedLeafCanStartBeforeParentMerges(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.Replace(treePlan(), "Root MR: !4", "Root MR: none", 1)
	mr1 := g.mrs[1]
	mr1.State = "closed"
	g.mrs[1] = mr1
	mr3 := g.mrs[3]
	mr3.State = "closed"
	g.mrs[3] = mr3
	mr2 := g.mrs[2]
	mr2.State = "opened"
	g.mrs[2] = mr2

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\trunnable\t", "U-02\treview\t", "U-03\twaiting\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestPlanWithoutCarrierKeepsDeclaredTarget(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.ReplaceAll(parentPlan, "master@", "feature/root@")
	mr1 := g.mrs[1]
	mr1.TargetBranch = "feature/root"
	g.mrs[1] = mr1

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tdone\t", "U-02\tdone\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "CARRIER") {
		t.Fatalf("unexpected CARRIER in:\n%s", out)
	}
}

func TestWrongUnitTargetBlocksDependentUnits(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	mr1 := g.mrs[1]
	mr1.TargetBranch = "feature/root"
	g.mrs[1] = mr1
	mr2 := g.mrs[2]
	mr2.State = "closed"
	g.mrs[2] = mr2
	mr3 := g.mrs[3]
	mr3.State = "closed"
	g.mrs[3] = mr3

	code, out := runTreeEval(t, root, g)
	if code != 1 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tblocked\t", "U-02\trunnable\t", "U-03\twaiting\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDependenciesMustBeAvailableOnEachUnitsTarget(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.branches["merge-1"] = strSet("feature/parent")
	mr2 := g.mrs[2]
	mr2.State = "closed"
	g.mrs[2] = mr2
	mr3 := g.mrs[3]
	mr3.State = "closed"
	g.mrs[3] = mr3

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tdone\t", "U-02\trunnable\t", "U-03\twaiting\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}

	g.branches["merge-1"]["feature/root"] = struct{}{}
	code, out = runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-02\trunnable\t", "U-03\trunnable\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRootIsRunnableOnlyWhenBranchContainsEveryUnit(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.Replace(treePlan(), "Root MR: !4", "Root MR: none", 1)
	g.branches["merge-1"] = strSet("feature/parent")

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tdone\t", "CARRIER\twaiting\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}

	g.branches["merge-1"]["feature/root"] = struct{}{}
	code, out = runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "CARRIER\trunnable\t") {
		t.Fatalf("expected CARRIER runnable in:\n%s", out)
	}
}

func TestRootMayNotReuseUnitMR(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.Replace(treePlan(), "Root MR: !4", "Root MR: !1", 1)

	code, out := runTreeEval(t, root, g)
	if code != 1 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "Root MR cannot also track a Unit") {
		t.Fatalf("expected Root MR clash error in:\n%s", out)
	}
}

func TestRootDeliveryUsesLandCommitAfterBranchCleanup(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(true)
	for _, iid := range []int{1, 2, 3} {
		g.branches[fmt.Sprintf("merge-%d", iid)] = strSet("master")
	}

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "CARRIER\tdelivered\t") {
		t.Fatalf("expected CARRIER delivered in:\n%s", out)
	}
}

func TestRootDoesNotInheritDeliveryFromLaterMasterChanges(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(true)
	g.branches["merge-3"] = strSet("master", "feature/root")
	delete(g.rootAncestors, "merge-3")

	code, out := runTreeEval(t, root, g)
	if code != 1 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "CARRIER\tblocked\t") {
		t.Fatalf("expected CARRIER blocked in:\n%s", out)
	}
}

func TestRootMustTargetDefaultBranch(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(true)
	mr4 := g.mrs[4]
	mr4.TargetBranch = "other-branch"
	g.mrs[4] = mr4

	code, out := runTreeEval(t, root, g)
	if code != 1 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "CARRIER\tblocked\t") {
		t.Fatalf("expected CARRIER blocked in:\n%s", out)
	}
}

func TestTreeBlocksMRFromForkWithSameBranchName(t *testing.T) {
	root := newPlanFixture(t)
	for _, iid := range []int{1, 4} {
		t.Run(fmt.Sprintf("mr_%d", iid), func(t *testing.T) {
			g := newTreeGitLab(true)
			mr := g.mrs[iid]
			mr.SourceProjectID = 23
			g.mrs[iid] = mr

			code, out := runTreeEval(t, root, g)
			if code != 1 {
				t.Fatalf("exit=%d\n%s", code, out)
			}
			if !strings.Contains(out, "project") {
				t.Fatalf("expected project error in:\n%s", out)
			}
		})
	}
}

func TestNonSquashFastForwardUsesFixedHead(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(true)
	mr1 := g.mrs[1]
	mr1.MergeCommitSHA = ""
	mr1.CommitSHA = "merge-1"
	g.mrs[1] = mr1
	mr4 := g.mrs[4]
	mr4.MergeCommitSHA = ""
	mr4.CommitSHA = "root-head"
	g.mrs[4] = mr4
	g.branches["root-head"] = strSet("master")

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "CARRIER\tdelivered\t") {
		t.Fatalf("expected CARRIER delivered in:\n%s", out)
	}

	mr1.SquashCommitSHA = "merge-1"
	g.mrs[1] = mr1
	code, out = runTreeEval(t, root, g)
	if code != 1 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tblocked\t", "CARRIER\tblocked\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRootFastForwardRequiresActualLandedSHA(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(true)
	mr4 := g.mrs[4]
	mr4.MergeCommitSHA = ""
	mr4.CommitSHA = "rewritten-head"
	g.mrs[4] = mr4
	g.branches["root-head"] = strSet("master")

	code, out := runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "CARRIER\tblocked\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}

	mr4.CommitSHA = ""
	g.mrs[4] = mr4
	code, out = runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "CARRIER\tblocked\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestNestedMergeSurvivesDeletionBeforeRootIntegration(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	desc := strings.Replace(treePlan(), "| none | | !2 |", "| none | `feature/grandparent@0123456` | !2 |", 1)
	desc = strings.Replace(desc, "`sample/FT-02` | U-01", "`sample/FT-02` | none", 1)
	g.description = desc
	mr2 := g.mrs[2]
	mr2.TargetBranch = "feature/grandparent"
	g.mrs[2] = mr2
	mr3 := g.mrs[3]
	mr3.SourceBranch = "feature/grandparent"
	mr3.State = "opened"
	g.mrs[3] = mr3
	g.branches["merge-1"] = strSet()
	g.branches["merge-2"] = strSet("feature/grandparent")

	code, out := runTreeEval(t, root, g)
	if code != 0 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	for _, want := range []string{"U-01\tdone\t", "U-02\tdone\t", "U-03\treview\t", "CARRIER\twaiting\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestOpenAndMergedDependentsDoNotBypassMissingPredecessor(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	mr1 := g.mrs[1]
	mr1.State = "opened"
	g.mrs[1] = mr1
	mr3 := g.mrs[3]
	mr3.State = "opened"
	g.mrs[3] = mr3

	code, out := runTreeEval(t, root, g)
	if code != 0 || !strings.Contains(out, "U-03\twaiting\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}

	mr3.State = "merged"
	g.mrs[3] = mr3
	code, out = runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "U-03\tblocked\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}

	mr1.State = "merged"
	mr1.MergedAt = "2026-01-01T00:00:05+00:00"
	g.mrs[1] = mr1
	code, out = runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "U-03\tblocked\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestOpenDependentRequiresCurrentSourceHead(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	mr3 := g.mrs[3]
	mr3.State = "opened"
	mr3.SHA = ""
	g.mrs[3] = mr3

	code, out := runTreeEval(t, root, g)
	if code != 0 || !strings.Contains(out, "U-03\twaiting\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}

	mr3.SHA = "merge-3"
	g.mrs[3] = mr3
	code, out = runTreeEval(t, root, g)
	if code != 0 || !strings.Contains(out, "U-03\treview\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestMergeCommitTargetMustIncludePredecessorBeforeMerge(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	mr3 := g.mrs[3]
	mr3.MergeCommitSHA = "landed-3"
	mr3.SHA = "merge-3"
	g.mrs[3] = mr3
	g.branches["landed-3"] = strSet("feature/root")
	g.rootAncestors["landed-3"] = struct{}{}
	g.firstParentFn = func(_ string) (string, error) { return "previous-target", nil }
	g.isAncestorFn = func(sha, tip string) (bool, error) {
		if sha == "merge-3" && tip == "landed-3" {
			return true, nil
		}
		return g.defaultIsAncestor(sha, tip), nil
	}

	code, out := runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "U-03\tblocked\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}

	g.firstParentFn = func(_ string) (string, error) { return "merge-1", nil }
	code, out = runTreeEval(t, root, g)
	if code != 0 || !strings.Contains(out, "CARRIER\treview\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestTreeRejectsChildWaitingForParentMerge(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.Replace(treePlan(), "| none | `feature/parent@", "| U-02 | `feature/parent@", 1)

	code, out := runTreeEval(t, root, g)
	if code != 1 {
		t.Fatalf("exit=%d\n%s", code, out)
	}
	if !strings.Contains(out, "MR tree integration and implementation dependency cycle: ['U-01', 'U-02', 'U-01']") {
		t.Fatalf("unexpected cycle output:\n%s", out)
	}
}

func TestChildTrackCannotResolveToAnotherUnitsMR(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.Replace(treePlan(), "| !3 |", "| #10 |", 1)
	g.mergeRequestsFn = func(_ int) ([]MergeRequest, error) {
		mr := g.mrs[2]
		mr.Description = "Unit: U-03"
		return []MergeRequest{mr}, nil
	}

	code, out := runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "expected one distinct MR") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestTrackedRootIsNotRecreatedWhenClosedOrLocked(t *testing.T) {
	root := newPlanFixture(t)
	cases := []struct {
		state   string
		code    int
		carrier string
	}{
		{"closed", 1, "blocked"},
		{"locked", 0, "waiting"},
	}
	for _, tc := range cases {
		t.Run(tc.state, func(t *testing.T) {
			g := newTreeGitLab(false)
			mr4 := g.mrs[4]
			mr4.State = tc.state
			g.mrs[4] = mr4

			code, out := runTreeEval(t, root, g)
			if code != tc.code {
				t.Fatalf("exit=%d want=%d\n%s", code, tc.code, out)
			}
			if !strings.Contains(out, "CARRIER\t"+tc.carrier+"\t") {
				t.Fatalf("missing CARRIER %s in:\n%s", tc.carrier, out)
			}
			if strings.Contains(out, "open the root MR") {
				t.Fatalf("unexpected open the root MR in:\n%s", out)
			}
		})
	}
}

func TestUntrackedRootIsDetectedEvenAfterSourceBranchCleanup(t *testing.T) {
	root := newPlanFixture(t)
	for _, state := range []string{"locked", "merged"} {
		t.Run(state, func(t *testing.T) {
			g := newTreeGitLab(true)
			g.description = strings.Replace(treePlan(), "Root MR: !4", "Root MR: none", 1)
			mr4 := g.mrs[4]
			mr4.State = state
			g.mrs[4] = mr4
			g.untrackedRoots = []MergeRequest{mr4}
			for _, iid := range []int{1, 2, 3} {
				g.branches[fmt.Sprintf("merge-%d", iid)] = strSet("master")
			}

			code, out := runTreeEval(t, root, g)
			if code != 1 {
				t.Fatalf("exit=%d\n%s", code, out)
			}
			if !strings.Contains(out, "reconcile Root MR: !4") {
				t.Fatalf("missing reconcile Root MR: !4 in:\n%s", out)
			}
			if strings.Contains(out, "open the root MR") {
				t.Fatalf("unexpected open the root MR in:\n%s", out)
			}
		})
	}
}

func TestLiveCarrierAcceptsCRLFAndTrailingSpaces(t *testing.T) {
	root := newPlanFixture(t)
	g := newTreeGitLab(false)
	g.description = strings.ReplaceAll(treePlan(), "\n", "  \r\n")

	code, out := runTreeEval(t, root, g)
	if code != 0 || !strings.Contains(out, "CARRIER\treview\t") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestMalformedUnitTargetIsRejectedOffline(t *testing.T) {
	root := newPlanFixture(t)
	p := strings.Replace(treePlan(), "feature/parent@0123456", "feature/parent", 1)
	errs, _, err := CheckDraftStructure(root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "Target") {
		t.Fatalf("expected Target error, got %v", errs)
	}
}

func TestEdgeCasesValidationAndCarrier(t *testing.T) {
	root := newPlanFixture(t)

	errs, _, err := CheckDraftStructure(root, "# Delivery Plan\n\nno dag here\n")
	if err != nil || !hasSubstring(errs, "no parseable Delivery DAG table") {
		t.Fatalf("got errs=%v err=%v", errs, err)
	}

	malformed := parentPlan + "| U-03 | `sample-module` |\n"
	_, _, err = CheckDraftStructure(root, malformed)
	var mErr *MalformedTableError
	if !errors.As(err, &mErr) {
		t.Fatalf("expected MalformedTableError, got %v", err)
	}

	refs, err := ContractReferences("`sample/FT-01..FT-03`")
	if err != nil {
		t.Fatal(err)
	}
	wantRefs := []Ref{
		{Slug: "sample", Check: "FT-01"},
		{Slug: "sample", Check: "FT-02"},
		{Slug: "sample", Check: "FT-03"},
	}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Fatalf("got %v, want %v", refs, wantRefs)
	}

	if _, err := ContractReferences("sample/FT-03..FT-01"); err == nil {
		t.Fatal("expected invalid check range error")
	}

	badSurf := strings.Replace(parentPlan, "`tests/`", "`../escape/`", 1)
	errs, _, err = CheckDraftStructure(root, badSurf)
	if err != nil || !hasSubstring(errs, "invalid Write surface ../escape/") {
		t.Fatalf("got errs=%v err=%v", errs, err)
	}

	g := newTreeGitLab(false)
	g.description = strings.Replace(treePlan(), "feature/root@", "master@", 1)
	code, out := runTreeEval(t, root, g)
	if code != 1 || !strings.Contains(out, "only the root MR may target the default branch in an MR tree") {
		t.Fatalf("exit=%d\n%s", code, out)
	}
}

func TestGLabClientWithFakeExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim test")
	}
	binDir := t.TempDir()
	fakeGlab := filepath.Join(binDir, "glab")
	script := `#!/bin/sh
if [ "$1" != "api" ]; then
  echo "unexpected subcommand: $1" >&2
  exit 1
fi
shift
paginated=0
if [ "$1" = "--paginate" ]; then
  paginated=1
  shift
fi
case "$1" in
  "projects/group%2Frepo")
    printf '{"id":42,"default_branch":"master"}'
    ;;
  "projects/group%2Frepo/issues/9")
    printf '{"iid":9,"description":"hello","labels":["work: started"],"state":"opened"}'
    ;;
  "projects/group%2Frepo/issues/9/related_merge_requests?per_page=100")
    printf '[{"iid":1,"state":"opened"}]\n[{"iid":2,"state":"merged"}]'
    ;;
  "projects/group%2Frepo/merge_requests/1")
    printf '{"iid":1,"state":"opened","source_project_id":42,"target_project_id":42}'
    ;;
  "projects/group%2Frepo/merge_requests?source_branch=feat%2Froot&target_branch=master&per_page=100")
    printf '[{"iid":4,"source_project_id":42,"target_project_id":42,"source_branch":"feat/root","target_branch":"master"},{"iid":5,"source_project_id":99,"target_project_id":42,"source_branch":"feat/root","target_branch":"master"}]'
    ;;
  "projects/group%2Frepo/repository/merge_base?refs%5B%5D=aaa&refs%5B%5D=bbb")
    printf '{"id":"aaa"}'
    ;;
  "projects/group%2Frepo/repository/commits/m1")
    printf '{"parent_ids":["p1","p2"]}'
    ;;
  "projects/group%2Frepo/repository/commits/s1")
    printf '{"parent_ids":["p1"]}'
    ;;
  "projects/group%2Frepo/repository/commits/m1/refs?type=branch&per_page=100")
    printf '[{"type":"branch","name":"master"}][{"type":"tag","name":"v1"},{"type":"branch","name":"feat/root"}]'
    ;;
  *)
    echo "unexpected endpoint: $1 (paginated=$paginated)" >&2
    exit 1
    ;;
esac
`
	if err := os.WriteFile(fakeGlab, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	client := NewGLabClient("group/repo")
	client.bin = fakeGlab

	proj, err := client.ProjectInfo()
	if err != nil || proj.ID != 42 || proj.DefaultBranch != "master" {
		t.Fatalf("proj=%+v err=%v", proj, err)
	}
	iss, err := client.Issue(9)
	if err != nil || iss.IID != 9 || iss.Description != "hello" {
		t.Fatalf("iss=%+v err=%v", iss, err)
	}
	mrs, err := client.MergeRequests(9)
	if err != nil || len(mrs) != 2 || mrs[0].IID != 1 || mrs[1].IID != 2 {
		t.Fatalf("mrs=%+v err=%v", mrs, err)
	}
	roots, err := client.FindRootMRs("feat/root", "master", 42)
	if err != nil || len(roots) != 1 || roots[0].IID != 4 {
		t.Fatalf("roots=%+v err=%v", roots, err)
	}
	anc, err := client.IsAncestor("aaa", "bbb")
	if err != nil || !anc {
		t.Fatalf("anc=%v err=%v", anc, err)
	}
	fp, err := client.FirstParent("m1")
	if err != nil || fp != "p1" {
		t.Fatalf("fp=%q err=%v", fp, err)
	}
	fpSingle, err := client.FirstParent("s1")
	if err != nil || fpSingle != "" {
		t.Fatalf("fpSingle=%q err=%v", fpSingle, err)
	}
	branches, err := client.CommitBranches("m1")
	if err != nil || !reflect.DeepEqual(branches, strSet("master", "feat/root")) {
		t.Fatalf("branches=%v err=%v", branches, err)
	}
}

func TestGLabClientRejectsMissingEvidence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim test")
	}
	fakeGlab := filepath.Join(t.TempDir(), "glab")
	if err := os.WriteFile(fakeGlab, []byte("#!/bin/sh\nprintf '%s' \"$FAKE_GLAB_RESPONSE\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	client := NewGLabClient("42")
	client.bin = fakeGlab
	for _, response := range []string{"", "null"} {
		t.Setenv("FAKE_GLAB_RESPONSE", response)
		if _, err := client.MergeRequests(9); err == nil {
			t.Fatalf("expected related-MR response %q to fail", response)
		}
	}
	t.Setenv("FAKE_GLAB_RESPONSE", "[]")
	if pages, err := client.MergeRequests(9); err != nil || len(pages) != 0 {
		t.Fatalf("empty array must be valid: pages=%v err=%v", pages, err)
	}
	t.Setenv("FAKE_GLAB_RESPONSE", "{}")
	if _, err := client.ProjectInfo(); err == nil {
		t.Fatal("expected incomplete project response to fail")
	}
}

func TestPlanContractPathCannotEscapeRepo(t *testing.T) {
	root := newPlanFixture(t)
	outside := filepath.Join(t.TempDir(), "outside-contract.md")
	if err := os.WriteFile(outside, []byte(fixtureContract), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Join(root, "docs", "contracts"), outside)
	if err != nil {
		t.Fatal(err)
	}
	declared := "docs/contracts/" + filepath.ToSlash(rel)
	description := strings.Replace(parentPlan, fixtureRelContract, declared, 1)
	errs, _, err := CheckDraftStructure(root, description)
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubstring(errs, "Design baseline Contracts path does not exist: "+declared) {
		t.Fatalf("errs=%v", errs)
	}
}
