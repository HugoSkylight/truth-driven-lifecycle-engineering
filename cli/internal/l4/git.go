package l4

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func ResolveMergeBase(root, against string) (string, error) {
	if against == "" || strings.HasPrefix(against, "-") {
		return "", fmt.Errorf("invalid git ref: %s", pyRepr(against))
	}
	cmd := exec.Command("git", "merge-base", against, "HEAD")
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	base := pyTrimSpace(stdout.String())
	if err != nil || base == "" {
		detail := pyTrimSpace(stderr.String())
		if detail == "" {
			detail = base
		}
		if detail == "" {
			detail = "git merge-base failed"
		}
		return "", fmt.Errorf("cannot resolve merge-base against %s: %s", pyRepr(against), detail)
	}
	return base, nil
}
