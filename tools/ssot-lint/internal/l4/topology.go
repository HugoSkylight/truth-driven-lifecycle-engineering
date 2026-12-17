package l4

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

const InitialToken = "[*]"

const (
	stateIDPat = `[\p{L}\p{N}_.-]+`
	nodePat    = `\[\*\]|` + stateIDPat
)

var (
	edgeIDCoreRe    = regexp.MustCompile(`T-` + pyre.DigitClass + `{2,3}`)
	invIDCoreRe     = regexp.MustCompile(`INV-` + pyre.DigitClass + `{2,3}`)
	transitionRe    = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(` + nodePat + `)` + pyre.SpaceClass + `*-->` + pyre.SpaceClass + `*(` + nodePat + `)(?:` + pyre.SpaceClass + `*:` + pyre.SpaceClass + `*(.*?))?` + pyre.SpaceClass + `*\z`)
	compositeOpenRe = regexp.MustCompile(`\A` + pyre.SpaceClass + `*state` + pyre.SpaceClass + `+(?:"[^"]*"` + pyre.SpaceClass + `+as` + pyre.SpaceClass + `+)?(` + stateIDPat + `)` + pyre.SpaceClass + `*\{` + pyre.SpaceClass + `*\z`)
	stateDeclRe     = regexp.MustCompile(`\A` + pyre.SpaceClass + `*state` + pyre.SpaceClass + `+(?:"[^"]*"` + pyre.SpaceClass + `+as` + pyre.SpaceClass + `+)?(` + stateIDPat + `)` + pyre.SpaceClass + `*(?:<<([^>]+)>>)?` + pyre.SpaceClass + `*\z`)
	stateDescRe     = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(` + stateIDPat + `)` + pyre.SpaceClass + `*:` + pyre.SpaceClass + `*(.+?)` + pyre.SpaceClass + `*\z`)
	entityRe        = regexp.MustCompile(`#` + pyre.WordClass + `+;`)
	noteStartCoreRe = regexp.MustCompile(`(?i)\A` + pyre.SpaceClass + `*note` + pyre.SpaceClass + `+(?:left|right|top|bottom)` + pyre.SpaceClass + `+of`)
	noteSingleRe    = regexp.MustCompile(`(?i)\A` + pyre.SpaceClass + `*note` + pyre.SpaceClass + `+.*?:.*\z`)
	noteEndRe       = regexp.MustCompile(`(?i)\A` + pyre.SpaceClass + `*end` + pyre.SpaceClass + `+note` + pyre.SpaceClass + `*\z`)
	ignoredLineRe   = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(?:stateDiagram(?:-v2)?|direction` + pyre.SpaceClass + `+[^` + pyre.SpaceChars + `]+|(?:classDef|class|style)(?:` + pyre.SpaceClass + `+.*)?|%%.*|--)?` + pyre.SpaceClass + `*\z`)
	invBulletLineRe = regexp.MustCompile(`(?m)^` + pyre.SpaceClass + `*-` + pyre.SpaceClass + "*`?(INV-" + pyre.DigitClass + "{2,3})`?")

	pseudoStateKinds = map[string]struct{}{
		"choice": {},
		"fork":   {},
		"join":   {},
	}
)

type InitialEdge struct {
	Scope  string `json:"scope"`
	Target string `json:"target"`
}

type LineFinding struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

type Transition struct {
	EdgeID  string   `json:"edge_id"`
	Source  string   `json:"source"`
	Target  string   `json:"target"`
	Label   string   `json:"label"`
	Scope   string   `json:"scope"`
	EdgeIDs []string `json:"edge_ids"`
}

type StateChart struct {
	Index           int                 `json:"index"`
	States          map[string]struct{} `json:"states"`
	Initials        []InitialEdge       `json:"initials"`
	Terminals       map[string]struct{} `json:"terminals"`
	Transitions     []Transition        `json:"transitions"`
	Parents         map[string]string   `json:"parents"`
	ChoiceStates    map[string]struct{} `json:"choice_states"`
	BoundaryEdgeIDs []string            `json:"boundary_edge_ids"`
	UnparsedLines   []LineFinding       `json:"unparsed_lines"`
	SemicolonLabels []LineFinding       `json:"semicolon_labels"`
}

type ContractTopologyReport struct {
	Slug                 string   `json:"slug"`
	ChartCount           int      `json:"chart_count"`
	StateCount           int      `json:"state_count"`
	EdgeCount            int      `json:"edge_count"`
	Unreachable          []string `json:"unreachable"`
	DeadEnds             []string `json:"dead_ends"`
	MissingInitialCharts []int    `json:"missing_initial_charts"`
	DuplicateIDs         []string `json:"duplicate_ids"`
	UncoveredEdges       []string `json:"uncovered_edges"`
	UncoveredInvariants  []string `json:"uncovered_invariants"`
	UnparsedLines        []string `json:"unparsed_lines"`
	SemicolonLabels      []string `json:"semicolon_labels"`
}

func ancestors(state string, parents map[string]string) map[string]struct{} {
	result := make(map[string]struct{})
	cursor := parents[state]
	for cursor != "" {
		if _, seen := result[cursor]; seen {
			break
		}
		result[cursor] = struct{}{}
		cursor = parents[cursor]
	}
	return result
}

func childrenMap(states map[string]struct{}, parents map[string]string) map[string]map[string]struct{} {
	children := make(map[string]map[string]struct{})
	for state := range states {
		parent := parents[state]
		if parent != "" {
			if children[parent] == nil {
				children[parent] = make(map[string]struct{})
			}
			children[parent][state] = struct{}{}
		}
	}
	return children
}

func commonPrefix(left, right []string) []string {
	limit := min(len(left), len(right))
	idx := 0
	for idx < limit && left[idx] == right[idx] {
		idx++
	}
	out := make([]string, idx)
	copy(out, left[:idx])
	return out
}

type chartBuilder struct {
	states      map[string]struct{}
	initials    []InitialEdge
	terminals   map[string]struct{}
	transitions []Transition
	scopePath   map[string][]string
	explicit    map[string]struct{}
	choices     map[string]struct{}
	boundaryIDs []string
	unparsed    []LineFinding
	semicolons  []LineFinding
	stack       []string
	inNote      bool
}

func newChartBuilder() *chartBuilder {
	return &chartBuilder{
		states:    make(map[string]struct{}),
		terminals: make(map[string]struct{}),
		scopePath: make(map[string][]string),
		explicit:  make(map[string]struct{}),
		choices:   make(map[string]struct{}),
	}
}

func (b *chartBuilder) scope() string {
	if len(b.stack) == 0 {
		return ""
	}
	return b.stack[len(b.stack)-1]
}

func (b *chartBuilder) register(name string, explicit bool) {
	b.states[name] = struct{}{}
	current := slices.Clone(b.stack)
	if explicit {
		b.scopePath[name] = current
		b.explicit[name] = struct{}{}
		return
	}
	if _, isExp := b.explicit[name]; !isExp {
		prev, exists := b.scopePath[name]
		if !exists {
			b.scopePath[name] = current
		} else {
			b.scopePath[name] = commonPrefix(prev, current)
		}
	}
}

func (b *chartBuilder) feed(lineNo int, line string) {
	if b.skip(line) {
		return
	}
	if line == "}" {
		if len(b.stack) > 0 {
			b.stack = b.stack[:len(b.stack)-1]
		}
		return
	}
	if b.open(line) || b.declare(line) || b.transition(lineNo, line) || b.describe(line) {
		return
	}
	b.unparsed = append(b.unparsed, LineFinding{Line: lineNo, Text: line})
}

func (b *chartBuilder) skip(line string) bool {
	if b.inNote {
		b.inNote = !noteEndRe.MatchString(line)
		return true
	}
	if m := noteStartCoreRe.FindStringIndex(line); m != nil && pyre.HasWordBoundary(line, m[1]) && !noteSingleRe.MatchString(line) {
		b.inNote = true
		return true
	}
	return noteSingleRe.MatchString(line) || ignoredLineRe.MatchString(line)
}

func (b *chartBuilder) open(line string) bool {
	m := compositeOpenRe.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	name := m[1]
	b.register(name, true)
	b.stack = append(b.stack, name)
	return true
}

func (b *chartBuilder) declare(line string) bool {
	m := stateDeclRe.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	name := m[1]
	b.register(name, true)
	kind := strings.ToLower(pyTrimSpace(m[2]))
	if _, ok := pseudoStateKinds[kind]; ok {
		b.choices[name] = struct{}{}
	}
	return true
}

func (b *chartBuilder) describe(line string) bool {
	m := stateDescRe.FindStringSubmatch(line)
	if m == nil || strings.Contains(line, "-->") {
		return false
	}
	b.register(m[1], false)
	return true
}

func (b *chartBuilder) transition(lineNo int, line string) bool {
	m := transitionRe.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	src := m[1]
	dst := m[2]
	label := pyTrimSpace(m[3])
	if strings.Contains(entityRe.ReplaceAllString(label, ""), ";") {
		b.semicolons = append(b.semicolons, LineFinding{Line: lineNo, Text: label})
	}
	ids := dedupeStrings(pyre.FindAllStrings(edgeIDCoreRe, label, true, true))
	if src == InitialToken && dst != InitialToken {
		b.register(dst, false)
		b.initials = append(b.initials, InitialEdge{Scope: b.scope(), Target: dst})
		b.boundaryIDs = append(b.boundaryIDs, ids...)
	} else if dst == InitialToken && src != InitialToken {
		b.register(src, false)
		b.terminals[src] = struct{}{}
		b.boundaryIDs = append(b.boundaryIDs, ids...)
	} else if src != InitialToken {
		b.register(src, false)
		b.register(dst, false)
		edgeID := ""
		if len(ids) > 0 {
			edgeID = ids[0]
		}
		if ids == nil {
			ids = []string{}
		}
		b.transitions = append(b.transitions, Transition{
			EdgeID:  edgeID,
			Source:  src,
			Target:  dst,
			Label:   label,
			Scope:   b.scope(),
			EdgeIDs: ids,
		})
	}
	return true
}

func (b *chartBuilder) build(index int) StateChart {
	parents := make(map[string]string)
	for state, p := range b.scopePath {
		if len(p) > 0 {
			parents[state] = p[len(p)-1]
		}
	}
	return StateChart{
		Index:           index,
		States:          b.states,
		Initials:        b.initials,
		Terminals:       b.terminals,
		Transitions:     b.transitions,
		Parents:         parents,
		ChoiceStates:    b.choices,
		BoundaryEdgeIDs: b.boundaryIDs,
		UnparsedLines:   b.unparsed,
		SemicolonLabels: b.semicolons,
	}
}

func ParseStateDiagram(text string, index int) StateChart {
	if index <= 0 {
		index = 1
	}
	builder := newChartBuilder()
	lines := strings.Split(normalizeNewlinesStr(text), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" && strings.HasSuffix(normalizeNewlinesStr(text), "\n") {
		lines = lines[:len(lines)-1]
	}
	for i, raw := range lines {
		builder.feed(i+1, pyTrimSpace(raw))
	}
	return builder.build(index)
}

func ChartStateDiagrams(c Contract) []StateChart {
	var charts []StateChart
	idx := 0
	for _, block := range c.Diagrams {
		if strings.HasPrefix(pyTrimLeftSpace(block), "stateDiagram") {
			idx++
			charts = append(charts, ParseStateDiagram(block, idx))
		}
	}
	return charts
}

func scopedInitialsMap(chart StateChart) map[string]map[string]struct{} {
	scoped := make(map[string]map[string]struct{})
	for _, init := range chart.Initials {
		if scoped[init.Scope] == nil {
			scoped[init.Scope] = make(map[string]struct{})
		}
		scoped[init.Scope][init.Target] = struct{}{}
	}
	return scoped
}

func effectiveRootSeeds(chart StateChart) map[string]struct{} {
	scoped := scopedInitialsMap(chart)
	if len(scoped[""]) > 0 {
		out := make(map[string]struct{}, len(scoped[""]))
		for s := range scoped[""] {
			out[s] = struct{}{}
		}
		return out
	}
	topStates := make(map[string]struct{})
	for state := range chart.States {
		if chart.Parents[state] == "" {
			topStates[state] = struct{}{}
		}
	}
	if len(topStates) > 0 {
		allHave := true
		for state := range topStates {
			if _, ok := scoped[state]; !ok {
				allHave = false
				break
			}
		}
		if allHave {
			seeds := make(map[string]struct{})
			for state := range topStates {
				seeds[state] = struct{}{}
				for child := range scoped[state] {
					seeds[child] = struct{}{}
				}
			}
			return seeds
		}
	}
	return make(map[string]struct{})
}

func ReachableStates(chart StateChart) map[string]struct{} {
	children := childrenMap(chart.States, chart.Parents)
	scopedInitials := scopedInitialsMap(chart)
	adjacency := make(map[string]map[string]struct{}, len(chart.States))
	for state := range chart.States {
		adjacency[state] = make(map[string]struct{})
	}
	for _, edge := range chart.Transitions {
		if adjacency[edge.Source] == nil {
			adjacency[edge.Source] = make(map[string]struct{})
		}
		adjacency[edge.Source][edge.Target] = struct{}{}
	}
	directVisited := make(map[string]struct{})
	queue := sortedSetKeys(effectiveRootSeeds(chart))
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if _, seen := directVisited[current]; seen {
			continue
		}
		directVisited[current] = struct{}{}
		targets := make(map[string]struct{})
		for t := range adjacency[current] {
			targets[t] = struct{}{}
		}
		for anc := range ancestors(current, chart.Parents) {
			for t := range adjacency[anc] {
				targets[t] = struct{}{}
			}
		}
		if len(scopedInitials[current]) > 0 {
			for t := range scopedInitials[current] {
				targets[t] = struct{}{}
			}
		} else {
			for t := range children[current] {
				targets[t] = struct{}{}
			}
		}
		for _, t := range sortedSetKeys(setDifference(targets, directVisited)) {
			queue = append(queue, t)
		}
	}
	effectiveReachable := make(map[string]struct{}, len(directVisited))
	for state := range directVisited {
		effectiveReachable[state] = struct{}{}
		for anc := range ancestors(state, chart.Parents) {
			effectiveReachable[anc] = struct{}{}
		}
	}
	return effectiveReachable
}

func DeadEndStates(chart StateChart) []string {
	children := childrenMap(chart.States, chart.Parents)
	outgoing := make(map[string]map[string]struct{}, len(chart.States))
	for state := range chart.States {
		outgoing[state] = make(map[string]struct{})
	}
	for _, edge := range chart.Transitions {
		if outgoing[edge.Source] == nil {
			outgoing[edge.Source] = make(map[string]struct{})
		}
		outgoing[edge.Source][edge.Target] = struct{}{}
	}
	var dead []string
	for _, state := range sortedSetKeys(chart.States) {
		if _, hasChildren := children[state]; hasChildren {
			continue
		}
		lineage := ancestors(state, chart.Parents)
		lineage[state] = struct{}{}
		if len(setIntersection(lineage, chart.Terminals)) > 0 {
			continue
		}
		hasExit := false
		for member := range lineage {
			for target := range outgoing[member] {
				if _, inLineage := lineage[target]; !inLineage {
					hasExit = true
					break
				}
			}
			if hasExit {
				break
			}
		}
		if !hasExit {
			dead = append(dead, state)
		}
	}
	return dead
}

func syntaxFindings(chart StateChart) ([]string, []string) {
	unparsed := make([]string, 0, len(chart.UnparsedLines))
	for _, f := range chart.UnparsedLines {
		unparsed = append(unparsed, fmt.Sprintf("stateDiagram #%d:%d unrecognized syntax `%s`", chart.Index, f.Line, f.Text))
	}
	semicolons := make([]string, 0, len(chart.SemicolonLabels))
	for _, f := range chart.SemicolonLabels {
		semicolons = append(semicolons, fmt.Sprintf("stateDiagram #%d:%d transition label `%s` contains `;`, which Mermaid treats as a statement separator and truncates the label", chart.Index, f.Line, f.Text))
	}
	return unparsed, semicolons
}

func declaredInvariants(body string) []string {
	inventory := InventoryText(body)
	doc := mdmodel.Parse("", []byte(inventory))
	sec, ok := findH2Section(doc, "契约边界")
	if !ok {
		return nil
	}
	boundary := string(doc.SectionBody(sec))
	subBody := invariantSubsectionBody(boundary)
	if subBody == "" {
		return nil
	}
	var out []string
	for _, m := range invBulletLineRe.FindAllStringSubmatch(subBody, -1) {
		out = append(out, m[1])
	}
	return out
}

func invariantSubsectionBody(boundary string) string {
	lines := strings.Split(normalizeNewlinesStr(boundary), "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "### 不变量与禁止漂移") {
			if strings.Trim(line[len("### 不变量与禁止漂移"):], " \t") == "" {
				start = i + 1
				break
			}
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "# ") || strings.HasPrefix(lines[i], "## ") || strings.HasPrefix(lines[i], "### ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func ledgerCitedIDs(c Contract, re *regexp.Regexp) map[string]struct{} {
	cited := make(map[string]struct{})
	for _, row := range c.Tests {
		text := row.Anchors + " " + row.Assertion + " " + row.Hold
		for _, tok := range pyre.FindAllStrings(re, text, true, true) {
			cited[tok] = struct{}{}
		}
	}
	return cited
}

func AnalyzeContract(c Contract) ContractTopologyReport {
	body := c.Body
	if body == "" && c.Path != "" {
		if raw, err := os.ReadFile(c.Path); err == nil {
			body = string(raw)
		}
	}
	charts := ChartStateDiagrams(c)
	var (
		unreachable    []string
		deadEnds       []string
		missingInitial []int
		edgeIDs        []string
		unparsed       []string
		semicolons     []string
		stateCount     int
		edgeCount      int
	)
	for _, chart := range charts {
		stateCount += len(chart.States)
		edgeCount += len(chart.Transitions)
		if len(chart.States) > 0 && len(effectiveRootSeeds(chart)) == 0 {
			missingInitial = append(missingInitial, chart.Index)
		} else {
			unreachable = append(unreachable, sortedSetKeys(setDifference(chart.States, ReachableStates(chart)))...)
		}
		deadEnds = append(deadEnds, DeadEndStates(chart)...)
		edgeIDs = append(edgeIDs, chart.BoundaryEdgeIDs...)
		for _, edge := range chart.Transitions {
			edgeIDs = append(edgeIDs, edge.EdgeIDs...)
		}
		u, s := syntaxFindings(chart)
		unparsed = append(unparsed, u...)
		semicolons = append(semicolons, s...)
	}
	invIDs := declaredInvariants(body)
	edgeCounts := make(map[string]int, len(edgeIDs))
	for _, id := range edgeIDs {
		edgeCounts[id]++
	}
	invCounts := make(map[string]int, len(invIDs))
	for _, id := range invIDs {
		invCounts[id]++
	}
	dupSet := make(map[string]struct{})
	for id, cnt := range edgeCounts {
		if cnt > 1 {
			dupSet[id] = struct{}{}
		}
	}
	for id, cnt := range invCounts {
		if cnt > 1 {
			dupSet[id] = struct{}{}
		}
	}
	duplicates := sortedSetKeys(dupSet)

	edgeSet := make(map[string]struct{}, len(edgeIDs))
	for _, id := range edgeIDs {
		edgeSet[id] = struct{}{}
	}
	invSet := make(map[string]struct{}, len(invIDs))
	for _, id := range invIDs {
		invSet[id] = struct{}{}
	}
	uncoveredEdges := sortedSetKeys(setDifference(edgeSet, ledgerCitedIDs(c, edgeIDCoreRe)))
	uncoveredInvs := sortedSetKeys(setDifference(invSet, ledgerCitedIDs(c, invIDCoreRe)))

	sort.Strings(duplicates)
	return ContractTopologyReport{
		Slug:                 c.Slug,
		ChartCount:           len(charts),
		StateCount:           stateCount,
		EdgeCount:            edgeCount,
		Unreachable:          nonNilSlice(dedupeStrings(unreachable)),
		DeadEnds:             nonNilSlice(dedupeStrings(deadEnds)),
		MissingInitialCharts: nonNilIntSlice(missingInitial),
		DuplicateIDs:         nonNilSlice(duplicates),
		UncoveredEdges:       nonNilSlice(uncoveredEdges),
		UncoveredInvariants:  nonNilSlice(uncoveredInvs),
		UnparsedLines:        nonNilSlice(unparsed),
		SemicolonLabels:      nonNilSlice(semicolons),
	}
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilIntSlice(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}
