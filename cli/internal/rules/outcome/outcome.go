package outcome

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

const (
	missionRelPath          = "docs/MISSION.md"
	outcomeRelDir           = "docs/outcome"
	journeyRelDir           = "docs/user-journey"
	journeyBasicInfoSection = "## 1. 基本信息"
	journeyFlowSection      = "## 3. 业务流程图与决策点"
	journeyAlignmentSection = "## 4. Outcome 对齐"
)

var (
	outcomeRequiredSections = []string{
		"## 1. 谁",
		"## 2. 当前怎样",
		"## 3. 目标怎样",
		"## 4. 如何计算",
		"## 5. 何时达标",
		"## 6. 绝不能牺牲什么",
	}
	journeyRequiredSections = []string{
		journeyBasicInfoSection,
		"## 2. 旅程边界",
		journeyFlowSection,
		journeyAlignmentSection,
	}
	expectedNodeTableHeaders = []string{"节点", "类型", "说明"}

	outcomeFileRe = regexp.MustCompile(`^(OC-` + pyre.DigitClass + `{4})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	journeyFileRe = regexp.MustCompile(`^(` + pyre.DigitClass + `{2})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)

	outcomeIDRe    = regexp.MustCompile(`OC-` + pyre.DigitClass + `{4}`)
	rawOutcomeIDRe = regexp.MustCompile(`OC-` + pyre.DigitClass + `+`)
	journeyIDRe    = regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}`)
	journeyNodeRe  = regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}\.[SD]` + pyre.DigitClass + `{2}`)
	rawNodeRe      = regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}\.[A-Z]` + pyre.DigitClass + `+`)
	fullNodeRe     = regexp.MustCompile(`^UJ-` + pyre.DigitClass + `{2}\.[SD]` + pyre.DigitClass + `{2}$`)

	outcomeHeadingRe = regexp.MustCompile(`\A# (OC-` + pyre.DigitClass + `{4}):` + pyre.SpaceClass + `*[^` + pyre.SpaceChars + `]`)
	journeyHeadingRe = regexp.MustCompile(`\A# (UJ-` + pyre.DigitClass + `{2}):` + pyre.SpaceClass + `*[^` + pyre.SpaceChars + `]`)

	outcomeDownstreamRe = regexp.MustCompile(`(?:UJ-` + pyre.DigitClass + `{2}|US-` + pyre.DigitClass + `{4})`)
	journeyDownstreamRe = regexp.MustCompile(`US-` + pyre.DigitClass + `{4}`)
	missionDownstreamRe = regexp.MustCompile(`(?:OC-` + pyre.DigitClass + `{4}|UJ-` + pyre.DigitClass + `{2}|US-` + pyre.DigitClass + `{4})`)

	directMissionLinkRe = regexp.MustCompile(`\]\((?:\.\./)+MISSION\.md[)#?]`)

	mermaidFlowchartTDRe = regexp.MustCompile(`\A` + pyre.SpaceClass + `*flowchart` + pyre.SpaceClass + `+TD`)
	mermaidStepRe        = regexp.MustCompile(pyre.WordClass + `+\["?(UJ-` + pyre.DigitClass + `{2}\.S` + pyre.DigitClass + `{2})`)
	mermaidDecisionRe    = regexp.MustCompile(`(` + pyre.WordClass + `+)\{"?(UJ-` + pyre.DigitClass + `{2}\.D` + pyre.DigitClass + `{2})`)

	lineRefBacktickFileRe = regexp.MustCompile("`[^`\\n]*\\.(?:go|rs|ts|tsx|py|proto|md)(?::|,)" + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?[^` + "`\\n]*`")
	lineRefBacktickLineRe = regexp.MustCompile("`:" + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?` + "`")
	lineRefPlainColonRe   = regexp.MustCompile(`[\p{L}\p{N}_./-]+\.(?:go|rs|ts|tsx|py|proto|md):` + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?`)
	lineRefRelPathRe      = regexp.MustCompile(`(?:[\p{L}\p{N}_.-]+/)+[\p{L}\p{N}_.-]+\.(?:go|rs|ts|tsx|py|proto)`)

	l3PathRe = regexp.MustCompile(
		`(?:^|[` + "`(" + pyre.SpaceChars + `])(?:\.\.?/)?(?:docs/)?(?:domain|data-flow|architecture)(?:/|[` + "`" + `),;` + pyre.SpaceChars + `])` +
			`|\]\([^\n)]*(?:domain|data-flow|architecture)(?:/|%23)[^\n)]*\)`,
	)
)

type docEntry struct {
	rel string
	doc *mdmodel.Doc
}

type nodeRow struct {
	node string
	kind string
	line int
}

type malformedItem struct {
	msg  string
	line int
}

type lineRefMatcher struct {
	sourceRootPathRe *regexp.Regexp
}

func newLineRefMatcher(sourceRoots []string) lineRefMatcher {
	seen := make(map[string]struct{}, len(sourceRoots))
	cleaned := make([]string, 0, len(sourceRoots))
	for _, item := range sourceRoots {
		c := strings.Trim(strings.TrimSpace(item), "/")
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		cleaned = append(cleaned, c)
	}
	if len(cleaned) == 0 {
		return lineRefMatcher{}
	}
	sort.SliceStable(cleaned, func(i, j int) bool {
		return len(cleaned[i]) > len(cleaned[j])
	})
	escaped := make([]string, len(cleaned))
	for i, c := range cleaned {
		escaped[i] = regexp.QuoteMeta(c)
	}
	pattern := `(?:` + strings.Join(escaped, "|") + `)/[^` + pyre.SpaceChars + "`" + `),;]+\.(?:go|rs|ts|tsx|py|proto)`
	return lineRefMatcher{
		sourceRootPathRe: regexp.MustCompile(pattern),
	}
}

func (m lineRefMatcher) Match(text string) bool {
	if lineRefBacktickFileRe.MatchString(text) || lineRefBacktickLineRe.MatchString(text) {
		return true
	}
	if hasPlainLineRef(text) {
		return true
	}
	if pyre.FindSubmatchIndex(lineRefRelPathRe, text, true, true) != nil {
		return true
	}
	if m.sourceRootPathRe != nil && pyre.FindSubmatchIndex(m.sourceRootPathRe, text, true, true) != nil {
		return true
	}
	return false
}

func hasPlainLineRef(text string) bool {
	offset := 0
	for offset <= len(text) {
		loc := lineRefPlainColonRe.FindStringIndex(text[offset:])
		if loc == nil {
			return false
		}
		start := offset + loc[0]
		end := offset + loc[1]
		leftOK := start == 0
		if !leftOK {
			prev, _ := utf8.DecodeLastRuneInString(text[:start])
			leftOK = pyre.IsSpace(prev) || prev == '`' || prev == '('
		}
		rightOK := end == len(text)
		if !rightOK {
			next, _ := utf8.DecodeRuneInString(text[end:])
			rightOK = pyre.IsSpace(next) || next == '`' || next == ')' || next == ',' || next == ';' || next == '.'
		}
		if leftOK && rightOK {
			return true
		}
		if start == len(text) {
			return false
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		if size <= 0 {
			size = 1
		}
		offset = start + size
	}
	return false
}

func Verify(repoRoot string, cfg config.Config, _ string) ([]report.Violation, error) {
	var violations []report.Violation
	add := func(rule, file string, line int, msg string) {
		violations = append(violations, report.Violation{
			Rule: rule,
			File: file,
			Line: line,
			Msg:  msg,
		})
	}

	lineRefs := newLineRefMatcher(cfg.SourceRoots)

	missionPath := filepath.Join(repoRoot, filepath.FromSlash(missionRelPath))
	if _, err := os.Stat(missionPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			add("mission.missing", missionRelPath, 0, missionRelPath+" is missing")
		} else {
			return nil, fmt.Errorf("stat %s: %w", missionRelPath, err)
		}
	} else {
		missionDoc, err := mdmodel.ParseFile(missionPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", missionRelPath, err)
		}
		missionText := string(missionDoc.Source)
		if id, offset, ok := pyre.FindFirstString(missionDownstreamRe, missionText, true, true); ok {
			add("mission.downstream-id", missionRelPath, missionDoc.LineAt(offset), fmt.Sprintf("Mission must not reference downstream ID %s", id))
		}
		if lineRefs.Match(missionText) || l3PathRe.MatchString(missionText) {
			add("mission.forbidden-ref", missionRelPath, 0, "Mission must not reference code paths, line numbers, or L3 paths")
		}
	}

	outcomes, outcomeViolations, err := collectIDDocuments(
		repoRoot,
		outcomeRelDir,
		outcomeFileRe,
		outcomeHeadingRe,
		"OC-NNNN-<lowercase-slug>.md",
		func(m []string) string { return m[1] },
	)
	if err != nil {
		return nil, err
	}
	journeys, journeyViolations, err := collectIDDocuments(
		repoRoot,
		journeyRelDir,
		journeyFileRe,
		journeyHeadingRe,
		"NN-<lowercase-slug>.md",
		func(m []string) string { return "UJ-" + m[1] },
	)
	if err != nil {
		return nil, err
	}
	violations = append(violations, outcomeViolations...)
	violations = append(violations, journeyViolations...)

	checkDuplicates(&violations, outcomes, "Outcome")
	checkDuplicates(&violations, journeys, "Journey")

	outcomeIDs := mapKeysSet(outcomes)
	journeyIDs := mapKeysSet(journeys)
	if len(outcomeIDs) == 0 {
		add("outcome.none", outcomeRelDir, 0, outcomeRelDir+" has no Outcome Contract detail pages")
	}
	if len(journeyIDs) == 0 {
		add("journey.none", journeyRelDir, 0, journeyRelDir+" has no Journey detail pages")
	}

	for _, outcomeID := range sortedKeys(outcomes) {
		for _, entry := range outcomes[outcomeID] {
			text := string(entry.doc.Source)
			validIDs := toSet(pyre.FindAllStrings(outcomeIDRe, text, true, true))
			rawIDs := toSet(pyre.FindAllStrings(rawOutcomeIDRe, text, true, true))
			for _, bad := range sortedDiff(rawIDs, validIDs) {
				add("outcome.malformed-id", entry.rel, 0, fmt.Sprintf("%s has malformed Outcome ID %s", outcomeID, bad))
			}
			checkOrderedSections(&violations, outcomeID, entry, outcomeRequiredSections)
			checkForbiddenContent(&violations, outcomeID, entry, outcomeDownstreamRe, lineRefs)
			if !directMissionLinkRe.MatchString(text) {
				add("doc.mission-link", entry.rel, 0, fmt.Sprintf("%s must link directly to Mission", outcomeID))
			}
		}
	}

	allNodes := make(map[string]struct{})
	referencedOutcomes := make(map[string]struct{})
	for _, journeyID := range sortedKeys(journeys) {
		for _, entry := range journeys[journeyID] {
			text := string(entry.doc.Source)
			checkOrderedSections(&violations, journeyID, entry, journeyRequiredSections)
			checkForbiddenContent(&violations, journeyID, entry, journeyDownstreamRe, lineRefs)
			if !directMissionLinkRe.MatchString(text) {
				add("doc.mission-link", entry.rel, 0, fmt.Sprintf("%s must link directly to Mission", journeyID))
			}
			nodes := checkJourneyFlow(&violations, journeyID, entry)
			for _, dup := range sortedIntersect(nodes, allNodes) {
				add("journey.node-duplicate-global", entry.rel, 0, fmt.Sprintf("Journey node ID is duplicated: %s", dup))
			}
			for n := range nodes {
				allNodes[n] = struct{}{}
			}
			linked := checkOutcomeAlignment(&violations, journeyID, entry, nodes, outcomeIDs)
			for oid := range linked {
				referencedOutcomes[oid] = struct{}{}
			}
		}
	}

	for _, outcomeID := range sortedDiff(outcomeIDs, referencedOutcomes) {
		add("outcome.unreferenced", outcomeRelDir, 0, fmt.Sprintf("%s must be referenced by at least one Journey", outcomeID))
	}

	if err := checkReadmeIndex(&violations, repoRoot, path.Join(outcomeRelDir, "README.md"), outcomeIDs, outcomeIDRe); err != nil {
		return nil, err
	}
	if err := checkReadmeIndex(&violations, repoRoot, path.Join(journeyRelDir, "README.md"), journeyIDs, journeyIDRe); err != nil {
		return nil, err
	}

	return violations, nil
}

func collectIDDocuments(
	repoRoot, base string,
	filenameRe, headingRe *regexp.Regexp,
	expected string,
	idFromFilename func([]string) string,
) (map[string][]docEntry, []report.Violation, error) {
	docs := make(map[string][]docEntry)
	docsDir := filepath.Join(repoRoot, filepath.FromSlash(base))
	if _, err := os.Stat(docsDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return docs, []report.Violation{{
				Rule: "layer.dir-missing",
				File: base,
				Msg:  base + " directory is missing",
			}}, nil
		}
		return nil, nil, fmt.Errorf("stat %s: %w", base, err)
	}

	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("readdir %s: %w", base, err)
	}

	var violations []report.Violation
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		rel := path.Join(base, name)
		fnMatch := filenameRe.FindStringSubmatch(name)
		if fnMatch == nil {
			violations = append(violations, report.Violation{
				Rule: "doc.invalid-filename",
				File: rel,
				Msg:  fmt.Sprintf("%s has invalid filename; expected pattern: %s", rel, expected),
			})
		}

		doc, err := mdmodel.ParseFile(filepath.Join(docsDir, name))
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", rel, err)
		}
		doc.Path = rel

		headingMatch := headingRe.FindStringSubmatch(string(doc.Source))
		if headingMatch == nil {
			expectedID := "the document ID"
			if fnMatch != nil {
				expectedID = idFromFilename(fnMatch)
			}
			violations = append(violations, report.Violation{
				Rule: "doc.malformed-h1",
				File: rel,
				Line: 1,
				Msg:  fmt.Sprintf("%s missing or malformed H1; expected `# %s: ...`", rel, expectedID),
			})
			continue
		}

		docID := headingMatch[1]
		if fnMatch != nil {
			docID = idFromFilename(fnMatch)
			if headingMatch[1] != docID {
				violations = append(violations, report.Violation{
					Rule: "doc.h1-id-mismatch",
					File: rel,
					Line: 1,
					Msg:  fmt.Sprintf("%s H1 must use %s", rel, docID),
				})
			}
		}

		docs[docID] = append(docs[docID], docEntry{rel: rel, doc: doc})
	}
	return docs, violations, nil
}

func checkDuplicates(violations *[]report.Violation, docs map[string][]docEntry, label string) {
	for _, docID := range sortedKeys(docs) {
		entries := docs[docID]
		if len(entries) <= 1 {
			continue
		}
		paths := make([]string, len(entries))
		for i, e := range entries {
			paths[i] = e.rel
		}
		*violations = append(*violations, report.Violation{
			Rule: "doc.duplicate-id",
			File: entries[0].rel,
			Msg:  fmt.Sprintf("Duplicate %s ID %s: %s", label, docID, strings.Join(paths, ", ")),
		})
	}
}

func checkOrderedSections(violations *[]report.Violation, docID string, entry docEntry, required []string) {
	positions := make([]int, 0, len(required))
	for _, sec := range required {
		matches := entry.doc.FindSections(sec)
		if len(matches) == 0 {
			*violations = append(*violations, report.Violation{
				Rule: "section.missing",
				File: entry.rel,
				Msg:  fmt.Sprintf("%s must include %s", docID, sec),
			})
			continue
		}
		if len(matches) > 1 {
			*violations = append(*violations, report.Violation{
				Rule: "section.duplicate",
				File: entry.rel,
				Line: matches[1].Line,
				Msg:  fmt.Sprintf("%s must define %s only once", docID, sec),
			})
		}
		positions = append(positions, matches[0].HeadingStart)
		if strings.TrimSpace(string(entry.doc.SectionBody(matches[0]))) == "" {
			*violations = append(*violations, report.Violation{
				Rule: "section.empty",
				File: entry.rel,
				Line: matches[0].Line,
				Msg:  fmt.Sprintf("%s section %s must not be empty", docID, sec),
			})
		}
	}
	if !slices.IsSorted(positions) {
		*violations = append(*violations, report.Violation{
			Rule: "section.order",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s required sections must be in order", docID),
		})
	}
}

func checkForbiddenContent(
	violations *[]report.Violation,
	docID string,
	entry docEntry,
	downstreamRe *regexp.Regexp,
	lineRefs lineRefMatcher,
) {
	text := string(entry.doc.Source)
	if id, offset, ok := pyre.FindFirstString(downstreamRe, text, true, true); ok {
		*violations = append(*violations, report.Violation{
			Rule: "doc.downstream-id",
			File: entry.rel,
			Line: entry.doc.LineAt(offset),
			Msg:  fmt.Sprintf("%s must not reference downstream ID %s", docID, id),
		})
	}
	if lineRefs.Match(text) {
		*violations = append(*violations, report.Violation{
			Rule: "doc.line-ref",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s must not reference code paths or line numbers", docID),
		})
	}
	if l3PathRe.MatchString(text) {
		*violations = append(*violations, report.Violation{
			Rule: "doc.l3-path",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s must not reference L3 paths", docID),
		})
	}
}

func journeyNodeTable(doc *mdmodel.Doc) ([]nodeRow, []malformedItem) {
	flowSecs := doc.FindSections(journeyFlowSection)
	if len(flowSecs) == 0 {
		return nil, []malformedItem{{msg: "missing `| 节点 | 类型 | 说明 |` header"}}
	}
	flowSec := flowSecs[0]
	foundHeader := false
	var rows []nodeRow
	var malformed []malformedItem
	for lineStart := flowSec.BodyStart; lineStart < flowSec.BodyEnd; {
		lineEnd := flowSec.BodyEnd
		next := flowSec.BodyEnd
		if idx := bytes.IndexByte(doc.Source[lineStart:flowSec.BodyEnd], '\n'); idx >= 0 {
			lineEnd = lineStart + idx
			next = lineEnd + 1
		}
		raw := doc.Source[lineStart:lineEnd]
		if len(raw) == 0 || raw[0] != '|' || doc.InCodeBlock(lineStart) {
			lineStart = next
			continue
		}
		rawLine := string(raw)
		cells := mdmodel.SplitTableCells(rawLine, true)
		if slices.Equal(cells, expectedNodeTableHeaders) {
			foundHeader = true
		}
		first := ""
		if len(cells) > 0 {
			first = strings.Trim(cells[0], "`")
		}
		line := doc.LineAt(lineStart)
		if first == "节点" || mdmodel.IsSeparatorCell(first) {
			if len(cells) != 3 {
				malformed = append(malformed, malformedItem{msg: rawLine, line: line})
			}
			lineStart = next
			continue
		}
		if !fullNodeRe.MatchString(first) || len(cells) != 3 || cells[2] == "" {
			item := first
			if item == "" {
				item = rawLine
			}
			malformed = append(malformed, malformedItem{msg: item, line: line})
			lineStart = next
			continue
		}
		rows = append(rows, nodeRow{node: first, kind: strings.Trim(cells[1], "`"), line: line})
		lineStart = next
	}
	if !foundHeader {
		return nil, []malformedItem{{msg: "missing `| 节点 | 类型 | 说明 |` header", line: flowSec.Line}}
	}
	return rows, malformed
}

func checkMermaidFlow(violations *[]report.Violation, journeyID string, entry docEntry, nodeSet map[string]struct{}) {
	var diagrams []mdmodel.CodeBlock
	flowSecs := entry.doc.FindSections(journeyFlowSection)
	if len(flowSecs) > 0 {
		for _, cb := range entry.doc.CodeBlocksInSection(flowSecs[0]) {
			if strings.TrimSpace(cb.Info) == "mermaid" {
				diagrams = append(diagrams, cb)
			}
		}
	}
	if len(diagrams) != 1 {
		*violations = append(*violations, report.Violation{
			Rule: "journey.mermaid-count",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s must include exactly one Mermaid flowchart in %s", journeyID, journeyFlowSection),
		})
		return
	}

	diagramBlock := diagrams[0]
	diagram := diagramBlock.Body
	loc := mermaidFlowchartTDRe.FindStringIndex(diagram)
	if loc == nil || !pyre.HasWordBoundary(diagram, loc[1]) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.mermaid-direction",
			File: entry.rel,
			Line: diagramBlock.Line,
			Msg:  fmt.Sprintf("%s Mermaid must be flowchart TD", journeyID),
		})
	}

	type decisionVar struct {
		varName string
		node    string
	}
	var decisionVars []decisionVar
	drawn := make(map[string]struct{})

	for _, match := range pyre.FindAllSubmatchIndex(mermaidDecisionRe, diagram, true, true) {
		v := diagram[match[2]:match[3]]
		node := diagram[match[4]:match[5]]
		decisionVars = append(decisionVars, decisionVar{varName: v, node: node})
		drawn[node] = struct{}{}
	}
	for _, match := range pyre.FindAllSubmatchIndex(mermaidStepRe, diagram, true, true) {
		drawn[diagram[match[2]:match[3]]] = struct{}{}
	}

	for _, dv := range decisionVars {
		branchRe := regexp.MustCompile(regexp.QuoteMeta(dv.varName) + `(?:\{[^}]*\})?` + pyre.SpaceClass + `*(?:--|==|-\.)`)
		if len(pyre.FindAllSubmatchIndex(branchRe, diagram, true, false)) < 2 {
			*violations = append(*violations, report.Violation{
				Rule: "journey.decision-branches",
				File: entry.rel,
				Line: diagramBlock.Line,
				Msg:  fmt.Sprintf("%s decision node %s must have at least 2 outgoing branches in Mermaid flowchart", journeyID, dv.node),
			})
		}
	}

	allDiagramNodes := toSet(pyre.FindAllStrings(journeyNodeRe, diagram, true, true))
	for _, node := range sortedDiff(allDiagramNodes, drawn) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.mermaid-shape",
			File: entry.rel,
			Line: diagramBlock.Line,
			Msg:  fmt.Sprintf("%s Mermaid node %s must use [..] for steps and {..} for decisions", journeyID, node),
		})
	}
	for _, node := range sortedDiff(drawn, nodeSet) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.mermaid-missing-table",
			File: entry.rel,
			Line: diagramBlock.Line,
			Msg:  fmt.Sprintf("%s Mermaid node %s is missing from the node table", journeyID, node),
		})
	}
	for _, node := range sortedDiff(nodeSet, drawn) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.table-missing-mermaid",
			File: entry.rel,
			Line: diagramBlock.Line,
			Msg:  fmt.Sprintf("%s node %s is missing from the Mermaid flowchart", journeyID, node),
		})
	}
}

func checkJourneyFlow(violations *[]report.Violation, journeyID string, entry docEntry) map[string]struct{} {
	rows, malformed := journeyNodeTable(entry.doc)
	for _, item := range malformed {
		*violations = append(*violations, report.Violation{
			Rule: "journey.node-table-malformed",
			File: entry.rel,
			Line: item.line,
			Msg:  fmt.Sprintf("%s node table has malformed row %s", journeyID, item.msg),
		})
	}

	counts := make(map[string]int, len(rows))
	for _, r := range rows {
		counts[r.node]++
	}
	var dupNodes []string
	for node, n := range counts {
		if n > 1 {
			dupNodes = append(dupNodes, node)
		}
	}
	sort.Strings(dupNodes)
	for _, node := range dupNodes {
		*violations = append(*violations, report.Violation{
			Rule: "journey.node-duplicate-in-table",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s node table defines %s more than once", journeyID, node),
		})
	}

	hasStep := false
	prefix := journeyID + "."
	nodeSet := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		nodeSet[r.node] = struct{}{}
		if strings.Contains(r.node, ".S") {
			hasStep = true
		}
		if !strings.HasPrefix(r.node, prefix) {
			*violations = append(*violations, report.Violation{
				Rule: "journey.node-foreign",
				File: entry.rel,
				Line: r.line,
				Msg:  fmt.Sprintf("%s must belong to %s", r.node, journeyID),
			})
		}
		expected := "decision"
		if dot := strings.IndexByte(r.node, '.'); dot >= 0 && dot+1 < len(r.node) && r.node[dot+1] == 'S' {
			expected = "step"
		}
		if r.kind != expected {
			*violations = append(*violations, report.Violation{
				Rule: "journey.node-wrong-type",
				File: entry.rel,
				Line: r.line,
				Msg:  fmt.Sprintf("%s node %s type must be %s", journeyID, r.node, expected),
			})
		}
	}

	if !hasStep {
		*violations = append(*violations, report.Violation{
			Rule: "journey.no-step-node",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s must define at least one step node", journeyID),
		})
	}

	text := string(entry.doc.Source)
	validNodes := toSet(pyre.FindAllStrings(journeyNodeRe, text, true, true))
	rawNodes := toSet(pyre.FindAllStrings(rawNodeRe, text, true, true))
	for _, raw := range sortedDiff(rawNodes, validNodes) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.malformed-node-id",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s has malformed Journey node ID %s", journeyID, raw),
		})
	}

	checkMermaidFlow(violations, journeyID, entry, nodeSet)
	return nodeSet
}

func journeyNodeOutcomes(doc *mdmodel.Doc) map[string]map[string]struct{} {
	result := make(map[string]map[string]struct{})
	secs := doc.FindSections(journeyAlignmentSection)
	if len(secs) == 0 {
		return result
	}
	sec := secs[0]
	body := doc.SectionBody(sec)
	offset := sec.BodyStart
	for len(body) > 0 {
		nl := strings.IndexByte(string(body), '\n')
		var lineBytes []byte
		var next int
		if nl < 0 {
			lineBytes = body
			next = len(body)
		} else {
			lineBytes = body[:nl]
			next = nl + 1
		}
		if !doc.InCodeBlock(offset) {
			line := string(lineBytes)
			if strings.HasPrefix(line, "|") && strings.Contains(line, "UJ-") {
				oids := pyre.FindAllStrings(outcomeIDRe, line, true, true)
				for _, node := range pyre.FindAllStrings(journeyNodeRe, line, true, true) {
					set, ok := result[node]
					if !ok {
						set = make(map[string]struct{})
						result[node] = set
					}
					for _, oid := range oids {
						set[oid] = struct{}{}
					}
				}
			}
		}
		offset += next
		body = body[next:]
	}
	return result
}

func checkOutcomeAlignment(
	violations *[]report.Violation,
	journeyID string,
	entry docEntry,
	nodes map[string]struct{},
	outcomeIDs map[string]struct{},
) map[string]struct{} {
	var basicBody string
	if secs := entry.doc.FindSections(journeyBasicInfoSection); len(secs) > 0 {
		basicBody = string(entry.doc.SectionBody(secs[0]))
	}
	linkedOutcomes := toSet(pyre.FindAllStrings(outcomeIDRe, basicBody, true, true))
	if len(linkedOutcomes) == 0 {
		*violations = append(*violations, report.Violation{
			Rule: "journey.no-linked-outcome",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s must link at least one Outcome", journeyID),
		})
	}
	for _, oid := range sortedDiff(linkedOutcomes, outcomeIDs) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.missing-outcome",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s references missing Outcome %s", journeyID, oid),
		})
	}

	mapped := journeyNodeOutcomes(entry.doc)
	mappedOutcomes := make(map[string]struct{})
	mappedNodesWithOutcome := make(map[string]struct{})

	mappedKeys := make([]string, 0, len(mapped))
	for node := range mapped {
		mappedKeys = append(mappedKeys, node)
	}
	sort.Strings(mappedKeys)

	for _, node := range mappedKeys {
		oids := mapped[node]
		if len(oids) > 0 {
			mappedNodesWithOutcome[node] = struct{}{}
		}
		for oid := range oids {
			mappedOutcomes[oid] = struct{}{}
		}
		if _, ok := nodes[node]; !ok {
			*violations = append(*violations, report.Violation{
				Rule: "journey.alignment-undefined-node",
				File: entry.rel,
				Msg:  fmt.Sprintf("%s Outcome alignment references undefined node %s", journeyID, node),
			})
		}
		for _, oid := range sortedDiff(oids, outcomeIDs) {
			*violations = append(*violations, report.Violation{
				Rule: "journey.alignment-missing-outcome",
				File: entry.rel,
				Msg:  fmt.Sprintf("%s node %s references missing Outcome %s", journeyID, node, oid),
			})
		}
		for _, oid := range sortedDiff(oids, linkedOutcomes) {
			*violations = append(*violations, report.Violation{
				Rule: "journey.alignment-undeclared-outcome",
				File: entry.rel,
				Msg:  fmt.Sprintf("%s node %s references Outcome %s not declared in basic information", journeyID, node, oid),
			})
		}
	}

	for _, oid := range sortedDiff(linkedOutcomes, mappedOutcomes) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.outcome-unmapped",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s declared Outcome %s is not mapped to a Journey node", journeyID, oid),
		})
	}
	for _, node := range sortedDiff(nodes, mappedNodesWithOutcome) {
		*violations = append(*violations, report.Violation{
			Rule: "journey.node-unmapped",
			File: entry.rel,
			Msg:  fmt.Sprintf("%s must map at least one Outcome", node),
		})
	}
	return linkedOutcomes
}

func checkReadmeIndex(
	violations *[]report.Violation,
	repoRoot, rel string,
	ids map[string]struct{},
	pattern *regexp.Regexp,
) error {
	fullPath := filepath.Join(repoRoot, filepath.FromSlash(rel))
	if _, err := os.Stat(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			*violations = append(*violations, report.Violation{
				Rule: "readme.missing",
				File: rel,
				Msg:  rel + " is missing",
			})
			return nil
		}
		return fmt.Errorf("stat %s: %w", rel, err)
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	indexed := toSet(pyre.FindAllStrings(pattern, string(data), true, true))
	if !setsEqual(indexed, ids) {
		*violations = append(*violations, report.Violation{
			Rule: "readme.index-drift",
			File: rel,
			Msg: fmt.Sprintf(
				"%s index differs: expected=%s; actual=%s",
				rel,
				formatPyStringList(sortedSet(ids)),
				formatPyStringList(sortedSet(indexed)),
			),
		})
	}
	return nil
}

func formatPyStringList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, s := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('\'')
		b.WriteString(strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `'`, `\'`))
		b.WriteByte('\'')
	}
	b.WriteByte(']')
	return b.String()
}

func toSet(items []string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, s := range items {
		set[s] = struct{}{}
	}
	return set
}

func mapKeysSet[V any](m map[string]V) map[string]struct{} {
	set := make(map[string]struct{}, len(m))
	for k := range m {
		set[k] = struct{}{}
	}
	return set
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedSet(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedDiff(a, b map[string]struct{}) []string {
	var out []string
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func sortedIntersect(a, b map[string]struct{}) []string {
	var out []string
	for k := range a {
		if _, ok := b[k]; ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func setsEqual(a, b map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}
