package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func discoverRepoRoot(start string) (string, error) {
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

func resolveRepo(repoFlag string) (string, error) {
	if strings.TrimSpace(repoFlag) == "" {
		return discoverRepoRoot("")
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
