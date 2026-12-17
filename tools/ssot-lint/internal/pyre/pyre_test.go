package pyre

import (
	"reflect"
	"regexp"
	"testing"
)

func TestUnicodeWordBoundaryMatchesPythonSemantics(t *testing.T) {
	ocRe := regexp.MustCompile(`OC-` + DigitClass + `{4}`)

	cases := []struct {
		name string
		text string
		want []string
	}{
		{"cjk-prefix-blocked", "中OC-0001", nil},
		{"cjk-suffix-blocked", "OC-0001中", nil},
		{"cjk-both-blocked", "中OC-0001文", nil},
		{"underscore-blocked", "_OC-0001 OC-0002_", nil},
		{"ascii-letter-blocked", "xOC-0001 OC-0002y", nil},
		{"cjk-punctuation-allowed", "（OC-0001）、OC-0002。", []string{"OC-0001", "OC-0002"}},
		{"backtick-and-hyphen-allowed", "`OC-0001` OC-0002-work.md", []string{"OC-0001", "OC-0002"}},
		{"mixed-rejected-then-valid", "中OC-0001 然后 OC-0002", []string{"OC-0002"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FindAllStrings(ocRe, tc.text, true, true)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("text=%q got=%v want=%v", tc.text, got, tc.want)
			}
		})
	}
}

func TestBoundaryRetriesLongerAlternativeLikePython(t *testing.T) {
	pathRe := regexp.MustCompile(`(?:` + WordClass + `+/)+` + WordClass + `+\.(?:go|ts|tsx|py)`)

	cases := []struct {
		text string
		want []string
	}{
		{"See src/view.tsx.", []string{"src/view.tsx"}},
		{"See src/view.ts.", []string{"src/view.ts"}},
		{"see apps/ui/App.tsx and lib/a.go", []string{"apps/ui/App.tsx", "lib/a.go"}},
		{"src/view.tsxz", nil},
		{"中src/view.tsx", []string{"中src/view.tsx"}},
		{"-src/view.tsxz", nil},
	}

	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			got := FindAllStrings(pathRe, tc.text, true, true)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("text=%q got=%v want=%v", tc.text, got, tc.want)
			}
		})
	}
}

func TestLeftmostFirstAlternationAndCaptureMatchesPython(t *testing.T) {
	if got, _, ok := FindFirstString(regexp.MustCompile(`a|a-`), "a- ", true, true); !ok || got != "a" {
		t.Fatalf("a|a- on %q: got %q ok=%v, want %q", "a- ", got, ok, "a")
	}
	if got, _, ok := FindFirstString(regexp.MustCompile(`a|a-b`), "a-b ", true, true); !ok || got != "a" {
		t.Fatalf("a|a-b on %q: got %q ok=%v, want %q", "a-b ", got, ok, "a")
	}
	if got, _, ok := FindFirstString(regexp.MustCompile(`a|ab`), "ab", false, false); !ok || got != "a" {
		t.Fatalf("a|ab without rightBound: got %q ok=%v, want %q", got, ok, "a")
	}
	sub := FindSubmatchIndex(regexp.MustCompile(`(a)|(a-b)`), "a-b ", true, true)
	wantSub := []int{0, 1, 0, 1, -1, -1}
	if !reflect.DeepEqual(sub, wantSub) {
		t.Fatalf("(a)|(a-b) submatch = %v, want %v", sub, wantSub)
	}
	if got, _, ok := FindFirstString(regexp.MustCompile(`a|ab|ab-c`), "ab-c ", true, true); !ok || got != "ab" {
		t.Fatalf("a|ab|ab-c on %q: got %q ok=%v, want %q", "ab-c ", got, ok, "ab")
	}
	if got, _, ok := FindFirstString(regexp.MustCompile(`foo.*`), "foo bar!", true, true); !ok || got != "foo bar" {
		t.Fatalf("foo.* greedy shrink on %q: got %q ok=%v, want %q", "foo bar!", got, ok, "foo bar")
	}
	if got := FindAllStrings(regexp.MustCompile(`a*`), "b", false, false); !reflect.DeepEqual(got, []string{"", ""}) {
		t.Fatalf("empty match progression: got %v, want [\"\" \"\"]", got)
	}
	if got := FindAllStrings(regexp.MustCompile(`中|中-文`), "中-文 中", true, true); !reflect.DeepEqual(got, []string{"中", "中"}) {
		t.Fatalf("non-ASCII leftmost-first: got %v, want [中 中]", got)
	}
	if got := FindAllStrings(regexp.MustCompile(`ab`), "ab-ab", true, true); !reflect.DeepEqual(got, []string{"ab", "ab"}) {
		t.Fatalf("adjacent matches: got %v, want [ab ab]", got)
	}
}

func TestIsWordDigitSpace(t *testing.T) {
	if !IsWord('中') || !IsWord('_') || !IsWord('A') || !IsWord('9') {
		t.Fatal("expected word runes to return true")
	}
	if IsWord('、') || IsWord('-') || IsWord('.') || IsWord('`') || IsWord(' ') {
		t.Fatal("expected punctuation/space runes to return false")
	}
	if !IsDigit('0') || !IsDigit('٩') || IsDigit('a') {
		t.Fatal("unexpected IsDigit result")
	}
	if !IsSpace(' ') || !IsSpace('\u3000') || !IsSpace('\x1c') || !IsSpace('\u2028') || IsSpace('a') {
		t.Fatal("unexpected IsSpace result")
	}
}
