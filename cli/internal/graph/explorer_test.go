package graph

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func newExplorerFixture(t *testing.T) (string, *GraphData) {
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
	write("docs/GLOSSARY.md", "# 术语\n\n不进入追溯链。\n")
	write("docs/architecture/ownership.md", "# 归属\n\n## 组件表\n\n| Component | Type |\n|---|---|\n| postgresql | database |\n| redis | cache |\n\n## 承载登记表\n\n| Carrier | Context | Capability | Runtime | Backing Components | External Providers |\n|---|---|---|---|---|---|\n| sample-module | sample | none | sample-service | `postgresql:sample__*`, `redis:sample:*` | `external:caller` |\n")
	write("docs/contracts/sample-module/sample-contract.md", `# 示例 L4 Contract

## 1. 契约边界

- **Contract slug**: `+"`sample`"+`
- **L3 module**: `+"`sample-module`"+`
- **Seams**: `+"`sample-module#read-view`"+`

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
| FT-01 | View; sample-module#read-view; US-0001/AC-01 | 拒绝错代际；Reject: 读回错代际 |
`)
	write("docs/architecture/modules/sample-module.md", `# 示例模块

- **Carrier**: `+"`sample-module`"+`

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | external:caller | read-view | 当前读回 |
`)
	write("docs/user-story/US-0001-sample.md", "# US-0001 示例\n\n| AC ID | 场景类型 | 验收 |\n|---|---|---|\n| AC-01 | Path | 读回一致 |\n")

	data, err := Extract(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, data
}

func vNodeMap(data *GraphData) map[string]*VNode {
	out := make(map[string]*VNode, len(data.V.Nodes))
	for _, n := range data.V.Nodes {
		out[n.Key] = n
	}
	return out
}

func vClosure(edges []VEdge, start string, downward bool) map[string]struct{} {
	seen := map[string]struct{}{start: {}}
	queue := []string{start}
	for len(queue) > 0 {
		curr := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, e := range edges {
			var src, dst string
			if downward {
				src, dst = e.Up, e.Down
			} else {
				src, dst = e.Down, e.Up
			}
			if src != curr {
				continue
			}
			if _, ok := seen[dst]; !ok {
				seen[dst] = struct{}{}
				queue = append(queue, dst)
			}
		}
	}
	return seen
}

func TestExplorerChainAndEdgesAndComponents(t *testing.T) {
	root, data := newExplorerFixture(t)
	nodes := vNodeMap(data)

	wantKeys := map[string]struct{}{
		"us:US-0001":        {},
		"mod:sample-module": {},
		"con:sample":        {},
	}
	if len(nodes) != len(wantKeys) {
		t.Fatalf("nodes=%v, want %v", nodes, wantKeys)
	}
	for k := range wantKeys {
		if _, ok := nodes[k]; !ok {
			t.Fatalf("missing node %q", k)
		}
	}
	rawNodes, err := json.Marshal(data.V.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawNodes), "#") {
		t.Fatalf("unexpected seam '#' in V nodes: %s", string(rawNodes))
	}

	var usConEdge *VEdge
	var modConEdge *VEdge
	seenPairs := make(map[[2]string]struct{})
	validLayers := map[string]struct{}{
		"mission": {}, "oc": {}, "uj": {}, "step": {}, "us": {}, "ctx": {}, "mod": {}, "con": {},
	}
	for i := range data.V.Edges {
		e := &data.V.Edges[i]
		pair := [2]string{e.Up, e.Down}
		if _, dup := seenPairs[pair]; dup {
			t.Fatalf("duplicate edge %v", pair)
		}
		seenPairs[pair] = struct{}{}
		if e.Up == e.Down || e.W < 1 {
			t.Fatalf("invalid edge %+v", e)
		}
		if _, ok := nodes[e.Up]; !ok {
			t.Fatalf("dangling edge up %q", e.Up)
		}
		if _, ok := nodes[e.Down]; !ok {
			t.Fatalf("dangling edge down %q", e.Down)
		}
		if e.Up == "us:US-0001" && e.Down == "con:sample" {
			usConEdge = e
		}
		if e.Up == "mod:sample-module" && e.Down == "con:sample" {
			modConEdge = e
		}
	}
	for _, n := range data.V.Nodes {
		if _, ok := validLayers[n.Layer]; !ok {
			t.Fatalf("unexpected layer %q", n.Layer)
		}
		if n.File == "docs/GLOSSARY.md" || n.File == "docs/architecture/ownership.md" {
			t.Fatalf("non-chain file leaked: %q", n.File)
		}
		if strings.HasPrefix(n.Key, "ctx:") {
			t.Fatalf("unexpected ctx node: %q", n.Key)
		}
	}

	if usConEdge == nil || !strings.Contains(usConEdge.Label, "AC-01") || !strings.Contains(usConEdge.Label, "FT×1") {
		t.Fatalf("unexpected us->con edge: %+v", usConEdge)
	}
	if !slices.Equal(nodes["us:US-0001"].Cons, []string{"sample"}) {
		t.Fatalf("cons=%v", nodes["us:US-0001"].Cons)
	}
	wantAC := []ACRow{{ID: "AC-01", Type: "Path", Text: "读回一致"}}
	if nodes["us:US-0001"].AC == nil || !reflect.DeepEqual(*nodes["us:US-0001"].AC, wantAC) {
		t.Fatalf("ac=%v", nodes["us:US-0001"].AC)
	}

	if modConEdge == nil || modConEdge.Label != "seam×1" {
		t.Fatalf("unexpected mod->con edge: %+v", modConEdge)
	}
	wantSeams := []SeamRow{{Name: "read-view", Dir: "produces", Peer: "external:caller"}}
	if nodes["mod:sample-module"].Seams == nil || !reflect.DeepEqual(*nodes["mod:sample-module"].Seams, wantSeams) {
		t.Fatalf("seams=%v", nodes["mod:sample-module"].Seams)
	}
	if nodes["con:sample"].Modules == nil || !slices.Equal(*nodes["con:sample"].Modules, []string{"sample-module"}) {
		t.Fatalf("modules=%v", nodes["con:sample"].Modules)
	}

	docPath := data.DOC["con:sample"]
	if docPath != "docs/contracts/sample-module/sample-contract.md" {
		t.Fatalf("DOC[con:sample]=%q", docPath)
	}
	secs := data.FILE[docPath]
	if len(secs) == 0 || secs[0].H != "" {
		t.Fatalf("sections=%+v", secs)
	}
	hasDesign, hasClassDiagram := false, false
	for _, s := range secs {
		if s.H == "2. 设计图" {
			hasDesign = true
		}
		if strings.Contains(s.T, "classDiagram") {
			hasClassDiagram = true
		}
	}
	if !hasDesign || !hasClassDiagram {
		t.Fatalf("design section or mermaid diagram missing: %+v", secs)
	}

	cNodes := make(map[string]ComponentNode, len(data.C.Nodes))
	for _, cn := range data.C.Nodes {
		cNodes[cn.Key] = cn
	}
	wantCKeys := map[string]struct{}{
		"module:sample-module":         {},
		"backing:postgresql:sample__*": {},
		"backing:redis:sample:*":       {},
		"provider:external:caller":     {},
	}
	if len(cNodes) != len(wantCKeys) || len(data.C.Errors) != 0 {
		t.Fatalf("C=%+v", data.C)
	}
	for k := range wantCKeys {
		if _, ok := cNodes[k]; !ok {
			t.Fatalf("missing C node %q", k)
		}
		if _, overlap := nodes[k]; overlap {
			t.Fatalf("C node %q overlaps V", k)
		}
	}
	if cNodes["module:sample-module"].Providers == nil || !slices.Equal(*cNodes["module:sample-module"].Providers, []string{"external:caller"}) {
		t.Fatalf("providers=%v", cNodes["module:sample-module"].Providers)
	}

	notesPath := filepath.Join(root, "notes.json")
	noteBytes, err := json.Marshal(map[string]any{
		"con:sample":            map[string]any{"tech": "读回"},
		"seam:sample#read-view": map[string]any{"tech": "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notesPath, noteBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadAnnotations(notesPath, data)
	if err != nil {
		t.Fatal(err)
	}
	wantLoaded := map[string]map[string]any{"con:sample": {"tech": "读回"}}
	if !reflect.DeepEqual(loaded, wantLoaded) {
		t.Fatalf("loaded=%v, want %v", loaded, wantLoaded)
	}

	hashes := DocHashes(data)
	staleBytes, err := json.Marshal(map[string]any{
		"con:sample": map[string]any{"tech": "读回"},
		"_hash":      hashes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notesPath, staleBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	staleRep, err := AnnotationStale(notesPath, data)
	if err != nil {
		t.Fatal(err)
	}
	var wantStale []string
	for _, n := range data.V.Nodes {
		if _, ok := hashes[n.Key]; ok && n.Key != "con:sample" {
			wantStale = append(wantStale, n.Key)
		}
	}
	if !slices.Equal(staleRep.Stale, wantStale) {
		t.Fatalf("stale=%v, want %v", staleRep.Stale, wantStale)
	}

	summary := Summary(data)
	if !strings.Contains(summary, "nodes=") || !strings.Contains(summary, "edges=") || !strings.Contains(summary, "con=1") {
		t.Fatalf("summary=%q", summary)
	}

	if _, err := RenderHTML(root, data); !errors.Is(err, ErrMissingMermaid) {
		t.Fatalf("expected ErrMissingMermaid, got %v", err)
	}
	mermaidFile := filepath.Join(root, "node_modules/mermaid/dist/mermaid.min.js")
	if err := os.MkdirAll(filepath.Dir(mermaidFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mermaidFile, []byte("window.mermaid = {};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	html, err := RenderHTML(root, data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "__SSOT_GRAPH_DATA__") || strings.Contains(html, "__MERMAID_JS__") {
		t.Fatalf("unreplaced placeholders in rendered html")
	}
	if !strings.Contains(html, `"us:US-0001"`) || !strings.Contains(html, "window.mermaid = {};") {
		t.Fatalf("rendered html missing expected data or mermaid bundle")
	}

	downstream := vClosure(data.V.Edges, "us:US-0001", true)
	if _, ok := downstream["con:sample"]; !ok {
		t.Fatalf("con:sample not reachable downstream of us:US-0001")
	}
}

func TestNonCanonicalLedgerRowIsOrphanNotDesignBlocked(t *testing.T) {
	root, _ := newExplorerFixture(t)
	rel := "docs/contracts/sample-module/sample-contract.md"
	original, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	oldTable := "| ID | Seam 与上游锚点 | 规则与防线 |\n|---|---|---|\n| FT-01 | View; sample-module#read-view; US-0001/AC-01 | 拒绝错代际；Reject: 读回错代际 |"
	legacyTable := "| ID | Seam 与上游锚点 | 规则与防线 | Test |\n|---|---|---|---|\n| FT-01 | View; sample-module#read-view; US-0001/AC-01 | 拒绝错代际；Reject: 读回错代际 | pkg/sample/test_sample.py :: test_a |"
	legacy := strings.Replace(string(original), oldTable, legacyTable, 1)
	if legacy == string(original) {
		t.Fatal("legacy table replacement did not apply")
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	extracted, err := Extract(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(extracted.Gaps.OrphanAC, []string{"US-0001/AC-01"}) || len(extracted.Gaps.ACDeclNoCheck) != 0 {
		t.Fatalf("gaps=%+v", extracted.Gaps)
	}
	for _, node := range extracted.V.Nodes {
		if node.Key == "us:US-0001" && len(node.Cons) != 0 {
			t.Fatalf("legacy row produced contracts: %v", node.Cons)
		}
	}
	blocked := strings.Replace(string(original), "拒绝错代际；Reject: 读回错代际", "design_blocked；Reject: 读回错代际", 1)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(blocked), 0o644); err != nil {
		t.Fatal(err)
	}
	extracted, err = Extract(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(extracted.Gaps.OrphanAC) != 0 || !slices.Equal(extracted.Gaps.ACDeclNoCheck, []string{"US-0001/AC-01"}) {
		t.Fatalf("gaps=%+v", extracted.Gaps)
	}
}

func TestExtractSkipsDocumentSymlinks(t *testing.T) {
	root, _ := newExplorerFixture(t)
	external := filepath.Join(t.TempDir(), "US-9999-external.md")
	body := "# US-9999 外部\n\n| AC ID | 场景类型 | 验收 |\n|---|---|---|\n| AC-01 | Path | 不应进入图谱 |\n"
	if err := os.WriteFile(external, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(root, "docs", "user-story", "US-9999-external.md")); err != nil {
		t.Fatal(err)
	}
	data, err := Extract(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := vNodeMap(data)["us:US-9999"]; ok {
		t.Fatal("external symlinked story entered graph")
	}
	if data.Gaps.AC != 1 {
		t.Fatalf("AC count=%d, want 1", data.Gaps.AC)
	}
}

func TestRenderHTMLUsesScriptSafeJSONEscaping(t *testing.T) {
	root, data := newExplorerFixture(t)
	data.FILE["docs/domain/escape.md"] = []DocSection{{T: "</script>\n<!--<script>"}}
	mermaidFile := filepath.Join(root, "node_modules/mermaid/dist/mermaid.min.js")
	if err := os.MkdirAll(filepath.Dir(mermaidFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mermaidFile, []byte("window.mermaid = {};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	html, err := RenderHTML(root, data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`\u003c/script\u003e`, `\u003c!--\u003cscript\u003e`, "\n</script>\n</body></html>"} {
		if !strings.Contains(html, want) {
			t.Fatalf("rendered HTML missing %q", want)
		}
	}
	if strings.Contains(html, "<!--<script>") {
		t.Fatal("literal comment/script sequence escaped into the data script")
	}
}
