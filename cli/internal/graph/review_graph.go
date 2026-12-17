package graph

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/l4"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

type ReviewNode struct {
	Identity string
	Kind     string
	Path     string
	Line     int
	EndLine  int
	Text     string
}

type ReviewGraph struct {
	Nodes      map[string]ReviewNode
	NodeOrder  []string
	Edges      []l4.Edge
	Unresolved []string
}

type DocumentPattern struct {
	Kind string
	Re   *regexp.Regexp
}

var (
	patMission = DocumentPattern{Kind: "mission", Re: regexp.MustCompile(`MIS-[A-Z0-9]+(?:-[A-Z0-9]+)*`)}
	patOutcome = DocumentPattern{Kind: "outcome", Re: regexp.MustCompile(`OC-` + pyre.DigitClass + `{4}`)}
	patJourney = DocumentPattern{Kind: "journey", Re: regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}`)}
	patStory   = DocumentPattern{Kind: "story", Re: regexp.MustCompile(`US-` + pyre.DigitClass + `{4}`)}

	storyRowRe    = regexp.MustCompile(`\A\|` + pyre.SpaceClass + "*`?((?:AC|EX)-" + pyre.DigitClass + `{2})` + "`?" + pyre.SpaceClass + `*\|`)
	journeyRowRe  = regexp.MustCompile(`\A\|` + pyre.SpaceClass + "*`?(UJ-" + pyre.DigitClass + `{2}\.[SD]` + pyre.DigitClass + `{2})` + "`?" + pyre.SpaceClass + `*\|`)
	moduleRowRe   = regexp.MustCompile(`\A\|` + pyre.SpaceClass + `*(?:produces|consumes)` + pyre.SpaceClass + `*\|[^|]+\|` + pyre.SpaceClass + "*`?([a-z][a-z0-9-]*)`?" + pyre.SpaceClass + `*\|`)
	contractRowRe = regexp.MustCompile(`\A\|` + pyre.SpaceClass + "*`?(" + l4.IDPattern + ")`?" + pyre.SpaceClass + `*\|`)
	crossRefRe    = regexp.MustCompile(`(?:MIS-[A-Z0-9]+(?:-[A-Z0-9]+)*|OC-` + pyre.DigitClass + `{4}|UJ-` + pyre.DigitClass + `{2}(?:\.[SD]` + pyre.DigitClass + `{2})?|US-` + pyre.DigitClass + `{4}/(?:AC|EX)-` + pyre.DigitClass + `{2})`)
)

func RelativeKey(p, root string) string {
	np := path.Clean(strings.ReplaceAll(p, `\`, `/`))
	nr := path.Clean(strings.ReplaceAll(root, `\`, `/`))
	if np == nr {
		return "."
	}
	prefix := nr
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	if strings.HasPrefix(np, prefix) {
		return strings.TrimPrefix(np, prefix)
	}
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

func DocumentPatterns(relative string) []DocumentPattern {
	if relative == "docs/MISSION.md" {
		return []DocumentPattern{patMission}
	}
	if strings.Contains(relative, "/outcome/") {
		return []DocumentPattern{patOutcome}
	}
	if strings.Contains(relative, "/user-journey/") {
		return []DocumentPattern{patJourney}
	}
	if strings.Contains(relative, "/user-story/") {
		return []DocumentPattern{patStory}
	}
	return nil
}

func compareEdges(a, b l4.Edge) int {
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

func BuildReviewGraph(root string) (ReviewGraph, error) {
	resolvedRoot := resolvePath(root)
	nodes := make(map[string]ReviewNode)
	var nodeOrder []string
	edgeSet := make(map[l4.Edge]struct{})
	unresolvedSet := make(map[string]struct{})
	byPath := make(map[string]string)

	define := func(identity, kind, relative string, line, end int, text string) {
		if _, exists := nodes[identity]; exists {
			unresolvedSet[fmt.Sprintf("duplicate definition %s", identity)] = struct{}{}
			return
		}
		nodes[identity] = ReviewNode{
			Identity: identity,
			Kind:     kind,
			Path:     relative,
			Line:     line,
			EndLine:  end,
			Text:     text,
		}
		nodeOrder = append(nodeOrder, identity)
	}

	docsDir := filepath.Join(resolvedRoot, "docs")
	var paths []string
	if info, err := os.Stat(docsDir); err == nil && info.IsDir() {
		err = filepath.WalkDir(docsDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".md") || name == "README.md" {
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel := RelativeKey(p, resolvedRoot)
			if strings.HasPrefix(rel, "docs/ops/") {
				return nil
			}
			paths = append(paths, p)
			return nil
		})
		if err != nil {
			return ReviewGraph{}, err
		}
	}
	slices.SortFunc(paths, comparePosixPaths)

	moduleDir := filepath.Join(resolvedRoot, filepath.FromSlash(l4.ModuleRoot))
	for _, p := range paths {
		relative := RelativeKey(p, resolvedRoot)
		raw, err := os.ReadFile(p)
		if err != nil {
			return ReviewGraph{}, err
		}
		body := normalizeNewlines(string(raw))
		lines := pySplitLines(body)

		identity := "document:" + relative
		kind := "document"
		for _, pat := range DocumentPatterns(relative) {
			if matched, _, ok := pyre.FindFirstString(pat.Re, body, true, false); ok {
				identity = matched
				kind = pat.Kind
			}
		}

		baseName := filepath.Base(p)
		if strings.HasSuffix(baseName, "-contract.md") {
			contract, err := l4.ParseContract(p)
			if err != nil {
				return ReviewGraph{}, err
			}
			identity = "contract:" + contract.Slug
			kind = "contract"
		} else if filepath.Dir(p) == moduleDir {
			identity = strings.TrimSuffix(baseName, ".md")
			kind = "module"
		}

		endLine := max(1, len(lines))
		define(identity, kind, relative, 1, endLine, body)
		byPath[relative] = identity

		for idx, line := range lines {
			number := idx + 1
			child := ""
			switch kind {
			case "story":
				if m := storyRowRe.FindStringSubmatch(line); m != nil {
					child = identity + "/" + m[1]
				}
			case "journey":
				if m := journeyRowRe.FindStringSubmatch(line); m != nil {
					child = m[1]
				}
			case "module":
				if m := moduleRowRe.FindStringSubmatch(line); m != nil {
					child = identity + "#" + m[1]
				}
			case "contract":
				if m := contractRowRe.FindStringSubmatch(line); m != nil {
					child = strings.TrimPrefix(identity, "contract:") + "/" + m[1]
				}
			}
			if child != "" {
				childKind := "journey-node"
				if slash := strings.LastIndexByte(child, '/'); slash >= 0 {
					tail := child[slash+1:]
					prefix, _, _ := strings.Cut(tail, "-")
					childKind = strings.ToLower(prefix)
				} else if strings.ContainsRune(child, '#') {
					childKind = "seam"
				}
				define(child, childKind, relative, number, number, line)
				edgeSet[l4.Edge{
					Source:   child,
					Target:   identity,
					Kind:     "context",
					Evidence: fmt.Sprintf("%s:%d", relative, number),
				}] = struct{}{}
			}
		}
	}

	depGraph, err := l4.BuildDependencyGraph(resolvedRoot)
	if err != nil {
		return ReviewGraph{}, err
	}
	aliases := make(map[string]string, len(depGraph.Nodes))
	for node := range depGraph.Nodes {
		if strings.HasPrefix(node, "document:") {
			rel := strings.TrimPrefix(node, "document:")
			if mapped, ok := byPath[rel]; ok {
				aliases[node] = mapped
			} else {
				aliases[node] = node
			}
		} else if strings.HasPrefix(node, "acceptance:") || strings.HasPrefix(node, "example:") || strings.HasPrefix(node, "carrier:") {
			_, rest, _ := strings.Cut(node, ":")
			aliases[node] = rest
		} else {
			aliases[node] = node
		}
	}

	for _, edge := range depGraph.Edges {
		source := aliases[edge.Source]
		target := aliases[edge.Target]
		if source == target {
			continue
		}
		edgeKind := "depends-on"
		if edge.Kind == "covers" {
			edgeKind = "covers"
		} else if strings.HasPrefix(edge.Kind, "defined-") {
			edgeKind = "context"
		}
		edgeSet[l4.Edge{
			Source:   source,
			Target:   target,
			Kind:     edgeKind,
			Evidence: edge.Evidence,
		}] = struct{}{}
	}

	for _, id := range nodeOrder {
		node := nodes[id]
		switch node.Kind {
		case "mission", "outcome", "journey", "story", "module", "document":
		default:
			continue
		}
		refs := pyre.FindAllStrings(crossRefRe, node.Text, true, true)
		for _, ref := range refs {
			if ref == node.Identity || strings.HasPrefix(ref, node.Identity+".") {
				continue
			}
			if _, ok := nodes[ref]; ok {
				edgeSet[l4.Edge{
					Source:   node.Identity,
					Target:   ref,
					Kind:     "depends-on",
					Evidence: node.Path,
				}] = struct{}{}
			} else {
				unresolvedSet[fmt.Sprintf("%s: unresolved reference %s", node.Identity, ref)] = struct{}{}
			}
		}
	}

	for _, item := range depGraph.Unresolved {
		unresolvedSet[item] = struct{}{}
	}

	edges := make([]l4.Edge, 0, len(edgeSet))
	for e := range edgeSet {
		edges = append(edges, e)
	}
	slices.SortFunc(edges, compareEdges)

	unresolved := make([]string, 0, len(unresolvedSet))
	for u := range unresolvedSet {
		unresolved = append(unresolved, u)
	}
	sort.Strings(unresolved)

	return ReviewGraph{
		Nodes:      nodes,
		NodeOrder:  nodeOrder,
		Edges:      edges,
		Unresolved: unresolved,
	}, nil
}
