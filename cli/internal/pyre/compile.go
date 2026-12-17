package pyre

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Regexp struct {
	candidate *regexp.Regexp
	tokens    []compileToken
}

type compileToken struct {
	full      *regexp.Regexp
	prefix    *regexp.Regexp
	assertion bool
	negative  bool
}

func Compile(pattern string) (*Regexp, error) {
	literals, assertions, err := splitLookaheads(pattern)
	if err != nil {
		return nil, err
	}
	if len(assertions) == 0 {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		return &Regexp{candidate: re}, nil
	}
	candidate, err := regexp.Compile(strings.Join(literals, ""))
	if err != nil {
		return nil, err
	}
	out := &Regexp{candidate: candidate}
	for i, literal := range literals {
		full, err := regexp.Compile(`\A(?:` + literal + `)\z`)
		if err != nil {
			return nil, err
		}
		out.tokens = append(out.tokens, compileToken{full: full})
		if i < len(assertions) {
			assertion := assertions[i]
			prefix, err := regexp.Compile(`\A(?:` + assertion.body + `)`)
			if err != nil {
				return nil, err
			}
			out.tokens = append(out.tokens, compileToken{prefix: prefix, assertion: true, negative: assertion.negative})
		}
	}
	return out, nil
}

type lookahead struct {
	body     string
	negative bool
}

func splitLookaheads(pattern string) ([]string, []lookahead, error) {
	var literals []string
	var assertions []lookahead
	literalStart := 0
	depth := 0
	inClass := false
	for i := 0; i < len(pattern); {
		if pattern[i] == '\\' {
			i += 2
			continue
		}
		if inClass {
			if pattern[i] == ']' {
				inClass = false
			}
			i++
			continue
		}
		switch pattern[i] {
		case '[':
			inClass = true
			i++
		case '(':
			if i+3 < len(pattern) && pattern[i+1] == '?' && (pattern[i+2] == '=' || pattern[i+2] == '!') && depth == 0 {
				end, err := closingParen(pattern, i)
				if err != nil {
					return nil, nil, err
				}
				literals = append(literals, pattern[literalStart:i])
				assertions = append(assertions, lookahead{body: pattern[i+3 : end], negative: pattern[i+2] == '!'})
				i = end + 1
				literalStart = i
				continue
			}
			depth++
			i++
		case ')':
			depth--
			i++
		default:
			i++
		}
	}
	literals = append(literals, pattern[literalStart:])
	return literals, assertions, nil
}

func closingParen(pattern string, open int) (int, error) {
	depth := 0
	inClass := false
	for i := open; i < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
			continue
		}
		if inClass {
			if pattern[i] == ']' {
				inClass = false
			}
			continue
		}
		switch pattern[i] {
		case '[':
			inClass = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return 0, fmt.Errorf("unterminated lookahead at byte %d", open)
}

func (r *Regexp) MatchString(s string) bool {
	if len(r.tokens) == 0 {
		return r.candidate.MatchString(s)
	}
	for offset := 0; offset <= len(s); {
		loc := r.candidate.FindStringIndex(s[offset:])
		if loc == nil {
			return false
		}
		start := offset + loc[0]
		end := offset + loc[1]
		if r.matchTokens(s, 0, start, start, end) {
			return true
		}
		if start == len(s) {
			return false
		}
		_, size := utf8.DecodeRuneInString(s[start:])
		offset = start + max(size, 1)
	}
	return false
}

func (r *Regexp) matchTokens(s string, tokenIndex, matchStart, pos, matchEnd int) bool {
	if tokenIndex == len(r.tokens) {
		return pos == matchEnd
	}
	token := r.tokens[tokenIndex]
	if token.assertion {
		matched := token.prefix.MatchString(s[pos:])
		if matched == token.negative {
			return false
		}
		return r.matchTokens(s, tokenIndex+1, matchStart, pos, matchEnd)
	}
	for end := pos; end <= matchEnd; end++ {
		if end < matchEnd && !utf8.RuneStart(s[end]) {
			continue
		}
		if token.full.MatchString(s[pos:end]) && r.matchTokens(s, tokenIndex+1, matchStart, end, matchEnd) {
			return true
		}
	}
	return false
}
