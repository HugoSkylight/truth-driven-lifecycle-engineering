package retro

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	DefaultDays        = 7
	DefaultLimit       = 20
	MaxJSONLineBytes   = 2 * 1024 * 1024
	ThrashStreakMin    = 8
	ZeroEditLongRunMin = 15
	HighToolErrorsMin  = 3
)

type ScanOptions struct {
	Repo      string
	AllRepos  bool
	Days      int
	Harnesses []string          // optional filter (e.g. claude, codex, omp, antigravity, custom labels)
	ExtraDirs map[string]string // custom label -> directory containing JSONL session logs
	SortBy    string            // "anomaly" (default) | "recent"
	Limit     int               // <=0 means unlimited
	Now       time.Time
	HomeDir   string
	Getenv    func(string) string
}

type SkippedSource struct {
	Harness string `json:"harness"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
}

type SessionSummary struct {
	Harness         string    `json:"harness"`
	SessionID       string    `json:"session_id"`
	Path            string    `json:"path"`
	Repo            string    `json:"repo,omitempty"`
	Repos           []string  `json:"repos,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
	SizeBytes       int64     `json:"size_bytes"`
	UserTurns       int       `json:"user_turns"`
	AssistantTurns  int       `json:"assistant_turns"`
	ToolCalls       int       `json:"tool_calls"`
	EditCalls       int       `json:"edit_calls"`
	ToolErrors      int       `json:"tool_errors"`
	AbortedTurns    int       `json:"aborted_turns"`
	MaxNoEditStreak int       `json:"max_no_edit_streak"`
	ReadOnly        bool      `json:"read_only,omitempty"`
	AnomalyScore    int       `json:"anomaly_score"`
	Signals         []string  `json:"signals,omitempty"`
}

type ScanResult struct {
	Repo             string           `json:"repo,omitempty"`
	AllRepos         bool             `json:"all_repos"`
	Days             int              `json:"days"`
	SortBy           string           `json:"sort_by"`
	ScannedHarnesses []string         `json:"scanned_harnesses"`
	SkippedSources   []SkippedSource  `json:"skipped_sources,omitempty"`
	TotalMatched     int              `json:"total_matched"`
	Sessions         []SessionSummary `json:"sessions"`
}

type sourceRoot struct {
	harness       string
	dir           string
	directSubPath string // when set, check <dir>/<entry>/<directSubPath> directly instead of walking
	fileMatch     func(rel string, name string) bool
}

var (
	codexExitNonZeroRe = regexp.MustCompile(`(?i)(?:exit\s*code\\?["']?\s*[:=]\s*([1-9]\d*)|\\?"exit_code\\?"\s*:\s*([1-9]\d*))`)
	slugRe             = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

	shellEditMarkers = [][]byte{
		[]byte("apply_patch"),
		[]byte("*** Update File:"),
		[]byte("*** Add File:"),
		[]byte("*** Delete File:"),
		[]byte("write_text("),
		[]byte("write_bytes("),
		[]byte("writeFile"),
		[]byte("os.WriteFile"),
		[]byte(".write("),
		[]byte("cat >"),
		[]byte("sed -i"),
		[]byte("perl -pi"),
		[]byte("git apply"),
		[]byte("git commit"),
		[]byte("gofmt -w"),
		[]byte("tee "),
	}

	explicitReadOnlyPhrases = []string{
		"read-only",
		"readonly",
		"只读",
		"不修改文件",
		"只报告不修复",
		"do not modify",
		"don't modify",
		"no edits",
		"review only",
		"audit only",
	}

	writeIntentPhrases = []string{
		"修复",
		"修改",
		"实施",
		"实现",
		"重构",
		"补测试",
		"改代码",
		"implement",
		"refactor",
		"fix ",
		"apply ",
		"git commit",
		"write code",
		"edit ",
	}

	reviewFramingPhrases = []string{
		"code-review",
		"review ",
		"审查",
		"评审",
		"audit",
		"verify closure",
		"design draft",
	}

	// Fast byte markers to skip high-volume telemetry/noise records before JSON unmarshaling.
	skipNoiseMarkers = [][]byte{
		[]byte(`"type":"token_count"`),
		[]byte(`"type": "token_count"`),
		[]byte(`"type":"token_usage_record"`),
		[]byte(`"type": "token_usage_record"`),
		[]byte(`"type":"world_state"`),
		[]byte(`"type": "world_state"`),
		[]byte(`"type":"api-request`),
		[]byte(`"type": "api-request`),
		[]byte(`"type":"file-history-snapshot"`),
		[]byte(`"type": "file-history-snapshot"`),
		[]byte(`"type":"model_usage"`),
		[]byte(`"type": "model_usage"`),
		[]byte(`"type":"cost-state"`),
		[]byte(`"type": "cost-state"`),
		[]byte(`"type":"custom"`),
		[]byte(`"type": "custom"`),
		[]byte(`"type":"custom_message"`),
		[]byte(`"type": "custom_message"`),
	}
)

func ValidateHarnessFilter(name string) error {
	if !slugRe.MatchString(name) {
		return fmt.Errorf("invalid harness name %q", name)
	}
	return nil
}

func ScanSessions(opts ScanOptions) (ScanResult, error) {
	if opts.Days < 0 {
		return ScanResult{}, fmt.Errorf("days %d must be >= 0", opts.Days)
	}
	sortBy := strings.TrimSpace(opts.SortBy)
	if sortBy == "" {
		sortBy = "anomaly"
	}
	if sortBy != "anomaly" && sortBy != "recent" {
		return ScanResult{}, fmt.Errorf("invalid sort %q (want anomaly or recent)", sortBy)
	}

	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	home := strings.TrimSpace(opts.HomeDir)
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return ScanResult{}, fmt.Errorf("resolve home dir: %w", err)
		}
		home = h
	}

	repoFilter := ""
	if !opts.AllRepos {
		repoFilter = canonicalPath(opts.Repo)
		if repoFilter == "" {
			return ScanResult{}, errors.New("repo path is required unless all-repos is set")
		}
	}

	allow := map[string]bool{}
	for _, h := range opts.Harnesses {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" || h == "all" {
			continue
		}
		if err := ValidateHarnessFilter(h); err != nil {
			return ScanResult{}, err
		}
		allow[h] = true
	}
	isAllowed := func(h string) bool {
		return len(allow) == 0 || allow[h]
	}

	var cutoff time.Time
	if opts.Days > 0 {
		cutoff = now.Add(-time.Duration(opts.Days) * 24 * time.Hour)
	}

	roots, skipped := discoverSessionRoots(home, getenv, opts.ExtraDirs, isAllowed)
	scannedSet := map[string]bool{}

	type workItem struct {
		harness string
		file    candidateFile
	}
	var items []workItem
	for _, root := range roots {
		scannedSet[root.harness] = true
		for _, f := range collectJSONLFiles(root, cutoff) {
			items = append(items, workItem{harness: root.harness, file: f})
		}
	}

	workers := runtime.GOMAXPROCS(0)
	if workers < 2 {
		workers = 2
	}
	if workers > 8 {
		workers = 8
	}
	if len(items) < workers {
		workers = len(items)
	}

	var (
		mu      sync.Mutex
		matched []SessionSummary
	)
	if workers > 0 {
		ch := make(chan workItem, len(items))
		for _, it := range items {
			ch <- it
		}
		close(ch)

		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				for it := range ch {
					sum, ok := parseSessionFile(it.harness, it.file.path, it.file.info, repoFilter)
					if !ok {
						continue
					}
					if repoFilter != "" && !sessionMatchesRepo(sum, repoFilter) {
						continue
					}
					if repoFilter != "" {
						sum.Repo = repoFilter
					}
					mu.Lock()
					matched = append(matched, sum)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
	}

	sort.Slice(matched, func(i, j int) bool {
		if sortBy == "recent" {
			if !matched[i].UpdatedAt.Equal(matched[j].UpdatedAt) {
				return matched[i].UpdatedAt.After(matched[j].UpdatedAt)
			}
			return matched[i].AnomalyScore > matched[j].AnomalyScore
		}
		if matched[i].AnomalyScore != matched[j].AnomalyScore {
			return matched[i].AnomalyScore > matched[j].AnomalyScore
		}
		if !matched[i].UpdatedAt.Equal(matched[j].UpdatedAt) {
			return matched[i].UpdatedAt.After(matched[j].UpdatedAt)
		}
		return matched[i].Path < matched[j].Path
	})

	totalMatched := len(matched)
	if opts.Limit > 0 && len(matched) > opts.Limit {
		matched = matched[:opts.Limit]
	}

	scanned := make([]string, 0, len(scannedSet))
	for h := range scannedSet {
		scanned = append(scanned, h)
	}
	sort.Strings(scanned)
	sort.Slice(skipped, func(i, j int) bool {
		if skipped[i].Harness != skipped[j].Harness {
			return skipped[i].Harness < skipped[j].Harness
		}
		return skipped[i].Path < skipped[j].Path
	})

	return ScanResult{
		Repo:             repoFilter,
		AllRepos:         opts.AllRepos,
		Days:             opts.Days,
		SortBy:           sortBy,
		ScannedHarnesses: scanned,
		SkippedSources:   skipped,
		TotalMatched:     totalMatched,
		Sessions:         matched,
	}, nil
}

func discoverSessionRoots(home string, getenv func(string) string, extraDirs map[string]string, isAllowed func(string) bool) ([]sourceRoot, []SkippedSource) {
	var roots []sourceRoot
	var skipped []SkippedSource

	claudeBase := strings.TrimSpace(getenv("CLAUDE_CONFIG_DIR"))
	if claudeBase == "" {
		claudeBase = filepath.Join(home, ".claude")
	}
	codexBase := strings.TrimSpace(getenv("CODEX_HOME"))
	if codexBase == "" {
		codexBase = filepath.Join(home, ".codex")
	}
	ompBase := strings.TrimSpace(getenv("OMP_AGENT_DIR"))
	if ompBase == "" {
		ompBase = filepath.Join(home, ".omp", "agent")
	}
	agyBase := strings.TrimSpace(getenv("ANTIGRAVITY_HOME"))
	if agyBase == "" {
		agyBase = filepath.Join(home, ".gemini", "antigravity")
	}
	xdgData := strings.TrimSpace(getenv("XDG_DATA_HOME"))
	if xdgData == "" {
		xdgData = filepath.Join(home, ".local", "share")
	}

	builtins := []sourceRoot{
		{
			harness: "claude",
			dir:     filepath.Join(claudeBase, "projects"),
			fileMatch: func(rel, name string) bool {
				if !strings.HasSuffix(name, ".jsonl") {
					return false
				}
				return !strings.Contains(filepath.ToSlash(rel), "/subagents/")
			},
		},
		{
			harness: "codex",
			dir:     filepath.Join(codexBase, "sessions"),
			fileMatch: func(_, name string) bool {
				return strings.HasSuffix(name, ".jsonl")
			},
		},
		{
			harness: "omp",
			dir:     filepath.Join(ompBase, "sessions"),
			fileMatch: func(_, name string) bool {
				return strings.HasSuffix(name, ".jsonl")
			},
		},
		{
			harness:       "antigravity",
			dir:           filepath.Join(agyBase, "brain"),
			directSubPath: filepath.Join(".system_generated", "logs", "transcript.jsonl"),
		},
	}

	for _, r := range builtins {
		if !isAllowed(r.harness) {
			continue
		}
		if info, err := os.Stat(r.dir); err == nil && info.IsDir() {
			roots = append(roots, r)
		}
	}

	if isAllowed("opencode") {
		ocDir := filepath.Join(xdgData, "opencode")
		if entries, err := os.ReadDir(ocDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && (strings.HasSuffix(e.Name(), ".db") || strings.HasSuffix(e.Name(), ".sqlite")) {
					skipped = append(skipped, SkippedSource{
						Harness: "opencode",
						Path:    filepath.Join(ocDir, e.Name()),
						Reason:  "sqlite_not_indexed",
					})
					break
				}
			}
		}
	}

	extraKeys := make([]string, 0, len(extraDirs))
	for k := range extraDirs {
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)
	for _, label := range extraKeys {
		norm := strings.ToLower(strings.TrimSpace(label))
		if norm == "" || !isAllowed(norm) {
			continue
		}
		dir := strings.TrimSpace(extraDirs[label])
		if dir == "" {
			continue
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			roots = append(roots, sourceRoot{
				harness: norm,
				dir:     dir,
				fileMatch: func(_, name string) bool {
					return strings.HasSuffix(name, ".jsonl")
				},
			})
		} else {
			skipped = append(skipped, SkippedSource{
				Harness: norm,
				Path:    dir,
				Reason:  "dir_not_found",
			})
		}
	}

	return roots, skipped
}

type candidateFile struct {
	path string
	info fs.FileInfo
}

func collectJSONLFiles(root sourceRoot, cutoff time.Time) []candidateFile {
	var out []candidateFile

	// Fast O(N) direct probe for fixed-layout directories (e.g. Antigravity brain/<id>/.system_generated/logs/transcript.jsonl).
	if root.directSubPath != "" {
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
				continue
			}
			p := filepath.Join(root.dir, e.Name(), root.directSubPath)
			info, err := os.Lstat(p)
			if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() || info.Size() == 0 {
				continue
			}
			if !cutoff.IsZero() && info.ModTime().Before(cutoff) {
				continue
			}
			out = append(out, candidateFile{path: p, info: info})
		}
		return out
	}

	_ = filepath.WalkDir(root.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root.dir, p)
		if err != nil {
			return nil
		}
		if !root.fileMatch(rel, d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() == 0 {
			return nil
		}
		if !cutoff.IsZero() && info.ModTime().Before(cutoff) {
			return nil
		}
		out = append(out, candidateFile{path: p, info: info})
		return nil
	})
	return out
}

// Compact typed envelope for fast streaming JSONL decode (avoids map[string]any allocations on multi-MB logs).
type jsonlRecord struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	SessionID string          `json:"sessionId"`
	Cwd       string          `json:"cwd"`
	Status    string          `json:"status"`
	ExitCode  *int            `json:"exit_code"`
	Content   json.RawMessage `json:"content"`

	ToolCalls []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"tool_calls"`

	Payload *struct {
		Type                  string          `json:"type"`
		ID                    string          `json:"id"`
		SessionID             string          `json:"session_id"`
		Cwd                   string          `json:"cwd"`
		RuntimeWorkspaceRoots []string        `json:"runtime_workspace_roots"`
		Role                  string          `json:"role"`
		Name                  string          `json:"name"`
		Status                string          `json:"status"`
		Content               json.RawMessage `json:"content"`
		Input                 json.RawMessage `json:"input"`
		Output                json.RawMessage `json:"output"`
	} `json:"payload"`

	Message *struct {
		Role    string          `json:"role"`
		IsError bool            `json:"isError"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	IsError   bool            `json:"is_error"`
	Input     json.RawMessage `json:"input"`
	Arguments json.RawMessage `json:"arguments"`
}

type agyToolArgs struct {
	Cwd           string `json:"cwd"`
	CwdUpper      string `json:"Cwd"`
	Path          string `json:"path"`
	PathUpper     string `json:"Path"`
	TargetFile    string `json:"TargetFile"`
	DirectoryPath string `json:"DirectoryPath"`
	SearchPath    string `json:"SearchPath"`
}

type sessionAcc struct {
	sessionID       string
	firstPrompt     string
	repos           map[string]struct{}
	headerCwdSeen   bool
	userTurns       int
	assistantTurns  int
	toolCalls       int
	editCalls       int
	toolErrors      int
	abortedTurns    int
	curNoEditStreak int
	maxNoEditStreak int
	parsedLines     int
}

func (a *sessionAcc) setFirstPrompt(raw json.RawMessage) {
	if a.firstPrompt != "" || len(raw) == 0 {
		return
	}
	txt := extractPromptText(raw)
	if txt != "" {
		if len(txt) > 1024 {
			txt = txt[:1024]
		}
		a.firstPrompt = txt
	}
}

func (a *sessionAcc) addRepo(raw string) {
	c := canonicalPath(raw)
	if c == "" {
		return
	}
	if a.repos == nil {
		a.repos = map[string]struct{}{}
	}
	a.repos[c] = struct{}{}
}

func (a *sessionAcc) matchesRepo(repoFilter string) bool {
	if repoFilter == "" {
		return true
	}
	prefix := repoFilter + "/"
	for r := range a.repos {
		if r == repoFilter || strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

func (a *sessionAcc) recordTurnTools(totalTools, editTools int) {
	a.toolCalls += totalTools
	a.editCalls += editTools
	if totalTools == 0 {
		return
	}
	if editTools > 0 {
		a.curNoEditStreak = 0
		return
	}
	a.curNoEditStreak++
	if a.curNoEditStreak > a.maxNoEditStreak {
		a.maxNoEditStreak = a.curNoEditStreak
	}
}

func isSkippableNoiseLine(raw []byte) bool {
	// Only inspect prefix where "type" normally appears (or up to 512B) to avoid scanning huge blobs.
	probe := raw
	if len(probe) > 512 {
		probe = probe[:512]
	}
	for _, marker := range skipNoiseMarkers {
		if bytes.Contains(probe, marker) {
			return true
		}
	}
	return false
}

func parseSessionFile(harness, path string, info fs.FileInfo, repoFilter string) (SessionSummary, bool) {
	f, err := os.Open(path)
	if err != nil {
		return SessionSummary{}, false
	}
	defer f.Close()

	// Single-cwd harnesses (codex, omp, claude) declare cwd in the header; bail out early if it doesn't match repoFilter!
	canBailEarly := repoFilter != "" && (harness == "codex" || harness == "omp" || harness == "claude")

	acc := &sessionAcc{}
	reader := bufio.NewReaderSize(f, 128*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 && len(line) <= MaxJSONLineBytes {
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' && !isSkippableNoiseLine(trimmed) {
				processLine(harness, trimmed, acc)
				if canBailEarly && acc.headerCwdSeen && !acc.matchesRepo(repoFilter) {
					return SessionSummary{}, false
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			break
		}
	}

	if acc.parsedLines == 0 {
		return SessionSummary{}, false
	}

	sessionID := acc.sessionID
	if sessionID == "" {
		sessionID = deriveSessionID(harness, path)
	}

	repos := make([]string, 0, len(acc.repos))
	for r := range acc.repos {
		repos = append(repos, r)
	}
	sort.Strings(repos)

	primaryRepo := ""
	if len(repos) > 0 {
		primaryRepo = repos[0]
	}

	readOnly := isReadOnlySession(path, acc.firstPrompt, acc.editCalls)
	signals, score := computeSignals(acc, readOnly)
	return SessionSummary{
		Harness:         harness,
		SessionID:       sessionID,
		Path:            filepath.ToSlash(path),
		Repo:            primaryRepo,
		Repos:           repos,
		UpdatedAt:       info.ModTime().UTC(),
		SizeBytes:       info.Size(),
		UserTurns:       acc.userTurns,
		AssistantTurns:  acc.assistantTurns,
		ToolCalls:       acc.toolCalls,
		EditCalls:       acc.editCalls,
		ToolErrors:      acc.toolErrors,
		AbortedTurns:    acc.abortedTurns,
		MaxNoEditStreak: acc.maxNoEditStreak,
		ReadOnly:        readOnly,
		AnomalyScore:    score,
		Signals:         signals,
	}, true
}

func processLine(harness string, raw []byte, acc *sessionAcc) {
	var rec jsonlRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return
	}
	acc.parsedLines++

	if acc.sessionID == "" {
		if rec.SessionID != "" {
			acc.sessionID = rec.SessionID
		} else if rec.Type == "session" && rec.ID != "" {
			acc.sessionID = rec.ID
		}
	}

	if rec.Cwd != "" {
		acc.addRepo(rec.Cwd)
		if harness == "omp" || harness == "claude" {
			acc.headerCwdSeen = true
		}
	}

	// 1. Antigravity transcript format.
	switch rec.Type {
	case "USER_INPUT":
		acc.userTurns++
		acc.setFirstPrompt(rec.Content)
		return
	case "PLANNER_RESPONSE":
		acc.assistantTurns++
		total, edits := 0, 0
		for _, tc := range rec.ToolCalls {
			if tc.Name == "" {
				continue
			}
			total++
			if isEditTool(tc.Name) || isShellOrEvalEdit(tc.Name, tc.Args) {
				edits++
			}
			extractPathsFromArgsRaw(tc.Args, acc)
		}
		acc.recordTurnTools(total, edits)
		return
	case "GENERIC":
		if rec.ExitCode != nil && *rec.ExitCode != 0 {
			acc.toolErrors++
		} else if rec.Status == "ERROR" || rec.Status == "FAILED" {
			acc.toolErrors++
		}
		return
	}

	// 2. Codex rollout format.
	if rec.Payload != nil {
		p := rec.Payload
		if rec.Type == "session_meta" {
			if acc.sessionID == "" {
				if p.ID != "" {
					acc.sessionID = p.ID
				} else if p.SessionID != "" {
					acc.sessionID = p.SessionID
				}
			}
			if p.Cwd != "" {
				acc.addRepo(p.Cwd)
				acc.headerCwdSeen = true
			}
			for _, r := range p.RuntimeWorkspaceRoots {
				if r != "" {
					acc.addRepo(r)
					acc.headerCwdSeen = true
				}
			}
			return
		}
		if rec.Type == "turn_context" {
			if p.Cwd != "" {
				acc.addRepo(p.Cwd)
			}
			return
		}
		switch p.Type {
		case "turn_aborted":
			acc.abortedTurns++
		case "message":
			if p.Role == "user" {
				acc.userTurns++
				acc.setFirstPrompt(p.Content)
			} else if p.Role == "assistant" {
				acc.assistantTurns++
			}
		case "custom_tool_call", "function_call":
			edits := 0
			if isEditTool(p.Name) || isShellOrEvalEdit(p.Name, p.Input) {
				edits = 1
			}
			acc.recordTurnTools(1, edits)
			if p.Status == "failed" || p.Status == "error" {
				acc.toolErrors++
			}
		case "custom_tool_call_output", "function_call_output":
			if len(p.Output) > 0 && codexExitNonZeroRe.Match(p.Output) {
				acc.toolErrors++
			}
		}
		return
	}

	// 3. Claude Code & OMP message format.
	if rec.Message != nil {
		m := rec.Message
		switch m.Role {
		case "user":
			hasToolResult := false
			if len(m.Content) > 0 && m.Content[0] == '[' {
				var blocks []contentBlock
				if json.Unmarshal(m.Content, &blocks) == nil {
					for _, b := range blocks {
						if b.Type == "tool_result" {
							hasToolResult = true
							if b.IsError {
								acc.toolErrors++
							}
						}
					}
				}
			}
			if !hasToolResult {
				acc.userTurns++
				acc.setFirstPrompt(m.Content)
			}
		case "assistant":
			acc.assistantTurns++
			if len(m.Content) > 0 && m.Content[0] == '[' {
				var blocks []contentBlock
				if json.Unmarshal(m.Content, &blocks) == nil {
					total, edits := 0, 0
					for _, b := range blocks {
						if b.Type == "tool_use" || b.Type == "toolCall" {
							total++
							payload := b.Arguments
							if len(payload) == 0 {
								payload = b.Input
							}
							if isEditTool(b.Name) || isShellOrEvalEdit(b.Name, payload) {
								edits++
							}
						}
					}
					acc.recordTurnTools(total, edits)
				}
			}
		case "toolResult":
			if m.IsError {
				acc.toolErrors++
			}
		}
		return
	}
}

func extractPathsFromArgsRaw(raw json.RawMessage, acc *sessionAcc) {
	if len(raw) == 0 || raw[0] != '{' {
		return
	}
	var a agyToolArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return
	}
	for _, v := range []string{a.Cwd, a.CwdUpper, a.Path, a.PathUpper, a.TargetFile, a.DirectoryPath, a.SearchPath} {
		v = strings.TrimSpace(strings.Trim(v, `"`))
		if v != "" && filepath.IsAbs(v) {
			acc.addRepo(v)
		}
	}
}

func extractPromptText(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if json.Unmarshal(trimmed, &s) == nil {
			return strings.TrimSpace(s)
		}
		return ""
	}
	if trimmed[0] == '[' {
		var blocks []contentBlock
		if json.Unmarshal(trimmed, &blocks) == nil {
			var parts []string
			for _, b := range blocks {
				if (b.Type == "text" || b.Type == "input_text" || b.Type == "") && strings.TrimSpace(b.Text) != "" {
					parts = append(parts, strings.TrimSpace(b.Text))
				}
			}
			return strings.TrimSpace(strings.Join(parts, " "))
		}
	}
	return ""
}

func isShellOrEvalTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "exec", "bash", "sh", "shell", "shell_command", "run_command", "eval", "python", "python3":
		return true
	default:
		return false
	}
}

func isShellOrEvalEdit(toolName string, input json.RawMessage) bool {
	if len(input) == 0 || !isShellOrEvalTool(toolName) {
		return false
	}
	for _, m := range shellEditMarkers {
		if bytes.Contains(input, m) {
			return true
		}
	}
	if bytes.Contains(input, []byte("cat <<")) && (bytes.Contains(input, []byte(" > ")) || bytes.Contains(input, []byte(" >> ")) || bytes.Contains(input, []byte(">"))) {
		return true
	}
	if bytes.Contains(input, []byte("open(")) &&
		(bytes.Contains(input, []byte("'w'")) || bytes.Contains(input, []byte(`\"w\"`)) ||
			bytes.Contains(input, []byte("'a'")) || bytes.Contains(input, []byte(`\"a\"`))) {
		return true
	}
	return false
}

func isReadOnlySession(path, firstPrompt string, editCalls int) bool {
	if editCalls > 0 {
		return false
	}
	prompt := strings.ToLower(strings.TrimSpace(firstPrompt))
	for _, p := range explicitReadOnlyPhrases {
		if strings.Contains(prompt, p) {
			return true
		}
	}

	base := strings.ToLower(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	for _, w := range writeIntentPhrases {
		if strings.Contains(prompt, w) {
			return false
		}
	}
	for _, w := range []string{"fix", "impl", "edit", "write", "build", "refactor"} {
		if strings.Contains(base, w) {
			return false
		}
	}
	for _, r := range reviewFramingPhrases {
		if strings.Contains(prompt, r) {
			return true
		}
	}
	if !strings.HasPrefix(base, "rollout-") && base != "transcript" {
		for _, r := range []string{"review", "audit", "explore", "research"} {
			if strings.Contains(base, r) {
				return true
			}
		}
	}
	return false
}

func isEditTool(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	switch n {
	case "edit", "write", "edit_file", "write_file", "apply_patch", "patch",
		"multiedit", "multi_edit", "notebookedit", "notebook_edit",
		"create_file", "delete_file", "str_replace",
		"replace_file_content", "multi_replace_file_content",
		"apply_edits", "fast_apply_edits", "mcp_agy-fast_fast_apply_edits":
		return true
	}
	return strings.Contains(n, "apply_edits") || strings.Contains(n, "apply_patch") || strings.Contains(n, "write_to_file")
}

func computeSignals(acc *sessionAcc, readOnly bool) ([]string, int) {
	var signals []string
	score := acc.toolErrors*2 + acc.abortedTurns*5
	if !readOnly {
		if acc.maxNoEditStreak >= ThrashStreakMin {
			signals = append(signals, "exploration_thrash")
			score += (acc.maxNoEditStreak - ThrashStreakMin + 1) * 2
		}
		if acc.toolCalls >= ZeroEditLongRunMin && acc.editCalls == 0 {
			signals = append(signals, "zero_edit_long_run")
			score += 5
		}
	}
	if acc.toolErrors >= HighToolErrorsMin {
		signals = append(signals, "high_tool_errors")
	}
	if acc.abortedTurns > 0 {
		signals = append(signals, "turn_aborted")
	}
	return signals, score
}

func sessionMatchesRepo(sum SessionSummary, repoFilter string) bool {
	if repoFilter == "" {
		return true
	}
	prefix := repoFilter + "/"
	for _, r := range sum.Repos {
		if r == repoFilter || strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

func deriveSessionID(harness, path string) string {
	if harness == "antigravity" {
		return filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path))))
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// canonicalPath resolves symlinks even when the target file no longer exists
// (e.g. deleted files under /var -> /private/var on macOS) by resolving the deepest existing ancestor.
func canonicalPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.ToSlash(filepath.Clean(p))
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.ToSlash(filepath.Clean(real))
	}
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				real = filepath.Join(real, tail[i])
			}
			return filepath.ToSlash(filepath.Clean(real))
		}
	}
	return filepath.ToSlash(filepath.Clean(abs))
}
