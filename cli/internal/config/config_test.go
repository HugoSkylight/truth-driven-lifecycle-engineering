package config

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeSSOTConfig(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "docs", ".ssot.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDefaultsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(cfg.ProductRoots, DefaultProductRoots) {
		t.Fatalf("product_roots got %v, want %v", cfg.ProductRoots, DefaultProductRoots)
	}
	if cfg.HasProductRoots {
		t.Fatalf("expected HasProductRoots=false when missing")
	}
	if len(cfg.NonProductionRoots) != 0 || len(cfg.UnownedExemptRoots) != 0 || len(cfg.UnownedPending) != 0 {
		t.Fatalf("expected empty non-prod/exempt/pending defaults, got %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.SourceRoots, DefaultSourceRoots) {
		t.Fatalf("source_roots got %v, want %v", cfg.SourceRoots, DefaultSourceRoots)
	}
	if len(cfg.ParsedAnchorMarkers) != 0 {
		t.Fatalf("parsed_anchor_markers got %v", cfg.ParsedAnchorMarkers)
	}
	if !reflect.DeepEqual(cfg.ScanRoots, DefaultScanRoots) {
		t.Fatalf("scan_roots got %v, want %v", cfg.ScanRoots, DefaultScanRoots)
	}
	if !reflect.DeepEqual(cfg.SharedPrefixes, DefaultSharedPrefixes) {
		t.Fatalf("shared_prefixes got %v, want %v", cfg.SharedPrefixes, DefaultSharedPrefixes)
	}
	if len(cfg.E2EProtoServiceMap) != 0 || len(cfg.E2ERuntimePeerPatterns) != 0 || len(cfg.E2EHarnessRuntimes) != 0 || len(cfg.GitLabIssueStatusLabels) != 0 || len(cfg.DesignSurfaces) != 0 {
		t.Fatalf("expected empty maps by default, got %+v", cfg)
	}
	if cfg.LegacyContractRoot != "" {
		t.Fatalf("legacy_contract_root defaults to %q, want empty", cfg.LegacyContractRoot)
	}
}

func TestLoadFullOverridesAndPreservesOrder(t *testing.T) {
	dir := t.TempDir()
	raw := `{
		"product_roots": ["apps", "custom/", "apps/"],
		"non_production_roots": ["apps/gen/"],
		"unowned_exempt_roots": {"apps/scripts/": "dev helper"},
		"unowned_pending": {"apps/svc/legacy": "p1", "apps/svc": "p2"},
		"source_roots": ["backend/", "frontend", "backend"],
		"parsed_anchor_markers": ["CustomMarker"],
		"scan_roots": ["src/", "tests"],
		"shared_prefixes": ["pkg/**", "shared/**"],
		"e2e_proto_service_map": {"orders": "order-service"},
		"e2e_runtime_peer_patterns": {"billing": "\\bBillingClient\\b"},
		"e2e_harness_runtimes": ["scenario-runner", "scenario-runner"],
		"gitlab_issue_status_labels": {"blocked": ["workflow: waiting"], "running": ["workflow: active", "workflow: active"]},
		"legacy_contract_root": "docs/architecture/archive",
		"design_surfaces": {
			"./web/DESIGN.md": {
				"css_paths": ["web/src/styles/theme.css"],
				"source_roots": ["web/src/"],
				"color_var_map": {"background": "--background"},
				"radius_var_map": {"lg": "var(--radius)"},
				"source_suffixes": [".css", ".tsx"],
				"token_source_files": ["web/src/styles/tokens.css"]
			},
			"admin/DESIGN.md": {
				"css_paths": ["admin/theme.css"]
			}
		}
	}`
	writeSSOTConfig(t, dir, raw)

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.HasProductRoots {
		t.Fatalf("expected HasProductRoots=true")
	}
	if !reflect.DeepEqual(cfg.ProductRoots, []string{"apps/", "custom/"}) {
		t.Fatalf("product_roots got %v", cfg.ProductRoots)
	}
	if !reflect.DeepEqual(cfg.NonProductionRoots, []string{"apps/gen"}) {
		t.Fatalf("non_production_roots got %v", cfg.NonProductionRoots)
	}
	if !reflect.DeepEqual(cfg.UnownedExemptRoots, map[string]string{"apps/scripts": "dev helper"}) {
		t.Fatalf("unowned_exempt_roots got %v", cfg.UnownedExemptRoots)
	}
	if !reflect.DeepEqual(cfg.UnownedPendingOrder, []string{"apps/svc/legacy", "apps/svc"}) {
		t.Fatalf("unowned_pending order got %v", cfg.UnownedPendingOrder)
	}
	if !reflect.DeepEqual(cfg.SourceRoots, []string{"backend", "frontend"}) {
		t.Fatalf("source_roots got %v", cfg.SourceRoots)
	}
	if _, ok := cfg.ParsedAnchorMarkers["CustomMarker"]; !ok || len(cfg.ParsedAnchorMarkers) != 1 {
		t.Fatalf("parsed_anchor_markers got %v", cfg.ParsedAnchorMarkers)
	}
	if !reflect.DeepEqual(cfg.ScanRoots, []string{"src", "tests"}) {
		t.Fatalf("scan_roots got %v", cfg.ScanRoots)
	}
	if !reflect.DeepEqual(cfg.SharedPrefixes, []string{"pkg/**", "shared/**"}) {
		t.Fatalf("shared_prefixes got %v", cfg.SharedPrefixes)
	}
	if !reflect.DeepEqual(cfg.E2EProtoServiceMap, map[string]string{"orders": "order-service"}) {
		t.Fatalf("e2e_proto_service_map got %v", cfg.E2EProtoServiceMap)
	}
	if !reflect.DeepEqual(cfg.E2ERuntimePeerPatterns, map[string]string{"billing": `\bBillingClient\b`}) {
		t.Fatalf("e2e_runtime_peer_patterns got %v", cfg.E2ERuntimePeerPatterns)
	}
	if !reflect.DeepEqual(cfg.E2EHarnessRuntimes, []string{"scenario-runner"}) {
		t.Fatalf("e2e_harness_runtimes got %v", cfg.E2EHarnessRuntimes)
	}
	if !reflect.DeepEqual(cfg.GitLabIssueStatusLabels, map[string][]string{"blocked": {"workflow: waiting"}, "running": {"workflow: active"}}) {
		t.Fatalf("gitlab_issue_status_labels got %v", cfg.GitLabIssueStatusLabels)
	}
	if cfg.LegacyContractRoot != "docs/architecture/archive" {
		t.Fatalf("legacy_contract_root got %q", cfg.LegacyContractRoot)
	}
	if !reflect.DeepEqual(cfg.DesignSurfacesOrder, []string{"web/DESIGN.md", "admin/DESIGN.md"}) {
		t.Fatalf("design_surfaces order got %v", cfg.DesignSurfacesOrder)
	}
	wantWeb := DesignSurfaceConfig{
		CSSPaths:       []string{"web/src/styles/theme.css"},
		ColorVarMap:    map[string]string{"background": "--background"},
		RadiusVarMap:   map[string]string{"lg": "var(--radius)"},
		SourceRoots:    []string{"web/src"},
		SourceSuffixes: []string{".css", ".tsx"},
		TokenSourceFiles: map[string]struct{}{
			"web/src/styles/theme.css":  {},
			"web/src/styles/tokens.css": {},
		},
	}
	if !reflect.DeepEqual(cfg.DesignSurfaces["web/DESIGN.md"], wantWeb) {
		t.Fatalf("web surface got %+v, want %+v", cfg.DesignSurfaces["web/DESIGN.md"], wantWeb)
	}
	if !reflect.DeepEqual(cfg.DesignSurfaces["admin/DESIGN.md"].SourceSuffixes, DefaultDesignSourceSuffixes) {
		t.Fatalf("admin default suffixes got %v", cfg.DesignSurfaces["admin/DESIGN.md"].SourceSuffixes)
	}
}

func TestLoadEmptySourceRootsArrayOverridesDefault(t *testing.T) {
	dir := t.TempDir()
	writeSSOTConfig(t, dir, `{"source_roots": []}`)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.SourceRoots) != 0 {
		t.Fatalf("expected empty SourceRoots, got %v", cfg.SourceRoots)
	}
}

func TestLoadRejectsInvalidJSONAndBadTypesAsValidationError(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantSub string
	}{
		{"malformed", "{not-json", "invalid JSON"},
		{"null-top", "null", "top-level JSON value must be an object"},
		{"array-top", "[]", "top-level JSON value must be an object"},
		{"product-roots-str", `{"product_roots": "apps/"}`, "'product_roots' must be a JSON array of strings"},
		{"product-roots-null", `{"product_roots": null}`, "'product_roots' must be a JSON array of strings"},
		{"product-roots-empty-item", `{"product_roots": [""]}`, "'product_roots[0]' must be a non-empty string"},
		{"product-roots-slash-only", `{"product_roots": ["/"]}`, "'product_roots' entry '/' must not be empty"},
		{"non-prod-obj", `{"non_production_roots": {"a": "b"}}`, "'non_production_roots' must be a JSON array of strings"},
		{"exempt-list", `{"unowned_exempt_roots": ["apps/scripts"]}`, "'unowned_exempt_roots' must be a JSON object mapping strings to strings"},
		{"exempt-int-val", `{"unowned_exempt_roots": {"apps/scripts": 123}}`, "'unowned_exempt_roots['apps/scripts']' must be a string"},
		{"exempt-null-val", `{"unowned_exempt_roots": {"apps/scripts": null}}`, "'unowned_exempt_roots['apps/scripts']' must be a string"},
		{"pending-slash-key", `{"unowned_pending": {"/": "reason"}}`, "'unowned_pending' key '/' must not be empty after stripping '/'"},
		{"source-roots-int", `{"source_roots": 42}`, "'source_roots' must be a JSON array of strings"},
		{"source-roots-int-item", `{"source_roots": [123]}`, "'source_roots[0]' must be a non-empty string"},
		{"source-roots-null-item", `{"source_roots": [null]}`, "'source_roots[0]' must be a non-empty string"},
		{"markers-str", `{"parsed_anchor_markers": "CustomMarker"}`, "'parsed_anchor_markers' must be a JSON array of strings"},
		{"scan-roots-slash", `{"scan_roots": ["/"]}`, "'scan_roots' entry '/' must not be empty"},
		{"shared-prefixes-str", `{"shared_prefixes": "pkg/**"}`, "'shared_prefixes' must be a JSON array of strings"},
		{"legacy-unclaimed-null", `{"legacy_unclaimed_allowlist": null}`, "'legacy_unclaimed_allowlist' must be a JSON array of strings"},
		{"legacy-unclaimed-e2e", `{"legacy_unclaimed_allowlist": ["E2E-01"]}`, "must be a qualified FT/PBT ID"},
		{"proto-map-list", `{"e2e_proto_service_map": ["orders"]}`, "'e2e_proto_service_map' must be a JSON object mapping strings to strings"},
		{"peer-pattern-bad-re", `{"e2e_runtime_peer_patterns": {"gw": "[unclosed"}}`, "'e2e_runtime_peer_patterns['gw']' invalid regex"},
		{"e2e-harness-null", `{"e2e_harness_runtimes": null}`, "'e2e_harness_runtimes' must be a JSON array of strings"},
		{"status-label-null", `{"gitlab_issue_status_labels": null}`, "'gitlab_issue_status_labels' must be a JSON object"},
		{"status-label-unknown-state", `{"gitlab_issue_status_labels": {"done": ["done"]}}`, "has unknown state 'done'"},
		{"status-label-blank", `{"gitlab_issue_status_labels": {"running": [" "]}}`, "'gitlab_issue_status_labels.running[0]' must be a non-empty string"},
		{"status-label-conflict", `{"gitlab_issue_status_labels": {"blocked": ["same"], "running": ["same"]}}`, "label 'same' maps to both blocked and running"},
		{"legacy-contract-root-absolute", `{"legacy_contract_root": "/docs/archive"}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"legacy-contract-root-parent", `{"legacy_contract_root": "docs/../archive"}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"legacy-contract-root-current", `{"legacy_contract_root": "docs/contracts/archive"}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"legacy-contract-root-blank", `{"legacy_contract_root": ""}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"scan-roots-absolute", `{"scan_roots": ["/tmp/tests"]}`, "scan_roots' entry '/tmp/tests' must be repo-relative"},
		{"scan-roots-parent", `{"scan_roots": ["apps/../tests"]}`, "scan_roots' entry 'apps/../tests' must not contain '..'"},
		{"design-surfaces-list", `{"design_surfaces": []}`, "'design_surfaces' must be a JSON object"},
		{"design-surface-bad-name", `{"design_surfaces": {"web/README.md": {"css_paths": ["a.css"]}}}`, "must end with 'DESIGN.md'"},
		{"design-surface-dotdot", `{"design_surfaces": {"../DESIGN.md": {"css_paths": ["a.css"]}}}`, "must be a normalized repo-relative path"},
		{"design-surface-dup", `{"design_surfaces": {"./web/DESIGN.md": {"css_paths": ["a.css"]}, "web/DESIGN.md": {"css_paths": ["b.css"]}}}`, "duplicate normalized 'design_surfaces' key 'web/DESIGN.md'"},
		{"design-surface-empty-css", `{"design_surfaces": {"web/DESIGN.md": {"css_paths": []}}}`, "css_paths' must not be empty"},
		{"design-surface-unknown-key", `{"design_surfaces": {"web/DESIGN.md": {"css_paths": ["a.css"], "extra": 1}}}`, "has unknown keys: ['extra']"},
		{"design-surface-bad-color-var", `{"design_surfaces": {"web/DESIGN.md": {"css_paths": ["a.css"], "color_var_map": {"bg": "bg"}}}}`, "must be a CSS custom property (--name)"},
		{"design-surface-null-color-var", `{"design_surfaces": {"web/DESIGN.md": {"css_paths": ["a.css"], "color_var_map": {"bg": null}}}}`, "must be a CSS custom property (--name)"},
		{"design-surface-bad-suffix", `{"design_surfaces": {"web/DESIGN.md": {"css_paths": ["a.css"], "source_suffixes": ["css"]}}}`, "must be a non-empty list of '.ext' suffixes"},
		{"valid-surface-with-bad-top-key", `{"source_roots": 42, "design_surfaces": {"web/DESIGN.md": {"css_paths": ["a.css"]}}}`, "'source_roots' must be a JSON array of strings"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeSSOTConfig(t, dir, tc.body)
			_, err := Load(dir)
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("expected *ValidationError for %s, got %T (%v)", tc.name, err, err)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestLoadIgnoresUnknownKeyWithOverflowNumberAndRejectsTrailingJSON(t *testing.T) {
	dir := t.TempDir()
	writeSSOTConfig(t, dir, `{"future_config_key": 1e999, "source_roots": ["src"]}`)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("expected unknown key with 1e999 to be ignored like Python json.loads, got err: %v", err)
	}
	if !reflect.DeepEqual(cfg.SourceRoots, []string{"src"}) {
		t.Fatalf("got SourceRoots=%v, want [src]", cfg.SourceRoots)
	}

	trailingDir := t.TempDir()
	writeSSOTConfig(t, trailingDir, `{} {}`)
	_, err = Load(trailingDir)
	var verr *ValidationError
	if !errors.As(err, &verr) || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("expected invalid JSON ValidationError for trailing JSON, got %v", err)
	}
}

func TestDiscoverRepoRootGitAndFallback(t *testing.T) {
	nonGit := t.TempDir()
	resolvedNonGit, _ := filepath.EvalSymlinks(nonGit)
	got, err := DiscoverRepoRoot(nonGit)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != resolvedNonGit {
		t.Fatalf("got %q, want %q", got, resolvedNonGit)
	}

	gitRepo := t.TempDir()
	if err := exec.Command("git", "init", "-q", gitRepo).Run(); err != nil {
		t.Skipf("git init unavailable: %v", err)
	}
	nested := filepath.Join(gitRepo, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	resolvedGit, _ := filepath.EvalSymlinks(gitRepo)
	got, err = DiscoverRepoRoot(nested)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != resolvedGit {
		t.Fatalf("got %q, want %q", got, resolvedGit)
	}
}

func TestLoadAcceptsPythonLookaheadPeerPattern(t *testing.T) {
	dir := t.TempDir()
	writeSSOTConfig(t, dir, `{"e2e_runtime_peer_patterns":{"beta":"Client(?=Call)"}}`)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.E2ERuntimePeerPatterns["beta"] != "Client(?=Call)" {
		t.Fatalf("patterns=%v", cfg.E2ERuntimePeerPatterns)
	}
}

func TestLoadRejectsInvalidUTF8(t *testing.T) {
	dir := t.TempDir()
	writeSSOTConfig(t, dir, string([]byte{'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'}))
	_, err := Load(dir)
	var verr *ValidationError
	if !errors.As(err, &verr) || !strings.Contains(err.Error(), "invalid UTF-8 byte sequence") {
		t.Fatalf("err=%v", err)
	}
}
