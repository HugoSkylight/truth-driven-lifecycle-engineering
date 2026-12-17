package landing

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

func TestFormatState(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"ok", "ok"},
		{"missing", "missing"},
		{"stub", "stub"},
		{"not-property", "not-property"},
		{"hollow", "hollow (no assertion can fail)"},
		{"skipped", "skipped (unconditional skip)"},
	}
	for _, tc := range cases {
		if got := FormatState(tc.in); got != tc.want {
			t.Errorf("FormatState(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBalanced(t *testing.T) {
	cases := []struct {
		text  string
		start int
		want  string
	}{
		{"{a{b}c}", 0, "a{b}c"},
		{"{}", 0, ""},
		{"{unclosed", 0, ""},
		{"abc{def}", 3, "def"},
		{"abc", 0, ""},
		{"abc", 99, ""},
		{"abc", -1, ""},
	}
	for _, tc := range cases {
		if got := Balanced(tc.text, tc.start); got != tc.want {
			t.Errorf("Balanced(%q, %d) = %q, want %q", tc.text, tc.start, got, tc.want)
		}
	}
}

func TestDeclSymbols(t *testing.T) {
	src := "function foo() {} const bar = 1; let $baz = 2; class Qux {} fn rust_fn() {} struct S {} function foo() {}"
	got := DeclSymbols(src)
	for _, name := range []string{"foo", "bar", "$baz", "Qux", "rust_fn", "S"} {
		if _, ok := got[name]; !ok {
			t.Errorf("DeclSymbols missing %q in %v", name, got)
		}
	}
	if got["foo"] != len("function foo") {
		t.Errorf("DeclSymbols[foo] = %d, want %d", got["foo"], len("function foo"))
	}
	if _, ok := DeclSymbols("myfunction nope() {}")["nope"]; ok {
		t.Errorf("DeclSymbols falsely matched partial keyword prefix")
	}
}

func TestTextStateGenericFallback(t *testing.T) {
	if got := TextState("demo.c", "struct Foo { int x; };\n", "Foo", false); got != "ok" {
		t.Errorf("generic .c struct = %q, want ok", got)
	}
	if got := TextState("demo.c", "struct Foo { }\n", "Foo", false); got != "stub" {
		t.Errorf("generic empty .c struct = %q, want stub", got)
	}
	if got := TextState("demo.c", "struct Bar { int x; };\n", "Foo", false); got != "missing" {
		t.Errorf("generic absent .c struct = %q, want missing", got)
	}
	if got := TextState("demo.java", "class Demo { void run() {} }\n", "Demo", true); got != "not-property" {
		t.Errorf("generic .java pbt without fc = %q, want not-property", got)
	}
	if got := TextState("demo.java", "class Demo { fc.assert(p); }\n", "Demo", true); got != "ok" {
		t.Errorf("generic .java pbt with fc = %q, want ok", got)
	}
}

func TestTextStateWithLookup(t *testing.T) {
	sentinel := errors.New("ast-grep not available")

	called := false
	st, err := TextStateWithLookup("a.test.ts", `it("c", () => { expect(actual).toBe(1); });`, "c", false, func(filePath, text, symbol string) (bool, error) {
		called = true
		return false, sentinel
	})
	if !called || !errors.Is(err, sentinel) || st != "" {
		t.Fatalf("error propagation failed: called=%v st=%q err=%v", called, st, err)
	}

	st, err = TextStateWithLookup("a.test.ts", `it("c", () => { expect(actual).toBe(1); });`, "c", false, func(filePath, text, symbol string) (bool, error) {
		return false, nil
	})
	if err != nil || st != "missing" {
		t.Fatalf("lookup false should return missing: st=%q err=%v", st, err)
	}

	st, err = TextStateWithLookup("a.test.ts", `it("c", () => { expect(actual).toBe(1); });`, "c", false, func(filePath, text, symbol string) (bool, error) {
		return true, nil
	})
	if err != nil || st != "ok" {
		t.Fatalf("lookup true should fall through to TextState: st=%q err=%v", st, err)
	}

	for _, p := range []string{"a_test.go", "a.tests.ps1", "a.c"} {
		invoked := false
		_, err = TextStateWithLookup(p, "", "Sym", false, func(filePath, text, symbol string) (bool, error) {
			invoked = true
			return false, sentinel
		})
		if invoked || err != nil {
			t.Errorf("lookup should not be invoked for %s: invoked=%v err=%v", p, invoked, err)
		}
	}

	st, err = TextStateWithLookup("a.test.ts", `it("c", () => { expect(actual).toBe(1); });`, "c", false, nil)
	if err != nil || st != "ok" {
		t.Fatalf("nil lookup failed: st=%q err=%v", st, err)
	}
}

func TestExtractTestSymbols(t *testing.T) {
	goSrc := "package x\nfunc TestMain(m *testing.M) {}\nfunc TestAlpha(t *testing.T) {}\nfunc Testbeta(t *testing.T) {}\nfunc FuzzDelta(f *testing.F) {}\nfunc helper() {}\n"
	wantGo := []string{"TestAlpha", "FuzzDelta"}
	if got := ExtractTestSymbols("a_test.go", goSrc); !reflect.DeepEqual(got, wantGo) {
		t.Errorf("ExtractTestSymbols(.go) = %v, want %v", got, wantGo)
	}

	pySrc := "def test_top():\n    assert x\nclass A:\n    def test_dup(self):\n        assert x\nclass B:\n    def test_dup(self):\n        assert x\n    def test_uniq(self):\n        assert x\n"
	wantPy := []string{"test_top", "A.test_dup", "B.test_dup", "test_uniq"}
	if got := ExtractTestSymbols("test_a.py", pySrc); !reflect.DeepEqual(got, wantPy) {
		t.Errorf("ExtractTestSymbols(.py) = %v, want %v", got, wantPy)
	}

	rsSrc := "#[test]\nfn alpha() { assert!(x); }\n#[tokio::test]\nasync fn beta() { assert!(x); }\nfn helper() {}\n"
	wantRs := []string{"alpha", "beta"}
	if got := ExtractTestSymbols("a.rs", rsSrc); !reflect.DeepEqual(got, wantRs) {
		t.Errorf("ExtractTestSymbols(.rs) = %v, want %v", got, wantRs)
	}

	jsSrc := "describe('suite', () => { it('case1', () => { expect(a).toBe(1); }); it('empty', () => {}); });\n"
	wantJS := []string{"suite", "case1"}
	if got := ExtractTestSymbols("a.test.ts", jsSrc); !reflect.DeepEqual(got, wantJS) {
		t.Errorf("ExtractTestSymbols(.ts) = %v, want %v", got, wantJS)
	}

	ps1Src := "Describe 'SuiteA' {\n  It 'Case1' { 1 }\n}\nfunction RunCheck { 1 }\n"
	wantPS1 := []string{"SuiteA", "Case1", "RunCheck"}
	if got := ExtractTestSymbols("a.tests.ps1", ps1Src); !reflect.DeepEqual(got, wantPS1) {
		t.Errorf("ExtractTestSymbols(.ps1) = %v, want %v", got, wantPS1)
	}
}

func TestPreloadFilesAndExtractErrors(t *testing.T) {
	dir := t.TempDir()
	pyFile := filepath.Join(dir, "test_batch.py")
	rsFile := filepath.Join(dir, "batch.rs")
	tsFile := filepath.Join(dir, "batch.test.ts")
	goFile := filepath.Join(dir, "batch_test.go")

	pySrc := "def test_py():\n    assert actual == 1\n"
	rsSrc := "#[test]\nfn test_rs() { assert_eq!(got, 1); }\n"
	tsSrc := "it('ts_case', () => { expect(actual).toBe(1); });\n"
	goSrc := "package x\nimport \"testing\"\nfunc TestGo(t *testing.T) { t.Fatal(\"x\") }\n"
	for p, s := range map[string]string{pyFile: pySrc, rsFile: rsSrc, tsFile: tsSrc, goFile: goSrc} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := PreloadFiles([]string{pyFile, rsFile, tsFile, goFile}); err != nil {
		t.Fatalf("PreloadFiles failed: %v", err)
	}
	if syms, err := ExtractTestSymbolsWithError(pyFile, pySrc); err != nil || !reflect.DeepEqual(syms, []string{"test_py"}) {
		t.Fatalf("ExtractTestSymbolsWithError(.py) = (%v, %v)", syms, err)
	}
	if st := TextState(rsFile, rsSrc, "test_rs", false); st != "ok" {
		t.Fatalf("TextState(.rs) = %q, want ok", st)
	}
	if st := TextState(tsFile, tsSrc, "ts_case", false); st != "ok" {
		t.Fatalf("TextState(.ts) = %q, want ok", st)
	}

	t.Run("missing ast-grep returns NotRunError for non-Go and passes Go-only", func(t *testing.T) {
		t.Setenv("AST_GREP_BIN", "__MISSING__")
		if err := PreloadFiles([]string{goFile}); err != nil {
			t.Fatalf("Go-only PreloadFiles should succeed without ast-grep, got %v", err)
		}
		err := PreloadFiles([]string{pyFile})
		var nr *symbols.NotRunError
		if !errors.As(err, &nr) || !strings.HasPrefix(nr.Error(), "NOT_RUN: ast-grep unavailable for .py:") {
			t.Fatalf("PreloadFiles(.py) err = %v, want NotRunError for .py", err)
		}
		if _, err := ExtractTestSymbolsWithError(tsFile, tsSrc); !errors.As(err, &nr) {
			t.Fatalf("ExtractTestSymbolsWithError(.ts) err = %v, want NotRunError", err)
		}
		if _, err := TextStateWithLookup(rsFile, rsSrc, "test_rs", false, nil); !errors.As(err, &nr) {
			t.Fatalf("TextStateWithLookup(.rs, nil) err = %v, want NotRunError", err)
		}
	})
}
