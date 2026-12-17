package graph

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/l4"
)

const (
	ContextKind      = "context"
	SemanticStatus   = "unverified"
	SemanticVerdict  = "not-asserted"
	SnapshotSuffix   = ".md"
	TextLimit        = 2000
	StatusComplete   = "complete"
	StatusIncomplete = "incomplete"
)

var (
	propagatingKinds = map[string]struct{}{
		"depends-on":      {},
		"covers":          {},
		"participates-in": {},
	}
	documentRoots = []string{"docs"}
)

type UnresolvableError struct {
	Msg string
}

func (e *UnresolvableError) Error() string {
	return e.Msg
}

type ScopeSegment struct {
	Line      int     `json:"line"`
	EndLine   int     `json:"end_line"`
	Text      *string `json:"text,omitempty"`
	Truncated bool    `json:"truncated,omitempty"`
}

type ScopeItemPayload struct {
	ID      string        `json:"id"`
	Kind    string        `json:"kind"`
	Path    string        `json:"path"`
	Roles   []string      `json:"roles"`
	Before  *ScopeSegment `json:"before"`
	After   *ScopeSegment `json:"after"`
	Reasons []string      `json:"reasons"`
}

type SnapshotInfo struct {
	Members int    `json:"members"`
	Suffix  string `json:"suffix"`
}

type ScopeCounts struct {
	Seeds         int `json:"seeds"`
	Impacted      int `json:"impacted"`
	Upstream      int `json:"upstream"`
	Context       int `json:"context"`
	Edges         int `json:"edges"`
	Relationships int `json:"relationships"`
	Unresolved    int `json:"unresolved"`
}

type ScopeRelationship struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
	Change   string `json:"change"`
}

type ScopeEdgeRow struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
	Graph    string `json:"graph"`
}

type ScopeReport struct {
	Against         string                      `json:"against"`
	BaseRef         string                      `json:"base_ref"`
	SemanticStatus  string                      `json:"semantic_status"`
	SemanticVerdict string                      `json:"semantic_verdict"`
	ScopeStatus     string                      `json:"scope_status"`
	Snapshot        SnapshotInfo                `json:"snapshot"`
	Counts          ScopeCounts                 `json:"counts"`
	Seeds           []ScopeItemPayload          `json:"seeds"`
	Impacted        []ScopeItemPayload          `json:"impacted"`
	Upstream        []ScopeItemPayload          `json:"upstream"`
	Context         []ScopeItemPayload          `json:"context"`
	Items           map[string]ScopeItemPayload `json:"items"`
	Relationships   []ScopeRelationship         `json:"relationships"`
	Edges           []ScopeEdgeRow              `json:"edges"`
	Unresolved      []string                    `json:"unresolved"`
	GraphUnresolved []string                    `json:"graph_unresolved"`
	Manual          []string                    `json:"manual"`
}

type scopeRawSegment struct {
	line    int
	endLine int
	text    string
}

type scopeItem struct {
	identity string
	kind     string
	path     string
	before   *scopeRawSegment
	after    *scopeRawSegment
	reasons  []string
}

func (it scopeItem) payload(roles []string, withText bool) ScopeItemPayload {
	formatSeg := func(seg *scopeRawSegment) *ScopeSegment {
		if seg == nil {
			return nil
		}
		if !withText {
			return &ScopeSegment{Line: seg.line, EndLine: seg.endLine}
		}
		if utf8.RuneCountInString(seg.text) <= TextLimit {
			txt := seg.text
			return &ScopeSegment{Line: seg.line, EndLine: seg.endLine, Text: &txt}
		}
		runes := []rune(seg.text)
		txt := string(runes[:TextLimit])
		return &ScopeSegment{Line: seg.line, EndLine: seg.endLine, Text: &txt, Truncated: true}
	}
	r := make([]string, len(roles))
	copy(r, roles)
	reasonsCopy := make([]string, len(it.reasons))
	copy(reasonsCopy, it.reasons)
	return ScopeItemPayload{
		ID:      it.identity,
		Kind:    it.kind,
		Path:    it.path,
		Roles:   r,
		Before:  formatSeg(it.before),
		After:   formatSeg(it.after),
		Reasons: reasonsCopy,
	}
}

func safeMember(destination, relative string) (string, error) {
	if relative == "" || strings.HasPrefix(relative, "/") || filepath.IsAbs(relative) {
		return "", &UnresolvableError{Msg: fmt.Sprintf("refusing unsafe snapshot member %s", pyRepr(relative))}
	}
	for _, part := range strings.Split(strings.ReplaceAll(relative, `\`, `/`), "/") {
		if part == ".." {
			return "", &UnresolvableError{Msg: fmt.Sprintf("refusing unsafe snapshot member %s", pyRepr(relative))}
		}
	}
	base := resolvePath(destination)
	target := resolvePath(filepath.Join(base, filepath.FromSlash(relative)))
	if target != base && !strings.HasPrefix(target, base+string(filepath.Separator)) {
		return "", &UnresolvableError{Msg: fmt.Sprintf("snapshot member escapes destination: %s", pyRepr(relative))}
	}
	return target, nil
}

func extractSnapshot(root, ref, destination, legacyRoot string) ([]string, error) {
	args := append([]string{"ls-tree", "-r", "-z", ref, "--"}, documentRoots...)
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := pyTrimSpace(stderr.String())
		if detail == "" {
			detail = pyTrimSpace(stdout.String())
		}
		lines := pySplitLines(detail)
		msg := "git ls-tree failed"
		if len(lines) > 0 {
			msg = lines[len(lines)-1]
		}
		return nil, &UnresolvableError{Msg: "cannot list base tree: " + msg}
	}

	type blobEntry struct {
		blob      string
		path      string
		canonical bool
	}
	var entries []blobEntry
	entryIndexes := make(map[string]int)
	for _, rawEntry := range bytes.Split(stdout.Bytes(), []byte{0}) {
		if len(rawEntry) == 0 {
			continue
		}
		header, memberPath, ok := strings.Cut(string(rawEntry), "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			continue
		}
		mode, kind, blob := fields[0], fields[1], fields[2]
		if kind != "blob" || (mode != "100644" && mode != "100755") {
			continue
		}
		if !strings.HasSuffix(memberPath, SnapshotSuffix) {
			continue
		}
		mappedPath := memberPath
		if strings.HasSuffix(memberPath, "-contract.md") {
			mappedPath = l4.CurrentContractPath(memberPath, legacyRoot)
		}
		entry := blobEntry{
			blob:      blob,
			path:      mappedPath,
			canonical: isRelativeToPrefix(memberPath, l4.ContractRoot),
		}
		if idx, exists := entryIndexes[mappedPath]; exists {
			if entry.canonical && !entries[idx].canonical {
				entries[idx] = entry
			}
			continue
		}
		entryIndexes[mappedPath] = len(entries)
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return []string{}, nil
	}

	var batchIn bytes.Buffer
	for _, e := range entries {
		batchIn.WriteString(e.blob)
		batchIn.WriteByte('\n')
	}
	catCmd := exec.Command("git", "cat-file", "--batch")
	catCmd.Dir = root
	catCmd.Stdin = &batchIn
	var catOut bytes.Buffer
	catCmd.Stdout = &catOut
	if err := catCmd.Run(); err != nil {
		return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot read base member %s", pyRepr(entries[0].path))}
	}

	reader := bufio.NewReader(&catOut)
	members := make([]string, 0, len(entries))
	for _, e := range entries {
		hdr, err := reader.ReadString('\n')
		if err != nil {
			return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot read base member %s", pyRepr(e.path))}
		}
		parts := strings.Fields(hdr)
		if len(parts) < 3 || parts[1] == "missing" {
			return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot read base member %s", pyRepr(e.path))}
		}
		size, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || size < 0 {
			return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot read base member %s", pyRepr(e.path))}
		}
		content := make([]byte, size)
		if _, err := io.ReadFull(reader, content); err != nil {
			return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot read base member %s", pyRepr(e.path))}
		}
		_, _ = reader.ReadByte()

		target, err := safeMember(destination, e.path)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot write base member %s: %v", pyRepr(e.path), err)}
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot write base member %s: %v", pyRepr(e.path), err)}
		}
		members = append(members, e.path)
	}

	sort.Strings(members)
	return members, nil
}

func makeRawSegment(node *ReviewNode) *scopeRawSegment {
	if node == nil {
		return nil
	}
	return &scopeRawSegment{line: node.Line, endLine: node.EndLine, text: node.Text}
}

func residualProse(text string, nodes []ReviewNode) []string {
	lines := pySplitLines(text)
	covered := make(map[int]struct{})
	for _, node := range nodes {
		start, end := node.Line, node.EndLine
		if end < start {
			start, end = end, start
		}
		for i := start; i <= end; i++ {
			covered[i] = struct{}{}
		}
	}
	out := make([]string, 0)
	for i, line := range lines {
		lineNum := i + 1
		if _, ok := covered[lineNum]; ok {
			continue
		}
		trimmed := pyTrimSpace(l4.WithoutDerivedTitles(line))
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	sort.Strings(out)
	return out
}

func rootNodeOf(nodes []ReviewNode) *ReviewNode {
	var best *ReviewNode
	for i := range nodes {
		n := &nodes[i]
		if n.Line != 1 {
			continue
		}
		if best == nil || n.EndLine > best.EndLine || (n.EndLine == best.EndLine && n.Identity > best.Identity) {
			best = n
		}
	}
	return best
}

func readSafeJoined(root, rel string) string {
	if rel == "" || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return ""
	}
	for _, part := range strings.Split(strings.ReplaceAll(rel, `\`, `/`), "/") {
		if part == ".." {
			return ""
		}
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	if !isRegularFile(full) {
		return ""
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return ""
	}
	return normalizeNewlines(string(raw))
}

func traverseScope(starts map[string]struct{}, edges []l4.Edge, kinds map[string]struct{}, reverse bool) map[string]string {
	adj := make(map[string][]l4.Edge)
	for _, edge := range edges {
		if _, ok := kinds[edge.Kind]; !ok {
			continue
		}
		key := edge.Source
		if reverse {
			key = edge.Target
		}
		adj[key] = append(adj[key], edge)
	}

	found := make(map[string]string)
	frontier := sortedSetKeys(starts)
	label := "dependency"
	if reverse {
		label = "consumer"
	}

	for len(frontier) > 0 {
		nextSet := make(map[string]struct{})
		for _, curr := range frontier {
			list := adj[curr]
			sorted := make([]l4.Edge, len(list))
			copy(sorted, list)
			slices.SortFunc(sorted, func(a, b l4.Edge) int {
				var aNode, bNode string
				if reverse {
					aNode, bNode = a.Source, b.Source
				} else {
					aNode, bNode = a.Target, b.Target
				}
				if aNode != bNode {
					return strings.Compare(aNode, bNode)
				}
				if a.Kind != b.Kind {
					return strings.Compare(a.Kind, b.Kind)
				}
				return strings.Compare(a.Evidence, b.Evidence)
			})
			for _, edge := range sorted {
				nxt := edge.Target
				if reverse {
					nxt = edge.Source
				}
				if _, inStart := starts[nxt]; inStart {
					continue
				}
				if _, seen := found[nxt]; seen {
					continue
				}
				found[nxt] = fmt.Sprintf("%s of %s via %s (%s)", label, curr, edge.Kind, edge.Evidence)
				nextSet[nxt] = struct{}{}
			}
		}
		frontier = sortedSetKeys(nextSet)
	}
	return found
}

func contextNeighbours(starts map[string]struct{}, edges []l4.Edge) map[string]string {
	sorted := make([]l4.Edge, len(edges))
	copy(sorted, edges)
	slices.SortFunc(sorted, func(a, b l4.Edge) int {
		if a.Source != b.Source {
			return strings.Compare(a.Source, b.Source)
		}
		if a.Target != b.Target {
			return strings.Compare(a.Target, b.Target)
		}
		return strings.Compare(a.Evidence, b.Evidence)
	})

	found := make(map[string]string)
	for _, edge := range sorted {
		if edge.Kind != ContextKind {
			continue
		}
		_, srcIn := starts[edge.Source]
		_, tgtIn := starts[edge.Target]
		if srcIn && !tgtIn {
			if _, ok := found[edge.Target]; !ok {
				found[edge.Target] = fmt.Sprintf("context of %s (%s)", edge.Source, edge.Evidence)
			}
		}
		if tgtIn && !srcIn {
			if _, ok := found[edge.Source]; !ok {
				found[edge.Source] = fmt.Sprintf("context of %s (%s)", edge.Target, edge.Evidence)
			}
		}
	}
	return found
}

func incidentEdges(edges []l4.Edge, identities map[string]struct{}) []l4.Edge {
	out := make([]l4.Edge, 0)
	for _, e := range edges {
		_, srcIn := identities[e.Source]
		_, tgtIn := identities[e.Target]
		if srcIn || tgtIn {
			out = append(out, e)
		}
	}
	return out
}

func sanitizeSnapshotPath(text, snapshot string) string {
	return pyTrimSpace(strings.ReplaceAll(text, snapshot, "<base>"))
}

func isRelativeToPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

func pureContractMoves(root, baseRef, legacyRoot string) (map[string]struct{}, error) {
	args := append([]string{"-c", "core.quotepath=false", "diff", "--name-status", "-M", baseRef, "--"}, documentRoots...)
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := pyTrimSpace(stderr.String())
		if detail == "" {
			detail = pyTrimSpace(stdout.String())
		}
		lines := pySplitLines(detail)
		msg := "git diff failed"
		if len(lines) > 0 {
			msg = lines[len(lines)-1]
		}
		return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot diff the working tree against %s: %s", baseRef, msg)}
	}
	moved := make(map[string]struct{})
	for _, line := range pySplitLines(stdout.String()) {
		parts := strings.Split(line, "\t")
		if len(parts) == 3 && parts[0] == "R100" {
			source := strings.ReplaceAll(parts[1], `\`, `/`)
			target := strings.ReplaceAll(parts[2], `\`, `/`)
			if legacyRoot != "" && strings.HasSuffix(source, "-contract.md") &&
				isRelativeToPrefix(source, legacyRoot) && isRelativeToPrefix(target, l4.ContractRoot) &&
				l4.CurrentContractPath(source, legacyRoot) == target {
				moved[source] = struct{}{}
				moved[target] = struct{}{}
			}
		}
	}
	return moved, nil
}

func changedDocs(root, baseRef, legacyRoot string) ([]string, error) {
	changed, err := l4.ChangedPaths(root, baseRef)
	if err != nil {
		return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot diff the working tree against %s: %v", baseRef, err)}
	}
	moved, err := pureContractMoves(root, baseRef, legacyRoot)
	if err != nil {
		return nil, err
	}
	normalized := make(map[string]struct{})
	for raw := range changed {
		p := strings.ReplaceAll(raw, `\`, `/`)
		if _, isMoved := moved[p]; isMoved {
			continue
		}
		if legacyRoot != "" && strings.HasSuffix(p, "-contract.md") && isRelativeToPrefix(p, legacyRoot) {
			if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(p))); os.IsNotExist(statErr) {
				p = l4.CurrentContractPath(p, legacyRoot)
			}
		}
		if strings.HasPrefix(p, documentRoots[0]+"/") && path.Base(p) != "README.md" && strings.HasSuffix(p, SnapshotSuffix) {
			normalized[p] = struct{}{}
		}
	}
	return sortedSetKeys(normalized), nil
}

func normalizeManualPath(value string) string {
	s := strings.ReplaceAll(value, `\`, `/`)
	return path.Clean(s)
}

func BuildScopeReport(root, against string, anchors, paths []string) (*ScopeReport, error) {
	resolvedRoot := resolvePath(root)
	info, err := os.Stat(resolvedRoot)
	if err != nil || !info.IsDir() {
		return nil, &UnresolvableError{Msg: fmt.Sprintf("--root %s is not a directory", resolvedRoot)}
	}
	cfg, err := config.Load(resolvedRoot)
	if err != nil {
		return nil, err
	}
	baseRef, err := l4.ResolveMergeBase(resolvedRoot, against)
	if err != nil {
		return nil, &UnresolvableError{Msg: err.Error()}
	}
	working, err := BuildReviewGraph(resolvedRoot)
	if err != nil {
		return nil, &UnresolvableError{Msg: fmt.Sprintf("working tree review graph unavailable: %v", err)}
	}

	tmpDir, err := os.MkdirTemp("", "ssot-review-base-*")
	if err != nil {
		return nil, &UnresolvableError{Msg: fmt.Sprintf("cannot create snapshot directory: %v", err)}
	}
	defer os.RemoveAll(tmpDir)

	snapshot := resolvePath(tmpDir)
	members, err := extractSnapshot(resolvedRoot, baseRef, snapshot, cfg.LegacyContractRoot)
	if err != nil {
		return nil, err
	}
	base, err := BuildReviewGraph(snapshot)
	if err != nil {
		return nil, &UnresolvableError{Msg: fmt.Sprintf("base snapshot review graph unavailable: %v", err)}
	}
	return buildScopeReportFromGraphs(resolvedRoot, snapshot, against, baseRef, base, working, members, anchors, paths, cfg.LegacyContractRoot)
}

func buildScopeReportFromGraphs(
	root, snapshot, against, baseRef string,
	base, working ReviewGraph,
	members, anchors, paths []string, legacyRoot string,
) (*ScopeReport, error) {
	unresolved := make(map[string]struct{})
	graphUnresolved := make(map[string]struct{})
	reasons := make(map[string][]string)
	manual := make(map[string]struct{})

	addReason := func(identity, text string) {
		bucket := reasons[identity]
		if !slices.Contains(bucket, text) {
			reasons[identity] = append(bucket, text)
		}
	}

	baseNodes, workingNodes := base.Nodes, working.Nodes
	baseEdgeSet := make(map[l4.Edge]struct{}, len(base.Edges))
	workingEdgeSet := make(map[l4.Edge]struct{}, len(working.Edges))
	unionEdgeSet := make(map[l4.Edge]struct{}, len(base.Edges)+len(working.Edges))
	for _, e := range base.Edges {
		baseEdgeSet[e] = struct{}{}
		unionEdgeSet[e] = struct{}{}
	}
	for _, e := range working.Edges {
		workingEdgeSet[e] = struct{}{}
		unionEdgeSet[e] = struct{}{}
	}
	unionEdges := make([]l4.Edge, 0, len(unionEdgeSet))
	for e := range unionEdgeSet {
		unionEdges = append(unionEdges, e)
	}
	slices.SortFunc(unionEdges, compareEdges)

	changed := make(map[string]struct{})
	baseByPath := make(map[string][]ReviewNode)
	workingByPath := make(map[string][]ReviewNode)
	for _, id := range base.NodeOrder {
		n := baseNodes[id]
		baseByPath[n.Path] = append(baseByPath[n.Path], n)
	}
	for _, id := range working.NodeOrder {
		n := workingNodes[id]
		workingByPath[n.Path] = append(workingByPath[n.Path], n)
	}

	allPathsSet := make(map[string]struct{}, len(baseByPath)+len(workingByPath))
	for p := range baseByPath {
		allPathsSet[p] = struct{}{}
	}
	for p := range workingByPath {
		allPathsSet[p] = struct{}{}
	}
	rootOf := make(map[string]string)
	for _, p := range sortedSetKeys(allPathsSet) {
		if rn := rootNodeOf(workingByPath[p]); rn != nil {
			rootOf[p] = rn.Identity
		} else if rn := rootNodeOf(baseByPath[p]); rn != nil {
			rootOf[p] = rn.Identity
		}
	}
	rootIDs := make(map[string]struct{}, len(rootOf))
	for _, id := range rootOf {
		rootIDs[id] = struct{}{}
	}

	elementNodes := func(byPath map[string][]ReviewNode, p string) []ReviewNode {
		list := byPath[p]
		rn := rootNodeOf(list)
		out := make([]ReviewNode, 0, len(list))
		for _, n := range list {
			if rn == nil || n.Identity != rn.Identity {
				out = append(out, n)
			}
		}
		return out
	}

	known := make(map[string]struct{}, len(baseNodes)+len(workingNodes))
	for id := range baseNodes {
		known[id] = struct{}{}
	}
	for id := range workingNodes {
		known[id] = struct{}{}
	}

	for _, id := range sortedSetKeys(known) {
		if _, isRoot := rootIDs[id]; isRoot {
			continue
		}
		before, hasBefore := baseNodes[id]
		after, hasAfter := workingNodes[id]
		if !hasBefore {
			changed[id] = struct{}{}
			addReason(id, "node added in the working tree")
		} else if !hasAfter {
			changed[id] = struct{}{}
			addReason(id, "node removed in the working tree")
		} else if l4.WithoutDerivedTitles(before.Text) != l4.WithoutDerivedTitles(after.Text) {
			changed[id] = struct{}{}
			addReason(id, "node definition changed")
		}
	}

	rootPaths := make([]string, 0, len(rootOf))
	for p := range rootOf {
		rootPaths = append(rootPaths, p)
	}
	sort.Strings(rootPaths)
	for _, p := range rootPaths {
		id := rootOf[p]
		before, hasBefore := baseNodes[id]
		after, hasAfter := workingNodes[id]
		if !hasBefore && !hasAfter {
			continue
		}
		if !hasBefore {
			changed[id] = struct{}{}
			addReason(id, "document added in the working tree")
			continue
		}
		if !hasAfter {
			changed[id] = struct{}{}
			addReason(id, "document removed in the working tree")
			continue
		}
		if before.Text == after.Text {
			continue
		}
		proseBefore := residualProse(readSafeJoined(snapshot, p), elementNodes(baseByPath, p))
		proseAfter := residualProse(readSafeJoined(root, p), elementNodes(workingByPath, p))
		if !slices.Equal(proseBefore, proseAfter) {
			changed[id] = struct{}{}
			addReason(id, "document prose changed outside its element rows")
		}
	}

	type relKey struct {
		source string
		target string
		kind   string
	}
	baseRels := make(map[relKey]string)
	for e := range baseEdgeSet {
		k := relKey{e.Source, e.Target, e.Kind}
		if prev, ok := baseRels[k]; !ok || e.Evidence < prev {
			baseRels[k] = e.Evidence
		}
	}
	workingRels := make(map[relKey]string)
	for e := range workingEdgeSet {
		k := relKey{e.Source, e.Target, e.Kind}
		if prev, ok := workingRels[k]; !ok || e.Evidence < prev {
			workingRels[k] = e.Evidence
		}
	}

	compareRel := func(a, b relKey) int {
		if a.source != b.source {
			return strings.Compare(a.source, b.source)
		}
		if a.target != b.target {
			return strings.Compare(a.target, b.target)
		}
		return strings.Compare(a.kind, b.kind)
	}

	relationships := make([]ScopeRelationship, 0)
	processDelta := func(change string, left, right map[relKey]string) {
		var delta []relKey
		for k := range left {
			if _, ok := right[k]; !ok {
				delta = append(delta, k)
			}
		}
		slices.SortFunc(delta, compareRel)
		for _, k := range delta {
			evidence := left[k]
			relationships = append(relationships, ScopeRelationship{
				Source:   k.source,
				Target:   k.target,
				Kind:     k.kind,
				Evidence: evidence,
				Change:   change,
			})
			if _, prop := propagatingKinds[k.kind]; !prop {
				continue
			}
			changed[k.source] = struct{}{}
			addReason(k.source, fmt.Sprintf("relationship %s: %s -> %s (%s)", change, k.kind, k.target, evidence))
		}
	}
	processDelta("added", workingRels, baseRels)
	processDelta("removed", baseRels, workingRels)

	shortBase := baseRef
	if len(shortBase) > 12 {
		shortBase = shortBase[:12]
	}
	for _, anchor := range anchors {
		if _, ok := known[anchor]; !ok {
			return nil, &UnresolvableError{
				Msg: fmt.Sprintf("--anchor %s is not a node of the review graph (base %s or working tree)", anchor, shortBase),
			}
		}
		manual[anchor] = struct{}{}
		addReason(anchor, "manual --anchor")
		changed[anchor] = struct{}{}
	}
	for _, value := range paths {
		rel := normalizeManualPath(value)
		id, ok := rootOf[rel]
		if !ok {
			return nil, &UnresolvableError{
				Msg: fmt.Sprintf("--path %s has no document root in the review graph", value),
			}
		}
		manual[id] = struct{}{}
		addReason(id, "manual --path")
		changed[id] = struct{}{}
	}

	edgeKinds := make(map[string]struct{})
	for _, e := range unionEdges {
		edgeKinds[e.Kind] = struct{}{}
	}
	for _, kind := range sortedSetKeys(edgeKinds) {
		if _, prop := propagatingKinds[kind]; prop || kind == ContextKind {
			continue
		}
		unresolved[fmt.Sprintf("unclassified edge kind %s: impact of edges of this kind is unknown, so they were not propagated", pyRepr(kind))] = struct{}{}
	}

	seeds := copySet(changed)
	consumers := traverseScope(seeds, unionEdges, propagatingKinds, true)
	for _, id := range sortedMapKeys(consumers) {
		addReason(id, consumers[id])
	}
	impacted := keysToSet(consumers)

	seedsAndImpacted := unionSets(seeds, impacted)
	dependencies := traverseScope(seedsAndImpacted, unionEdges, propagatingKinds, false)
	for _, id := range sortedMapKeys(dependencies) {
		addReason(id, dependencies[id])
	}
	upstream := make(map[string]struct{})
	for id := range dependencies {
		if _, inSI := seedsAndImpacted[id]; !inSI {
			upstream[id] = struct{}{}
		}
	}

	neighbours := contextNeighbours(seedsAndImpacted, unionEdges)
	for _, id := range sortedMapKeys(neighbours) {
		addReason(id, neighbours[id])
	}
	contextSet := make(map[string]struct{})
	for id := range neighbours {
		if _, inSI := seedsAndImpacted[id]; inSI {
			continue
		}
		if _, inUp := upstream[id]; inUp {
			continue
		}
		contextSet[id] = struct{}{}
	}

	for _, id := range sortedSetKeys(seedsAndImpacted) {
		node, ok := workingNodes[id]
		if !ok {
			node, ok = baseNodes[id]
		}
		if !ok {
			continue
		}
		docID := rootOf[node.Path]
		if docID == "" {
			continue
		}
		if _, inS := seeds[docID]; inS {
			continue
		}
		if _, inI := impacted[docID]; inI {
			continue
		}
		if _, inU := upstream[docID]; inU {
			continue
		}
		if _, inC := contextSet[docID]; inC {
			continue
		}
		contextSet[docID] = struct{}{}
		addReason(docID, fmt.Sprintf("same-file document context for %s", id))
	}

	reviewed := unionSets(seeds, impacted, upstream, contextSet)
	for _, id := range sortedSetKeys(reviewed) {
		if _, ok := known[id]; !ok {
			unresolved[fmt.Sprintf("%s: reviewed node has no definition in either graph; the path through it is a broken link", id)] = struct{}{}
		}
	}
	intersectInPlace(impacted, known)
	intersectInPlace(upstream, known)
	intersectInPlace(contextSet, known)
	reviewed = unionSets(seeds, impacted, upstream, contextSet)

	for _, id := range sortedSetKeys(seeds) {
		inc := incidentEdges(unionEdges, map[string]struct{}{id: {}})
		if len(inc) == 0 {
			unresolved[fmt.Sprintf("%s: changed node has no graph edge; its consumers are unknown, so no impact could be derived", id)] = struct{}{}
		}
		for _, edge := range inc {
			other := edge.Target
			if edge.Source != id {
				other = edge.Source
			}
			if _, ok := known[other]; !ok {
				unresolved[fmt.Sprintf("%s: dangling %s edge to %s (%s) has no node definition", id, edge.Kind, other, edge.Evidence)] = struct{}{}
			}
		}
	}

	chDocs, err := changedDocs(root, baseRef, legacyRoot)
	if err != nil {
		return nil, err
	}
	for _, p := range chDocs {
		touched := false
		for _, n := range workingByPath[p] {
			if _, ok := changed[n.Identity]; ok {
				touched = true
				break
			}
		}
		if !touched {
			for _, n := range baseByPath[p] {
				if _, ok := changed[n.Identity]; ok {
					touched = true
					break
				}
			}
		}
		if !touched {
			unresolved[fmt.Sprintf("changed document %s produced no changed review-graph node; its impact is unknown", p)] = struct{}{}
		}
	}

	for _, entry := range base.Unresolved {
		graphUnresolved["base: "+sanitizeSnapshotPath(entry, snapshot)] = struct{}{}
	}
	for _, entry := range working.Unresolved {
		graphUnresolved["working: "+sanitizeSnapshotPath(entry, snapshot)] = struct{}{}
	}

	reviewedOrChanged := unionSets(reviewed, changed)
	blocked := make(map[string]struct{})
	for _, entry := range sortedSetKeys(graphUnresolved) {
		matched := false
		for id := range reviewedOrChanged {
			if strings.Contains(entry, id) {
				matched = true
				break
			}
		}
		if !matched {
			for _, p := range chDocs {
				if strings.Contains(entry, "document:"+p) {
					matched = true
					break
				}
			}
		}
		if matched {
			blocked[entry] = struct{}{}
		}
	}
	for entry := range blocked {
		delete(graphUnresolved, entry)
		unresolved["graph: "+entry] = struct{}{}
	}

	items := make(map[string]scopeItem, len(reviewed))
	for _, id := range sortedSetKeys(reviewed) {
		var node ReviewNode
		if n, ok := workingNodes[id]; ok {
			node = n
		} else {
			node = baseNodes[id]
		}
		var bNode, aNode *ReviewNode
		if n, ok := baseNodes[id]; ok {
			cp := n
			bNode = &cp
		}
		if n, ok := workingNodes[id]; ok {
			cp := n
			aNode = &cp
		}
		items[id] = scopeItem{
			identity: id,
			kind:     node.Kind,
			path:     node.Path,
			before:   makeRawSegment(bNode),
			after:    makeRawSegment(aNode),
			reasons:  reasons[id],
		}
	}

	roles := make(map[string][]string, len(reviewed))
	for _, grp := range []struct {
		label string
		set   map[string]struct{}
	}{
		{"seed", seeds},
		{"impacted", impacted},
		{"upstream", upstream},
		{"context", contextSet},
	} {
		for _, id := range sortedSetKeys(grp.set) {
			roles[id] = append(roles[id], grp.label)
		}
	}

	edgeTargets := unionSets(seeds, impacted, contextSet)
	incEdges := incidentEdges(unionEdges, edgeTargets)
	edgeRows := make([]ScopeEdgeRow, 0, len(incEdges))
	for _, e := range incEdges {
		_, inBase := baseEdgeSet[e]
		_, inWork := workingEdgeSet[e]
		g := "working"
		if inBase && inWork {
			g = "both"
		} else if inBase {
			g = "base"
		}
		edgeRows = append(edgeRows, ScopeEdgeRow{
			Source:   e.Source,
			Target:   e.Target,
			Kind:     e.Kind,
			Evidence: e.Evidence,
			Graph:    g,
		})
	}

	scopeStatus := StatusComplete
	if len(unresolved) > 0 {
		scopeStatus = StatusIncomplete
	}

	buildList := func(set map[string]struct{}, role string) []ScopeItemPayload {
		ids := sortedSetKeys(set)
		out := make([]ScopeItemPayload, 0, len(ids))
		for _, id := range ids {
			out = append(out, items[id].payload([]string{role}, true))
		}
		return out
	}

	itemMap := make(map[string]ScopeItemPayload, len(items))
	for _, id := range sortedSetKeys(reviewed) {
		itemMap[id] = items[id].payload(roles[id], false)
	}

	return &ScopeReport{
		Against:         against,
		BaseRef:         baseRef,
		SemanticStatus:  SemanticStatus,
		SemanticVerdict: SemanticVerdict,
		ScopeStatus:     scopeStatus,
		Snapshot:        SnapshotInfo{Members: len(members), Suffix: SnapshotSuffix},
		Counts: ScopeCounts{
			Seeds:         len(seeds),
			Impacted:      len(impacted),
			Upstream:      len(upstream),
			Context:       len(contextSet),
			Edges:         len(edgeRows),
			Relationships: len(relationships),
			Unresolved:    len(unresolved),
		},
		Seeds:           buildList(seeds, "seed"),
		Impacted:        buildList(impacted, "impacted"),
		Upstream:        buildList(upstream, "upstream"),
		Context:         buildList(contextSet, "context"),
		Items:           itemMap,
		Relationships:   relationships,
		Edges:           edgeRows,
		Unresolved:      sortedSetKeys(unresolved),
		GraphUnresolved: sortedSetKeys(graphUnresolved),
		Manual:          sortedSetKeys(manual),
	}, nil
}

func sortedSetKeys(s map[string]struct{}) []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedMapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func copySet(s map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{}, len(s))
	for k := range s {
		out[k] = struct{}{}
	}
	return out
}

func keysToSet(m map[string]string) map[string]struct{} {
	out := make(map[string]struct{}, len(m))
	for k := range m {
		out[k] = struct{}{}
	}
	return out
}

func unionSets(sets ...map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for _, s := range sets {
		for k := range s {
			out[k] = struct{}{}
		}
	}
	return out
}

func intersectInPlace(target, keep map[string]struct{}) {
	for k := range target {
		if _, ok := keep[k]; !ok {
			delete(target, k)
		}
	}
}
