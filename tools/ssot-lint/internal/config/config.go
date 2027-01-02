package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

const (
	ConfigRelPath       = ".ssot-lint.json"
	LegacyConfigRelPath = "docs/.ssot.json"
)

var DefaultProductRoots = []string{
	"apps/",
	"services/",
	"pkg/",
	"api/",
	"src/",
	"cmd/",
	"internal/",
}

var DefaultSourceRoots = []string{
	"apps",
	"services",
	"pkg",
	"src",
	"cmd",
	"internal",
	"lib",
	"api",
	"tools",
	"gen",
}

var DefaultScanRoots = []string{
	"apps",
	"services",
	"pkg",
	"src",
	"cmd",
	"internal",
	"lib",
	"api",
	"tools",
	"deploy",
	"tests",
	"e2e",
}

var DefaultSharedPrefixes = []string{
	"pkg/**",
	"gen/**",
	"tools/**",
	"deploy/**",
	"tests/**",
	"e2e/**",
}

var (
	legacyLedgerIDRe = regexp.MustCompile(`\A[a-z][a-z0-9-]*/(?:FT|PBT)-` + pyre.DigitClass + `{2}\z`)
)

type Config struct {
	ConfigPath               string
	ProductRoots             []string
	HasProductRoots          bool
	NonProductionRoots       []string
	UnownedExemptRoots       map[string]string
	UnownedPending           map[string]string
	UnownedPendingOrder      []string
	SourceRoots              []string
	ParsedAnchorMarkers      map[string]struct{}
	ScanRoots                []string
	SharedPrefixes           []string
	E2EProtoServiceMap       map[string]string
	E2ERuntimePeerPatterns   map[string]string
	E2EHarnessRuntimes       []string
	LegacyContractRoot       string
	LegacyUnclaimedAllowlist map[string]struct{}
	// HighRiskPaths is an optional list of repo-relative globs or path prefixes.
	// Consumers (truth-mode / ctl) treat matching dirty paths as forced escalation.
	// ssot-lint itself only parses and validates this frozen config field.
	HighRiskPaths []string
}

type ValidationError struct {
	Msg string
}

func (e *ValidationError) Error() string {
	return e.Msg
}

type jsonKV struct {
	Key string
	Val json.RawMessage
}

func Default() Config {
	return Config{
		ConfigPath:             ConfigRelPath,
		ProductRoots:           slices.Clone(DefaultProductRoots),
		NonProductionRoots:     []string{},
		UnownedExemptRoots:     map[string]string{},
		UnownedPending:         map[string]string{},
		UnownedPendingOrder:    []string{},
		SourceRoots:            slices.Clone(DefaultSourceRoots),
		ScanRoots:              slices.Clone(DefaultScanRoots),
		SharedPrefixes:         slices.Clone(DefaultSharedPrefixes),
		E2EProtoServiceMap:     map[string]string{},
		E2ERuntimePeerPatterns: map[string]string{},
	}
}

func resolveConfigPath(repoRoot string) (string, string, os.FileInfo, bool, error) {
	primary := filepath.Join(repoRoot, filepath.FromSlash(ConfigRelPath))
	info, err := os.Stat(primary)
	if err == nil {
		return primary, ConfigRelPath, info, true, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", "", nil, false, fmt.Errorf("%s: %w", primary, err)
	}
	legacy := filepath.Join(repoRoot, filepath.FromSlash(LegacyConfigRelPath))
	info, err = os.Stat(legacy)
	if err == nil {
		return legacy, LegacyConfigRelPath, info, true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return "", "", nil, false, nil
	}
	return "", "", nil, false, fmt.Errorf("%s: %w", legacy, err)
}

func Load(repoRoot string) (Config, error) {
	cfgPath, relPath, info, found, err := resolveConfigPath(repoRoot)
	if err != nil {
		return Config{}, err
	}
	if !found {
		return Default(), nil
	}
	if info.IsDir() {
		return Config{}, fmt.Errorf("%s: expected file, got directory", cfgPath)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", cfgPath, err)
	}

	if !utf8.Valid(data) {
		return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: invalid UTF-8 byte sequence", cfgPath)}
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var probe any
	if err := dec.Decode(&probe); err != nil {
		return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: unexpected trailing data", cfgPath)}
	}
	entries, isObj, err := decodeJSONObject(data)
	if err != nil {
		return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
	}
	if !isObj {
		return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: top-level JSON value must be an object", cfgPath)}
	}

	raw := make(map[string]json.RawMessage, len(entries))
	for _, kv := range entries {
		raw[kv.Key] = kv.Val
	}

	cfg := Default()
	cfg.ConfigPath = relPath

	if v, ok := raw["product_roots"]; ok {
		roots, err := parseRootList(v, "product_roots", cfgPath, true)
		if err != nil {
			return Config{}, err
		}
		cfg.ProductRoots = roots
		cfg.HasProductRoots = true
	}

	if v, ok := raw["non_production_roots"]; ok {
		roots, err := parseRootList(v, "non_production_roots", cfgPath, false)
		if err != nil {
			return Config{}, err
		}
		cfg.NonProductionRoots = roots
	}

	if v, ok := raw["unowned_exempt_roots"]; ok {
		m, _, err := parseStringMap(v, "unowned_exempt_roots", cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.UnownedExemptRoots = m
	}

	if v, ok := raw["unowned_pending"]; ok {
		m, order, err := parseStringMap(v, "unowned_pending", cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.UnownedPending = m
		cfg.UnownedPendingOrder = order
	}

	if v, ok := raw["source_roots"]; ok {
		roots, err := parseRootList(v, "source_roots", cfgPath, false)
		if err != nil {
			return Config{}, err
		}
		cfg.SourceRoots = roots
	}

	if v, ok := raw["parsed_anchor_markers"]; ok {
		items, err := validateNonEmptyStrList(v, "parsed_anchor_markers", cfgPath)
		if err != nil {
			return Config{}, err
		}
		markers := make(map[string]struct{}, len(items))
		for _, item := range items {
			markers[item] = struct{}{}
		}
		cfg.ParsedAnchorMarkers = markers
	}

	if v, ok := raw["scan_roots"]; ok {
		roots, err := parseRootList(v, "scan_roots", cfgPath, false)
		if err != nil {
			return Config{}, err
		}
		cfg.ScanRoots = roots
	}

	if v, ok := raw["shared_prefixes"]; ok {
		items, err := validateNonEmptyStrList(v, "shared_prefixes", cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.SharedPrefixes = uniqueOrdered(items)
	}

	if v, ok := raw["e2e_proto_service_map"]; ok {
		m, _, err := parseStringMap(v, "e2e_proto_service_map", cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.E2EProtoServiceMap = m
	}

	if v, ok := raw["e2e_runtime_peer_patterns"]; ok {
		m, order, err := parseStringMap(v, "e2e_runtime_peer_patterns", cfgPath)
		if err != nil {
			return Config{}, err
		}
		for _, runtimeName := range order {
			pattern := m[runtimeName]
			if _, err := pyre.Compile(pattern); err != nil {
				return Config{}, &ValidationError{
					Msg: fmt.Sprintf("%s: 'e2e_runtime_peer_patterns[%s]' invalid regex: %v", cfgPath, pyQuote(runtimeName), err),
				}
			}
		}
		cfg.E2ERuntimePeerPatterns = m
	}

	if v, ok := raw["e2e_harness_runtimes"]; ok {
		runtimes, err := validateNonEmptyStrList(v, "e2e_harness_runtimes", cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.E2EHarnessRuntimes = uniqueOrdered(runtimes)
	}

	if v, ok := raw["legacy_contract_root"]; ok {
		value, isString := unmarshalJSONString(v)
		root := strings.TrimSpace(value)
		if !isString || !strings.HasPrefix(root, "docs/") || root == "docs/contracts" || strings.HasPrefix(root, "docs/contracts/") || root != path.Clean(root) || strings.ContainsAny(root, "\\\x00\r\n") {
			return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: 'legacy_contract_root' must be a normalized path under docs/ outside docs/contracts", cfgPath)}
		}
		cfg.LegacyContractRoot = root
	}

	if v, ok := raw["legacy_unclaimed_allowlist"]; ok {
		const key = "legacy_unclaimed_allowlist"
		items, err := validateNonEmptyStrList(v, key, cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.LegacyUnclaimedAllowlist = make(map[string]struct{}, len(items))
		for _, id := range items {
			if !legacyLedgerIDRe.MatchString(id) {
				return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: '%s' entry %q must be a qualified FT/PBT ID", cfgPath, key, id)}
			}
			cfg.LegacyUnclaimedAllowlist[id] = struct{}{}
		}
	}

	if v, ok := raw["high_risk_paths"]; ok {
		items, err := validateNonEmptyStrList(v, "high_risk_paths", cfgPath)
		if err != nil {
			return Config{}, err
		}
		normalized := make([]string, 0, len(items))
		seen := make(map[string]struct{}, len(items))
		for i, item := range items {
			entry := strings.TrimSpace(item)
			if entry == "" {
				return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: 'high_risk_paths[%d]' must be a non-empty string", cfgPath, i)}
			}
			if filepath.IsAbs(entry) || strings.HasPrefix(entry, "/") {
				return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: 'high_risk_paths[%d]' must be repo-relative (got %s)", cfgPath, i, pyQuote(entry))}
			}
			for _, component := range strings.FieldsFunc(entry, func(r rune) bool { return r == '/' || r == '\\' }) {
				if component == ".." {
					return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: 'high_risk_paths[%d]' must not contain '..' path components", cfgPath, i)}
				}
			}
			if strings.ContainsAny(entry, "\x00\r\n") {
				return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: 'high_risk_paths[%d]' must not contain control characters", cfgPath, i)}
			}
			if _, dup := seen[entry]; dup {
				continue
			}
			seen[entry] = struct{}{}
			normalized = append(normalized, entry)
		}
		cfg.HighRiskPaths = normalized
	}

	return cfg, nil
}

func decodeJSONObject(data []byte) ([]jsonKV, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, false, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, false, nil
	}
	var out []jsonKV
	idx := make(map[string]int)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, false, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, false, fmt.Errorf("expected object key")
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, false, err
		}
		if pos, exists := idx[key]; exists {
			out[pos].Val = val
		} else {
			idx[key] = len(out)
			out = append(out, jsonKV{Key: key, Val: val})
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, false, err
	}
	return out, true, nil
}

func unmarshalJSONString(raw json.RawMessage) (string, bool) {
	var val any
	if err := json.Unmarshal(raw, &val); err != nil {
		return "", false
	}
	s, ok := val.(string)
	return s, ok
}

func validateNonEmptyStrList(raw json.RawMessage, key, cfgPath string) ([]string, error) {
	var elems []json.RawMessage
	if err := json.Unmarshal(raw, &elems); err != nil || elems == nil {
		return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' must be a JSON array of strings", cfgPath, key)}
	}
	out := make([]string, 0, len(elems))
	for i, elem := range elems {
		s, ok := unmarshalJSONString(elem)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s[%d]' must be a non-empty string", cfgPath, key, i)}
		}
		out = append(out, strings.TrimSpace(s))
	}
	return out, nil
}

func parseRootList(raw json.RawMessage, key, cfgPath string, trailingSlash bool) ([]string, error) {
	items, err := validateNonEmptyStrList(raw, key, cfgPath)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, entry := range items {
		cleaned := strings.Trim(entry, "/")
		if cleaned == "" {
			return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' entry %s must not be empty", cfgPath, key, pyQuote(entry))}
		}
		if key == "scan_roots" {
			if filepath.IsAbs(entry) || strings.HasPrefix(entry, "/") {
				return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' entry %s must be repo-relative", cfgPath, key, pyQuote(entry))}
			}
			for _, component := range strings.FieldsFunc(entry, func(r rune) bool { return r == '/' || r == '\\' }) {
				if component == ".." {
					return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' entry %s must not contain '..' path components", cfgPath, key, pyQuote(entry))}
				}
			}
		}
		if trailingSlash {
			cleaned += "/"
		}
		if _, dup := seen[cleaned]; dup {
			continue
		}
		seen[cleaned] = struct{}{}
		out = append(out, cleaned)
	}
	return out, nil
}

func parseStringMap(raw json.RawMessage, key, cfgPath string) (map[string]string, []string, error) {
	entries, isObj, err := decodeJSONObject(raw)
	if err != nil {
		return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
	}
	if !isObj {
		return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' must be a JSON object mapping strings to strings", cfgPath, key)}
	}
	out := make(map[string]string, len(entries))
	order := make([]string, 0, len(entries))
	for _, kv := range entries {
		if strings.TrimSpace(kv.Key) == "" {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' keys must be non-empty strings", cfgPath, key)}
		}
		s, ok := unmarshalJSONString(kv.Val)
		if !ok {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s[%s]' must be a string", cfgPath, key, pyQuote(kv.Key))}
		}
		normalized := strings.Trim(strings.TrimSpace(kv.Key), "/")
		if normalized == "" {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' key %s must not be empty after stripping '/'", cfgPath, key, pyQuote(kv.Key))}
		}
		if _, exists := out[normalized]; !exists {
			order = append(order, normalized)
		}
		out[normalized] = s
	}
	return out, order, nil
}

func uniqueOrdered(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func pyQuote(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte(quote)
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r == rune(quote) {
				b.WriteByte('\\')
				b.WriteByte(quote)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte(quote)
	return b.String()
}

func DiscoverRepoRoot(start string) (string, error) {
	base := start
	if base == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve working directory: %w", err)
		}
		base = wd
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", base, err)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}

	cwd := abs
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		cwd = filepath.Dir(abs)
	}

	out, err := exec.Command("git", "-C", cwd, "rev-parse", "--show-toplevel").Output()
	if err == nil {
		top := strings.TrimSpace(string(out))
		if top != "" {
			if resolved, rerr := filepath.EvalSymlinks(top); rerr == nil {
				return resolved, nil
			}
			if topAbs, aerr := filepath.Abs(top); aerr == nil {
				return topAbs, nil
			}
		}
	}
	return abs, nil
}

// PathMatchesHighRisk reports whether relPath matches any configured high_risk_paths
// entry. Entries may be exact prefixes (with optional trailing '/') or simple '**' globs
// limited to a single trailing '/**' or embedded '*' segments via path.Match semantics
// after normalizing '**' to '*'.
func PathMatchesHighRisk(relPath string, patterns []string) bool {
	rel := path.Clean("/" + strings.TrimPrefix(filepath.ToSlash(relPath), "/"))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "." {
		rel = ""
	}
	for _, raw := range patterns {
		pat := filepath.ToSlash(strings.TrimSpace(raw))
		if pat == "" {
			continue
		}
		if strings.HasSuffix(pat, "/**") {
			prefix := strings.TrimSuffix(pat, "/**")
			if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
				return true
			}
			continue
		}
		if strings.HasSuffix(pat, "/") {
			prefix := strings.TrimSuffix(pat, "/")
			if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
				return true
			}
			continue
		}
		if !strings.ContainsAny(pat, "*?[") {
			if rel == pat || strings.HasPrefix(rel, pat+"/") {
				return true
			}
			continue
		}
		matched, err := path.Match(strings.ReplaceAll(pat, "**", "*"), rel)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func ResolveRepo(repoFlag string) (string, error) {
	if strings.TrimSpace(repoFlag) == "" {
		return DiscoverRepoRoot("")
	}
	abs, err := filepath.Abs(repoFlag)
	if err != nil {
		return "", fmt.Errorf("invalid --repo %q: %w", repoFlag, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("invalid --repo %q: %w", repoFlag, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("invalid --repo %q: not a directory", repoFlag)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}
