package landing

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoStateCoreAndEdgeCases(t *testing.T) {
	cases := []struct {
		name string
		src  string
		sym  string
		pbt  bool
		want string
	}{
		{"missing", "package x\nfunc TestOther(t *testing.T) { t.Fatal(1) }\n", "TestA", false, "missing"},
		{"stub_empty", "package x\nfunc TestA(t *testing.T) {}\n", "TestA", false, "stub"},
		{"stub_struct_ret", "package x\nfunc TestA(t *testing.T) struct{ x int } {}\n", "TestA", false, "stub"},
		{"rune_brace", "package x\nfunc TestA(t *testing.T) {\n\tif strings.IndexRune(s, '{') < 0 {\n\t\tt.Fatal(1)\n\t}\n}\n", "TestA", false, "ok"},
		{"skip", `package x` + "\n" + `func TestA(t *testing.T) { t.Skip("wip"); t.Fatal("x") }`, "TestA", false, "skipped"},
		{"skipf", `package x` + "\n" + `func TestA(t *testing.T) { t.Skipf("wip %d", 1); t.Fatal("x") }`, "TestA", false, "skipped"},
		{"skipnow", `package x` + "\n" + `func TestA(t *testing.T) { t.SkipNow(); t.Fatal("x") }`, "TestA", false, "skipped"},
		{"cond_skip_ok", `package x` + "\n" + `func TestA(t *testing.T) { if cond { t.Skip("cond") }; if got != want { t.Fatal(got) } }`, "TestA", false, "ok"},
		{"early_return_skip_hollow", `package x` + "\n" + `func TestA(t *testing.T) { for _, x := range xs { if x > 0 { return } }; t.Skip("none") }`, "TestA", false, "hollow"},
		{"early_return_skip_ok", `package x` + "\n" + `func TestA(t *testing.T) { for _, x := range xs { if x < 0 { t.Fatal(x) }; if x > 0 { return } }; t.Skip("none") }`, "TestA", false, "ok"},
		{"rapid_empty_pbt", "package x\nfunc TestA(t *testing.T) { rapid.Check(t, func(t *rapid.T) {}) }\n", "TestA", true, "hollow"},
		{"rapid_empty_ft", "package x\nfunc TestA(t *testing.T) { rapid.Check(t, func(t *rapid.T) {}) }\n", "TestA", false, "hollow"},
		{"rapid_draw_only", `package x` + "\n" + `func TestA(t *testing.T) { rapid.Check(t, func(rt *rapid.T) { _ = rapid.Int().Draw(rt, "n") }) }`, "TestA", true, "hollow"},
		{"rapid_ok", `package x` + "\n" + `func TestA(t *testing.T) { rapid.Check(t, func(rt *rapid.T) { if rapid.Int().Draw(rt, "n") < 0 { rt.Fatal("neg") } }) }`, "TestA", true, "ok"},
		{"pbt_missing_anchor", "package x\nfunc TestA(t *testing.T) { if got != 1 { t.Fatal(got) } }\n", "TestA", true, "not-property"},
		{"helper_ok", `package x` + "\n" + `func assertSum(t *testing.T, want int) { if got != want { t.Fatalf("got %d", got) } }` + "\n" + `func TestA(t *testing.T) { assertSum(t, 2) }`, "TestA", false, "ok"},
		{"helper_hollow", "package x\nfunc setup(t *testing.T) { t.Helper() }\nfunc TestA(t *testing.T) { setup(t); _ = 1 }\n", "TestA", false, "hollow"},
		{"unresolved_t_ok", "package x\nfunc TestA(t *testing.T) { setup(t); _ = 1 }\n", "TestA", false, "ok"},
		{"hollow_assign", "package x\nfunc TestA(t *testing.T) { _ = 1 }\n", "TestA", false, "hollow"},
		{"testify_const_true", "package x\nfunc TestA(t *testing.T) { assert.True(t, true) }\n", "TestA", false, "hollow"},
		{"testify_new_const_eq", "package x\nfunc TestA(t *testing.T) { a := assert.New(t); a.Equal(1, 1) }\n", "TestA", false, "hollow"},
		{"testify_chain_noerror_nil", "package x\nfunc TestA(t *testing.T) { require.New(t).NoError(nil) }\n", "TestA", false, "hollow"},
		{"testify_dynamic_ok", "package x\nfunc TestA(t *testing.T) { assert.Equal(t, want, got) }\n", "TestA", false, "ok"},
		{"subtest_ref_ok", `package x` + "\n" + `func runSub(t *testing.T) { if got != 1 { t.Fatal(got) } }` + "\n" + `func TestA(t *testing.T) { t.Run("sub", runSub) }`, "TestA", false, "ok"},
		{"subtest_hollow", `package x` + "\n" + `func TestA(t *testing.T) { t.Run("sub", func(t *testing.T) { _ = 1 }) }`, "TestA", false, "hollow"},
		{"subtests_all_skip", `package x` + "\n" + `func TestA(t *testing.T) { t.Run("s1", func(t *testing.T) { t.Skip("wip"); t.Fatal("x") }); t.Run("s2", func(t *testing.T) { t.SkipNow() }) }`, "TestA", false, "skipped"},
		{"subtests_one_ok", `package x` + "\n" + `func TestA(t *testing.T) { t.Run("s1", func(t *testing.T) { t.Skip("wip") }); t.Run("s2", func(t *testing.T) { if got != 1 { t.Fatal(got) } }) }`, "TestA", false, "ok"},
		{"gomega_eventually_ok", "package x\nfunc TestA(t *testing.T) { g := NewWithT(t); g.Eventually(f).Should(Equal(1)) }\n", "TestA", false, "ok"},
		{"gomega_eventually_hollow", "package x\nfunc TestA(t *testing.T) { g := NewWithT(t); g.Eventually(true).Should(BeTrue()) }\n", "TestA", false, "hollow"},
		{"gomega_omega_ok", "package x\nfunc TestA(t *testing.T) { g := NewWithT(t); g.Ω(x).Should(Equal(1)) }\n", "TestA", false, "ok"},
		{"gomega_omega_hollow", "package x\nfunc TestA(t *testing.T) { g := NewWithT(t); g.Ω(true).Should(BeTrue()) }\n", "TestA", false, "hollow"},
		{"qt_check_not_shadowed_by_svc", "package x\ntype Svc struct{}\nfunc (s *Svc) Check(ctx, req any) error { return nil }\nfunc TestA(t *testing.T) { c := qt.New(t); c.Check(got, qt.Equals, 1) }\n", "TestA", false, "ok"},
		{"svc_check_hollow", "package x\ntype Svc struct{}\nfunc NewSvc() (*Svc, error) { return &Svc{}, nil }\nfunc (s *Svc) Check(ctx, req any) error { return nil }\nfunc TestA(t *testing.T) { s, _ := NewSvc(); _ = s.Check(ctx, req) }\n", "TestA", false, "hollow"},
		{"helper_method_chain_ok", "package x\ntype helper struct{ t *testing.T }\nfunc newHelper(t *testing.T) *helper { return &helper{t: t} }\nfunc (h *helper) verify(got int) { h.check(got) }\nfunc (h *helper) check(got int) { if got != 1 { h.t.Fatal(got) } }\nfunc TestA(t *testing.T) { h := newHelper(t); h.verify(got) }\n", "TestA", false, "ok"},
		{"os_exit_1", "package x\nimport \"os\"\nfunc TestA(t *testing.T) { os.Exit(1) }\n", "TestA", false, "ok"},
		{"os_exit_0", "package x\nimport \"os\"\nfunc TestA(t *testing.T) { os.Exit(0) }\n", "TestA", false, "hollow"},
		{"log_fatal", "package x\nimport \"log\"\nfunc TestA(t *testing.T) { log.Fatalf(\"boom\") }\n", "TestA", false, "ok"},
		{"exit_var_alias_ok", "package main\nimport \"os\"\nvar exitProcess = os.Exit\nfunc main() { if err != nil { exitProcess(1) } }\nfunc TestA(t *testing.T) { main() }\n", "TestA", false, "ok"},
		{"exit_var_alias_zero", "package main\nimport \"os\"\nvar exitProcess = os.Exit\nfunc main() { exitProcess(0) }\nfunc TestA(t *testing.T) { main() }\n", "TestA", false, "hollow"},
		{"generic_helper_hollow", "package x\nfunc h[T any](t *testing.T) { t.Helper() }\nfunc TestA(t *testing.T) { h[int](t) }\n", "TestA", false, "hollow"},
		{"generic_helper_ok", "package x\nfunc h[T any](t *testing.T) { if got != 1 { t.Fatal(got) } }\nfunc TestA(t *testing.T) { h[int](t) }\n", "TestA", false, "ok"},
		{"index_call_ok", "package x\nfunc checks(t *testing.T, v int) {}\nfunc TestA(t *testing.T) { checks := []func(*testing.T, int){}; checks[i](t, got) }\n", "TestA", false, "ok"},
		{"fuzz_stdlib_hollow", "package x\nimport \"bytes\"\nfunc FuzzA(f *testing.F) { f.Fuzz(func(t *testing.T, d []byte) { buf := bytes.NewBuffer(d); _ = buf.String() }) }\n", "FuzzA", false, "hollow"},
		{"fuzz_sut_ok", "package x\nimport \"example.com/acme/codec\"\nfunc FuzzA(f *testing.F) { f.Fuzz(func(t *testing.T, d []byte) { _, _ = codec.Decode(d) }) }\n", "FuzzA", false, "ok"},
		{"fuzz_pkgvar_shadow", "package x\nimport \"testing\"\ntype R struct{}\nfunc (r *R) Walk(d []byte) {}\nvar path = &R{}\nfunc FuzzA(f *testing.F) { f.Fuzz(func(t *testing.T, d []byte) { path.Walk(d) }) }\n", "FuzzA", false, "ok"},
		{"synctest_ok", "package x\nfunc TestA(t *testing.T) { synctest.Test(t, func(t *testing.T) { if got != 1 { t.Fatal(got) } }) }\n", "TestA", false, "ok"},
		{"synctest_hollow", "package x\nfunc TestA(t *testing.T) { synctest.Test(t, func(t *testing.T) { _ = 1 }) }\n", "TestA", false, "hollow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextState("x_test.go", tc.src, tc.sym, tc.pbt); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGoStateSiblingFiles(t *testing.T) {
	dir := t.TempDir()
	helperPath := filepath.Join(dir, "helpers_test.go")
	testPath := filepath.Join(dir, "case_test.go")
	mainPath := filepath.Join(dir, "main.go")

	testSrc := "package x\nimport \"testing\"\nfunc TestA(t *testing.T) { verifySibling(t) }\n"
	if err := os.WriteFile(testPath, []byte(testSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helperPath, []byte("package x\nimport \"testing\"\nfunc verifySibling(t *testing.T) { t.Helper() }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := TextState(testPath, testSrc, "TestA", false); got != "hollow" {
		t.Fatalf("hollow sibling helper = %q, want hollow", got)
	}

	if err := os.WriteFile(helperPath, []byte("package x\nimport \"testing\"\nfunc verifySibling(t *testing.T) { if got != 1 { t.Fatal(got) } }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := TextState(testPath, testSrc, "TestA", false); got != "ok" {
		t.Fatalf("failing sibling helper = %q, want ok", got)
	}

	if err := os.WriteFile(mainPath, []byte("package x\nimport \"os\"\nvar exitProcess = os.Exit\nfunc runMain() { if err != nil { exitProcess(1) } }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mainTestSrc := "package x\nimport \"testing\"\nfunc TestRunMain(t *testing.T) { runMain() }\n"
	if err := os.WriteFile(testPath, []byte(mainTestSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := TextState(testPath, mainTestSrc, "TestRunMain", false); got != "ok" {
		t.Fatalf("sibling exitProcess indirection = %q, want ok", got)
	}
}
