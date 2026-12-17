package landing

import "testing"

func TestJSState(t *testing.T) {
	cases := []struct {
		name string
		path string
		src  string
		sym  string
		pbt  bool
		want string
	}{
		{"missing", "x.ts", `it("other", () => { expect(actual).toBe(1); });`, "c", false, "missing"},
		{"stub", "x.ts", `it("c", async () => {});`, "c", false, "stub"},
		{"hollow_true", "x.ts", `it("c", () => { expect(true).toBe(true); });`, "c", false, "hollow"},
		{"hollow_1_eq_1", "x.js", `it("c", () => { expect(1).toBe(1); });`, "c", false, "hollow"},
		{"hollow_expr", "x.mjs", `test("c", () => { expect(1 + 1).toBe(2); });`, "c", false, "hollow"},
		{"hollow_undef", "x.ts", `it("c", () => { expect(undefined).toBeUndefined(); });`, "c", false, "hollow"},
		{"ok_undef_defined", "x.ts", `it("c", () => { expect(undefined).toBeDefined(); });`, "c", false, "ok"},
		{"skip_this", "x.ts", `it("c", function() { this.skip(); expect(actual).toBe(1); });`, "c", false, "skipped"},
		{"skip_ctx", "x.ts", `it("c", (ctx) => { ctx.skip("reason"); expect(actual).toBe(1); });`, "c", false, "skipped"},
		{"skip_mod", "x.ts", `it.skip("c", () => { expect(actual).toBe(1); });`, "c", false, "skipped"},
		{"skip_xit", "x.ts", `xit("c", () => { expect(actual).toBe(1); });`, "c", false, "skipped"},
		{"skip_opt", "x.ts", `it("c", { skip: true }, () => { expect(actual).toBe(1); });`, "c", false, "skipped"},
		{"ok_skipif", "x.ts", `it.skipIf(cond)("c", () => { expect(actual).toBe(1); });`, "c", false, "ok"},
		{"ok_cond_ctx_skip", "x.ts", `it("c", (ctx) => { ctx.skip(isCI); expect(actual).toBe(1); });`, "c", false, "ok"},
		{"ok_jsx_regex", "x.tsx", `it("c", () => { render(<Route element={<h1>Done</h1>} />); fireEvent.click(getByRole("cb", { name: /^SSID \(/ })); expect(actual).toBe(1); });`, "c", false, "ok"},
		{"ok_helper_fn", "x.ts", `function checkRes(v: number) { expect(v).toBe(1); }` + "\n" + `it("c", () => { checkRes(actual); });`, "c", false, "ok"},
		{"ok_helper_arrow", "x.ts", `const checkRes = (v: { n: number }) => { expect(v.n).toBe(1); };` + "\n" + `it("c", () => { checkRes(actual); });`, "c", false, "ok"},
		{"hollow_helper", "x.ts", `function noop(v: number) { return v + 1; }` + "\n" + `it("c", () => { noop(actual); });`, "c", false, "hollow"},
		{"hollow_early_ret", "x.ts", `it("c", () => { return; expect(actual).toBe(1); });`, "c", false, "hollow"},
		{"ok_cond_ret", "x.ts", `it("c", () => { if (cond) return; expect(actual).toBe(1); });`, "c", false, "ok"},
		{"ok_ret_expect", "x.ts", `it("c", () => { return expect(actual).toBe(1); });`, "c", false, "ok"},
		{"ok_getby", "x.tsx", `it("c", () => { render(<App />); screen.getByRole("button"); });`, "c", false, "ok"},
		{"hollow_queryby", "x.tsx", `it("c", () => { render(<App />); screen.queryByRole("button"); });`, "c", false, "hollow"},
		{"pbt_fake_string", "x.ts", "it('c', () => { const s = \"fc.assert(\"; expect(actual).toBe(1); });", "c", true, "not-property"},
		{"pbt_real", "x.ts", "it('c', () => { fc.assert(fc.property(fc.integer(), (n) => n === n)); });", "c", true, "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextState(tc.path, tc.src, tc.sym, tc.pbt); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestJSTestCaseBodies(t *testing.T) {
	src := "describe('s', () => {\n  it('a', () => { expect(x).toBe(1); });\n  it('empty', () => {});\n});\n"
	cases := JSTestCaseBodies(src)
	if len(cases) != 2 || cases[0].Name != "s" || cases[1].Name != "a" {
		t.Fatalf("JSTestCaseBodies = %+v, want [s, a]", cases)
	}
}
