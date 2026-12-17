package story

import (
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
	journeyRelDir       = "docs/user-journey"
	outcomeRelDir       = "docs/outcome"
	storyRelDir         = "docs/user-story"
	cardSection         = "## 1. C1 Card"
	anchorSection       = "## 2. 旅程锚点与切分类型"
	confirmationSection = "## 3. C3 Confirmation"
	journeyFlowSection  = "## 3. 业务流程图与决策点"
)

var (
	storyRequiredSections = []string{
		cardSection,
		anchorSection,
		confirmationSection,
	}
	expectedAnchorHeaders = []string{"切分类型", "锚点"}
	expectedACHeaders     = []string{"AC ID", "规则名", "前置条件", "触发", "系统响应"}

	storyFileRe         = regexp.MustCompile(`^(US-` + pyre.DigitClass + `{4})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	storyHeadingRe      = regexp.MustCompile(`\A# (US-` + pyre.DigitClass + `{4}):` + pyre.SpaceClass + `*[^` + pyre.SpaceChars + `]`)
	journeyFilePrefixRe = regexp.MustCompile(`\A(` + pyre.DigitClass + `{2})-`)

	journeyIDRe       = regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}`)
	journeyNodeRe     = regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}\.[SD]` + pyre.DigitClass + `{2}`)
	decisionRe        = regexp.MustCompile(`UJ-` + pyre.DigitClass + `{2}\.D` + pyre.DigitClass + `{2}`)
	fullDecisionRe    = regexp.MustCompile(`^UJ-` + pyre.DigitClass + `{2}\.D` + pyre.DigitClass + `{2}$`)
	decisionMentionRe = regexp.MustCompile(`@(UJ-` + pyre.DigitClass + `{2}\.D` + pyre.DigitClass + `{2})`)
	outcomeIDRe       = regexp.MustCompile(`OC-` + pyre.DigitClass + `{4}`)
	rawOutcomeIDRe    = regexp.MustCompile(`OC-` + pyre.DigitClass + `+`)
	storyIDRe         = regexp.MustCompile(`US-` + pyre.DigitClass + `{4}`)
	acIDRe            = regexp.MustCompile(`AC-` + pyre.DigitClass + `{2}`)
	acCellRe          = regexp.MustCompile("^`?(AC-" + pyre.DigitClass + "{2})`?$")
	exCellRe          = regexp.MustCompile("^`?(EX-" + pyre.DigitClass + "{2})`?$")

	testSymbolRes = []*regexp.Regexp{
		regexp.MustCompile(pyre.WordClass + `+_test\.go`),
		regexp.MustCompile(`Test[A-Z]` + pyre.WordClass + `*`),
		regexp.MustCompile(`(?:pytest|unittest|gotestsum|go test)`),
		regexp.MustCompile(`(?:FT|E2E|PBT)-` + pyre.DigitClass + `{2}`),
	}

	processStateWordRe  = regexp.MustCompile(`(?:Assignee|Sprint|Milestone|Epic|Story Points?|evidence_refs)`)
	processStatePlainRe = regexp.MustCompile(
		`(?m)(?:估点|完成率|评审记录|会议纪要)` +
			`|(?:^` + pyre.SpaceClass + `*(?:[-*]` + pyre.SpaceClass + `*)?(?:\*\*)?(?:Story` + pyre.SpaceClass + `*)?(?:优先级|截止日期)(?:\*\*)?` + pyre.SpaceClass + `*[:：]` +
			`|\|` + pyre.SpaceClass + `*(?:优先级|截止日期)` + pyre.SpaceClass + `*\|)`,
	)

	multiCaseRe = regexp.MustCompile(`[（(]1[)）]|①`)

	lineRefBacktickFileRe = regexp.MustCompile("`[^`\\n]*\\.(?:go|rs|ts|tsx|py|proto|md)(?::|,)" + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?[^` + "`\\n]*`")
	lineRefBacktickLineRe = regexp.MustCompile("`:" + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?` + "`")
	lineRefPlainColonRe   = regexp.MustCompile(`[\p{L}\p{N}_./-]+\.(?:go|rs|ts|tsx|py|proto|md):` + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?`)
	lineRefRelPathRe      = regexp.MustCompile(`(?:[\p{L}\p{N}_.-]+/)+[\p{L}\p{N}_.-]+\.(?:go|rs|ts|tsx|py|proto)`)
	l3PathRe              = regexp.MustCompile(
		`(?:^|[` + "`(" + pyre.SpaceChars + `])(?:\.\.?/)?(?:docs/)?(?:domain|data-flow|architecture)(?:/|[` + "`" + `),;` + pyre.SpaceChars + `])` +
			`|\]\([^\n)]*(?:domain|data-flow|architecture)(?:/|%23)[^\n)]*\)`,
	)
)

type storyDoc struct {
	rel string
	doc *mdmodel.Doc
}

type storyAnchorSet struct {
	paths map[string]struct{}
	rules map[string]struct{}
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
	return m.sourceRootPathRe != nil && pyre.FindSubmatchIndex(m.sourceRootPathRe, text, true, true) != nil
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

func addViolation(violations *[]report.Violation, rule, file string, line int, msg string) {
	*violations = append(*violations, report.Violation{
		Rule: rule,
		File: file,
		Line: line,
		Msg:  msg,
	})
}

func Verify(repoRoot string, cfg config.Config, _ string) ([]report.Violation, error) {
	lineRefs := newLineRefMatcher(cfg.SourceRoots)

	journeys, journeyOrder, journeyViolations, err := loadJourneys(repoRoot)
	if err != nil {
		return nil, err
	}
	knownOutcomes, outcomeViolations, err := loadOutcomeIDs(repoRoot)
	if err != nil {
		return nil, err
	}
	stories, storyViolations, err := collectStories(repoRoot)
	if err != nil {
		return nil, err
	}

	var violations []report.Violation
	violations = append(violations, journeyViolations...)
	violations = append(violations, outcomeViolations...)
	violations = append(violations, storyViolations...)

	for _, storyID := range sortedKeys(stories) {
		entries := stories[storyID]
		if len(entries) <= 1 {
			continue
		}
		paths := make([]string, len(entries))
		for i, e := range entries {
			paths[i] = e.rel
		}
		addViolation(&violations, "doc.duplicate-id", entries[0].rel, 0,
			fmt.Sprintf("Duplicate User Story ID %s: %s", storyID, strings.Join(paths, ", ")))
	}

	knownDecisions := make(map[string]struct{})
	for _, decisions := range journeys {
		for d := range decisions {
			knownDecisions[d] = struct{}{}
		}
	}

	pathJourneys := make(map[string]struct{})
	coveredDecisions := make(map[string]struct{})

	for _, storyID := range sortedKeys(stories) {
		for _, entry := range stories[storyID] {
			checkSections(&violations, storyID, entry)
			checkForbiddenContent(&violations, storyID, entry, lineRefs)
			checkCardOutcomes(&violations, storyID, entry, knownOutcomes)

			anchors := checkStoryAnchors(&violations, storyID, entry, journeys, knownDecisions)
			for jid := range anchors.paths {
				pathJourneys[jid] = struct{}{}
			}

			confirmationBody := firstSectionBody(entry.doc, confirmationSection)
			confirmedDecisions := toSet(pyre.FindAllStrings(decisionRe, confirmationBody, true, true))
			for _, d := range sortedDiff(anchors.rules, confirmedDecisions) {
				addViolation(&violations, "story.rule-anchor-unreferenced", entry.rel, 0,
					fmt.Sprintf("%s Rule anchor %s must be referenced in %s", storyID, d, confirmationSection))
			}
			for d := range anchors.rules {
				if _, ok := confirmedDecisions[d]; ok {
					coveredDecisions[d] = struct{}{}
				}
			}

			definedACs, mentioned := checkACs(&violations, storyID, entry, anchors.paths, journeys, anchors.rules)
			for d := range mentioned {
				coveredDecisions[d] = struct{}{}
			}
			checkExamples(&violations, storyID, entry, definedACs, anchors.rules)
		}
	}

	for _, jid := range sortedDiff(mapKeysSet(journeys), pathJourneys) {
		addViolation(&violations, "journey.missing-path-story", storyRelDir, 0,
			fmt.Sprintf("%s has no Path User Story", jid))
	}
	for _, jid := range journeyOrder {
		for _, d := range sortedDiff(journeys[jid], coveredDecisions) {
			addViolation(&violations, "journey.uncovered-decision", storyRelDir, 0,
				fmt.Sprintf("%s is covered by neither a Rule User Story anchor nor an @%s Path AC row", d, d))
		}
	}

	if err := checkReadme(&violations, repoRoot, path.Join(storyRelDir, "README.md"), mapKeysSet(stories)); err != nil {
		return nil, err
	}
	return violations, nil
}

func loadOutcomeIDs(repoRoot string) (map[string]struct{}, []report.Violation, error) {
	docsDir := filepath.Join(repoRoot, filepath.FromSlash(outcomeRelDir))
	if _, err := os.Stat(docsDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]struct{}{}, []report.Violation{{
				Rule: "layer.dir-missing",
				File: outcomeRelDir,
				Msg:  outcomeRelDir + " directory is missing",
			}}, nil
		}
		return nil, nil, fmt.Errorf("stat %s: %w", outcomeRelDir, err)
	}
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("readdir %s: %w", outcomeRelDir, err)
	}
	ids := make(map[string]struct{})
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		if id, _, ok := pyre.FindFirstString(outcomeIDRe, name, true, true); ok {
			ids[id] = struct{}{}
		}
	}
	return ids, nil, nil
}

func loadJourneys(repoRoot string) (map[string]map[string]struct{}, []string, []report.Violation, error) {
	docsDir := filepath.Join(repoRoot, filepath.FromSlash(journeyRelDir))
	if _, err := os.Stat(docsDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]map[string]struct{}{}, nil, []report.Violation{{
				Rule: "layer.dir-missing",
				File: journeyRelDir,
				Msg:  journeyRelDir + " directory is missing",
			}}, nil
		}
		return nil, nil, nil, fmt.Errorf("stat %s: %w", journeyRelDir, err)
	}
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("readdir %s: %w", journeyRelDir, err)
	}
	journeys := make(map[string]map[string]struct{})
	var order []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		m := journeyFilePrefixRe.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		jid := "UJ-" + m[1]
		doc, err := mdmodel.ParseFile(filepath.Join(docsDir, name))
		if err != nil {
			return nil, nil, nil, fmt.Errorf("read %s: %w", path.Join(journeyRelDir, name), err)
		}
		if _, exists := journeys[jid]; !exists {
			order = append(order, jid)
		}
		journeys[jid] = journeyDecisions(doc)
	}
	return journeys, order, nil, nil
}

func journeyDecisions(doc *mdmodel.Doc) map[string]struct{} {
	decisions := make(map[string]struct{})
	secs := doc.FindSections(journeyFlowSection)
	if len(secs) == 0 {
		return decisions
	}
	for _, tbl := range doc.TablesInSection(secs[0]) {
		for _, row := range allTableDataRows(tbl) {
			if len(row.Cells) < 2 {
				continue
			}
			node := strings.Trim(strings.TrimSpace(row.Cells[0]), "`")
			kind := strings.Trim(strings.TrimSpace(row.Cells[1]), "`")
			if fullDecisionRe.MatchString(node) && kind == "decision" {
				decisions[node] = struct{}{}
			}
		}
	}
	return decisions
}

func collectStories(repoRoot string) (map[string][]storyDoc, []report.Violation, error) {
	docs := make(map[string][]storyDoc)
	docsDir := filepath.Join(repoRoot, filepath.FromSlash(storyRelDir))
	if _, err := os.Stat(docsDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return docs, []report.Violation{{
				Rule: "layer.dir-missing",
				File: storyRelDir,
				Msg:  storyRelDir + " directory is missing",
			}}, nil
		}
		return nil, nil, fmt.Errorf("stat %s: %w", storyRelDir, err)
	}
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("readdir %s: %w", storyRelDir, err)
	}
	var violations []report.Violation
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		rel := path.Join(storyRelDir, name)
		fnMatch := storyFileRe.FindStringSubmatch(name)
		if fnMatch == nil {
			addViolation(&violations, "doc.invalid-filename", rel, 0,
				fmt.Sprintf("%s has invalid filename; expected pattern: US-NNNN-<lowercase-slug>.md", rel))
		}
		doc, err := mdmodel.ParseFile(filepath.Join(docsDir, name))
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", rel, err)
		}
		doc.Path = rel

		headingMatch := storyHeadingRe.FindStringSubmatch(string(doc.Source))
		if headingMatch == nil {
			expectedID := "the document ID"
			if fnMatch != nil {
				expectedID = fnMatch[1]
			}
			addViolation(&violations, "doc.malformed-h1", rel, 1,
				fmt.Sprintf("%s missing or malformed H1; expected `# %s: ...`", rel, expectedID))
			continue
		}

		docID := headingMatch[1]
		if fnMatch != nil {
			docID = fnMatch[1]
			if headingMatch[1] != docID {
				addViolation(&violations, "doc.h1-id-mismatch", rel, 1, fmt.Sprintf("%s H1 must use %s", rel, docID))
			}
		}
		docs[docID] = append(docs[docID], storyDoc{rel: rel, doc: doc})
	}
	return docs, violations, nil
}

func checkSections(violations *[]report.Violation, docID string, entry storyDoc) {
	positions := make([]int, 0, len(storyRequiredSections))
	for _, sec := range storyRequiredSections {
		matches := entry.doc.FindSections(sec)
		if len(matches) == 0 {
			addViolation(violations, "section.missing", entry.rel, 0, fmt.Sprintf("%s must include %s", docID, sec))
			continue
		}
		if len(matches) > 1 {
			addViolation(violations, "section.duplicate", entry.rel, matches[1].Line,
				fmt.Sprintf("%s must define %s only once", docID, sec))
		}
		positions = append(positions, matches[0].HeadingStart)
		if strings.TrimSpace(string(entry.doc.SectionBody(matches[0]))) == "" {
			addViolation(violations, "section.empty", entry.rel, matches[0].Line,
				fmt.Sprintf("%s section %s must not be empty", docID, sec))
		}
	}
	if !slices.IsSorted(positions) {
		addViolation(violations, "section.order", entry.rel, 0, fmt.Sprintf("%s required sections must be in order", docID))
	}
	for _, sec := range entry.doc.Sections {
		if sec.Level == 2 && strings.HasPrefix(sec.Heading, "## ") && !slices.Contains(storyRequiredSections, sec.Heading) {
			addViolation(violations, "section.unexpected", entry.rel, sec.Line,
				fmt.Sprintf("%s has unexpected section %s", docID, sec.Heading))
		}
	}
}

func checkForbiddenContent(violations *[]report.Violation, docID string, entry storyDoc, lineRefs lineRefMatcher) {
	text := string(entry.doc.Source)
	if lineRefs.Match(text) || l3PathRe.MatchString(text) {
		addViolation(violations, "story.forbidden-ref", entry.rel, 0,
			fmt.Sprintf("%s must not reference L3 paths, code paths, or line numbers", docID))
	}
	if sym, offset, ok := findEarliestBoundMatch(testSymbolRes, text); ok {
		addViolation(violations, "story.test-symbol", entry.rel, entry.doc.LineAt(offset),
			fmt.Sprintf("%s must not reference test symbols: %s", docID, sym))
	}
	if state, offset, ok := findProcessState(text); ok {
		addViolation(violations, "story.process-state", entry.rel, entry.doc.LineAt(offset),
			fmt.Sprintf("%s must not contain delivery process state: %s", docID, state))
	}
	otherStories := toSet(pyre.FindAllStrings(storyIDRe, text, true, true))
	delete(otherStories, docID)
	for _, other := range sortedSet(otherStories) {
		addViolation(violations, "story.cross-story-ref", entry.rel, 0,
			fmt.Sprintf("%s must not reference another User Story %s", docID, other))
	}
}

func checkCardOutcomes(violations *[]report.Violation, storyID string, entry storyDoc, knownOutcomes map[string]struct{}) {
	card := firstSectionBody(entry.doc, cardSection)
	outcomes := toSet(pyre.FindAllStrings(outcomeIDRe, card, true, true))
	rawOutcomes := toSet(pyre.FindAllStrings(rawOutcomeIDRe, card, true, true))
	for _, oid := range sortedDiff(rawOutcomes, outcomes) {
		addViolation(violations, "story.malformed-outcome-id", entry.rel, 0,
			fmt.Sprintf("%s references malformed Outcome ID %s", storyID, oid))
	}
	if len(outcomes) == 0 {
		addViolation(violations, "story.missing-outcome-ref", entry.rel, 0,
			fmt.Sprintf("%s C1 Card must reference at least one Outcome", storyID))
	}
	for _, oid := range sortedDiff(outcomes, knownOutcomes) {
		addViolation(violations, "story.unknown-outcome", entry.rel, 0,
			fmt.Sprintf("%s references missing Outcome %s", storyID, oid))
	}
}

func checkStoryAnchors(
	violations *[]report.Violation,
	storyID string,
	entry storyDoc,
	journeys map[string]map[string]struct{},
	knownDecisions map[string]struct{},
) storyAnchorSet {
	anchors := storyAnchorSet{
		paths: make(map[string]struct{}),
		rules: make(map[string]struct{}),
	}
	rows := sectionTableRows(entry.doc, anchorSection, func(headers []string) bool {
		return slices.Equal(headers, expectedAnchorHeaders)
	})
	if len(rows) == 0 {
		addViolation(violations, "story.anchor-missing", entry.rel, 0,
			fmt.Sprintf("%s must declare at least one 切分类型 | 锚点 row", storyID))
	} else if len(rows) > 1 {
		addViolation(violations, "story.anchor-multiple", entry.rel, rows[1].Line,
			fmt.Sprintf("%s must declare exactly one 切分类型 | 锚点 row", storyID))
	}

	for _, row := range rows {
		if len(row.Cells) != 2 {
			addViolation(violations, "story.anchor-columns", entry.rel, row.Line,
				fmt.Sprintf("%s anchor row must have 2 columns: %s", storyID, strings.Join(row.Cells, " | ")))
			continue
		}
		kind := strings.Trim(row.Cells[0], "`")
		anchor := row.Cells[1]
		switch kind {
		case "Path":
			journeyIDs := pyre.FindAllStrings(journeyIDRe, anchor, true, true)
			uniqueJourneys := toSet(journeyIDs)
			_, _, hasNode := pyre.FindFirstString(journeyNodeRe, anchor, true, true)
			if len(uniqueJourneys) != 1 || hasNode {
				addViolation(violations, "story.path-anchor-invalid", entry.rel, row.Line,
					fmt.Sprintf("%s Path anchor must be exactly one UJ-NN: %s", storyID, anchor))
				continue
			}
			jid := journeyIDs[0]
			if _, ok := journeys[jid]; !ok {
				addViolation(violations, "story.unknown-journey", entry.rel, row.Line,
					fmt.Sprintf("%s references missing Journey %s", storyID, jid))
			}
			anchors.paths[jid] = struct{}{}
		case "Rule":
			decisionList := pyre.FindAllStrings(decisionRe, anchor, true, true)
			nodeList := pyre.FindAllStrings(journeyNodeRe, anchor, true, true)
			decisions := toSet(decisionList)
			if len(decisions) == 0 || !slices.Equal(nodeList, decisionList) {
				addViolation(violations, "story.rule-anchor-invalid", entry.rel, row.Line,
					fmt.Sprintf("%s Rule anchor must list one or more UJ-NN.DXX decision nodes: %s", storyID, anchor))
				continue
			}
			for _, d := range sortedDiff(decisions, knownDecisions) {
				addViolation(violations, "story.unknown-decision", entry.rel, row.Line,
					fmt.Sprintf("%s Rule anchor references missing decision node %s", storyID, d))
			}
			for d := range decisions {
				anchors.rules[d] = struct{}{}
			}
		default:
			displayKind := kind
			if displayKind == "" {
				displayKind = "(empty)"
			}
			addViolation(violations, "story.invalid-split-type", entry.rel, row.Line,
				fmt.Sprintf("%s 切分类型 must be Path or Rule: %s", storyID, displayKind))
		}
	}
	return anchors
}

func checkACs(
	violations *[]report.Violation,
	storyID string,
	entry storyDoc,
	paths map[string]struct{},
	journeys map[string]map[string]struct{},
	rules map[string]struct{},
) (map[string]struct{}, map[string]struct{}) {
	acRows := sectionTableRows(entry.doc, confirmationSection, func(headers []string) bool {
		return slices.Equal(headers, expectedACHeaders)
	})
	var acIDs []string
	mentionedDecisions := make(map[string]struct{})
	sortedRules := formatPyStringList(sortedSet(rules))

	for _, row := range acRows {
		first := ""
		if len(row.Cells) > 0 {
			first = row.Cells[0]
		}
		m := acCellRe.FindStringSubmatch(first)
		if m == nil {
			displayFirst := first
			if displayFirst == "" {
				displayFirst = "(empty)"
			}
			addViolation(violations, "story.ac-malformed-id", entry.rel, row.Line,
				fmt.Sprintf("%s has malformed AC ID %s", storyID, displayFirst))
			continue
		}
		acID := m[1]
		acIDs = append(acIDs, acID)
		if len(row.Cells) != 5 || !allNonEmpty(row.Cells) {
			addViolation(violations, "story.ac-columns", entry.rel, row.Line,
				fmt.Sprintf("%s %s must have 5 non-empty columns", storyID, acID))
			continue
		}
		precondition, response := row.Cells[2], row.Cells[4]
		if multiCaseRe.MatchString(response) {
			addViolation(violations, "story.ac-bundled", entry.rel, row.Line,
				fmt.Sprintf("%s %s must not bundle (1)/(2) sub-cases in one AC", storyID, acID))
		}
		if len(rules) > 0 && !intersects(toSet(pyre.FindAllStrings(decisionRe, precondition, true, true)), rules) {
			addViolation(violations, "story.rule-ac-missing-anchor", entry.rel, row.Line,
				fmt.Sprintf("%s %s Rule AC 前置条件 must reference an anchored decision node %s", storyID, acID, sortedRules))
		}
		tail := strings.Join(row.Cells[2:], " ")
		for _, loc := range pyre.FindAllSubmatchIndex(decisionMentionRe, tail, false, true) {
			decision := tail[loc[2]:loc[3]]
			jid := strings.SplitN(decision, ".", 2)[0]
			if _, inPaths := paths[jid]; !inPaths {
				addViolation(violations, "story.ac-mention-foreign-journey", entry.rel, row.Line,
					fmt.Sprintf("%s %s mentions @%s outside its Path Journey", storyID, acID, decision))
			} else if _, known := journeys[jid][decision]; !known {
				addViolation(violations, "story.ac-mention-unknown-decision", entry.rel, row.Line,
					fmt.Sprintf("%s %s mentions missing decision node %s", storyID, acID, decision))
			} else {
				mentionedDecisions[decision] = struct{}{}
			}
		}
	}

	definedACs := toSet(acIDs)
	if len(acIDs) == 0 {
		addViolation(violations, "story.ac-missing", entry.rel, 0, fmt.Sprintf("%s must define at least one AC ID", storyID))
	}
	if len(acIDs) != len(definedACs) {
		addViolation(violations, "story.ac-duplicate", entry.rel, 0, fmt.Sprintf("%s AC IDs must be unique", storyID))
	}
	return definedACs, mentionedDecisions
}

func checkExamples(
	violations *[]report.Violation,
	storyID string,
	entry storyDoc,
	definedACs map[string]struct{},
	rules map[string]struct{},
) {
	exRows := sectionTableRows(entry.doc, confirmationSection, func(headers []string) bool {
		return len(headers) >= 1 && headers[0] == "EX ID"
	})
	var exampleIDs []string
	coveredACs := make(map[string]struct{})
	sortedRules := formatPyStringList(sortedSet(rules))

	for _, row := range exRows {
		cells := row.Cells
		if len(cells) > 0 && cells[len(cells)-1] == "" && strings.HasSuffix(strings.TrimSpace(row.Raw), "||") {
			cells = cells[:len(cells)-1]
		}
		first := ""
		if len(cells) > 0 {
			first = cells[0]
		}
		m := exCellRe.FindStringSubmatch(first)
		if m == nil {
			addViolation(violations, "story.example-malformed-id", entry.rel, row.Line,
				fmt.Sprintf("%s has malformed Example ID %s", storyID, first))
			continue
		}
		exampleID := m[1]
		exampleIDs = append(exampleIDs, exampleID)
		if len(cells) != 5 {
			addViolation(violations, "story.example-columns", entry.rel, row.Line,
				fmt.Sprintf("%s Example %s must have 5 columns", storyID, exampleID))
			continue
		}
		covered := toSet(pyre.FindAllStrings(acIDRe, cells[1], true, true))
		if len(covered) != 1 {
			addViolation(violations, "story.example-ac-count", entry.rel, row.Line,
				fmt.Sprintf("%s Example %s must reference exactly one AC", storyID, exampleID))
		}
		for _, acID := range sortedDiff(covered, definedACs) {
			addViolation(violations, "story.example-unknown-ac", entry.rel, row.Line,
				fmt.Sprintf("%s Example %s references AC not defined by this Story: %s", storyID, exampleID, acID))
		}
		for acID := range covered {
			if _, ok := definedACs[acID]; ok {
				coveredACs[acID] = struct{}{}
			}
		}
		for _, cell := range cells[2:5] {
			if multiCaseRe.MatchString(cell) {
				addViolation(violations, "story.example-bundled", entry.rel, row.Line,
					fmt.Sprintf("%s Example %s must be a single scenario without (1)/(2) bundling", storyID, exampleID))
				break
			}
		}
		if len(rules) > 0 && !intersects(toSet(pyre.FindAllStrings(decisionRe, cells[2], true, true)), rules) {
			addViolation(violations, "story.rule-example-missing-anchor", entry.rel, row.Line,
				fmt.Sprintf("%s Rule Example %s Given must reference decision anchor %s", storyID, exampleID, sortedRules))
		}
	}

	counts := make(map[string]int, len(exampleIDs))
	for _, id := range exampleIDs {
		counts[id]++
	}
	var duplicates []string
	for id, n := range counts {
		if n > 1 {
			duplicates = append(duplicates, id)
		}
	}
	sort.Strings(duplicates)
	if len(duplicates) > 0 {
		addViolation(violations, "story.example-duplicate", entry.rel, 0,
			fmt.Sprintf("%s Example IDs must be unique: %s", storyID, formatPyStringList(duplicates)))
	}
	if len(rules) > 0 {
		for _, acID := range sortedDiff(definedACs, coveredACs) {
			addViolation(violations, "story.rule-ac-missing-example", entry.rel, 0,
				fmt.Sprintf("%s Rule AC %s must have at least one Concrete Example", storyID, acID))
		}
	}
}

func checkReadme(violations *[]report.Violation, repoRoot, rel string, expected map[string]struct{}) error {
	fullPath := filepath.Join(repoRoot, filepath.FromSlash(rel))
	if _, err := os.Stat(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			addViolation(violations, "readme.missing", rel, 0, rel+" is missing")
			return nil
		}
		return fmt.Errorf("stat %s: %w", rel, err)
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	var indexed []string
	for _, line := range splitPyLines(string(data)) {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		trimmed := strings.Trim(strings.TrimFunc(line, pyre.IsSpace), "|")
		firstCell := trimmed
		if idx := strings.IndexByte(trimmed, '|'); idx >= 0 {
			firstCell = trimmed[:idx]
		}
		firstCell = strings.TrimFunc(firstCell, pyre.IsSpace)
		if id, _, ok := pyre.FindFirstString(storyIDRe, firstCell, true, true); ok {
			indexed = append(indexed, id)
		}
	}
	actual := toSet(indexed)
	if len(indexed) != len(actual) {
		addViolation(violations, "readme.duplicate-row", rel, 0, rel+" contains duplicate index rows")
	}
	if !setsEqual(actual, expected) {
		addViolation(violations, "readme.index-drift", rel, 0, fmt.Sprintf(
			"%s index differs: expected=%s; actual=%s",
			rel,
			formatPyStringList(sortedSet(expected)),
			formatPyStringList(sortedSet(actual)),
		))
	}
	return nil
}

func isPyLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, '\u2028', '\u2029':
		return true
	default:
		return false
	}
}

func splitPyLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !isPyLineBreak(r) {
			i += size
			continue
		}
		lines = append(lines, s[start:i])
		i += size
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func firstSectionBody(doc *mdmodel.Doc, heading string) string {
	secs := doc.FindSections(heading)
	if len(secs) == 0 {
		return ""
	}
	return string(doc.SectionBody(secs[0]))
}

func sectionTableRows(doc *mdmodel.Doc, heading string, matchHeader func([]string) bool) []mdmodel.TableRow {
	secs := doc.FindSections(heading)
	if len(secs) == 0 {
		return nil
	}
	var rows []mdmodel.TableRow
	for _, tbl := range doc.TablesInSection(secs[0]) {
		if !matchHeader(tbl.Headers) {
			continue
		}
		rows = append(rows, allTableDataRows(tbl)...)
	}
	return rows
}

func allTableDataRows(tbl mdmodel.Table) []mdmodel.TableRow {
	rows := make([]mdmodel.TableRow, 0, len(tbl.Rows)+len(tbl.Malformed))
	rows = append(rows, tbl.Rows...)
	for _, m := range tbl.Malformed {
		if m.Line == tbl.Line+1 && isSeparatorRow(m.Cells) {
			continue
		}
		rows = append(rows, m)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].Line < rows[j].Line
	})
	return rows
}

func isSeparatorRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !mdmodel.IsSeparatorCell(c) {
			return false
		}
	}
	return true
}

func findEarliestBoundMatch(res []*regexp.Regexp, text string) (string, int, bool) {
	bestOffset := -1
	bestMatch := ""
	for _, re := range res {
		m, offset, ok := pyre.FindFirstString(re, text, true, true)
		if !ok {
			continue
		}
		if bestOffset < 0 || offset < bestOffset {
			bestOffset = offset
			bestMatch = m
		}
	}
	return bestMatch, bestOffset, bestOffset >= 0
}

func findProcessState(text string) (string, int, bool) {
	wMatch, wOff, wOK := pyre.FindFirstString(processStateWordRe, text, true, true)
	pLoc := processStatePlainRe.FindStringIndex(text)
	if !wOK && pLoc == nil {
		return "", -1, false
	}
	if wOK && (pLoc == nil || wOff <= pLoc[0]) {
		return wMatch, wOff, true
	}
	return text[pLoc[0]:pLoc[1]], pLoc[0], true
}

func allNonEmpty(cells []string) bool {
	for _, c := range cells {
		if c == "" {
			return false
		}
	}
	return true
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
	return sortedKeys(set)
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

func intersects(a, b map[string]struct{}) bool {
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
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
