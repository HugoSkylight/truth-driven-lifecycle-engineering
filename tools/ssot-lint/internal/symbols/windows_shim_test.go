//go:build windows

package symbols

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unsetAstGrepBinForTest(t *testing.T) {
	t.Helper()
	old, had := os.LookupEnv("AST_GREP_BIN")
	if err := os.Unsetenv("AST_GREP_BIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("AST_GREP_BIN", old)
		} else {
			_ = os.Unsetenv("AST_GREP_BIN")
		}
	})
}

func writeUnresolvedShim(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	shim := filepath.Join(dir, "ast-grep.cmd")
	if err := os.WriteFile(shim, []byte("@echo off\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return shim
}

func TestFindAstGrepRejectsWindowsShimInPath(t *testing.T) {
	shim := writeUnresolvedShim(t)
	t.Setenv("PATH", filepath.Dir(shim))
	unsetAstGrepBinForTest(t)
	_, err := FindAstGrep()
	var notRun *NotRunError
	if !errors.As(err, &notRun) {
		t.Fatalf("FindAstGrep error = %v, want NotRunError", err)
	}
	if !strings.Contains(notRun.Reason, "no native ast-grep.exe") {
		t.Fatalf("FindAstGrep reason = %q, want native executable guidance", notRun.Reason)
	}
}

func TestFindAstGrepRejectsWindowsShimInEnv(t *testing.T) {
	shim := writeUnresolvedShim(t)
	t.Setenv("AST_GREP_BIN", shim)
	_, err := FindAstGrep()
	var notRun *NotRunError
	if !errors.As(err, &notRun) {
		t.Fatalf("FindAstGrep error = %v, want NotRunError", err)
	}
	if !strings.Contains(notRun.Reason, "Windows shim") {
		t.Fatalf("FindAstGrep reason = %q, want shim guidance", notRun.Reason)
	}
}
