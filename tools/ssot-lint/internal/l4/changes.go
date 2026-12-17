package l4

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
)

var (
	L3PathPrefixes      = []string{"docs/domain/", "docs/architecture/modules/"}
	L3ArchitecturePaths = map[string]struct{}{
		"docs/architecture/system-overview.md": {},
		"docs/architecture/ownership.md":       {},
	}
	L2PathPrefixes = []string{"docs/user-journey/", "docs/user-story/"}
)

func IsL2Path(p string) bool {
	posix := normalizeRelPosix(p)
	if path.Base(posix) == "README.md" {
		return false
	}
	for _, pref := range L2PathPrefixes {
		if strings.HasPrefix(posix, pref) {
			return true
		}
	}
	return false
}

func IsL3Path(p string) bool {
	posix := normalizeRelPosix(p)
	if path.Base(posix) == "README.md" {
		return false
	}
	for _, pref := range L3PathPrefixes {
		if strings.HasPrefix(posix, pref) {
			return true
		}
	}
	_, ok := L3ArchitecturePaths[posix]
	return ok
}

func PathUnder(item, prefix string) bool {
	clean := strings.TrimRight(prefix, "/")
	return item == clean || strings.HasPrefix(item, clean+"/")
}

func ChangedFiles(root, against string) (map[string]struct{}, error) {
	items := make(map[string]struct{})
	if against == "" {
		return items, nil
	}
	base, err := ResolveMergeBase(root, against)
	if err != nil {
		return nil, err
	}
	cmds := [][]string{
		{"diff", "--name-only", "-z", "--no-renames", base},
		{"ls-files", "--others", "--exclude-standard", "-z"},
	}
	for _, args := range cmds {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("git %s failed: %s (%w)", strings.Join(args, " "), strings.TrimSpace(stderr.String()), err)
		}
		for _, entry := range bytes.Split(stdout.Bytes(), []byte{0}) {
			if len(entry) > 0 {
				items[string(entry)] = struct{}{}
			}
		}
	}
	return items, nil
}

func ChangedPaths(root, against string) (map[string]struct{}, error) {
	if against == "" {
		return nil, fmt.Errorf("invalid git ref: ''")
	}
	return ChangedFiles(root, against)
}

func referencedSourcePaths(contractPath string, claims map[string][]ClaimPair) (map[string]struct{}, error) {
	c, err := ParseContract(contractPath)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	for _, pairs := range RowClaims(c, claims) {
		for _, pair := range pairs {
			out[pair.Path] = struct{}{}
		}
	}
	return out, nil
}

func ChangedContracts(root, against string) ([]string, error) {
	changed, err := ChangedPaths(root, against)
	if err != nil {
		return nil, err
	}
	claims, _, err := ClaimsAndDiagnostics(root)
	if err != nil {
		return nil, err
	}
	allContracts, err := globContractFiles(root)
	if err != nil {
		return nil, err
	}
	resolvedRoot := resolvePath(root)
	var out []string
	for _, p := range allContracts {
		rel := relPosixPath(resolvedRoot, resolvePath(p))
		if _, ok := changed[rel]; ok {
			out = append(out, p)
			continue
		}
		refs, err := referencedSourcePaths(p, claims)
		if err != nil {
			return nil, err
		}
		for ref := range refs {
			if _, ok := changed[ref]; ok {
				out = append(out, p)
				break
			}
		}
	}
	sortPosixPaths(out)
	return out, nil
}

func ContractPaths(root string, values []string, allContracts bool, against string) ([]string, error) {
	if allContracts {
		paths, err := globContractFiles(root)
		if err != nil {
			return nil, err
		}
		sortPosixPaths(paths)
		return paths, nil
	}
	if len(values) > 0 {
		out := make([]string, len(values))
		for i, v := range values {
			out[i] = joinRootPath(root, v)
		}
		return out, nil
	}
	if against != "" {
		return ChangedContracts(root, against)
	}
	return nil, nil
}

func GitContractText(root, against, contractPath string) (string, error) {
	base, err := ResolveMergeBase(root, against)
	if err != nil {
		return "", err
	}
	var rel string
	if filepath.IsAbs(contractPath) {
		rel = relPosixPath(resolvePath(root), resolvePath(contractPath))
	} else {
		rel = normalizeRelPosix(contractPath)
	}
	cfg, err := config.Load(root)
	if err != nil {
		return "", err
	}
	return gitContractText(root, base, rel, cfg.LegacyContractRoot)
}

func gitContractText(root, against, rel, legacyRoot string) (string, error) {
	candidates := []string{rel}
	if legacy := LegacyContractPath(rel, legacyRoot); legacy != rel {
		candidates = append(candidates, legacy)
	}
	for _, cand := range candidates {
		text, err := gitText(root, against, cand)
		if err != nil {
			return "", err
		}
		if text != "" {
			return text, nil
		}
	}
	return "", nil
}

func joinRootPath(root, value string) string {
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(root, filepath.FromSlash(value))
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
