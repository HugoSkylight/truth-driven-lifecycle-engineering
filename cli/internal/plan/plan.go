package plan

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/l4"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

const (
	MergedMissingEvidence = "is missing merged target/revision evidence"
	MergedUnreachable     = "is not reachable from target"
	MergedWrongTarget     = "does not match declared target"
)

var (
	unitIDFullRe = regexp.MustCompile(`\AU-` + pyre.DigitClass + `{2}\z`)
	unitIDFindRe = regexp.MustCompile(`U-` + pyre.DigitClass + `{2}`)
	targetFullRe = regexp.MustCompile(`\A([^` + pyre.SpaceChars + "`@" + `]+)@[0-9a-f]{7,40}\z`)
	checkFullRe  = regexp.MustCompile(`\A(` + l4.IDPattern + `)(?:` + pyre.SpaceClass + `*(?:-|–|\.\.)` + pyre.SpaceClass + `*(` + l4.IDPattern + `))?\z`)
	groupSplitRe = regexp.MustCompile(`;|；|<br` + pyre.SpaceClass + `*/?>`)
	tokenSplitRe = regexp.MustCompile(`[,、;；]`)
	childIIDRe   = regexp.MustCompile(`#([0-9]+)`)
	mrIIDRe      = regexp.MustCompile(`!([0-9]+)`)

	leadingSecNumRe = regexp.MustCompile(`\A` + pyre.DigitClass + `+(?:\.` + pyre.DigitClass + `+)?\.` + pyre.SpaceClass + `*`)
	contractsHdrRe  = regexp.MustCompile(`(?im)^- Contracts:[ \t]*$`)
	contractItemRe  = regexp.MustCompile(`\A- ` + "`?" + `([^` + pyre.SpaceChars + "`" + `]+-contract\.md)` + "`?" + pyre.SpaceClass + `*\z`)
	targetLineRe    = regexp.MustCompile(`(?im)^[ \t]*[-*][ \t]*Target[ \t]*:[ \t]*([^\n]*?)[ \t]*$`)
	carrierScopeRe  = regexp.MustCompile(`(?m)^- Scope: ([^\n]+)$`)
	carrierRootMRRe = regexp.MustCompile(`(?m)^- Root MR: (?:` + "`?" + `!([1-9][0-9]*)` + "`?" + `|none)$`)
)

type MalformedTableError struct {
	Msg string
}

func (e *MalformedTableError) Error() string { return e.Msg }

type ViolationError struct {
	Msg string
}

func (e *ViolationError) Error() string { return e.Msg }

type Ref struct {
	Slug  string `json:"slug"`
	Check string `json:"check"`
}

type Unit struct {
	Identity         string
	Modules          []string
	WriteSurface     []string
	Contracts        string
	Dependencies     []string
	ChildIID         int
	MRIID            int
	RegressionChecks string
	Target           string
}

type UnitState struct {
	Unit       Unit
	State      string
	Reason     string
	MergeSHA   string
	Branches   map[string]struct{}
	Target     string
	Source     string
	Head       string
	MergedAt   string
	TargetBase string
}

type Carrier struct {
	Branch string `json:"branch"`
	MRIID  int    `json:"mr_iid"`
}

type Issue struct {
	IID         int      `json:"iid"`
	Description string   `json:"description"`
	Labels      []string `json:"labels"`
	State       string   `json:"state"`
}

type DiffRefs struct {
	StartSHA string `json:"start_sha"`
}

type MergeRequest struct {
	IID             int       `json:"iid"`
	State           string    `json:"state"`
	SourceProjectID int       `json:"source_project_id"`
	TargetProjectID int       `json:"target_project_id"`
	SourceBranch    string    `json:"source_branch"`
	TargetBranch    string    `json:"target_branch"`
	SHA             string    `json:"sha"`
	MergeCommitSHA  string    `json:"merge_commit_sha"`
	CommitSHA       string    `json:"commit_sha"`
	SquashCommitSHA string    `json:"squash_commit_sha"`
	MergedAt        string    `json:"merged_at"`
	Description     string    `json:"description"`
	DiffRefs        *DiffRefs `json:"diff_refs"`
}

type Project struct {
	ID            int    `json:"id"`
	DefaultBranch string `json:"default_branch"`
}

func ContractReferences(value string) ([]Ref, error) {
	cleaned := strings.ReplaceAll(value, "`", "")
	var result []Ref
	seen := make(map[Ref]struct{})
	for _, group := range groupSplitRe.Split(cleaned, -1) {
		slug := ""
		for _, rawToken := range strings.Split(group, ",") {
			token := pyTrimSpace(rawToken)
			lower := strings.ToLower(token)
			if lower == "" || lower == "none" || lower == "-" || lower == "—" {
				continue
			}
			if before, after, ok := strings.Cut(token, "/"); ok {
				slug, token = before, after
			}
			if !l4.SlugRe.MatchString(slug) || !checkFullRe.MatchString(token) {
				return nil, fmt.Errorf("invalid Contract reference %s", pyQuote(token))
			}
			ids, err := l4.ParseCheckIDs(token)
			if err != nil {
				return nil, err
			}
			sortedIDs := make([]string, 0, len(ids))
			for id := range ids {
				sortedIDs = append(sortedIDs, id)
			}
			slices.Sort(sortedIDs)
			for _, id := range sortedIDs {
				ref := Ref{Slug: slug, Check: id}
				if _, dup := seen[ref]; dup {
					continue
				}
				seen[ref] = struct{}{}
				result = append(result, ref)
			}
		}
	}
	return result, nil
}

func extractTokens(value string) []string {
	spans := l4.MarkdownCodeSpans(value)
	if len(spans) > 0 {
		return spans
	}
	var out []string
	for _, part := range tokenSplitRe.Split(value, -1) {
		trimmed := pyTrimSpace(part)
		if trimmed == "" || trimmed == "-" || trimmed == "none" || trimmed == "—" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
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
		ok := true
		for _, aliases := range required {
			if tableColIndex(tbl, aliases...) < 0 {
				ok = false
				break
			}
		}
		if ok {
			return tbl, true
		}
	}
	return mdmodel.Table{}, false
}

func ParseUnits(description string) ([]Unit, error) {
	doc := mdmodel.Parse("", []byte(description))
	sec, ok := findH2Section(doc, "Delivery DAG")
	if !ok {
		return nil, nil
	}
	tbl, ok := findTableWithHeaders(
		doc.TablesInSection(sec),
		[]string{"Unit"},
		[]string{"Modules"},
		[]string{"Write surface"},
		[]string{"Contract checks", "Contract / checks", "Contracts"},
		[]string{"Depends on"},
		[]string{"Track (!MR or #Child)", "Track"},
	)
	if !ok {
		return nil, nil
	}
	if len(tbl.Malformed) > 0 {
		return nil, &MalformedTableError{
			Msg: fmt.Sprintf("Delivery DAG malformed row: %s", strings.TrimSpace(tbl.Malformed[0].Raw)),
		}
	}
	result := make([]Unit, 0, len(tbl.Rows))
	for _, row := range tbl.Rows {
		cell := func(headers ...string) string {
			idx := tableColIndex(tbl, headers...)
			if idx < 0 || idx >= len(row.Cells) {
				return ""
			}
			return row.Cells[idx]
		}
		track := cell("Track (!MR or #Child)", "Track")
		var childIID, mrIID int
		if m := childIIDRe.FindStringSubmatch(track); m != nil {
			childIID, _ = strconv.Atoi(m[1])
		}
		if m := mrIIDRe.FindStringSubmatch(track); m != nil {
			mrIID, _ = strconv.Atoi(m[1])
		}
		deps := unitIDFindRe.FindAllString(cell("Depends on"), -1)
		result = append(result, Unit{
			Identity:         strings.Trim(cell("Unit"), "` "),
			Modules:          extractTokens(cell("Modules")),
			WriteSurface:     extractTokens(cell("Write surface")),
			Contracts:        cell("Contract checks", "Contract / checks", "Contracts"),
			Dependencies:     deps,
			ChildIID:         childIID,
			MRIID:            mrIID,
			RegressionChecks: cell("Regression checks"),
			Target:           strings.Trim(cell("Target"), "` "),
		})
	}
	return result, nil
}

func loadContracts(root string) ([]l4.Contract, error) {
	contractDir := filepath.Join(root, filepath.FromSlash(l4.ContractRoot))
	var paths []string
	err := filepath.WalkDir(contractDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), "-contract.md") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	slices.Sort(paths)
	contracts := make([]l4.Contract, 0, len(paths))
	for _, p := range paths {
		c, err := l4.ParseContract(p)
		if err != nil {
			return nil, err
		}
		contracts = append(contracts, c)
	}
	return contracts, nil
}

func ValidateUnits(root string, units []Unit) ([]string, error) {
	if len(units) == 0 {
		return []string{"Delivery Plan has no parseable Delivery DAG table"}, nil
	}
	allContracts, err := loadContracts(root)
	if err != nil {
		return nil, err
	}
	contracts := make(map[string][]l4.Contract)
	for _, c := range allContracts {
		contracts[c.Slug] = append(contracts[c.Slug], c)
	}

	idCounts := make(map[string]int, len(units))
	dependencies := make(map[string][]string, len(units))
	for _, u := range units {
		idCounts[u.Identity]++
		dependencies[u.Identity] = uniqueStrings(u.Dependencies)
	}
	carriers, err := l4.CarrierRegistry(root)
	if err != nil {
		return nil, err
	}

	var errs []string
	claims := make(map[string]map[Ref]struct{}, len(units))
	for _, u := range units {
		if !unitIDFullRe.MatchString(u.Identity) || idCounts[u.Identity] != 1 {
			errs = append(errs, fmt.Sprintf("invalid or duplicate Unit ID %s", u.Identity))
		}
		if len(u.Modules) == 0 || hasMissingKey(u.Modules, carriers) {
			errs = append(errs, fmt.Sprintf("%s: Modules must name existing modules", u.Identity))
		}
		if len(u.WriteSurface) == 0 {
			errs = append(errs, fmt.Sprintf("%s: Write surface is required", u.Identity))
		}
		if u.Target != "" && !targetFullRe.MatchString(u.Target) {
			errs = append(errs, fmt.Sprintf("%s: Target must be <branch>@<sha>", u.Identity))
		}
		for _, surface := range u.WriteSurface {
			if invalidWriteSurface(surface) {
				errs = append(errs, fmt.Sprintf("%s: invalid Write surface %s", u.Identity, surface))
			}
		}
		for _, dep := range u.Dependencies {
			if idCounts[dep] == 0 {
				errs = append(errs, fmt.Sprintf("%s: unknown dependency", u.Identity))
				break
			}
		}

		unitRefs, refErr := ContractReferences(u.Contracts)
		if refErr != nil {
			claims[u.Identity] = map[Ref]struct{}{}
			errs = append(errs, fmt.Sprintf("%s: %s", u.Identity, refErr.Error()))
		} else {
			claimSet := make(map[Ref]struct{}, len(unitRefs))
			for _, ref := range unitRefs {
				claimSet[ref] = struct{}{}
			}
			claims[u.Identity] = claimSet
			if len(claimSet) == 0 {
				errs = append(errs, fmt.Sprintf("%s: no ledger checks claimed", u.Identity))
			}
			regRefs, regErr := ContractReferences(u.RegressionChecks)
			if regErr != nil {
				claims[u.Identity] = map[Ref]struct{}{}
				errs = append(errs, fmt.Sprintf("%s: %s", u.Identity, regErr.Error()))
			} else {
				combined := make([]Ref, 0, len(unitRefs)+len(regRefs))
				combined = append(combined, unitRefs...)
				combined = append(combined, regRefs...)
				for _, ref := range combined {
					cands := contracts[ref.Slug]
					if len(cands) != 1 {
						errs = append(errs, fmt.Sprintf("%s: unknown or ambiguous Contract check %s/%s", u.Identity, ref.Slug, ref.Check))
						continue
					}
					if _, ok := l4.CheckIDs(cands[0])[ref.Check]; !ok {
						errs = append(errs, fmt.Sprintf("%s: unknown or ambiguous Contract check %s/%s", u.Identity, ref.Slug, ref.Check))
					}
				}
			}
		}
	}

	var ancestors func(identity string, seen map[string]struct{}) map[string]struct{}
	ancestors = func(identity string, seen map[string]struct{}) map[string]struct{} {
		if _, ok := seen[identity]; ok {
			errs = append(errs, fmt.Sprintf("Delivery DAG cycle at %s", identity))
			return map[string]struct{}{}
		}
		deps := dependencies[identity]
		result := make(map[string]struct{}, len(deps))
		for _, dep := range deps {
			result[dep] = struct{}{}
		}
		nextSeen := make(map[string]struct{}, len(seen)+1)
		for k := range seen {
			nextSeen[k] = struct{}{}
		}
		nextSeen[identity] = struct{}{}
		for _, dep := range deps {
			for anc := range ancestors(dep, nextSeen) {
				result[anc] = struct{}{}
			}
		}
		return result
	}

	prior := make(map[string]map[string]struct{}, len(units))
	for _, u := range units {
		prior[u.Identity] = ancestors(u.Identity, map[string]struct{}{})
	}

	for pos, left := range units {
		for _, right := range units[pos+1:] {
			if _, ok := prior[right.Identity][left.Identity]; ok {
				continue
			}
			if _, ok := prior[left.Identity][right.Identity]; ok {
				continue
			}
			if surfacesOverlap(left.WriteSurface, right.WriteSurface) {
				errs = append(errs, fmt.Sprintf("%s/%s: parallel Write surface overlap", left.Identity, right.Identity))
			}
			duplicated := intersectRefs(claims[left.Identity], claims[right.Identity])
			if len(duplicated) > 0 {
				errs = append(errs, fmt.Sprintf("%s/%s: parallel ledger claims overlap: %s", left.Identity, right.Identity, pyTupleList(duplicated)))
			}
		}
	}

	return uniqueStrings(errs), nil
}

func DeclaredContractPaths(description string) []string {
	doc := mdmodel.Parse("", []byte(description))
	sec, ok := findH2Section(doc, "Design baseline")
	if !ok {
		return nil
	}
	baseline := string(doc.SectionBody(sec))
	loc := contractsHdrRe.FindStringIndex(baseline)
	if loc == nil {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(baseline[loc[1]:], "\n") {
		if pyTrimSpace(line) == "" {
			continue
		}
		m := contractItemRe.FindStringSubmatch(line)
		if m == nil {
			break
		}
		paths = append(paths, m[1])
	}
	return uniqueStrings(paths)
}

func DeferredChecks(root string, units []Unit) (map[string][]string, error) {
	claims := make(map[string]map[string]struct{})
	for _, u := range units {
		refs, err := ContractReferences(u.Contracts)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			if claims[ref.Slug] == nil {
				claims[ref.Slug] = make(map[string]struct{})
			}
			claims[ref.Slug][ref.Check] = struct{}{}
		}
	}
	allContracts, err := loadContracts(root)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]string)
	for _, c := range allContracts {
		claimed, ok := claims[c.Slug]
		if !ok {
			continue
		}
		var diff []string
		for id := range l4.CheckIDs(c) {
			if _, ok := claimed[id]; !ok {
				diff = append(diff, id)
			}
		}
		slices.Sort(diff)
		result[c.Slug] = diff
	}
	return result, nil
}

func CoverageViolations(root, description string, units []Unit) ([]string, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	claims := make(map[Ref]struct{})
	for _, u := range units {
		refs, err := ContractReferences(u.Contracts)
		if err != nil {
			continue
		}
		for _, ref := range refs {
			claims[ref] = struct{}{}
		}
	}
	contractRoot, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(l4.ContractRoot)))
	if err != nil {
		return nil, err
	}
	if resolved, resolveErr := filepath.EvalSymlinks(contractRoot); resolveErr == nil {
		contractRoot = resolved
	}
	var errs []string
	for _, rel := range DeclaredContractPaths(description) {
		p := filepath.Join(root, filepath.FromSlash(l4.CurrentContractPath(rel, cfg.LegacyContractRoot)))
		target, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		if resolved, resolveErr := filepath.EvalSymlinks(target); resolveErr == nil {
			target = resolved
		}
		relTarget, err := filepath.Rel(contractRoot, target)
		if err != nil {
			return nil, err
		}
		if relTarget == ".." || strings.HasPrefix(relTarget, ".."+string(filepath.Separator)) {
			errs = append(errs, fmt.Sprintf("Design baseline Contracts path does not exist: %s", rel))
			continue
		}
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() {
			errs = append(errs, fmt.Sprintf("Design baseline Contracts path does not exist: %s", rel))
			continue
		}
		c, err := l4.ParseContract(p)
		if err != nil {
			return nil, err
		}
		covered := false
		for id := range l4.CheckIDs(c) {
			if _, ok := claims[Ref{Slug: c.Slug, Check: id}]; ok {
				covered = true
				break
			}
		}
		if !covered {
			errs = append(errs, fmt.Sprintf("%s: declared Contract has no claimed ledger checks", c.Slug))
		}
	}
	return errs, nil
}

func CheckDraftStructure(root, description string) ([]string, []Unit, error) {
	units, err := ParseUnits(description)
	if err != nil {
		return nil, nil, err
	}
	unitErrs, err := ValidateUnits(root, units)
	if err != nil {
		return nil, nil, err
	}
	covErrs, err := CoverageViolations(root, description, units)
	if err != nil {
		return nil, nil, err
	}
	errs := make([]string, 0, len(unitErrs)+len(covErrs))
	errs = append(errs, unitErrs...)
	errs = append(errs, covErrs...)
	return errs, units, nil
}

func DeclaredDeliveryTarget(description string) (string, error) {
	doc := mdmodel.Parse("", []byte(description))
	sec, ok := findH2Section(doc, "Design baseline")
	if !ok {
		return "", nil
	}
	m := targetLineRe.FindStringSubmatch(string(doc.SectionBody(sec)))
	if m == nil {
		return "", nil
	}
	target := targetFullRe.FindStringSubmatch(strings.Trim(m[1], "` "))
	if target == nil {
		return "", &ViolationError{Msg: "Design baseline Target must be <branch>@<sha>"}
	}
	return target[1], nil
}

func ParseCarrier(description, branch string, units []Unit) (*Carrier, error) {
	doc := mdmodel.Parse("", []byte(description))
	var rawSection string
	if sec, ok := findH2Section(doc, "Delivery carrier"); ok {
		rawSection = string(doc.SectionBody(sec))
	}
	lines := strings.Split(rawSection, "\n")
	for i, line := range lines {
		lines[i] = pyTrimSpace(line)
	}
	section := pyTrimSpace(strings.Join(lines, "\n"))

	hasUnitTarget := false
	for _, u := range units {
		if u.Target != "" {
			hasUnitTarget = true
			break
		}
	}
	if section == "" && !hasUnitTarget {
		return nil, nil
	}
	scope := carrierScopeRe.FindStringSubmatch(section)
	track := carrierRootMRRe.FindStringSubmatch(section)
	if branch == "" || scope == nil || strings.Trim(scope[1], "` ") == "" || track == nil {
		return nil, &ViolationError{Msg: "Delivery carrier requires a Design baseline Target, Scope and Root MR (!IID or none)"}
	}
	var iid int
	if track[1] != "" {
		iid, _ = strconv.Atoi(track[1])
	}
	tracked := make(map[int]struct{})
	for _, u := range units {
		if u.MRIID == 0 {
			continue
		}
		if _, dup := tracked[u.MRIID]; dup {
			return nil, &ViolationError{Msg: "Each Unit in an MR tree must track a distinct MR"}
		}
		tracked[u.MRIID] = struct{}{}
	}
	if _, clash := tracked[iid]; iid != 0 && clash {
		return nil, &ViolationError{Msg: "Root MR cannot also track a Unit"}
	}
	return &Carrier{Branch: branch, MRIID: iid}, nil
}

func invalidWriteSurface(surface string) bool {
	if surface == "*" || surface == "**" || surface == "/" || strings.HasPrefix(surface, "/") || filepath.IsAbs(surface) {
		return true
	}
	return slices.Contains(strings.Split(surface, "/"), "..")
}

func surfacesOverlap(left, right []string) bool {
	for _, a := range left {
		for _, b := range right {
			if l4.PrefixesOverlap(a, b) {
				return true
			}
		}
	}
	return false
}

func intersectRefs(a, b map[Ref]struct{}) []Ref {
	var out []Ref
	for ref := range a {
		if _, ok := b[ref]; ok {
			out = append(out, ref)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Slug != out[j].Slug {
			return out[i].Slug < out[j].Slug
		}
		return out[i].Check < out[j].Check
	})
	return out
}

func hasMissingKey(items []string, set map[string]struct{}) bool {
	for _, item := range items {
		if _, ok := set[item]; !ok {
			return true
		}
	}
	return false
}

func uniqueStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func pyTrimSpace(s string) string {
	return strings.TrimFunc(s, pyre.IsSpace)
}

func pyQuote(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte(quote)
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if byte(r) == quote && r < 128 {
				b.WriteByte('\\')
				b.WriteByte(quote)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte(quote)
	return b.String()
}

func pyTupleList(refs []Ref) string {
	parts := make([]string, len(refs))
	for i, r := range refs {
		parts[i] = fmt.Sprintf("(%s, %s)", pyQuote(r.Slug), pyQuote(r.Check))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func pyStringList(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = pyQuote(item)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
