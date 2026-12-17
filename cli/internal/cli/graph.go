package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/graph"
)

func writeFileAtomic(filename string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(filename), "."+filepath.Base(filename)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filename)
}

func init() {
	var (
		graphRoot         string
		jsonOutPath       string
		htmlPath          string
		summaryFlag       bool
		gapsFlag          bool
		annotatePath      string
		annotateStalePath string
	)

	writeRawJSON := func(w io.Writer, v any) error {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		return enc.Encode(v)
	}

	encodeRawJSON := func(v any) ([]byte, error) {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			return nil, err
		}
		return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
	}

	cmd := &cobra.Command{
		Use:   "graph",
		Short: "Derive the four-layer SSOT trace graph, gap report, and interactive HTML explorer",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rootFlag := graphRoot
			outJSON := jsonOutPath
			outHTML := htmlPath
			wantSummary := summaryFlag
			wantGaps := gapsFlag
			annPath := annotatePath
			stalePath := annotateStalePath

			repoArg := rootFlag
			if repoArg == "" {
				repoArg = Opts.Repo
			}
			repoRoot, err := config.ResolveRepo(repoArg)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			data, err := graph.Extract(repoRoot)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			if annPath != "" {
				notes, err := graph.LoadAnnotations(annPath, data)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				data.Note = &notes
			}

			if stalePath != "" {
				stale, err := graph.AnnotationStale(stalePath, data)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if err := writeRawJSON(cmd.OutOrStdout(), stale); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
			}

			if outJSON != "" {
				raw, err := encodeRawJSON(data)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if err := writeFileAtomic(outJSON, raw); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
			}

			if outHTML != "" {
				html, err := graph.RenderHTML(repoRoot, data)
				if err != nil {
					if errors.Is(err, graph.ErrMissingMermaid) {
						if Opts.JSON {
							return &ExitCodeError{Code: ExitError, Err: err}
						}
						fmt.Fprintln(cmd.OutOrStdout(), err.Error())
						return &ExitCodeError{Code: ExitError, Rendered: true}
					}
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if err := os.WriteFile(outHTML, []byte(html), 0o644); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
			}

			if wantGaps {
				if err := writeRawJSON(cmd.OutOrStdout(), data.Gaps); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
			}

			hasExplicitAction := outJSON != "" || outHTML != "" || wantGaps || stalePath != ""
			if Opts.JSON && !hasExplicitAction && !wantSummary {
				if err := writeRawJSON(cmd.OutOrStdout(), data); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if len(data.C.Errors) > 0 {
					return &ExitCodeError{Code: ExitViolations, Rendered: true}
				}
				return nil
			}

			if wantSummary || (!hasExplicitAction && !Opts.JSON) {
				fmt.Fprintln(cmd.OutOrStdout(), graph.Summary(data))
			}
			if len(data.C.Errors) > 0 {
				return &ExitCodeError{Code: ExitViolations, Rendered: true}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&graphRoot, "root", "", "Repository root (default: --repo or git top-level)")
	cmd.Flags().StringVar(&jsonOutPath, "json-out", "", "Write full SSOT graph JSON to path")
	cmd.Flags().StringVar(&htmlPath, "html", "", "Write single-file interactive HTML explorer to path")
	cmd.Flags().BoolVar(&summaryFlag, "summary", false, "Print raw node/edge scale and layer counts")
	cmd.Flags().BoolVar(&gapsFlag, "gaps", false, "Print coverage gaps JSON to stdout")
	cmd.Flags().StringVar(&annotatePath, "annotate", "", "Merge node annotations JSON file into graph output")
	cmd.Flags().StringVar(&annotateStalePath, "annotate-stale", "", "Print stale annotation keys and doc hashes JSON to stdout")

	RootCmd.AddCommand(cmd)
}
