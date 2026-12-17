package setup

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tomlKeyPattern = `(?:[A-Za-z0-9_-]+|"(?:\\.|[^"\\])*"|'[^']*')`
	tomlTableRe    = regexp.MustCompile(`^\s*(?:\[` + tomlKeyPattern + `(?:\s*\.\s*` + tomlKeyPattern + `)*\]|\[\[` + tomlKeyPattern + `(?:\s*\.\s*` + tomlKeyPattern + `)*\]\])\s*(?:#.*)?$`)
	tomlFeaturesRe = regexp.MustCompile(`^\s*\[features\]\s*(?:#.*)?$`)
	tomlHookKeyRe  = regexp.MustCompile(`^\s*(?P<key>hooks|codex_hooks)\s*=\s*(?P<val>[^\s#]+)\s*(?:#.*)?$`)
	tomlHookAssign = regexp.MustCompile(`^\s*(?:hooks|codex_hooks)\s*=`)
)

func atomicWrite(path string, data []byte) (bool, error) {
	if isSymlink(path) {
		return false, fmt.Errorf("%s: symlinks are not supported", filepath.Base(path))
	}
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, data) {
		return false, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, ".ssot-*")
	if err != nil {
		return false, err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return false, err
	}
	return true, nil
}

func InspectCodexHooksFlag(configPath string) bool {
	if isSymlink(configPath) {
		return false
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return false
	}
	content, err := DecodeBytes(raw, filepath.Base(configPath))
	if err != nil {
		return false
	}

	inFeatures := false
	var hooksVal, legacyVal *bool
	multiline := ""
	for _, line := range splitLines(content) {
		codeLine := multiline == ""
		multiline = tomlMultilineState(line, multiline)
		if !codeLine {
			continue
		}
		stripped := strings.TrimSpace(line)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if strings.HasPrefix(stripped, "[") {
			inFeatures = tomlFeaturesRe.MatchString(line)
			continue
		}
		if inFeatures {
			m := tomlHookKeyRe.FindStringSubmatch(line)
			if m != nil {
				v := m[2] == "true"
				if m[1] == "hooks" {
					hooksVal = &v
				} else {
					legacyVal = &v
				}
			}
		}
	}
	if hooksVal != nil {
		return *hooksVal
	}
	return legacyVal != nil && *legacyVal
}

func RenderCodexConfigWithHooks(configPath string) (string, error) {
	if isSymlink(configPath) {
		return "", errors.New("config.toml: symlinks are not supported")
	}
	raw, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return "[features]\nhooks = true\ncodex_hooks = true\n", nil
	}
	if err != nil {
		return "", err
	}
	existing, err := DecodeBytes(raw, filepath.Base(configPath))
	if err != nil {
		return "", err
	}

	rawLines := splitLines(existing)
	hasFeatures := false
	multiline := ""
	for _, line := range rawLines {
		codeLine := multiline == ""
		multiline = tomlMultilineState(line, multiline)
		if !codeLine {
			continue
		}
		stripped := strings.TrimSpace(line)
		if strings.HasPrefix(stripped, "[") && !tomlTableRe.MatchString(line) {
			return "", errors.New("config.toml has malformed table header")
		}
		if tomlFeaturesRe.MatchString(line) {
			hasFeatures = true
		}
	}
	if !hasFeatures {
		prefix := strings.TrimRight(existing, "\n")
		if prefix != "" {
			return prefix + "\n\n[features]\nhooks = true\ncodex_hooks = true\n", nil
		}
		return "[features]\nhooks = true\ncodex_hooks = true\n", nil
	}

	out := make([]string, 0, len(rawLines)+2)
	inFeatures := false
	wroteFlags := false
	multiline = ""
	for _, line := range rawLines {
		codeLine := multiline == ""
		multiline = tomlMultilineState(line, multiline)
		if !codeLine {
			out = append(out, line)
			continue
		}
		stripped := strings.TrimSpace(line)
		if strings.HasPrefix(stripped, "[") && !strings.HasPrefix(stripped, "#") {
			if inFeatures && !wroteFlags {
				out = append(out, "hooks = true", "codex_hooks = true")
				wroteFlags = true
			}
			inFeatures = tomlFeaturesRe.MatchString(line)
			out = append(out, line)
			continue
		}
		if inFeatures && tomlHookAssign.MatchString(line) {
			if !wroteFlags {
				out = append(out, "hooks = true", "codex_hooks = true")
				wroteFlags = true
			}
			continue
		}
		out = append(out, line)
	}
	if inFeatures && !wroteFlags {
		out = append(out, "hooks = true", "codex_hooks = true")
	}
	return strings.Join(out, "\n") + "\n", nil
}

func tomlMultilineState(line, state string) string {
	if state != "" {
		if tomlDelimiterEnd(line, 0, state) >= 0 {
			return ""
		}
		return state
	}
	var quote byte
	for i := 0; i < len(line); i++ {
		if quote != 0 {
			if quote == '"' && line[i] == '\\' {
				i++
				continue
			}
			if line[i] == quote {
				quote = 0
			}
			continue
		}
		if line[i] == '#' {
			break
		}
		if strings.HasPrefix(line[i:], `"""`) || strings.HasPrefix(line[i:], `'''`) {
			delimiter := line[i : i+3]
			if tomlDelimiterEnd(line, i+3, delimiter) < 0 {
				return delimiter
			}
			i += 2
			continue
		}
		if line[i] == '"' || line[i] == '\'' {
			quote = line[i]
		}
	}
	return ""
}

func tomlDelimiterEnd(line string, start int, delimiter string) int {
	for i := start; i+3 <= len(line); i++ {
		if !strings.HasPrefix(line[i:], delimiter) {
			continue
		}
		if delimiter == `"""` {
			backslashes := 0
			for j := i - 1; j >= 0 && line[j] == '\\'; j-- {
				backslashes++
			}
			if backslashes%2 != 0 {
				continue
			}
		}
		return i
	}
	return -1
}
