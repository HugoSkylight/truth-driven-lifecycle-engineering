package landing

import "testing"

func TestRustState(t *testing.T) {
	cases := []struct {
		name string
		src  string
		sym  string
		pbt  bool
		want string
	}{
		{"missing", "#[test]\nfn other() { assert!(x); }\n", "x", false, "missing"},
		{"stub", "#[test]\nfn x() { /* todo */ }\n", "x", false, "stub"},
		{"hollow_let", "#[test]\nfn x() { let _ = 1; }\n", "x", false, "hollow"},
		{"hollow_assert_true", "#[test]\nfn x() { assert!(true); }\n", "x", false, "hollow"},
		{"hollow_assert_eq", "#[test]\nfn x() { assert_eq!(1, 1); }\n", "x", false, "hollow"},
		{"skip_ignore", "#[test]\n#[ignore]\nfn x() { assert_eq!(got, 1); }\n", "x", false, "skipped"},
		{"skip_ignore_reason", "#[test]\n#[ignore = \"later\"]\nfn x() { assert_eq!(got, 1); }\n", "x", false, "skipped"},
		{"ok_cfg_ignore", "#[test]\n#[cfg_attr(not(feature = \"live\"), ignore)]\nfn x() { assert_eq!(got, 1); }\n", "x", false, "ok"},
		{"ok_assert_eq", "#[test]\nfn x() { assert_eq!(got, 1); }\n", "x", false, "ok"},
		{"ok_should_panic", "#[test]\n#[should_panic]\nfn x() { boom(); }\n", "x", false, "ok"},
		{"ok_result_qmark", "#[test]\nfn x() -> Result<(), E> { run()?; Ok(()) }\n", "x", false, "ok"},
		{"ok_helper", "#[test]\nfn x() { check_helper(); }\nfn check_helper() { assert!(got > 0); }\n", "x", false, "ok"},
		{"pbt_missing_macro", "#[test]\nfn x() { assert_eq!(got, 1); }\n", "x", true, "not-property"},
		{"pbt_hollow", "proptest! {\n    #[test]\n    fn x(v in 0..10i32) { let _ = v; }\n}\n", "x", true, "hollow"},
		{"pbt_ok", "proptest! {\n    #[test]\n    fn x(v in 0..10i32) { prop_assert!(v >= 0); }\n}\n", "x", true, "ok"},
		{"nested_comment_raw_str", "/* a /* b */ c */\n#[test]\nfn x() { let s = r#\"ok\"#; assert_eq!(got, s); }\n", "x", false, "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextState("x.rs", tc.src, tc.sym, tc.pbt); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
