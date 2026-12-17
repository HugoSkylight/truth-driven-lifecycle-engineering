package covers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeFixtureFile(t *testing.T, root, rel, content string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
	return full
}

func TestParseCoversLineAcceptsValidTokensAndRejectsProse(t *testing.T) {
	got := ParseCoversLine("// @covers(checkout-http-boundary/FT-01, checkout-http-boundary/PBT-02)", ".go")
	want := []string{"checkout-http-boundary/FT-01", "checkout-http-boundary/PBT-02"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("go covers line = %v, want %v", got, want)
	}

	gotPy := ParseCoversLine("    # @covers(inventory-supplier-adapter/FT-01, US-0101/AC-02, E2E-03, order-totals/INV-01)", ".py")
	wantPy := []string{"inventory-supplier-adapter/FT-01", "US-0101/AC-02", "E2E-03", "order-totals/INV-01"}
	if !reflect.DeepEqual(gotPy, wantPy) {
		t.Fatalf("py covers line = %v, want %v", gotPy, wantPy)
	}

	badCases := []struct {
		line   string
		suffix string
	}{
		{"// @covers()", ".go"},
		{"// @covers(checkout-http-boundary/FT-01) trailing prose", ".go"},
		{"// @covers(checkout-http-boundary/C-01)", ".go"},
		{"// @covers(hello world)", ".go"},
		{"# @covers(checkout-http-boundary/FT-01)", ".go"},
		{"// @covers(checkout-http-boundary/FT-01)", ".py"},
	}
	for _, tc := range badCases {
		if res := ParseCoversLine(tc.line, tc.suffix); len(res) != 0 {
			t.Errorf("ParseCoversLine(%q, %q) = %v, want empty", tc.line, tc.suffix, res)
		}
	}
}

func TestScanTextAttachesSymbolsAcrossLanguages(t *testing.T) {
	goSrc := "package server\n\n" +
		"// @covers(checkout-http-boundary/FT-01, checkout-http-boundary/FT-02)\n" +
		"//nolint:tparallel\n" +
		"func TestCheckoutBoundary(t *testing.T) {}\n"
	wantGo := []CoverClaim{
		{"checkout-http-boundary/FT-01", "services/checkout/internal/server/boundary_test.go", "TestCheckoutBoundary", 3},
		{"checkout-http-boundary/FT-02", "services/checkout/internal/server/boundary_test.go", "TestCheckoutBoundary", 3},
	}
	if got, _ := ScanTextWithDiagnostics("services/checkout/internal/server/boundary_test.go", goSrc); !reflect.DeepEqual(got, wantGo) {
		t.Fatalf("go claims = %+v, want %+v", got, wantGo)
	}

	rsSrc := "// @covers(stock-snapshot/FT-03)\n" +
		"#[tokio::test]\n" +
		"async fn verifies_stock_snapshot() {}\n"
	wantRs := []CoverClaim{
		{"stock-snapshot/FT-03", "crates/stock-snapshot/src/lib.rs", "verifies_stock_snapshot", 1},
	}
	if got, _ := ScanTextWithDiagnostics("crates/stock-snapshot/src/lib.rs", rsSrc); !reflect.DeepEqual(got, wantRs) {
		t.Fatalf("rs claims = %+v, want %+v", got, wantRs)
	}

	tsSrc := "// @covers(checkout-view/FT-04)\n" +
		"it('renders out-of-stock banner', () => {});\n"
	wantTs := []CoverClaim{
		{"checkout-view/FT-04", "apps/storefront/src/lib/stock-banner.test.ts", "renders out-of-stock banner", 1},
	}
	if got, _ := ScanTextWithDiagnostics("apps/storefront/src/lib/stock-banner.test.ts", tsSrc); !reflect.DeepEqual(got, wantTs) {
		t.Fatalf("ts claims = %+v, want %+v", got, wantTs)
	}

	pySrc := "# @covers(inventory-supplier-adapter/FT-05)\n" +
		"@pytest.mark.asyncio\n" +
		"async def test_rejects_expired_hold():\n" +
		"    pass\n"
	wantPy := []CoverClaim{
		{"inventory-supplier-adapter/FT-05", "services/inventory/tests/test_reservation.py", "test_rejects_expired_hold", 1},
	}
	if got, _ := ScanTextWithDiagnostics("services/inventory/tests/test_reservation.py", pySrc); !reflect.DeepEqual(got, wantPy) {
		t.Fatalf("py claims = %+v, want %+v", got, wantPy)
	}

	ps1Src := "# @covers(inventory-report/FT-01)\n" +
		"It 'exports inventory report' {\n}\n"
	wantPs1 := []CoverClaim{
		{"inventory-report/FT-01", "tools/inventory/tests/report.tests.ps1", "exports inventory report", 1},
	}
	if got, _ := ScanTextWithDiagnostics("tools/inventory/tests/report.tests.ps1", ps1Src); !reflect.DeepEqual(got, wantPs1) {
		t.Fatalf("ps1 claims = %+v, want %+v", got, wantPs1)
	}
}

func TestScanRepoSkipsVendor(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "pkg/pricing/pricing_test.go", "package pricing\n// @covers(pricing-rules/FT-01)\nfunc TestPrice(t *testing.T) {}\n")
	writeFixtureFile(t, root, "pkg/vendor/ignore_test.go", "package vendor\n// @covers(pricing-rules/FT-99)\nfunc TestSkip(t *testing.T) {}\n")

	attachments, _, _, err := ScanRepoAttachmentsWithTexts(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || attachments[0].Claim.CheckID != "pricing-rules/FT-01" {
		t.Fatalf("attachments = %+v, want pricing-rules/FT-01 only", attachments)
	}
}

func TestScanRepoRespectsProjectConfigScanRootsOverride(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "custom_suite/pricing_test.go", "package custom\n// @covers(pricing-rules/FT-01)\nfunc TestCustomRoot(t *testing.T) {}\n")
	writeFixtureFile(t, root, "pkg/pricing/pricing_test.go", "package pricing\n// @covers(pricing-rules/FT-02)\nfunc TestDefaultRoot(t *testing.T) {}\n")

	attachments, _, _, err := ScanRepoAttachmentsWithTexts(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || attachments[0].Claim.CheckID != "pricing-rules/FT-02" {
		t.Fatalf("default attachments = %+v, want [pricing-rules/FT-02]", attachments)
	}

	cfgBytes, _ := json.Marshal(map[string][]string{"scan_roots": {"custom_suite"}})
	writeFixtureFile(t, root, "docs/.ssot.json", string(cfgBytes))

	attachments, _, _, err = ScanRepoAttachmentsWithTexts(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || attachments[0].Claim.CheckID != "pricing-rules/FT-01" {
		t.Fatalf("custom config attachments = %+v, want [pricing-rules/FT-01]", attachments)
	}

	attachments, _, _, err = ScanRepoAttachmentsWithTexts(root, []string{"pkg"})
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || attachments[0].Claim.CheckID != "pricing-rules/FT-02" {
		t.Fatalf("override attachments = %+v, want [pricing-rules/FT-02]", attachments)
	}
}

func TestMalformedAndUnattachedDirectivesEmitExplicitDiagnostics(t *testing.T) {
	goSrc := "package sample\n" +
		"// @covers( a/FT-01 )\n" +
		"// @covers(a/FT-01,)\n" +
		"// @covers()\n" +
		"// @covers(a/FT-01) trailing prose\n" +
		"// @covers(order-history-view/FT-100)\n" +
		"/* @covers(a/FT-02) */\n" +
		"func TestInline() {} // @covers(a/FT-03)\n" +
		"# @covers(a/FT-04)\n" +
		"// @covers(a/FT-05)\n\n" +
		"func TestDetached() {}\n"
	claims, diags := ScanTextWithDiagnostics("pkg/sample/bad_test.go", goSrc)
	wantClaims := []CoverClaim{{"a/FT-05", "pkg/sample/bad_test.go", "", 10}}
	if !reflect.DeepEqual(claims, wantClaims) {
		t.Fatalf("claims = %+v, want %+v", claims, wantClaims)
	}
	type pair struct {
		line int
		kind string
	}
	gotPairs := make([]pair, len(diags))
	for i, d := range diags {
		gotPairs[i] = pair{d.Line, d.Kind}
	}
	wantPairs := []pair{
		{2, "malformed_directive"},
		{3, "malformed_directive"},
		{4, "malformed_directive"},
		{5, "malformed_directive"},
		{6, "malformed_directive"},
		{7, "malformed_directive"},
		{8, "malformed_directive"},
		{10, "unattached_directive"},
		{9, "malformed_directive"},
	}
	if !reflect.DeepEqual(gotPairs, wantPairs) {
		t.Fatalf("diag pairs = %+v, want %+v", gotPairs, wantPairs)
	}

	pyWrongPrefix := "// @covers(a/FT-01)\ndef test_wrong():\n    pass\n"
	pyClaims, pyDiags := ScanTextWithDiagnostics("services/inventory/tests/test_bad.py", pyWrongPrefix)
	if len(pyClaims) != 0 {
		t.Fatalf("pyClaims = %+v, want empty", pyClaims)
	}
	wantPyDiags := []CoverDiagnostic{{"services/inventory/tests/test_bad.py", 1, "malformed_directive", "// @covers(a/FT-01)"}}
	if !reflect.DeepEqual(pyDiags, wantPyDiags) {
		t.Fatalf("pyDiags = %+v, want %+v", pyDiags, wantPyDiags)
	}
}

func TestIgnoresMultilineStringsAndTestdataFixtures(t *testing.T) {
	cases := []struct {
		rel string
		src string
	}{
		{"services/inventory/tests/test_str.py", "DOC = \"\"\"\n# @covers(a/FT-01)\n# @covers(bad)\n\\\"\\\"\\\" # @covers(a/FT-02)\n\"\"\"\n"},
		{"pkg/sample/str_test.go", "package sample\nconst s = `\n// @covers(a/FT-01)\n// @covers(bad)\n`\n"},
		{"apps/storefront/src/str.test.ts", "const s = `\n// @covers(a/FT-01)\n// @covers(bad)\n`;\n"},
		{"crates/stock-snapshot/src/str.rs", "const S: &str = r#\"\n// @covers(a/FT-01)\n\"#;\n"},
		{"tools/inventory/tests/str.tests.ps1", "$a = @'\n# @covers(a/FT-01)\n'@\n$b = \"x `\"# @covers(a/FT-02)`\"\"\n"},
	}
	for _, tc := range cases {
		claims, diags := ScanTextWithDiagnostics(tc.rel, tc.src)
		if len(claims) != 0 || len(diags) != 0 {
			t.Errorf("%s: got claims=%+v diags=%+v, want empty", tc.rel, claims, diags)
		}
	}

	root := t.TempDir()
	writeFixtureFile(t, root, "pkg/sample/testdata/fake_test.go", "package fixture\n// @covers(pricing-rules/FT-01)\nfunc TestFake() {}\n")
	attachments, diags, _, err := ScanRepoAttachmentsWithTexts(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 0 || len(diags) != 0 {
		t.Fatalf("testdata fixture produced attachments=%+v diags=%+v", attachments, diags)
	}
}

func TestPairedQuotesCommentsMultilineDecoratorsAndDeclarations(t *testing.T) {
	type idSym struct {
		id  string
		sym string
	}
	toPairs := func(claims []CoverClaim) []idSym {
		out := make([]idSym, len(claims))
		for i, c := range claims {
			out[i] = idSym{c.CheckID, c.Symbol}
		}
		return out
	}

	tsSrc := "// @covers(checkout-view/FT-01)\n" +
		"/**\n * block note\n\n * second para\n */\n" +
		"it.concurrent.skip(\n" +
		"  \"doesn't accept an expired hold\",\n" +
		"  () => {},\n" +
		");\n" +
		"// @covers(checkout-view/FT-02)\n" +
		"test.each([[1, '(']])('says \"ok\"', () => {});\n" +
		"// @covers(checkout-view/FT-03)\n" +
		"export async function compute<T>(x: T) {}\n"
	tsClaims, tsDiags := ScanTextWithDiagnostics("apps/storefront/src/a.test.ts", tsSrc)
	if len(tsDiags) != 0 {
		t.Fatalf("tsDiags = %+v", tsDiags)
	}
	wantTs := []idSym{
		{"checkout-view/FT-01", "doesn't accept an expired hold"},
		{"checkout-view/FT-02", `says "ok"`},
		{"checkout-view/FT-03", "compute"},
	}
	if !reflect.DeepEqual(toPairs(tsClaims), wantTs) {
		t.Fatalf("tsClaims = %+v, want %+v", toPairs(tsClaims), wantTs)
	}

	pySrc := "# @covers(inventory-supplier-adapter/FT-01)\n" +
		"# ordinary comment\n" +
		"@pytest.mark.parametrize(\n" +
		"    \"x\",\n\n" +
		"    [\"(\", \")]\"],\n" +
		")\n" +
		"def test_param(x):\n" +
		"    pass\n" +
		"# @covers(reservation-expiry/FT-10)\n" +
		"class ReservationExpiryTests:\n" +
		"    pass\n"
	pyClaims, pyDiags := ScanTextWithDiagnostics("services/inventory/tests/test_adv.py", pySrc)
	if len(pyDiags) != 0 {
		t.Fatalf("pyDiags = %+v", pyDiags)
	}
	wantPy := []idSym{
		{"inventory-supplier-adapter/FT-01", "test_param"},
		{"reservation-expiry/FT-10", "ReservationExpiryTests"},
	}
	if !reflect.DeepEqual(toPairs(pyClaims), wantPy) {
		t.Fatalf("pyClaims = %+v, want %+v", toPairs(pyClaims), wantPy)
	}

	rsSrc := "// @covers(stock-snapshot/FT-01)\n" +
		"/* outer /* nested */ comment */\n" +
		"#[cfg_attr(\n" +
		"    target_os = \"windows\",\n" +
		"    ignore = \"reason ]\"\n" +
		")]\n" +
		"pub(crate) unsafe fn unsafe_check<T>() {}\n" +
		"// @covers(stock-snapshot/FT-02)\n" +
		"pub const fn const_check() {}\n" +
		"// @covers(stock-snapshot/FT-03)\n" +
		"pub(crate) mod inner_suite {}\n" +
		"// @covers(stock-snapshot/FT-04)\n" +
		"pub struct FixtureRow {}\n"
	rsClaims, rsDiags := ScanTextWithDiagnostics("crates/stock-snapshot/src/a.rs", rsSrc)
	if len(rsDiags) != 0 {
		t.Fatalf("rsDiags = %+v", rsDiags)
	}
	wantRs := []idSym{
		{"stock-snapshot/FT-01", "unsafe_check"},
		{"stock-snapshot/FT-02", "const_check"},
		{"stock-snapshot/FT-03", "inner_suite"},
		{"stock-snapshot/FT-04", "FixtureRow"},
	}
	if !reflect.DeepEqual(toPairs(rsClaims), wantRs) {
		t.Fatalf("rsClaims = %+v, want %+v", toPairs(rsClaims), wantRs)
	}

	ps1Src := "\ufeff# @covers(inventory-report/FT-01)\n" +
		"<# block\n\n comment #>\n" +
		"It \"doesn't fail\" {\n}\n" +
		"# @covers(inventory-report/FT-02)\n" +
		"[CmdletBinding(\n" +
		"    SupportsShouldProcess = $true\n" +
		")]\n" +
		"function Invoke-SafeCheck {\n}\n" +
		"# @covers(inventory-report/FT-03)\n" +
		"It 'doesn''t regress' {\n}\n" +
		"# @covers(inventory-report/FT-04)\n" +
		"[int]$x = 1\n" +
		"function Test-NotAttached {\n}\n"
	ps1Claims, ps1Diags := ScanTextWithDiagnostics("tools/inventory/tests/bom.tests.ps1", ps1Src)
	wantPs1 := []idSym{
		{"inventory-report/FT-01", "doesn't fail"},
		{"inventory-report/FT-02", "Invoke-SafeCheck"},
		{"inventory-report/FT-03", "doesn't regress"},
		{"inventory-report/FT-04", ""},
	}
	if !reflect.DeepEqual(toPairs(ps1Claims), wantPs1) {
		t.Fatalf("ps1Claims = %+v, want %+v", toPairs(ps1Claims), wantPs1)
	}
	if len(ps1Diags) != 1 || ps1Diags[0].Line != 16 || ps1Diags[0].Kind != "unattached_directive" {
		t.Fatalf("ps1Diags = %+v, want [{Line:16 Kind:unattached_directive}]", ps1Diags)
	}

	shSrc := "# @covers(inventory-import/FT-21)\n" +
		"# normal shell note\n" +
		"function check-import {\n" +
		"  true\n" +
		"}\n" +
		"# @covers(inventory-import/FT-22)\n" +
		"check-other() {\n" +
		"  true\n" +
		"}\n"
	shClaims, shDiags := ScanTextWithDiagnostics("tools/inventory/scripts/test.sh", shSrc)
	if len(shDiags) != 0 {
		t.Fatalf("shDiags = %+v", shDiags)
	}
	wantSh := []idSym{
		{"inventory-import/FT-21", "check-import"},
		{"inventory-import/FT-22", "check-other"},
	}
	if !reflect.DeepEqual(toPairs(shClaims), wantSh) {
		t.Fatalf("shClaims = %+v, want %+v", toPairs(shClaims), wantSh)
	}

	goSrc := "package sample\n" +
		"// @covers(pricing-rules/FT-01)\n" +
		"/* block\n\n comment */\n" +
		"func TestGeneric[T any](t *testing.T) {}\n" +
		"// @covers(pricing-rules/FT-02)\n" +
		"func (s *Suite) TestMethod(t *testing.T) {}\n"
	goClaims, goDiags := ScanTextWithDiagnostics("pkg/pricing/gen_test.go", goSrc)
	if len(goDiags) != 0 {
		t.Fatalf("goDiags = %+v", goDiags)
	}
	wantGo := []idSym{
		{"pricing-rules/FT-01", "TestGeneric"},
		{"pricing-rules/FT-02", "Suite.TestMethod"},
	}
	if !reflect.DeepEqual(toPairs(goClaims), wantGo) {
		t.Fatalf("goClaims = %+v, want %+v", toPairs(goClaims), wantGo)
	}
}

func TestTaggedTemplateAndShellConcatenatedQuotesPreserveLexing(t *testing.T) {
	tsSrc := "const raw = String.raw`\n// @covers(fake-contract/FT-01)\n`;\n" +
		"// @covers(order-history-view/FT-01)\n" +
		"it.each`\n  a | b\n  ${1} | ${2}\n`('table case', () => {});\n" +
		"const next = `plain template`;\n" +
		"// @covers(order-history-view/FT-02)\n" +
		"it('after tagged template', () => {});\n"
	tsClaims, tsDiags := ScanTextWithDiagnostics("apps/storefront/src/tagged.test.ts", tsSrc)
	if len(tsDiags) != 0 {
		t.Fatalf("tsDiags = %+v", tsDiags)
	}
	if len(tsClaims) != 2 ||
		tsClaims[0].CheckID != "order-history-view/FT-01" || tsClaims[0].Symbol != "table case" ||
		tsClaims[1].CheckID != "order-history-view/FT-02" || tsClaims[1].Symbol != "after tagged template" {
		t.Fatalf("tsClaims = %+v", tsClaims)
	}

	shSrc := "x=foo'bar # @covers(fake-contract/FT-01)'\n" +
		"# @covers(inventory-import/FT-23)\n" +
		"check_after_concat() {\n  true\n}\n"
	shClaims, shDiags := ScanTextWithDiagnostics("tools/inventory/scripts/concat.sh", shSrc)
	if len(shDiags) != 0 {
		t.Fatalf("shDiags = %+v", shDiags)
	}
	if len(shClaims) != 1 || shClaims[0].CheckID != "inventory-import/FT-23" || shClaims[0].Symbol != "check_after_concat" {
		t.Fatalf("shClaims = %+v", shClaims)
	}
}

func TestCRLFAndFastPathEdgeCasesMatchFullLexer(t *testing.T) {
	crlfGo := "package sample\r\n/* block */\r\n// @covers(pricing-rules/FT-01)\r\nfunc TestCRLF(t *testing.T) {}\r\n"
	claims, diags := ScanTextWithDiagnostics("pkg/pricing/crlf_test.go", crlfGo)
	if len(diags) != 0 || len(claims) != 1 || claims[0].CheckID != "pricing-rules/FT-01" || claims[0].Symbol != "TestCRLF" {
		t.Fatalf("crlfGo claims=%+v diags=%+v", claims, diags)
	}

	ignoredCases := []struct {
		rel string
		src string
	}{
		{"crates/stock-snapshot/src/raw.rs", "const S: &str = r##\"\n// @covers(a/FT-01)\n\"##;\nconst M: &str = \"\n// @covers(a/FT-02)\n\";\n"},
		{"tools/inventory/tests/multi.tests.ps1", "$s = '\n# @covers(a/FT-01)\n'\n"},
		{"tools/inventory/scripts/multi.sh", "s='\n# @covers(a/FT-01)\n'\n"},
		{"pkg/pricing/quote_tick_test.go", "package pricing\nconst x = \"a`b\" + `\n// @covers(a/FT-01)\n` + \"c`d\"\n"},
	}
	for _, tc := range ignoredCases {
		c, d := ScanTextWithDiagnostics(tc.rel, tc.src)
		if len(c) != 0 || len(d) != 0 {
			t.Errorf("%s: got claims=%+v diags=%+v, want empty", tc.rel, c, d)
		}
	}

	jsDiv := "const x = a\n  / b // @covers(checkout-view/FT-01)\n"
	_, jsDiags := ScanTextWithDiagnostics("apps/storefront/src/div.test.ts", jsDiv)
	hasMalformed := false
	for _, d := range jsDiags {
		if d.Kind == "malformed_directive" {
			hasMalformed = true
		}
	}
	if !hasMalformed {
		t.Fatalf("jsDiv diags = %+v, want malformed_directive", jsDiags)
	}

	var longPy string
	longPy = "# @covers(inventory-supplier-adapter/FT-01)\n"
	for range 35 {
		longPy += "@deco\n"
	}
	longPy += "def test_far_away():\n    assert True\n"
	pyClaims, pyDiags := ScanTextWithDiagnostics("services/inventory/tests/test_far.py", longPy)
	if len(pyDiags) != 0 || len(pyClaims) != 1 || pyClaims[0].CheckID != "inventory-supplier-adapter/FT-01" || pyClaims[0].Symbol != "test_far_away" {
		t.Fatalf("longPy claims=%+v diags=%+v", pyClaims, pyDiags)
	}

	xitClaims, xitDiags := ScanTextWithDiagnostics(
		"apps/storefront/src/skip.test.mjs",
		"// @covers(checkout-view/FT-01)\nxit('skipped case', () => { expect(actual).toBe(1); });\n",
	)
	if len(xitDiags) != 0 || len(xitClaims) != 1 || xitClaims[0].CheckID != "checkout-view/FT-01" || xitClaims[0].Symbol != "skipped case" {
		t.Fatalf("xitClaims=%+v xitDiags=%+v", xitClaims, xitDiags)
	}
}

func TestIsCandidatePath(t *testing.T) {
	if !IsCandidatePath("pkg/a/foo_test.go") {
		t.Error("expected _test.go to be candidate")
	}
	if IsCandidatePath("pkg/a/foo.go") {
		t.Error("expected non-test .go not to be candidate")
	}
	if IsCandidatePath(".go") {
		t.Error("expected hidden .go not to be candidate")
	}
	if !IsCandidatePath("ui/a.test.ts") || !IsCandidatePath("src/lib.rs") || !IsCandidatePath("tests/t.py") {
		t.Error("expected ts/rs/py to be candidates")
	}

}
