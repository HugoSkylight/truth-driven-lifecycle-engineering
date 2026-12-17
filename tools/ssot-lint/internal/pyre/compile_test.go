package pyre

import "testing"

func TestCompileLookahead(t *testing.T) {
	cases := []struct {
		pattern string
		text    string
		want    bool
	}{
		{`Client(?=Call)`, `ClientCall`, true},
		{`Client(?=Call)`, `ClientOther`, false},
		{`Client(?!Call)`, `ClientOther`, true},
		{`Client(?!Call)`, `ClientCall`, false},
		{`\bObserveBeta(?=Daemon)`, `ObserveBetaDaemon`, true},
		{`(?=Client)Client`, `Client`, true},
		{`Client(?=Call)Call`, `ClientCall`, true},
	}
	for _, tc := range cases {
		re, err := Compile(tc.pattern)
		if err != nil {
			t.Fatalf("Compile(%q): %v", tc.pattern, err)
		}
		if got := re.MatchString(tc.text); got != tc.want {
			t.Errorf("Compile(%q).MatchString(%q)=%v want %v", tc.pattern, tc.text, got, tc.want)
		}
	}
}
