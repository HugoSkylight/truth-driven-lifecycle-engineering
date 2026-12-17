package design

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

const testRel = "web/orders/DESIGN.md"

var testBinding = config.DesignSurfaceConfig{
	CSSPaths: []string{"theme.css"},
	ColorVarMap: map[string]string{
		"background":        "--background",
		"foreground":        "--foreground",
		"surface":           "--card",
		"primary":           "--primary",
		"primaryForeground": "--primary-foreground",
		"mutedForeground":   "--muted-foreground",
		"border":            "--border",
	},
	RadiusVarMap: map[string]string{
		"lg": "var(--radius)",
		"md": "calc(var(--radius) - 2px)",
	},
}

const testCSS = `:root { --background: #ffffff; --foreground: oklch(0.145 0 0); --card: #ffffff; ` +
	`--primary: 221.2 83.2% 53.3%; --primary-foreground: #ffffff; ` +
	`--muted-foreground: rgb(100, 116, 139); --border: rgba(0, 0, 0, 0.1); --radius: 0.625rem; }`

func defaultColors() map[string]string {
	return map[string]string{
		"background":        "#ffffff",
		"foreground":        "#0a0a0a",
		"surface":           "#ffffff",
		"primary":           "#2563eb",
		"primaryForeground": "#ffffff",
		"mutedForeground":   "#64748b",
		"border":            "#e6e6e6",
	}
}

func defaultTypography() map[string]map[string]string {
	return map[string]map[string]string{
		"body":  {"fontFamily": "sans-serif", "fontSize": "16px", "fontWeight": "400", "lineHeight": "1.5"},
		"label": {"fontFamily": "sans-serif", "fontSize": "14px", "fontWeight": "500", "lineHeight": "1.5"},
	}
}

func defaultSpacing() map[string]string {
	return map[string]string{"xs": "4px", "sm": "8px", "md": "12px", "lg": "16px"}
}

func defaultComponents() map[string]map[string]string {
	return map[string]map[string]string{
		"button": {
			"backgroundColor": "{colors.primary}",
			"textColor":       "{colors.primaryForeground}",
			"typography":      "{typography.label}",
			"rounded":         "{rounded.md}",
			"padding":         "{spacing.sm} {spacing.lg}",
			"height":          "36px",
		},
		"card": {
			"backgroundColor": "{colors.surface}",
			"textColor":       "{colors.foreground}",
			"rounded":         "{rounded.lg}",
		},
		"navItem": {
			"backgroundColor": "transparent",
			"textColor":       "{colors.mutedForeground}",
			"typography":      "{typography.label}",
		},
	}
}

type fixtureOpts struct {
	colors     map[string]string
	typography map[string]map[string]string
	spacing    map[string]string
	components map[string]map[string]string
	sections   []string
	extraFront string
}

func buildDesignText(opts fixtureOpts) string {
	colors := opts.colors
	if colors == nil {
		colors = defaultColors()
	}
	typography := opts.typography
	if typography == nil {
		typography = defaultTypography()
	}
	spacing := opts.spacing
	if spacing == nil {
		spacing = defaultSpacing()
	}
	components := opts.components
	if components == nil {
		components = defaultComponents()
	}
	sections := opts.sections
	if sections == nil {
		sections = CanonicalH2Sections
	}

	writeFlat := func(b *strings.Builder, name string, m map[string]string) {
		b.WriteString(name + ":\n")
		for _, k := range sortedKeys(m) {
			b.WriteString("  " + k + `: "` + m[k] + "\"\n")
		}
	}
	writeNested := func(b *strings.Builder, name string, m map[string]map[string]string) {
		b.WriteString(name + ":\n")
		for _, entry := range sortedKeys(m) {
			b.WriteString("  " + entry + ":\n")
			for _, prop := range sortedKeys(m[entry]) {
				b.WriteString("    " + prop + `: "` + m[entry][prop] + "\"\n")
			}
		}
	}

	var front strings.Builder
	front.WriteString("name: \"Test\"\ndescription: \"Test surface\"\n")
	writeFlat(&front, "colors", colors)
	writeNested(&front, "typography", typography)
	writeFlat(&front, "rounded", map[string]string{"md": "8px", "lg": "10px"})
	writeFlat(&front, "spacing", spacing)
	writeNested(&front, "components", components)
	front.WriteString(opts.extraFront)

	var body strings.Builder
	for i, s := range sections {
		if i > 0 {
			body.WriteString("\n")
		}
		body.WriteString("## " + s + "\n\ntext\n")
	}
	return "---\n" + front.String() + "---\n\n# Title\n\n" + body.String()
}

func allViolations(text, css string) []string {
	contract, errs := ParseDesignMD(testRel, text)
	if contract == nil {
		return violationMsgs(errs)
	}
	var all []report.Violation
	all = append(all, ValidateContractSchema(contract)...)
	all = append(all, ValidateContrast(contract)...)
	all = append(all, ValidateCSSAlignment(contract, ParseCSSRootTokens(css), testBinding)...)
	return violationMsgs(all)
}

func violationMsgs(vs []report.Violation) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Msg
	}
	return out
}

func scanIncrementalDiff(t *testing.T, root, baseRef string, surfaces map[string]config.DesignSurfaceConfig, order []string) []report.Violation {
	t.Helper()
	violations, err := ScanIncrementalDiff(root, baseRef, surfaces, order)
	if err != nil {
		t.Fatal(err)
	}
	return violations
}

func hasContaining(msgs []string, needle string) bool {
	for _, m := range msgs {
		if strings.Contains(m, needle) {
			return true
		}
	}
	return false
}

func TestValidContractWithMatchingCSSPasses(t *testing.T) {
	if got := allViolations(buildDesignText(fixtureOpts{}), testCSS); len(got) != 0 {
		t.Fatalf("expected clean, got %v", got)
	}
	numericTypo := strings.ReplaceAll(buildDesignText(fixtureOpts{}), `fontWeight: "500"`, `fontWeight: 500`)
	numericTypo = strings.ReplaceAll(numericTypo, `lineHeight: "1.5"`, `lineHeight: 1.5`)
	if got := allViolations(numericTypo, testCSS); len(got) != 0 {
		t.Fatalf("expected numeric typography to pass, got %v", got)
	}
}

func TestMissingOrReorderedH2IsRejected(t *testing.T) {
	missing := CanonicalH2Sections[:len(CanonicalH2Sections)-1]
	reordered := append([]string{CanonicalH2Sections[1], CanonicalH2Sections[0]}, CanonicalH2Sections[2:]...)
	for _, variant := range [][]string{missing, reordered} {
		got := allViolations(buildDesignText(fixtureOpts{sections: variant}), testCSS)
		if !hasContaining(got, "H2 sections") {
			t.Fatalf("expected H2 sections violation for %v, got %v", variant, got)
		}
	}
}

func TestH2InsideFencedCodeIsIgnored(t *testing.T) {
	text := buildDesignText(fixtureOpts{}) + "\n```md\n## Not A Section\n```\n"
	if got := allViolations(text, testCSS); len(got) != 0 {
		t.Fatalf("expected clean, got %v", got)
	}
}

func TestUnknownComponentOrTypographyPropertyIsRejected(t *testing.T) {
	badComp := buildDesignText(fixtureOpts{
		components: map[string]map[string]string{
			"card": {"backgroundColor": "{colors.surface}", "shadow": "none"},
		},
	})
	if got := allViolations(badComp, testCSS); !hasContaining(got, "unknown component property") {
		t.Fatalf("expected unknown component property violation, got %v", got)
	}

	badTypo := buildDesignText(fixtureOpts{
		typography: map[string]map[string]string{
			"body": {"fontFamily": "sans-serif", "color": "#000"},
		},
	})
	if got := allViolations(badTypo, testCSS); !hasContaining(got, "unknown typography property") {
		t.Fatalf("expected unknown typography property violation, got %v", got)
	}
}

func TestUnresolvedOrPrimitiveTokenReferenceIsRejected(t *testing.T) {
	for _, ref := range []string{"{colors.missing}", "{typography.missing}", "{radius.md}", "{rounded.huge}"} {
		text := buildDesignText(fixtureOpts{
			components: map[string]map[string]string{
				"card": {"backgroundColor": ref},
			},
		})
		if got := allViolations(text, testCSS); !hasContaining(got, "unresolved token") {
			t.Fatalf("expected unresolved token for %s, got %v", ref, got)
		}
	}

	colors := defaultColors()
	colors["surface"] = "{colors.background}"
	if got := allViolations(buildDesignText(fixtureOpts{colors: colors}), testCSS); !hasContaining(got, "literal primitive") {
		t.Fatalf("expected literal primitive violation, got %v", got)
	}
}

func TestLowContrastIsRejected(t *testing.T) {
	colors := defaultColors()
	colors["mutedForeground"] = "#999999"
	got := allViolations(buildDesignText(fixtureOpts{colors: colors}), testCSS)
	found := false
	for _, v := range got {
		if strings.Contains(v, "contrast") && strings.Contains(v, "mutedForeground") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected mutedForeground contrast violation, got %v", got)
	}

	comps := map[string]map[string]string{
		"badge": {"backgroundColor": "{colors.background}", "textColor": "{colors.border}"},
	}
	if got := allViolations(buildDesignText(fixtureOpts{components: comps}), testCSS); !hasContaining(got, "components.badge") {
		t.Fatalf("expected components.badge contrast violation, got %v", got)
	}
}

func TestOffGridSpacingIsRejected(t *testing.T) {
	spacing := defaultSpacing()
	spacing["odd"] = "10px"
	if got := allViolations(buildDesignText(fixtureOpts{spacing: spacing}), testCSS); !hasContaining(got, "spacing.odd") {
		t.Fatalf("expected spacing.odd violation, got %v", got)
	}
}

func TestStructuralFrontmatterErrorsAreRejected(t *testing.T) {
	base := buildDesignText(fixtureOpts{})
	cases := map[string]string{
		"missing fence":         strings.Replace(base, "---\n", "", 1),
		"tab":                   strings.Replace(base, `  xs: "4px"`, "\txs: \"4px\"", 1),
		"duplicate key":         buildDesignText(fixtureOpts{extraFront: "name: \"Again\"\n"}),
		"unknown key":           buildDesignText(fixtureOpts{extraFront: "palette: \"x\"\n"}),
		"non-string scalar":     strings.Replace(base, `fontSize: "16px"`, `fontSize: 16`, 1),
		"empty map":             buildDesignText(fixtureOpts{spacing: map[string]string{}}),
		"empty typography role": buildDesignText(fixtureOpts{typography: map[string]map[string]string{"body": {}}}),
	}
	for label, text := range cases {
		t.Run(label, func(t *testing.T) {
			contract, errs := ParseDesignMD(testRel, text)
			if contract != nil || len(errs) == 0 {
				t.Fatalf("expected parse failure for %s, got contract=%v errs=%v", label, contract, errs)
			}
		})
	}
}

func TestColorFormatsNormalizeToSRGB(t *testing.T) {
	expected := map[string][3]float64{
		"#fff":                   {255, 255, 255},
		"#0a0a0a":                {10, 10, 10},
		"rgb(37, 99, 235)":       {37, 99, 235},
		"221.2 83.2% 53.3%":      {37, 99, 235},
		"hsl(221.2 83.2% 53.3%)": {37, 99, 235},
		"oklch(0.145 0 0)":       {10, 10, 10},
	}
	for raw, target := range expected {
		rgba, ok := ParseColor(raw)
		if !ok {
			t.Fatalf("failed to parse %q", raw)
		}
		actual := [3]float64{rgba.R, rgba.G, rgba.B}
		for i := range 3 {
			if math.Abs(actual[i]-target[i]) > 2.0 {
				t.Fatalf("color %q channel %d = %v, want %v (±2)", raw, i, actual[i], target[i])
			}
		}
	}
}

func TestLengthResolutionHandlesCalcAndVar(t *testing.T) {
	tokens := map[string]string{"--radius": "0.625rem"}
	for _, tc := range []struct {
		expr string
		want float64
		ok   bool
	}{
		{"var(--radius)", 10, true},
		{"calc(var(--radius) - 2px)", 8, true},
		{"calc(var(--radius) + 4px)", 14, true},
		{"var(--missing)", 0, false},
	} {
		got, ok := ResolveCSSLength(tc.expr, tokens)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("ResolveCSSLength(%q) = (%v, %v), want (%v, %v)", tc.expr, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCSSDriftIsRejectedForHexHSLAndOKLCH(t *testing.T) {
	drifts := map[string]string{
		"background": strings.Replace(testCSS, "--background: #ffffff", "--background: #f0f0f0", 1),
		"primary":    strings.Replace(testCSS, "221.2 83.2% 53.3%", "221.2 83.2% 40%", 1),
		"foreground": strings.Replace(testCSS, "oklch(0.145 0 0)", "oklch(0.3 0 0)", 1),
		"border":     strings.Replace(testCSS, "rgba(0, 0, 0, 0.1)", "rgba(0, 0, 0, 0.3)", 1),
	}
	for key, css := range drifts {
		got := allViolations(buildDesignText(fixtureOpts{}), css)
		if !hasContaining(got, "colors."+key+" drifts") {
			t.Fatalf("expected drift for %s, got %v", key, got)
		}
	}
}

func TestRadiusDriftAndMissingTokensAreRejected(t *testing.T) {
	css := strings.Replace(testCSS, "0.625rem", "0.75rem", 1)
	if got := allViolations(buildDesignText(fixtureOpts{}), css); !hasContaining(got, "rounded.lg drifts") {
		t.Fatalf("expected rounded.lg drift, got %v", got)
	}
	if got := allViolations(buildDesignText(fixtureOpts{}), strings.Replace(testCSS, "--primary", "--other", 1)); !hasContaining(got, "--primary") {
		t.Fatalf("expected --primary missing, got %v", got)
	}

	colors := defaultColors()
	delete(colors, "border")
	if got := allViolations(buildDesignText(fixtureOpts{colors: colors}), testCSS); !hasContaining(got, "colors.border") {
		t.Fatalf("expected colors.border missing, got %v", got)
	}

	unmapped := defaultColors()
	unmapped["unmapped"] = "#111111"
	if got := allViolations(buildDesignText(fixtureOpts{colors: unmapped}), testCSS); !hasContaining(got, "colors.unmapped has no CSS custom property mapping") {
		t.Fatalf("expected unmapped color violation, got %v", got)
	}
}

func TestSmallColorRoundingIsTolerated(t *testing.T) {
	css := strings.Replace(testCSS, "--background: #ffffff", "--background: #fefefe", 1)
	if got := allViolations(buildDesignText(fixtureOpts{}), css); len(got) != 0 {
		t.Fatalf("expected rounding tolerance, got %v", got)
	}
}

func repoSurfacesJSON(t *testing.T) string {
	t.Helper()
	payload := map[string]any{
		"design_surfaces": map[string]any{
			"web/orders/DESIGN.md": map[string]any{
				"css_paths":      []string{"web/orders/src/styles/theme.css"},
				"source_roots":   []string{"web/orders/src"},
				"color_var_map":  testBinding.ColorVarMap,
				"radius_var_map": testBinding.RadiusVarMap,
			},
			"web/booking/DESIGN.md": map[string]any{
				"css_paths":      []string{"web/booking/src/app.css", "web/booking/src/lib/styles/tokens.css"},
				"color_var_map":  testBinding.ColorVarMap,
				"radius_var_map": testBinding.RadiusVarMap,
			},
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runTestGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func initDesignRepo(t *testing.T) (string, map[string]config.DesignSurfaceConfig, []string) {
	t.Helper()
	root := t.TempDir()
	runTestGit(t, root, "init", "-q")
	writeFixtureFile(t, root, "docs/.ssot.json", repoSurfacesJSON(t))
	writeFixtureFile(t, root, "web/orders/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/booking/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/orders/src/App.tsx", "export const App = () => null;\n")
	writeFixtureFile(t, root, "web/orders/src/styles/theme.css", testCSS+"\n")
	writeFixtureFile(t, root, "web/booking/src/app.css", ":root { --radius: 0.625rem; }\n")
	writeFixtureFile(t, root, "web/booking/src/lib/styles/tokens.css", testCSS+"\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "base")

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, cfg.DesignSurfaces, cfg.DesignSurfacesOrder
}

func TestRegisteredLocationsAndUnregisteredDetection(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "docs/.ssot.json", repoSurfacesJSON(t))
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := ValidateRepoDesignMDLocations(root, cfg.DesignSurfaces, cfg.DesignSurfacesOrder); len(got) != 2 {
		t.Fatalf("expected 2 missing registered DESIGN.md violations, got %v", got)
	}

	writeFixtureFile(t, root, "web/orders/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/booking/DESIGN.md", buildDesignText(fixtureOpts{}))
	if got := ValidateRepoDesignMDLocations(root, cfg.DesignSurfaces, cfg.DesignSurfacesOrder); len(got) != 0 {
		t.Fatalf("expected clean locations, got %v", got)
	}

	writeFixtureFile(t, root, "services/billing/DESIGN.md", buildDesignText(fixtureOpts{}))
	got := violationMsgs(ValidateRepoDesignMDLocations(root, cfg.DesignSurfaces, cfg.DesignSurfacesOrder))
	want := []string{"services/billing/DESIGN.md: DESIGN.md is not registered in docs/.ssot.json design_surfaces"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFullRepoCheckPassesWhenConfiguredAndAligned(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	got, err := Verify(root, surfaces, order, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected clean, got %v", got)
	}
}

func TestIncrementalScanSkippedWithoutBase(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	writeFixtureFile(t, root, "web/orders/src/App.tsx", "const c = \"#ff0000\";\n")
	if got := scanIncrementalDiff(t, root, "", surfaces, order); len(got) != 0 {
		t.Fatalf("expected skip without base, got %v", got)
	}
}

func TestIncrementalScanRejectsAddedViolations(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	writeFixtureFile(t, root, "web/orders/src/App.tsx",
		"export const App = () => null;\n"+
			"const a = \"#ff0000\";\n"+
			"const b = 'hsl(217 91% 60%)';\n"+
			".x { background: linear-gradient(red, blue); }\n"+
			".y {\n"+
			"  box-shadow:\n"+
			"    0 1px 2px var(--a),\n"+
			"    0 4px 8px var(--b);\n"+
			"}\n"+
			"const c = \"px-[13px]\";\n"+
			".z { padding: 13px; }\n"+
			"const d = \"bg-gradient-to-r\";\n"+
			"const e = \"shadow-[0_1px_2px_black,0_4px_8px_black]\";\n",
	)
	writeFixtureFile(t, root, "web/booking/src/lib/styles/tokens.css",
		testCSS+"\n.leak { background: linear-gradient(red, blue); }\n",
	)

	msgs := violationMsgs(scanIncrementalDiff(t, root, "HEAD", surfaces, order))
	for _, tc := range []struct {
		prefix string
		needle string
	}{
		{"web/orders/src/App.tsx:2:", "color"},
		{"web/orders/src/App.tsx:3:", "color"},
		{"web/orders/src/App.tsx:4:", "gradient"},
		{"web/orders/src/App.tsx:6:", "shadow"},
		{"web/orders/src/App.tsx:10:", "spacing"},
		{"web/orders/src/App.tsx:11:", "spacing"},
		{"web/orders/src/App.tsx:12:", "gradient"},
		{"web/orders/src/App.tsx:13:", "shadow"},
		{"web/booking/src/lib/styles/tokens.css:2:", "gradient"},
	} {
		found := false
		for _, m := range msgs {
			if strings.HasPrefix(m, tc.prefix) && strings.Contains(m, tc.needle) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing violation %s (%s) in %v", tc.prefix, tc.needle, msgs)
		}
	}
}

func TestIncrementalScanAllowsTokensGridAndExemptFiles(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	writeFixtureFile(t, root, "web/orders/src/App.tsx",
		"export const App = () => null;\n"+
			".a { padding: 12px 8px; border: 1px solid var(--border); box-shadow: none; gap: 0px; }\n"+
			"const b = \"px-[12px] p-[1px]\";\n"+
			"// const c = '#ff0000'; /* linear-gradient(red, blue) */\n"+
			".d { box-shadow: 0 1px 2px var(--shadow); background: hsl(var(--primary) / 0.08); color: hsl(var(--foreground)); }\n",
	)
	writeFixtureFile(t, root, "web/orders/src/styles/theme.css",
		testCSS+"\n:root { --a: #ff0000; --s: 0 1px black, 0 2px black; }\n",
	)
	writeFixtureFile(t, root, "web/booking/src/lib/styles/tokens.css",
		testCSS+"\n:root {\n  --b: oklch(0.5 0.1 200);\n  --multi:\n    0 1px rgba(0, 0, 0, 0.1),\n    0 2px rgba(0, 0, 0, 0.2);\n}\n",
	)
	writeFixtureFile(t, root, "web/orders/src/App.test.tsx", "const t = \"#ff0000\";\n")

	if got := scanIncrementalDiff(t, root, "HEAD", surfaces, order); len(got) != 0 {
		t.Fatalf("expected clean, got %v", got)
	}
}

func TestIncrementalScanCoversUntrackedFiles(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	writeFixtureFile(t, root, "web/booking/src/lib/New.svelte",
		"<div class=\"p-[10px]\"></div>\n<style>.a { color: #abc; }</style>\n",
	)
	msgs := violationMsgs(scanIncrementalDiff(t, root, "HEAD", surfaces, order))
	for _, prefix := range []string{
		"web/booking/src/lib/New.svelte:1:",
		"web/booking/src/lib/New.svelte:2:",
	} {
		found := false
		for _, m := range msgs {
			if strings.HasPrefix(m, prefix) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected violation starting with %s, got %v", prefix, msgs)
		}
	}
}

func TestIncrementalScanIgnoresUnchangedLegacyLines(t *testing.T) {
	root := t.TempDir()
	runTestGit(t, root, "init", "-q")
	writeFixtureFile(t, root, "docs/.ssot.json", repoSurfacesJSON(t))
	writeFixtureFile(t, root, "web/orders/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/booking/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/orders/src/Legacy.tsx", "const old = \"#ff0000\";\n")
	writeFixtureFile(t, root, "web/orders/src/styles/theme.css", testCSS+"\n")
	writeFixtureFile(t, root, "web/booking/src/app.css", ":root { --radius: 0.625rem; }\n")
	writeFixtureFile(t, root, "web/booking/src/lib/styles/tokens.css", testCSS+"\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "base")

	writeFixtureFile(t, root, "web/orders/src/Legacy.tsx", "const old = \"#ff0000\";\nconst fine = 1;\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := scanIncrementalDiff(t, root, "HEAD", cfg.DesignSurfaces, cfg.DesignSurfacesOrder); len(got) != 0 {
		t.Fatalf("expected legacy unchanged lines ignored, got %v", got)
	}
}

func TestIncrementalScanUsesMergeBaseOnDivergedBranch(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	baseBranch := strings.TrimSpace(runTestGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))

	runTestGit(t, root, "checkout", "-q", "-b", "feat/ui")
	writeFixtureFile(t, root, "web/orders/src/App.tsx", "export const App = () => \"#ff0000\";\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "feat change")

	runTestGit(t, root, "checkout", "-q", baseBranch)
	writeFixtureFile(t, root, "web/orders/src/BaseOnly.tsx", "export const BaseOnly = () => \"#00ff00\";\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "base advance")

	runTestGit(t, root, "checkout", "-q", "feat/ui")
	msgs := violationMsgs(scanIncrementalDiff(t, root, baseBranch, surfaces, order))
	if len(msgs) != 1 || !strings.HasPrefix(msgs[0], "web/orders/src/App.tsx:1:") {
		t.Fatalf("expected only branch-added App.tsx violation via merge-base, got %v", msgs)
	}
}

func TestIncrementalScanMergeBaseIgnoresViolationFixedOnlyOnBaseTip(t *testing.T) {
	root := t.TempDir()
	runTestGit(t, root, "init", "-q")
	writeFixtureFile(t, root, "docs/.ssot.json", repoSurfacesJSON(t))
	writeFixtureFile(t, root, "web/orders/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/booking/DESIGN.md", buildDesignText(fixtureOpts{}))
	writeFixtureFile(t, root, "web/orders/src/Legacy.tsx", "export const Legacy = () => \"#ff0000\";\n")
	writeFixtureFile(t, root, "web/orders/src/styles/theme.css", testCSS+"\n")
	writeFixtureFile(t, root, "web/booking/src/app.css", ":root { --radius: 0.625rem; }\n")
	writeFixtureFile(t, root, "web/booking/src/lib/styles/tokens.css", testCSS+"\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "common ancestor with legacy violation")
	baseBranch := strings.TrimSpace(runTestGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))

	runTestGit(t, root, "checkout", "-q", "-b", "feat/untouched-legacy")
	writeFixtureFile(t, root, "web/orders/src/Clean.tsx", "export const Clean = () => \"var(--primary)\";\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "feat clean addition")

	runTestGit(t, root, "checkout", "-q", baseBranch)
	writeFixtureFile(t, root, "web/orders/src/Legacy.tsx", "export const Legacy = () => \"var(--primary)\";\n")
	runTestGit(t, root, "add", "-A")
	runTestGit(t, root, "commit", "-q", "-m", "fix legacy violation only on base")

	runTestGit(t, root, "checkout", "-q", "feat/untouched-legacy")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := scanIncrementalDiff(t, root, baseBranch, cfg.DesignSurfaces, cfg.DesignSurfacesOrder); len(got) != 0 {
		t.Fatalf("expected legacy violation fixed only on base tip to be ignored via merge-base, got %v", got)
	}
}

func TestColorChannelParsingMatchesPythonFloat(t *testing.T) {
	for _, bad := range []string{
		"rgb(0x1p0 0 0)",
		"rgb(0x1_0p0 0 0)",
		"rgb(1__0 0 0)",
		"rgb(1_ 0 0)",
		"rgb(_1 0 0)",
		"hsl(inf 50% 50%)",
		"hsl(nan 50% 50%)",
		"oklch(0 0 inf)",
		"oklch(0 0 nan)",
	} {
		if rgba, ok := ParseColor(bad); ok {
			t.Fatalf("ParseColor(%q) = %+v, want rejected", bad, rgba)
		}
	}

	rgba, ok := ParseColor("rgb(２５５ 0 0)")
	if !ok || rgba.R != 255 || rgba.G != 0 || rgba.B != 0 || rgba.A != 1 {
		t.Fatalf("ParseColor full-width rgb = (%+v, %v), want (255,0,0,1)", rgba, ok)
	}
	rgba, ok = ParseColor("hsl(２２１.２ ８３.２% ５３.３%)")
	if !ok || math.Abs(rgba.R-37) > 2 || math.Abs(rgba.G-99) > 2 || math.Abs(rgba.B-235) > 2 {
		t.Fatalf("ParseColor full-width hsl = (%+v, %v)", rgba, ok)
	}
	rgba, ok = ParseColor("２２１.２ ８３.２% ５３.３%")
	if !ok || math.Abs(rgba.R-37) > 2 || math.Abs(rgba.G-99) > 2 || math.Abs(rgba.B-235) > 2 {
		t.Fatalf("ParseColor full-width bare hsl = (%+v, %v)", rgba, ok)
	}
	if v, ok := pyFloat(" \u00a0２５５.５\u2028 "); !ok || v != 255.5 {
		t.Fatalf("pyFloat whitespace+fullwidth = (%v, %v), want (255.5, true)", v, ok)
	}
	if v, ok := pyFloat("+nan"); !ok || !math.IsNaN(v) {
		t.Fatalf("pyFloat(+nan) = (%v, %v), want (NaN, true)", v, ok)
	}
	if px, ok := ParseLength("１６px"); !ok || px != 16 {
		t.Fatalf("ParseLength full-width = (%v, %v), want (16, true)", px, ok)
	}
	if !isOffGrid("１３") {
		t.Fatalf("expected full-width 13px to be off-grid")
	}
}

func TestSplitLinesMatchesPythonBoundariesWithU2028(t *testing.T) {
	md := strings.Replace(buildDesignText(fixtureOpts{}), "name: \"Test\"\n", "name: \"Test\"\u2028", 1)
	contract, errs := ParseDesignMD(testRel, md)
	if contract == nil || len(errs) != 0 {
		t.Fatalf("expected U+2028 frontmatter separator to parse cleanly, got contract=%v errs=%v", contract, errs)
	}
	if contract.Name != "Test" || contract.Description != "Test surface" {
		t.Fatalf("unexpected parsed fields: name=%q desc=%q", contract.Name, contract.Description)
	}

	badFront := "---\u2028name: \"Test\"\u2028\tbad: \"x\"\u2028---\n"
	_, errs = ParseDesignMD(testRel, badFront)
	if len(errs) == 0 || !strings.HasPrefix(errs[0].Msg, testRel+":3: tab characters") {
		t.Fatalf("expected line 3 tab error across U+2028, got %v", errs)
	}

	root, surfaces, order := initDesignRepo(t)
	writeFixtureFile(t, root, "web/booking/src/lib/LineSep.svelte",
		"const ok = 1;\u2028const bad = \"#ff0000\";\n",
	)
	msgs := violationMsgs(scanIncrementalDiff(t, root, "HEAD", surfaces, order))
	if len(msgs) != 1 || !strings.HasPrefix(msgs[0], "web/booking/src/lib/LineSep.svelte:2:") {
		t.Fatalf("expected untracked U+2028 violation on line 2, got %v", msgs)
	}

	diff := "diff --git a/web/orders/src/App.tsx b/web/orders/src/App.tsx\n" +
		"--- a/web/orders/src/App.tsx\n" +
		"+++ b/web/orders/src/App.tsx\n" +
		"@@ -1,0 +1,1 @@\n" +
		"+const ok = 1;\u2028const afterBreak = \"#ff0000\";\n"
	added := addedDiffLines(diff)
	if len(added) != 1 || added[0].Text != "const ok = 1;" {
		t.Fatalf("expected addedDiffLines to split on U+2028 like Python splitlines, got %+v", added)
	}

	for _, sep := range []string{"\n", "\r", "\r\n", "\v", "\f", "\x1c", "\x1d", "\x1e", "\u0085", "\u2028", "\u2029"} {
		got := splitLines("a" + sep + "b")
		if !slices.Equal(got, []string{"a", "b"}) {
			t.Fatalf("splitLines(%q) = %v, want [a b]", sep, got)
		}
	}
}

func TestH2ClosingHashesAndLeadingSpaceRecognized(t *testing.T) {
	closing := strings.Replace(buildDesignText(fixtureOpts{}), "## Overview\n", "## Overview ##\n", 1)
	if got := allViolations(closing, testCSS); len(got) != 0 {
		t.Fatalf("expected closing ## H2 to be recognized via GFM, got %v", got)
	}
	leading := strings.Replace(buildDesignText(fixtureOpts{}), "## Overview\n", " ## Overview\n", 1)
	if got := allViolations(leading, testCSS); len(got) != 0 {
		t.Fatalf("expected leading-space H2 to be recognized via GFM, got %v", got)
	}
}

func TestRound6AndSignificantDigitFormattingMatchPython(t *testing.T) {
	if got := round6(3.9999995); got != 3.999999 {
		t.Fatalf("round6(3.9999995) = %.17g, want 3.999999", got)
	}
	spacing := defaultSpacing()
	spacing["near4"] = "3.9999995px"
	if got := allViolations(buildDesignText(fixtureOpts{spacing: spacing}), testCSS); !hasContaining(got, "spacing.near4") {
		t.Fatalf("expected 3.9999995px to fail 4px grid via Python round6, got %v", got)
	}
	if !isOffGrid("3.9999995") {
		t.Fatalf("expected isOffGrid(3.9999995) == true")
	}

	css := strings.Replace(testCSS, "--radius: 0.625rem;", "--radius: 12.1234567px;", 1)
	got := allViolations(buildDesignText(fixtureOpts{}), css)
	if !hasContaining(got, "rounded.lg drifts from var(--radius): DESIGN.md 10px vs CSS 12.1235px") {
		t.Fatalf("expected 6-significant-digit :g formatting (12.1235px), got %v", got)
	}
}

func TestIncrementalScanRejectsNonAncestorBase(t *testing.T) {
	root, surfaces, order := initDesignRepo(t)
	baseBranch := strings.TrimSpace(runTestGit(t, root, "rev-parse", "--abbrev-ref", "HEAD"))
	runTestGit(t, root, "checkout", "-q", "--orphan", "unrelated")
	runTestGit(t, root, "commit", "-q", "--allow-empty", "-m", "unrelated root")
	runTestGit(t, root, "checkout", "-q", baseBranch)
	if _, err := ScanIncrementalDiff(root, "unrelated", surfaces, order); err == nil {
		t.Fatal("expected unresolved merge-base error")
	}
}
