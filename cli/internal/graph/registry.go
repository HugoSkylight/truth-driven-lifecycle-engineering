package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

const RegistryPath = "docs/architecture/ownership.md"

var (
	leadingSecNumRe    = regexp.MustCompile(`\A` + pyre.DigitClass + `+(?:\.` + pyre.DigitClass + `+)?\.` + pyre.SpaceClass + `*`)
	externalProviderRe = regexp.MustCompile(`\Aexternal:[a-z][a-z0-9-]*\z`)
)

type ComponentRegistration struct {
	Carrier           string
	BackingComponents []string
	ExternalProviders []string
}

type RegistrationError struct {
	Location string
	Detail   string
}

func (e RegistrationError) String() string {
	return e.Location + ": " + e.Detail
}

func splitComponentItems(cell string) []string {
	parts := strings.Split(cell, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		val := strings.Trim(pyTrimSpace(part), "`")
		if val != "" && val != "-" && val != "none" {
			out = append(out, val)
		}
	}
	return out
}

func ReadRegistry(root string) (map[string]ComponentRegistration, []RegistrationError) {
	full := filepath.Join(root, filepath.FromSlash(RegistryPath))
	if !isRegularFile(full) {
		return map[string]ComponentRegistration{}, []RegistrationError{{
			Location: RegistryPath,
			Detail:   "missing carrier registration table",
		}}
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return map[string]ComponentRegistration{}, []RegistrationError{{
			Location: RegistryPath,
			Detail:   "missing carrier registration table",
		}}
	}
	return ReadRegistryText(normalizeNewlines(string(raw)))
}

func ReadRegistryText(body string) (map[string]ComponentRegistration, []RegistrationError) {
	body = normalizeNewlines(body)
	doc := mdmodel.Parse(RegistryPath, []byte(body))

	sec, hasSec := findH2Section(doc, "承载登记表")
	var regTable mdmodel.Table
	var hasTable bool
	if hasSec {
		regTable, hasTable = findTableWithHeaders(
			doc.TablesInSection(sec),
			[]string{"Carrier"},
			[]string{"Backing Components"},
			[]string{"External Providers"},
		)
	}
	if !hasTable {
		return map[string]ComponentRegistration{}, []RegistrationError{{
			Location: RegistryPath,
			Detail:   "missing component registration columns",
		}}
	}

	allowed := make(map[string]struct{})
	if compTbl, ok := findTableWithHeaders(doc.Tables, []string{"Component"}); ok {
		compIdx := tableColIndex(compTbl, "Component")
		for _, row := range compTbl.Rows {
			if compIdx < len(row.Cells) {
				allowed[strings.Trim(row.Cells[compIdx], "` ")] = struct{}{}
			}
		}
	}

	errors := make([]RegistrationError, 0, len(regTable.Malformed))
	for _, mal := range regTable.Malformed {
		errors = append(errors, RegistrationError{
			Location: RegistryPath,
			Detail:   fmt.Sprintf("malformed registration row %s", pyRepr(pyTrimSpace(mal.Raw))),
		})
	}

	carrierIdx := tableColIndex(regTable, "Carrier")
	backingIdx := tableColIndex(regTable, "Backing Components")
	providerIdx := tableColIndex(regTable, "External Providers")

	type nsEntry struct {
		owner     string
		kind      string
		namespace string
		wildcard  bool
	}
	var namespaces []nsEntry
	result := make(map[string]ComponentRegistration, len(regTable.Rows))

	for _, row := range regTable.Rows {
		carrier := strings.Trim(strings.ReplaceAll(row.Cells[carrierIdx], "`*`", ""), "` ")
		backing := row.Cells[backingIdx]
		providers := row.Cells[providerIdx]
		values := splitComponentItems(backing)
		providerItems := splitComponentItems(providers)

		if _, exists := result[carrier]; exists {
			errors = append(errors, RegistrationError{
				Location: RegistryPath,
				Detail:   fmt.Sprintf("duplicate carrier %s", carrier),
			})
		}

		for _, cell := range []string{backing, providers} {
			rawParts := strings.Split(cell, ",")
			parts := make([]string, len(rawParts))
			for i, p := range rawParts {
				parts[i] = strings.Trim(p, "` ")
			}
			cellItems := splitComponentItems(cell)
			if len(cellItems) == 0 && !(len(parts) == 1 && parts[0] == "none") {
				errors = append(errors, RegistrationError{
					Location: RegistryPath,
					Detail:   fmt.Sprintf("%s: empty component cell must be explicit none", carrier),
				})
			} else if slices.Contains(parts, "none") && len(cellItems) > 0 {
				errors = append(errors, RegistrationError{
					Location: RegistryPath,
					Detail:   fmt.Sprintf("%s: none cannot accompany components", carrier),
				})
			}
		}

		for _, value := range values {
			component, namespace, _ := strings.Cut(value, ":")
			if _, ok := allowed[component]; !ok {
				errors = append(errors, RegistrationError{
					Location: RegistryPath,
					Detail:   fmt.Sprintf("%s: unregistered component %s", carrier, component),
				})
			}
			if namespace != "" {
				prefix := strings.TrimSuffix(namespace, "*")
				wildcard := strings.HasSuffix(namespace, "*")
				for _, prev := range namespaces {
					prevPrefix := strings.TrimSuffix(prev.namespace, "*")
					overlap := namespace == prev.namespace ||
						(wildcard && strings.HasPrefix(prevPrefix, prefix)) ||
						(prev.wildcard && strings.HasPrefix(prefix, prevPrefix))
					if prev.kind == component && overlap {
						errors = append(errors, RegistrationError{
							Location: RegistryPath,
							Detail:   fmt.Sprintf("overlapping backing namespaces %s (%s) and %s:%s (%s)", value, carrier, prev.kind, prev.namespace, prev.owner),
						})
					}
				}
				namespaces = append(namespaces, nsEntry{
					owner:     carrier,
					kind:      component,
					namespace: namespace,
					wildcard:  wildcard,
				})
			}
		}

		for _, provider := range providerItems {
			if !externalProviderRe.MatchString(provider) {
				errors = append(errors, RegistrationError{
					Location: RegistryPath,
					Detail:   fmt.Sprintf("invalid external provider %s", pyRepr(provider)),
				})
			}
		}

		result[carrier] = ComponentRegistration{
			Carrier:           carrier,
			BackingComponents: values,
			ExternalProviders: providerItems,
		}
	}

	slices.SortFunc(errors, func(a, b RegistrationError) int {
		if a.Location != b.Location {
			return strings.Compare(a.Location, b.Location)
		}
		return strings.Compare(a.Detail, b.Detail)
	})
	return result, errors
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

func pyTrimSpace(s string) string {
	return strings.TrimFunc(s, pyre.IsSpace)
}

func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func pySplitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = normalizeNewlines(s)
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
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

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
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
