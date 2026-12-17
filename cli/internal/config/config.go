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

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

const ConfigRelPath = "docs/.ssot.json"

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

var DefaultDesignSourceSuffixes = []string{
	".css",
	".scss",
	".ts",
	".tsx",
	".js",
	".jsx",
	".svelte",
	".vue",
}

var (
	allowedDesignSurfaceKeys = map[string]struct{}{
		"css_paths":          {},
		"color_var_map":      {},
		"radius_var_map":     {},
		"source_roots":       {},
		"source_suffixes":    {},
		"token_source_files": {},
	}
	cssCustomPropRe  = regexp.MustCompile(`^--[A-Za-z0-9_-]+$`)
	legacyLedgerIDRe = regexp.MustCompile(`\A[a-z][a-z0-9-]*/(?:FT|PBT)-` + pyre.DigitClass + `{2}\z`)
)

type DesignSurfaceConfig struct {
	CSSPaths         []string
	ColorVarMap      map[string]string
	RadiusVarMap     map[string]string
	SourceRoots      []string
	SourceSuffixes   []string
	TokenSourceFiles map[string]struct{}
}

type Config struct {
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
	GitLabIssueStatusLabels  map[string][]string
	LegacyContractRoot       string
	DesignSurfaces           map[string]DesignSurfaceConfig
	DesignSurfacesOrder      []string
	LegacyUnclaimedAllowlist map[string]struct{}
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
		DesignSurfaces:         map[string]DesignSurfaceConfig{},
		DesignSurfacesOrder:    []string{},
	}
}

func Load(repoRoot string) (Config, error) {
	cfgPath := filepath.Join(repoRoot, filepath.FromSlash(ConfigRelPath))
	info, err := os.Stat(cfgPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, fmt.Errorf("%s: %w", cfgPath, err)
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
	if v, ok := raw["gitlab_issue_status_labels"]; ok {
		labels, err := parseIssueStatusLabels(v, cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.GitLabIssueStatusLabels = labels
	}

	if v, ok := raw["legacy_contract_root"]; ok {
		value, isString := unmarshalJSONString(v)
		root := strings.TrimSpace(value)
		if !isString || !strings.HasPrefix(root, "docs/") || root == "docs/contracts" || strings.HasPrefix(root, "docs/contracts/") || root != path.Clean(root) || strings.ContainsAny(root, "\\\x00\r\n") {
			return Config{}, &ValidationError{Msg: fmt.Sprintf("%s: 'legacy_contract_root' must be a normalized path under docs/ outside docs/contracts", cfgPath)}
		}
		cfg.LegacyContractRoot = root
	}

	if v, ok := raw["design_surfaces"]; ok {
		surfaces, order, err := parseDesignSurfaces(v, cfgPath)
		if err != nil {
			return Config{}, err
		}
		cfg.DesignSurfaces = surfaces
		cfg.DesignSurfacesOrder = order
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

func parseIssueStatusLabels(raw json.RawMessage, cfgPath string) (map[string][]string, error) {
	const key = "gitlab_issue_status_labels"
	entries, isObject, err := decodeJSONObject(raw)
	if err != nil || !isObject {
		return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' must be a JSON object", cfgPath, key)}
	}
	labels := make(map[string][]string, len(entries))
	states := make(map[string]string)
	for _, entry := range entries {
		if entry.Key != "blocked" && entry.Key != "running" {
			return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' has unknown state %s", cfgPath, key, pyQuote(entry.Key))}
		}
		items, err := validateNonEmptyStrList(entry.Val, key+"."+entry.Key, cfgPath)
		if err != nil {
			return nil, err
		}
		labels[entry.Key] = uniqueOrdered(items)
		for _, label := range labels[entry.Key] {
			if state, exists := states[label]; exists {
				return nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' label %s maps to both %s and %s", cfgPath, key, pyQuote(label), state, entry.Key)}
			}
			states[label] = entry.Key
		}
	}
	return labels, nil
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

func parseDesignSurfaces(raw json.RawMessage, cfgPath string) (map[string]DesignSurfaceConfig, []string, error) {
	entries, isObj, err := decodeJSONObject(raw)
	if err != nil {
		return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
	}
	if !isObj {
		return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces' must be a JSON object", cfgPath)}
	}

	surfaces := make(map[string]DesignSurfaceConfig, len(entries))
	order := make([]string, 0, len(entries))
	for _, surfaceKV := range entries {
		surfaceKey := surfaceKV.Key
		if strings.TrimSpace(surfaceKey) == "" {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces' keys must be non-empty strings", cfgPath)}
		}
		rel, err := normalizeRepoRel(surfaceKey, "design_surfaces", cfgPath)
		if err != nil {
			return nil, nil, err
		}
		if rel != "DESIGN.md" && !strings.HasSuffix(rel, "/DESIGN.md") {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces' key %s must end with 'DESIGN.md'", cfgPath, pyQuote(surfaceKey))}
		}
		if _, dup := surfaces[rel]; dup {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: duplicate normalized 'design_surfaces' key %s", cfgPath, pyQuote(rel))}
		}

		fields, isEntryObj, err := decodeJSONObject(surfaceKV.Val)
		if err != nil {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
		}
		if !isEntryObj {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s]' must be a JSON object", cfgPath, pyQuote(rel))}
		}

		fieldMap := make(map[string]json.RawMessage, len(fields))
		var unknown []string
		for _, f := range fields {
			fieldMap[f.Key] = f.Val
			if _, ok := allowedDesignSurfaceKeys[f.Key]; !ok {
				unknown = append(unknown, f.Key)
			}
		}
		if len(unknown) > 0 {
			slices.Sort(unknown)
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s]' has unknown keys: %s", cfgPath, pyQuote(rel), pyListQuote(unknown))}
		}

		rawCSS, hasCSS := fieldMap["css_paths"]
		if !hasCSS {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s].css_paths' is required", cfgPath, pyQuote(rel))}
		}
		cssLabel := fmt.Sprintf("design_surfaces[%s].css_paths", pyQuote(rel))
		cssList, err := validateNonEmptyStrList(rawCSS, cssLabel, cfgPath)
		if err != nil {
			return nil, nil, err
		}
		if len(cssList) == 0 {
			return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' must not be empty", cfgPath, cssLabel)}
		}
		cssPaths, err := normalizeUniqueRelList(cssList, cssLabel, cfgPath)
		if err != nil {
			return nil, nil, err
		}

		colorVarMap := make(map[string]string)
		if rawColors, ok := fieldMap["color_var_map"]; ok {
			colorEntries, isMap, err := decodeJSONObject(rawColors)
			if err != nil {
				return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
			}
			if !isMap {
				return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s].color_var_map' must be a JSON object", cfgPath, pyQuote(rel))}
			}
			for _, ck := range colorEntries {
				if strings.TrimSpace(ck.Key) == "" {
					return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s].color_var_map' keys must be non-empty strings", cfgPath, pyQuote(rel))}
				}
				val, ok := unmarshalJSONString(ck.Val)
				if !ok || !cssCustomPropRe.MatchString(strings.TrimSpace(val)) {
					return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s].color_var_map[%s]' must be a CSS custom property (--name)", cfgPath, pyQuote(rel), pyQuote(ck.Key))}
				}
				colorVarMap[strings.TrimSpace(ck.Key)] = strings.TrimSpace(val)
			}
		}

		radiusVarMap := make(map[string]string)
		if rawRadii, ok := fieldMap["radius_var_map"]; ok {
			radiusEntries, isMap, err := decodeJSONObject(rawRadii)
			if err != nil {
				return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: invalid JSON: %v", cfgPath, err)}
			}
			if !isMap {
				return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s].radius_var_map' must be a JSON object", cfgPath, pyQuote(rel))}
			}
			for _, rk := range radiusEntries {
				val, ok := unmarshalJSONString(rk.Val)
				if strings.TrimSpace(rk.Key) == "" || !ok || strings.TrimSpace(val) == "" {
					return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: 'design_surfaces[%s].radius_var_map' entries must be non-empty strings", cfgPath, pyQuote(rel))}
				}
				radiusVarMap[strings.TrimSpace(rk.Key)] = strings.TrimSpace(val)
			}
		}

		var sourceRoots []string
		if rawRoots, ok := fieldMap["source_roots"]; ok {
			rootsLabel := fmt.Sprintf("design_surfaces[%s].source_roots", pyQuote(rel))
			rootsList, err := validateNonEmptyStrList(rawRoots, rootsLabel, cfgPath)
			if err != nil {
				return nil, nil, err
			}
			sourceRoots, err = normalizeUniqueRelList(rootsList, rootsLabel, cfgPath)
			if err != nil {
				return nil, nil, err
			}
		}

		sourceSuffixes := slices.Clone(DefaultDesignSourceSuffixes)
		if rawSuffixes, ok := fieldMap["source_suffixes"]; ok {
			suffixLabel := fmt.Sprintf("design_surfaces[%s].source_suffixes", pyQuote(rel))
			suffixList, err := validateNonEmptyStrList(rawSuffixes, suffixLabel, cfgPath)
			if err != nil {
				return nil, nil, err
			}
			if len(suffixList) == 0 {
				return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' must be a non-empty list of '.ext' suffixes", cfgPath, suffixLabel)}
			}
			seen := make(map[string]struct{}, len(suffixList))
			dedup := make([]string, 0, len(suffixList))
			for _, s := range suffixList {
				if !strings.HasPrefix(s, ".") || len(s) < 2 {
					return nil, nil, &ValidationError{Msg: fmt.Sprintf("%s: '%s' must be a non-empty list of '.ext' suffixes", cfgPath, suffixLabel)}
				}
				if _, dup := seen[s]; dup {
					continue
				}
				seen[s] = struct{}{}
				dedup = append(dedup, s)
			}
			sourceSuffixes = dedup
		}

		tokenFiles := make(map[string]struct{}, len(cssPaths))
		for _, p := range cssPaths {
			tokenFiles[p] = struct{}{}
		}
		if rawTokens, ok := fieldMap["token_source_files"]; ok {
			tokLabel := fmt.Sprintf("design_surfaces[%s].token_source_files", pyQuote(rel))
			tokList, err := validateNonEmptyStrList(rawTokens, tokLabel, cfgPath)
			if err != nil {
				return nil, nil, err
			}
			for _, item := range tokList {
				norm, err := normalizeRepoRel(item, tokLabel, cfgPath)
				if err != nil {
					return nil, nil, err
				}
				tokenFiles[norm] = struct{}{}
			}
		}

		surfaces[rel] = DesignSurfaceConfig{
			CSSPaths:         cssPaths,
			ColorVarMap:      colorVarMap,
			RadiusVarMap:     radiusVarMap,
			SourceRoots:      sourceRoots,
			SourceSuffixes:   sourceSuffixes,
			TokenSourceFiles: tokenFiles,
		}
		order = append(order, rel)
	}
	return surfaces, order, nil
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

func normalizeRepoRel(value, label, cfgPath string) (string, error) {
	cleaned := strings.TrimSpace(value)
	for strings.HasPrefix(cleaned, "./") {
		cleaned = cleaned[2:]
	}
	cleaned = strings.Trim(cleaned, "/")
	if cleaned == "" || slices.Contains(strings.Split(cleaned, "/"), "..") {
		return "", &ValidationError{Msg: fmt.Sprintf("%s: '%s' must be a normalized repo-relative path, got %s", cfgPath, label, pyQuote(value))}
	}
	return cleaned, nil
}

func normalizeUniqueRelList(items []string, label, cfgPath string) ([]string, error) {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		norm, err := normalizeRepoRel(item, label, cfgPath)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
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

func pyListQuote(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = pyQuote(item)
	}
	return "[" + strings.Join(parts, ", ") + "]"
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
