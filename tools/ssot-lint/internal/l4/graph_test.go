package l4

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDependencyGraphTestsDependOnAcceptanceAndModuleSeam(t *testing.T) {
	fx := newRepoFixture(t)
	g, err := BuildDependencyGraph(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Unresolved) != 0 {
		t.Fatalf("expected no unresolved, got %v", g.Unresolved)
	}
	if _, ok := g.Outgoing("sample/FT-01", "covers")["acceptance:US-0001/AC-01"]; !ok {
		t.Fatalf("missing covers edge: %v", g.Outgoing("sample/FT-01", "covers"))
	}
	if _, ok := g.Outgoing("sample/FT-01", "tests-seam")["sample-module#read-view"]; !ok {
		t.Fatalf("missing tests-seam edge: %v", g.Outgoing("sample/FT-01", "tests-seam"))
	}
	if _, ok := g.Outgoing("contract:sample", "owned-by-module")["carrier:sample-module"]; !ok {
		t.Fatalf("missing owned-by-module edge: %v", g.Outgoing("contract:sample", "owned-by-module"))
	}
}

func TestDependencyGraphInternalConsumesSeamLinksToUpstreamProduces(t *testing.T) {
	fx := newRepoFixture(t)
	fx.write(
		"docs/architecture/modules/peer-module.md",
		"# Peer\n\n- **Carrier**: `peer-module`\n\n## Seams\n\n"+
			"| Direction | Peer carrier | Seam | Value / Fact |\n"+
			"|---|---|---|---|\n"+
			"| produces | `sample-module` | publish-view | 上游快照 |\n",
	)
	modBody := fx.read("docs/architecture/modules/sample-module.md")
	fx.write(
		"docs/architecture/modules/sample-module.md",
		modBody+"| consumes | `peer-module` | consume-view | `peer-module#publish-view` |\n",
	)
	g, err := BuildDependencyGraph(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	out := sortedSetKeys(g.Outgoing("sample-module#consume-view", "consumes-seam"))
	if !slices.Equal(out, []string{"peer-module#publish-view"}) {
		t.Fatalf("consumes-seam: got %v", out)
	}

	broken := strings.Replace(fx.read("docs/architecture/modules/sample-module.md"), "peer-module#publish-view", "peer-module#missing-seam", 1)
	fx.write("docs/architecture/modules/sample-module.md", broken)
	bg, err := BuildDependencyGraph(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(bg.Unresolved, "sample-module#consume-view: unresolved module seam peer-module#missing-seam") {
		t.Fatalf("expected unresolved seam, got %v", bg.Unresolved)
	}
}

func TestDependencyGraphJourneyDomainAndRegistryLinks(t *testing.T) {
	fx := newRepoFixture(t)
	fx.write("docs/user-journey/01-sample.md", "# UJ-01\n")
	story := fx.read("docs/user-story/US-0001-sample.md")
	fx.write(
		"docs/user-story/US-0001-sample.md",
		story+"\n## 2. 旅程锚点与切分类型\n\n| 切分类型 | 锚点 |\n|---|---|\n| `Path` | [`UJ-01`](../user-journey/01-sample.md) |\n",
	)
	mod := strings.Replace(fx.read("docs/architecture/modules/sample-module.md"), "- **Carrier**: `sample-module`", "- **Carrier**: `sample-module`\n- **Context**: `sample-context`", 1)
	fx.write("docs/architecture/modules/sample-module.md", mod)
	fx.write("docs/domain/sample-context.md", "# Sample Context\n")
	fx.write("docs/architecture/ownership.md", "# 登记\n\n| Carrier | Context |\n|---|---|\n| sample-module | sample-context |\n")
	fx.write("docs/architecture/system-overview.md", "# 总览\n")

	g, err := BuildDependencyGraph(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, docNode := range []string{
		"document:docs/user-journey/01-sample.md",
		"document:docs/domain/sample-context.md",
		"document:docs/architecture/ownership.md",
		"document:docs/architecture/system-overview.md",
	} {
		rev := g.ReverseReachable([]string{docNode})
		if _, ok := rev["sample/FT-01"]; !ok {
			t.Fatalf("expected sample/FT-01 reverse-reachable from %s, got %v", docNode, sortedSetKeys(rev))
		}
	}
}

func TestDependencyGraphEvidenceDisplayPaths(t *testing.T) {
	fx := newRepoFixture(t)
	g, err := BuildDependencyGraph(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Edges) == 0 {
		t.Fatal("expected non-empty graph edges")
	}
	contractEvidence := make(map[string]struct{})
	for _, e := range g.Edges {
		if strings.Contains(e.Evidence, `\`) {
			t.Fatalf("edge evidence contains backslash: %+v", e)
		}
		if _, err := os.Stat(filepath.Join(fx.root, filepath.FromSlash(e.Evidence))); err != nil {
			t.Fatalf("edge evidence file missing %+v: %v", e, err)
		}
		if e.Kind == "defined-in-contract" {
			contractEvidence[e.Evidence] = struct{}{}
		}
	}
	if !slices.Equal(sortedSetKeys(contractEvidence), []string{fixtureRelContract}) {
		t.Fatalf("contract evidence: got %v", sortedSetKeys(contractEvidence))
	}
	if !slices.Equal(sortedSetKeys(g.Incoming("contract:sample", "defined-in-contract")), []string{"sample/FT-01"}) {
		t.Fatalf("incoming defined-in-contract: got %v", sortedSetKeys(g.Incoming("contract:sample", "defined-in-contract")))
	}
}

func TestGraphNodeHelpersAndLedgerRows(t *testing.T) {
	if DocumentNode(`docs\a\b.md`) != "document:docs/a/b.md" {
		t.Fatalf("unexpected DocumentNode: %s", DocumentNode(`docs\a\b.md`))
	}
	if ContractNode("sample") != "contract:sample" {
		t.Fatalf("unexpected ContractNode")
	}
	if AcceptanceNode("US-0001/AC-01") != "acceptance:US-0001/AC-01" {
		t.Fatalf("unexpected AcceptanceNode")
	}
	if !IsCheckNode("sample/FT-01") || !IsCheckNode("auth-runtime/PBT-02") || IsCheckNode("E2E-01") {
		t.Fatalf("unexpected IsCheckNode behavior")
	}
	rows := LedgerRows(fixtureContract)
	if len(rows["FT-01"]) != 1 {
		t.Fatalf("expected 1 FT-01 row, got %v", rows)
	}
}
