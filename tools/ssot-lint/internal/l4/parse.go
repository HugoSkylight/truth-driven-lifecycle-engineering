package l4

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

var (
	storyHeadingRe = regexp.MustCompile(`(?m)^#` + pyre.SpaceClass + `+(US-` + pyre.DigitClass + `{4})`)
	acIDFullRe     = regexp.MustCompile(`\AAC-` + pyre.DigitClass + `{2}\z`)
	exIDFullRe     = regexp.MustCompile(`\AEX-` + pyre.DigitClass + `{2}\z`)
	valuesSplitRe  = regexp.MustCompile(`[,、;；]`)
	mermaidRe      = regexp.MustCompile("(?s)```mermaid" + pyre.SpaceClass + `*\n(.*?)` + "```")

	sourcePkgsRe         = regexp.MustCompile(`(?im)^-` + pyre.SpaceClass + `*\*\*Source packages\*\*` + pyre.SpaceClass + `*:`)
	userStoryACRe        = regexp.MustCompile(`(?im)^-` + pyre.SpaceClass + `*\*\*User Story acceptance\*\*` + pyre.SpaceClass + `*:`)
	gapRegistryRe        = regexp.MustCompile(`(?i)GAP-[A-Za-z]+-` + pyre.DigitClass + `+|(?m)^#{2,3}.*(?:gap registry|缺口登记|语义差距)`)
	h2HeadingRe          = regexp.MustCompile(`(?m)^## (.+)$`)
	e2eSubheadingRe      = regexp.MustCompile(`(?m)^### E2E` + pyre.SpaceClass + `*$`)
	classNameCoreRe      = regexp.MustCompile(`class` + pyre.SpaceClass + `+(` + pyre.WordClass + `+)`)
	branchAnchorCoreRe   = regexp.MustCompile(`(?:alt|critical):`)
	stateInvAnchorCoreRe = regexp.MustCompile(`(?:T|INV)-` + pyre.DigitClass + `{2}`)
	wordTokenRe          = regexp.MustCompile(pyre.WordClass + `+`)
)

func ParseContract(p string) (Contract, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return Contract{}, err
	}
	if !utf8.Valid(raw) {
		return Contract{}, fmt.Errorf("%s: invalid UTF-8 byte sequence", p)
	}
	body := string(raw)
	c := ParseContractText(resolvePath(p), body)
	c.Path = p
	return c, nil
}

func ParseContractText(p, body string) Contract {
	body = normalizeNewlinesStr(body)
	doc := mdmodel.Parse(p, []byte(body))
	inventory := InventoryText(body)
	invDoc := mdmodel.Parse(p, []byte(inventory))
	boundarySec, _ := findH2Section(invDoc, boundarySectionNames...)
	boundary := sectionBodyExcludingCode(invDoc, boundarySec)

	var tests []FrozenTest
	ledgerSec, _ := findH2Section(invDoc, ledgerSectionNames...)
	for _, tbl := range invDoc.TablesInSection(ledgerSec) {
		if tableColIndex(tbl, "ID") < 0 {
			continue
		}
		headers := make([]string, len(tbl.Headers))
		for i, header := range tbl.Headers {
			headers[i] = pyTrimSpace(header)
		}
		for _, row := range tbl.Rows {
			cells := row.Cells
			if len(cells) == 0 {
				continue
			}
			identity := cleanIdentity(cells[0])
			kind, _, _ := strings.Cut(identity, "-")
			if kind == "E2E" {
				continue
			}
			var test FrozenTest
			switch {
			case isCanonicalFTHeaders(headers) && kind == "FT" && len(cells) == 3 && IDRe.MatchString(identity):
				test = FrozenTest{Identity: identity, Anchors: WithoutDerivedTitles(cells[1]), Assertion: WithoutDerivedTitles(cells[2]), Canonical: true}
			case isCanonicalPBTHeaders(headers) && kind == "PBT" && len(cells) == 4 && IDRe.MatchString(identity):
				test = FrozenTest{Identity: identity, Anchors: WithoutDerivedTitles(cells[1]), Assertion: WithoutDerivedTitles(cells[2]), Hold: WithoutDerivedTitles(cells[3]), Canonical: true}
			case kind == "FT" && len(cells) == 4:
				test = FrozenTest{Identity: identity, Location: cells[len(cells)-1], Anchors: WithoutDerivedTitles(cells[1]), Assertion: WithoutDerivedTitles(cells[2])}
			case kind == "PBT" && len(cells) == 5:
				test = FrozenTest{Identity: identity, Location: cells[len(cells)-1], Anchors: WithoutDerivedTitles(cells[1]), Assertion: WithoutDerivedTitles(cells[2]), Hold: WithoutDerivedTitles(cells[3])}
			case IDRe.MatchString(identity) && len(cells) >= 3:
				hold := ""
				if len(cells) > 3 {
					hold = WithoutDerivedTitles(cells[3])
				}
				test = FrozenTest{Identity: identity, Anchors: WithoutDerivedTitles(cells[1]), Assertion: WithoutDerivedTitles(cells[2]), Hold: hold}
			default:
				continue
			}
			tests = append(tests, test)
		}
	}

	values := func(label string) []string {
		raw := MarkdownMetadata(boundary, label)
		spans := MarkdownCodeSpans(raw)
		if len(spans) > 0 {
			return spans
		}
		var out []string
		for _, part := range valuesSplitRe.Split(raw, -1) {
			trimmed := pyTrimSpace(part)
			if trimmed != "" && trimmed != "none" {
				out = append(out, trimmed)
			}
		}
		return out
	}

	designSec, _ := findH2Section(doc, designSectionNames...)
	designText := string(doc.SectionBody(designSec))
	var diagrams []string
	for _, m := range mermaidRe.FindAllStringSubmatch(designText, -1) {
		diagrams = append(diagrams, WithoutDerivedTitles(m[1]))
	}
	var malformed []string
	for _, tbl := range invDoc.Tables {
		for _, row := range tbl.Malformed {
			malformed = append(malformed, strings.TrimSpace(row.Raw))
		}
	}
	if tests == nil {
		tests = []FrozenTest{}
	}
	if diagrams == nil {
		diagrams = []string{}
	}
	if malformed == nil {
		malformed = []string{}
	}
	acceptedACs := make(map[string]struct{})
	for _, test := range tests {
		if !test.Canonical {
			continue
		}
		for ac := range ACReferences(test.Anchors) {
			acceptedACs[ac] = struct{}{}
		}
	}
	return Contract{
		Path:          p,
		Slug:          cleanIdentity(MarkdownMetadata(boundary, "Contract slug")),
		Modules:       values("L3 module"),
		AcceptedACs:   acceptedACs,
		Tests:         tests,
		Seams:         values("Seams"),
		Diagrams:      diagrams,
		MalformedRows: malformed,
		Body:          body,
	}
}

func StoryInventoryFromText(body string) StoryInventory {
	inv := StoryInventory{
		Acceptances:       map[string]struct{}{},
		Examples:          map[string]map[string]struct{}{},
		DuplicateExamples: map[string]struct{}{},
		PathStories:       map[string]map[string]struct{}{},
		RuleAcceptances:   map[string]struct{}{},
	}
	body = InventoryText(body)
	m := storyHeadingRe.FindStringSubmatch(body)
	if m == nil {
		return inv
	}
	story := m[1]
	doc := mdmodel.Parse("", []byte(body))
	kind := sliceKind(doc)
	tables := doc.Tables
	var c3Sections []mdmodel.Section
	for _, sec := range doc.Sections {
		if sec.Level == 2 && strings.Contains(mdmodel.NormalizeHeader(sec.Title), "c3 confirmation") {
			c3Sections = append(c3Sections, sec)
		}
	}
	if len(c3Sections) > 0 {
		tables = nil
		for _, sec := range c3Sections {
			tables = append(tables, doc.TablesInSection(sec)...)
		}
	}
	var canonicalAC []mdmodel.Table
	for _, tbl := range tables {
		headers := make([]string, len(tbl.Headers))
		for i, header := range tbl.Headers {
			headers[i] = pyTrimSpace(header)
		}
		if slices.Equal(headers, []string{"AC ID", "规则名", "前置条件", "触发", "系统响应"}) {
			canonicalAC = append(canonicalAC, tbl)
		}
	}
	acTables := canonicalAC
	if len(acTables) == 0 {
		for _, tbl := range tables {
			if tableColIndex(tbl, "AC ID") >= 0 {
				acTables = append(acTables, tbl)
			}
		}
	}
	if len(acTables) == 0 {
		acTables = tables
	}
	var exTables []mdmodel.Table
	for _, tbl := range tables {
		if tableColIndex(tbl, "EX ID") >= 0 && tableColIndex(tbl, "AC") >= 0 {
			exTables = append(exTables, tbl)
		}
	}
	if len(exTables) == 0 {
		exTables = tables
	}
	for _, tbl := range acTables {
		for _, row := range tbl.Rows {
			if len(row.Cells) == 0 {
				continue
			}
			identity := trimBacktickSpace(row.Cells[0])
			if acIDFullRe.MatchString(identity) {
				inv.Acceptances[story+"/"+identity] = struct{}{}
			}
		}
	}
	for _, tbl := range exTables {
		acIdx := tableColIndex(tbl, "AC")
		if acIdx < 0 {
			acIdx = 1
		}
		for _, row := range tbl.Rows {
			if len(row.Cells) == 0 {
				continue
			}
			identity := trimBacktickSpace(row.Cells[0])
			if !exIDFullRe.MatchString(identity) || acIdx >= len(row.Cells) {
				continue
			}
			key := story + "/" + identity
			if _, exists := inv.Examples[key]; exists {
				inv.DuplicateExamples[key] = struct{}{}
			}
			cell := strings.ReplaceAll(row.Cells[acIdx], "`", "")
			inv.Examples[key] = ACReferences(story + "/" + cell)
		}
	}
	if kind == "Path" && len(inv.Acceptances) > 0 {
		inv.PathStories[story] = inv.Acceptances
	}
	if kind == "Rule" {
		inv.RuleAcceptances = inv.Acceptances
	}
	return inv
}

func sliceKind(doc *mdmodel.Doc) string {
	sec, ok := findH2Section(doc, "旅程锚点与切分类型")
	if !ok {
		return ""
	}
	for _, tbl := range doc.TablesInSection(sec) {
		idx := tableColIndex(tbl, "切分类型")
		if idx < 0 {
			continue
		}
		for _, row := range tbl.Rows {
			if idx < len(row.Cells) {
				return trimBacktickSpace(row.Cells[idx])
			}
		}
	}
	return ""
}

func hasStoryFiles(root string) bool {
	dir := filepath.Join(root, filepath.FromSlash(StoryRoot))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".md") && entry.Name() != "README.md" {
			return true
		}
	}
	return false
}

func StoryIndex(root string) (StoryInventory, error) {
	agg := StoryInventory{
		Acceptances:       map[string]struct{}{},
		Examples:          map[string]map[string]struct{}{},
		DuplicateExamples: map[string]struct{}{},
		PathStories:       map[string]map[string]struct{}{},
		RuleAcceptances:   map[string]struct{}{},
	}
	dir := filepath.Join(root, filepath.FromSlash(StoryRoot))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return agg, nil
		}
		return agg, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return agg, err
		}
		item := StoryInventoryFromText(string(raw))
		for ac := range item.Acceptances {
			agg.Acceptances[ac] = struct{}{}
		}
		for k := range item.DuplicateExamples {
			agg.DuplicateExamples[k] = struct{}{}
		}
		for ex, acs := range item.Examples {
			if _, exists := agg.Examples[ex]; exists {
				agg.DuplicateExamples[ex] = struct{}{}
			}
			agg.Examples[ex] = acs
		}
		for story, acs := range item.PathStories {
			agg.PathStories[story] = acs
		}
		for ac := range item.RuleAcceptances {
			agg.RuleAcceptances[ac] = struct{}{}
		}
	}
	return agg, nil
}

func ModulePages(root string) (map[string]string, error) {
	out := make(map[string]string)
	dir := filepath.Join(root, filepath.FromSlash(ModuleRoot))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || entry.Name() == "README.md" {
			continue
		}
		out[strings.TrimSuffix(entry.Name(), ".md")] = filepath.Join(dir, entry.Name())
	}
	return out, nil
}

func CarrierRegistryFromText(body string) map[string]struct{} {
	out := make(map[string]struct{})
	doc := mdmodel.Parse("", []byte(body))
	tbl, ok := findTableWithHeaders(doc.Tables, []string{"Carrier"})
	if !ok {
		return out
	}
	for _, row := range tbl.Rows {
		if len(row.Cells) == 0 {
			continue
		}
		out[cleanIdentity(strings.ReplaceAll(row.Cells[0], "`*`", ""))] = struct{}{}
	}
	return out
}

func CarrierRegistry(root string) (map[string]struct{}, error) {
	p := filepath.Join(root, filepath.FromSlash("docs/architecture/ownership.md"))
	raw, err := os.ReadFile(p)
	if err == nil {
		return CarrierRegistryFromText(string(raw)), nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	pages, err := ModulePages(root)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(pages))
	for k := range pages {
		out[k] = struct{}{}
	}
	return out, nil
}

func OwnershipRuntimeRoots(root string) (map[string]string, []string, map[string]string, []string, error) {
	rtRoots := make(map[string]string)
	var rtOrder []string
	carrierRT := make(map[string]string)
	var carrierOrder []string
	p := filepath.Join(root, filepath.FromSlash("docs/architecture/ownership.md"))
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return rtRoots, rtOrder, carrierRT, carrierOrder, nil
		}
		return nil, nil, nil, nil, err
	}
	doc := mdmodel.Parse("", raw)
	rtSec, _ := findH2Section(doc, "运行载体闭集")
	for _, tbl := range doc.TablesInSection(rtSec) {
		rtIdx := tableColIndex(tbl, "runtime")
		rootIdx := tableColIndex(tbl, "Root")
		if rtIdx < 0 || rootIdx < 0 {
			continue
		}
		for _, row := range tbl.Rows {
			if max(rtIdx, rootIdx) < len(row.Cells) {
				rt := trimBacktickSpace(row.Cells[rtIdx])
				if _, exists := rtRoots[rt]; !exists {
					rtOrder = append(rtOrder, rt)
				}
				rtRoots[rt] = trimBacktickSpace(row.Cells[rootIdx])
			}
		}
	}
	regSec, _ := findH2Section(doc, "承载登记表")
	for _, tbl := range doc.TablesInSection(regSec) {
		cIdx := tableColIndex(tbl, "Carrier")
		rtIdx := tableColIndex(tbl, "Runtime")
		if cIdx < 0 || rtIdx < 0 {
			continue
		}
		for _, row := range tbl.Rows {
			if max(cIdx, rtIdx) < len(row.Cells) {
				carrier := cleanIdentity(strings.ReplaceAll(row.Cells[cIdx], "`*`", ""))
				if _, exists := carrierRT[carrier]; !exists {
					carrierOrder = append(carrierOrder, carrier)
				}
				carrierRT[carrier] = trimBacktickSpace(row.Cells[rtIdx])
			}
		}
	}
	return rtRoots, rtOrder, carrierRT, carrierOrder, nil
}

func ModuleSeamNames(root, module string) (map[string]struct{}, error) {
	names := make(map[string]struct{})
	p := filepath.Join(root, filepath.FromSlash(ModuleRoot), module+".md")
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return names, nil
		}
		return nil, err
	}
	doc := mdmodel.Parse("", raw)
	sec, _ := findH2Section(doc, "Seams")
	for _, tbl := range doc.TablesInSection(sec) {
		idx := tableColIndex(tbl, "Seam")
		if idx < 0 {
			continue
		}
		for _, row := range tbl.Rows {
			if idx < len(row.Cells) {
				names[trimBacktickSpace(row.Cells[idx])] = struct{}{}
			}
		}
	}
	return names, nil
}

func moduleSeamPeers(p string) ([]string, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	doc := mdmodel.Parse("", raw)
	sec, _ := findH2Section(doc, "Seams")
	var peers []string
	for _, tbl := range doc.TablesInSection(sec) {
		idx := tableColIndex(tbl, "Peer carrier")
		if idx < 0 {
			continue
		}
		for _, row := range tbl.Rows {
			if idx < len(row.Cells) {
				peer := trimBacktickSpace(row.Cells[idx])
				if peer != "" && !strings.HasPrefix(peer, "external:") {
					peers = append(peers, peer)
				}
			}
		}
	}
	return peers, nil
}

func CarrierOwnedPrefixes(root string) (map[string][]string, error) {
	rtRoots, _, carrierRT, _, err := OwnershipRuntimeRoots(root)
	if err != nil {
		return nil, err
	}
	pages, err := ModulePages(root)
	if err != nil {
		return nil, err
	}
	runtimeMode := len(rtRoots) > 0 && len(carrierRT) > 0
	modules := make(map[string]struct{}, len(pages)+len(carrierRT))
	for m := range pages {
		modules[m] = struct{}{}
	}
	rtCarriers := make(map[string]int)
	if runtimeMode {
		for m, rt := range carrierRT {
			modules[m] = struct{}{}
			rtCarriers[rt]++
		}
	}
	result := make(map[string][]string, len(modules))
	var undeclared []string
	for _, m := range sortedSetKeys(modules) {
		rt := carrierRT[m]
		ownRoot := rtRoots[rt]
		hasRoot := ownRoot != "" && ownRoot != "-"
		var owned []string
		declared := false
		if p, ok := pages[m]; ok {
			if owned, declared, err = moduleOwnedOrSharedPrefixes(p, true); err != nil {
				return nil, err
			}
		}
		switch {
		case declared:
			for i, span := range owned {
				if span == "<Root>" || strings.HasPrefix(span, "<Root>/") {
					if !hasRoot {
						return nil, fmt.Errorf("ownership: module %s declares owned path %s but has no runtime Root", m, span)
					}
					owned[i] = ownRoot + strings.TrimPrefix(span, "<Root>")
				}
			}
			result[m] = owned
		case !runtimeMode || !hasRoot:
			result[m] = []string{}
		case rtCarriers[rt] >= 2:
			undeclared = append(undeclared, m+" ("+rt+")")
		default:
			result[m] = []string{ownRoot + "/**"}
		}
	}
	if len(undeclared) > 0 {
		return nil, fmt.Errorf("ownership: modules on a shared runtime must declare `| owned | <Root>/<dir>/** |` rows under ## Module architecture of their module page: %s", strings.Join(undeclared, ", "))
	}
	return result, nil
}

func moduleOwnedOrSharedPrefixes(p string, ownedOnly bool) ([]string, bool, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false, err
	}
	doc := mdmodel.Parse("", raw)
	var prefixes []string
	matched := false
	for _, name := range []string{"Ownership", "Module architecture"} {
		sec, _ := findH2Section(doc, name)
		for _, tbl := range doc.TablesInSection(sec) {
			for _, row := range tbl.Rows {
				if len(row.Cells) == 0 {
					continue
				}
				kind := trimBacktickSpace(row.Cells[0])
				ok := kind == "owned"
				if !ownedOnly && (kind == "shared" || kind == "proof") {
					ok = true
				}
				if !ok {
					continue
				}
				matched = true
				cell := ""
				if len(row.Cells) > 1 {
					cell = row.Cells[1]
				}
				for _, v := range MarkdownCodeSpans(cell) {
					prefixes = append(prefixes, strings.TrimRight(v, "/"))
				}
			}
		}
	}
	return prefixes, matched, nil
}

func DedicatedHarnessRuntimes(root string, rtRoots map[string]string, configuredRuntimes []string) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	if len(configuredRuntimes) == 0 {
		return out, nil
	}

	domainRuntimes := make(map[string]struct{})
	p := filepath.Join(root, filepath.FromSlash("docs/architecture/ownership.md"))
	raw, err := os.ReadFile(p)
	if err == nil {
		doc := mdmodel.Parse("", raw)
		sec, _ := findH2Section(doc, "承载登记表")
		for _, tbl := range doc.TablesInSection(sec) {
			ctxIdx := tableColIndex(tbl, "Context")
			rtIdx := tableColIndex(tbl, "Runtime")
			if ctxIdx < 0 || rtIdx < 0 {
				continue
			}
			for _, row := range tbl.Rows {
				if max(ctxIdx, rtIdx) < len(row.Cells) {
					ctx := trimBacktickSpace(row.Cells[ctxIdx])
					if ctx != "" && ctx != "-" {
						domainRuntimes[trimBacktickSpace(row.Cells[rtIdx])] = struct{}{}
					}
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	for _, rt := range configuredRuntimes {
		r, ok := rtRoots[rt]
		if !ok {
			return nil, fmt.Errorf("e2e_harness_runtimes: unknown runtime %q", rt)
		}
		if r == "" || r == "-" {
			return nil, fmt.Errorf("e2e_harness_runtimes: runtime %q has no non-empty Root", rt)
		}
		if _, isDomain := domainRuntimes[rt]; isDomain {
			return nil, fmt.Errorf("e2e_harness_runtimes: runtime %q is a production carrier with a Context", rt)
		}
		out[rt] = struct{}{}
	}
	return out, nil
}

func CarrierPrefixes(root string) (map[string][]string, error) {
	rtRoots, _, carrierRT, _, err := OwnershipRuntimeRoots(root)
	if err != nil {
		return nil, err
	}
	pages, err := ModulePages(root)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]string)
	if len(rtRoots) > 0 && len(carrierRT) > 0 {
		cfg, err := config.Load(root)
		if err != nil {
			return nil, err
		}
		shared := slices.Clone(cfg.SharedPrefixes)
		harness, err := DedicatedHarnessRuntimes(root, rtRoots, cfg.E2EHarnessRuntimes)
		if err != nil {
			return nil, err
		}
		for _, hrt := range sortedSetKeys(harness) {
			r := rtRoots[hrt]
			if r != "" && r != "-" {
				shared = append(shared, r+"/**")
			}
		}
		for module, p := range pages {
			prefixes := slices.Clone(shared)
			if ownRoot := rtRoots[carrierRT[module]]; ownRoot != "" && ownRoot != "-" {
				prefixes = append(prefixes, ownRoot+"/**")
			}
			peers, err := moduleSeamPeers(p)
			if err != nil {
				return nil, err
			}
			for _, peer := range peers {
				peerRoot := rtRoots[carrierRT[peer]]
				if peerRoot != "" && peerRoot != "-" {
					prefixes = append(prefixes, peerRoot+"/**")
				}
			}
			result[module] = dedupeStrings(prefixes)
		}
		return result, nil
	}
	for module, p := range pages {
		prefixes, _, err := moduleOwnedOrSharedPrefixes(p, false)
		if err != nil {
			return nil, err
		}
		result[module] = prefixes
	}
	return result, nil
}

var (
	seamStereotypeRe = regexp.MustCompile(`(?m)^` + pyre.SpaceClass + `*<<seam>>` + pyre.SpaceClass + `+([A-Za-z_]` + pyre.WordClass + `*)` + pyre.SpaceClass + `*$`)
	classSeamRe      = regexp.MustCompile(`(?m)^` + pyre.SpaceClass + `*class` + pyre.SpaceClass + `+([A-Za-z_]` + pyre.WordClass + `*)([^\{\n]*(?:\{[^}]*\})?)`)
	sequenceBranchRe = regexp.MustCompile(`(?m)^` + pyre.SpaceClass + `*(alt|critical)` + pyre.SpaceClass + `+(.+?)[ \t\r]*$`)
	classIDRe        = regexp.MustCompile(`(?m)^` + pyre.SpaceClass + `*class` + pyre.SpaceClass + `+([A-Za-z_]` + pyre.WordClass + `*)(?:\["([^"]+)"\])?`)
)

func SeamClasses(c Contract) map[string]struct{} {
	out := make(map[string]struct{})
	for _, diagram := range c.Diagrams {
		if !strings.HasPrefix(pyTrimLeftSpace(diagram), "classDiagram") {
			continue
		}
		for _, m := range seamStereotypeRe.FindAllStringSubmatch(diagram, -1) {
			out[m[1]] = struct{}{}
		}
		for _, m := range classSeamRe.FindAllStringSubmatch(diagram, -1) {
			if strings.Contains(m[2], "<<seam>>") {
				out[m[1]] = struct{}{}
			}
		}
	}
	return out
}

func SequenceBranches(c Contract) []SequenceBranch {
	seen := make(map[SequenceBranch]struct{})
	for _, diagram := range c.Diagrams {
		if !strings.HasPrefix(pyTrimLeftSpace(diagram), "sequenceDiagram") {
			continue
		}
		for _, m := range sequenceBranchRe.FindAllStringSubmatch(diagram, -1) {
			seen[SequenceBranch{Kind: m[1], Label: pyTrimSpace(m[2])}] = struct{}{}
		}
	}
	out := make([]SequenceBranch, 0, len(seen))
	for b := range seen {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Label < out[j].Label
	})
	return out
}

func ClassIDs(c Contract) map[string]struct{} {
	out := make(map[string]struct{})
	for _, diagram := range c.Diagrams {
		if !strings.HasPrefix(pyTrimLeftSpace(diagram), "classDiagram") {
			continue
		}
		for _, m := range classIDRe.FindAllStringSubmatch(diagram, -1) {
			for _, v := range m[1:] {
				if v != "" {
					out[v] = struct{}{}
				}
			}
		}
	}
	return out
}

func AnchorIdentifierViolations(c Contract, markers map[string]struct{}) []string {
	known := ClassIDs(c)
	for marker := range markers {
		known[marker] = struct{}{}
	}
	var out []string
	for _, test := range c.Tests {
		for _, name := range dedupeStrings(MarkdownCodeSpans(test.Anchors)) {
			if CodeIdentifierRe.MatchString(name) {
				if _, ok := known[name]; !ok {
					out = append(out, fmt.Sprintf("%s: %s anchor `%s` is not a classDiagram class Id or label", c.Slug, test.Identity, name))
				}
			}
		}
	}
	return out
}

func VerifyHeader(root string, c Contract, boundary string) []string {
	prefix := c.Slug
	if prefix == "" {
		prefix = c.Path
	}
	var errs []string
	if len(c.Modules) == 1 {
		for _, ref := range c.Seams {
			module, _, ok := MatchSeamRef(ref)
			if ok && module != c.Modules[0] {
				errs = append(errs, fmt.Sprintf("%s: Seams entry %s belongs to another module; list only %s seams", prefix, ref, c.Modules[0]))
			}
		}
	}
	if sourcePkgsRe.MatchString(boundary) {
		errs = append(errs, fmt.Sprintf("%s: Source packages metadata is forbidden; ownership derives from docs/architecture/ownership.md Root", prefix))
	}
	if userStoryACRe.MatchString(boundary) {
		errs = append(errs, fmt.Sprintf("%s: User Story acceptance metadata is forbidden; AC anchors derive from FT/PBT ledger rows", prefix))
	}
	for _, label := range []string{"Non-goals", "Implementation freedom"} {
		pat := headerValueRe(label)
		m := pat.FindStringSubmatch(boundary)
		if m != nil && (m[1] == "" || m[1] == "-") {
			errs = append(errs, fmt.Sprintf("%s: %s must not be empty", prefix, label))
		}
	}
	return errs
}

func headerValueRe(label string) *regexp.Regexp {
	return regexp.MustCompile(`(?im)^-` + pyre.SpaceClass + `*\*\*` + regexp.QuoteMeta(label) + `\*\*:[ \t]*(.*?)[ \t\r]*$`)
}

func headerLabelRe(label string) *regexp.Regexp {
	return regexp.MustCompile(`(?im)^-` + pyre.SpaceClass + `*\*\*` + regexp.QuoteMeta(label) + `\*\*:`)
}

func VerifySeams(root string, c Contract, seamNames map[string]map[string]struct{}) ([]string, error) {
	var errs []string
	for _, ref := range c.Seams {
		module, seam, ok := MatchSeamRef(ref)
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: invalid Seams entry %s", c.Slug, ref))
			continue
		}
		var names map[string]struct{}
		if seamNames != nil {
			if n, exists := seamNames[module]; exists {
				names = n
			}
		}
		if names == nil {
			n, err := ModuleSeamNames(root, module)
			if err != nil {
				return nil, err
			}
			names = n
		}
		if _, ok := names[seam]; !ok {
			errs = append(errs, fmt.Sprintf("%s: unresolved module seam %s", c.Slug, ref))
		}
	}
	var ftAnchors []string
	for _, t := range c.Tests {
		if strings.HasPrefix(t.Identity, "FT-") {
			ftAnchors = append(ftAnchors, t.Anchors)
		}
	}
	ftText := strings.Join(ftAnchors, "\n")
	ftWords := make(map[string]struct{})
	for _, w := range pyre.FindAllStrings(wordTokenRe, ftText, false, false) {
		ftWords[w] = struct{}{}
	}
	for _, name := range sortedSetKeys(SeamClasses(c)) {
		if _, ok := ftWords[name]; !ok {
			errs = append(errs, fmt.Sprintf("%s: uncovered <<seam>> class %s; name it in an FT row", c.Slug, name))
		}
	}
	for _, branch := range SequenceBranches(c) {
		if !branchCovered(branch, ftText) {
			errs = append(errs, fmt.Sprintf("%s: uncovered sequenceDiagram %s branch %q; cite `%s: %s` in an FT row", c.Slug, branch.Kind, branch.Label, branch.Kind, branch.Label))
		}
	}
	return errs, nil
}

var branchTerminators = map[rune]struct{}{
	'`': {}, '、': {}, ',': {}, '，': {}, '。': {}, ';': {}, '；': {}, ':': {}, '：': {}, '|': {}, ')': {},
}

func branchCovered(branch SequenceBranch, ftText string) bool {
	needleRe := regexp.MustCompile(regexp.QuoteMeta(branch.Kind) + `:` + pyre.SpaceClass + `*` + regexp.QuoteMeta(branch.Label))
	offset := 0
	for offset < len(ftText) {
		loc := needleRe.FindStringIndex(ftText[offset:])
		if loc == nil {
			return false
		}
		start := offset + loc[0]
		end := offset + loc[1]
		if start > 0 {
			prev, _ := lastRune(ftText[:start])
			if prev >= 'A' && prev <= 'Z' || prev >= 'a' && prev <= 'z' {
				offset = start + 1
				continue
			}
		}
		if end == len(ftText) {
			return true
		}
		r, _ := firstRune(ftText[end:])
		if r == '\n' || r == '\r' {
			return true
		}
		if pyre.IsSpace(r) {
			return true
		}
		if _, ok := branchTerminators[r]; ok {
			return true
		}
		offset = start + 1
	}
	return false
}

func firstRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}

func lastRune(s string) (rune, int) {
	var last rune
	var size int
	for _, r := range s {
		last = r
		size = len(string(r))
	}
	return last, size
}

func invariantBullets(body string) []string {
	doc := mdmodel.Parse("", []byte(InventoryText(body)))
	sec, ok := findH2Section(doc, boundarySectionNames...)
	if !ok {
		return nil
	}
	boundary := string(doc.SectionBody(sec))
	loc := invariantHeadingRe.FindStringIndex(boundary)
	if loc == nil {
		return nil
	}
	rest := boundary[loc[1]:]
	endRe := regexp.MustCompile(`(?m)^#{1,3} `)
	end := len(rest)
	if m := endRe.FindStringIndex(rest); m != nil {
		end = m[0]
	}
	var bullets []string
	for _, line := range strings.Split(rest[:end], "\n") {
		if strings.HasPrefix(line, "- ") {
			bullets = append(bullets, WithoutDerivedTitles(pyTrimSpace(line[2:])))
		}
	}
	return bullets
}

func VerifyContract(root string, c Contract, opts VerifyOptions) ([]string, error) {
	var errs []string
	body := c.Body
	if body == "" {
		raw, err := os.ReadFile(c.Path)
		if err != nil {
			return nil, err
		}
		body = string(raw)
	}
	inventory := InventoryText(body)
	cleanBody := WithoutDerivedTitles(body)
	invDoc := mdmodel.Parse(c.Path, []byte(inventory))
	prefix := c.Slug
	if prefix == "" {
		prefix = c.Path
	}
	if gapRegistryRe.MatchString(cleanBody) {
		errs = append(errs, fmt.Sprintf("%s: gap registry is forbidden in a contract", prefix))
	}
	h2s := h2HeadingRe.FindAllStringSubmatch(inventory, -1)
	gotH2 := make([]string, len(h2s))
	for i, m := range h2s {
		gotH2[i] = m[1]
	}
	if !slices.Equal(gotH2, expectedH2SectionsZH) && !slices.Equal(gotH2, expectedH2SectionsEN) {
		errs = append(errs, fmt.Sprintf("%s: expected three sections: 契约边界, 设计图, 验证账本 (or Contract Boundary, Design Diagrams, Verification Ledger)", prefix))
	}
	if StorageSubheadingRe.MatchString(inventory) {
		errs = append(errs, fmt.Sprintf("%s: 存储模型 and erDiagram are forbidden in L4 contracts; SQL schemas live in schema.sql", prefix))
	} else {
		for _, d := range c.Diagrams {
			if strings.HasPrefix(pyTrimLeftSpace(d), "erDiagram") {
				errs = append(errs, fmt.Sprintf("%s: 存储模型 and erDiagram are forbidden in L4 contracts; SQL schemas live in schema.sql", prefix))
				break
			}
		}
	}
	for _, ref := range dedupeStrings(sortedStringsOf(findSourceLineRefs(cleanBody))) {
		errs = append(errs, fmt.Sprintf("%s: hardcoded source line reference %s is forbidden", prefix, ref))
	}
	ledgerSec, _ := findH2Section(invDoc, ledgerSectionNames...)
	ledgerText := string(invDoc.SectionBody(ledgerSec))
	if e2eSubheadingRe.MatchString(ledgerText) {
		errs = append(errs, fmt.Sprintf("%s: ### E2E ledger subsection is forbidden; cross-carrier E2E flows live in %s", prefix, SystemOverview))
	}
	for _, tbl := range invDoc.TablesInSection(ledgerSec) {
		var headers []string
		for _, h := range tbl.Headers {
			headers = append(headers, pyTrimSpace(h))
		}
		if slices.Contains(headers, "Test") {
			errs = append(errs, fmt.Sprintf("%s: ledger tables must not carry a physical Test column; tests claim rows through @covers(...)", prefix))
		}
		hasE2E, hasFT, hasPBT := false, false, false
		for _, row := range tbl.Rows {
			if len(row.Cells) == 0 {
				continue
			}
			id := cleanIdentity(row.Cells[0])
			if strings.HasPrefix(id, "E2E-") {
				hasE2E = true
			}
			if strings.HasPrefix(id, "FT-") {
				hasFT = true
			}
			if strings.HasPrefix(id, "PBT-") {
				hasPBT = true
			}
		}
		if hasE2E {
			errs = append(errs, fmt.Sprintf("%s: E2E rows are forbidden in the ledger; claim the L3 flow with @covers(E2E-NN) in a test", prefix))
		}
		if hasFT && !isCanonicalFTHeaders(headers) {
			errs = append(errs, fmt.Sprintf("%s: FT table header must be `| ID | Seam 与上游锚点 | 规则与防线 |` or `| ID | Seam & Upstream Anchors | Rules & Rejects |`", prefix))
		}
		if hasPBT && !isCanonicalPBTHeaders(headers) {
			errs = append(errs, fmt.Sprintf("%s: PBT table header must be `| ID | 不变量锚点 | ForAll | Hold |` or `| ID | Invariant Anchor | ForAll | Hold |`", prefix))
		}
	}
	boundarySec, _ := findH2Section(invDoc, boundarySectionNames...)
	boundary := sectionBodyExcludingCode(invDoc, boundarySec)
	errs = append(errs, VerifyHeader(root, c, boundary)...)
	modules := opts.Modules
	if modules == nil {
		m, err := ModulePages(root)
		if err != nil {
			return nil, err
		}
		modules = m
	}
	hasL3 := len(modules) > 0 || isRegularFile(filepath.Join(root, filepath.FromSlash(OwnershipPath)))
	requiredLabels := []string{"Contract slug", "Non-goals", "Implementation freedom"}
	if hasL3 {
		requiredLabels = []string{"Contract slug", "L3 module", "Seams", "Non-goals", "Implementation freedom"}
	}
	for _, label := range requiredLabels {
		if len(headerLabelRe(label).FindAllString(boundary, -1)) != 1 {
			errs = append(errs, fmt.Sprintf("%s: expected exactly one %s metadata declaration", prefix, label))
		}
	}
	if len(invariantBullets(body)) == 0 {
		errs = append(errs, fmt.Sprintf("%s: 契约边界 must include a non-empty `### 不变量与禁止漂移` (or `### Invariants & Non-Negotiables`) subsection", prefix))
	}
	fileSlug := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(c.Path), ".md"), "-contract")
	if c.Slug != fileSlug || !SlugRe.MatchString(c.Slug) {
		errs = append(errs, fmt.Sprintf("%s: Contract slug must equal filename slug", prefix))
	}
	if hasL3 || len(c.Modules) > 0 {
		if len(c.Modules) != 1 {
			errs = append(errs, fmt.Sprintf("%s: L3 module must name exactly one existing module", prefix))
		} else if _, ok := modules[c.Modules[0]]; !ok {
			errs = append(errs, fmt.Sprintf("%s: L3 module must name exactly one existing module", prefix))
		} else if filepath.Base(filepath.Dir(c.Path)) != c.Modules[0] {
			errs = append(errs, fmt.Sprintf("%s: contract directory %s must equal its L3 module %s", prefix, filepath.Base(filepath.Dir(c.Path)), c.Modules[0]))
		}
	}
	stories := opts.Stories
	if stories == nil {
		s, err := StoryIndex(root)
		if err != nil {
			return nil, err
		}
		stories = &s
	}
	covered := ProvedAcceptances(c)
	for _, test := range c.Tests {
		for _, example := range sortedSetKeys(ExampleReferences(test.Anchors)) {
			parents := stories.Examples[example]
			refs := ACReferences(test.Anchors)
			for _, parent := range sortedSetKeys(parents) {
				if _, ok := refs[parent]; !ok {
					errs = append(errs, fmt.Sprintf("%s: %s cites %s without its parent %s on the same row", prefix, test.Identity, example, parent))
				}
			}
		}
	}
	for _, anchor := range sortedSetKeys(setDifference(c.AcceptedACs, covered)) {
		errs = append(errs, fmt.Sprintf("%s: missing AC coverage for %s", prefix, anchor))
	}
	for _, anchor := range sortedSetKeys(setDifference(c.AcceptedACs, stories.Acceptances)) {
		errs = append(errs, fmt.Sprintf("%s: unresolved User Story acceptance %s", prefix, anchor))
	}
	hasL2Stories := len(stories.Acceptances) > 0 || len(stories.Examples) > 0 || len(stories.PathStories) > 0 || hasStoryFiles(root)
	if hasL2Stories {
		if len(c.AcceptedACs) == 0 {
			errs = append(errs, fmt.Sprintf("%s: FT/PBT ledger rows must anchor at least one US/AC", prefix))
		}
	} else if len(c.Tests) == 0 {
		errs = append(errs, fmt.Sprintf("%s: FT/PBT ledger must declare at least one FT or PBT row", prefix))
	}
	identities := make([]string, 0, len(c.Tests))
	counts := make(map[string]int)
	for _, t := range c.Tests {
		identities = append(identities, t.Identity)
		counts[t.Identity]++
	}
	for _, identity := range sortedSetKeys(countsSet(counts)) {
		if !IDRe.MatchString(identity) || counts[identity] != 1 {
			errs = append(errs, fmt.Sprintf("%s: invalid or duplicate check ID %s", prefix, identity))
		}
	}
	allPrefixes := opts.Prefixes
	if allPrefixes == nil {
		p, err := CarrierPrefixes(root)
		if err != nil {
			return nil, err
		}
		allPrefixes = p
	}
	var allowed []string
	if len(c.Modules) == 1 {
		allowed = allPrefixes[c.Modules[0]]
	}
	classes := make(map[string]struct{})
	joinedDiagrams := strings.Join(c.Diagrams, "\n")
	for _, m := range pyre.FindAllSubmatchIndex(classNameCoreRe, joinedDiagrams, true, false) {
		classes[joinedDiagrams[m[2]:m[3]]] = struct{}{}
	}
	for _, test := range c.Tests {
		acs := ACReferences(test.Anchors)
		examples := ExampleReferences(test.Anchors)
		if len(acs) == 0 && len(examples) == 0 && strings.HasPrefix(test.Identity, "FT-") {
			hasAnchor := false
			if len(classes) > 0 {
				for _, w := range pyre.FindAllStrings(wordTokenRe, test.Anchors, false, false) {
					if _, ok := classes[w]; ok {
						hasAnchor = true
						break
					}
				}
			}
			if !hasAnchor {
				hasAnchor = pyre.FindSubmatchIndex(branchAnchorCoreRe, test.Anchors, true, false) != nil ||
					len(FindSeamRefs(test.Anchors)) > 0 ||
					pyre.FindSubmatchIndex(stateInvAnchorCoreRe, test.Anchors, true, true) != nil
			}
			if !hasAnchor {
				errs = append(errs, fmt.Sprintf("%s: %s needs US/AC, seam, state, class or branch anchor", prefix, test.Identity))
			}
		}
		for _, example := range sortedSetKeys(examples) {
			if _, ok := stories.Examples[example]; !ok {
				errs = append(errs, fmt.Sprintf("%s: unresolved User Story example %s", prefix, example))
			}
		}
		if strings.HasPrefix(test.Identity, "FT-") && !strings.Contains(test.Assertion, "Reject:") && !strings.Contains(test.Assertion, "Reject：") {
			errs = append(errs, fmt.Sprintf("%s: %s 规则与防线 must include `Reject: <wrong candidate>`", prefix, test.Identity))
		}
	}
	claims := opts.Claims
	if claims == nil {
		cl, _, err := ClaimsAndDiagnostics(root)
		if err != nil {
			return nil, err
		}
		claims = cl
	}
	errs = append(errs, landingPrefixViolations(c, allowed, claims, hasL3 || len(c.Modules) > 0)...)
	seamErrs, err := VerifySeams(root, c, opts.SeamNames)
	if err != nil {
		return nil, err
	}
	errs = append(errs, seamErrs...)
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	errs = append(errs, AnchorIdentifierViolations(c, cfg.ParsedAnchorMarkers)...)
	topo := AnalyzeContract(c)
	for _, idx := range topo.MissingInitialCharts {
		errs = append(errs, fmt.Sprintf("%s: stateDiagram #%d declares states without an initial `[*] -->` edge", prefix, idx))
	}
	for _, state := range topo.Unreachable {
		errs = append(errs, fmt.Sprintf("%s: unreachable state `%s` from `[*]`", prefix, state))
	}
	for _, state := range topo.DeadEnds {
		errs = append(errs, fmt.Sprintf("%s: dead-end state `%s` has no non-self outgoing edge and no `--> [*]`", prefix, state))
	}
	for _, dup := range topo.DuplicateIDs {
		errs = append(errs, fmt.Sprintf("%s: duplicate formal identifier `%s`", prefix, dup))
	}
	for _, finding := range append(slices.Clone(topo.UnparsedLines), topo.SemicolonLabels...) {
		errs = append(errs, fmt.Sprintf("%s: %s", prefix, finding))
	}
	for _, line := range c.MalformedRows {
		errs = append(errs, fmt.Sprintf("%s: malformed table row: %s", prefix, line))
	}
	index := opts.Index
	if index == nil {
		idx, err := ReferenceIndex(root)
		if err != nil {
			return nil, err
		}
		index = idx
	}
	refErrs, err := ReferenceViolations(cleanBody, index)
	if err != nil {
		return nil, err
	}
	errs = append(errs, refErrs...)
	return dedupeStrings(errs), nil
}

func ReferenceIndex(root string) (map[string]map[string]struct{}, error) {
	paths, err := globContractFiles(root)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]struct{})
	for _, p := range paths {
		c, err := ParseContract(p)
		if err != nil {
			return nil, err
		}
		if _, dup := out[c.Slug]; dup {
			return nil, fmt.Errorf("duplicate Contract slug %s", c.Slug)
		}
		out[c.Slug] = CheckIDs(c)
	}
	return out, nil
}

func ReferenceViolations(text string, index map[string]map[string]struct{}) ([]string, error) {
	refs, err := QualifiedReferences(text)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ref := range refs {
		ids := index[ref.Slug]
		if _, ok := ids[ref.Identity]; !ok {
			out = append(out, fmt.Sprintf("unresolved contract reference %s/%s", ref.Slug, ref.Identity))
		}
	}
	return out, nil
}

func landingPrefixViolations(c Contract, allowed []string, claims map[string][]ClaimPair, checkPrefixes bool) []string {
	prefix := c.Slug
	if prefix == "" {
		prefix = c.Path
	}
	var landings []string
	seen := make(map[string]struct{})
	for _, test := range c.Tests {
		key := c.Slug + "/" + test.Identity
		for _, pair := range claims[key] {
			if _, ok := seen[pair.Path]; !ok {
				seen[pair.Path] = struct{}{}
				landings = append(landings, pair.Path)
			}
		}
	}
	var out []string
	for _, landing := range landings {
		bad := filepath.IsAbs(landing) || hasParentSegment(landing)
		if !bad && checkPrefixes {
			covered := false
			for _, p := range allowed {
				if PrefixCovers(p, landing) {
					covered = true
					break
				}
			}
			bad = !covered
		}
		if bad {
			out = append(out, fmt.Sprintf("%s: landing %s outside module owned/shared prefixes", prefix, landing))
		}
	}
	return out
}

func hasParentSegment(p string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(p), "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func UnclaimedSeams(c Contract) []string {
	claimed := make(map[string]struct{})
	for _, test := range c.Tests {
		for _, ref := range FindSeamRefs(test.Anchors) {
			claimed[ref[0]+"#"+ref[1]] = struct{}{}
		}
	}
	var out []string
	for _, seam := range c.Seams {
		if _, _, ok := MatchSeamRef(seam); ok {
			if _, claimedOK := claimed[seam]; !claimedOK {
				out = append(out, seam)
			}
		}
	}
	return out
}

func VerifyAuthoredContractHygiene(root string, c Contract, against string) ([]string, error) {
	if against == "" || !isRegularFile(c.Path) {
		return nil, nil
	}
	raw, err := os.ReadFile(c.Path)
	if err != nil {
		return nil, err
	}
	newBody := string(raw)
	oldBody, err := GitContractText(root, against, c.Path)
	if err != nil {
		return nil, err
	}
	if oldBody == newBody {
		return nil, nil
	}
	prefix := c.Slug
	if prefix == "" {
		prefix = c.Path
	}
	oldSeams := make(map[string]struct{})
	if oldBody != "" {
		old := ParseContractText(resolvePath(c.Path), oldBody)
		for _, s := range old.Seams {
			oldSeams[s] = struct{}{}
		}
	}
	var errs []string
	for _, seam := range UnclaimedSeams(c) {
		if _, ok := oldSeams[seam]; !ok {
			errs = append(errs, fmt.Sprintf("%s: Seams entry %s is not anchored by any FT/PBT row", prefix, seam))
		}
	}
	return dedupeStrings(errs), nil
}

func VerifyMixedContractCodeDelivery(root string, c Contract, against string) ([]string, error) {
	if against == "" || !isRegularFile(c.Path) {
		return nil, nil
	}
	raw, err := os.ReadFile(c.Path)
	if err != nil {
		return nil, err
	}
	newBody := string(raw)
	oldBody, err := GitContractText(root, against, c.Path)
	if err != nil {
		return nil, err
	}
	prefix := c.Slug
	if prefix == "" {
		prefix = c.Path
	}
	if oldBody == "" {
		var errs []string
		for _, t := range c.Tests {
			if strings.HasPrefix(t.Identity, "PBT-") && pyTrimSpace(t.Hold) == "" {
				errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not empty PBT Hold on %s; use a standalone Design Amendment MR", prefix, t.Identity))
			}
		}
		return errs, nil
	}
	if oldBody == newBody {
		return nil, nil
	}
	oldContract := ParseContractText(resolvePath(c.Path), oldBody)
	var errs []string
	oldClasses := SeamClasses(oldContract)
	newClasses := SeamClasses(c)
	for _, name := range sortedSetKeys(setDifference(oldClasses, newClasses)) {
		errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not delete base <<seam>> class %s; use a standalone Design Amendment MR", prefix, name))
	}
	oldIDs := make(map[string]struct{})
	for _, t := range oldContract.Tests {
		oldIDs[t.Identity] = struct{}{}
	}
	newIDs := make(map[string]struct{})
	for _, t := range c.Tests {
		newIDs[t.Identity] = struct{}{}
	}
	for _, id := range sortedSetKeys(setDifference(oldIDs, newIDs)) {
		errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not delete base check %s; use a standalone Design Amendment MR", prefix, id))
	}
	oldHolds := make(map[string]string)
	for _, t := range oldContract.Tests {
		if strings.HasPrefix(t.Identity, "PBT-") {
			oldHolds[t.Identity] = pyTrimSpace(t.Hold)
		}
	}
	for _, t := range c.Tests {
		if strings.HasPrefix(t.Identity, "PBT-") && pyTrimSpace(t.Hold) == "" {
			oldHold, exists := oldHolds[t.Identity]
			if !exists {
				oldHold = "new"
			}
			if oldHold != "" {
				errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not empty PBT Hold on %s; use a standalone Design Amendment MR", prefix, t.Identity))
			}
		}
	}
	oldBullets := invariantBullets(oldBody)
	newBullets := invariantBullets(newBody)
	if len(newBullets) < len(oldBullets) {
		errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not drop base 不变量与禁止漂移 entries (%d -> %d); use a standalone Design Amendment MR", prefix, len(oldBullets), len(newBullets)))
	} else {
		newSet := make(map[string]struct{}, len(newBullets))
		for _, b := range newBullets {
			newSet[b] = struct{}{}
		}
		missing := false
		for _, b := range oldBullets {
			if _, ok := newSet[b]; !ok {
				missing = true
				break
			}
		}
		if missing {
			errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not replace or delete base 不变量与禁止漂移 entries; use a standalone Design Amendment MR", prefix))
		}
	}
	return dedupeStrings(errs), nil
}

func VerifyDesign(root string, paths []string, opts DesignOptions) ([]string, error) {
	index, err := ReferenceIndex(root)
	if err != nil {
		return nil, err
	}
	stories, err := StoryIndex(root)
	if err != nil {
		return nil, err
	}
	modules, err := ModulePages(root)
	if err != nil {
		return nil, err
	}
	prefixes, err := CarrierPrefixes(root)
	if err != nil {
		return nil, err
	}
	seamNames := make(map[string]map[string]struct{}, len(modules))
	for module := range modules {
		names, err := ModuleSeamNames(root, module)
		if err != nil {
			return nil, err
		}
		seamNames[module] = names
	}
	claims := opts.Claims
	if claims == nil {
		cl, _, err := ClaimsAndDiagnostics(root)
		if err != nil {
			return nil, err
		}
		claims = cl
	}
	contractRootAbs := resolvePath(filepath.Join(root, filepath.FromSlash(ContractRoot)))
	var errs []string
	for _, p := range paths {
		if !isRelativeTo(resolvePath(p), contractRootAbs) || !isRegularFile(p) {
			errs = append(errs, fmt.Sprintf("%s: contract must exist below %s", p, ContractRoot))
			continue
		}
		c, err := ParseContract(p)
		if err != nil {
			return nil, err
		}
		subErrs, err := VerifyContract(root, c, VerifyOptions{
			Index: index, Claims: claims, Stories: &stories, Modules: modules, Prefixes: prefixes, SeamNames: seamNames,
		})
		if err != nil {
			return nil, err
		}
		errs = append(errs, subErrs...)
		if opts.Against != "" {
			hyg, err := VerifyAuthoredContractHygiene(root, c, opts.Against)
			if err != nil {
				return nil, err
			}
			errs = append(errs, hyg...)
		}
	}
	return errs, nil
}

func OrphanAcceptanceViolations(root string) ([]string, error) {
	paths, err := globContractFiles(root)
	if err != nil {
		return nil, err
	}
	covered := make(map[string]struct{})
	for _, p := range paths {
		c, err := ParseContract(p)
		if err != nil {
			return nil, err
		}
		for ac := range ProvedAcceptances(c) {
			covered[ac] = struct{}{}
		}
	}
	stories, err := StoryIndex(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, anchor := range sortedSetKeys(setDifference(stories.Acceptances, covered)) {
		out = append(out, fmt.Sprintf("%s: no Contract FT/PBT row proves this User Story acceptance", anchor))
	}
	return out, nil
}

func SliceCoverageViolations(root string, _ []string) ([]string, error) {
	stories, err := StoryIndex(root)
	if err != nil {
		return nil, err
	}
	kinds := make(map[string]map[string]struct{})
	all, err := globContractFiles(root)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		c, err := ParseContract(p)
		if err != nil {
			return nil, err
		}
		for _, test := range c.Tests {
			if !test.Canonical || strings.Contains(test.Assertion, "design_blocked") || strings.Contains(test.Hold, "design_blocked") {
				continue
			}
			anchors := ACReferences(test.Anchors)
			for ex := range ExampleReferences(test.Anchors) {
				anchors[ex] = struct{}{}
			}
			for anchor := range anchors {
				if kinds[anchor] == nil {
					kinds[anchor] = make(map[string]struct{})
				}
				kind, _, _ := strings.Cut(test.Identity, "-")
				kinds[anchor][kind] = struct{}{}
			}
		}
	}
	var errs []string
	for _, story := range sortedMapKeys(stories.PathStories) {
		acs := stories.PathStories[story]
		anyKind := false
		for ac := range acs {
			if len(kinds[ac]) > 0 {
				anyKind = true
				break
			}
		}
		if !anyKind {
			errs = append(errs, fmt.Sprintf("Path US %s has no FT or PBT row in any Contract", story))
		}
	}
	for _, anchor := range sortedSetKeys(stories.RuleAcceptances) {
		if len(kinds[anchor]) == 0 {
			errs = append(errs, fmt.Sprintf("Rule US %s has no FT or PBT row in any Contract", anchor))
		}
	}
	for _, example := range sortedMapKeys(stories.Examples) {
		if _, ok := kinds[example]; !ok {
			errs = append(errs, fmt.Sprintf("%s is not cited by any Contract ledger row", example))
		}
	}
	return errs, nil
}

func setDifference(a, b map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range a {
		if _, ok := b[k]; !ok {
			out[k] = struct{}{}
		}
	}
	return out
}

func setIntersection(a, b map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}

func sortedMapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func countsSet(counts map[string]int) map[string]struct{} {
	out := make(map[string]struct{}, len(counts))
	for k := range counts {
		out[k] = struct{}{}
	}
	return out
}

func sortedStringsOf(items []string) []string {
	out := slices.Clone(items)
	sort.Strings(out)
	return out
}
