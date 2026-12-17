package graph

import (
	"bytes"
	"crypto/sha1"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

//go:embed explorer.html
var explorerTemplate string

var ErrMissingMermaid = errors.New("Mermaid bundle missing; run pnpm install")

var (
	graphLayers = map[string]string{
		"mission":      "mission",
		"outcome":      "oc",
		"journey":      "uj",
		"journey-node": "step",
		"story":        "us",
		"module":       "mod",
		"contract":     "con",
		"seam":         "seam",
		"document":     "ctx",
		"e2e":          "test",
		"ft":           "test",
		"pbt":          "test",
		"ac":           "ac",
		"ex":           "ex",
	}
	vLayers = map[string]string{
		"mission":      "mission",
		"outcome":      "oc",
		"journey":      "uj",
		"journey-node": "step",
		"story":        "us",
		"module":       "mod",
	}
	testKinds   = []string{"ft", "e2e", "pbt"}
	h2SplitRe   = regexp.MustCompile(`(?m)^## (.+)$`)
	acIDExactRe = regexp.MustCompile(`\AAC-` + pyre.DigitClass + `{2}\z`)
	exIDExactRe = regexp.MustCompile(`\AEX-` + pyre.DigitClass + `{2}\z`)
)

type ComponentNode struct {
	Key       string    `json:"key"`
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Backing   *[]string `json:"backing,omitempty"`
	Providers *[]string `json:"providers,omitempty"`
}

type ComponentEdge struct {
	Up    string `json:"up"`
	Down  string `json:"down"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	W     int    `json:"w"`
}

type ComponentGraph struct {
	Nodes  []ComponentNode `json:"nodes"`
	Edges  []ComponentEdge `json:"edges"`
	Errors []string        `json:"errors"`
}

type ACRow struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Text string `json:"text"`
}

type EXRow struct {
	ID   string `json:"id"`
	AC   string `json:"ac"`
	Text string `json:"text"`
}

type SeamRow struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
	Peer string `json:"peer"`
}

type TestCounts struct {
	FT  int `json:"ft"`
	E2E int `json:"e2e"`
	PBT int `json:"pbt"`
}

type VNode struct {
	Key     string      `json:"key"`
	Layer   string      `json:"layer"`
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	File    string      `json:"file"`
	AC      *[]ACRow    `json:"ac,omitempty"`
	EX      *[]EXRow    `json:"ex,omitempty"`
	Cons    []string    `json:"cons,omitempty"`
	Seams   *[]SeamRow  `json:"seams,omitempty"`
	Tests   *TestCounts `json:"tests,omitempty"`
	Modules *[]string   `json:"modules,omitempty"`
}

type VEdge struct {
	Up    string `json:"up"`
	Down  string `json:"down"`
	Label string `json:"label"`
	W     int    `json:"w"`
}

type TraceGraph struct {
	Nodes []*VNode `json:"nodes"`
	Edges []VEdge  `json:"edges"`
}

type DocSection struct {
	H string `json:"h"`
	T string `json:"t"`
}

type RawScale struct {
	Nodes int `json:"nodes"`
	Edges int `json:"edges"`
}

type GapReport struct {
	Unresolved    []string `json:"unresolved"`
	OrphanAC      []string `json:"orphanAC"`
	ACDeclNoCheck []string `json:"acDeclNoCheck"`
	USNoCon       []string `json:"usNoCon"`
	CoveredAC     int      `json:"coveredAC"`
	AC            int      `json:"ac"`
}

type GraphData struct {
	V    TraceGraph                 `json:"V"`
	C    ComponentGraph             `json:"C"`
	DOC  map[string]string          `json:"DOC"`
	FILE map[string][]DocSection    `json:"FILE"`
	T2   map[string]int             `json:"T2"`
	RAW  RawScale                   `json:"RAW"`
	Gaps GapReport                  `json:"gaps"`
	Note *map[string]map[string]any `json:"NOTE,omitempty"`
}

type StaleReport struct {
	Stale  []string          `json:"stale"`
	Hashes map[string]string `json:"hashes"`
}

func BuildComponents(root string) ComponentGraph {
	registry, errs := ReadRegistry(root)
	nodes := make([]ComponentNode, 0)
	index := make(map[string]ComponentNode)
	edges := make([]ComponentEdge, 0)

	addNode := func(key, kind, label string, backing, providers *[]string) ComponentNode {
		if existing, ok := index[key]; ok {
			return existing
		}
		node := ComponentNode{
			Key:       key,
			Kind:      kind,
			ID:        label,
			Label:     label,
			Backing:   backing,
			Providers: providers,
		}
		index[key] = node
		nodes = append(nodes, node)
		return node
	}

	carriers := make([]string, 0, len(registry))
	for c := range registry {
		carriers = append(carriers, c)
	}
	sort.Strings(carriers)

	for _, carrier := range carriers {
		reg := registry[carrier]
		backingCopy := make([]string, len(reg.BackingComponents))
		copy(backingCopy, reg.BackingComponents)
		providersCopy := make([]string, len(reg.ExternalProviders))
		copy(providersCopy, reg.ExternalProviders)
		mod := addNode("module:"+carrier, "module", carrier, &backingCopy, &providersCopy)
		for _, ns := range reg.BackingComponents {
			backing := addNode("backing:"+ns, "backing", ns, nil, nil)
			edges = append(edges, ComponentEdge{Up: mod.Key, Down: backing.Key, Kind: "backing", Label: ns, W: 1})
		}
		for _, prov := range reg.ExternalProviders {
			ext := addNode("provider:"+prov, "provider", prov, nil, nil)
			edges = append(edges, ComponentEdge{Up: mod.Key, Down: ext.Key, Kind: "provider", Label: prov, W: 1})
		}
	}

	errStrings := make([]string, len(errs))
	for i, e := range errs {
		errStrings[i] = e.String()
	}
	return ComponentGraph{
		Nodes:  nodes,
		Edges:  edges,
		Errors: errStrings,
	}
}

func splitDocSections(body string) []DocSection {
	body = normalizeNewlines(body)
	matches := h2SplitRe.FindAllStringSubmatchIndex(body, -1)
	if len(matches) == 0 {
		return []DocSection{{H: "", T: body}}
	}
	out := make([]DocSection, 0, len(matches)+1)
	out = append(out, DocSection{H: "", T: body[:matches[0][0]]})
	for i, m := range matches {
		heading := body[m[2]:m[3]]
		bodyStart := m[1]
		bodyEnd := len(body)
		if i+1 < len(matches) {
			bodyEnd = matches[i+1][0]
		}
		out = append(out, DocSection{H: heading, T: body[bodyStart:bodyEnd]})
	}
	return out
}

func cleanCell(value string) string {
	return pyTrimSpace(strings.Trim(pyTrimSpace(value), "`"))
}

func pathStem(p string) string {
	base := path.Base(p)
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func vkey(node ReviewNode) string {
	if layer, ok := vLayers[node.Kind]; ok {
		return layer + ":" + node.Identity
	}
	switch node.Kind {
	case "contract":
		return "con:" + strings.TrimPrefix(node.Identity, "contract:")
	case "ac", "ex":
		prefix, _, _ := strings.Cut(node.Identity, "/")
		return "us:" + prefix
	case "ft", "e2e", "pbt":
		prefix, _, _ := strings.Cut(node.Identity, "/")
		return "con:" + prefix
	case "seam":
		prefix, _, _ := strings.Cut(node.Identity, "#")
		return "mod:" + prefix
	case "document":
		if strings.HasPrefix(node.Path, "docs/domain/") {
			return "ctx:" + pathStem(node.Path)
		}
	}
	return ""
}

func displayName(node ReviewNode) string {
	if node.Kind == "contract" {
		return strings.TrimPrefix(node.Identity, "contract:")
	}
	if node.Kind == "document" {
		return pathStem(node.Path)
	}
	return node.Identity
}

func storyRows(text string) ([]ACRow, []EXRow) {
	doc := mdmodel.Parse("", []byte(text))
	acs := make([]ACRow, 0)
	exs := make([]EXRow, 0)
	for _, tbl := range doc.Tables {
		for _, row := range tbl.Rows {
			if len(row.Cells) == 0 {
				continue
			}
			identity := cleanCell(row.Cells[0])
			if acIDExactRe.MatchString(identity) {
				typ := ""
				if len(row.Cells) > 1 {
					typ = row.Cells[1]
				}
				acs = append(acs, ACRow{ID: identity, Type: typ, Text: row.Cells[len(row.Cells)-1]})
			} else if exIDExactRe.MatchString(identity) {
				ac := ""
				if len(row.Cells) > 1 {
					ac = cleanCell(row.Cells[1])
				}
				tail := ""
				if len(row.Cells) > 2 {
					tail = strings.Join(row.Cells[2:], " · ")
				}
				exs = append(exs, EXRow{ID: identity, AC: ac, Text: tail})
			}
		}
	}
	return acs, exs
}

func moduleSeams(text string) []SeamRow {
	doc := mdmodel.Parse("", []byte(text))
	seams := make([]SeamRow, 0)
	sec, ok := findH2Section(doc, "Seams")
	if !ok {
		return seams
	}
	for _, tbl := range doc.TablesInSection(sec) {
		dirIdx := tableColIndex(tbl, "Direction")
		peerIdx := tableColIndex(tbl, "Peer carrier")
		nameIdx := tableColIndex(tbl, "Seam")
		if dirIdx < 0 || peerIdx < 0 || nameIdx < 0 {
			continue
		}
		for _, row := range tbl.Rows {
			seams = append(seams, SeamRow{
				Name: cleanCell(row.Cells[nameIdx]),
				Dir:  cleanCell(row.Cells[dirIdx]),
				Peer: cleanCell(row.Cells[peerIdx]),
			})
		}
	}
	return seams
}

func idsLabel(ids map[string]struct{}) string {
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	if len(ordered) > 3 {
		return strings.Join(ordered[:3], ",") + fmt.Sprintf("+%d", len(ordered)-3)
	}
	return strings.Join(ordered, ",")
}

type edgeAgg struct {
	w     int
	seams map[string]struct{}
	acs   map[string]struct{}
	docs  map[string]struct{}
}

func makeEdgeLabel(up, down string, item *edgeAgg, tests map[string]map[string]int) string {
	var parts []string
	if len(item.seams) > 0 && strings.HasPrefix(up, "mod:") && strings.HasPrefix(down, "mod:") {
		parts = append(parts, idsLabel(item.seams))
	} else if len(item.seams) > 0 {
		parts = append(parts, fmt.Sprintf("seam×%d", len(item.seams)))
	}
	if len(item.acs) > 0 {
		parts = append(parts, idsLabel(item.acs))
	}
	if len(item.docs) > 0 && strings.HasPrefix(down, "us:") {
		parts = append(parts, idsLabel(item.docs))
	}
	counts := tests[down]
	if strings.HasPrefix(up, "us:") && strings.HasPrefix(down, "con:") && len(counts) > 0 {
		var testParts []string
		for _, kind := range testKinds {
			if n := counts[kind]; n > 0 {
				testParts = append(testParts, fmt.Sprintf("%s×%d", strings.ToUpper(kind), n))
			}
		}
		if len(testParts) > 0 {
			parts = append(parts, strings.Join(testParts, " "))
		}
	}
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, " · ")
}

func buildV(graph ReviewGraph, root string, contracts map[string]l4.Contract) (TraceGraph, map[string]string, map[string][]DocSection, error) {
	bodies := make(map[string]string)
	tests := make(map[string]map[string]int)
	for _, id := range graph.NodeOrder {
		node := graph.Nodes[id]
		if node.Kind == "ft" || node.Kind == "e2e" || node.Kind == "pbt" {
			slug, _, _ := strings.Cut(node.Identity, "/")
			key := "con:" + slug
			if tests[key] == nil {
				tests[key] = make(map[string]int)
			}
			tests[key][node.Kind]++
		}
	}

	nodes := make([]*VNode, 0)
	index := make(map[string]*VNode)

	readBody := func(rel string) (string, error) {
		if text, ok := bodies[rel]; ok {
			return text, nil
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		text := normalizeNewlines(string(raw))
		bodies[rel] = text
		return text, nil
	}

	for _, id := range graph.NodeOrder {
		node := graph.Nodes[id]
		key := vkey(node)
		if key == "" {
			continue
		}
		if _, exists := index[key]; exists {
			continue
		}
		layer, _, _ := strings.Cut(key, ":")
		disp := displayName(node)
		rec := &VNode{
			Key:   key,
			Layer: layer,
			ID:    disp,
			Label: disp,
			File:  node.Path,
		}
		switch node.Kind {
		case "story":
			body, err := readBody(node.Path)
			if err != nil {
				return TraceGraph{}, nil, nil, err
			}
			ac, ex := storyRows(body)
			rec.AC = &ac
			rec.EX = &ex
		case "module":
			body, err := readBody(node.Path)
			if err != nil {
				return TraceGraph{}, nil, nil, err
			}
			seams := moduleSeams(body)
			rec.Seams = &seams
		case "contract":
			tc := &TestCounts{
				FT:  tests[key]["ft"],
				E2E: tests[key]["e2e"],
				PBT: tests[key]["pbt"],
			}
			rec.Tests = tc
			mods := make([]string, 0)
			if c, ok := contracts[rec.ID]; ok {
				mods = append(mods, c.Modules...)
			}
			rec.Modules = &mods
		}
		index[key] = rec
		nodes = append(nodes, rec)
	}

	type edgeSig struct {
		source string
		target string
		kind   string
	}
	type pairKey struct {
		up   string
		down string
	}
	seen := make(map[edgeSig]struct{}, len(graph.Edges))
	aggregated := make(map[pairKey]*edgeAgg)

	for _, edge := range graph.Edges {
		sig := edgeSig{edge.Source, edge.Target, edge.Kind}
		if _, dup := seen[sig]; dup {
			continue
		}
		seen[sig] = struct{}{}
		src, okSrc := graph.Nodes[edge.Source]
		tgt, okTgt := graph.Nodes[edge.Target]
		if !okSrc || !okTgt {
			continue
		}
		up, down := vkey(tgt), vkey(src)
		if up == "" || down == "" || up == down {
			continue
		}
		if _, okUp := index[up]; !okUp {
			continue
		}
		if _, okDown := index[down]; !okDown {
			continue
		}
		pk := pairKey{up, down}
		item := aggregated[pk]
		if item == nil {
			item = &edgeAgg{
				seams: make(map[string]struct{}),
				acs:   make(map[string]struct{}),
				docs:  make(map[string]struct{}),
			}
			aggregated[pk] = item
		}
		item.w++
		for _, end := range []ReviewNode{src, tgt} {
			switch end.Kind {
			case "seam":
				if hash := strings.LastIndexByte(end.Identity, '#'); hash >= 0 {
					item.seams[end.Identity[hash+1:]] = struct{}{}
				} else {
					item.seams[end.Identity] = struct{}{}
				}
			case "ac", "ex":
				if slash := strings.LastIndexByte(end.Identity, '/'); slash >= 0 {
					item.acs[end.Identity[slash+1:]] = struct{}{}
				} else {
					item.acs[end.Identity] = struct{}{}
				}
			case "document":
				item.docs[pathStem(end.Path)] = struct{}{}
			}
		}
	}

	keys := make([]pairKey, 0, len(aggregated))
	for pk := range aggregated {
		keys = append(keys, pk)
	}
	slices.SortFunc(keys, func(a, b pairKey) int {
		if a.up != b.up {
			return strings.Compare(a.up, b.up)
		}
		return strings.Compare(a.down, b.down)
	})

	edges := make([]VEdge, 0, len(keys))
	for _, pk := range keys {
		edges = append(edges, VEdge{
			Up:    pk.up,
			Down:  pk.down,
			Label: makeEdgeLabel(pk.up, pk.down, aggregated[pk], tests),
			W:     aggregated[pk].w,
		})
	}
	for _, edge := range edges {
		if strings.HasPrefix(edge.Up, "us:") && strings.HasPrefix(edge.Down, "con:") {
			rec := index[edge.Up]
			rec.Cons = append(rec.Cons, strings.TrimPrefix(edge.Down, "con:"))
		}
	}

	docs := make(map[string]string)
	files := make(map[string][]DocSection)
	for _, rec := range nodes {
		if rec.File == "" {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rec.File))
		if !isRegularFile(full) {
			continue
		}
		docs[rec.Key] = rec.File
		if _, loaded := files[rec.File]; !loaded {
			body, err := readBody(rec.File)
			if err != nil {
				return TraceGraph{}, nil, nil, err
			}
			files[rec.File] = splitDocSections(body)
		}
	}

	return TraceGraph{Nodes: nodes, Edges: edges}, docs, files, nil
}

func globContractFiles(root string) ([]string, error) {
	base := filepath.Join(root, filepath.FromSlash(l4.ContractRoot))
	if _, err := os.Stat(base); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), "-contract.md") {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, comparePosixPaths)
	return out, nil
}

func acceptanceGaps(root string, contracts map[string]l4.Contract) (GapReport, error) {
	inv, err := l4.StoryIndex(root)
	if err != nil {
		return GapReport{}, err
	}
	acs := inv.Acceptances
	declared := make(map[string]struct{})
	proved := make(map[string]struct{})
	for _, c := range contracts {
		for ac := range c.AcceptedACs {
			declared[ac] = struct{}{}
		}
		for ac := range l4.ProvedAcceptances(c) {
			proved[ac] = struct{}{}
		}
	}

	orphanAC := make([]string, 0)
	acDeclNoCheck := make([]string, 0)
	acStories := make(map[string]struct{})
	covered := 0
	for ac := range acs {
		story, _, _ := strings.Cut(ac, "/")
		acStories[story] = struct{}{}
		_, isDeclared := declared[ac]
		_, isProved := proved[ac]
		if isProved {
			covered++
		}
		if !isProved && !isDeclared {
			orphanAC = append(orphanAC, ac)
		}
		if isDeclared && !isProved {
			acDeclNoCheck = append(acDeclNoCheck, ac)
		}
	}
	declaredStories := make(map[string]struct{})
	for ac := range declared {
		story, _, _ := strings.Cut(ac, "/")
		declaredStories[story] = struct{}{}
	}
	usNoCon := make([]string, 0)
	for story := range acStories {
		if _, ok := declaredStories[story]; !ok {
			usNoCon = append(usNoCon, story)
		}
	}

	sort.Strings(orphanAC)
	sort.Strings(acDeclNoCheck)
	sort.Strings(usNoCon)

	return GapReport{
		OrphanAC:      orphanAC,
		ACDeclNoCheck: acDeclNoCheck,
		USNoCon:       usNoCon,
		CoveredAC:     covered,
		AC:            len(acs),
	}, nil
}

func Extract(root string) (*GraphData, error) {
	resolvedRoot := resolvePath(root)
	rg, err := BuildReviewGraph(resolvedRoot)
	if err != nil {
		return nil, err
	}
	contractFiles, err := globContractFiles(resolvedRoot)
	if err != nil {
		return nil, err
	}
	contracts := make(map[string]l4.Contract, len(contractFiles))
	for _, p := range contractFiles {
		c, err := l4.ParseContract(p)
		if err != nil {
			return nil, err
		}
		contracts[c.Slug] = c
	}

	trace, docs, files, err := buildV(rg, resolvedRoot, contracts)
	if err != nil {
		return nil, err
	}

	t2 := make(map[string]int)
	for _, id := range rg.NodeOrder {
		node := rg.Nodes[id]
		layer, ok := graphLayers[node.Kind]
		if !ok {
			layer = node.Kind
		}
		t2[layer]++
	}

	gaps, err := acceptanceGaps(resolvedRoot, contracts)
	if err != nil {
		return nil, err
	}
	gaps.Unresolved = rg.Unresolved
	if gaps.Unresolved == nil {
		gaps.Unresolved = make([]string, 0)
	}

	return &GraphData{
		V:    trace,
		C:    BuildComponents(resolvedRoot),
		DOC:  docs,
		FILE: files,
		T2:   t2,
		RAW:  RawScale{Nodes: len(rg.Nodes), Edges: len(rg.Edges)},
		Gaps: gaps,
	}, nil
}

func Summary(data *GraphData) string {
	keys := make([]string, 0, len(data.T2))
	for k := range data.T2 {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d", k, data.T2[k])
	}
	summary := fmt.Sprintf("nodes=%d edges=%d\n%s", data.RAW.Nodes, data.RAW.Edges, strings.Join(parts, " "))
	if len(data.C.Errors) > 0 {
		summary += fmt.Sprintf("\nregistry_errors=%d", len(data.C.Errors))
	}
	return summary
}

func readAnnotationObject(p string) (map[string]any, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("cannot read annotation file %s: %w", p, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if parsed == nil {
		return nil, errors.New("annotations must be a JSON object")
	}
	return parsed, nil
}

func LoadAnnotations(p string, data *GraphData) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any)
	parsed, err := readAnnotationObject(p)
	if err != nil {
		return nil, err
	}
	validKeys := make(map[string]struct{}, len(data.V.Nodes))
	for _, node := range data.V.Nodes {
		validKeys[node.Key] = struct{}{}
	}
	for k, v := range parsed {
		if _, ok := validKeys[k]; !ok {
			continue
		}
		if obj, ok := v.(map[string]any); ok {
			out[k] = obj
		}
	}
	return out, nil
}

func pyJSONString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := range len(s) {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func pySectionsJSON(secs []DocSection) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, s := range secs {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`{"h": `)
		b.WriteString(pyJSONString(s.H))
		b.WriteString(`, "t": `)
		b.WriteString(pyJSONString(s.T))
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return b.String()
}

func DocHashes(data *GraphData) map[string]string {
	hashes := make(map[string]string, len(data.DOC))
	for _, node := range data.V.Nodes {
		docPath, ok := data.DOC[node.Key]
		if !ok {
			continue
		}
		sum := sha1.Sum([]byte(pySectionsJSON(data.FILE[docPath])))
		hashes[node.Key] = hex.EncodeToString(sum[:])
	}
	return hashes
}

func AnnotationStale(p string, data *GraphData) (*StaleReport, error) {
	hashes := DocHashes(data)
	old, err := readAnnotationObject(p)
	if err != nil {
		return nil, err
	}
	oldHashes, _ := old["_hash"].(map[string]any)

	stale := make([]string, 0)
	for _, node := range data.V.Nodes {
		val, ok := hashes[node.Key]
		if !ok {
			continue
		}
		prevHash, _ := oldHashes[node.Key].(string)
		_, hasNote := old[node.Key]
		if prevHash != val || !hasNote {
			stale = append(stale, node.Key)
		}
	}
	return &StaleReport{Stale: stale, Hashes: hashes}, nil
}

type htmlPayload struct {
	V    TraceGraph                 `json:"V"`
	C    ComponentGraph             `json:"C"`
	DOC  map[string]string          `json:"DOC"`
	FILE map[string][]DocSection    `json:"FILE"`
	T2   map[string]int             `json:"T2"`
	Gaps GapReport                  `json:"gaps"`
	Note *map[string]map[string]any `json:"NOTE,omitempty"`
}

func RenderHTML(root string, data *GraphData) (string, error) {
	mermaidPath := filepath.Join(resolvePath(root), "node_modules", "mermaid", "dist", "mermaid.min.js")
	if !isRegularFile(mermaidPath) {
		return "", ErrMissingMermaid
	}
	mermaidRaw, err := os.ReadFile(mermaidPath)
	if err != nil {
		return "", err
	}
	payload := htmlPayload{
		V:    data.V,
		C:    data.C,
		DOC:  data.DOC,
		FILE: data.FILE,
		T2:   data.T2,
		Gaps: data.Gaps,
		Note: data.Note,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(payload); err != nil {
		return "", err
	}
	payloadJSON := strings.TrimSuffix(buf.String(), "\n")

	html := strings.Replace(explorerTemplate, "__MERMAID_JS__", normalizeNewlines(string(mermaidRaw)), 1)
	html = strings.Replace(html, "__SSOT_GRAPH_DATA__", payloadJSON, 1)
	return html, nil
}
