package l4

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func runGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestResolveMergeBaseForkPointAndRejectsInvalidRefs(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init", "-q", "-b", "master")
	if err := os.WriteFile(filepath.Join(root, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "base.txt")
	runGit(t, root, "commit", "-qm", "base")
	forkSHA := runGit(t, root, "rev-parse", "HEAD")

	runGit(t, root, "checkout", "-qb", "feature")
	if err := os.WriteFile(filepath.Join(root, "feature.txt"), []byte("feat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "feature.txt")
	runGit(t, root, "commit", "-qm", "feature")

	runGit(t, root, "checkout", "-q", "master")
	if err := os.WriteFile(filepath.Join(root, "upstream.txt"), []byte("upstream\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "upstream.txt")
	runGit(t, root, "commit", "-qm", "upstream")
	runGit(t, root, "checkout", "-q", "feature")

	gotFork, err := ResolveMergeBase(root, "master")
	if err != nil || gotFork != forkSHA {
		t.Fatalf("ResolveMergeBase(master) = %q, %v; want %q", gotFork, err, forkSHA)
	}
	headSHA := runGit(t, root, "rev-parse", "HEAD")
	gotHead, err := ResolveMergeBase(root, "HEAD")
	if err != nil || gotHead != headSHA {
		t.Fatalf("ResolveMergeBase(HEAD) = %q, %v; want %q", gotHead, err, headSHA)
	}
	for _, bad := range []string{"", "--all", "no-such-ref"} {
		if _, err := ResolveMergeBase(root, bad); err == nil {
			t.Fatalf("ResolveMergeBase(%q) expected error", bad)
		}
	}
}

func TestChangedPathsUntrackedNonASCIIAndDivergedTarget(t *testing.T) {
	fx := newRepoFixture(t)
	base := fx.baseline()
	fx.write("本地草稿.md", "# 草稿\n")
	paths, err := ChangedPaths(fx.root, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := paths["本地草稿.md"]; !ok {
		t.Fatalf("expected non-ASCII path in ChangedPaths, got %v", sortedSetKeys(paths))
	}
	if _, err := ChangedPaths(fx.root, ""); err == nil {
		t.Fatal("expected error for empty against ref")
	}

	fx2 := newRepoFixture(t)
	fx2.baseline()
	defaultBranch := fx2.git("rev-parse", "--abbrev-ref", "HEAD")
	fx2.git("checkout", "-qb", "feature")
	fx2.write("README.md", "# branch note\n")
	fx2.git("add", "README.md")
	fx2.git("commit", "-qm", "branch note")

	fx2.git("checkout", "-q", defaultBranch)
	fx2.rewrite("- 读回与已提交结果一致。", "- 读回与已提交结果一致。\n- 主干新增不变量。")
	fx2.write("upstream_only.txt", "upstream\n")
	fx2.git("add", ".")
	fx2.git("commit", "-qm", "unrelated master change")

	fx2.git("checkout", "-q", "feature")
	cp, err := ChangedPaths(fx2.root, defaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sortedSetKeys(cp), []string{"README.md"}) {
		t.Fatalf("diverged ChangedPaths: got %v", sortedSetKeys(cp))
	}
	cc, err := ChangedContracts(fx2.root, defaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	if len(cc) != 0 {
		t.Fatalf("expected 0 changed contracts, got %v", cc)
	}

	fx2.write("pkg/sample/test_sample.py", fx2.read("pkg/sample/test_sample.py")+"\nx = 2\n")
	cp2, err := ChangedPaths(fx2.root, defaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sortedSetKeys(cp2), []string{"README.md", "pkg/sample/test_sample.py"}) {
		t.Fatalf("dirty ChangedPaths: got %v", sortedSetKeys(cp2))
	}
	cc2, err := ChangedContracts(fx2.root, defaultBranch)
	if err != nil || len(cc2) != 1 {
		t.Fatalf("expected 1 changed contract via referenced test, got %v, %v", cc2, err)
	}
	if _, err := ChangedPaths(fx2.root, "no-such-ref"); err == nil {
		t.Fatal("expected error for unknown ref")
	}
}

func TestSSOTChangesHelpersAndContractPaths(t *testing.T) {
	if !IsL2Path("docs/user-story/US-0001.md") || !IsL2Path("docs/user-journey/01.md") || IsL2Path("docs/user-story/README.md") || IsL2Path("docs/domain/a.md") {
		t.Fatal("IsL2Path mismatch")
	}
	if !IsL3Path("docs/domain/a.md") || !IsL3Path("docs/architecture/modules/m.md") || !IsL3Path("docs/architecture/ownership.md") || !IsL3Path("docs/architecture/system-overview.md") || IsL3Path("docs/domain/README.md") || IsL3Path("docs/contracts/m/c-contract.md") {
		t.Fatal("IsL3Path mismatch")
	}
	if !PathUnder("pkg/a/b", "pkg/a/") || !PathUnder("pkg/a", "pkg/a") || PathUnder("pkg/ab", "pkg/a") {
		t.Fatal("PathUnder mismatch")
	}
	const legacyRoot = "docs/architecture/archive"
	legacyPath := legacyRoot + "/m/s-contract.md"
	if CurrentContractPath(legacyPath, legacyRoot) != "docs/contracts/m/s-contract.md" {
		t.Fatal("CurrentContractPath mismatch")
	}
	if CurrentContractPath(legacyPath, "") != legacyPath {
		t.Fatal("CurrentContractPath must not map an unconfigured root")
	}
	if LegacyContractPath("docs/contracts/m/s-contract.md", legacyRoot) != legacyPath {
		t.Fatal("LegacyContractPath mismatch")
	}
	if LegacyContractPath("docs/contracts/m/s-contract.md", "") != "docs/contracts/m/s-contract.md" {
		t.Fatal("LegacyContractPath must be a no-op without configuration")
	}
}

func TestGitContractTextRejectsUnreadableExistingBaseBlob(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim test")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	fx := newRepoFixture(t)
	base := fx.baseline()
	binDir := t.TempDir()
	fakeGit := filepath.Join(binDir, "git")
	script := "#!/bin/sh\nif [ \"$1\" = \"show\" ]; then echo 'simulated corrupt object' >&2; exit 128; fi\nexec " + realGit + " \"$@\"\n"
	if err := os.WriteFile(fakeGit, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := GitContractText(fx.root, base, fx.contract); err == nil || !strings.Contains(err.Error(), "simulated corrupt object") {
		t.Fatalf("expected unreadable base blob error, got %v", err)
	}
}
