package graph

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	testRelContract = "docs/contracts/sample-module/sample-contract.md"

	testContractBody = `# 示例 L4 Contract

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

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
`

	testModuleBody = `# 示例模块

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

	testStoryBody = `# US-0001 示例

| AC ID | 场景类型 | 验收 |
|---|---|---|
| AC-01 | Path | 读回一致 |
`
)

type graphRepoFixture struct {
	t        *testing.T
	root     string
	contract string
}

func newGraphRepoFixture(t *testing.T) *graphRepoFixture {
	t.Helper()
	root := t.TempDir()
	f := &graphRepoFixture{
		t:        t,
		root:     root,
		contract: filepath.Join(root, filepath.FromSlash(testRelContract)),
	}
	f.write(testRelContract, testContractBody)
	f.write("docs/architecture/modules/sample-module.md", testModuleBody)
	f.write("docs/user-story/US-0001-sample.md", testStoryBody)
	return f
}

func (f *graphRepoFixture) write(rel, body string) string {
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

func (f *graphRepoFixture) read(rel string) string {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func (f *graphRepoFixture) rewriteContract(oldStr, newStr string) {
	f.t.Helper()
	body := f.read(testRelContract)
	if !strings.Contains(body, oldStr) {
		f.t.Fatalf("contract missing %q", oldStr)
	}
	f.write(testRelContract, strings.Replace(body, oldStr, newStr, 1))
}

func (f *graphRepoFixture) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Harness Test", "-c", "user.email=harness@example.invalid"}, args...)...)
	cmd.Dir = f.root
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *graphRepoFixture) baseline() string {
	f.t.Helper()
	f.git("init", "-q", "-b", "master")
	f.git("add", ".")
	f.git("commit", "-qm", "fixture")
	return f.git("rev-parse", "HEAD")
}

func TestReviewGraphLinksContractLedgerToAcceptance(t *testing.T) {
	f := newGraphRepoFixture(t)
	g, err := BuildReviewGraph(f.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"sample/FT-01", "US-0001/AC-01", "sample-module#read-view"} {
		if _, ok := g.Nodes[want]; !ok {
			t.Fatalf("missing node %q", want)
		}
	}
	node := g.Nodes["sample/FT-01"]
	if node.Line != node.EndLine {
		t.Fatalf("expected single line node, got %d..%d", node.Line, node.EndLine)
	}
	if !strings.Contains(node.Text, "Reject: 错代际") {
		t.Fatalf("unexpected FT text: %q", node.Text)
	}
	hasCovers := false
	for _, e := range g.Edges {
		if e.Source == "sample/FT-01" && e.Target == "US-0001/AC-01" && e.Kind == "covers" {
			hasCovers = true
			break
		}
	}
	if !hasCovers {
		t.Fatalf("expected covers edge from sample/FT-01 to US-0001/AC-01")
	}
}

func TestReviewGraphRelativeKeyAndClassificationPosixNormalized(t *testing.T) {
	rel := RelativeKey(`C:\r\docs\user-story\US-0001-sample.md`, `C:\r`)
	if rel != "docs/user-story/US-0001-sample.md" {
		t.Fatalf("RelativeKey=%q", rel)
	}
	if strings.Contains(rel, `\`) {
		t.Fatalf("backslash remained in %q", rel)
	}
	pats := DocumentPatterns(rel)
	kinds := make([]string, len(pats))
	for i, p := range pats {
		kinds[i] = p.Kind
	}
	if !slices.Equal(kinds, []string{"story"}) {
		t.Fatalf("kinds=%v, want [story]", kinds)
	}
}

func TestReviewGraphMissingReferenceStaysUnresolvedWithoutPhantomNodes(t *testing.T) {
	f := newGraphRepoFixture(t)
	f.write("docs/user-story/US-0002-sample.md", "# US-0002 孤立\n\n参见 US-9999/AC-99。\n")
	g, err := BuildReviewGraph(f.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"US-9999", "US-9999/AC-99"} {
		if _, ok := g.Nodes[forbidden]; ok {
			t.Fatalf("phantom node %q created", forbidden)
		}
		for _, e := range g.Edges {
			if e.Target == forbidden {
				t.Fatalf("phantom edge to %q created", forbidden)
			}
		}
	}
	want := "US-0002: unresolved reference US-9999/AC-99"
	if !slices.Contains(g.Unresolved, want) {
		t.Fatalf("expected %q in unresolved=%v", want, g.Unresolved)
	}
}
