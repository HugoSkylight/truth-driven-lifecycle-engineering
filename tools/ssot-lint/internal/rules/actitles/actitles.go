package actitles

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

const (
	storyRelDir = "docs/user-story"
	docsRelDir  = "docs"
)

var (
	expectedACHeaders = []string{"AC ID", "规则名", "前置条件", "触发", "系统响应"}
	storyHeadingRe    = regexp.MustCompile(`(?m)^#` + pyre.SpaceClass + `+(US-` + pyre.DigitClass + `{4})`)
	acIDRe            = regexp.MustCompile(`^AC-` + pyre.DigitClass + `{2}$`)
	exIDRe            = regexp.MustCompile(`^EX-` + pyre.DigitClass + `{2}$`)
	exACRefRe         = regexp.MustCompile("(?:(US-" + pyre.DigitClass + "{4})/)?(AC-" + pyre.DigitClass + "{2})")
	referenceRe       = regexp.MustCompile("(US-" + pyre.DigitClass + "{4}/(?:AC|EX)-" + pyre.DigitClass + "{2})(`?)(?:〔([^〕\\n]*)〕)?")
	anchorCellRe      = regexp.MustCompile("^([ \\t]*\\|" + pyre.SpaceClass + "*`?(US-" + pyre.DigitClass + "{4}/(?:AC|EX)-" + pyre.DigitClass + "{2})`?)(〔[^〕\\n]*〕)?(" + pyre.SpaceClass + "*\\|)")
	bareAnchorCellRe  = regexp.MustCompile("^([ \\t]*`?(US-" + pyre.DigitClass + "{4}/(?:AC|EX)-" + pyre.DigitClass + "{2})`?)(〔[^〕\\n]*〕)?(" + pyre.SpaceClass + "*\\|)")
	acOrExIDRe        = regexp.MustCompile(`(?:AC|EX)-` + pyre.DigitClass + `{2}`)
)

type Finding struct {
	Path     string
	Line     int
	Ref      string
	Kind     string
	Expected string
}

func (f Finding) Rule() string {
	return "ac-titles." + f.Kind
}

func (f Finding) Describe() string {
	switch f.Kind {
	case "unsafe-rule-name":
		return fmt.Sprintf("%s:%d: %s〔%s〕: Story rule name must not contain 〔, 〕, | or an AC/EX id; rename the rule in the Story", f.Path, f.Line, f.Ref, f.Expected)
	case "anchor-cell":
		return fmt.Sprintf("%s:%d: %s: sole-anchor table cell must stay a bare id, run ssot-lint ac-titles --fix", f.Path, f.Line, f.Ref)
	case "nested-id":
		return fmt.Sprintf("%s:%d: %s: title must not contain an AC/EX id; expected %s〔%s〕, run ssot-lint ac-titles --fix", f.Path, f.Line, f.Ref, f.Ref, f.Expected)
	case "missing":
		return fmt.Sprintf("%s:%d: %s: cross-file reference lacks its Story rule name; expected %s〔%s〕, run ssot-lint ac-titles --fix", f.Path, f.Line, f.Ref, f.Ref, f.Expected)
	default:
		return fmt.Sprintf("%s:%d: %s: title differs from the Story rule name; expected %s〔%s〕, run ssot-lint ac-titles --fix", f.Path, f.Line, f.Ref, f.Ref, f.Expected)
	}
}

type StoryTitles struct {
	Titles map[string]string
	Unsafe []Finding
}

type lineSpan struct {
	body   string
	ending string
}

func splitLinesKeepEndings(text string) []lineSpan {
	if text == "" {
		return nil
	}
	var spans []lineSpan
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				spans = append(spans, lineSpan{body: text[start:i], ending: "\r\n"})
				i++
				start = i + 1
			} else {
				spans = append(spans, lineSpan{body: text[start:i], ending: "\r"})
				start = i + 1
			}
		case '\n':
			spans = append(spans, lineSpan{body: text[start:i], ending: "\n"})
			start = i + 1
		}
	}
	if start < len(text) {
		spans = append(spans, lineSpan{body: text[start:], ending: ""})
	}
	return spans
}

func readUTF8File(full, rel string) ([]byte, error) {
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%s: file is not valid UTF-8", rel)
	}
	return raw, nil
}

func extractStoryID(src string) string {
	for _, loc := range storyHeadingRe.FindAllStringSubmatchIndex(src, -1) {
		if pyre.HasWordBoundary(src, loc[3]) {
			return src[loc[2]:loc[3]]
		}
	}
	return ""
}

func hasNestedACEXID(s string) bool {
	for _, loc := range acOrExIDRe.FindAllStringIndex(s, -1) {
		end := loc[1]
		if end == len(s) {
			return true
		}
		r, _ := utf8.DecodeRuneInString(s[end:])
		if !pyre.IsDigit(r) {
			return true
		}
	}
	return false
}

func isUnsafeRuleName(title string) bool {
	return strings.ContainsAny(title, "〔〕|") || hasNestedACEXID(title)
}

func headerIndex(headers []string, target string) int {
	want := mdmodel.NormalizeHeader(target)
	for i, h := range headers {
		if mdmodel.NormalizeHeader(h) == want {
			return i
		}
	}
	return -1
}

func normalizedHeaders(headers []string) []string {
	out := make([]string, len(headers))
	for i, h := range headers {
		out[i] = mdmodel.NormalizeHeader(h)
	}
	return out
}

func authoritativeStoryTables(doc *mdmodel.Doc) []mdmodel.Table {
	var c3Tables []mdmodel.Table
	hasC3 := false
	for _, sec := range doc.Sections {
		if sec.Level == 2 && strings.Contains(strings.ToLower(sec.Heading), "c3 confirmation") {
			hasC3 = true
			c3Tables = append(c3Tables, doc.TablesInSection(sec)...)
		}
	}
	if hasC3 {
		return c3Tables
	}
	return doc.Tables
}

func verifyRealDir(full, rel string) (bool, error) {
	info, err := os.Lstat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("%s: symlink directory is not allowed", rel)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("%s: expected directory", rel)
	}
	return true, nil
}

func selectACTables(tables []mdmodel.Table) []mdmodel.Table {
	want := normalizedHeaders(expectedACHeaders)
	var canonical []mdmodel.Table
	for _, tbl := range tables {
		if slices.Equal(normalizedHeaders(tbl.Headers), want) {
			canonical = append(canonical, tbl)
		}
	}
	if len(canonical) > 0 {
		return canonical
	}
	var fallback []mdmodel.Table
	for _, tbl := range tables {
		if len(tbl.Headers) > 0 &&
			mdmodel.NormalizeHeader(tbl.Headers[0]) == mdmodel.NormalizeHeader("AC ID") &&
			headerIndex(tbl.Headers, "规则名") >= 0 {
			fallback = append(fallback, tbl)
		}
	}
	return fallback
}

func selectEXTables(tables []mdmodel.Table) []mdmodel.Table {
	var out []mdmodel.Table
	for _, tbl := range tables {
		if len(tbl.Headers) > 0 &&
			mdmodel.NormalizeHeader(tbl.Headers[0]) == mdmodel.NormalizeHeader("EX ID") &&
			headerIndex(tbl.Headers, "AC") >= 0 {
			out = append(out, tbl)
		}
	}
	return out
}

func CollectStoryTitles(repoRoot string) (StoryTitles, error) {
	result := StoryTitles{Titles: make(map[string]string)}
	docsDir := filepath.Join(repoRoot, docsRelDir)
	ok, err := verifyRealDir(docsDir, docsRelDir)
	if err != nil || !ok {
		return result, err
	}
	storyDir := filepath.Join(repoRoot, filepath.FromSlash(storyRelDir))
	ok, err = verifyRealDir(storyDir, storyRelDir)
	if err != nil || !ok {
		return result, err
	}
	entries, err := os.ReadDir(storyDir)
	if err != nil {
		return result, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasPrefix(e.Name(), "US-") && strings.HasSuffix(e.Name(), ".md") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	examples := make(map[string]string)
	for _, name := range names {
		rel := storyRelDir + "/" + name
		full := filepath.Join(storyDir, name)
		raw, err := readUTF8File(full, rel)
		if err != nil {
			return result, err
		}
		doc := mdmodel.Parse(full, raw)
		storyID := extractStoryID(string(doc.Source))
		if storyID == "" {
			continue
		}
		tables := authoritativeStoryTables(doc)
		seenAC := make(map[string]struct{})
		for _, tbl := range selectACTables(tables) {
			nameIdx := headerIndex(tbl.Headers, "规则名")
			for _, row := range tbl.Rows {
				if len(row.Cells) == 0 || nameIdx < 0 || nameIdx >= len(row.Cells) {
					continue
				}
				id := strings.Trim(row.Cells[0], "` ")
				if !acIDRe.MatchString(id) {
					continue
				}
				ref := storyID + "/" + id
				title := strings.TrimSpace(row.Cells[nameIdx])
				if isUnsafeRuleName(title) {
					result.Unsafe = append(result.Unsafe, Finding{
						Path:     rel,
						Line:     row.Line,
						Ref:      ref,
						Kind:     "unsafe-rule-name",
						Expected: title,
					})
				} else if _, existed := seenAC[ref]; !existed {
					result.Titles[ref] = title
				}
				seenAC[ref] = struct{}{}
			}
		}
		seenEX := make(map[string]struct{})
		for _, tbl := range selectEXTables(tables) {
			acIdx := headerIndex(tbl.Headers, "AC")
			for _, row := range tbl.Rows {
				if len(row.Cells) == 0 || acIdx < 0 || acIdx >= len(row.Cells) {
					continue
				}
				id := strings.Trim(row.Cells[0], "` ")
				if !exIDRe.MatchString(id) {
					continue
				}
				ref := storyID + "/" + id
				if _, existed := seenEX[ref]; !existed {
					if parent, ok := extractSingleEXParentAC(storyID, row.Cells[acIdx]); ok {
						examples[ref] = parent
					}
					seenEX[ref] = struct{}{}
				}
			}
		}
	}
	for ex, ac := range examples {
		if title, ok := result.Titles[ac]; ok {
			result.Titles[ex] = title
		}
	}
	return result, nil
}

func surfacePaths(repoRoot string) ([]string, error) {
	docsDir := filepath.Join(repoRoot, docsRelDir)
	ok, err := verifyRealDir(docsDir, docsRelDir)
	if err != nil || !ok {
		return nil, err
	}
	var out []string
	err = filepath.WalkDir(docsDir, func(full string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(repoRoot, full)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if relSlash == storyRelDir {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".md") {
			out = append(out, relSlash)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

func resolveMergeBase(repoRoot, against string) (string, error) {
	if strings.HasPrefix(against, "-") {
		return "", fmt.Errorf("invalid --against revision %q: must not start with '-'", against)
	}
	cmd := exec.Command("git", "merge-base", against, "HEAD")
	cmd.Dir = repoRoot
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("cannot resolve merge-base against %q: %s", against, detail)
	}
	base := strings.TrimSpace(stdout.String())
	if base == "" {
		return "", fmt.Errorf("cannot resolve merge-base against %q: empty merge-base output", against)
	}
	return base, nil
}

func changedFiles(repoRoot, against string) (map[string]struct{}, error) {
	base, err := resolveMergeBase(repoRoot, against)
	if err != nil {
		return nil, err
	}
	changed := make(map[string]struct{})
	cmds := [][]string{
		{"diff", "--name-only", "-z", "--no-renames", base},
		{"ls-files", "--others", "--exclude-standard", "-z"},
	}
	for _, args := range cmds {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoRoot
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			detail := strings.TrimSpace(stderr.String())
			if detail == "" {
				detail = err.Error()
			}
			return nil, fmt.Errorf("git %s failed: %s", strings.Join(args, " "), detail)
		}
		for _, item := range bytes.Split(stdout.Bytes(), []byte{0}) {
			if len(item) > 0 {
				changed[filepath.ToSlash(string(item))] = struct{}{}
			}
		}
	}
	return changed, nil
}

func selectedPaths(repoRoot, against string) ([]string, error) {
	paths, err := surfacePaths(repoRoot)
	if err != nil || against == "" {
		return paths, err
	}
	changed, err := changedFiles(repoRoot, against)
	if err != nil {
		return nil, err
	}
	storyPrefix := storyRelDir + "/"
	for p := range changed {
		if strings.HasPrefix(p, storyPrefix) {
			return paths, nil
		}
	}
	var filtered []string
	for _, p := range paths {
		if _, ok := changed[p]; ok {
			filtered = append(filtered, p)
		}
	}
	return filtered, nil
}

func isASCIIWordOrDigit(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || pyre.IsDigit(r)
}

func hasValidRefBoundaries(s string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:start])
		if isASCIIWordOrDigit(r) {
			return false
		}
	}
	if end < len(s) {
		r, _ := utf8.DecodeRuneInString(s[end:])
		if isASCIIWordOrDigit(r) || r == '-' {
			return false
		}
	}
	return true
}

func extractSingleEXParentAC(storyID, cell string) (string, bool) {
	cleaned := strings.ReplaceAll(cell, "`", "")
	found := make(map[string]struct{})
	var single string
	for _, loc := range exACRefRe.FindAllStringSubmatchIndex(cleaned, -1) {
		if !hasValidRefBoundaries(cleaned, loc[0], loc[1]) {
			continue
		}
		if loc[2] < 0 && loc[0] > 0 && cleaned[loc[0]-1] == '/' {
			return "", false
		}
		if loc[2] >= 0 && cleaned[loc[2]:loc[3]] != storyID {
			return "", false
		}
		acID := cleaned[loc[4]:loc[5]]
		found[acID] = struct{}{}
		single = acID
	}
	if len(found) != 1 {
		return "", false
	}
	return storyID + "/" + single, true
}

func tableRowLineSet(full string, raw []byte) map[int]struct{} {
	doc := mdmodel.Parse(full, raw)
	lines := make(map[int]struct{})
	for _, tbl := range doc.Tables {
		lines[tbl.Line] = struct{}{}
		for _, row := range tbl.Rows {
			lines[row.Line] = struct{}{}
		}
		for _, row := range tbl.Malformed {
			lines[row.Line] = struct{}{}
		}
	}
	return lines
}

func splitAnchor(line string, inTableRow bool) (bare, rawAnchor, rest, anchorRef string, hasAnchorTitle bool) {
	loc := anchorCellRe.FindStringSubmatchIndex(line)
	if loc == nil && inTableRow {
		loc = bareAnchorCellRe.FindStringSubmatchIndex(line)
	}
	if loc == nil {
		return "", "", line, "", false
	}
	bare = line[loc[2]:loc[3]]
	anchorRef = line[loc[4]:loc[5]]
	hasAnchorTitle = loc[6] >= 0
	rawAnchor = line[:loc[8]]
	rest = line[loc[8]:]
	return bare, rawAnchor, rest, anchorRef, hasAnchorTitle
}

func lineFindings(rel string, number int, line string, titles map[string]string, inTableRow bool) []Finding {
	_, _, rest, anchorRef, hasAnchorTitle := splitAnchor(line, inTableRow)
	var findings []Finding
	if hasAnchorTitle {
		if _, known := titles[anchorRef]; known {
			findings = append(findings, Finding{
				Path: rel,
				Line: number,
				Ref:  anchorRef,
				Kind: "anchor-cell",
			})
		}
	}
	for _, loc := range referenceRe.FindAllStringSubmatchIndex(rest, -1) {
		if !hasValidRefBoundaries(rest, loc[2], loc[3]) {
			continue
		}
		ref := rest[loc[2]:loc[3]]
		expected, known := titles[ref]
		if !known {
			continue
		}
		hasTitle := loc[6] >= 0
		title := ""
		if hasTitle {
			title = rest[loc[6]:loc[7]]
		}
		if hasTitle && hasNestedACEXID(title) {
			findings = append(findings, Finding{
				Path:     rel,
				Line:     number,
				Ref:      ref,
				Kind:     "nested-id",
				Expected: expected,
			})
		} else if !hasTitle || title != expected {
			kind := "mismatch"
			if !hasTitle {
				kind = "missing"
			}
			findings = append(findings, Finding{
				Path:     rel,
				Line:     number,
				Ref:      ref,
				Kind:     kind,
				Expected: expected,
			})
		}
	}
	return findings
}

func fixLine(line string, titles map[string]string, inTableRow bool) string {
	bare, rawAnchor, rest, anchorRef, hasAnchorTitle := splitAnchor(line, inTableRow)
	lead := bare
	if hasAnchorTitle {
		if _, known := titles[anchorRef]; !known {
			lead = rawAnchor
		}
	}
	matches := referenceRe.FindAllStringSubmatchIndex(rest, -1)
	if len(matches) == 0 {
		return lead + rest
	}
	var b strings.Builder
	b.WriteString(lead)
	last := 0
	for _, loc := range matches {
		b.WriteString(rest[last:loc[0]])
		if !hasValidRefBoundaries(rest, loc[2], loc[3]) {
			b.WriteString(rest[loc[0]:loc[1]])
			last = loc[1]
			continue
		}
		ref := rest[loc[2]:loc[3]]
		tick := rest[loc[4]:loc[5]]
		if expected, ok := titles[ref]; ok {
			b.WriteString(ref)
			b.WriteString(tick)
			b.WriteString("〔")
			b.WriteString(expected)
			b.WriteString("〕")
		} else {
			b.WriteString(rest[loc[0]:loc[1]])
		}
		last = loc[1]
	}
	b.WriteString(rest[last:])
	return b.String()
}

func writeAtomicRegular(full, rel string, data []byte) error {
	info, err := os.Lstat(full)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: target is not a regular file", rel)
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".ssotctl-ac-titles-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, full); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func Scan(repoRoot, against string) ([]Finding, error) {
	story, err := CollectStoryTitles(repoRoot)
	if err != nil {
		return nil, err
	}
	paths, err := selectedPaths(repoRoot, against)
	if err != nil {
		return nil, err
	}
	findings := make([]Finding, 0, len(story.Unsafe))
	findings = append(findings, story.Unsafe...)
	for _, rel := range paths {
		full := filepath.Join(repoRoot, filepath.FromSlash(rel))
		raw, err := readUTF8File(full, rel)
		if err != nil {
			return nil, err
		}
		tableRows := tableRowLineSet(full, raw)
		for idx, span := range splitLinesKeepEndings(string(raw)) {
			_, inTable := tableRows[idx+1]
			findings = append(findings, lineFindings(rel, idx+1, span.body, story.Titles, inTable)...)
		}
	}
	return findings, nil
}

func Fix(repoRoot, against string) ([]string, error) {
	story, err := CollectStoryTitles(repoRoot)
	if err != nil {
		return nil, err
	}
	paths, err := selectedPaths(repoRoot, against)
	if err != nil {
		return nil, err
	}
	var rewritten []string
	for _, rel := range paths {
		full := filepath.Join(repoRoot, filepath.FromSlash(rel))
		raw, err := readUTF8File(full, rel)
		if err != nil {
			return nil, err
		}
		original := string(raw)
		tableRows := tableRowLineSet(full, raw)
		spans := splitLinesKeepEndings(original)
		var b strings.Builder
		b.Grow(len(original))
		for idx, span := range spans {
			_, inTable := tableRows[idx+1]
			b.WriteString(fixLine(span.body, story.Titles, inTable))
			b.WriteString(span.ending)
		}
		updated := b.String()
		if updated != original {
			if err := writeAtomicRegular(full, rel, []byte(updated)); err != nil {
				return nil, err
			}
			rewritten = append(rewritten, rel)
		}
	}
	return rewritten, nil
}

func Verify(repoRoot, against string) ([]report.Violation, error) {
	findings, err := Scan(repoRoot, against)
	if err != nil {
		return nil, err
	}
	violations := make([]report.Violation, 0, len(findings))
	for _, f := range findings {
		violations = append(violations, report.Violation{
			Rule: f.Rule(),
			File: f.Path,
			Line: f.Line,
			Msg:  f.Describe(),
		})
	}
	return violations, nil
}
