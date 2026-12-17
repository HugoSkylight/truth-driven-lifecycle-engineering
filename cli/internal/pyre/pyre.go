package pyre

import (
	"regexp"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	WordClass  = `[\p{L}\p{N}_]`
	DigitClass = `\p{Nd}`
	SpaceChars = `\p{Z}\t\n\v\f\r\x1c-\x1f\x85\x{2028}\x{2029}`
	SpaceClass = `[` + SpaceChars + `]`
)

func IsWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_'
}

func IsDigit(r rune) bool {
	return unicode.Is(unicode.Nd, r)
}

func IsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) || r == 0x2028 || r == 0x2029
}

func HasWordBoundary(s string, idx int) bool {
	if idx < 0 || idx > len(s) {
		return false
	}
	var prevWord, nextWord bool
	if idx > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:idx])
		prevWord = IsWord(r)
	}
	if idx < len(s) {
		r, _ := utf8.DecodeRuneInString(s[idx:])
		nextWord = IsWord(r)
	}
	return prevWord != nextWord
}

type variants struct {
	first    *regexp.Regexp
	longest  *regexp.Regexp
	anchored *regexp.Regexp
	branches []*regexp.Regexp
}

func topLevelAlternatives(src string) []string {
	depth := 0
	inClass, escaped := false, false
	start := 0
	var out []string
	for i, r := range src {
		ch := r
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if inClass {
			if ch == ']' {
				inClass = false
			}
			continue
		}
		switch ch {
		case '[':
			inClass = true
		case '(':
			depth++
		case ')':
			depth--
		case '|':
			if depth == 0 {
				out = append(out, src[start:i])
				start = i + 1
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return append(out, src[start:])
}

var variantCache sync.Map

func variantsOf(re *regexp.Regexp) variants {
	if v, ok := variantCache.Load(re); ok {
		return v.(variants)
	}
	src := re.String()
	first := regexp.MustCompile(`\A(?:` + src + `)`)
	longest := regexp.MustCompile(`\A(?:` + src + `)`)
	longest.Longest()
	anchored := regexp.MustCompile(`\A(?:` + src + `)\z`)
	v := variants{first: first, longest: longest, anchored: anchored}
	if branches := topLevelAlternatives(src); len(branches) > 0 {
		for _, branch := range branches {
			v.branches = append(v.branches, regexp.MustCompile(`\A(?:`+branch+`)`))
		}
	}
	variantCache.Store(re, v)
	return v
}

func shiftSubmatch(sub []int, start int) []int {
	for i := range sub {
		if sub[i] >= 0 {
			sub[i] += start
		}
	}
	return sub
}

func matchAt(re *regexp.Regexp, s string, start int, rightBound bool) []int {
	v := variantsOf(re)
	first := v.first.FindStringSubmatchIndex(s[start:])
	if first == nil {
		return nil
	}
	if !rightBound || HasWordBoundary(s, start+first[1]) {
		return shiftSubmatch(first, start)
	}
	for end := start + first[1] - 1; end >= start; end-- {
		if end < len(s) && end > start && !utf8.RuneStart(s[end]) {
			continue
		}
		if !HasWordBoundary(s, end) {
			continue
		}
		if sub := v.anchored.FindStringSubmatchIndex(s[start:end]); sub != nil {
			return shiftSubmatch(sub, start)
		}
	}
	if len(v.branches) > 0 {
		for _, branch := range v.branches {
			match := branch.FindStringIndex(s[start:])
			if match == nil {
				continue
			}
			for end := start + match[1]; end > start; end-- {
				if end < len(s) && !utf8.RuneStart(s[end]) {
					continue
				}
				if !HasWordBoundary(s, end) {
					continue
				}
				if sub := v.anchored.FindStringSubmatchIndex(s[start:end]); sub != nil {
					return shiftSubmatch(sub, start)
				}
			}
		}
		return nil
	}

	longest := v.longest.FindStringIndex(s[start:])
	if longest == nil || longest[1] <= first[1] {
		return nil
	}
	for end := start + first[1] + 1; end <= start+longest[1]; end++ {
		if end < len(s) && !utf8.RuneStart(s[end]) {
			continue
		}
		if !HasWordBoundary(s, end) {
			continue
		}
		if sub := v.anchored.FindStringSubmatchIndex(s[start:end]); sub != nil {
			return shiftSubmatch(sub, start)
		}
	}
	return nil
}

func nextMatch(re *regexp.Regexp, s string, offset int, leftBound, rightBound bool) []int {
	for offset <= len(s) {
		loc := re.FindStringIndex(s[offset:])
		if loc == nil {
			return nil
		}
		start := offset + loc[0]
		if !leftBound || HasWordBoundary(s, start) {
			if m := matchAt(re, s, start, rightBound); m != nil {
				return m
			}
		}
		if leftBound && !HasWordBoundary(s, start) {
			r, size := utf8.DecodeRuneInString(s[start:])
			if IsWord(r) {
				offset = start + size
				for offset < len(s) {
					r, size = utf8.DecodeRuneInString(s[offset:])
					if !IsWord(r) {
						break
					}
					offset += size
				}
				continue
			}
		}
		if start == len(s) {
			return nil
		}
		_, size := utf8.DecodeRuneInString(s[start:])
		offset = start + max(size, 1)
	}
	return nil
}

func FindSubmatchIndex(re *regexp.Regexp, s string, leftBound, rightBound bool) []int {
	return nextMatch(re, s, 0, leftBound, rightBound)
}

func FindAllSubmatchIndex(re *regexp.Regexp, s string, leftBound, rightBound bool) [][]int {
	var results [][]int
	offset := 0
	for offset <= len(s) {
		m := nextMatch(re, s, offset, leftBound, rightBound)
		if m == nil {
			break
		}
		results = append(results, m)
		if m[1] > m[0] {
			offset = m[1]
			continue
		}
		if m[0] == len(s) {
			break
		}
		_, size := utf8.DecodeRuneInString(s[m[0]:])
		offset = m[0] + max(size, 1)
	}
	return results
}

func FindAllStrings(re *regexp.Regexp, s string, leftBound, rightBound bool) []string {
	matches := FindAllSubmatchIndex(re, s, leftBound, rightBound)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, len(matches))
	for i, loc := range matches {
		out[i] = s[loc[0]:loc[1]]
	}
	return out
}

func FindFirstString(re *regexp.Regexp, s string, leftBound, rightBound bool) (string, int, bool) {
	loc := FindSubmatchIndex(re, s, leftBound, rightBound)
	if loc == nil {
		return "", -1, false
	}
	return s[loc[0]:loc[1]], loc[0], true
}
