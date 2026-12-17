package landing

import "testing"

func TestPythonState(t *testing.T) {
	cases := []struct {
		name string
		src  string
		sym  string
		pbt  bool
		want string
	}{
		{"missing", "def test_other():\n    assert actual == 1\n", "test_a", false, "missing"},
		{"syntax_error", "def test_a(:\n    assert 1\n", "test_a", false, "missing"},
		{"stub_pass", "def test_a():\n    \"\"\"doc\"\"\"\n    pass\n", "test_a", false, "stub"},
		{"stub_ellipsis", "def test_a():\n    ...\n", "test_a", false, "stub"},
		{"hollow_true", "def test_a():\n    assert True\n", "test_a", false, "hollow"},
		{"hollow_const_eq", "def test_a():\n    assert 1 + 1 == 2\n", "test_a", false, "hollow"},
		{"hollow_tuple_trap", "def test_a():\n    assert (actual == 1, 'msg')\n", "test_a", false, "hollow"},
		{"hollow_or_true", "def test_a():\n    assert actual or True\n", "test_a", false, "hollow"},
		{"hollow_bytes_nonempty", "def test_a():\n    assert b'abc'\n", "test_a", false, "hollow"},
		{"ok_bytes_empty", "def test_a():\n    assert b''\n", "test_a", false, "ok"},
		{"hollow_ellipsis_assert", "def test_a():\n    assert ...\n", "test_a", false, "hollow"},
		{"hollow_unittest", "class C:\n    def test_a(self):\n        self.assertEqual(1, 1)\n", "C.test_a", false, "hollow"},
		{"skip_pytest", "def test_a():\n    pytest.skip('wip')\n    assert actual == 1\n", "test_a", false, "skipped"},
		{"skip_skiptest", "class C:\n    def test_a(self):\n        self.skipTest('wip')\n        self.assertEqual(actual, 1)\n", "C.test_a", false, "skipped"},
		{"skip_pytestmark", "import pytest\npytestmark = [pytest.mark.slow, pytest.mark.skip('wip')]\ndef test_a():\n    assert actual == 1\n", "test_a", false, "skipped"},
		{"skip_xfail_norun", "import pytest\n@pytest.mark.xfail(run=False)\ndef test_a():\n    assert actual == 1\n", "test_a", false, "skipped"},
		{"ok_xfail_cond", "import pytest\n@pytest.mark.xfail(cond, run=False)\ndef test_a():\n    assert actual == 1\n", "test_a", false, "ok"},
		{"ok_skipif", "@pytest.mark.skipif(True, reason='cond')\ndef test_a():\n    assert actual == 1\n", "test_a", false, "ok"},
		{"ok_cond_skip", "def test_a():\n    if cond:\n        pytest.skip('cond')\n    assert actual == 1\n", "test_a", false, "ok"},
		{"hollow_cond_skip_only", "def test_a():\n    if cond:\n        raise unittest.SkipTest('cond')\n", "test_a", false, "hollow"},
		{"ok_subprocess", "def test_a():\n    subprocess.run(['echo', 'ok'], check=True)\n", "test_a", false, "ok"},
		{"ok_helper", "def verify(x):\n    assert x == 1\ndef test_a():\n    verify(actual)\n", "test_a", false, "ok"},
		{"hollow_helper", "def noop(x):\n    assert True\ndef test_a():\n    noop(actual)\n", "test_a", false, "hollow"},
		{"ok_for_loop", "def test_a():\n    for x in (1, 2):\n        assert x == actual\n", "test_a", false, "ok"},
		{"pbt_missing_given", "def test_a():\n    assert actual == 1\n", "test_a", true, "not-property"},
		{"pbt_given_ok", "from hypothesis import given\n@given(1)\ndef test_a(v):\n    assert v == actual\n", "test_a", true, "ok"},
		{"pbt_statemachine_ok", "class S(RuleBasedStateMachine):\n    def check(self):\n        assert actual == 1\n", "S", true, "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextState("test_x.py", tc.src, tc.sym, tc.pbt); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
