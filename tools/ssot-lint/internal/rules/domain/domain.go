package domain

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

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

const (
	registryRelPath          = "docs/architecture/ownership.md"
	architectureRelPath      = "docs/architecture/system-overview.md"
	domainRelDir             = "docs/domain"
	moduleRelDir             = "docs/architecture/modules"
	userStoryRelDir          = "docs/user-story"
	registryHeader           = "| Carrier | Context | Capability | Runtime | Backing Components | External Providers |"
	runtimeHeader            = "| runtime | Root | 含义 |"
	capabilitySection        = "架构能力闭集"
	capabilityHeader         = "| Stable capability | 架构能力 | 责任 | 不拥有 |"
	processSection           = "生产执行拓扑闭集"
	processHeader            = "| Stable execution | Kind | 生命周期关系 | 当前职责 | 不拥有 |"
	compositionRootSection   = "生产组合根闭集"
	compositionRootHeader    = "| Process | Composition Root Carrier | Runtime | Kind | 组装责任 | 负边界 |"
	retiredContextMark       = "类别:**退役 Context**"
	splitPendingMark         = "pending-split"
	domainRuleHeader         = "| L2 验收 | 本地承载说明 |"
	seamHeader               = "| Direction | Peer carrier | Seam | Value / Fact |"
	externalContextHeading   = "### External Context"
	domainReadmeIndexHeading = "## Bounded Context 总表（派生索引）"
)

var (
	compositionRootKinds = []string{"pure", "process-module"}

	slugRe             = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	carrierCellRe      = regexp.MustCompile("^`?([a-z0-9-]+)`?" + `(?:` + pyre.SpaceClass + `*` + "`\\*`)?$")
	separatorRe        = regexp.MustCompile(`^\|[-| :]+\|$`)
	separatorCellRe    = regexp.MustCompile(`^:?-{3,}:?$`)
	externalProviderRe = regexp.MustCompile(`^external:[a-z][a-z0-9-]*$`)
	leadingSecNumRe    = regexp.MustCompile(`^\d+(?:\.\d+)?\.\s*`)
)

type Registration struct {
	Context    []string
	Capability []string
	Runtime    string
}

type ComponentRegistration struct {
	Carrier           string
	BackingComponents []string
	ExternalProviders []string
}

type ComponentRegistry struct {
	Order   []string
	Entries map[string]ComponentRegistration
}

type SeamDecl struct {
	Direction string
	Peer      string
	Value     string
	Line      int
}

type DomainDoc struct {
	Slug string
	Rel  string
	Doc  *mdmodel.Doc
}

type ModuleDoc struct {
	Slug string
	Rel  string
	Doc  *mdmodel.Doc
}

type TraceResult struct {
	Anchor       string   `json:"anchor"`
	DomainOwners []string `json:"domain_owners"`
}

type rawTableLine struct {
	text string
	line int
}

type tableSpec struct {
	docPath     string
	sectionName string
	label       string
	header      string
	ncols       int
	sepMsg      string
	emptyMsg    string
	unique      bool
}

func Verify(repoRoot string, cfg config.Config, against string) ([]report.Violation, error) {
	domains, err := loadDomainDocs(repoRoot)
	if err != nil {
		return nil, err
	}
	modules, err := loadModuleDocs(repoRoot)
	if err != nil {
		return nil, err
	}

	violations, registrations, registryDoc, err := checkOwnership(repoRoot, domains)
	if err != nil {
		return nil, err
	}
	closureViolations, err := checkFullClosure(repoRoot, domains, modules)
	if err != nil {
		return nil, err
	}
	violations = append(violations, closureViolations...)
	violations = append(violations, checkModulePages(registrations, modules)...)
	violations = append(violations, checkModulePrefixes(modules)...)
	violations = append(violations, checkModuleOwnedDeclarations(registryDoc, registrations, modules)...)
	violations = append(violations, checkSeamReciprocity(registryDoc, modules)...)

	extViolations, err := checkExternalContextAcceptance(repoRoot, domains)
	if err != nil {
		return nil, err
	}
	violations = append(violations, extViolations...)

	unownedViolations, err := checkUnownedProductionFiles(repoRoot, cfg, registryDoc, nil)
	if err != nil {
		return nil, err
	}
	violations = append(violations, unownedViolations...)

	if against != "" {
		base, err := resolveMergeBase(repoRoot, against)
		if err != nil {
			return nil, err
		}
		domainIncremental, err := checkIncrementalDomainHygiene(repoRoot, base, domains, registrations, registryDoc)
		if err != nil {
			return nil, err
		}
		violations = append(violations, domainIncremental...)
		moduleIncremental, err := checkIncrementalModuleHygiene(repoRoot, base, modules)
		if err != nil {
			return nil, err
		}
		violations = append(violations, moduleIncremental...)
	}

	return dedupeViolations(violations), nil
}

func VerifyProductionOwnership(repoRoot string, cfg config.Config) ([]report.Violation, error) {
	registryDoc, err := parseOptionalFile(repoRoot, registryRelPath)
	if err != nil {
		return nil, err
	}
	violations, err := checkUnownedProductionFiles(repoRoot, cfg, registryDoc, nil)
	if err != nil {
		return nil, err
	}
	return dedupeViolations(violations), nil
}

func ValidateTraceAnchor(anchor string) bool {
	return fullQualifiedACRe.MatchString(anchor)
}

func TraceAnchors(repoRoot string, anchors []string) ([]TraceResult, error) {
	domains, err := loadDomainDocs(repoRoot)
	if err != nil {
		return nil, err
	}
	orderedDomains := domainsBySlug(domains)
	results := make([]TraceResult, 0, len(anchors))
	for _, anchor := range anchors {
		owners := []string{}
		for _, d := range orderedDomains {
			found, _ := domainRuleAnchors(d)
			if _, ok := found[anchor]; ok {
				owners = append(owners, d.Rel)
			}
		}
		results = append(results, TraceResult{
			Anchor:       anchor,
			DomainOwners: owners,
		})
	}
	return results, nil
}

func ReadComponentRegistry(doc *mdmodel.Doc) (ComponentRegistry, []report.Violation) {
	empty := ComponentRegistry{Entries: map[string]ComponentRegistration{}}
	if doc == nil {
		return empty, []report.Violation{{
			Rule: "component.registry-missing",
			File: registryRelPath,
			Msg:  registryRelPath + ": missing carrier registration table",
		}}
	}

	sec, ok := findNormalizedH2Section(doc, "承载登记表")
	var regTable *mdmodel.Table
	if ok {
		regTable = findValidTable(doc, doc.TablesInSection(sec), [][]string{
			{"Carrier"},
			{"Backing Components"},
			{"External Providers"},
		})
	}
	if regTable == nil {
		return empty, []report.Violation{{
			Rule: "component.columns-missing",
			File: registryRelPath,
			Msg:  registryRelPath + ": missing component registration columns",
		}}
	}

	allowed := make(map[string]struct{})
	if compTable := findValidTable(doc, doc.Tables, [][]string{{"Component"}}); compTable != nil {
		compIdx := tableColIndex(compTable, "Component")
		for _, row := range compTable.Rows {
			if !hasPipeBounds(row.Raw) {
				continue
			}
			allowed[strings.Trim(row.Cells[compIdx], "` ")] = struct{}{}
		}
	}

	type regErr struct {
		detail string
		line   int
		rule   string
	}
	var regErrors []regErr
	for _, m := range regTable.Malformed {
		if m.Line == regTable.Line+1 || !hasPipeBounds(m.Raw) {
			continue
		}
		regErrors = append(regErrors, regErr{
			detail: fmt.Sprintf("malformed registration row %s", pyRepr(strings.TrimSpace(m.Raw))),
			line:   m.Line,
			rule:   "component.malformed-row",
		})
	}
	carrierIdx := tableColIndex(regTable, "Carrier")
	backingIdx := tableColIndex(regTable, "Backing Components")
	providersIdx := tableColIndex(regTable, "External Providers")

	type nsEntry struct {
		owner    string
		kind     string
		previous string
		wildcard bool
	}
	var namespaces []nsEntry
	result := ComponentRegistry{Entries: make(map[string]ComponentRegistration, len(regTable.Rows))}

	for _, row := range regTable.Rows {
		if !hasPipeBounds(row.Raw) {
			continue
		}
		carrier := strings.Trim(strings.ReplaceAll(row.Cells[carrierIdx], "`*`", ""), "` ")
		backing := row.Cells[backingIdx]
		providers := row.Cells[providersIdx]
		values := componentItems(backing)
		providerValues := componentItems(providers)

		if _, dup := result.Entries[carrier]; dup {
			regErrors = append(regErrors, regErr{
				detail: "duplicate carrier " + carrier,
				line:   row.Line,
				rule:   "component.duplicate-carrier",
			})
		} else {
			result.Order = append(result.Order, carrier)
		}

		for _, cell := range []string{backing, providers} {
			parts := splitTrimBacktickSpace(cell)
			items := componentItems(cell)
			if len(items) == 0 && !(len(parts) == 1 && parts[0] == "none") {
				regErrors = append(regErrors, regErr{
					detail: carrier + ": empty component cell must be explicit none",
					line:   row.Line,
					rule:   "component.explicit-none",
				})
			} else if slices.Contains(parts, "none") && len(items) > 0 {
				regErrors = append(regErrors, regErr{
					detail: carrier + ": none cannot accompany components",
					line:   row.Line,
					rule:   "component.none-with-items",
				})
			}
		}

		for _, value := range values {
			component, namespace, _ := strings.Cut(value, ":")
			if _, ok := allowed[component]; !ok {
				regErrors = append(regErrors, regErr{
					detail: fmt.Sprintf("%s: unregistered component %s", carrier, component),
					line:   row.Line,
					rule:   "component.unregistered",
				})
			}
			if namespace != "" {
				wildcard := strings.HasSuffix(namespace, "*")
				prefix := strings.TrimSuffix(namespace, "*")
				for _, prev := range namespaces {
					prevPrefix := strings.TrimSuffix(prev.previous, "*")
					overlap := namespace == prev.previous ||
						(wildcard && strings.HasPrefix(prevPrefix, prefix)) ||
						(prev.wildcard && strings.HasPrefix(prefix, prevPrefix))
					if prev.kind == component && overlap {
						regErrors = append(regErrors, regErr{
							detail: fmt.Sprintf(
								"overlapping backing namespaces %s (%s) and %s:%s (%s)",
								value, carrier, prev.kind, prev.previous, prev.owner,
							),
							line: row.Line,
							rule: "component.namespace-overlap",
						})
					}
				}
				namespaces = append(namespaces, nsEntry{
					owner:    carrier,
					kind:     component,
					previous: namespace,
					wildcard: wildcard,
				})
			}
		}

		for _, provider := range providerValues {
			if !externalProviderRe.MatchString(provider) {
				regErrors = append(regErrors, regErr{
					detail: fmt.Sprintf("invalid external provider %s", pyRepr(provider)),
					line:   row.Line,
					rule:   "component.invalid-provider",
				})
			}
		}

		result.Entries[carrier] = ComponentRegistration{
			Carrier:           carrier,
			BackingComponents: values,
			ExternalProviders: providerValues,
		}
	}

	sort.SliceStable(regErrors, func(i, j int) bool {
		return regErrors[i].detail < regErrors[j].detail
	})
	violations := make([]report.Violation, len(regErrors))
	for i, e := range regErrors {
		violations[i] = report.Violation{
			Rule: e.rule,
			File: registryRelPath,
			Line: e.line,
			Msg:  registryRelPath + ": " + e.detail,
		}
	}
	return result, violations
}

func checkOwnership(repoRoot string, domains []DomainDoc) ([]report.Violation, map[string]Registration, *mdmodel.Doc, error) {
	registrations := make(map[string]Registration)
	var violations []report.Violation

	registryDoc, err := parseOptionalFile(repoRoot, registryRelPath)
	if err != nil {
		return nil, registrations, nil, err
	}
	if registryDoc == nil {
		return []report.Violation{{
			Rule: "ownership.file-missing",
			File: registryRelPath,
			Msg:  registryRelPath + ": 文件不存在",
		}}, registrations, nil, nil
	}

	archDoc, err := parseOptionalFile(repoRoot, architectureRelPath)
	if err != nil {
		return nil, registrations, registryDoc, err
	}
	if archDoc == nil {
		return []report.Violation{{
			Rule: "architecture.file-missing",
			File: architectureRelPath,
			Msg:  architectureRelPath + ": 文件不存在",
		}}, registrations, registryDoc, nil
	}

	runtimeRoots, runtimeErrors := parseRuntimeRoots(registryDoc)
	violations = append(violations, runtimeErrors...)
	if len(runtimeRoots) == 0 {
		violations = append(violations, report.Violation{
			Rule: "ownership.runtime-closed-set",
			File: registryRelPath,
			Msg:  registryRelPath + ": 运行载体闭集缺失或不可解析",
		})
		return violations, registrations, registryDoc, nil
	}

	capabilities := map[string]struct{}{}
	if len(findH2Sections(archDoc, capabilitySection)) > 0 {
		var capabilityErrors []report.Violation
		capabilities, capabilityErrors = parseArchitectureCapabilities(archDoc)
		violations = append(violations, capabilityErrors...)
	}

	processes := map[string]struct{}{}
	topologyEnabled := len(findH2Sections(archDoc, processSection)) > 0 || len(findH2Sections(registryDoc, compositionRootSection)) > 0
	if topologyEnabled {
		var processErrors []report.Violation
		processes, processErrors = parseArchitectureProcesses(archDoc)
		violations = append(violations, processErrors...)
	}

	retired := make(map[string]struct{})
	contexts := make(map[string]struct{})
	for _, d := range domains {
		if strings.Contains(string(d.Doc.Source), retiredContextMark) {
			retired[d.Slug] = struct{}{}
		} else {
			contexts[d.Slug] = struct{}{}
		}
	}

	regSections := findH2Sections(registryDoc, "承载登记表")
	if len(regSections) == 0 {
		violations = append(violations, report.Violation{
			Rule: "ownership.section-missing",
			File: registryRelPath,
			Msg:  registryRelPath + ": 缺少 '## 承载登记表' 节",
		})
		return violations, registrations, registryDoc, nil
	}
	rows := sectionTableLines(registryDoc, regSections[0])
	if len(rows) == 0 || rows[0].text != registryHeader {
		violations = append(violations, report.Violation{
			Rule: "ownership.table-header",
			File: registryRelPath,
			Line: firstLineOrSection(rows, regSections[0]),
			Msg:  fmt.Sprintf("%s: 登记表表头不符合列契约: %s", registryRelPath, registryHeader),
		})
		return violations, registrations, registryDoc, nil
	}
	if len(rows) < 2 || !separatorRe.MatchString(rows[1].text) {
		violations = append(violations, report.Violation{
			Rule: "ownership.table-separator",
			File: registryRelPath,
			Line: rows[0].line,
			Msg:  registryRelPath + ": 登记表缺少表头分隔行",
		})
		return violations, registrations, registryDoc, nil
	}
	if len(rows) < 3 {
		violations = append(violations, report.Violation{
			Rule: "ownership.table-empty",
			File: registryRelPath,
			Line: rows[0].line,
			Msg:  registryRelPath + ": 登记表没有任何登记行",
		})
		return violations, registrations, registryDoc, nil
	}

	seen := make(map[string]int)
	for i, row := range rows[2:] {
		number := i + 3
		cells := splitDomainCells(row.text)
		loc := fmt.Sprintf("%s 登记表第 %d 行", registryRelPath, number)
		if len(cells) != 6 {
			violations = append(violations, report.Violation{
				Rule: "ownership.row-columns",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 列数 %d != 6", loc, len(cells)),
			})
			continue
		}
		carrierCell, contextCell, capabilityCell, runtime := cells[0], cells[1], cells[2], cells[3]
		m := carrierCellRe.FindStringSubmatch(carrierCell)
		carrier := carrierCell
		if m != nil {
			carrier = m[1]
		}
		validCarrier := m != nil && slugRe.MatchString(carrier)
		if !validCarrier {
			violations = append(violations, report.Violation{
				Rule: "ownership.carrier-slug",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: carrier 不是 kebab slug: %s", loc, carrierCell),
			})
		}
		if first, dup := seen[carrier]; dup {
			violations = append(violations, report.Violation{
				Rule: "ownership.carrier-duplicate",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: carrier 重复登记: %s(首见第 %d 行)", loc, carrier, first),
			})
		} else {
			seen[carrier] = number
		}

		rowContexts := metadataItems(contextCell)
		rowCapabilities := metadataItems(capabilityCell)
		if validCarrier {
			if _, exists := registrations[carrier]; !exists {
				registrations[carrier] = Registration{
					Context:    rowContexts,
					Capability: rowCapabilities,
					Runtime:    runtime,
				}
			}
		}
		if len(rowContexts) == 0 && len(rowCapabilities) == 0 {
			violations = append(violations, report.Violation{
				Rule: "ownership.context-and-capability-empty",
				File: registryRelPath,
				Line: row.line,
				Msg:  loc + ": Context 与 Capability 不能同时为 -",
			})
		}
		for _, ctxItem := range rowContexts {
			if _, isRetired := retired[ctxItem]; isRetired {
				violations = append(violations, report.Violation{
					Rule: "ownership.retired-context",
					File: registryRelPath,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: 退役 Context 不得登记 carrier: %s", loc, ctxItem),
				})
			}
		}
		for _, ctxItem := range rowContexts {
			_, isActive := contexts[ctxItem]
			_, isRetired := retired[ctxItem]
			if !isActive && !isRetired {
				violations = append(violations, report.Violation{
					Rule: "ownership.unknown-context",
					File: registryRelPath,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: context 不是 docs/domain slug: %s", loc, ctxItem),
				})
			}
		}
		for _, capItem := range rowCapabilities {
			if _, ok := capabilities[capItem]; !ok {
				violations = append(violations, report.Violation{
					Rule: "ownership.unknown-capability",
					File: registryRelPath,
					Line: row.line,
					Msg:  fmt.Sprintf("%s: architecture capability 不在闭集: %s", loc, capItem),
				})
			}
		}
		if _, ok := runtimeRoots[runtime]; !ok {
			violations = append(violations, report.Violation{
				Rule: "ownership.unknown-runtime",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: runtime 不在闭集: %s", loc, runtime),
			})
		}
	}

	violations = append(violations, carrierCardinalityViolations(registryDoc, rows)...)

	seenContexts := make(map[string]struct{})
	seenCapabilities := make(map[string]struct{})
	carrierRuntimes := make(map[string]string, len(registrations))
	for carrier, item := range registrations {
		carrierRuntimes[carrier] = item.Runtime
		for _, c := range item.Context {
			seenContexts[c] = struct{}{}
		}
		for _, c := range item.Capability {
			seenCapabilities[c] = struct{}{}
		}
	}
	for _, ctx := range sortedSetDiff(contexts, seenContexts) {
		violations = append(violations, report.Violation{
			Rule: "ownership.context-missing-carrier",
			File: registryRelPath,
			Msg:  fmt.Sprintf("%s: Context 缺少 carrier: %s", registryRelPath, ctx),
		})
	}
	for _, capName := range sortedSetDiff(capabilities, seenCapabilities) {
		violations = append(violations, report.Violation{
			Rule: "ownership.capability-missing-carrier",
			File: registryRelPath,
			Msg:  fmt.Sprintf("%s: architecture capability 缺少 carrier: %s", registryRelPath, capName),
		})
	}

	runtimes := make(map[string]struct{}, len(runtimeRoots))
	for rt := range runtimeRoots {
		runtimes[rt] = struct{}{}
	}
	if topologyEnabled {
		violations = append(violations, validateCompositionRoots(registryDoc, carrierRuntimes, runtimes, processes)...)
	}
	_, compErrors := ReadComponentRegistry(registryDoc)
	violations = append(violations, compErrors...)
	return violations, registrations, registryDoc, nil
}

func extractTable(doc *mdmodel.Doc, spec tableSpec) ([]rawTableLine, []report.Violation) {
	sections := findH2Sections(doc, spec.sectionName)
	if len(sections) == 0 {
		return nil, []report.Violation{{
			Rule: "table.section-missing",
			File: spec.docPath,
			Msg:  fmt.Sprintf("%s: 缺少 '## %s' 节", spec.docPath, spec.sectionName),
		}}
	}
	if spec.unique && len(sections) != 1 {
		return nil, []report.Violation{{
			Rule: "table.section-duplicate",
			File: spec.docPath,
			Line: sections[1].Line,
			Msg:  fmt.Sprintf("%s: '%s' 节必须恰好出现一次", spec.docPath, spec.sectionName),
		}}
	}
	rows := sectionTableLines(doc, sections[0])
	if len(rows) == 0 || rows[0].text != spec.header {
		return nil, []report.Violation{{
			Rule: "table.header-mismatch",
			File: spec.docPath,
			Line: firstLineOrSection(rows, sections[0]),
			Msg:  fmt.Sprintf("%s: %s表头不符合列契约: %s", spec.docPath, spec.label, spec.header),
		}}
	}
	if spec.ncols > 0 {
		var cells []string
		if len(rows) >= 2 {
			cells = splitDomainCells(rows[1].text)
		}
		badSep := len(cells) != spec.ncols
		if !badSep {
			for _, cell := range cells {
				if !separatorCellRe.MatchString(cell) {
					badSep = true
					break
				}
			}
		}
		if badSep {
			return nil, []report.Violation{{
				Rule: "table.separator-invalid",
				File: spec.docPath,
				Line: rows[0].line,
				Msg:  fmt.Sprintf("%s: %s", spec.docPath, spec.sepMsg),
			}}
		}
	} else if len(rows) < 2 || !separatorRe.MatchString(rows[1].text) {
		return nil, []report.Violation{{
			Rule: "table.separator-missing",
			File: spec.docPath,
			Line: rows[0].line,
			Msg:  fmt.Sprintf("%s: %s缺少表头分隔行", spec.docPath, spec.label),
		}}
	}
	if spec.emptyMsg != "" && len(rows) < 3 {
		return nil, []report.Violation{{
			Rule: "table.empty",
			File: spec.docPath,
			Line: rows[0].line,
			Msg:  fmt.Sprintf("%s: %s", spec.docPath, spec.emptyMsg),
		}}
	}
	return rows, nil
}

func parseRuntimeRoots(doc *mdmodel.Doc) (map[string]string, []report.Violation) {
	rows, errs := extractTable(doc, tableSpec{
		docPath:     registryRelPath,
		sectionName: "运行载体闭集",
		label:       "运行载体闭集",
		header:      runtimeHeader,
	})
	if len(errs) > 0 {
		return map[string]string{}, errs
	}
	var violations []report.Violation
	roots := make(map[string]string)
	for i, row := range rows[2:] {
		number := i + 3
		cells := splitDomainCells(row.text)
		loc := fmt.Sprintf("%s 运行载体闭集第 %d 行", registryRelPath, number)
		if len(cells) != 3 {
			violations = append(violations, report.Violation{
				Rule: "ownership.runtime-columns",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 列数 %d != 3", loc, len(cells)),
			})
			continue
		}
		runtime, rootCell, meaning := cells[0], cells[1], cells[2]
		if !slugRe.MatchString(runtime) {
			violations = append(violations, report.Violation{
				Rule: "ownership.runtime-slug",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: runtime 不是 kebab slug: %s", loc, runtime),
			})
			continue
		}
		if _, dup := roots[runtime]; dup {
			violations = append(violations, report.Violation{
				Rule: "ownership.runtime-duplicate",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: runtime 重复登记: %s", loc, runtime),
			})
			continue
		}
		rootDir := strings.TrimSpace(strings.Trim(rootCell, "`"))
		if rootDir == "" {
			violations = append(violations, report.Violation{
				Rule: "ownership.runtime-root-empty",
				File: registryRelPath,
				Line: row.line,
				Msg:  loc + ": Root 不能为空（无独立生产目录填 `-`）",
			})
			continue
		}
		if rootDir != "-" && (strings.HasPrefix(rootDir, "/") || strings.HasSuffix(rootDir, "/") || hasParentSegment(rootDir)) {
			violations = append(violations, report.Violation{
				Rule: "ownership.runtime-root-invalid",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 非法 Root 目录: %s", loc, rootCell),
			})
			continue
		}
		if meaning == "" {
			violations = append(violations, report.Violation{
				Rule: "ownership.runtime-meaning-empty",
				File: registryRelPath,
				Line: row.line,
				Msg:  loc + ": 含义不能为空",
			})
		}
		roots[runtime] = rootDir
	}
	return roots, violations
}

func parseArchitectureCapabilities(doc *mdmodel.Doc) (map[string]struct{}, []report.Violation) {
	rows, errs := extractTable(doc, tableSpec{
		docPath:     architectureRelPath,
		sectionName: capabilitySection,
		label:       "架构能力表",
		header:      capabilityHeader,
		emptyMsg:    "架构能力表没有任何能力",
		unique:      true,
	})
	if len(errs) > 0 {
		return map[string]struct{}{}, errs
	}
	var violations []report.Violation
	values := make(map[string]struct{})
	for i, row := range rows[2:] {
		number := i + 3
		cells := splitDomainCells(row.text)
		loc := fmt.Sprintf("%s 架构能力表第 %d 行", architectureRelPath, number)
		if len(cells) != 4 {
			violations = append(violations, report.Violation{
				Rule: "architecture.capability-columns",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 列数 %d != 4", loc, len(cells)),
			})
			continue
		}
		capability, displayName, duty, forbidden := cells[0], cells[1], cells[2], cells[3]
		if !slugRe.MatchString(capability) {
			violations = append(violations, report.Violation{
				Rule: "architecture.capability-slug",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: capability 不是 kebab slug: %s", loc, capability),
			})
		}
		if _, dup := values[capability]; dup {
			violations = append(violations, report.Violation{
				Rule: "architecture.capability-duplicate",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: capability 重复登记: %s", loc, capability),
			})
		}
		values[capability] = struct{}{}
		if displayName == "" || duty == "" || forbidden == "" {
			violations = append(violations, report.Violation{
				Rule: "architecture.capability-empty",
				File: architectureRelPath,
				Line: row.line,
				Msg:  loc + ": 架构能力名称、责任与负边界不能为空",
			})
		}
	}
	return values, violations
}

func parseArchitectureProcesses(doc *mdmodel.Doc) (map[string]struct{}, []report.Violation) {
	rows, errs := extractTable(doc, tableSpec{
		docPath:     architectureRelPath,
		sectionName: processSection,
		label:       "生产执行拓扑表",
		header:      processHeader,
		ncols:       5,
		sepMsg:      "生产执行拓扑表缺少合法的五列表头分隔行",
		emptyMsg:    "生产执行拓扑表没有任何执行角色",
		unique:      true,
	})
	if len(errs) > 0 {
		return map[string]struct{}{}, errs
	}
	var violations []report.Violation
	values := make(map[string]struct{})
	for i, row := range rows[2:] {
		number := i + 3
		cells := splitDomainCells(row.text)
		loc := fmt.Sprintf("%s 生产执行拓扑表第 %d 行", architectureRelPath, number)
		if len(cells) != 5 {
			violations = append(violations, report.Violation{
				Rule: "architecture.process-columns",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 列数 %d != 5", loc, len(cells)),
			})
			continue
		}
		process, kind, relation, duty, forbidden := cells[0], cells[1], cells[2], cells[3], cells[4]
		if !slugRe.MatchString(process) {
			violations = append(violations, report.Violation{
				Rule: "architecture.process-slug",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: process 不是 kebab slug: %s", loc, process),
			})
		}
		if !slugRe.MatchString(kind) {
			violations = append(violations, report.Violation{
				Rule: "architecture.process-kind-slug",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: Kind 不是 kebab slug: %s", loc, kind),
			})
		}
		if _, dup := values[process]; dup {
			violations = append(violations, report.Violation{
				Rule: "architecture.process-duplicate",
				File: architectureRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: process 重复登记: %s", loc, process),
			})
		}
		values[process] = struct{}{}
		if kind == "" || relation == "" || duty == "" || forbidden == "" {
			violations = append(violations, report.Violation{
				Rule: "architecture.process-empty",
				File: architectureRelPath,
				Line: row.line,
				Msg:  loc + ": Kind、生命周期关系、当前职责与负边界不能为空",
			})
		}
	}
	return values, violations
}

func validateCompositionRoots(
	doc *mdmodel.Doc,
	carrierRuntimes map[string]string,
	runtimes map[string]struct{},
	processes map[string]struct{},
) []report.Violation {
	rows, errs := extractTable(doc, tableSpec{
		docPath:     registryRelPath,
		sectionName: compositionRootSection,
		label:       "production composition root 表",
		header:      compositionRootHeader,
		ncols:       6,
		sepMsg:      "production composition root 表缺少合法的六列表头分隔行",
		emptyMsg:    "production composition root 表没有任何登记行",
		unique:      true,
	})
	if len(errs) > 0 {
		return errs
	}

	var violations []report.Violation
	seenProcesses := make(map[string]int)
	seenCarriers := make(map[string]int)
	for i, row := range rows[2:] {
		number := i + 3
		cells := splitDomainCells(row.text)
		loc := fmt.Sprintf("%s production composition root 表第 %d 行", registryRelPath, number)
		if len(cells) != 6 {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-columns",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 列数 %d != 6", loc, len(cells)),
			})
			continue
		}
		process, carrier, runtime, kind, responsibility, forbidden := cells[0], cells[1], cells[2], cells[3], cells[4], cells[5]
		cleanKind := strings.Trim(strings.TrimSpace(kind), "`")
		if !slices.Contains(compositionRootKinds, cleanKind) {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-kind",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: Kind 必须是 %s: %s", loc, strings.Join(compositionRootKinds, " 或 "), kind),
			})
		}
		if !slugRe.MatchString(process) {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-process-slug",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: process 不是 kebab slug: %s", loc, process),
			})
		}
		if first, dup := seenProcesses[process]; dup {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-process-duplicate",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: process 重复映射 composition root: %s(首见第 %d 行)", loc, process, first),
			})
		} else {
			seenProcesses[process] = number
		}
		if _, ok := processes[process]; !ok {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-process-unknown",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: process 不在 Architecture 生产执行拓扑闭集: %s", loc, process),
			})
		}
		if !slugRe.MatchString(carrier) {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-carrier-slug",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: composition root carrier 不是 kebab slug: %s", loc, carrier),
			})
		}
		if first, dup := seenCarriers[carrier]; dup {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-carrier-duplicate",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: composition root carrier 重复登记: %s(首见第 %d 行)", loc, carrier, first),
			})
		} else {
			seenCarriers[carrier] = number
		}
		expectedRuntime, hasCarrier := carrierRuntimes[carrier]
		if !hasCarrier {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-carrier-unregistered",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: composition root carrier 未在承载登记表登记: %s", loc, carrier),
			})
		}
		if _, ok := runtimes[runtime]; !ok {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-runtime-unknown",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: runtime 不在闭集: %s", loc, runtime),
			})
		} else if hasCarrier && runtime != expectedRuntime {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-runtime-mismatch",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: runtime %s 与 carrier %s 的登记 runtime %s 不一致", loc, runtime, carrier, expectedRuntime),
			})
		}
		if responsibility == "" || forbidden == "" {
			violations = append(violations, report.Violation{
				Rule: "ownership.composition-empty",
				File: registryRelPath,
				Line: row.line,
				Msg:  loc + ": 组装责任与负边界不能为空",
			})
		}
	}

	seenProcSet := make(map[string]struct{}, len(seenProcesses))
	for p := range seenProcesses {
		seenProcSet[p] = struct{}{}
	}
	for _, process := range sortedSetDiff(processes, seenProcSet) {
		violations = append(violations, report.Violation{
			Rule: "ownership.composition-process-missing",
			File: registryRelPath,
			Msg:  fmt.Sprintf("%s: 生产执行角色缺少 composition root: %s", registryRelPath, process),
		})
	}
	return violations
}

func parsePureCompositionRootCarriers(doc *mdmodel.Doc) map[string]struct{} {
	sections := findH2Sections(doc, compositionRootSection)
	if len(sections) == 0 {
		return nil
	}
	rows := sectionTableLines(doc, sections[0])
	if len(rows) < 3 {
		return nil
	}
	kinds := make(map[string]string)
	for _, row := range rows[2:] {
		cells := splitDomainCells(row.text)
		if len(cells) >= 4 {
			carrier := strings.Trim(strings.TrimSpace(cells[1]), "`")
			kind := strings.Trim(strings.TrimSpace(cells[3]), "`")
			if slugRe.MatchString(carrier) {
				kinds[carrier] = kind
			}
		}
	}
	pure := make(map[string]struct{})
	for carrier, kind := range kinds {
		if kind == "pure" {
			pure[carrier] = struct{}{}
		}
	}
	return pure
}

func carrierCardinalityViolations(registryDoc *mdmodel.Doc, rows []rawTableLine) []report.Violation {
	var violations []report.Violation
	pureCarriers := parsePureCompositionRootCarriers(registryDoc)
	for i, row := range rows[2:] {
		number := i + 3
		cells := splitDomainCells(row.text)
		if len(cells) != 6 {
			continue
		}
		carrierCell, contextCell, capabilityCell := cells[0], cells[1], cells[2]
		m := carrierCellRe.FindStringSubmatch(carrierCell)
		carrier := carrierCell
		if m != nil {
			carrier = m[1]
		}
		if !slugRe.MatchString(carrier) {
			continue
		}
		loc := fmt.Sprintf("%s 登记表第 %d 行", registryRelPath, number)
		contexts := metadataItems(contextCell)
		capabilities := metadataItems(capabilityCell)
		pendingContext := hasSplitPending(contextCell)
		pendingCapability := hasSplitPending(capabilityCell)
		if len(contexts) > 1 && !pendingContext {
			violations = append(violations, report.Violation{
				Rule: "ownership.carrier-context-cardinality",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: carrier %s 至多承载 1 个 Context（当前 %d 个）；拆分前须在该格显式登记 pending-split", loc, carrier, len(contexts)),
			})
		}
		if len(capabilities) > 1 && !pendingCapability {
			violations = append(violations, report.Violation{
				Rule: "ownership.carrier-capability-cardinality",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: carrier %s 至多承载 1 个 Capability（当前 %d 个）；拆分前须在该格显式登记 pending-split", loc, carrier, len(capabilities)),
			})
		}
		if _, isPure := pureCarriers[carrier]; isPure && len(contexts) > 0 && !pendingContext {
			violations = append(violations, report.Violation{
				Rule: "ownership.pure-composition-context",
				File: registryRelPath,
				Line: row.line,
				Msg:  fmt.Sprintf("%s: 纯组装 carrier %s 的 Context 必须为 -（当前 %s）", loc, carrier, strings.Join(contexts, ", ")),
			})
		}
	}
	return violations
}

func hasSplitPending(value string) bool {
	for _, part := range strings.Split(value, ",") {
		if strings.Trim(strings.TrimSpace(part), "`") == splitPendingMark {
			return true
		}
	}
	return false
}

func metadataItems(value string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, part := range strings.Split(value, ",") {
		item := strings.Trim(strings.TrimSpace(part), "`")
		if item == "" || item == "-" || item == splitPendingMark {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func componentItems(cell string) []string {
	var out []string
	for _, part := range strings.Split(cell, ",") {
		v := strings.Trim(strings.TrimSpace(part), "`")
		if v == "" || v == "-" || v == "none" {
			continue
		}
		out = append(out, v)
	}
	return out
}

func splitTrimBacktickSpace(cell string) []string {
	raw := strings.Split(cell, ",")
	out := make([]string, len(raw))
	for i, part := range raw {
		out[i] = strings.Trim(part, "` ")
	}
	return out
}

func findH2Sections(doc *mdmodel.Doc, title string) []mdmodel.Section {
	var out []mdmodel.Section
	for _, s := range doc.Sections {
		if s.Level == 2 && s.Title == title {
			out = append(out, s)
		}
	}
	return out
}

func findNormalizedH2Section(doc *mdmodel.Doc, name string) (mdmodel.Section, bool) {
	want := mdmodel.NormalizeHeader(name)
	var found mdmodel.Section
	ok := false
	for _, s := range doc.Sections {
		if s.Level != 2 {
			continue
		}
		stripped := leadingSecNumRe.ReplaceAllString(s.Title, "")
		if mdmodel.NormalizeHeader(stripped) == want {
			found = s
			ok = true
		}
	}
	return found, ok
}

func sectionTableLines(doc *mdmodel.Doc, sec mdmodel.Section) []rawTableLine {
	body := doc.SectionBody(sec)
	if len(body) == 0 {
		return nil
	}
	var rows []rawTableLine
	started := false
	pos := sec.BodyStart
	for pos < sec.BodyEnd {
		lineEnd := pos
		for lineEnd < sec.BodyEnd && doc.Source[lineEnd] != '\n' {
			lineEnd++
		}
		next := lineEnd
		if next < sec.BodyEnd && doc.Source[next] == '\n' {
			next++
		}
		if doc.InCodeBlock(pos) {
			pos = next
			continue
		}
		text := string(doc.Source[pos:lineEnd])
		if strings.HasPrefix(text, "|") {
			started = true
			rows = append(rows, rawTableLine{text: text, line: doc.LineAt(pos)})
		} else if started && strings.TrimSpace(text) != "" {
			break
		}
		pos = next
	}
	return rows
}

func findValidTable(doc *mdmodel.Doc, candidates []mdmodel.Table, requiredHeaders [][]string) *mdmodel.Table {
	for i := range candidates {
		tbl := &candidates[i]
		if !isStrictGFMTable(doc, tbl) {
			continue
		}
		matched := true
		for _, aliases := range requiredHeaders {
			if tableColIndex(tbl, aliases...) < 0 {
				matched = false
				break
			}
		}
		if matched {
			return tbl
		}
	}
	return nil
}

func isStrictGFMTable(doc *mdmodel.Doc, tbl *mdmodel.Table) bool {
	if len(tbl.Headers) == 0 || tbl.Start < 0 || tbl.End > len(doc.Source) || tbl.Start >= tbl.End {
		return false
	}
	raw := string(doc.Source[tbl.Start:tbl.End])
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	if len(lines) < 2 {
		return false
	}
	sepCells := splitDomainCells(lines[1])
	if len(sepCells) != len(tbl.Headers) {
		return false
	}
	for _, cell := range sepCells {
		if !separatorCellRe.MatchString(cell) {
			return false
		}
	}
	return true
}

func tableColIndex(tbl *mdmodel.Table, names ...string) int {
	want := make(map[string]struct{}, len(names))
	for _, name := range names {
		want[mdmodel.NormalizeHeader(name)] = struct{}{}
	}
	for i, header := range tbl.Headers {
		if _, ok := want[mdmodel.NormalizeHeader(header)]; ok {
			return i
		}
	}
	return -1
}

func loadDomainDocs(repoRoot string) ([]DomainDoc, error) {
	base := filepath.Join(repoRoot, filepath.FromSlash(domainRelDir))
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("readdir %s: %w", domainRelDir, err)
	}
	var out []DomainDoc
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		rel := path.Join(domainRelDir, name)
		doc, err := mdmodel.ParseFile(filepath.Join(base, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		doc.Path = rel
		out = append(out, DomainDoc{
			Slug: strings.TrimSuffix(name, ".md"),
			Rel:  rel,
			Doc:  doc,
		})
	}
	return out, nil
}

func loadModuleDocs(repoRoot string) ([]ModuleDoc, error) {
	base := filepath.Join(repoRoot, filepath.FromSlash(moduleRelDir))
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("readdir %s: %w", moduleRelDir, err)
	}
	var out []ModuleDoc
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		rel := path.Join(moduleRelDir, name)
		doc, err := mdmodel.ParseFile(filepath.Join(base, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		doc.Path = rel
		out = append(out, ModuleDoc{
			Slug: strings.TrimSuffix(name, ".md"),
			Rel:  rel,
			Doc:  doc,
		})
	}
	return out, nil
}

func parseOptionalFile(repoRoot, rel string) (*mdmodel.Doc, error) {
	full := filepath.Join(repoRoot, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("stat %s: %w", rel, err)
	}
	if info.IsDir() {
		return nil, nil
	}
	doc, err := mdmodel.ParseFile(full)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rel, err)
	}
	doc.Path = rel
	return doc, nil
}

func hasParentSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func firstLineOrSection(rows []rawTableLine, sec mdmodel.Section) int {
	if len(rows) > 0 {
		return rows[0].line
	}
	return sec.Line
}

func sortedSetDiff(a, b map[string]struct{}) []string {
	var out []string
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func dedupeViolations(in []report.Violation) []report.Violation {
	if len(in) <= 1 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]report.Violation, 0, len(in))
	for _, v := range in {
		if _, dup := seen[v.Msg]; dup {
			continue
		}
		seen[v.Msg] = struct{}{}
		out = append(out, v)
	}
	return out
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

func formatFrozenset(items []string) string {
	if len(items) == 0 {
		return "frozenset()"
	}
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = pyRepr(it)
	}
	return "frozenset({" + strings.Join(parts, ", ") + "})"
}

func pyStringList(items []string) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = pyRepr(it)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func splitDomainCells(line string) []string {
	var parts []string
	start := 0
	for i := range len(line) {
		if line[i] == '|' && (i == 0 || line[i-1] != '\\') {
			parts = append(parts, line[start:i])
			start = i + 1
		}
	}
	parts = append(parts, line[start:])
	if len(parts) <= 2 {
		return nil
	}
	cells := make([]string, len(parts)-2)
	for i, part := range parts[1 : len(parts)-1] {
		cells[i] = strings.TrimSpace(part)
	}
	return cells
}

func hasPipeBounds(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|")
}

func domainsBySlug(domains []DomainDoc) []DomainDoc {
	out := slices.Clone(domains)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Slug < out[j].Slug
	})
	return out
}

func modulesBySlug(modules []ModuleDoc) []ModuleDoc {
	out := slices.Clone(modules)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Slug < out[j].Slug
	})
	return out
}
