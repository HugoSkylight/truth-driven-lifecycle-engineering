package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInitProjectInstallsSkillsAndBinary(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, output)
	}
	var out, errOut bytes.Buffer
	if code := Execute([]string{"init", "--scope", "project", "--bin-dir", bin, "--repo", root}, &out, &errOut); code != ExitOK {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "truth-mode", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(root, ".claude", "skills", "truth-mode")
	binary := "ssotctl"
	if runtime.GOOS == "windows" {
		binary += ".exe"
		if info, err := os.Lstat(claude); err != nil || !info.IsDir() {
			t.Fatalf("Claude skill = %v, %v", info, err)
		}
	} else if target, err := os.Readlink(claude); err != nil || target != "../../.agents/skills/truth-mode" {
		t.Fatalf("Claude link = %q, %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(bin, binary)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "技能目录") || !strings.Contains(out.String(), "二进制路径") {
		t.Fatalf("missing installation summary: %s", out.String())
	}
}

func TestInitRequiresScopeWithPipedInput(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	write.Close()
	previous := RootCmd.InOrStdin()
	RootCmd.SetIn(read)
	t.Cleanup(func() { RootCmd.SetIn(previous) })
	var out, errOut bytes.Buffer
	if code := Execute([]string{"init", "--no-bin"}, &out, &errOut); code != ExitError || !strings.Contains(errOut.String(), "--scope") {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errOut.String())
	}
}

func TestInitConflictLeavesBinaryUninstalled(t *testing.T) {
	root, bin := t.TempDir(), filepath.Join(t.TempDir(), "bin")
	var out, errOut bytes.Buffer
	if code := Execute([]string{"init", "--scope", "project", "--repo", root, "--no-bin"}, &out, &errOut); code != ExitOK {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errOut.String())
	}
	file := filepath.Join(root, ".agents", "skills", "truth-mode", "SKILL.md")
	if err := os.WriteFile(file, []byte("local changes"), 0644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute([]string{"init", "--scope", "project", "--repo", root, "--bin-dir", bin}, &out, &errOut); code != ExitViolations {
		t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out.String(), errOut.String())
	}
	if stderr := errOut.String(); !strings.Contains(stderr, "truth-mode/SKILL.md（modified）") || !strings.Contains(stderr, "--force") {
		t.Fatalf("missing conflict details: %s", stderr)
	}
	if _, err := os.Stat(bin); !os.IsNotExist(err) {
		t.Fatalf("conflict should leave %s absent, got %v", bin, err)
	}
}
