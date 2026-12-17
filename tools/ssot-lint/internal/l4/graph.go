package l4

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

const (
	DocumentPrefix   = "document:"
	ContractPrefix   = "contract:"
	CarrierPrefix    = "carrier:"
	AcceptancePrefix = "acceptance:"
	ExamplePrefix    = "example:"
	OwnershipPath    = "docs/architecture/ownership.md"
)

var (
	journeyLinkRe = regexp.MustCompile(`\]\(\.\./user-journey/([0-9a-z-]+\.md)\)`)
	graphCheckRe  = regexp.MustCompile(`\A[a-z][a-z0-9-]*/` + IDPattern + `\z`)
	ledgerRowRe   = regexp.MustCompile(`\A\|` + pyre.SpaceClass + "*`?(" + IDPattern + ")`?" + pyre.SpaceClass + `*\|`)
)

type Edge struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
}

type DependencyGraph struct {
	Nodes      map[string]struct{}
	Edges      []Edge
	Unresolved []string
}

func (g DependencyGraph) Incoming(target, kind string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, e := range g.Edges {
		if e.Target == target && (kind == "" || e.Kind == kind) {
			out[e.Source] = struct{}{}
		}
	}
	return out
}

func (g DependencyGraph) Outgoing(source, kind string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, e := range g.Edges {
		if e.Source == source && (kind == "" || e.Kind == kind) {
			out[e.Target] = struct{}{}
		}
	}
	return out
}

func (g DependencyGraph) ReverseReachable(starts []string) map[string]struct{} {
	return g.closure(starts)
}

func (g DependencyGraph) closure(starts []string) map[string]struct{} {
	result := make(map[string]struct{}, len(starts))
	pending := make([]string, 0, len(starts))
	for _, s := range starts {
		if _, ok := result[s]; !ok {
			result[s] = struct{}{}
			pending = append(pending, s)
		}
	}
	for len(pending) > 0 {
		cur := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		adj := g.Incoming(cur, "")
		for node := range adj {
			if _, seen := result[node]; !seen {
				result[node] = struct{}{}
				pending = append(pending, node)
			}
		}
	}
	return result
}

func DocumentNode(rel string) string {
	return DocumentPrefix + normalizeRelPosix(rel)
}

func ContractNode(slug string) string {
	return ContractPrefix + slug
}

func AcceptanceNode(anchor string) string {
	return AcceptancePrefix + anchor
}

func IsCheckNode(value string) bool {
	return graphCheckRe.MatchString(value)
}

func LedgerRows(body string) map[string][]string {
	result := make(map[string][]string)
	inv := normalizeNewlinesStr(InventoryText(body))
	for _, line := range strings.Split(inv, "\n") {
		if m := ledgerRowRe.FindStringSubmatch(line); m != nil {
			result[m[1]] = append(result[m[1]], line)
		}
	}
	return result
}

func compareEdges(a, b Edge) int {
	if a.Source != b.Source {
		return strings.Compare(a.Source, b.Source)
	}
	if a.Target != b.Target {
		return strings.Compare(a.Target, b.Target)
	}
	if a.Kind != b.Kind {
		return strings.Compare(a.Kind, b.Kind)
	}
	return strings.Compare(a.Evidence, b.Evidence)
}

func BuildDependencyGraph(root string) (DependencyGraph, error) {
	resolvedRoot := resolvePath(root)
	nodes := make(map[string]struct{})
	edgeSet := make(map[Edge]struct{})
	unresolvedSet := make(map[string]struct{})

	link := func(source, target, kind, evidence string) {
		nodes[source] = struct{}{}
		nodes[target] = struct{}{}
		edgeSet[Edge{
			Source:   source,
			Target:   target,
			Kind:     kind,
			Evidence: normalizeRelPosix(evidence),
		}] = struct{}{}
	}

	storyDir := filepath.Join(root, filepath.FromSlash(StoryRoot))
	if entries, err := os.ReadDir(storyDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			full := filepath.Join(storyDir, entry.Name())
			rel := relPosixPath(resolvedRoot, resolvePath(full))
			raw, err := os.ReadFile(full)
			if err != nil {
				return DependencyGraph{}, err
			}
			body := string(raw)
			inv := StoryInventoryFromText(body)
			for anchor := range inv.Acceptances {
				link(AcceptanceNode(anchor), DocumentNode(rel), "defined-in-story", rel)
			}
			for ex, anchors := range inv.Examples {
				link(ExamplePrefix+ex, DocumentNode(rel), "defined-in-story", rel)
				for anchor := range anchors {
					link(ExamplePrefix+ex, AcceptanceNode(anchor), "illustrates", rel)
				}
			}
			storyDoc := mdmodel.Parse(rel, raw)
			if sec, ok := findH2Section(storyDoc, "旅程锚点与切分类型"); ok {
				secText := string(storyDoc.SectionBody(sec))
				for _, m := range journeyLinkRe.FindAllStringSubmatch(secText, -1) {
					link(DocumentNode(rel), DocumentNode(path.Join("docs/user-journey", m[1])), "anchored-in-journey", rel)
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return DependencyGraph{}, err
	}

	type consumedLink struct {
		source   string
		target   string
		evidence string
	}
	var consumedSeamLinks []consumedLink
	modPages, err := ModulePages(root)
	if err != nil {
		return DependencyGraph{}, err
	}
	for _, module := range sortedMapKeys(modPages) {
		full := modPages[module]
		rel := relPosixPath(resolvedRoot, resolvePath(full))
		docNode := DocumentNode(rel)
		raw, err := os.ReadFile(full)
		if err != nil {
			return DependencyGraph{}, err
		}
		body := string(raw)
		link(CarrierPrefix+module, docNode, "defined-by-module", rel)
		for _, ctx := range MarkdownCodeSpans(MarkdownMetadata(body, "Context")) {
			if ctx != "-" {
				link(CarrierPrefix+module, DocumentNode(path.Join("docs/domain", ctx+".md")), "realizes-context", rel)
			}
		}
		modDoc := mdmodel.Parse(rel, raw)
		if sec, ok := findH2Section(modDoc, "Seams"); ok {
			for _, tbl := range modDoc.TablesInSection(sec) {
				dirIdx := tableColIndex(tbl, "Direction")
				peerIdx := tableColIndex(tbl, "Peer carrier")
				seamIdx := tableColIndex(tbl, "Seam")
				valIdx := tableColIndex(tbl, "Value / Fact")
				if dirIdx < 0 || seamIdx < 0 {
					continue
				}
				for _, row := range tbl.Rows {
					if max(dirIdx, seamIdx) >= len(row.Cells) {
						continue
					}
					kind := trimBacktickSpace(row.Cells[dirIdx])
					if kind == "produces" || kind == "consumes" {
						name := module + "#" + trimBacktickSpace(row.Cells[seamIdx])
						link(name, docNode, "defined-in-module", rel)
						peerCell := ""
						if peerIdx >= 0 && peerIdx < len(row.Cells) {
							peerCell = trimBacktickSpace(row.Cells[peerIdx])
						}
						if kind == "consumes" && !strings.HasPrefix(peerCell, "external:") && valIdx >= 0 && valIdx < len(row.Cells) {
							for _, pair := range FindSeamRefs(row.Cells[valIdx]) {
								consumedSeamLinks = append(consumedSeamLinks, consumedLink{
									source:   name,
									target:   pair[0] + "#" + pair[1],
									evidence: rel,
								})
							}
						}
					}
				}
			}
		}
	}

	defined := make(map[string]struct{}, len(nodes))
	for n := range nodes {
		defined[n] = struct{}{}
	}
	for _, cl := range consumedSeamLinks {
		if _, ok := defined[cl.target]; !ok {
			unresolvedSet[fmt.Sprintf("%s: unresolved module seam %s", cl.source, cl.target)] = struct{}{}
		}
		link(cl.source, cl.target, "consumes-seam", cl.evidence)
	}

	ownershipFull := filepath.Join(root, filepath.FromSlash(OwnershipPath))
	if isRegularFile(ownershipFull) {
		carriers, err := CarrierRegistry(root)
		if err != nil {
			return DependencyGraph{}, err
		}
		hasSysOverview := isRegularFile(filepath.Join(root, filepath.FromSlash(SystemOverview)))
		for carrier := range carriers {
			link(CarrierPrefix+carrier, DocumentNode(OwnershipPath), "registered-by", OwnershipPath)
			if hasSysOverview {
				link(CarrierPrefix+carrier, DocumentNode(SystemOverview), "defined-by-architecture", SystemOverview)
			}
		}
	}

	contractFiles, err := globContractFiles(root)
	if err != nil {
		return DependencyGraph{}, err
	}
	for _, p := range contractFiles {
		c, err := ParseContract(p)
		if err != nil {
			return DependencyGraph{}, err
		}
		rel := relPosixPath(resolvedRoot, resolvePath(c.Path))
		owner := ContractNode(c.Slug)
		link(owner, DocumentNode(rel), "defined-in-contract", rel)
		for _, module := range c.Modules {
			target := CarrierPrefix + module
			if _, ok := defined[target]; !ok {
				unresolvedSet[fmt.Sprintf("%s: unresolved module %s", c.Slug, module)] = struct{}{}
			}
			link(owner, target, "owned-by-module", rel)
		}
		for _, test := range c.Tests {
			source := c.Slug + "/" + test.Identity
			link(source, owner, "defined-in-contract", rel)
			if !test.Canonical {
				continue
			}
			for anchor := range ACReferences(test.Anchors) {
				target := AcceptanceNode(anchor)
				if _, ok := defined[target]; !ok {
					unresolvedSet[fmt.Sprintf("%s: unresolved acceptance %s", source, anchor)] = struct{}{}
				}
				link(source, target, "covers", rel)
			}
			for ex := range ExampleReferences(test.Anchors) {
				link(source, ExamplePrefix+ex, "covers", rel)
			}
			seamTargets := make(map[string]struct{})
			for _, pair := range FindSeamRefs(test.Anchors) {
				seamTargets[pair[0]+"#"+pair[1]] = struct{}{}
			}
			for _, ref := range c.Seams {
				if mod, seam, ok := strings.Cut(ref, "#"); ok {
					seamTargets[mod+"#"+seam] = struct{}{}
				}
			}
			for target := range seamTargets {
				if _, ok := defined[target]; !ok {
					unresolvedSet[fmt.Sprintf("%s: unresolved module seam %s", source, target)] = struct{}{}
				}
				link(source, target, "tests-seam", rel)
			}
		}
	}

	edges := make([]Edge, 0, len(edgeSet))
	for e := range edgeSet {
		edges = append(edges, e)
	}
	slices.SortFunc(edges, compareEdges)

	unresolved := sortedSetKeys(unresolvedSet)
	sort.Strings(unresolved)
	return DependencyGraph{
		Nodes:      nodes,
		Edges:      edges,
		Unresolved: nonNilSlice(unresolved),
	}, nil
}
