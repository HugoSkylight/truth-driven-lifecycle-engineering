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
	p := filepath.Join(dir, ".ssot-lint.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeLegacySSOTConfig(t *testing.T, dir, body string) string {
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
	if len(cfg.E2EProtoServiceMap) != 0 || len(cfg.E2ERuntimePeerPatterns) != 0 || len(cfg.E2EHarnessRuntimes) != 0 {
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
		"legacy_contract_root": "docs/architecture/archive",
		"high_risk_paths": ["docs/contracts/**", "tools/ssot-lint/", "docs/contracts/**", "cli/internal/peer/"],
		"gitlab_issue_status_labels": {"blocked": ["ignored-retired-key"]},
		"design_surfaces": {"web/DESIGN.md": {"css_paths": ["ignored-retired-key.css"]}}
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
	if cfg.LegacyContractRoot != "docs/architecture/archive" {
		t.Fatalf("legacy_contract_root got %q", cfg.LegacyContractRoot)
	}
	if !reflect.DeepEqual(cfg.HighRiskPaths, []string{"docs/contracts/**", "tools/ssot-lint/", "cli/internal/peer/"}) {
		t.Fatalf("high_risk_paths got %v", cfg.HighRiskPaths)
	}
}

func TestLoadHighRiskPathsValidation(t *testing.T) {
	dir := t.TempDir()
	writeSSOTConfig(t, dir, `{"high_risk_paths": ["../etc/passwd"]}`)
	if _, err := Load(dir); err == nil {
		t.Fatalf("expected validation error for .. component")
	}
	writeSSOTConfig(t, dir, `{"high_risk_paths": ["/abs"]}`)
	if _, err := Load(dir); err == nil {
		t.Fatalf("expected validation error for absolute path")
	}
	writeSSOTConfig(t, dir, `{"high_risk_paths": ""}`)
	if _, err := Load(dir); err == nil {
		t.Fatalf("expected validation error for non-array high_risk_paths")
	}
}

func TestLoadPrefersPrimaryAndFallsBackToLegacyConfig(t *testing.T) {
	dir := t.TempDir()
	writeLegacySSOTConfig(t, dir, `{"source_roots": ["legacy-src"], "design_surfaces": {"bad": 123}}`)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("legacy fallback failed: %v", err)
	}
	if !reflect.DeepEqual(cfg.SourceRoots, []string{"legacy-src"}) {
		t.Fatalf("legacy SourceRoots got %v", cfg.SourceRoots)
	}

	writeSSOTConfig(t, dir, `{"source_roots": ["primary-src"]}`)
	cfg, err = Load(dir)
	if err != nil {
		t.Fatalf("primary load failed: %v", err)
	}
	if !reflect.DeepEqual(cfg.SourceRoots, []string{"primary-src"}) {
		t.Fatalf("primary SourceRoots got %v, want [primary-src]", cfg.SourceRoots)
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
		{"legacy-contract-root-absolute", `{"legacy_contract_root": "/docs/archive"}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"legacy-contract-root-parent", `{"legacy_contract_root": "docs/../archive"}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"legacy-contract-root-current", `{"legacy_contract_root": "docs/contracts/archive"}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"legacy-contract-root-blank", `{"legacy_contract_root": ""}`, "must be a normalized path under docs/ outside docs/contracts"},
		{"scan-roots-absolute", `{"scan_roots": ["/tmp/tests"]}`, "scan_roots' entry '/tmp/tests' must be repo-relative"},
		{"scan-roots-parent", `{"scan_roots": ["apps/../tests"]}`, "scan_roots' entry 'apps/../tests' must not contain '..'"},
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

func TestPathMatchesHighRisk(t *testing.T) {
	patterns := []string{"docs/contracts/**", "pkg/auth/", "internal/ledger/*.go"}
	if !PathMatchesHighRisk("docs/contracts/x/a.md", patterns) {
		t.Fatalf("expected docs/contracts glob match")
	}
	if !PathMatchesHighRisk("pkg/auth/token.go", patterns) {
		t.Fatalf("expected prefix match")
	}
	if !PathMatchesHighRisk("internal/ledger/book.go", patterns) {
		t.Fatalf("expected *.go match")
	}
	if PathMatchesHighRisk("pkg/other/x.go", patterns) {
		t.Fatalf("unexpected match")
	}
}
