package setup

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var (
	keyLineRe   = regexp.MustCompile(`^(?P<key>[A-Za-z][A-Za-z0-9 _,-]{0,48})\s*:(?:\s*(?P<value>.*))?$`)
	roleNameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9 _-]*$`)
	entryRe     = regexp.MustCompile(`^(?P<model>\S+?)(?:\s+@(?P<effort>\S+))?$`)
	modelIDRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)
	agentIDRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*$`)
	excludeRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	tableSepRe  = regexp.MustCompile(`^:?-+:?$`)
	taskAgentRe = regexp.MustCompile(`^task\s*\(.*\)$`)
	unsafeRe    = regexp.MustCompile(
		`(?i)://|\$\(|-----BEGIN|\bBearer\s|\b(?:gh[pousr]_|github_pat_|glpat-|sk-proj-)[A-Za-z0-9_-]{8,}` +
			`|\b(?:api[_-]?key|password|secret|token)\s*[:=]`,
	)
)

type rawEntry struct {
	model  string
	effort string
}

func decodeUTF16LE(raw []byte) (string, error) {
	if len(raw)%2 != 0 {
		return "", errors.New("truncated UTF-16LE byte sequence")
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[2*i : 2*i+2])
	}
	var b strings.Builder
	b.Grow(len(units))
	for i := 0; i < len(units); i++ {
		u := units[i]
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+1 >= len(units) {
				return "", errors.New("unpaired UTF-16LE high surrogate")
			}
			u2 := units[i+1]
			if u2 < 0xDC00 || u2 > 0xDFFF {
				return "", errors.New("unpaired UTF-16LE high surrogate")
			}
			b.WriteRune(utf16.DecodeRune(rune(u), rune(u2)))
			i++
		case u >= 0xDC00 && u <= 0xDFFF:
			return "", errors.New("unpaired UTF-16LE low surrogate")
		default:
			b.WriteRune(rune(u))
		}
	}
	return b.String(), nil
}

func DecodeBytes(raw []byte, label string) (string, error) {
	if label == "" {
		label = "document"
	}
	var decoded string
	if bytes.HasPrefix(raw, []byte{0xff, 0xfe}) {
		var err error
		decoded, err = decodeUTF16LE(raw[2:])
		if err != nil {
			return "", fmt.Errorf("%s: %w", label, err)
		}
	} else {
		if !utf8.Valid(raw) {
			return "", fmt.Errorf("%s: invalid UTF-8 byte sequence", label)
		}
		decoded = string(raw)
	}
	decoded = strings.TrimLeft(decoded, "\ufeff")
	decoded = strings.ReplaceAll(decoded, "\r\n", "\n")
	decoded = strings.ReplaceAll(decoded, "\r", "\n")
	for _, r := range decoded {
		if (r < 32 && r != '\n' && r != '\t') || r == 127 {
			return "", fmt.Errorf("%s contains unsupported control characters", label)
		}
	}
	return decoded, nil
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func ReadText(path string) (string, error) {
	if isSymlink(path) {
		return "", fmt.Errorf("%s: symlinks are not supported", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return DecodeBytes(raw, filepath.Base(path))
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

func checkSafeLine(line, label string) error {
	if unsafeRe.MatchString(line) {
		return fmt.Errorf("%s must not contain secrets, URLs, or command substitution", label)
	}
	return nil
}

func parseEntry(raw, label string) (rawEntry, error) {
	m := entryRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return rawEntry{}, fmt.Errorf("invalid %s entry: %s", label, raw)
	}
	model, effort := m[1], m[2]
	if model == "inherit" {
		return rawEntry{}, errors.New("bare 'inherit' is not supported; use 'inherit-parent', 'auto', or omit the role line")
	}
	if !slices.Contains(Aliases, model) {
		if err := checkSafeLine(model, label); err != nil {
			return rawEntry{}, err
		}
		if !modelIDRe.MatchString(model) {
			return rawEntry{}, fmt.Errorf("invalid model identifier in %s", label)
		}
	}
	if effort != "" && !slices.Contains(Efforts, effort) {
		return rawEntry{}, fmt.Errorf("invalid effort '%s' (expected one of %s)", effort, strings.Join(Efforts, ", "))
	}
	return rawEntry{model: model, effort: effort}, nil
}

func parseOMPTable(lines []string) (map[string]string, error) {
	var tableLines []string
	for _, line := range lines {
		if err := checkSafeLine(line, "OMP agent bindings"); err != nil {
			return nil, err
		}
		if strings.HasPrefix(line, "|") {
			if len(line) < 2 || !strings.HasSuffix(line, "|") {
				return nil, errors.New("malformed OMP agent bindings table row")
			}
			tableLines = append(tableLines, line)
		} else if strings.Contains(line, "|") {
			return nil, errors.New("malformed OMP agent bindings line")
		}
	}
	if len(tableLines) < 3 {
		return nil, errors.New("OMP agent bindings section requires a Markdown table with at least one row")
	}

	rawHeader := strings.Split(tableLines[0][1:len(tableLines[0])-1], "|")
	header := make([]string, len(rawHeader))
	for i, c := range rawHeader {
		header[i] = strings.ToLower(strings.TrimSpace(c))
	}
	rawSep := strings.Split(tableLines[1][1:len(tableLines[1])-1], "|")
	sep := make([]string, len(rawSep))
	for i, c := range rawSep {
		sep[i] = strings.TrimSpace(c)
	}
	if (len(header) != 2 && len(header) != 3) || header[0] != "model and effort" || header[1] != "agent" {
		return nil, errors.New("OMP agent bindings header must start with '| Model and effort | Agent |'")
	}
	if len(sep) != len(header) {
		return nil, errors.New("malformed OMP agent bindings separator row")
	}
	for _, c := range sep {
		if !tableSepRe.MatchString(c) {
			return nil, errors.New("malformed OMP agent bindings separator row")
		}
	}

	ompBindings := make(map[string]string)
	for _, row := range tableLines[2:] {
		rawCells := strings.Split(row[1:len(row)-1], "|")
		cells := make([]string, len(rawCells))
		for i, c := range rawCells {
			cells[i] = strings.TrimSpace(c)
		}
		if len(cells) != len(header) || cells[0] == "" || cells[1] == "" {
			return nil, errors.New("OMP agent bindings rows require non-empty Model and Agent cells")
		}
		parsedSpec, err := parseEntry(cells[0], "OMP model spec")
		if err != nil {
			return nil, err
		}
		if slices.Contains(Aliases, parsedSpec.model) {
			return nil, errors.New("OMP agent bindings cannot map inherit-parent/auto aliases")
		}
		specKey := parsedSpec.model
		if parsedSpec.effort != "" {
			specKey = parsedSpec.model + " @" + parsedSpec.effort
		}
		if _, dup := ompBindings[specKey]; dup {
			return nil, fmt.Errorf("duplicate OMP agent binding for '%s'", specKey)
		}
		rawAgent := cells[1]
		switch {
		case rawAgent == "task" || taskAgentRe.MatchString(rawAgent):
			ompBindings[specKey] = "task"
		case agentIDRe.MatchString(rawAgent):
			ompBindings[specKey] = rawAgent
		default:
			return nil, errors.New("invalid OMP agent name")
		}
	}
	return ompBindings, nil
}

func isExcludeBoundary(b byte) bool {
	return b == '/' || b == ':' || b == '-'
}

func matchesExclude(model, fragment string) bool {
	lowModel := strings.ToLower(model)
	lowFrag := strings.ToLower(fragment)
	if lowFrag == "" {
		return false
	}
	for offset := 0; offset <= len(lowModel)-len(lowFrag); {
		idx := strings.Index(lowModel[offset:], lowFrag)
		if idx < 0 {
			return false
		}
		pos := offset + idx
		end := pos + len(lowFrag)
		leftOK := pos == 0 || isExcludeBoundary(lowModel[pos-1])
		rightOK := end == len(lowModel) || isExcludeBoundary(lowModel[end])
		if leftOK && rightOK {
			return true
		}
		offset = pos + 1
	}
	return false
}

func ParseModels(source string) (ParsedModels, error) {
	var lines []string
	for _, raw := range splitLines(source) {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) < 2 || lines[0] != Header {
		return ParsedModels{}, errors.New(Shape)
	}

	var mainLines, ompLines []string
	inOMP := false
	for _, line := range lines[1:] {
		if line == OMPHeading {
			if inOMP {
				return ParsedModels{}, errors.New("duplicate OMP agent bindings section")
			}
			inOMP = true
			continue
		}
		if strings.HasPrefix(line, "#") {
			return ParsedModels{}, errors.New("unexpected heading in ssot-models.md")
		}
		if inOMP {
			ompLines = append(ompLines, line)
		} else {
			mainLines = append(mainLines, line)
		}
	}

	seenDirective := false
	seenSettings := make(map[string]bool)
	defaultEffort := "session"
	sessionHook := "on"
	excludes := []string{}
	rawRoles := make(map[string][]rawEntry)
	ignoredRows := []string{}

	for _, line := range mainLines {
		if err := checkSafeLine(line, "ssot-models.md"); err != nil {
			return ParsedModels{}, err
		}
		m := keyLineRe.FindStringSubmatch(line)
		if m == nil {
			if !seenDirective && !strings.HasPrefix(line, "|") && !strings.Contains(line, ";") && !strings.HasPrefix(line, "`") {
				continue
			}
			return ParsedModels{}, errors.New(Shape)
		}
		seenDirective = true
		rawKey := strings.TrimSpace(m[1])
		rawVal := strings.TrimSpace(m[2])
		if rawVal == "" {
			return ParsedModels{}, fmt.Errorf("empty value for '%s'", rawKey)
		}

		normKey := strings.Join(strings.Fields(strings.ToLower(rawKey)), " ")
		if slices.Contains(Settings, normKey) {
			if seenSettings[normKey] {
				return ParsedModels{}, fmt.Errorf("duplicate setting: %s", normKey)
			}
			seenSettings[normKey] = true
			switch normKey {
			case "default effort":
				if rawVal != "session" && !slices.Contains(Efforts, rawVal) {
					return ParsedModels{}, errors.New("default effort must be 'session' or one of " + strings.Join(Efforts, ", "))
				}
				defaultEffort = rawVal
			case "session hook":
				if rawVal != "on" && rawVal != "off" {
					return ParsedModels{}, errors.New("session hook must be 'on' or 'off'")
				}
				sessionHook = rawVal
			case "review excludes":
				parts := strings.Split(rawVal, ",")
				items := make([]string, 0, len(parts))
				for _, part := range parts {
					item := strings.TrimSpace(part)
					if item == "" || !excludeRe.MatchString(item) {
						return ParsedModels{}, errors.New("review excludes must be comma-separated model fragments")
					}
					items = append(items, item)
				}
				seenLower := make(map[string]bool, len(items))
				for _, item := range items {
					low := strings.ToLower(item)
					if seenLower[low] {
						return ParsedModels{}, errors.New("duplicate review exclude")
					}
					seenLower[low] = true
				}
				excludes = items
			}
			continue
		}

		keyParts := strings.Split(rawKey, ",")
		roleNames := make([]string, 0, len(keyParts))
		for _, part := range keyParts {
			name := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(part))), " ")
			if name == "" || !roleNameRe.MatchString(name) {
				return ParsedModels{}, fmt.Errorf("invalid role name: %s", rawKey)
			}
			roleNames = append(roleNames, name)
		}

		valParts := strings.Split(rawVal, ",")
		rawEntries := make([]string, 0, len(valParts))
		for _, part := range valParts {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				return ParsedModels{}, fmt.Errorf("empty model entry in '%s'", rawKey)
			}
			rawEntries = append(rawEntries, trimmed)
		}
		entries := make([]rawEntry, 0, len(rawEntries))
		for _, part := range rawEntries {
			entry, err := parseEntry(part, rawKey)
			if err != nil {
				return ParsedModels{}, err
			}
			entries = append(entries, entry)
		}

		for _, role := range roleNames {
			if !slices.Contains(Roles, role) {
				if !slices.Contains(ignoredRows, role) {
					ignoredRows = append(ignoredRows, role)
				}
				continue
			}
			if _, exists := rawRoles[role]; exists {
				return ParsedModels{}, errors.New("duplicate model binding: " + role)
			}
			if len(entries) > 1 && !slices.Contains(MultiRoles, role) {
				return ParsedModels{}, fmt.Errorf("role '%s' accepts only one model", role)
			}
			var seenReal []rawEntry
			for _, entry := range entries {
				if !slices.Contains(Aliases, entry.model) {
					if slices.Contains(seenReal, entry) {
						return ParsedModels{}, errors.New("duplicate model binding: " + role)
					}
					seenReal = append(seenReal, entry)
				}
			}
			rawRoles[role] = entries
		}
	}

	if !seenDirective {
		return ParsedModels{}, errors.New(Shape)
	}

	ompBindings := map[string]string{}
	if inOMP {
		var err error
		ompBindings, err = parseOMPTable(ompLines)
		if err != nil {
			return ParsedModels{}, err
		}
	}

	for _, entry := range rawRoles["review"] {
		if slices.Contains(Aliases, entry.model) {
			continue
		}
		for _, item := range excludes {
			if matchesExclude(entry.model, item) {
				return ParsedModels{}, errors.New("review model matches excluded fragment: " + item)
			}
		}
	}

	bindings := make(map[string]any, len(rawRoles))
	for role, entries := range rawRoles {
		resolved := make([]Binding, 0, len(entries))
		for _, entry := range entries {
			eff := entry.effort
			if eff == "" && defaultEffort != "session" {
				eff = defaultEffort
			}
			item := Binding{
				Model:  entry.model,
				Effort: eff,
			}
			if len(ompBindings) > 0 && !slices.Contains(Aliases, entry.model) {
				var agent string
				if eff != "" {
					agent = ompBindings[entry.model+" @"+eff]
				}
				if agent == "" {
					agent = ompBindings[entry.model]
				}
				if agent != "" && agent != "task" {
					item.Agent = agent
				}
			}
			resolved = append(resolved, item)
		}
		if slices.Contains(MultiRoles, role) {
			bindings[role] = resolved
		} else {
			bindings[role] = resolved[0]
		}
	}

	return ParsedModels{
		Bindings:         bindings,
		DefaultEffort:    defaultEffort,
		IgnoredRows:      ignoredRows,
		OMPAgentBindings: ompBindings,
		ReviewExcludes:   excludes,
		SessionHook:      sessionHook,
	}, nil
}
