package landing

import "testing"

func TestPS1AndShState(t *testing.T) {
	cases := []struct {
		name string
		path string
		src  string
		sym  string
		want string
	}{
		{"ps1_func_ok", "a.ps1", "function A {\n    $x = @{ 'k' = '}' }\n    Write-Host 'PASS A'\n}\n", "A", "ok"},
		{"ps1_func_param_ok", "a.ps1", "function SampleContract([switch]$PreflightOnly) {\n  Write-Output \"ran\"\n}\n", "SampleContract", "ok"},
		{"ps1_func_stub", "a.ps1", "function B { }\n", "B", "stub"},
		{"ps1_func_param_stub", "a.ps1", "function SampleContract([switch]$PreflightOnly) {}\n", "SampleContract", "stub"},
		{"ps1_missing", "a.ps1", "function Other { 1 }\n", "Missing", "missing"},
		{"ps1_describe", "a.tests.ps1", "Describe 'TestPesterLanding' {\n    $x | Should -Be 1\n}\n", "TestPesterLanding", "ok"},
		{"ps1_context", "a.tests.ps1", "Context \"TestPesterLanding\" {\n    $x | Should -Be 1\n}\n", "TestPesterLanding", "ok"},
		{"ps1_it_stub", "a.tests.ps1", "It 'TestPesterLanding' { }\n", "TestPesterLanding", "stub"},
		{"sh_func_ok", "a.sh", "test_flow() {\n  echo ok\n}\n", "test_flow", "ok"},
		{"sh_func_stub", "a.sh", "function test_flow { }\n", "test_flow", "stub"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextState(tc.path, tc.src, tc.sym, false); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
