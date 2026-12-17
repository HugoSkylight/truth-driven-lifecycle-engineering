package landing

import (
	"slices"
	"testing"
)

func TestReviewLandingParity(t *testing.T) {
	cases := []struct {
		id          string
		path        string
		source      string
		symbol      string
		wantState   string
		wantSymbols []string
	}{
		{"L-01", "x.rs", "#[test]\n#[ignore]\nfn test_é() { assert!(false); }", "test_é", "skipped", []string{"test_é"}},
		{"L-01b", "x.rs", "#[test]\n#[ignore]\nfn test_ascii() { assert!(false); }", "test_ascii", "skipped", []string{"test_ascii"}},
		{"L-02", "x.test.js", "function checké() { return 1; }\nit(\"case\", checké);", "case", "hollow", []string{"case"}},
		{"L-02b", "x.test.js", "function check() { return 1; }\nit(\"case\", check);", "case", "hollow", []string{"case"}},
		{"L-03", "x_test.go", "package x\nimport \"testing\"\nfunc TestA(t *testing.T) {\nt.Fatal(\"x\")\n", "TestA", "missing", nil},
		{"L-04", "test_x.py", "def test_a(x=1, y): assert False", "test_a", "missing", nil},
		{"L-05", "test_x.py", "café = 1\ndef test_a(): pass", "test_a", "stub", []string{"test_a"}},
		{"L-05b", "test_x.py", "cafe\u0301 = 1\ndef test_a(): pass", "test_a", "stub", []string{"test_a"}},
		{"L-06", "test_x.py", "def test_a(): assert 65 in b\"A\"", "test_a", "hollow", []string{"test_a"}},
		{"L-07", "test_x.py", "def test_a(): assert 9223372036854775807 + 1 > 0", "test_a", "hollow", []string{"test_a"}},
		{"L-07b", "test_x.py", "def test_a(): assert 9223372036854775806 + 1 > 0", "test_a", "hollow", []string{"test_a"}},
		{"L-08", "x.test.js", "// note\r// @covers(sample/FT-01)\rit(\"case\", () => { const x = 1; })\r", "case", "hollow", []string{"case"}},
		{"L-08b", "x.test.js", "// note\n// @covers(sample/FT-01)\nit(\"case\", () => { const x = 1; })\n", "case", "hollow", []string{"case"}},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			if got := TextState(tc.path, tc.source, tc.symbol, false); got != tc.wantState {
				t.Errorf("TextState = %q, want %q", got, tc.wantState)
			}
			if got := ExtractTestSymbols(tc.path, tc.source); !slices.Equal(got, tc.wantSymbols) {
				t.Errorf("ExtractTestSymbols = %q, want %q", got, tc.wantSymbols)
			}
		})
	}
}

func TestLandingUniversalNewlinesAtEveryEntryPoint(t *testing.T) {
	source := "// note\r\n// @covers(sample/FT-01)\rit(\"case\", () => { const x = 1; })\r"
	lookupSawNormalized := false
	state, err := TextStateWithLookup("x.test.js", source, "case", false, func(_, text, _ string) (bool, error) {
		lookupSawNormalized = true
		for i := range len(text) {
			if text[i] == '\r' {
				t.Fatal("lookup received a CR")
			}
		}
		return true, nil
	})
	if err != nil || state != "hollow" || !lookupSawNormalized {
		t.Fatalf("TextStateWithLookup = (%q, %v), lookup=%v; want hollow, nil, true", state, err, lookupSawNormalized)
	}
}

func TestGoBareSnippetStillParses(t *testing.T) {
	source := "func TestA(t *testing.T) { t.Fatal(\"x\") }\n"
	if got := TextState("x_test.go", source, "TestA", false); got != "ok" {
		t.Fatalf("bare Go snippet = %q, want ok", got)
	}
}
