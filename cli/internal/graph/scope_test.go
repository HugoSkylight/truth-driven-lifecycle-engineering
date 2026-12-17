package graph

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func itemIDSet(items []ScopeItemPayload) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, it := range items {
		out[it.ID] = struct{}{}
	}
	return out
}

func TestScopeAcceptanceChangeReachesLedgerWithoutSemanticClaim(t *testing.T) {
	f := newGraphRepoFixture(t)
	base := f.baseline()
	body := f.read("docs/user-story/US-0001-sample.md")
	f.write("docs/user-story/US-0001-sample.md", strings.Replace(body, "读回一致", "当前读回一致", 1))

	rep, err := BuildScopeReport(f.root, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SemanticStatus != "unverified" {
		t.Fatalf("semantic_status=%q", rep.SemanticStatus)
	}
	if _, ok := itemIDSet(rep.Seeds)["US-0001/AC-01"]; !ok {
		t.Fatalf("expected US-0001/AC-01 in seeds: %v", rep.Seeds)
	}
	if _, ok := itemIDSet(rep.Impacted)["sample/FT-01"]; !ok {
		t.Fatalf("expected sample/FT-01 in impacted: %v", rep.Impacted)
	}
}

func TestScopeContractDirectoryRenameDoesNotSeedLedgerRows(t *testing.T) {
	f := newGraphRepoFixture(t)
	legacyRoot := "docs/architecture/archive"
	legacyRel := legacyRoot + "/sample-module/sample-contract.md"
	f.write(legacyRel, f.read(testRelContract))
	if err := os.Remove(f.contract); err != nil {
		t.Fatal(err)
	}
	base := f.baseline()
	if err := os.MkdirAll(filepath.Dir(f.contract), 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("mv", legacyRel, testRelContract)
	for _, root := range []string{"", "docs/architecture"} {
		moved, err := pureContractMoves(f.root, base, root)
		if err != nil {
			t.Fatal(err)
		}
		if len(moved) != 0 {
			t.Fatalf("root %q incorrectly treated rename as legacy migration: %v", root, moved)
		}
	}
	f.write("docs/.ssot.json", `{"legacy_contract_root":"`+legacyRoot+`"}`)

	rep, err := BuildScopeReport(f.root, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SemanticStatus != "unverified" || rep.ScopeStatus != StatusComplete {
		t.Fatalf("status=%q/%q unresolved=%v", rep.SemanticStatus, rep.ScopeStatus, rep.Unresolved)
	}
	for _, it := range rep.Seeds {
		if strings.HasPrefix(it.ID, "sample/") {
			t.Fatalf("unexpected sample seed after pure rename: %v", it.ID)
		}
	}
	for _, it := range rep.Impacted {
		if strings.HasPrefix(it.ID, "sample/") {
			t.Fatalf("unexpected sample impacted after pure rename: %v", it.ID)
		}
	}

	f.rewriteContract("Reject: 错代际", "Reject: 过期代际")
	rep, err = BuildScopeReport(f.root, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ScopeStatus != StatusComplete {
		t.Fatalf("scope_status=%q unresolved=%v", rep.ScopeStatus, rep.Unresolved)
	}
	if _, ok := itemIDSet(rep.Seeds)["sample/FT-01"]; !ok {
		t.Fatalf("expected sample/FT-01 in seeds after edit")
	}
}

func TestScopeSnapshotMapsOnlyContractsAndPrefersCurrentRoot(t *testing.T) {
	f := newGraphRepoFixture(t)
	legacyRoot := "docs/architecture"
	legacyRel := legacyRoot + "/archive/sample-module/sample-contract.md"
	current := f.read(testRelContract)
	f.write(legacyRel, strings.Replace(current, "错代际", "归档版本", 1))
	f.write("docs/architecture/ownership.md", "# ownership\n")
	base := f.baseline()
	destination := t.TempDir()
	if _, err := extractSnapshot(f.root, base, destination, legacyRoot); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(testRelContract)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != current {
		t.Fatal("legacy contract collided with and replaced the current contract")
	}
	if _, err := os.Stat(filepath.Join(destination, "docs/architecture/ownership.md")); err != nil {
		t.Fatalf("non-contract authority document was not preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destination, "docs/contracts/ownership.md")); !os.IsNotExist(err) {
		t.Fatalf("non-contract authority document was mapped into contracts: %v", err)
	}
}

func TestScopeManualAnchorCannotRemoveMachineSeeds(t *testing.T) {
	f := newGraphRepoFixture(t)
	f.rewriteContract("\n### PBT", "| FT-02 | View; US-0001/AC-01 | 拒绝重复提交；Reject: 重复写入 |\n\n### PBT")
	base := f.baseline()
	f.rewriteContract("Reject: 错代际", "Reject: 过期代际")

	rep, err := BuildScopeReport(f.root, base, []string{"sample/FT-02"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	seeds := itemIDSet(rep.Seeds)
	if _, ok := seeds["sample/FT-01"]; !ok {
		t.Fatalf("machine seed sample/FT-01 dropped")
	}
	if _, ok := seeds["sample/FT-02"]; !ok {
		t.Fatalf("manual seed sample/FT-02 missing")
	}
}

func TestScopeDivergedTargetUsesMergeBaseAndRejectsBadRef(t *testing.T) {
	f := newGraphRepoFixture(t)
	f.baseline()
	defaultBranch := f.git("rev-parse", "--abbrev-ref", "HEAD")

	f.git("checkout", "-qb", "feature")
	f.write("README.md", "# branch note\n")
	f.git("add", "README.md")
	f.git("commit", "-qm", "branch note")

	f.git("checkout", "-q", defaultBranch)
	storyRel := "docs/user-story/US-0001-sample.md"
	f.write(storyRel, strings.Replace(f.read(storyRel), "读回一致", "主干读回一致", 1))
	f.git("add", ".")
	f.git("commit", "-qm", "unrelated master story edit")

	f.git("checkout", "-q", "feature")
	cleanRep, err := BuildScopeReport(f.root, defaultBranch, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cleanRep.ScopeStatus != StatusComplete || len(cleanRep.Seeds) != 0 {
		t.Fatalf("expected clean complete report, got status=%q seeds=%v", cleanRep.ScopeStatus, cleanRep.Seeds)
	}

	f.write(storyRel, strings.Replace(f.read(storyRel), "读回一致", "分支读回一致", 1))
	dirtyRep, err := BuildScopeReport(f.root, defaultBranch, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := itemIDSet(dirtyRep.Seeds)["US-0001/AC-01"]; !ok {
		t.Fatalf("expected US-0001/AC-01 in dirty seeds")
	}

	_, err = BuildScopeReport(f.root, "no-such-ref", nil, nil)
	var unres *UnresolvableError
	if !errors.As(err, &unres) {
		t.Fatalf("expected UnresolvableError for bad ref, got %v", err)
	}
}

func TestScopeDerivedTitleBackfillDoesNotSeedLedgerRow(t *testing.T) {
	f := newGraphRepoFixture(t)
	base := f.baseline()
	row := "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
	titled := "| FT-01 | View; US-0001/AC-01〔读回一致〕; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
	f.rewriteContract(row, titled)
	rep, err := BuildScopeReport(f.root, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := itemIDSet(rep.Seeds)["sample/FT-01"]; ok {
		t.Fatalf("title-only row became a seed: %v", rep.Seeds)
	}
	f.rewriteContract("US-0001/AC-01〔读回一致〕", "US-0001/AC-01〔读回一致〕; T-01")
	rep, err = BuildScopeReport(f.root, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := itemIDSet(rep.Seeds)["sample/FT-01"]; !ok {
		t.Fatalf("semantic row edit missing from seeds: %v", rep.Seeds)
	}
}
