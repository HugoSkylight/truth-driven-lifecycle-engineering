package design

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MinContrast     = 4.5
	ColorTolerance  = 2.0
	RadiusTolerance = 0.5
	SpacingGridPx   = 4
)

var (
	CanonicalH2Sections = []string{
		"Overview",
		"Colors",
		"Typography",
		"Layout",
		"Elevation & Depth",
		"Shapes",
		"Components",
		"Do's and Don'ts",
	}

	AllowedTypographyProps = map[string]struct{}{
		"fontFamily":    {},
		"fontSize":      {},
		"fontWeight":    {},
		"lineHeight":    {},
		"letterSpacing": {},
		"fontFeature":   {},
		"fontVariation": {},
	}

	AllowedComponentProps = map[string]struct{}{
		"backgroundColor": {},
		"textColor":       {},
		"typography":      {},
		"rounded":         {},
		"padding":         {},
		"size":            {},
		"height":          {},
		"width":           {},
	}

	TopLevelKeys = []string{"name", "description", "colors", "typography", "rounded", "spacing", "components"}
	TokenMaps    = []string{"colors", "typography", "rounded", "spacing"}

	MdScanExcludedDirs = map[string]struct{}{
		".git": {}, ".hg": {}, ".svn": {}, ".svelte-kit": {}, ".next": {}, ".nuxt": {}, ".turbo": {},
		"node_modules": {}, "vendor": {}, "dist": {}, "build": {}, "out": {}, "coverage": {},
		"target": {}, "gen": {}, ".venv": {}, "venv": {}, "__pycache__": {}, "testdata": {},
		"templates": {}, ".agents": {}, ".claude": {}, ".codex": {}, ".opencode": {}, "plugins": {},
	}
)

const (
	numPattern = `[-+]?(?:` + pyre.DigitClass + `+\.?` + pyre.DigitClass + `*|\.` + pyre.DigitClass + `+)`
	wordOrDash = `(?:` + pyre.WordClass + `|-)`
)

var (
	frontmatterLineRe = regexp.MustCompile(`^( *)([A-Za-z0-9_][A-Za-z0-9_-]*)[ ]*:(?:[ ]+(.*?))?[ ]*$`)
	doubleQuotedRe    = regexp.MustCompile(`^"((?:[^"\\]|\\.)*)"` + pyre.SpaceClass + `*(?:#.*)?$`)
	singleQuotedRe    = regexp.MustCompile(`^'((?:[^']|'')*)'` + pyre.SpaceClass + `*(?:#.*)?$`)
	trailingCommentRe = regexp.MustCompile(pyre.SpaceClass + `+#.*$`)
	numScalarRe       = regexp.MustCompile(`^` + pyre.DigitClass + `+(?:\.` + pyre.DigitClass + `+)?$`)
	nonStringRe       = regexp.MustCompile(`(?i)^(?:[-+]?(?:` + pyre.DigitClass + `+\.?` + pyre.DigitClass + `*|\.` + pyre.DigitClass + `+)(?:[eE][-+]?` + pyre.DigitClass + `+)?|true|false|null|~|yes|no|on|off)$`)
	tokenRefRe        = regexp.MustCompile(`\{([A-Za-z]+)\.([A-Za-z0-9_-]+)\}`)
	exactColorRefRe   = regexp.MustCompile(`^\{colors\.([A-Za-z0-9_-]+)\}$`)
	cssBlockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssDeclRe         = regexp.MustCompile(`(?s)^` + pyre.SpaceClass + `*(--[A-Za-z0-9_-]+)` + pyre.SpaceClass + `*:` + pyre.SpaceClass + `*(.+?)` + pyre.SpaceClass + `*$`)
	varRefRe          = regexp.MustCompile(`^var\(` + pyre.SpaceClass + `*(--` + wordOrDash + `+)` + pyre.SpaceClass + `*\)$`)
	hexColorRe        = regexp.MustCompile(`^#([0-9a-f]+)$`)
	bareHSLRe         = regexp.MustCompile(`^(` + numPattern + `)(?:deg)?` + pyre.SpaceClass + `+(` + numPattern + `)%` + pyre.SpaceClass + `+(` + numPattern + `)%$`)
	colorFuncCallRe   = regexp.MustCompile(`^(rgba?|hsla?|oklch)\(([^()]*)\)$`)
	colorArgSplitRe   = regexp.MustCompile(`[` + pyre.SpaceChars + `,/]+`)
	lengthRe          = regexp.MustCompile(`^` + pyre.SpaceClass + `*(` + numPattern + `)` + pyre.SpaceClass + `*(px|rem)?` + pyre.SpaceClass + `*$`)
	calcRe            = regexp.MustCompile(`^calc\(` + pyre.SpaceClass + `*(.+?)` + pyre.SpaceClass + `+([+-])` + pyre.SpaceClass + `+(.+?)` + pyre.SpaceClass + `*\)$`)
	testSpecFileRe    = regexp.MustCompile(`\.(?:test|spec)\.`)
	diffHunkRe        = regexp.MustCompile(`^@@ -` + pyre.DigitClass + `+(?:,` + pyre.DigitClass + `+)? \+(` + pyre.DigitClass + `+)(?:,` + pyre.DigitClass + `+)? @@`)
	inlineBlockCommRe = regexp.MustCompile(`/\*.*?\*/`)
	hexLiteralScanRe  = regexp.MustCompile(`#([0-9a-fA-F]+)`)
	varColorFnRe      = regexp.MustCompile(`(?:rgba?|hsla?|oklch|oklab)\(` + pyre.SpaceClass + `*var\(--` + wordOrDash + `+` + pyre.SpaceClass + `*\)(?:` + pyre.SpaceClass + `*[,/]` + pyre.SpaceClass + `*(?:` + pyre.DigitClass + `*\.?` + pyre.DigitClass + `+%?|var\(--` + wordOrDash + `+` + pyre.SpaceClass + `*\)))?` + pyre.SpaceClass + `*\)`)
	colorFnScanRe     = regexp.MustCompile(`(?:rgb|rgba|hsl|hsla|oklch|oklab)` + pyre.SpaceClass + `*\(`)
	gradientScanRe    = regexp.MustCompile(`(?:linear-gradient|radial-gradient|conic-gradient)` + pyre.SpaceClass + `*\(|bg-(?:gradient-to|linear-to|radial|conic)-[A-Za-z0-9_-]+`)
	boxShadowScanRe   = regexp.MustCompile(`box-shadow` + pyre.SpaceClass + `*:([^;{}\n]*)`)
	twShadowScanRe    = regexp.MustCompile(`shadow-\[([^\]]*)\]`)
	twSpacingBodyRe   = regexp.MustCompile(`(?:px|py|pt|pr|pb|pl|p|mx|my|mt|mr|mb|ml|m|gap-x|gap-y|gap|space-x|space-y)-\[(` + pyre.DigitClass + `+(?:\.` + pyre.DigitClass + `+)?)px\]`)
	cssSpacingBodyRe  = regexp.MustCompile(`(?:padding(?:-(?:top|right|bottom|left))?|margin(?:-(?:top|right|bottom|left))?|gap|row-gap|column-gap)` + pyre.SpaceClass + `*:` + pyre.SpaceClass + `*([^;{}\n]+)`)
	pxBodyRe          = regexp.MustCompile(`(` + pyre.DigitClass + `+(?:\.` + pyre.DigitClass + `+)?)px`)
	tokenDeclBodyRe   = regexp.MustCompile(`--` + wordOrDash + `+` + pyre.SpaceClass + `*:[^;{}]*;?`)
	openCSSDeclRe     = regexp.MustCompile(`(?:^|[;{])` + pyre.SpaceClass + `*(?:--` + wordOrDash + `+|box-shadow|padding(?:-(?:top|right|bottom|left))?|margin(?:-(?:top|right|bottom|left))?|gap|row-gap|column-gap)` + pyre.SpaceClass + `*:[^;{}]*$`)
	pyFloatDecRe      = regexp.MustCompile(`^(?:[0-9](?:_?[0-9])*(?:\.(?:[0-9](?:_?[0-9])*)?)?|\.[0-9](?:_?[0-9])*)(?:[eE][+-]?[0-9](?:_?[0-9])*)?$`)
)

type Contract struct {
	RelPath     string
	Name        string
	Description string
	Colors      map[string]string
	Typography  map[string]map[string]string
	Rounded     map[string]string
	Spacing     map[string]string
	Components  map[string]map[string]string
	Sections    []string
}

type RGBA struct {
	R, G, B, A float64
}

type RGB struct {
	R, G, B float64
}

type AddedLine struct {
	Rel  string
	Line int
	Text string
}

type Statement struct {
	Rel  string
	Line int
	Code string
}

type scopeMatcher struct {
	prefixes []string
	suffixes []string
}

type SurfaceScope struct {
	SourceRoots      []string
	TokenSourceFiles map[string]struct{}
	Matchers         []scopeMatcher
}

var whiteBackdrop = RGB{R: 255, G: 255, B: 255}

func Verify(repoRoot string, surfaces map[string]config.DesignSurfaceConfig, order []string, against string) ([]report.Violation, error) {
	var all []report.Violation
	all = append(all, ValidateRepoDesignMDLocations(repoRoot, surfaces, order)...)

	keys := orderedSurfaceKeys(surfaces, order)
	for _, rel := range keys {
		binding := surfaces[rel]
		fullPath := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if !isRegularFile(fullPath) {
			continue
		}
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		contract, parseErrs := ParseDesignMD(rel, string(raw))
		all = append(all, parseErrs...)
		if contract == nil {
			continue
		}
		all = append(all, ValidateContractSchema(contract)...)
		all = append(all, ValidateContrast(contract)...)

		cssTokens := make(map[string]string)
		for _, cssRel := range binding.CSSPaths {
			cssPath := filepath.Join(repoRoot, filepath.FromSlash(cssRel))
			if isRegularFile(cssPath) {
				cssRaw, err := os.ReadFile(cssPath)
				if err != nil {
					return nil, fmt.Errorf("read %s: %w", cssRel, err)
				}
				for k, v := range ParseCSSRootTokens(string(cssRaw)) {
					cssTokens[k] = v
				}
			} else {
				all = append(all, report.Violation{
					Rule: "design.css-missing",
					File: rel,
					Msg:  fmt.Sprintf("%s: bound CSS file is missing: %s", rel, cssRel),
				})
			}
		}
		all = append(all, ValidateCSSAlignment(contract, cssTokens, binding)...)
	}

	incremental, err := ScanIncrementalDiff(repoRoot, against, surfaces, order)
	if err != nil {
		return nil, err
	}
	all = append(all, incremental...)
	return dedupeAndSortViolations(all), nil
}

func dedupeAndSortViolations(in []report.Violation) []report.Violation {
	if len(in) == 0 {
		return nil
	}
	byMsg := make(map[string]report.Violation, len(in))
	for _, v := range in {
		if _, exists := byMsg[v.Msg]; !exists {
			byMsg[v.Msg] = v
		}
	}
	out := make([]report.Violation, 0, len(byMsg))
	for _, v := range byMsg {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b report.Violation) int {
		return strings.Compare(a.Msg, b.Msg)
	})
	return out
}

func ParseDesignMD(relPath, text string) (*Contract, []report.Violation) {
	lines := splitLines(text)
	if len(lines) == 0 || trimRightSpace(lines[0]) != "---" {
		return nil, []report.Violation{{
			Rule: "design.frontmatter",
			File: relPath,
			Line: 1,
			Msg:  fmt.Sprintf("%s:1: frontmatter must start with '---' on line 1", relPath),
		}}
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if trimRightSpace(lines[i]) == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return nil, []report.Violation{{
			Rule: "design.frontmatter",
			File: relPath,
			Msg:  fmt.Sprintf("%s: frontmatter is missing its closing '---'", relPath),
		}}
	}

	parsed, errs := parseFrontmatter(relPath, lines[1:closeIdx])
	if len(errs) > 0 {
		return nil, errs
	}

	body := strings.Join(lines[closeIdx+1:], "\n")
	parsed.RelPath = relPath
	parsed.Sections = extractH2Sections(relPath, body)
	return parsed, nil
}

func extractH2Sections(relPath, body string) []string {
	doc := mdmodel.Parse(relPath, []byte(body))
	var sections []string
	for _, s := range doc.Sections {
		if s.Level == 2 && strings.HasPrefix(s.Heading, "## ") {
			sections = append(sections, s.Title)
		}
	}
	return sections
}

func parseScalar(raw string, allowNumber bool) (string, bool) {
	if m := doubleQuotedRe.FindStringSubmatch(raw); m != nil {
		var unescaped string
		if err := json.Unmarshal([]byte(`"`+m[1]+`"`), &unescaped); err != nil {
			return "", false
		}
		return unescaped, true
	}
	if m := singleQuotedRe.FindStringSubmatch(raw); m != nil {
		return strings.ReplaceAll(m[1], "''", "'"), true
	}
	bare := strings.TrimSpace(trailingCommentRe.ReplaceAllString(raw, ""))
	if allowNumber && numScalarRe.MatchString(bare) {
		return bare, true
	}
	if bare == "" || nonStringRe.MatchString(bare) || strings.ContainsRune("#{}[]|>&*!%@`\"'", rune(bare[0])) {
		return "", false
	}
	return bare, true
}

func parseFrontmatter(rel string, lines []string) (*Contract, []report.Violation) {
	var errs []report.Violation
	addErr := func(line int, msg string) {
		errs = append(errs, report.Violation{
			Rule: "design.frontmatter",
			File: rel,
			Line: line,
			Msg:  msg,
		})
	}

	contract := &Contract{
		Colors:     make(map[string]string),
		Typography: make(map[string]map[string]string),
		Rounded:    make(map[string]string),
		Spacing:    make(map[string]string),
		Components: make(map[string]map[string]string),
	}

	seenTop := make(map[string]bool)
	validMap := make(map[string]bool)

	const (
		stateNone = ""
		stateSkip = "\x00skip"
	)
	section := stateNone
	comp := stateNone

	topAllowed := map[string]bool{
		"name": true, "description": true, "colors": true,
		"typography": true, "rounded": true, "spacing": true, "components": true,
	}

	for idx, line := range lines {
		n := idx + 2
		if strings.ContainsRune(line, '\t') {
			addErr(n, fmt.Sprintf("%s:%d: tab characters are not allowed in frontmatter", rel, n))
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		loc := frontmatterLineRe.FindStringSubmatchIndex(line)
		if loc == nil {
			addErr(n, fmt.Sprintf("%s:%d: unparseable frontmatter line", rel, n))
			continue
		}
		indent := loc[3] - loc[2]
		key := line[loc[4]:loc[5]]
		hasRaw := loc[6] >= 0
		raw := ""
		if hasRaw {
			raw = line[loc[6]:loc[7]]
		}

		switch indent {
		case 0:
			section = stateNone
			comp = stateNone
			if seenTop[key] {
				addErr(n, fmt.Sprintf("%s:%d: duplicate key '%s'", rel, n, key))
				section = stateSkip
			} else if !topAllowed[key] {
				seenTop[key] = true
				addErr(n, fmt.Sprintf("%s:%d: unknown top-level key '%s'", rel, n, key))
				section = stateSkip
			} else if key == "name" || key == "description" {
				seenTop[key] = true
				val, ok := "", false
				if hasRaw {
					val, ok = parseScalar(raw, false)
				}
				if !ok || strings.TrimSpace(val) == "" {
					addErr(n, fmt.Sprintf("%s:%d: '%s' must be a non-empty string", rel, n, key))
				}
				if key == "name" {
					contract.Name = val
				} else {
					contract.Description = val
				}
			} else if hasRaw {
				seenTop[key] = true
				addErr(n, fmt.Sprintf("%s:%d: '%s' must be a nested map", rel, n, key))
				section = stateSkip
			} else {
				seenTop[key] = true
				validMap[key] = true
				section = key
			}
		case 2:
			if section == stateSkip {
				continue
			}
			if section == stateNone {
				addErr(n, fmt.Sprintf("%s:%d: unexpected indentation", rel, n))
				continue
			}
			if section == "typography" || section == "components" {
				target := contract.Typography
				label := "typography role"
				if section == "components" {
					target = contract.Components
					label = "component"
				}
				if _, dup := target[key]; dup {
					addErr(n, fmt.Sprintf("%s:%d: duplicate key '%s.%s'", rel, n, section, key))
					comp = stateSkip
				} else if hasRaw {
					addErr(n, fmt.Sprintf("%s:%d: %s '%s' must be a map of properties", rel, n, label, key))
					comp = stateSkip
				} else {
					target[key] = make(map[string]string)
					comp = key
				}
			} else {
				target := flatSectionMap(contract, section)
				if _, dup := target[key]; dup {
					addErr(n, fmt.Sprintf("%s:%d: duplicate key '%s.%s'", rel, n, section, key))
					comp = stateSkip
				} else {
					val, ok := "", false
					if hasRaw {
						val, ok = parseScalar(raw, false)
					}
					if !ok {
						addErr(n, fmt.Sprintf("%s:%d: '%s.%s' must be a string scalar", rel, n, section, key))
					} else {
						target[key] = val
					}
				}
			}
		case 4:
			if section == stateSkip || comp == stateSkip {
				continue
			}
			if (section != "typography" && section != "components") || comp == stateNone {
				addErr(n, fmt.Sprintf("%s:%d: unexpected indentation", rel, n))
				continue
			}
			allowed := AllowedTypographyProps
			target := contract.Typography
			label := "typography"
			if section == "components" {
				allowed = AllowedComponentProps
				target = contract.Components
				label = "component"
			}
			if _, ok := allowed[key]; !ok {
				addErr(n, fmt.Sprintf("%s:%d: unknown %s property '%s.%s'", rel, n, label, comp, key))
			} else if _, dup := target[comp][key]; dup {
				addErr(n, fmt.Sprintf("%s:%d: duplicate key '%s.%s.%s'", rel, n, section, comp, key))
			} else {
				allowNum := section == "typography" && (key == "fontWeight" || key == "lineHeight")
				val, ok := "", false
				if hasRaw {
					val, ok = parseScalar(raw, allowNum)
				}
				if !ok {
					addErr(n, fmt.Sprintf("%s:%d: '%s.%s.%s' must be a string scalar", rel, n, section, comp, key))
				} else {
					target[comp][key] = val
				}
			}
		default:
			addErr(n, fmt.Sprintf("%s:%d: indentation must be 0, 2 or 4 spaces", rel, n))
		}
	}

	for _, key := range TopLevelKeys {
		if !seenTop[key] {
			addErr(0, fmt.Sprintf("%s: missing top-level key '%s'", rel, key))
		}
	}
	for _, key := range []string{"colors", "typography", "rounded", "spacing", "components"} {
		if validMap[key] && sectionLen(contract, key) == 0 {
			addErr(0, fmt.Sprintf("%s: '%s' must not be empty", rel, key))
		}
	}
	for _, name := range sortedKeys(contract.Typography) {
		if len(contract.Typography[name]) == 0 {
			addErr(0, fmt.Sprintf("%s: typography role '%s' must not be empty", rel, name))
		}
	}
	for _, name := range sortedKeys(contract.Components) {
		if len(contract.Components[name]) == 0 {
			addErr(0, fmt.Sprintf("%s: component '%s' must not be empty", rel, name))
		}
	}

	return contract, errs
}

func flatSectionMap(c *Contract, section string) map[string]string {
	switch section {
	case "colors":
		return c.Colors
	case "rounded":
		return c.Rounded
	case "spacing":
		return c.Spacing
	default:
		return nil
	}
}

func sectionLen(c *Contract, key string) int {
	switch key {
	case "colors":
		return len(c.Colors)
	case "typography":
		return len(c.Typography)
	case "rounded":
		return len(c.Rounded)
	case "spacing":
		return len(c.Spacing)
	case "components":
		return len(c.Components)
	default:
		return 0
	}
}

func ParseCSSRootTokens(text string) map[string]string {
	cleaned := cssBlockCommentRe.ReplaceAllString(text, "")
	tokens := make(map[string]string)
	var stack []string
	start := 0

	declare := func(chunk string) {
		if m := cssDeclRe.FindStringSubmatch(chunk); m != nil {
			tokens[m[1]] = strings.Join(strings.Fields(m[2]), " ")
		}
	}

	for i := range len(cleaned) {
		switch cleaned[i] {
		case '{':
			stack = append(stack, strings.TrimSpace(cleaned[start:i]))
			start = i + 1
		case ';', '}':
			if len(stack) > 0 && stack[len(stack)-1] == ":root" {
				declare(cleaned[start:i])
			}
			if cleaned[i] == '}' && len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			start = i + 1
		}
	}
	return tokens
}

func hslToRGBA(h, s, light, a float64) (RGBA, bool) {
	if math.IsNaN(h) || math.IsInf(h, 0) {
		return RGBA{}, false
	}
	hMod := math.Mod(h, 360)
	if hMod < 0 {
		hMod += 360
	}
	if hMod >= 360 {
		hMod = 0
	}
	c := (1 - math.Abs(2*light-1)) * s
	x := c * (1 - math.Abs(math.Mod(hMod/60, 2)-1))
	var r, g, b float64
	switch int(math.Floor(hMod / 60)) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := light - c/2
	return RGBA{R: (r + m) * 255, G: (g + m) * 255, B: (b + m) * 255, A: a}, true
}

func oklchToRGBA(lightness, chroma, hue, a float64) RGBA {
	hr := hue * math.Pi / 180
	ca, cb := chroma*math.Cos(hr), chroma*math.Sin(hr)
	coneL := lightness + 0.3963377774*ca + 0.2158037573*cb
	coneM := lightness - 0.1055613458*ca - 0.0638541728*cb
	coneS := lightness - 0.0894841775*ca - 1.2914855480*cb
	cone := coneL * coneL * coneL
	m := coneM * coneM * coneM
	s := coneS * coneS * coneS

	linR := 4.0767416621*cone - 3.3077115913*m + 0.2309699292*s
	linG := -1.2684380046*cone + 2.6097574011*m - 0.3413193965*s
	linB := -0.0041960863*cone - 0.7034186147*m + 1.7076147010*s

	encode := func(c float64) float64 {
		if math.IsNaN(c) || c < 0 {
			c = 0
		} else if c > 1 {
			c = 1
		}
		if c <= 0.0031308 {
			return 255 * (12.92 * c)
		}
		return 255 * (1.055*math.Pow(c, 1.0/2.4) - 0.055)
	}
	return RGBA{R: encode(linR), G: encode(linG), B: encode(linB), A: a}
}

func unicodeDigit(r rune) (byte, bool) {
	if r >= '0' && r <= '9' {
		return byte(r), true
	}
	if r < utf8.RuneSelf || !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	if r <= 0xFFFF {
		r16 := uint16(r)
		for _, rng := range unicode.Nd.R16 {
			if r16 >= rng.Lo && r16 <= rng.Hi {
				return '0' + byte((r16-rng.Lo)%10), true
			}
		}
		return 0, false
	}
	r32 := uint32(r)
	for _, rng := range unicode.Nd.R32 {
		if r32 >= rng.Lo && r32 <= rng.Hi {
			return '0' + byte((r32-rng.Lo)%10), true
		}
	}
	return 0, false
}

func pyFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	neg := false
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		neg = true
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	if strings.EqualFold(s, "inf") || strings.EqualFold(s, "infinity") {
		if neg {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	}
	if strings.EqualFold(s, "nan") {
		return math.NaN(), true
	}
	var buf strings.Builder
	buf.Grow(len(s))
	for _, r := range s {
		if d, ok := unicodeDigit(r); ok {
			buf.WriteByte(d)
			continue
		}
		switch r {
		case '.', '_', 'e', 'E', '+', '-':
			buf.WriteByte(byte(r))
		default:
			return 0, false
		}
	}
	norm := buf.String()
	if !pyFloatDecRe.MatchString(norm) {
		return 0, false
	}
	clean := strings.ReplaceAll(norm, "_", "")
	if neg {
		clean = "-" + clean
	}
	v, err := strconv.ParseFloat(clean, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return v, true
}

func parseChannel(token string, full float64) (float64, bool) {
	if strings.HasSuffix(token, "%") {
		v, ok := pyFloat(token[:len(token)-1])
		if !ok {
			return 0, false
		}
		return v / 100 * full, true
	}
	return pyFloat(token)
}

func ParseColor(value string) (RGBA, bool) {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "transparent" {
		return RGBA{}, true
	}
	if m := hexColorRe.FindStringSubmatch(v); m != nil {
		digits := m[1]
		if len(digits) == 3 || len(digits) == 4 || len(digits) == 6 || len(digits) == 8 {
			if len(digits) == 3 || len(digits) == 4 {
				var expanded strings.Builder
				expanded.Grow(len(digits) * 2)
				for i := range len(digits) {
					expanded.WriteByte(digits[i])
					expanded.WriteByte(digits[i])
				}
				digits = expanded.String()
			}
			vals := make([]float64, 0, 4)
			for i := 0; i < len(digits); i += 2 {
				n, err := strconv.ParseUint(digits[i:i+2], 16, 8)
				if err != nil {
					return RGBA{}, false
				}
				vals = append(vals, float64(n))
			}
			a := 1.0
			if len(vals) == 4 {
				a = vals[3] / 255.0
			}
			return RGBA{R: vals[0], G: vals[1], B: vals[2], A: a}, true
		}
	}
	if m := bareHSLRe.FindStringSubmatch(v); m != nil {
		h, ok1 := pyFloat(m[1])
		s, ok2 := pyFloat(m[2])
		l, ok3 := pyFloat(m[3])
		if !ok1 || !ok2 || !ok3 {
			return RGBA{}, false
		}
		return hslToRGBA(h, s/100, l/100, 1.0)
	}
	if m := colorFuncCallRe.FindStringSubmatch(v); m != nil {
		fn := m[1]
		rawArgs := colorArgSplitRe.Split(strings.TrimSpace(m[2]), -1)
		args := make([]string, 0, len(rawArgs))
		for _, tok := range rawArgs {
			if tok != "" {
				args = append(args, tok)
			}
		}
		if len(args) != 3 && len(args) != 4 {
			return RGBA{}, false
		}
		a := 1.0
		if len(args) == 4 {
			var ok bool
			a, ok = parseChannel(args[3], 1.0)
			if !ok {
				return RGBA{}, false
			}
		}
		if strings.HasPrefix(fn, "rgb") {
			r, ok1 := parseChannel(args[0], 255)
			g, ok2 := parseChannel(args[1], 255)
			b, ok3 := parseChannel(args[2], 255)
			if !ok1 || !ok2 || !ok3 {
				return RGBA{}, false
			}
			return RGBA{R: r, G: g, B: b, A: a}, true
		}
		hueIdx := 2
		if strings.HasPrefix(fn, "hsl") {
			hueIdx = 0
		}
		hue, ok := pyFloat(strings.TrimSuffix(args[hueIdx], "deg"))
		if !ok {
			return RGBA{}, false
		}
		if strings.HasPrefix(fn, "hsl") {
			s, ok1 := pyFloat(strings.TrimRight(args[1], "%"))
			l, ok2 := pyFloat(strings.TrimRight(args[2], "%"))
			if !ok1 || !ok2 {
				return RGBA{}, false
			}
			return hslToRGBA(hue, s/100, l/100, a)
		}
		l, ok1 := parseChannel(args[0], 1.0)
		c, ok2 := parseChannel(args[1], 0.4)
		if !ok1 || !ok2 {
			return RGBA{}, false
		}
		if math.IsNaN(hue) || math.IsInf(hue, 0) {
			return RGBA{}, false
		}
		return oklchToRGBA(l, c, hue, a), true
	}
	return RGBA{}, false
}

func ParseLength(value string) (float64, bool) {
	m := lengthRe.FindStringSubmatch(value)
	if m == nil {
		return 0, false
	}
	number, ok := pyFloat(m[1])
	if !ok {
		return 0, false
	}
	if m[2] == "rem" {
		return number * 16, true
	}
	if m[2] != "" || number == 0 {
		return number, true
	}
	return 0, false
}

func ResolveCSSLength(expr string, tokens map[string]string) (float64, bool) {
	operand := func(s string) (float64, bool) {
		s = strings.TrimSpace(s)
		if m := varRefRe.FindStringSubmatch(s); m != nil {
			return ParseLength(tokens[m[1]])
		}
		return ParseLength(s)
	}
	trimmed := strings.TrimSpace(expr)
	if m := calcRe.FindStringSubmatch(trimmed); m != nil {
		a, okA := operand(m[1])
		b, okB := operand(m[3])
		if !okA || !okB {
			return 0, false
		}
		if m[2] == "+" {
			return a + b, true
		}
		return a - b, true
	}
	return operand(trimmed)
}

func resolveVar(value string, tokens map[string]string) (string, bool) {
	if m := varRefRe.FindStringSubmatch(strings.TrimSpace(value)); m != nil {
		v, ok := tokens[m[1]]
		return v, ok
	}
	return value, true
}

func flattenColor(c RGBA, backdrop RGB) RGB {
	return RGB{
		R: c.R*c.A + backdrop.R*(1-c.A),
		G: c.G*c.A + backdrop.G*(1-c.A),
		B: c.B*c.A + backdrop.B*(1-c.A),
	}
}

func luminance(c RGB) float64 {
	linear := func(v float64) float64 {
		s := v / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func ContrastRatio(background, foreground RGBA) float64 {
	bg := flattenColor(background, whiteBackdrop)
	l1 := luminance(bg)
	l2 := luminance(flattenColor(foreground, bg))
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func ValidateContractSchema(contract *Contract) []report.Violation {
	p := contract.RelPath
	var out []report.Violation
	add := func(rule, msg string) {
		out = append(out, report.Violation{Rule: rule, File: p, Msg: msg})
	}

	if !slices.Equal(contract.Sections, CanonicalH2Sections) {
		add("design.sections", fmt.Sprintf(
			"%s: H2 sections must be exactly %s in order, got %s",
			p, pyListRepr(CanonicalH2Sections), pyListRepr(contract.Sections),
		))
	}

	for _, sec := range []string{"colors", "rounded", "spacing"} {
		m := flatSectionMap(contract, sec)
		for _, key := range sortedKeys(m) {
			val := m[key]
			if strings.ContainsAny(val, "{}") {
				add("design.primitive-ref", fmt.Sprintf("%s: %s.%s must be a literal primitive, not a token reference: %s", p, sec, key, val))
			}
		}
	}
	for _, role := range sortedKeys(contract.Typography) {
		props := contract.Typography[role]
		for _, prop := range sortedKeys(props) {
			val := props[prop]
			if strings.ContainsAny(val, "{}") {
				add("design.primitive-ref", fmt.Sprintf("%s: typography.%s.%s must be a literal primitive, not a token reference: %s", p, role, prop, val))
			}
		}
	}

	for _, comp := range sortedKeys(contract.Components) {
		props := contract.Components[comp]
		for _, prop := range sortedKeys(props) {
			val := props[prop]
			matches := tokenRefRe.FindAllStringSubmatch(val, -1)
			for _, m := range matches {
				cat, key := m[1], m[2]
				if !contractHasToken(contract, cat, key) {
					add("design.unresolved-token", fmt.Sprintf("%s: components.%s.%s references unresolved token {%s.%s}", p, comp, prop, cat, key))
				}
			}
			stripped := tokenRefRe.ReplaceAllString(val, "")
			if strings.ContainsAny(stripped, "{}") {
				add("design.malformed-token", fmt.Sprintf("%s: components.%s.%s has a malformed token reference: %s", p, comp, prop, val))
			}
		}
	}

	for _, key := range sortedKeys(contract.Colors) {
		val := contract.Colors[key]
		if _, ok := ParseColor(val); !ok {
			add("design.color-parse", fmt.Sprintf("%s: colors.%s is not a parseable color: %s", p, key, val))
		}
	}

	for _, key := range sortedKeys(contract.Spacing) {
		val := contract.Spacing[key]
		px, ok := ParseLength(val)
		if !ok || px < 0 || math.Mod(round6(px), SpacingGridPx) != 0 {
			add("design.spacing-grid", fmt.Sprintf("%s: spacing.%s must be 0 or a positive multiple of %dpx: %s", p, key, SpacingGridPx, val))
		}
	}

	return out
}

func contractHasToken(c *Contract, category, key string) bool {
	switch category {
	case "colors":
		_, ok := c.Colors[key]
		return ok
	case "typography":
		_, ok := c.Typography[key]
		return ok
	case "rounded":
		_, ok := c.Rounded[key]
		return ok
	case "spacing":
		_, ok := c.Spacing[key]
		return ok
	default:
		return false
	}
}

func resolveContractColor(val string, hasVal bool, contract *Contract) (RGBA, bool) {
	if !hasVal {
		return RGBA{}, false
	}
	trimmed := strings.TrimSpace(val)
	if m := exactColorRefRe.FindStringSubmatch(trimmed); m != nil {
		target, ok := contract.Colors[m[1]]
		if !ok {
			return RGBA{}, false
		}
		trimmed = target
	}
	return ParseColor(trimmed)
}

func ValidateContrast(contract *Contract) []report.Violation {
	type checkPair struct {
		label string
		bgVal string
		hasBG bool
		fgVal string
		hasFG bool
	}

	var checks []checkPair
	for _, pair := range [][2]string{
		{"background", "foreground"},
		{"surface", "foreground"},
		{"background", "mutedForeground"},
	} {
		bgVal, hasBG := contract.Colors[pair[0]]
		fgVal, hasFG := contract.Colors[pair[1]]
		checks = append(checks, checkPair{
			label: fmt.Sprintf("colors.%s/colors.%s", pair[0], pair[1]),
			bgVal: bgVal, hasBG: hasBG, fgVal: fgVal, hasFG: hasFG,
		})
	}
	for _, name := range sortedKeys(contract.Components) {
		props := contract.Components[name]
		bgVal, hasBG := props["backgroundColor"]
		fgVal, hasFG := props["textColor"]
		if hasBG && hasFG {
			checks = append(checks, checkPair{
				label: fmt.Sprintf("components.%s", name),
				bgVal: bgVal, hasBG: true, fgVal: fgVal, hasFG: true,
			})
		}
	}

	var out []report.Violation
	for _, ch := range checks {
		if (ch.hasBG && strings.ToLower(strings.TrimSpace(ch.bgVal)) == "transparent") ||
			(ch.hasFG && strings.ToLower(strings.TrimSpace(ch.fgVal)) == "transparent") {
			continue
		}
		bg, okBG := resolveContractColor(ch.bgVal, ch.hasBG, contract)
		fg, okFG := resolveContractColor(ch.fgVal, ch.hasFG, contract)
		if !okBG || !okFG {
			continue
		}
		ratio := ContrastRatio(bg, fg)
		if ratio < MinContrast {
			out = append(out, report.Violation{
				Rule: "design.contrast",
				File: contract.RelPath,
				Msg:  fmt.Sprintf("%s: contrast %.2f:1 < %.1f:1 for %s", contract.RelPath, ratio, MinContrast, ch.label),
			})
		}
	}
	return out
}

func ValidateCSSAlignment(contract *Contract, cssTokens map[string]string, binding config.DesignSurfaceConfig) []report.Violation {
	p := contract.RelPath
	var out []report.Violation
	add := func(rule, msg string) {
		out = append(out, report.Violation{Rule: rule, File: p, Msg: msg})
	}

	for _, key := range sortedKeys(contract.Colors) {
		if _, mapped := binding.ColorVarMap[key]; !mapped {
			add("design.css-unmapped", fmt.Sprintf("%s: colors.%s has no CSS custom property mapping in design_surfaces", p, key))
		}
	}

	for _, key := range sortedKeys(binding.ColorVarMap) {
		cssVar := binding.ColorVarMap[key]
		designVal, hasDesign := contract.Colors[key]
		cssVal, hasCSS := cssTokens[cssVar]
		if !hasDesign || !hasCSS {
			side := fmt.Sprintf("CSS :root (%s)", cssVar)
			if !hasDesign {
				side = "DESIGN.md"
			}
			add("design.css-missing-token", fmt.Sprintf("%s: colors.%s is mapped to %s but missing from %s", p, key, cssVar, side))
			continue
		}
		dRGBA, dOK := ParseColor(designVal)
		resolved, _ := resolveVar(cssVal, cssTokens)
		cRGBA, cOK := ParseColor(resolved)
		if !dOK || !cOK {
			add("design.css-uncomparable", fmt.Sprintf("%s: colors.%s cannot be compared with %s: DESIGN.md %s vs CSS %s", p, key, cssVar, designVal, cssVal))
			continue
		}
		dFlat := flattenColor(dRGBA, whiteBackdrop)
		cFlat := flattenColor(cRGBA, whiteBackdrop)
		maxDiff := math.Max(math.Abs(dFlat.R-cFlat.R), math.Max(math.Abs(dFlat.G-cFlat.G), math.Abs(dFlat.B-cFlat.B)))
		if maxDiff > ColorTolerance {
			add("design.css-color-drift", fmt.Sprintf("%s: colors.%s drifts from %s: DESIGN.md %s vs CSS %s", p, key, cssVar, designVal, cssVal))
		}
	}

	for _, key := range sortedKeys(binding.RadiusVarMap) {
		expr := binding.RadiusVarMap[key]
		designVal, hasDesign := contract.Rounded[key]
		if !hasDesign {
			add("design.css-missing-token", fmt.Sprintf("%s: rounded.%s is mapped to %s but missing from DESIGN.md", p, key, expr))
			continue
		}
		dPx, dOK := ParseLength(designVal)
		cPx, cOK := ResolveCSSLength(expr, cssTokens)
		if !dOK || !cOK {
			add("design.css-uncomparable", fmt.Sprintf("%s: rounded.%s cannot be compared with %s: DESIGN.md %s", p, key, expr, designVal))
		} else if math.Abs(dPx-cPx) > RadiusTolerance {
			add("design.css-radius-drift", fmt.Sprintf("%s: rounded.%s drifts from %s: DESIGN.md %s vs CSS %.6gpx", p, key, expr, designVal, cPx))
		}
	}

	return out
}

func discoverDesignMDs(root string) []string {
	var found []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root {
				if _, excluded := MdScanExcludedDirs[d.Name()]; excluded {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if d.Name() == "DESIGN.md" {
			if rel, rerr := filepath.Rel(root, p); rerr == nil {
				found = append(found, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	slices.Sort(found)
	return found
}

func ValidateRepoDesignMDLocations(root string, surfaces map[string]config.DesignSurfaceConfig, order []string) []report.Violation {
	discovered := discoverDesignMDs(root)
	var out []report.Violation
	if len(surfaces) == 0 {
		out = append(out, report.Violation{
			Rule: "design.config-empty",
			File: config.ConfigRelPath,
			Msg:  "docs/.ssot.json: no design_surfaces configured",
		})
	}
	for _, rel := range orderedSurfaceKeys(surfaces, order) {
		if !isRegularFile(filepath.Join(root, filepath.FromSlash(rel))) {
			out = append(out, report.Violation{
				Rule: "design.surface-missing",
				File: rel,
				Msg:  fmt.Sprintf("registered DESIGN.md is missing: %s", rel),
			})
		}
	}
	for _, rel := range discovered {
		if _, ok := surfaces[rel]; !ok {
			out = append(out, report.Violation{
				Rule: "design.surface-unregistered",
				File: rel,
				Msg:  fmt.Sprintf("%s: DESIGN.md is not registered in docs/.ssot.json design_surfaces", rel),
			})
		}
	}
	return out
}

func effectiveSourceRoots(root, designRel string, binding config.DesignSurfaceConfig) []string {
	if len(binding.SourceRoots) > 0 {
		return binding.SourceRoots
	}
	parent := path.Dir(designRel)
	if parent == "." {
		return []string{"src"}
	}
	candidate := parent + "/src"
	if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(candidate))); err == nil && info.IsDir() {
		return []string{candidate}
	}
	return []string{parent}
}

func buildSurfaceScope(root string, surfaces map[string]config.DesignSurfaceConfig, order []string) SurfaceScope {
	seenRoots := make(map[string]struct{})
	scope := SurfaceScope{
		TokenSourceFiles: make(map[string]struct{}),
	}
	for _, designRel := range orderedSurfaceKeys(surfaces, order) {
		binding := surfaces[designRel]
		roots := effectiveSourceRoots(root, designRel, binding)
		for _, r := range roots {
			if _, ok := seenRoots[r]; !ok {
				seenRoots[r] = struct{}{}
				scope.SourceRoots = append(scope.SourceRoots, r)
			}
		}
		for _, cssRel := range binding.CSSPaths {
			scope.TokenSourceFiles[cssRel] = struct{}{}
		}
		for tokRel := range binding.TokenSourceFiles {
			scope.TokenSourceFiles[tokRel] = struct{}{}
		}
		suffixes := binding.SourceSuffixes
		if len(suffixes) == 0 {
			suffixes = config.DefaultDesignSourceSuffixes
		}
		prefixes := make([]string, len(roots))
		for i, r := range roots {
			prefixes[i] = r + "/"
		}
		scope.Matchers = append(scope.Matchers, scopeMatcher{
			prefixes: prefixes,
			suffixes: suffixes,
		})
	}
	return scope
}

func inScope(rel string, matchers []scopeMatcher) bool {
	base := path.Base(rel)
	if testSpecFileRe.MatchString(base) || strings.Contains("/"+rel, "/__tests__/") {
		return false
	}
	for _, m := range matchers {
		prefixMatch := false
		for _, p := range m.prefixes {
			if strings.HasPrefix(rel, p) {
				prefixMatch = true
				break
			}
		}
		if !prefixMatch {
			continue
		}
		for _, s := range m.suffixes {
			if strings.HasSuffix(rel, s) {
				return true
			}
		}
	}
	return false
}

func addedDiffLines(diff string) []AddedLine {
	var out []AddedLine
	curPath := ""
	lineno := 0
	header := false
	for _, line := range splitLines(diff) {
		if strings.HasPrefix(line, "diff --git ") {
			header = true
			curPath = ""
		} else if header && strings.HasPrefix(line, "+++ ") {
			if strings.HasPrefix(line, "+++ b/") {
				curPath = strings.TrimRight(line[6:], "\t")
			} else {
				curPath = ""
			}
		} else if m := diffHunkRe.FindStringSubmatch(line); m != nil {
			header = false
			lineno, _ = strconv.Atoi(m[1])
		} else if !header && curPath != "" && strings.HasPrefix(line, "+") {
			out = append(out, AddedLine{Rel: curPath, Line: lineno, Text: line[1:]})
			lineno++
		}
	}
	return out
}

func stripComments(line string) string {
	line = inlineBlockCommRe.ReplaceAllString(line, "")
	for i := 0; i+1 < len(line); i++ {
		if line[i] == '/' && line[i+1] == '/' {
			if i == 0 || line[i-1] != ':' {
				line = line[:i]
				break
			}
		}
	}
	trimmed := trimLeftSpace(line)
	if strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*/") {
		return ""
	}
	if strings.HasPrefix(trimmed, "*") {
		after := trimLeftSpace(trimmed[1:])
		if !strings.HasPrefix(after, "{") {
			return ""
		}
	}
	return line
}

func hasTopLevelComma(value string) bool {
	depth := 0
	for i := range len(value) {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

func isOffGrid(px string) bool {
	v, ok := pyFloat(px)
	if !ok {
		return false
	}
	return v > 1 && math.Mod(round6(v), SpacingGridPx) != 0
}

func coalesceAddedStatements(added []AddedLine) []Statement {
	var out []Statement
	curRel := ""
	startN, prevN := 0, 0
	var buf []string
	flush := func() {
		if len(buf) > 0 && curRel != "" {
			out = append(out, Statement{Rel: curRel, Line: startN, Code: strings.Join(buf, " ")})
			buf = nil
		}
	}
	for _, item := range added {
		clean := stripComments(item.Text)
		if len(buf) > 0 && item.Rel == curRel && item.Line == prevN+1 {
			buf = append(buf, clean)
			prevN = item.Line
			if strings.ContainsAny(clean, ";{}") {
				flush()
			}
			continue
		}
		flush()
		if openCSSDeclRe.MatchString(clean) {
			curRel = item.Rel
			startN = item.Line
			prevN = item.Line
			buf = []string{clean}
		} else {
			out = append(out, Statement{Rel: item.Rel, Line: item.Line, Code: clean})
		}
	}
	flush()
	return out
}

func stripTokenDecls(s string) string {
	var out strings.Builder
	last := 0
	pos := 0
	for pos < len(s) {
		loc := tokenDeclBodyRe.FindStringIndex(s[pos:])
		if loc == nil {
			break
		}
		absStart := pos + loc[0]
		absEnd := pos + loc[1]
		ok := true
		if absStart > 0 {
			prev, _ := utf8.DecodeLastRuneInString(s[:absStart])
			if pyre.IsWord(prev) || prev == '-' {
				ok = false
			}
		}
		if ok {
			out.WriteString(s[last:absStart])
			last = absEnd
			pos = absEnd
		} else {
			pos = absStart + 1
		}
	}
	if last == 0 {
		return s
	}
	out.WriteString(s[last:])
	return out.String()
}

func stripVarColorFns(code string) string {
	matches := pyre.FindAllSubmatchIndex(varColorFnRe, code, true, false)
	if len(matches) == 0 {
		return code
	}
	var out strings.Builder
	last := 0
	for _, loc := range matches {
		out.WriteString(code[last:loc[0]])
		last = loc[1]
	}
	out.WriteString(code[last:])
	return out.String()
}

func hasRawHexLiteral(s string) bool {
	offset := 0
	for offset < len(s) {
		loc := hexLiteralScanRe.FindStringSubmatchIndex(s[offset:])
		if loc == nil {
			return false
		}
		absStart := offset + loc[0]
		absEnd := offset + loc[1]
		digitsLen := loc[3] - loc[2]

		validLen := digitsLen == 3 || digitsLen == 4 || digitsLen == 6 || digitsLen == 8
		if validLen {
			prefix := s[:absStart]
			exempt := strings.HasSuffix(prefix, "url(") ||
				strings.HasSuffix(prefix, `href="`) ||
				strings.HasSuffix(prefix, `href='`)
			if !exempt && pyre.HasWordBoundary(s, absEnd) {
				return true
			}
		}
		offset = absStart + 1
	}
	return false
}

func hasOffGridTWSpacing(code string) bool {
	pos := 0
	for pos < len(code) {
		loc := twSpacingBodyRe.FindStringSubmatchIndex(code[pos:])
		if loc == nil {
			return false
		}
		absStart := pos + loc[0]
		absEnd := pos + loc[1]
		ok := true
		if absStart > 0 {
			b := code[absStart-1]
			if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' {
				ok = false
			}
		}
		if ok {
			px := code[pos+loc[2] : pos+loc[3]]
			if isOffGrid(px) {
				return true
			}
			pos = absEnd
		} else {
			pos = absStart + 1
		}
	}
	return false
}

func hasOffGridCSSSpacing(code string) bool {
	pos := 0
	for pos < len(code) {
		loc := cssSpacingBodyRe.FindStringSubmatchIndex(code[pos:])
		if loc == nil {
			return false
		}
		absStart := pos + loc[0]
		absEnd := pos + loc[1]
		ok := true
		if absStart > 0 {
			prev, _ := utf8.DecodeLastRuneInString(code[:absStart])
			if pyre.IsWord(prev) || prev == '-' {
				ok = false
			}
		}
		if ok {
			val := code[pos+loc[2] : pos+loc[3]]
			if hasOffGridPx(val) {
				return true
			}
			pos = absEnd
		} else {
			pos = absStart + 1
		}
	}
	return false
}

func hasOffGridPx(val string) bool {
	pos := 0
	for pos < len(val) {
		loc := pxBodyRe.FindStringSubmatchIndex(val[pos:])
		if loc == nil {
			return false
		}
		absStart := pos + loc[0]
		absEnd := pos + loc[1]
		ok := true
		if absStart > 0 {
			prev, _ := utf8.DecodeLastRuneInString(val[:absStart])
			if pyre.IsDigit(prev) || prev == '.' {
				ok = false
			}
		}
		if ok {
			px := val[pos+loc[2] : pos+loc[3]]
			if isOffGrid(px) {
				return true
			}
			pos = absEnd
		} else {
			pos = absStart + 1
		}
	}
	return false
}

func codeViolations(code string) []struct{ rule, msg string } {
	var found []struct{ rule, msg string }
	colorScan := stripVarColorFns(code)
	if hasRawHexLiteral(colorScan) || pyre.FindSubmatchIndex(colorFnScanRe, colorScan, true, false) != nil {
		found = append(found, struct{ rule, msg string }{
			rule: "design.diff-raw-color",
			msg:  "raw color literal; use a DESIGN.md token via CSS custom property",
		})
	}
	if pyre.FindSubmatchIndex(gradientScanRe, code, true, false) != nil {
		found = append(found, struct{ rule, msg string }{
			rule: "design.diff-gradient",
			msg:  "raw gradient; the design system is flat",
		})
	}
	multiShadow := false
	for _, m := range boxShadowScanRe.FindAllStringSubmatch(code, -1) {
		if hasTopLevelComma(m[1]) && strings.TrimSpace(m[1]) != "none" {
			multiShadow = true
			break
		}
	}
	if !multiShadow {
		for _, m := range twShadowScanRe.FindAllStringSubmatch(code, -1) {
			if hasTopLevelComma(m[1]) {
				multiShadow = true
				break
			}
		}
	}
	if multiShadow {
		found = append(found, struct{ rule, msg string }{
			rule: "design.diff-multi-shadow",
			msg:  "multi-layer shadow; use a single elevation shadow token",
		})
	}
	if hasOffGridTWSpacing(code) || hasOffGridCSSSpacing(code) {
		found = append(found, struct{ rule, msg string }{
			rule: "design.diff-off-grid-spacing",
			msg:  fmt.Sprintf("off-grid pixel spacing; use multiples of %dpx", SpacingGridPx),
		})
	}
	return found
}

func runGit(root string, args ...string) (string, error) {
	fullArgs := append([]string{"-c", "core.quotepath=false"}, args...)
	cmd := exec.Command("git", fullArgs...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if errText != "" {
			return "", fmt.Errorf("%w: %s", err, errText)
		}
		return "", err
	}
	return stdout.String(), nil
}

func ScanIncrementalDiff(root, baseRef string, surfaces map[string]config.DesignSurfaceConfig, order []string) ([]report.Violation, error) {
	if baseRef == "" || len(surfaces) == 0 {
		return nil, nil
	}
	scope := buildSurfaceScope(root, surfaces, order)
	if len(scope.SourceRoots) == 0 {
		return nil, nil
	}

	mb, err := runGit(root, "merge-base", baseRef, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("cannot scan design-system diff against %s: %w", baseRef, err)
	}
	base := strings.TrimSpace(mb)

	diffArgs := append([]string{"diff", "-U0", "--no-color", "--no-renames", base, "--"}, scope.SourceRoots...)
	diffOut, err := runGit(root, diffArgs...)
	if err != nil {
		return nil, fmt.Errorf("cannot scan design-system diff against %s: %w", baseRef, err)
	}

	lsArgs := append([]string{"ls-files", "-z", "--others", "--exclude-standard", "--"}, scope.SourceRoots...)
	untrackedOut, err := runGit(root, lsArgs...)
	if err != nil {
		return nil, fmt.Errorf("cannot scan design-system diff against %s: %w", baseRef, err)
	}

	added := addedDiffLines(diffOut)
	for _, rel := range strings.Split(untrackedOut, "\x00") {
		if rel == "" || !inScope(rel, scope.Matchers) {
			continue
		}
		fullPath := filepath.Join(root, filepath.FromSlash(rel))
		if !isRegularFile(fullPath) {
			continue
		}
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("cannot scan design-system diff against %s: %w", baseRef, err)
		}
		for i, line := range splitLines(string(raw)) {
			added = append(added, AddedLine{Rel: rel, Line: i + 1, Text: line})
		}
	}

	scoped := make([]AddedLine, 0, len(added))
	for _, a := range added {
		if inScope(a.Rel, scope.Matchers) {
			scoped = append(scoped, a)
		}
	}

	var out []report.Violation
	for _, stmt := range coalesceAddedStatements(scoped) {
		code := stmt.Code
		if _, isTok := scope.TokenSourceFiles[stmt.Rel]; isTok {
			code = stripTokenDecls(code)
		}
		for _, hit := range codeViolations(code) {
			out = append(out, report.Violation{
				Rule: hit.rule,
				File: stmt.Rel,
				Line: stmt.Line,
				Msg:  fmt.Sprintf("%s:%d: %s", stmt.Rel, stmt.Line, hit.msg),
			})
		}
	}
	return out, nil
}

func isPyLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		return true
	}
	return false
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if isPyLineBreak(r) {
			lines = append(lines, text[start:i])
			i += size
			if r == '\r' && i < len(text) && text[i] == '\n' {
				i++
			}
			start = i
			continue
		}
		i += size
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

func trimLeftSpace(s string) string {
	return strings.TrimLeftFunc(s, pyre.IsSpace)
}

func trimRightSpace(s string) string {
	return strings.TrimRightFunc(s, pyre.IsSpace)
}

func round6(v float64) float64 {
	s := strconv.FormatFloat(v, 'f', 6, 64)
	r, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return v
	}
	return r
}

func orderedSurfaceKeys(surfaces map[string]config.DesignSurfaceConfig, order []string) []string {
	if len(order) == 0 {
		return sortedKeys(surfaces)
	}
	seen := make(map[string]struct{}, len(order))
	out := make([]string, 0, len(surfaces))
	for _, k := range order {
		if _, ok := surfaces[k]; ok {
			if _, dup := seen[k]; !dup {
				seen[k] = struct{}{}
				out = append(out, k)
			}
		}
	}
	if len(out) < len(surfaces) {
		for _, k := range sortedKeys(surfaces) {
			if _, dup := seen[k]; !dup {
				out = append(out, k)
			}
		}
	}
	return out
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func pyRepr(s string) string {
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
			if r == rune(quote) {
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

func pyListRepr(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = pyRepr(item)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
