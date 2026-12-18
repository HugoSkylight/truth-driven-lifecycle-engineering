package l4

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/covers"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/landing"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

const (
	ContractRoot   = "docs/contracts"
	ModuleRoot     = "docs/architecture/modules"
	StoryRoot      = "docs/user-story"
	SystemOverview = "docs/architecture/system-overview.md"
	IDPattern      = `(?:E2E|FT|PBT)-` + pyre.DigitClass + `{2}`
)

var (
	SourceSuffixes = []string{".go", ".py", ".rs", ".ps1", ".sh", ".ts", ".tsx", ".js"}

	IDRe                = regexp.MustCompile(`\A` + IDPattern + `\z`)
	SlugRe              = regexp.MustCompile(`\A[a-z][a-z0-9]*(?:-[a-z0-9]+)*\z`)
	CheckIDRe           = regexp.MustCompile(`\A(?:[a-z][a-z0-9-]*/(?:FT|PBT)|E2E)-` + pyre.DigitClass + `{2}\z`)
	PathSymbolRe        = regexp.MustCompile(`([A-Za-z0-9_./-]+\.(?:go|py|rs|ps1|sh|ts|tsx|js))` + pyre.SpaceClass + `*::` + pyre.SpaceClass + `*([A-Za-z_][A-Za-z0-9_:./-]*)`)
	StorageSubheadingRe = regexp.MustCompile(`(?m)^### (?:存储模型|Storage Model)(?:[：:].*)?[ \t]*$`)

	boundarySectionNames = []string{"契约边界", "Contract Boundary"}
	designSectionNames   = []string{"设计图", "Design Diagrams"}
	ledgerSectionNames   = []string{"验证账本", "Verification Ledger"}
	expectedH2SectionsZH = []string{"1. 契约边界", "2. 设计图", "3. 验证账本"}
	expectedH2SectionsEN = []string{"1. Contract Boundary", "2. Design Diagrams", "3. Verification Ledger"}
	invariantHeadingRe   = regexp.MustCompile(`(?m)^### (?:不变量与禁止漂移|Invariants & Non-Negotiables)[ \t]*$`)
	canonicalFTHeaders   = [][]string{
		{"ID", "Seam 与上游锚点", "规则与防线"},
		{"ID", "Seam & Upstream Anchors", "Rules & Rejects"},
	}
	canonicalPBTHeaders = [][]string{
		{"ID", "不变量锚点", "ForAll", "Hold"},
		{"ID", "Invariant Anchor", "ForAll", "Hold"},
	}
	CodeIdentifierRe = regexp.MustCompile(`\A[A-Z][A-Za-z0-9]*[a-z][A-Za-z0-9]*\z`)
	TestPathRe       = regexp.MustCompile(`(?:^|/)tests?(?:/|$)|_test\.(?:go|py)$|\.(?:test|spec)\.tsx?$|(?:^|/)test_[^/]*\.py$|\.tests\.ps1$`)
	SeamFullRe       = regexp.MustCompile(`\A([a-z][a-z0-9-]*)#([a-z][a-z0-9-]*)\z`)
	seamCoreRe       = regexp.MustCompile(`([a-z][a-z0-9-]*)#([a-z][a-z0-9-]*)`)

	checkIDCoreRe    = regexp.MustCompile(IDPattern)
	checkRangeSepRe  = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(?:-|–|\.\.)` + pyre.SpaceClass + `*(` + IDPattern + `)`)
	qualSlugPrefixRe = regexp.MustCompile(`([a-z][a-z0-9-]*)/(` + IDPattern + `)`)
	qualNextIDRe     = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(?:,|–|\.\.|-)` + pyre.SpaceClass + `*(` + IDPattern + `)`)
	sourceLineCoreRe = regexp.MustCompile(`[A-Za-z0-9_./-]+\.(?:go|rs|ts|tsx|py|ps1|proto):` + pyre.DigitClass + `+(?:-` + pyre.DigitClass + `+)?`)
	sourceLineBaseRe = regexp.MustCompile(`\A[A-Za-z0-9_./-]+\.(?:go|rs|ts|tsx|py|ps1|proto):` + pyre.DigitClass + `+`)
	storyACRe        = regexp.MustCompile(`(?:(US-` + pyre.DigitClass + `{4})/)?(AC-` + pyre.DigitClass + `{2})`)
	storyEXRe        = regexp.MustCompile(`(?:(US-` + pyre.DigitClass + `{4})/)?(EX-` + pyre.DigitClass + `{2})`)
	derivedTitleRe   = regexp.MustCompile("(US-" + pyre.DigitClass + "{4}/(?:AC|EX)-" + pyre.DigitClass + "{2}`?)〔[^〕\\n]*〕")
	codeSpanRe       = regexp.MustCompile("`([^`]+)`")
	leadingSecNumRe  = regexp.MustCompile(`\A` + pyre.DigitClass + `+(?:\.` + pyre.DigitClass + `+)?\.` + pyre.SpaceClass + `*`)
	fenceOpenLineRe  = regexp.MustCompile(`\A {0,3}(` + "`{3,}|~{3,}" + `)`)
)

type ClaimPair struct {
	Path   string `json:"path"`
	Symbol string `json:"symbol"`
}

type FrozenTest struct {
	Identity  string `json:"identity"`
	Location  string `json:"location"`
	Anchors   string `json:"anchors"`
	Assertion string `json:"assertion"`
	Hold      string `json:"hold"`
	Canonical bool   `json:"canonical"`
}

type StoryInventory struct {
	Acceptances       map[string]struct{}            `json:"acceptances"`
	Examples          map[string]map[string]struct{} `json:"examples"`
	DuplicateExamples map[string]struct{}            `json:"duplicate_examples"`
	PathStories       map[string]map[string]struct{} `json:"path_stories"`
	RuleAcceptances   map[string]struct{}            `json:"rule_acceptances"`
}

type Contract struct {
	Path          string              `json:"path"`
	Slug          string              `json:"slug"`
	Modules       []string            `json:"modules"`
	AcceptedACs   map[string]struct{} `json:"accepted_acs"`
	Tests         []FrozenTest        `json:"tests"`
	Seams         []string            `json:"seams"`
	Diagrams      []string            `json:"diagrams"`
	MalformedRows []string            `json:"malformed_rows"`
	Body          string              `json:"-"`
}

type QualifiedRef struct {
	Slug     string `json:"slug"`
	Identity string `json:"identity"`
}

type SequenceBranch struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type VerifyOptions struct {
	Index     map[string]map[string]struct{}
	Claims    map[string][]ClaimPair
	Stories   *StoryInventory
	Modules   map[string]string
	Prefixes  map[string][]string
	SeamNames map[string]map[string]struct{}
}

type CoversClosureOptions struct {
	Claims       map[string][]ClaimPair
	Diagnostics  []covers.CoverDiagnostic
	Texts        map[string]string
	SymbolLookup landing.SymbolLookupFn
}

type ReadinessOptions struct {
	Debt         map[ClaimPair]struct{}
	Claims       map[string][]ClaimPair
	Unclaimed    map[string]struct{}
	Texts        map[string]string
	SymbolLookup landing.SymbolLookupFn
}

type DesignOptions struct {
	Against string
	Claims  map[string][]ClaimPair
}

func CurrentContractPath(value, legacyRoot string) string {
	posix := normalizeRelPosix(value)
	if legacyRoot == "" {
		return posix
	}
	if posix == legacyRoot {
		return ContractRoot
	}
	if strings.HasPrefix(posix, legacyRoot+"/") {
		return ContractRoot + "/" + strings.TrimPrefix(posix, legacyRoot+"/")
	}
	return posix
}

func LegacyContractPath(value, legacyRoot string) string {
	posix := normalizeRelPosix(value)
	if legacyRoot == "" {
		return posix
	}
	if posix == ContractRoot {
		return legacyRoot
	}
	if strings.HasPrefix(posix, ContractRoot+"/") {
		return legacyRoot + "/" + strings.TrimPrefix(posix, ContractRoot+"/")
	}
	return posix
}

func IsTestPath(value string) bool {
	return TestPathRe.MatchString(strings.TrimRight(value, "/"))
}

func PrefixCovers(prefix, p string) bool {
	if strings.HasSuffix(prefix, "/*") {
		parent := path.Dir(normalizeRelPosix(p))
		return parent == strings.TrimRight(prefix[:len(prefix)-2], "/")
	}
	base := strings.TrimRight(strings.TrimSuffix(prefix, "/**"), "/")
	return p == base || strings.HasPrefix(p, base+"/")
}

func PrefixesOverlap(left, right string) bool {
	leftDirect := strings.HasSuffix(left, "/*")
	rightDirect := strings.HasSuffix(right, "/*")
	var leftBase, rightBase string
	if leftDirect {
		leftBase = strings.TrimRight(left[:len(left)-2], "/")
	} else {
		leftBase = strings.TrimRight(strings.TrimSuffix(left, "/**"), "/")
	}
	if rightDirect {
		rightBase = strings.TrimRight(right[:len(right)-2], "/")
	} else {
		rightBase = strings.TrimRight(strings.TrimSuffix(right, "/**"), "/")
	}
	if leftDirect && rightDirect {
		return leftBase == rightBase
	}
	if leftDirect {
		return leftBase == rightBase || strings.HasPrefix(leftBase, rightBase+"/")
	}
	if rightDirect {
		return leftBase == rightBase || strings.HasPrefix(rightBase, leftBase+"/")
	}
	return leftBase == rightBase || strings.HasPrefix(leftBase, rightBase+"/") || strings.HasPrefix(rightBase, leftBase+"/")
}

func InventoryText(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	pos := 0
	for pos < len(text) {
		lineEnd := strings.IndexByte(text[pos:], '\n')
		var line string
		var afterNL int
		if lineEnd < 0 {
			line = text[pos:]
			afterNL = len(text)
		} else {
			line = text[pos : pos+lineEnd]
			afterNL = pos + lineEnd + 1
		}
		if lineEnd >= 0 {
			if m := fenceOpenLineRe.FindStringSubmatch(line); m != nil {
				fence := m[1]
				if closeEnd, ok := findPythonClosingFence(text, afterNL, fence); ok {
					pos = closeEnd
					continue
				}
			}
		}
		out.WriteString(text[pos:afterNL])
		pos = afterNL
	}
	return out.String()
}

func findPythonClosingFence(text string, start int, fence string) (int, bool) {
	pos := start
	for pos <= len(text) {
		lineEnd := strings.IndexByte(text[pos:], '\n')
		var line string
		var nextLine int
		if lineEnd < 0 {
			line = text[pos:]
			nextLine = len(text)
		} else {
			line = text[pos : pos+lineEnd]
			nextLine = pos + lineEnd + 1
		}
		indent := 0
		for indent < len(line) && indent < 3 && line[indent] == ' ' {
			indent++
		}
		if strings.HasPrefix(line[indent:], fence) {
			afterFence := pos + indent + len(fence)
			rest := line[indent+len(fence):]
			if pyTrimSpace(rest) == "" {
				end := afterFence
				lastLineEnd := pos + len(line)
				for end < len(text) {
					r, sz := utf8.DecodeRuneInString(text[end:])
					if !pyre.IsSpace(r) {
						break
					}
					if r == '\n' {
						lastLineEnd = end
					}
					end += sz
				}
				if end == len(text) {
					return len(text), true
				}
				return lastLineEnd, true
			}
		}
		if lineEnd < 0 {
			break
		}
		pos = nextLine
	}
	return 0, false
}

type qualMatch struct {
	start int
	end   int
	slug  string
	ids   string
}

func isWordSlashDash(r rune) bool {
	return pyre.IsWord(r) || r == '/' || r == '-'
}

func isWordDash(r rune) bool {
	return pyre.IsWord(r) || r == '-'
}

func isWordSlashDotDash(r rune) bool {
	return pyre.IsWord(r) || r == '/' || r == '.' || r == '-'
}

func prevRuneMatches(s string, idx int, pred func(rune) bool) bool {
	if idx <= 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s[:idx])
	return pred(r)
}

func nextRuneMatches(s string, idx int, pred func(rune) bool) bool {
	if idx >= len(s) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[idx:])
	return pred(r)
}

func findQualifiedMatches(s string) []qualMatch {
	var out []qualMatch
	offset := 0
	for offset < len(s) {
		loc := qualSlugPrefixRe.FindStringSubmatchIndex(s[offset:])
		if loc == nil {
			break
		}
		mStart := offset + loc[0]
		slugStart, slugEnd := offset+loc[2], offset+loc[3]
		id1Start, id1End := offset+loc[4], offset+loc[5]
		if prevRuneMatches(s, mStart, isWordSlashDash) {
			_, sz := utf8.DecodeRuneInString(s[mStart:])
			offset = mStart + max(sz, 1)
			continue
		}
		bestEnd := -1
		if !nextRuneMatches(s, id1End, isWordDash) {
			bestEnd = id1End
		}
		cur := id1End
		for cur < len(s) {
			nextLoc := qualNextIDRe.FindStringSubmatchIndex(s[cur:])
			if nextLoc == nil {
				break
			}
			cur += nextLoc[1]
			if !nextRuneMatches(s, cur, isWordDash) {
				bestEnd = cur
			}
		}
		if bestEnd >= 0 {
			out = append(out, qualMatch{
				start: mStart,
				end:   bestEnd,
				slug:  s[slugStart:slugEnd],
				ids:   s[id1Start:bestEnd],
			})
			offset = bestEnd
			continue
		}
		_, sz := utf8.DecodeRuneInString(s[mStart:])
		offset = mStart + max(sz, 1)
	}
	return out
}

func stripQualifiedReferences(s string) string {
	matches := findQualifiedMatches(s)
	if len(matches) == 0 {
		return s
	}
	var b strings.Builder
	prev := 0
	for _, m := range matches {
		b.WriteString(s[prev:m.start])
		prev = m.end
	}
	b.WriteString(s[prev:])
	return b.String()
}

func ParseCheckIDs(value string) (map[string]struct{}, error) {
	result := make(map[string]struct{})
	local := stripQualifiedReferences(strings.ReplaceAll(value, "`", ""))
	offset := 0
	for offset < len(local) {
		loc := checkIDCoreRe.FindStringIndex(local[offset:])
		if loc == nil {
			break
		}
		mStart := offset + loc[0]
		mEnd := offset + loc[1]
		if prevRuneMatches(local, mStart, isWordSlashDash) {
			_, sz := utf8.DecodeRuneInString(local[mStart:])
			offset = mStart + max(sz, 1)
			continue
		}
		startID := local[mStart:mEnd]
		endID := ""
		fullEnd := mEnd
		if rloc := checkRangeSepRe.FindStringSubmatchIndex(local[mEnd:]); rloc != nil {
			candEnd := mEnd + rloc[1]
			if !nextRuneMatches(local, candEnd, isWordDash) {
				endID = local[mEnd+rloc[2] : mEnd+rloc[3]]
				fullEnd = candEnd
			}
		}
		if endID == "" && nextRuneMatches(local, mEnd, isWordDash) {
			_, sz := utf8.DecodeRuneInString(local[mStart:])
			offset = mStart + max(sz, 1)
			continue
		}
		if endID == "" {
			result[startID] = struct{}{}
		} else {
			startKind, startNumStr := rsplitDash(startID)
			endKind, endNumStr := rsplitDash(endID)
			startNum, err1 := strconv.Atoi(startNumStr)
			endNum, err2 := strconv.Atoi(endNumStr)
			if err1 != nil || err2 != nil || startKind != endKind || startNum > endNum {
				return nil, fmt.Errorf("invalid check range %s", local[mStart:fullEnd])
			}
			for i := startNum; i <= endNum; i++ {
				result[fmt.Sprintf("%s-%02d", startKind, i)] = struct{}{}
			}
		}
		offset = fullEnd
	}
	return result, nil
}

func QualifiedReferences(text string) ([]QualifiedRef, error) {
	cleaned := strings.ReplaceAll(text, "`", "")
	seen := make(map[QualifiedRef]struct{})
	for _, m := range findQualifiedMatches(cleaned) {
		ids, err := ParseCheckIDs(m.ids)
		if err != nil {
			return nil, err
		}
		for id := range ids {
			seen[QualifiedRef{Slug: m.slug, Identity: id}] = struct{}{}
		}
	}
	out := make([]QualifiedRef, 0, len(seen))
	for ref := range seen {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Slug != out[j].Slug {
			return out[i].Slug < out[j].Slug
		}
		return out[i].Identity < out[j].Identity
	})
	return out, nil
}

func ACReferences(text string) map[string]struct{} {
	return storyRefs(text, "AC", storyACRe)
}

func ExampleReferences(text string) map[string]struct{} {
	return storyRefs(text, "EX", storyEXRe)
}

func storyRefs(text, kind string, re *regexp.Regexp) map[string]struct{} {
	out := make(map[string]struct{})
	if !strings.Contains(text, kind+"-") {
		return out
	}
	story := ""
	for offset := 0; offset < len(text); {
		loc := re.FindStringSubmatchIndex(text[offset:])
		if loc == nil {
			break
		}
		start, end := offset+loc[0], offset+loc[1]
		qualified := loc[2] >= 0 && loc[3] >= 0
		left := isStoryQualifiedLeft
		if !qualified {
			left = isStoryBareLeft
		}
		idEnd := offset + loc[5]
		if prevRuneMatches(text, start, left) || nextRuneMatches(text, idEnd, isStoryRight) {
			_, size := utf8.DecodeRuneInString(text[start:])
			offset = start + max(size, 1)
			continue
		}
		if qualified {
			story = text[offset+loc[2] : offset+loc[3]]
		}
		if story != "" && loc[4] >= 0 && loc[5] >= 0 {
			out[story+"/"+text[offset+loc[4]:idEnd]] = struct{}{}
		}
		offset = end
	}
	return out
}

func isStoryQualifiedLeft(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || unicode.IsDigit(r)
}

func isStoryBareLeft(r rune) bool {
	return isStoryQualifiedLeft(r) || r == '/'
}

func isStoryRight(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_' || r == '-' || unicode.IsDigit(r)
}

func WithoutDerivedTitles(text string) string {
	return derivedTitleRe.ReplaceAllString(text, "$1")
}

func CheckIDs(c Contract) map[string]struct{} {
	out := make(map[string]struct{}, len(c.Tests))
	for _, t := range c.Tests {
		out[t.Identity] = struct{}{}
	}
	return out
}

func ProvedAcceptances(c Contract) map[string]struct{} {
	out := make(map[string]struct{})
	for _, t := range c.Tests {
		if !t.Canonical || strings.Contains(t.Assertion, "design_blocked") || strings.Contains(t.Hold, "design_blocked") {
			continue
		}
		for ac := range ACReferences(t.Anchors) {
			out[ac] = struct{}{}
		}
	}
	return out
}

func findSourceLineRefs(text string) []string {
	var out []string
	offset := 0
	for offset < len(text) {
		loc := sourceLineCoreRe.FindStringIndex(text[offset:])
		if loc == nil {
			break
		}
		mStart := offset + loc[0]
		mEnd := offset + loc[1]
		if prevRuneMatches(text, mStart, isWordSlashDotDash) {
			_, sz := utf8.DecodeRuneInString(text[mStart:])
			offset = mStart + max(sz, 1)
			continue
		}
		if !pyre.HasWordBoundary(text, mEnd) {
			if baseLoc := sourceLineBaseRe.FindStringIndex(text[mStart:mEnd]); baseLoc != nil && mStart+baseLoc[1] < mEnd {
				candEnd := mStart + baseLoc[1]
				if pyre.HasWordBoundary(text, candEnd) {
					out = append(out, text[mStart:candEnd])
					offset = candEnd
					continue
				}
			}
			_, sz := utf8.DecodeRuneInString(text[mStart:])
			offset = mStart + max(sz, 1)
			continue
		}
		out = append(out, text[mStart:mEnd])
		offset = mEnd
	}
	return out
}

func FindSeamRefs(text string) [][2]string {
	var out [][2]string
	offset := 0
	for offset < len(text) {
		loc := seamCoreRe.FindStringSubmatchIndex(text[offset:])
		if loc == nil {
			break
		}
		mStart := offset + loc[0]
		mEnd := offset + loc[1]
		if prevRuneMatches(text, mStart, isWordSlashDotDash) || nextRuneMatches(text, mEnd, isWordDash) {
			_, sz := utf8.DecodeRuneInString(text[mStart:])
			offset = mStart + max(sz, 1)
			continue
		}
		out = append(out, [2]string{text[offset+loc[2] : offset+loc[3]], text[offset+loc[4] : offset+loc[5]]})
		offset = mEnd
	}
	return out
}

func MatchSeamRef(value string) (string, string, bool) {
	m := SeamFullRe.FindStringSubmatch(value)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func MarkdownCodeSpans(value string) []string {
	matches := codeSpanRe.FindAllStringSubmatch(value, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if trimmed := pyTrimSpace(m[1]); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func cleanIdentity(value string) string {
	spans := MarkdownCodeSpans(value)
	if len(spans) > 0 {
		return pyTrimSpace(spans[0])
	}
	return pyTrimSpace(value)
}

func isCanonicalFTHeaders(headers []string) bool {
	for _, want := range canonicalFTHeaders {
		if slices.Equal(headers, want) {
			return true
		}
	}
	return false
}

func isCanonicalPBTHeaders(headers []string) bool {
	for _, want := range canonicalPBTHeaders {
		if slices.Equal(headers, want) {
			return true
		}
	}
	return false
}

func isInvariantHeadingLine(line string) bool {
	return invariantHeadingRe.MatchString(line)
}

func findH2Section(doc *mdmodel.Doc, names ...string) (mdmodel.Section, bool) {
	byName := make(map[string]mdmodel.Section)
	for _, s := range doc.Sections {
		if s.Level != 2 {
			continue
		}
		title := leadingSecNumRe.ReplaceAllString(s.Title, "")
		byName[mdmodel.NormalizeHeader(title)] = s
	}
	for _, name := range names {
		if s, ok := byName[mdmodel.NormalizeHeader(name)]; ok {
			return s, true
		}
	}
	return mdmodel.Section{}, false
}

func sectionBodyExcludingCode(doc *mdmodel.Doc, sec mdmodel.Section) string {
	if sec.BodyStart >= sec.BodyEnd || sec.BodyStart >= len(doc.Source) {
		return ""
	}
	raw := string(doc.SectionBody(sec))
	return InventoryText(raw)
}

func tableColIndex(tbl mdmodel.Table, names ...string) int {
	cands := make(map[string]struct{}, len(names))
	for _, n := range names {
		cands[mdmodel.NormalizeHeader(n)] = struct{}{}
	}
	for i, h := range tbl.Headers {
		if _, ok := cands[mdmodel.NormalizeHeader(h)]; ok {
			return i
		}
	}
	return -1
}

func findTableWithHeaders(tables []mdmodel.Table, required ...[]string) (mdmodel.Table, bool) {
	for _, tbl := range tables {
		allOK := true
		for _, aliases := range required {
			if tableColIndex(tbl, aliases...) < 0 {
				allOK = false
				break
			}
		}
		if allOK {
			return tbl, true
		}
	}
	return mdmodel.Table{}, false
}

func MarkdownMetadata(text, label string) string {
	pat := regexp.MustCompile(`(?im)^-` + pyre.SpaceClass + `*\*\*` + regexp.QuoteMeta(label) + `\*\*` + pyre.SpaceClass + `*:` + pyre.SpaceClass + `*([^` + pyre.SpaceChars + `][^\n]*?)[ \t\r]*$`)
	m := pat.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return pyTrimSpace(m[1])
}

func rsplitDash(s string) (string, string) {
	idx := strings.LastIndexByte(s, '-')
	if idx < 0 {
		return s, ""
	}
	return s[:idx], s[idx+1:]
}

func pyTrimSpace(s string) string {
	return strings.TrimFunc(s, pyre.IsSpace)
}

func pyTrimLeftSpace(s string) string {
	return strings.TrimLeftFunc(s, pyre.IsSpace)
}

func trimBacktickSpace(s string) string {
	return strings.Trim(s, "` ")
}

func normalizeNewlinesStr(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func decodeUTF8Replace(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	var b strings.Builder
	b.Grow(len(raw))
	for len(raw) > 0 {
		r, sz := utf8.DecodeRune(raw)
		if r == utf8.RuneError && sz == 1 {
			b.WriteRune('\uFFFD')
			raw = raw[1:]
			continue
		}
		b.WriteRune(r)
		raw = raw[sz:]
	}
	return b.String()
}

func pyRepr(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte(quote)
	for i := range len(s) {
		c := s[i]
		switch c {
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c == quote {
				b.WriteByte('\\')
			}
			b.WriteByte(c)
		}
	}
	b.WriteByte(quote)
	return b.String()
}

func normalizeRelPosix(p string) string {
	s := strings.ReplaceAll(p, `\`, `/`)
	s = strings.TrimPrefix(s, "./")
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	if len(s) > 1 {
		s = strings.TrimRight(s, "/")
	}
	return s
}

func resolvePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved
		}
	}
}

func relPosixPath(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return filepath.ToSlash(target)
	}
	return filepath.ToSlash(rel)
}

func isRelativeTo(target, base string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func comparePosixPaths(a, b string) int {
	pa := strings.Split(filepath.ToSlash(a), "/")
	pb := strings.Split(filepath.ToSlash(b), "/")
	n := min(len(pa), len(pb))
	for i := range n {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	if len(pa) < len(pb) {
		return -1
	}
	if len(pa) > len(pb) {
		return 1
	}
	return 0
}

func sortPosixPaths(paths []string) {
	slices.SortFunc(paths, comparePosixPaths)
}

func dedupeStrings(items []string) []string {
	if len(items) <= 1 {
		return items
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func sortedSetKeys(s map[string]struct{}) []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func globContractFiles(root string) ([]string, error) {
	base := filepath.Join(root, filepath.FromSlash(ContractRoot))
	if _, err := os.Stat(base); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	err := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), "-contract.md") {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortPosixPaths(out)
	return out, nil
}
