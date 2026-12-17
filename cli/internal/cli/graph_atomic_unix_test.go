//go:build unix

package cli

import (
	"bytes"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
)

func TestGraphJSONOutWriteFailurePreservesExistingFile(t *testing.T) {
	if root := os.Getenv("SSOTCTL_TEST_JSON_OUT_ROOT"); root != "" {
		signal.Ignore(syscall.SIGXFSZ)
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 0, Max: 0}); err != nil {
			t.Fatal(err)
		}
		var out, errBuf bytes.Buffer
		if code := Execute([]string{"graph", "--root", root, "--json-out", filepath.Join(root, "graph.json"), "--json"}, &out, &errBuf); code != ExitError {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
		}
		requireErrorReport(t, out.Bytes(), "graph")
		return
	}

	root := setupGraphFixture(t)
	target := filepath.Join(root, "graph.json")
	if err := os.WriteFile(target, []byte("previous graph\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGraphJSONOutWriteFailurePreservesExistingFile$")
	cmd.Env = append(os.Environ(), "SSOTCTL_TEST_JSON_OUT_ROOT="+root)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("write-failure helper: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "previous graph\n" {
		t.Fatalf("existing output was damaged: %q", raw)
	}
}
