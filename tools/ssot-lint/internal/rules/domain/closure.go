package domain

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

var (
	domainRequiredSections = []string{
		"## Context 使命",
		"## 所有权边界",
		"## 统一语言",
		"## 已确认领域模型",
		"## 不变量",
		"## 本地业务规则与状态",
	}
	domainForbiddenSections = []string{
		"## 领域服务",
		"## 仓库与工厂",
		"## L2 元素到 Context 所有权",
		"## 无跨域流转处置",
		"## 上下文关系",
		"## Data Flow 锚点",
	}
	moduleRequiredSections = []string{
		"## Ownership",
		"## Module architecture",
		"## Seams",
	}
	moduleForbiddenSections = []string{
		"## E2E topology",
		"## Data Flow alignment",
	}
	seamOpposite = map[string]string{
		"produces": "consumes",
		"consumes": "produces",
	}
	productionSuffixes = map[string]struct{}{
		".go": {}, ".rs": {}, ".ts": {}, ".tsx": {}, ".svelte": {}, ".js": {}, ".mjs": {}, ".cjs": {},
		".py": {}, ".proto": {}, ".sql": {}, ".ps1": {}, ".psm1": {}, ".sh": {}, ".cs": {},
		".wxs": {}, ".wxi": {}, ".html": {}, ".css": {}, ".c": {}, ".h": {},
	}

	storyFileRe       = regexp.MustCompile(`^(US-` + pyre.DigitClass + `{4})-.+\.md$`)
	qualifiedACRe     = regexp.MustCompile(`US-` + pyre.DigitClass + `{4}/AC-` + pyre.DigitClass + `{2}`)
	fullQualifiedACRe = regexp.MustCompile(`^US-` + pyre.DigitClass + `{4}/AC-` + pyre.DigitClass + `{2}$`)
	qualifiedL2Re     = regexp.MustCompile(`US-` + pyre.DigitClass + `{4}/(?:AC|EX)-` + pyre.DigitClass + `{2}`)
	markdownLinkRe    = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+\.md)\)`)
	acRowRe           = regexp.MustCompile(`^\|` + pyre.SpaceClass + "*`?(AC-" + pyre.DigitClass + `{2})` + "`?" + pyre.SpaceClass + `*\|`)
	exRowRe           = regexp.MustCompile(`^\|` + pyre.SpaceClass + "*`?(EX-" + pyre.DigitClass + `{2})` + "`?" + pyre.SpaceClass + `*\|`)
	invariantLineRe   = regexp.MustCompile("^- `(INV-" + pyre.DigitClass + `{2})` + "`[：:]" + pyre.SpaceClass + `*[^` + pyre.SpaceChars + `]`)
	moduleMetadataRe  = regexp.MustCompile(`^- \*\*(Carrier|Context|Capability|Runtime)\*\*:` + pyre.SpaceClass + `*(.*?)` + pyre.SpaceClass + `*$`)
	peerCarrierRe     = regexp.MustCompile("^(?:`([a-z][a-z0-9-]*)`|external:([a-z][a-z0-9-]*))$")
	seamRefItemRe     = regexp.MustCompile("^`([a-z][a-z0-9-]*)#([a-z][a-z0-9-]*)`$")
	pureSeamRefRe     = regexp.MustCompile("^`?[a-z][a-z0-9-]*#[a-z][a-z0-9-]*`?(?:" + pyre.SpaceClass + `*[、,，;；]` + pyre.SpaceClass + "*`?[a-z][a-z0-9-]*#[a-z][a-z0-9-]*`?)*$")
	nonProductionRe   = regexp.MustCompile(
		`(?:^|/)(?:tests?|__tests__|testdata|testutil|fixtures|e2e|third_party|vendor|node_modules)/` +
			`|_test\.go$|(?:^|/)test_[^/]*\.py$|_test\.py$|(?:^|/)conftest\.py$|\.tests\.ps1$` +
			`|\.(?:test|spec)\.(?:ts|tsx|js|mjs)$|\.d\.ts$|\.pb(?:\.[a-z]+)?\.go$`,
	)
	generatedHeaderRe = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)
	ownsLineRe        = regexp.MustCompile(`(?m)^- \*\*Owns\*\*:`)
	doesNotOwnLineRe  = regexp.MustCompile(`(?m)^- \*\*Does not own\*\*:`)
	derivedTitleRe    = regexp.MustCompile("(US-" + pyre.DigitClass + "{4}/(?:AC|EX)-" + pyre.DigitClass + "{2}`?)〔[^〕\\n]*〕")
)

func checkFullClosure(repoRoot string, domains []DomainDoc, modules []ModuleDoc) ([]report.Violation, error) {
	var violations []report.Violation
	defined, err := definedL2Elements(repoRoot)
	if err != nil {
		return nil, err
	}
	if len(domains) == 0 {
		violations = append(violations, report.Violation{
			Rule: "domain.empty",
			File: domainRelDir,
			Msg:  domainRelDir + " has no Bounded Context detail pages",
		})
	}

	domainOwners := make(map[string]map[string]struct{})
	domainSlugSet := make(map[string]struct{}, len(domains))
	domainSlugs := make([]string, 0, len(domains))

	for _, d := range domains {
		domainSlugSet[d.Slug] = struct{}{}
		domainSlugs = append(domainSlugs, d.Slug)
		text := string(d.Doc.Source)

		for _, heading := range domainRequiredSections {
			if !hasExactH2(d.Doc, heading) {
				violations = append(violations, report.Violation{
					Rule: "domain.section-missing",
					File: d.Rel,
					Msg:  fmt.Sprintf("%s must include %s", d.Rel, heading),
				})
			}
		}
		for _, forbidden := range domainForbiddenSections {
			if line, ok := findForbiddenH2(d.Doc, forbidden); ok {
				violations = append(violations, report.Violation{
					Rule: "domain.section-retired",
					File: d.Rel,
					Line: line,
					Msg:  fmt.Sprintf("%s must not include retired section %s", d.Rel, forbidden),
				})
			}
		}
		if !strings.Contains(text, retiredContextMark) {
			violations = append(violations, domainInvariantViolations(d)...)
		}
		anchors, rowViolations := domainRuleAnchors(d)
		violations = append(violations, rowViolations...)
		for anchor := range anchors {
			if domainOwners[anchor] == nil {
				domainOwners[anchor] = make(map[string]struct{})
			}
			domainOwners[anchor][d.Slug] = struct{}{}
		}
		refs := toSet(pyre.FindAllStrings(qualifiedL2Re, text, true, true))
		for _, missing := range sortedSetDiff(refs, defined) {
			violations = append(violations, report.Violation{
				Rule: "domain.missing-l2-anchor",
				File: d.Rel,
				Msg:  fmt.Sprintf("%s references missing L2 acceptance %s", d.Rel, missing),
			})
		}
	}

	for _, m := range modules {
		for _, heading := range moduleRequiredSections {
			if !hasExactH2(m.Doc, heading) {
				violations = append(violations, report.Violation{
					Rule: "module.section-missing",
					File: m.Rel,
					Msg:  fmt.Sprintf("%s must include %s", m.Rel, heading),
				})
			}
		}
		for _, forbidden := range moduleForbiddenSections {
			if line, ok := findForbiddenH2(m.Doc, forbidden); ok {
				violations = append(violations, report.Violation{
					Rule: "module.section-retired",
					File: m.Rel,
					Line: line,
					Msg:  fmt.Sprintf("%s must not include retired section %s", m.Rel, forbidden),
				})
			}
		}
	}

	readmeRel := path.Join(domainRelDir, "README.md")
	readmeDoc, err := parseOptionalFile(repoRoot, readmeRel)
	if err != nil {
		return nil, err
	}
	if len(domains) > 0 && readmeDoc == nil {
		violations = append(violations, report.Violation{
			Rule: "domain.readme-missing",
			File: readmeRel,
			Msg:  readmeRel + " is missing",
		})
	}
	if readmeDoc != nil {
		labelSet := make(map[string]struct{})
		if body, ok := exactH2Body(readmeDoc, domainReadmeIndexHeading); ok {
			for _, m := range markdownLinkRe.FindAllStringSubmatch(body, -1) {
				labelSet[posixStem(m[2])] = struct{}{}
			}
		}
		if !setsEqual(labelSet, domainSlugSet) {
			expectedSlugs := slices.Clone(domainSlugs)
			sort.Strings(expectedSlugs)
			actual := sortedMapKeys(labelSet)
			violations = append(violations, report.Violation{
				Rule: "domain.readme-index-mismatch",
				File: readmeRel,
				Msg: fmt.Sprintf(
					"docs/domain/README.md Context index differs: expected=%s; actual=%s",
					pyStringList(expectedSlugs),
					pyStringList(actual),
				),
			})
		}
	}

	ownerAnchors := make([]string, 0, len(domainOwners))
	for anchor := range domainOwners {
		ownerAnchors = append(ownerAnchors, anchor)
	}
	sort.Strings(ownerAnchors)
	for _, anchor := range ownerAnchors {
		if len(domainOwners[anchor]) > 1 {
			owners := sortedMapKeys(domainOwners[anchor])
			violations = append(violations, report.Violation{
				Rule: "domain.multiple-ac-owners",
				File: domainRelDir,
				Msg:  fmt.Sprintf("L2 acceptance %s has multiple Domain owners: %s", anchor, strings.Join(owners, ", ")),
			})
		}
	}

	required := make(map[string]struct{})
	for anchor := range defined {
		if fullQualifiedACRe.MatchString(anchor) {
			required[anchor] = struct{}{}
		}
	}
	ownedSet := make(map[string]struct{}, len(domainOwners))
	for anchor := range domainOwners {
		ownedSet[anchor] = struct{}{}
	}
	for _, anchor := range sortedSetDiff(required, ownedSet) {
		violations = append(violations, report.Violation{
			Rule: "domain.unowned-ac",
			File: domainRelDir,
			Msg:  fmt.Sprintf("L2 acceptance %s has no Domain owner", anchor),
		})
	}

	return dedupeViolations(violations), nil
}

func definedL2Elements(repoRoot string) (map[string]struct{}, error) {
	base := filepath.Join(repoRoot, filepath.FromSlash(userStoryRelDir))
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]struct{}{}, nil
		}
		return nil, fmt.Errorf("readdir %s: %w", userStoryRelDir, err)
	}
	result := make(map[string]struct{})
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") {
			continue
		}
		m := storyFileRe.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		storyID := m[1]
		rel := path.Join(userStoryRelDir, name)
		doc, err := mdmodel.ParseFile(filepath.Join(base, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		scanNonCodeLines(doc, func(line string, _ int) {
			if ac := acRowRe.FindStringSubmatch(line); ac != nil {
				result[storyID+"/"+ac[1]] = struct{}{}
			}
			if ex := exRowRe.FindStringSubmatch(line); ex != nil {
				result[storyID+"/"+ex[1]] = struct{}{}
			}
		})
	}
	return result, nil
}

func domainRuleAnchors(d DomainDoc) (map[string]struct{}, []report.Violation) {
	anchors := make(map[string]struct{})
	var violations []report.Violation
	secs := findH2Sections(d.Doc, "本地业务规则与状态")
	if len(secs) == 0 {
		return anchors, violations
	}
	rows := sectionTableLines(d.Doc, secs[0])
	if len(rows) == 0 {
		return anchors, violations
	}
	if strings.TrimSpace(rows[0].text) != domainRuleHeader {
		return anchors, []report.Violation{{
			Rule: "domain.rules-header",
			File: d.Rel,
			Line: rows[0].line,
			Msg:  fmt.Sprintf("%s 本地业务规则与状态表头不符合列契约: %s", d.Rel, domainRuleHeader),
		}}
	}
	if len(rows) < 2 {
		return anchors, violations
	}
	for _, row := range rows[2:] {
		cells := splitDomainCells(row.text)
		firstCell := ""
		var found []string
		if len(cells) > 0 {
			firstCell = cells[0]
			found = pyre.FindAllStrings(qualifiedACRe, firstCell, true, true)
		}
		if len(cells) != 2 || len(found) != 1 || firstCell != "`"+found[0]+"`" {
			violations = append(violations, report.Violation{
				Rule: "domain.rules-row-anchor",
				File: d.Rel,
				Line: row.line,
				Msg:  fmt.Sprintf("%s 本地业务规则与状态 row must reference exactly one `US-NNNN/AC-XX`: %s", d.Rel, firstCell),
			})
			continue
		}
		if cells[1] == "" || cells[1] == "-" {
			violations = append(violations, report.Violation{
				Rule: "domain.rules-row-empty",
				File: d.Rel,
				Line: row.line,
				Msg:  fmt.Sprintf("%s 本地业务规则与状态 row %s must describe the local rule", d.Rel, found[0]),
			})
		}
		anchors[found[0]] = struct{}{}
	}
	return anchors, violations
}

func domainInvariantViolations(d DomainDoc) []report.Violation {
	body, ok := exactH2Body(d.Doc, "## 不变量")
	if !ok {
		return []report.Violation{{
			Rule: "domain.invariants-empty",
			File: d.Rel,
			Msg:  d.Rel + " ## 不变量 must not be empty",
		}}
	}
	var lines []string
	for _, raw := range strings.Split(body, "\n") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) == 0 {
		return []report.Violation{{
			Rule: "domain.invariants-empty",
			File: d.Rel,
			Msg:  d.Rel + " ## 不变量 must not be empty",
		}}
	}
	var violations []report.Violation
	seen := make(map[string]struct{}, len(lines))
	for _, line := range lines {
		m := invariantLineRe.FindStringSubmatch(line)
		if m == nil {
			violations = append(violations, report.Violation{
				Rule: "domain.invariant-format",
				File: d.Rel,
				Msg:  fmt.Sprintf("%s ## 不变量 line must match `- `INV-NN`：<单条领域不变量>`: %s", d.Rel, line),
			})
			continue
		}
		invID := m[1]
		if _, dup := seen[invID]; dup {
			violations = append(violations, report.Violation{
				Rule: "domain.invariant-duplicate",
				File: d.Rel,
				Msg:  fmt.Sprintf("%s ## 不变量 duplicate invariant ID %s", d.Rel, invID),
			})
		}
		seen[invID] = struct{}{}
	}
	return violations
}

func checkModulePages(registrations map[string]Registration, modules []ModuleDoc) []report.Violation {
	var violations []report.Violation
	pageSet := make(map[string]struct{}, len(modules))
	for _, m := range modules {
		pageSet[m.Slug] = struct{}{}
	}
	regSet := make(map[string]struct{}, len(registrations))
	for carrier := range registrations {
		regSet[carrier] = struct{}{}
	}
	for _, carrier := range sortedSetDiff(regSet, pageSet) {
		violations = append(violations, report.Violation{
			Rule: "module.page-missing",
			File: registryRelPath,
			Msg:  fmt.Sprintf("%s: carrier %s 没有 module page %s/%s.md", registryRelPath, carrier, moduleRelDir, carrier),
		})
	}

	requiredKeys := []string{"Carrier", "Context", "Capability", "Runtime"}
	for _, m := range modules {
		expected, registered := registrations[m.Slug]
		if !registered {
			violations = append(violations, report.Violation{
				Rule: "module.page-unregistered",
				File: m.Rel,
				Msg:  fmt.Sprintf("%s: module page 未在 %s 承载登记表登记", m.Rel, registryRelPath),
			})
			continue
		}

		counts := make(map[string]int)
		meta := make(map[string]string)
		scanNonCodeLines(m.Doc, func(line string, _ int) {
			if mm := moduleMetadataRe.FindStringSubmatch(line); mm != nil {
				counts[mm[1]]++
				meta[mm[1]] = mm[2]
			}
		})
		var duplicated []string
		for key, c := range counts {
			if c > 1 {
				duplicated = append(duplicated, key)
			}
		}
		if len(duplicated) > 0 {
			sort.Strings(duplicated)
			violations = append(violations, report.Violation{
				Rule: "module.metadata-duplicate",
				File: m.Rel,
				Msg:  fmt.Sprintf("%s: metadata 重复声明 %s", m.Rel, strings.Join(duplicated, ", ")),
			})
			continue
		}
		var missing []string
		for _, key := range requiredKeys {
			if _, ok := meta[key]; !ok {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			violations = append(violations, report.Violation{
				Rule: "module.metadata-missing",
				File: m.Rel,
				Msg:  fmt.Sprintf("%s: 缺少 metadata %s", m.Rel, strings.Join(missing, ", ")),
			})
			continue
		}
		if strings.Trim(meta["Carrier"], "`") != m.Slug {
			violations = append(violations, report.Violation{
				Rule: "module.carrier-mismatch",
				File: m.Rel,
				Msg:  fmt.Sprintf("%s: Carrier %s 与文件名 %s 不一致", m.Rel, meta["Carrier"], m.Slug),
			})
		}

		actual := Registration{
			Context:    metadataItems(meta["Context"]),
			Capability: metadataItems(meta["Capability"]),
			Runtime:    strings.Trim(meta["Runtime"], "`"),
		}
		if !slices.Equal(actual.Context, expected.Context) {
			violations = append(violations, report.Violation{
				Rule: "module.context-mismatch",
				File: m.Rel,
				Msg: fmt.Sprintf(
					"%s: context 与承载登记表不一致: page=%s; registry=%s",
					m.Rel, formatFrozenset(actual.Context), formatFrozenset(expected.Context),
				),
			})
		}
		if !slices.Equal(actual.Capability, expected.Capability) {
			violations = append(violations, report.Violation{
				Rule: "module.capability-mismatch",
				File: m.Rel,
				Msg: fmt.Sprintf(
					"%s: capability 与承载登记表不一致: page=%s; registry=%s",
					m.Rel, formatFrozenset(actual.Capability), formatFrozenset(expected.Capability),
				),
			})
		}
		if actual.Runtime != expected.Runtime {
			violations = append(violations, report.Violation{
				Rule: "module.runtime-mismatch",
				File: m.Rel,
				Msg: fmt.Sprintf(
					"%s: runtime 与承载登记表不一致: page=%s; registry=%s",
					m.Rel, actual.Runtime, expected.Runtime,
				),
			})
		}

		selfNeedle := "`" + m.Slug + "`"
		hasSelfDoesNotOwn := false
		scanNonCodeLines(m.Doc, func(line string, _ int) {
			if strings.HasPrefix(line, "- **Does not own**") && strings.Contains(line, selfNeedle) {
				hasSelfDoesNotOwn = true
			}
		})
		if hasSelfDoesNotOwn {
			violations = append(violations, report.Violation{
				Rule: "module.does-not-own-self",
				File: m.Rel,
				Msg:  fmt.Sprintf("%s: Does not own 不得指向自身 `%s`", m.Rel, m.Slug),
			})
		}
	}
	return violations
}

func checkModulePrefixes(modules []ModuleDoc) []report.Violation {
	var violations []report.Violation
	for _, m := range modulesBySlug(modules) {
		for _, s := range m.Doc.Sections {
			if s.Level == 3 && s.Title == "路径前缀" {
				violations = append(violations, report.Violation{
					Rule: "module.path-prefix-table",
					File: m.Rel,
					Line: s.Line,
					Msg:  fmt.Sprintf("%s: 模块页不得维护 ### 路径前缀 表（归属由 %s 的 Root 列派生，共用 Runtime 的模块只在 ## Module architecture 用 owned 行声明目录根）", m.Rel, registryRelPath),
				})
				break
			}
		}
	}
	return violations
}

func moduleHasOwnedRow(doc *mdmodel.Doc) bool {
	for _, name := range []string{"Ownership", "Module architecture"} {
		sec, ok := findNormalizedH2Section(doc, name)
		if !ok {
			continue
		}
		for _, tbl := range doc.TablesInSection(sec) {
			for _, row := range tbl.Rows {
				if len(row.Cells) > 0 && strings.Trim(row.Cells[0], "` ") == "owned" {
					return true
				}
			}
		}
	}
	return false
}

func checkModuleOwnedDeclarations(registryDoc *mdmodel.Doc, registrations map[string]Registration, modules []ModuleDoc) []report.Violation {
	if registryDoc == nil {
		return nil
	}
	rtRoots, _ := parseRuntimeRoots(registryDoc)
	rtCarriers := make(map[string]int)
	for _, reg := range registrations {
		rtCarriers[reg.Runtime]++
	}
	var violations []report.Violation
	for _, m := range modulesBySlug(modules) {
		reg, ok := registrations[m.Slug]
		if !ok || rtCarriers[reg.Runtime] < 2 {
			continue
		}
		root := rtRoots[reg.Runtime]
		if root == "" || root == "-" {
			continue
		}
		if !moduleHasOwnedRow(m.Doc) {
			violations = append(violations, report.Violation{
				Rule: "module.owned-missing",
				File: m.Rel,
				Msg:  fmt.Sprintf("%s: runtime %s 承载多个 carrier，须在 ## Module architecture 用 owned 行声明本模块代码目录", m.Rel, reg.Runtime),
			})
		}
	}
	return violations
}

type seamRef struct {
	peer string
	seam string
}

func parseConsumedSeamRefs(value string) ([]seamRef, bool) {
	parts := strings.Split(value, "、")
	if len(parts) == 0 {
		return nil, false
	}
	refs := make([]seamRef, 0, len(parts))
	for _, part := range parts {
		m := seamRefItemRe.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return nil, false
		}
		refs = append(refs, seamRef{peer: m[1], seam: m[2]})
	}
	return refs, true
}

func parseModuleSeams(modules []ModuleDoc) (map[string]map[string]SeamDecl, []report.Violation) {
	seams := make(map[string]map[string]SeamDecl, len(modules))
	var violations []report.Violation

	for _, m := range modules {
		declared := make(map[string]SeamDecl)
		seams[m.Slug] = declared
		secs := findH2Sections(m.Doc, "Seams")
		if len(secs) == 0 {
			continue
		}
		rows := sectionTableLines(m.Doc, secs[0])
		if len(rows) == 0 {
			continue
		}
		if strings.TrimSpace(rows[0].text) != seamHeader {
			violations = append(violations, report.Violation{
				Rule: "seam.table-header",
				File: m.Rel,
				Line: rows[0].line,
				Msg:  fmt.Sprintf("%s: Seams 表头不符合列契约: %s", m.Rel, seamHeader),
			})
			continue
		}
		if len(rows) < 2 {
			continue
		}
		for i, row := range rows[2:] {
			number := i + 3
			cells := splitDomainCells(row.text)
			rowLoc := fmt.Sprintf("%s Seams 第 %d 行", m.Rel, number)
			if len(cells) != 4 {
				violations = append(violations, report.Violation{
					Rule: "seam.row-columns",
					File: m.Rel,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: 列数 %d != 4", rowLoc, len(cells)),
				})
				continue
			}
			direction, peerCell, nameCell, value := cells[0], cells[1], cells[2], cells[3]
			name := strings.Trim(nameCell, "`")
			peerMatch := peerCarrierRe.FindStringSubmatch(peerCell)
			if _, ok := seamOpposite[direction]; !ok {
				violations = append(violations, report.Violation{
					Rule: "seam.direction",
					File: m.Rel,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: Direction 必须是 produces 或 consumes: %s", rowLoc, direction),
				})
				continue
			}
			if peerMatch == nil {
				violations = append(violations, report.Violation{
					Rule: "seam.peer-format",
					File: m.Rel,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: Peer carrier 必须是 `slug` 或 external:<name>: %s", rowLoc, peerCell),
				})
				continue
			}
			if !slugRe.MatchString(name) {
				violations = append(violations, report.Violation{
					Rule: "seam.name-slug",
					File: m.Rel,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: Seam 不是 kebab slug: %s", rowLoc, nameCell),
				})
				continue
			}
			if _, dup := declared[name]; dup {
				violations = append(violations, report.Violation{
					Rule: "seam.name-duplicate",
					File: m.Rel,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: Seam 重复声明: %s", rowLoc, name),
				})
				continue
			}
			peer := peerMatch[1]
			if peer == "" {
				peer = "external:" + peerMatch[2]
			}

			if value == "" || value == "-" {
				violations = append(violations, report.Violation{
					Rule: "seam.value-empty",
					File: m.Rel,
					Line: row.line,
					Msg:  rowLoc + ": Value / Fact 不能为空",
				})
			} else if direction == "produces" || strings.HasPrefix(peer, "external:") {
				if pureSeamRefRe.MatchString(value) {
					violations = append(violations, report.Violation{
						Rule: "seam.value-pure-ref",
						File: m.Rel,
						Line: row.line,
						Msg:  fmt.Sprintf("%s: produces 或 external 接缝的 Value / Fact 必须是领域事实描述，不得仅写 `<carrier>#<seam>` 引用: %s", rowLoc, value),
					})
				}
			} else {
				refs, ok := parseConsumedSeamRefs(value)
				if !ok {
					violations = append(violations, report.Violation{
						Rule: "seam.consumes-ref-format",
						File: m.Rel,
						Line: row.line,
						Msg:  fmt.Sprintf("%s: 内部 consumes 的 Value / Fact 必须且只能是 `<peer>#<peer-seam>` 引用（多条以 `、` 分隔）: %s", rowLoc, value),
					})
				} else {
					for _, ref := range refs {
						if ref.peer != peer {
							violations = append(violations, report.Violation{
								Rule: "seam.consumes-ref-peer",
								File: m.Rel,
								Line: row.line,
								Msg:  fmt.Sprintf("%s: 内部 consumes 引用 `%s#%s` 的 carrier 必须等于 Peer carrier `%s`", rowLoc, ref.peer, ref.seam, peer),
							})
						}
					}
				}
			}

			declared[name] = SeamDecl{
				Direction: direction,
				Peer:      peer,
				Value:     value,
				Line:      row.line,
			}
		}
	}
	return seams, violations
}

func checkSeamReciprocity(registryDoc *mdmodel.Doc, modules []ModuleDoc) []report.Violation {
	seams, violations := parseModuleSeams(modules)
	components, _ := ReadComponentRegistry(registryDoc)
	for _, carrier := range components.Order {
		reg := components.Entries[carrier]
		peers := make(map[string]struct{})
		for _, decl := range seams[carrier] {
			peers[decl.Peer] = struct{}{}
		}
		for _, provider := range reg.ExternalProviders {
			if _, ok := peers[provider]; !ok {
				violations = append(violations, report.Violation{
					Rule: "seam.external-provider-missing",
					File: registryRelPath,
					Msg:  fmt.Sprintf("%s: %s: external provider %s has no external Seam evidence", registryRelPath, carrier, provider),
				})
			}
		}
	}

	type seamEdge struct {
		module    string
		direction string
		peer      string
	}
	answered := make(map[seamEdge]struct{})
	for module, declared := range seams {
		for _, decl := range declared {
			answered[seamEdge{module: module, direction: decl.Direction, peer: decl.Peer}] = struct{}{}
		}
	}

	type seamKey struct {
		module string
		name   string
	}
	consumedProduces := make(map[seamKey]struct{})

	moduleNames := make([]string, 0, len(seams))
	for name := range seams {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)

	for _, module := range moduleNames {
		loc := path.Join(moduleRelDir, module+".md")
		declared := seams[module]
		names := make([]string, 0, len(declared))
		for n := range declared {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			decl := declared[name]
			label := loc + "#" + name
			if strings.HasPrefix(decl.Peer, "external:") {
				continue
			}
			if decl.Peer == module {
				violations = append(violations, report.Violation{
					Rule: "seam.self-loop",
					File: loc,
					Line: decl.Line,
					Msg:  fmt.Sprintf("%s: seam 指向自身: %s %s", label, decl.Direction, decl.Peer),
				})
				continue
			}
			peerSeams, hasPeer := seams[decl.Peer]
			if !hasPeer {
				violations = append(violations, report.Violation{
					Rule: "seam.peer-missing",
					File: loc,
					Line: decl.Line,
					Msg:  fmt.Sprintf("%s: seam %s 的 peer %s 没有 module page", label, decl.Direction, decl.Peer),
				})
				continue
			}
			opp := seamOpposite[decl.Direction]
			if _, ok := answered[seamEdge{module: decl.Peer, direction: opp, peer: module}]; !ok {
				violations = append(violations, report.Violation{
					Rule: "seam.unreciprocated",
					File: loc,
					Line: decl.Line,
					Msg:  fmt.Sprintf("%s: seam %s %s 未被对方以 %s %s 对等声明", label, decl.Direction, decl.Peer, opp, module),
				})
			}
			if decl.Direction == "consumes" {
				refs, _ := parseConsumedSeamRefs(decl.Value)
				for _, ref := range refs {
					if ref.peer != decl.Peer {
						continue
					}
					peerEntry, exists := peerSeams[ref.seam]
					if !exists {
						violations = append(violations, report.Violation{
							Rule: "seam.consumes-target-missing",
							File: loc,
							Line: decl.Line,
							Msg:  fmt.Sprintf("%s: 内部 consumes 引用的上游接缝 `%s#%s` 在 %s/%s.md 中不存在", label, decl.Peer, ref.seam, moduleRelDir, decl.Peer),
						})
						continue
					}
					if peerEntry.Direction != "produces" || peerEntry.Peer != module {
						violations = append(violations, report.Violation{
							Rule: "seam.consumes-target-mismatch",
							File: loc,
							Line: decl.Line,
							Msg: fmt.Sprintf(
								"%s: 内部 consumes 引用的 `%s#%s` 必须在 %s/%s.md 中声明为 produces `%s`（当前为 %s %s）",
								label, decl.Peer, ref.seam, moduleRelDir, decl.Peer, module, peerEntry.Direction, peerEntry.Peer,
							),
						})
						continue
					}
					consumedProduces[seamKey{module: decl.Peer, name: ref.seam}] = struct{}{}
				}
			}
		}
	}

	for _, module := range moduleNames {
		loc := path.Join(moduleRelDir, module+".md")
		declared := seams[module]
		names := make([]string, 0, len(declared))
		for n := range declared {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			decl := declared[name]
			if decl.Direction != "produces" || strings.HasPrefix(decl.Peer, "external:") || decl.Peer == module {
				continue
			}
			if _, hasPeer := seams[decl.Peer]; !hasPeer {
				continue
			}
			if _, consumed := consumedProduces[seamKey{module: module, name: name}]; !consumed {
				violations = append(violations, report.Violation{
					Rule: "seam.produces-unconsumed",
					File: loc,
					Line: decl.Line,
					Msg:  fmt.Sprintf("%s#%s: 内部 produces 接缝 `%s#%s` 未被 %s/%s.md 的任何 consumes 行在 Value / Fact 中引用", loc, name, module, name, moduleRelDir, decl.Peer),
				})
			}
		}
	}

	return violations
}

func externalContextSlugs(repoRoot string) (map[string]struct{}, error) {
	readmeDoc, err := parseOptionalFile(repoRoot, path.Join(domainRelDir, "README.md"))
	if err != nil || readmeDoc == nil {
		return nil, err
	}
	startIdx := -1
	for i, s := range readmeDoc.Sections {
		if s.Level == 3 && s.Heading == externalContextHeading {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return nil, nil
	}
	bodyStart := readmeDoc.Sections[startIdx].BodyStart
	bodyEnd := len(readmeDoc.Source)
	for j := startIdx + 1; j < len(readmeDoc.Sections); j++ {
		if readmeDoc.Sections[j].Level <= 2 {
			bodyEnd = readmeDoc.Sections[j].HeadingStart
			break
		}
	}
	slugs := make(map[string]struct{})
	pos := bodyStart
	for pos < bodyEnd {
		lineEnd := pos
		for lineEnd < bodyEnd && readmeDoc.Source[lineEnd] != '\n' {
			lineEnd++
		}
		next := lineEnd
		if next < bodyEnd && readmeDoc.Source[next] == '\n' {
			next++
		}
		if !readmeDoc.InCodeBlock(pos) {
			line := string(readmeDoc.Source[pos:lineEnd])
			if strings.HasPrefix(line, "|") {
				for _, cell := range splitDomainCells(line) {
					for _, m := range markdownLinkRe.FindAllStringSubmatch(cell, -1) {
						target := m[2]
						if slash := strings.LastIndexByte(target, '/'); slash >= 0 {
							target = target[slash+1:]
						}
						target = strings.TrimSuffix(target, ".md")
						if slugRe.MatchString(target) {
							slugs[target] = struct{}{}
						}
					}
				}
			}
		}
		pos = next
	}
	return slugs, nil
}

func checkExternalContextAcceptance(repoRoot string, domains []DomainDoc) ([]report.Violation, error) {
	external, err := externalContextSlugs(repoRoot)
	if err != nil || len(external) == 0 {
		return nil, err
	}
	var violations []report.Violation
	for _, d := range domainsBySlug(domains) {
		if _, ok := external[d.Slug]; !ok {
			continue
		}
		anchors, _ := domainRuleAnchors(d)
		for _, anchor := range sortedMapKeys(anchors) {
			violations = append(violations, report.Violation{
				Rule: "domain.external-context-ac",
				File: d.Rel,
				Msg:  fmt.Sprintf("%s: 外部 Context 不得拥有 L2 AC：%s", d.Rel, anchor),
			})
		}
	}
	return violations, nil
}

func checkUnownedProductionFiles(repoRoot string, cfg config.Config, registryDoc *mdmodel.Doc, overrideFiles []string) ([]report.Violation, error) {
	if registryDoc == nil {
		return []report.Violation{{
			Rule: "ownership.file-missing",
			File: registryRelPath,
			Msg:  registryRelPath + ": 文件不存在",
		}}, nil
	}
	runtimeRoots, runtimeErrors := parseRuntimeRoots(registryDoc)
	if len(runtimeErrors) > 0 {
		return runtimeErrors, nil
	}

	var declaredRoots []string
	for _, v := range runtimeRoots {
		if v != "-" {
			declaredRoots = append(declaredRoots, v)
		}
	}
	if len(declaredRoots) == 0 && !cfg.HasProductRoots {
		return nil, nil
	}

	var productRoots []string
	if cfg.HasProductRoots {
		productRoots = cfg.ProductRoots
	} else {
		rootSet := make(map[string]struct{}, len(declaredRoots))
		for _, r := range declaredRoots {
			top, _, _ := strings.Cut(r, "/")
			rootSet[top+"/"] = struct{}{}
		}
		productRoots = sortedMapKeys(rootSet)
	}

	var candidates []string
	if overrideFiles != nil {
		candidates = append(candidates, overrideFiles...)
	} else {
		tracked, err := trackedFiles(repoRoot)
		if err != nil {
			return []report.Violation{{
				Rule: "ownership.git-ls-files-failed",
				File: registryRelPath,
				Msg:  fmt.Sprintf("无法列出受版本控制的文件，未归属规则未执行: %v", err),
			}}, nil
		}
		candidates = tracked
	}
	sort.Strings(candidates)

	exemptRoots := make([]string, 0, len(cfg.UnownedExemptRoots))
	for k := range cfg.UnownedExemptRoots {
		exemptRoots = append(exemptRoots, k)
	}
	sortedPendingKeys := make([]string, 0, len(cfg.UnownedPending))
	for k := range cfg.UnownedPending {
		sortedPendingKeys = append(sortedPendingKeys, k)
	}
	sort.Strings(sortedPendingKeys)
	pendingOrder := cfg.UnownedPendingOrder
	if len(pendingOrder) == 0 && len(sortedPendingKeys) > 0 {
		pendingOrder = sortedPendingKeys
	}
	var violations []report.Violation
	pendingHits := make(map[string]struct{})

	for _, p := range candidates {
		if !hasAnyPrefix(p, productRoots) {
			continue
		}
		if _, ok := productionSuffixes[posixSuffix(p)]; !ok {
			continue
		}
		if isNonProductionPath(p) {
			continue
		}
		if matchesAnyRoot(p, exemptRoots) || matchesAnyRoot(p, cfg.NonProductionRoots) {
			continue
		}
		covered := false
		for _, declared := range declaredRoots {
			if prefixCovers(declared, p) {
				covered = true
				break
			}
		}
		if !covered {
			full := filepath.Join(repoRoot, filepath.FromSlash(p))
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				if data, rerr := os.ReadFile(full); rerr == nil {
					normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
					normalized = bytes.ReplaceAll(normalized, []byte("\r"), []byte("\n"))
					if generatedHeaderRe.Match(normalized) {
						continue
					}
				}
			}
		}
		var pending []string
		for _, entry := range pendingOrder {
			if p == entry || strings.HasPrefix(p, entry+"/") {
				pending = append(pending, entry)
			}
		}
		if len(pending) > 0 {
			for _, entry := range pending {
				pendingHits[entry] = struct{}{}
			}
			if covered {
				violations = append(violations, report.Violation{
					Rule: "ownership.unowned-pending-covered",
					File: p,
					Msg:  fmt.Sprintf("%s: 已被 %s 运行载体 Root 覆盖，须从待裁决清单 unowned_pending 删除 %s", p, registryRelPath, pending[0]),
				})
			}
			continue
		}
		if covered {
			continue
		}
		violations = append(violations, report.Violation{
			Rule: "ownership.unowned-production-file",
			File: p,
			Msg:  fmt.Sprintf("%s: 生产源文件不在 %s 任何运行载体 Root 目录下", p, registryRelPath),
		})
	}

	for _, entry := range sortedPendingKeys {
		if _, hit := pendingHits[entry]; !hit {
			cfgFile := cfg.ConfigPath
			if cfgFile == "" {
				cfgFile = config.ConfigRelPath
			}
			violations = append(violations, report.Violation{
				Rule: "ownership.unowned-pending-stale",
				File: cfgFile,
				Msg:  fmt.Sprintf("待裁决清单 unowned_pending 条目 %s 已无未归属的生产源文件，须删除", entry),
			})
		}
	}
	return violations, nil
}

func trackedFiles(repoRoot string) ([]string, error) {
	cmd := exec.Command("git", "-C", repoRoot, "ls-files", "-z", "--", ".", ":(exclude,attr:filter=lfs)")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	raw := bytes.Split(out, []byte{0})
	files := make([]string, 0, len(raw))
	for _, item := range raw {
		if len(item) > 0 {
			files = append(files, string(item))
		}
	}
	return files, nil
}

func resolveMergeBase(repoRoot, against string) (string, error) {
	if against == "" || strings.HasPrefix(against, "-") {
		return "", fmt.Errorf("invalid git ref: %s", pyRepr(against))
	}
	cmd := exec.Command("git", "merge-base", against, "HEAD")
	cmd.Dir = repoRoot
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	base := strings.TrimSpace(stdout.String())
	if err != nil || base == "" {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = base
		}
		if detail == "" {
			detail = "git merge-base failed"
		}
		return "", fmt.Errorf("cannot resolve merge-base against %s: %s", pyRepr(against), detail)
	}
	return base, nil
}

func gitShowBatch(repoRoot, rev string, rels []string) (map[string]string, error) {
	out := make(map[string]string, len(rels))
	if len(rels) == 0 {
		return out, nil
	}
	var stdin bytes.Buffer
	for _, rel := range rels {
		stdin.WriteString(rev)
		stdin.WriteByte(':')
		stdin.WriteString(rel)
		stdin.WriteByte('\n')
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = repoRoot
	cmd.Stdin = &stdin
	raw, err := cmd.Output()
	if err != nil {
		detail := ""
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			detail = strings.TrimSpace(string(exitErr.Stderr))
		}
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("cannot read base: git cat-file --batch: %s", detail)
	}
	r := bufio.NewReader(bytes.NewReader(raw))
	for _, rel := range rels {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("cannot read base: git cat-file --batch truncated output for %s:%s", rev, rel)
		}
		hdr = strings.TrimRight(hdr, "\r\n")
		if strings.HasSuffix(hdr, " missing") || strings.HasSuffix(hdr, " ambiguous") {
			continue
		}
		fields := strings.Fields(hdr)
		if len(fields) != 3 {
			return nil, fmt.Errorf("cannot read base: git cat-file --batch malformed header for %s:%s", rev, rel)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 {
			return nil, fmt.Errorf("cannot read base: git cat-file --batch invalid size for %s:%s", rev, rel)
		}
		buf := make([]byte, size)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, fmt.Errorf("cannot read base: git cat-file --batch truncated content for %s:%s", rev, rel)
		}
		_, _ = r.ReadByte()
		if fields[1] == "blob" {
			out[rel] = strings.ReplaceAll(strings.ReplaceAll(string(buf), "\r\n", "\n"), "\r", "\n")
		}
	}
	return out, nil
}

func buildDomainForbiddenTechRe(domains []DomainDoc, registrations map[string]Registration, registryDoc *mdmodel.Doc) *regexp.Regexp {
	domainSet := make(map[string]struct{}, len(domains))
	for _, d := range domains {
		domainSet[d.Slug] = struct{}{}
	}
	slugs := make(map[string]struct{})
	for carrier := range registrations {
		if _, isDomain := domainSet[carrier]; !isDomain {
			slugs[carrier] = struct{}{}
		}
	}
	if registryDoc != nil {
		roots, _ := parseRuntimeRoots(registryDoc)
		for rt := range roots {
			if _, isDomain := domainSet[rt]; !isDomain {
				slugs[rt] = struct{}{}
			}
		}
	}
	if len(slugs) == 0 {
		return nil
	}
	termSet := make(map[string]struct{}, len(slugs)*2)
	for slug := range slugs {
		termSet[slug] = struct{}{}
		termSet[strings.ReplaceAll(slug, "-", "")] = struct{}{}
	}
	terms := make([]string, 0, len(termSet))
	for t := range termSet {
		terms = append(terms, t)
	}
	sort.Slice(terms, func(i, j int) bool {
		if len(terms[i]) != len(terms[j]) {
			return len(terms[i]) > len(terms[j])
		}
		return terms[i] < terms[j]
	})
	quoted := make([]string, len(terms))
	for i, t := range terms {
		quoted[i] = regexp.QuoteMeta(t)
	}
	return regexp.MustCompile(`(?i)(?:` + strings.Join(quoted, "|") + `)`)
}

func findTechTerm(re *regexp.Regexp, line string) (string, bool) {
	if re == nil {
		return "", false
	}
	offset := 0
	for offset < len(line) {
		loc := re.FindStringIndex(line[offset:])
		if loc == nil {
			return "", false
		}
		start := offset + loc[0]
		end := offset + loc[1]
		leftOK := start == 0 || !isASCIIAlphaNumDash(line[start-1])
		rightOK := end == len(line) || !isASCIIAlphaNumDash(line[end])
		if leftOK && rightOK {
			return line[start:end], true
		}
		offset = start + 1
	}
	return "", false
}

func isASCIIAlphaNumDash(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '-'
}

func withoutDerivedTitles(text string) string {
	return derivedTitleRe.ReplaceAllString(text, "$1")
}

func checkIncrementalDomainHygiene(
	repoRoot, base string,
	domains []DomainDoc,
	registrations map[string]Registration,
	registryDoc *mdmodel.Doc,
) ([]report.Violation, error) {
	var violations []report.Violation
	techRe := buildDomainForbiddenTechRe(domains, registrations, registryDoc)
	orderedDomains := domainsBySlug(domains)
	rels := make([]string, len(orderedDomains))
	for i, d := range orderedDomains {
		rels[i] = d.Rel
	}
	oldTexts, err := gitShowBatch(repoRoot, base, rels)
	if err != nil {
		return nil, err
	}
	for _, d := range orderedDomains {
		text := withoutDerivedTitles(string(d.Doc.Source))
		oldText := withoutDerivedTitles(oldTexts[d.Rel])
		if oldText == text {
			continue
		}
		oldLines := make(map[string]struct{})
		for _, raw := range strings.Split(oldText, "\n") {
			if trimmed := strings.TrimSpace(raw); trimmed != "" {
				oldLines[trimmed] = struct{}{}
			}
		}
		for idx, raw := range strings.Split(text, "\n") {
			line := strings.TrimSpace(raw)
			if line == "" {
				continue
			}
			if _, existed := oldLines[line]; existed {
				continue
			}
			if matched, ok := findTechTerm(techRe, line); ok {
				violations = append(violations, report.Violation{
					Rule: "domain.incremental-tech-term",
					File: d.Rel,
					Line: idx + 1,
					Msg:  fmt.Sprintf("%s: Domain must not introduce technical term `%s`: %s", d.Rel, matched, line),
				})
			}
		}
	}
	return violations, nil
}

func checkIncrementalModuleHygiene(repoRoot, base string, modules []ModuleDoc) ([]report.Violation, error) {
	var violations []report.Violation
	orderedModules := modulesBySlug(modules)
	rels := make([]string, len(orderedModules))
	for i, m := range orderedModules {
		rels[i] = m.Rel
	}
	oldTexts, err := gitShowBatch(repoRoot, base, rels)
	if err != nil {
		return nil, err
	}
	for _, m := range orderedModules {
		text := withoutDerivedTitles(string(m.Doc.Source))
		oldText := withoutDerivedTitles(oldTexts[m.Rel])
		if oldText == text {
			continue
		}
		newOwnership, _ := exactH2Body(m.Doc, "## Ownership")
		newOwnership = strings.TrimSpace(withoutDerivedTitles(newOwnership))
		oldOwnership := ""
		if oldText != "" {
			oldDoc := mdmodel.Parse(m.Rel, []byte(oldText))
			oldOwnership, _ = exactH2Body(oldDoc, "## Ownership")
			oldOwnership = strings.TrimSpace(oldOwnership)
		}
		if oldText == "" || newOwnership != oldOwnership {
			if !ownsLineRe.MatchString(newOwnership) || !doesNotOwnLineRe.MatchString(newOwnership) {
				violations = append(violations, report.Violation{
					Rule: "module.incremental-ownership-shape",
					File: m.Rel,
					Msg:  fmt.Sprintf("%s: ## Ownership must include both `- **Owns**:` and `- **Does not own**:`", m.Rel),
				})
			}
		}
	}
	return violations, nil
}

func hasExactH2(doc *mdmodel.Doc, heading string) bool {
	for _, s := range doc.Sections {
		if s.Level == 2 && s.Heading == heading {
			return true
		}
	}
	return false
}

func exactH2Body(doc *mdmodel.Doc, heading string) (string, bool) {
	for _, s := range doc.Sections {
		if s.Level == 2 && s.Heading == heading {
			return string(doc.SectionBody(s)), true
		}
	}
	return "", false
}

func findForbiddenH2(doc *mdmodel.Doc, forbidden string) (int, bool) {
	for _, s := range doc.Sections {
		if s.Level != 2 {
			continue
		}
		if strings.HasPrefix(s.Heading, forbidden) {
			if len(s.Heading) == len(forbidden) || pyre.HasWordBoundary(s.Heading, len(forbidden)) {
				return s.Line, true
			}
		}
	}
	return 0, false
}

func scanNonCodeLines(doc *mdmodel.Doc, fn func(line string, lineNum int)) {
	pos := 0
	n := len(doc.Source)
	for pos < n {
		lineEnd := pos
		for lineEnd < n && doc.Source[lineEnd] != '\n' {
			lineEnd++
		}
		next := lineEnd
		if next < n && doc.Source[next] == '\n' {
			next++
		}
		if !doc.InCodeBlock(pos) {
			fn(string(doc.Source[pos:lineEnd]), doc.LineAt(pos))
		}
		pos = next
	}
}

func prefixCovers(prefix, p string) bool {
	if strings.HasSuffix(prefix, "/*") {
		return path.Dir(p) == strings.TrimSuffix(prefix, "/*")
	}
	return strings.HasPrefix(p, prefix+"/")
}

func isNonProductionPath(p string) bool {
	if nonProductionRe.MatchString(p) {
		return true
	}
	return strings.HasSuffix(p, "_gen.go") && !strings.HasSuffix(p, "/wire_gen.go")
}

func posixSuffix(p string) string {
	base := path.Base(p)
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot == len(base)-1 {
		return ""
	}
	if strings.TrimLeft(base[:dot], ".") == "" {
		return ""
	}
	return base[dot:]
}

func posixStem(p string) string {
	base := path.Base(p)
	suffix := posixSuffix(base)
	return strings.TrimSuffix(base, suffix)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func matchesAnyRoot(p string, roots []string) bool {
	for _, r := range roots {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, it := range items {
		out[it] = struct{}{}
	}
	return out
}

func sortedMapKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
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
