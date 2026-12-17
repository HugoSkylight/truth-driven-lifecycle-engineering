package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/covers"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/l4"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/landing"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

type weakTestRow struct {
	state  string
	path   string
	symbol string
}

var weakTestJSSuffixes = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true,
}

func isWeakTestFile(name string) bool {
	suffix := filepath.Ext(name)
	switch {
	case suffix == ".go":
		return strings.HasSuffix(name, "_test.go")
	case suffix == ".py":
		return strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test.py")
	case weakTestJSSuffixes[suffix]:
		return strings.Contains(name, ".test.") || strings.Contains(name, ".spec.")
	case suffix == ".rs":
		return true
	}
	return false
}

func weakTestFiles(root string) ([]string, error) {
	var files []string
	var walk func(string) error
	walk = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var dirs []string
		for _, entry := range entries {
			full := filepath.Join(dir, entry.Name())
			isDir := entry.IsDir()
			if entry.Type()&os.ModeSymlink != 0 {
				if info, statErr := os.Stat(full); statErr == nil && info.IsDir() {
					continue
				}
			}
			if isDir {
				if !covers.SkipDirs[entry.Name()] && !strings.HasPrefix(entry.Name(), ".") {
					dirs = append(dirs, full)
				}
			} else if isWeakTestFile(entry.Name()) {
				files = append(files, full)
			}
		}
		for _, dir := range dirs {
			if err := walk(dir); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return files, nil
}

func scanWeakTests(repo string) ([]weakTestRow, []weakTestRow, map[string]int, error) {
	cfg, err := config.Load(repo)
	if err != nil {
		return nil, nil, nil, err
	}
	attachments, _, _, err := covers.ScanRepoAttachmentsWithTexts(repo, cfg.ScanRoots)
	if err != nil {
		return nil, nil, nil, err
	}
	covered := make(map[string]struct{}, len(attachments))
	for _, attachment := range attachments {
		claim := attachment.Claim
		covered[claim.Path+"\x00"+claim.Symbol] = struct{}{}
	}
	files, err := weakTestFiles(repo)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := symbols.PreloadFiles(files); err != nil {
		return nil, nil, nil, err
	}
	if err := landing.PreloadFiles(files); err != nil {
		return nil, nil, nil, err
	}
	lookup := l4.NewCachedSymbolLookup()
	totals := make(map[string]int)
	var weak, coversNonOK []weakTestRow
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, nil, err
		}
		text := mdmodel.DecodeText(raw)
		rel, err := filepath.Rel(repo, path)
		if err != nil {
			return nil, nil, nil, err
		}
		rel = filepath.ToSlash(rel)
		syms, err := landing.ExtractTestSymbolsWithError(path, text)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, symbol := range syms {
			totals[filepath.Ext(path)]++
			state, err := landing.TextStateWithLookup(path, text, symbol, false, lookup)
			if err != nil {
				return nil, nil, nil, err
			}
			if state == "ok" {
				continue
			}
			row := weakTestRow{state: state, path: rel, symbol: symbol}
			if _, ok := covered[rel+"\x00"+symbol]; ok {
				coversNonOK = append(coversNonOK, row)
			} else {
				weak = append(weak, row)
			}
		}
	}
	sort.Slice(weak, func(i, j int) bool {
		if weak[i].state != weak[j].state {
			return weak[i].state < weak[j].state
		}
		if weak[i].path != weak[j].path {
			return weak[i].path < weak[j].path
		}
		return weak[i].symbol < weak[j].symbol
	})
	return weak, coversNonOK, totals, nil
}

func scanSummary(totals map[string]int) string {
	suffixes := make([]string, 0, len(totals))
	total := 0
	for suffix, count := range totals {
		suffixes = append(suffixes, suffix)
		total += count
	}
	sort.Strings(suffixes)
	parts := make([]string, 0, len(suffixes))
	for _, suffix := range suffixes {
		parts = append(parts, fmt.Sprintf("'%s': %d", suffix, totals[suffix]))
	}
	return fmt.Sprintf("%d tests {%s}", total, strings.Join(parts, ", "))
}

func init() {
	scanCmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan consumer repository test quality",
	}
	weakTestsCmd := &cobra.Command{
		Use:   "weak-tests",
		Short: "List non-ok tests that are not @covers landings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if Opts.JSON {
				return &ExitCodeError{Code: ExitError, Err: errors.New("scan weak-tests prints TSV and does not support --json")}
			}
			repo, err := config.ResolveRepo(Opts.Repo)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			weak, coversNonOK, totals, err := scanWeakTests(repo)
			if err != nil {
				return handleL4Error(cmd, "scan weak-tests", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "state\tpath\tsymbol")
			for _, row := range weak {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", row.state, row.path, row.symbol)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "scanned %s; weak %d; @covers non-ok %d\n", scanSummary(totals), len(weak), len(coversNonOK))
			for _, row := range coversNonOK {
				fmt.Fprintf(cmd.ErrOrStderr(), "@covers non-ok: %s\t%s\t%s\n", row.state, row.path, row.symbol)
			}
			if len(coversNonOK) > 0 {
				return &ExitCodeError{Code: ExitViolations, Rendered: true}
			}
			return nil
		},
	}
	scanCmd.AddCommand(weakTestsCmd)
	RootCmd.AddCommand(scanCmd)
}
