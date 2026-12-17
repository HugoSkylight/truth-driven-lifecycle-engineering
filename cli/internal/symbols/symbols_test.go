package symbols

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func hasDeclSymbol(decls []Decl, symbol string) bool {
	return slices.ContainsFunc(decls, func(d Decl) bool { return MatchesSymbol(d.Name, symbol) })
}

func TestGoDeclsAndLookupWithoutAstGrep(t *testing.T) {
	t.Setenv("AST_GREP_BIN", "/nonexistent/ast-grep")

	src := `package sample

type Widget struct{}

type (
	Alpha int
	Beta  string
)

const SingleConst = 1

const (
	FirstConst = "a"
	SecondConst = "b"
)

var SingleVar = 42

var (
	FirstVar, SecondVar int
)

func TopFunc(x int) int {
	return x
}

func (w *Widget) PtrMethod() {}

func (w Widget) ValMethod() {}

type Box[T any] struct{}

func (b *Box[T]) GenericMethod() {}

// func CommentedOut() {}
const StrTrap = "func InsideString() {}"
`

	decls, err := ListDecls("pkg/sample/widget_test.go", src)
	if err != nil {
		t.Fatalf("ListDecls(.go) failed: %v", err)
	}

	wantPresent := []struct {
		name string
		kind DeclKind
	}{
		{"Widget", KindType},
		{"Alpha", KindType},
		{"Beta", KindType},
		{"SingleConst", KindConst},
		{"FirstConst", KindConst},
		{"SecondConst", KindConst},
		{"SingleVar", KindVar},
		{"FirstVar", KindVar},
		{"SecondVar", KindVar},
		{"TopFunc", KindFunc},
		{"Widget.PtrMethod", KindMethod},
		{"PtrMethod", KindMethod},
		{"Widget.ValMethod", KindMethod},
		{"ValMethod", KindMethod},
		{"Box.GenericMethod", KindMethod},
		{"GenericMethod", KindMethod},
	}

	for _, want := range wantPresent {
		found := false
		for _, d := range decls {
			if d.Name == want.name && d.Kind == want.kind {
				found = true
				if d.StartByte < 0 || d.EndByte <= d.StartByte || d.EndByte > len(src) {
					t.Errorf("decl %s has invalid byte offsets %d..%d", d.Name, d.StartByte, d.EndByte)
				}
				break
			}
		}
		if !found {
			t.Errorf("missing expected Go decl %s (%s); got %+v", want.name, want.kind, decls)
		}
	}

	for _, sym := range []string{"TopFunc", "Widget.PtrMethod", "PtrMethod", "Box.GenericMethod", "Alpha", "FirstConst", "SecondVar"} {
		if !hasDeclSymbol(decls, sym) {
			t.Errorf("Go symbol %q not found", sym)
		}
	}

	for _, sym := range []string{"CommentedOut", "InsideString", "Other.PtrMethod", "NonExistent"} {
		if hasDeclSymbol(decls, sym) {
			t.Errorf("Go symbol %q unexpectedly found", sym)
		}
	}
}

func TestAstGrepTypeScriptAndTSX(t *testing.T) {
	if _, err := FindAstGrep(); err != nil {
		t.Fatalf("expected ast-grep to be installed: %v", err)
	}

	tsSrc := `export function compute(x: number) { return x; }
export async function* genStream() { yield 1; }
export interface WidgetConfig { name: string; }
export type WidgetID = string;
export enum Mode { Fast, Safe }
export abstract class BaseRunner {
  abstract run(): void;
  start() {}
}
export class RealRunner extends BaseRunner {
  run() {}
}
const arrowHelper = () => 1;
let mutableCounter = 0;
it("renders out-of-stock banner", () => {});
test.skip('skips expired hold', () => {});
describe.each([[1]])("suite group", () => {});
export { arrowHelper as exportedHelper };
// function fakeInComment() {}
/* class FakeBlockClass {} */
const trap = "function fakeInString() {} it('fake test', () => {})";
`

	decls, err := ListDecls("apps/storefront/src/stock-banner.test.ts", tsSrc)
	if err != nil {
		t.Fatal(err)
	}

	for _, sym := range []string{
		"compute",
		"genStream",
		"WidgetConfig",
		"WidgetID",
		"Mode",
		"BaseRunner",
		"BaseRunner.start",
		"RealRunner",
		"RealRunner.run",
		"run",
		"arrowHelper",
		"mutableCounter",
		"renders out-of-stock banner",
		"skips expired hold",
		"suite group",
		"exportedHelper",
	} {
		if !hasDeclSymbol(decls, sym) {
			t.Errorf("TS symbol %q not found", sym)
		}
	}

	for _, sym := range []string{"fakeInComment", "FakeBlockClass", "fakeInString", "fake test", "Other.run", "missingFn"} {
		if hasDeclSymbol(decls, sym) {
			t.Errorf("TS symbol %q unexpectedly found", sym)
		}
	}

	tsxSrc := `export interface Props { label: string }
export function ActionButton({ label }: Props) {
  return <button>{label}</button>;
}
test("renders button", () => {});
// function fakeTsxComment() {}
const s = "function fakeTsxStr() {}";
`
	tsxDecls, err := ListDecls("apps/ui/src/ActionButton.test.tsx", tsxSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range []string{"Props", "ActionButton", "renders button"} {
		if !hasDeclSymbol(tsxDecls, sym) {
			t.Errorf("TSX symbol %q not found", sym)
		}
	}
	for _, sym := range []string{"fakeTsxComment", "fakeTsxStr"} {
		if hasDeclSymbol(tsxDecls, sym) {
			t.Errorf("TSX symbol %q unexpectedly found", sym)
		}
	}
}

func TestAstGrepJavaScript(t *testing.T) {
	jsSrc := `export function runCheck() {}
class Checker {
  verify() {}
}
const FLAG = true;
var legacy = 1;
xit('skipped case', () => {});
// function commentOnly() {}
const raw = "function stringOnly() {}";
`
	decls, err := ListDecls("apps/ui/src/check.test.js", jsSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range []string{"runCheck", "Checker", "Checker.verify", "verify", "FLAG", "legacy", "skipped case"} {
		if !hasDeclSymbol(decls, sym) {
			t.Errorf("JS symbol %q not found", sym)
		}
	}
	for _, sym := range []string{"commentOnly", "stringOnly", "absent"} {
		if hasDeclSymbol(decls, sym) {
			t.Errorf("MJS symbol %q unexpectedly found", sym)
		}
	}
}

func TestAstGrepRust(t *testing.T) {
	rsSrc := `pub struct Reservation {}
pub enum Availability { Available, SoldOut }
pub trait StockLookup {
    fn availability(&self) -> Availability;
}
impl Reservation {
    pub fn has_stock(&self) -> bool { true }
}
impl<T> Boxed<T> {
    pub fn unwrap_box(self) -> T { todo!() }
}
pub mod tests {
    #[tokio::test]
    pub async fn verifies_stock_snapshot() {}
}
const LIMIT: usize = 10;
static GLOBAL_COUNT: usize = 0;
// fn fake_comment_fn() {}
const TRAP: &str = "fn fake_string_fn() {}";
`
	decls, err := ListDecls("crates/reservations/src/availability.rs", rsSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range []string{
		"Reservation",
		"Availability",
		"StockLookup",
		"availability",
		"Reservation::has_stock",
		"has_stock",
		"Boxed::unwrap_box",
		"unwrap_box",
		"tests",
		"tests::verifies_stock_snapshot",
		"crate::tests::verifies_stock_snapshot",
		"verifies_stock_snapshot",
		"LIMIT",
		"GLOBAL_COUNT",
	} {
		if !hasDeclSymbol(decls, sym) {
			t.Errorf("Rust symbol %q not found", sym)
		}
	}
	for _, sym := range []string{"fake_comment_fn", "fake_string_fn", "other::verifies_stock_snapshot", "missing_fn"} {
		if hasDeclSymbol(decls, sym) {
			t.Errorf("Rust symbol %q unexpectedly found", sym)
		}
	}
}

func TestAstGrepPython(t *testing.T) {
	pySrc := `def top_helper():
    return 1

async def async_check():
    return 2

class ReservationExpiryTests:
    @staticmethod
    def static_case():
        pass

    async def test_expired_hold(self):
        def inner_helper():
            pass
        return inner_helper()

# def fake_py_comment(): pass
DOC = """
def fake_py_string():
    pass
"""
`

	decls, err := ListDecls("services/inventory/tests/test_reservation_expiry.py", pySrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, sym := range []string{
		"top_helper",
		"async_check",
		"ReservationExpiryTests",
		"ReservationExpiryTests.static_case",
		"static_case",
		"ReservationExpiryTests.test_expired_hold",
		"test_expired_hold",
		"inner_helper",
	} {
		if !hasDeclSymbol(decls, sym) {
			t.Errorf("Python symbol %q not found", sym)
		}
	}
	for _, sym := range []string{
		"fake_py_comment",
		"fake_py_string",
		"OtherClass.test_expired_hold",
		"ReservationExpiryTests.inner_helper",
		"absent_func",
	} {
		if hasDeclSymbol(decls, sym) {
			t.Errorf("Python symbol %q unexpectedly found", sym)
		}
	}
}

func TestMissingAstGrepReturnsNotRunError(t *testing.T) {
	cases := []struct {
		envVal string
		file   string
		src    string
	}{
		{"/nonexistent/ast-grep", "a.ts", "export function f() {}"},
		{"/nonexistent/ast-grep", "b.tsx", "export function B() { return <div/>; }"},
		{"/nonexistent/ast-grep", "c.rs", "pub fn f() {}"},
		{"/nonexistent/ast-grep", "d.py", "def f(): pass"},
		{"__MISSING__", "e.js", "function f() {}"},
		{"", "f.mjs", "function f() {}"},
	}

	for _, tc := range cases {
		t.Run(tc.file+"_"+tc.envVal, func(t *testing.T) {
			t.Setenv("AST_GREP_BIN", tc.envVal)
			_, err := ListDecls(tc.file, tc.src)
			var nr *NotRunError
			if !errors.As(err, &nr) {
				t.Fatalf("ListDecls(%q) err = %v, want *NotRunError", tc.file, err)
			}
			if !strings.HasPrefix(nr.Error(), "NOT_RUN:") {
				t.Errorf("NotRunError.Error() = %q, want NOT_RUN: prefix", nr.Error())
			}

		})
	}
}

func TestSupportsAstGrep(t *testing.T) {
	for _, p := range []string{"a.ts", "a.tsx", "a.js", "a.jsx", "a.mjs", "a.rs", "a.py"} {
		if !SupportsAstGrep(p) {
			t.Errorf("SupportsAstGrep(%q) = false, want true", p)
		}
	}
	for _, p := range []string{"a.go", "a.ps1", "a.sh", "a.md", ".ts", "Makefile"} {
		if SupportsAstGrep(p) {
			t.Errorf("SupportsAstGrep(%q) = true, want false", p)
		}
	}
}
