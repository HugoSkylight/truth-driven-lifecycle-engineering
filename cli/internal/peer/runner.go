package peer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const DefaultRunTimeoutSec = 300

type FileState struct {
	Status string
	Size   int64
	Mtime  int64
}

type RepoSnapshot struct {
	IsGit bool
	Head  string
	Files map[string]FileState
}

func TakeSnapshot(dir string) RepoSnapshot {
	snap := RepoSnapshot{Files: map[string]FileState{}}
	if strings.TrimSpace(dir) == "" {
		return snap
	}
	statFile := func(rel string) (int64, int64) {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return -1, -1
		}
		return info.Size(), info.ModTime().UnixNano()
	}

	cmd := exec.Command("git", "--no-optional-locks", "-C", dir, "-c", "core.quotePath=false", "status", "--porcelain", "-uall", "-z")
	out, err := cmd.Output()
	if err == nil {
		snap.IsGit = true
		headOut, _ := exec.Command("git", "--no-optional-locks", "-C", dir, "rev-parse", "HEAD").Output()
		snap.Head = strings.TrimSpace(string(headOut))
		tokens := bytes.Split(out, []byte{0})
		for i := 0; i < len(tokens); i++ {
			tok := string(tokens[i])
			if len(tok) <= 3 {
				continue
			}
			st, rel := tok[:2], tok[3:]
			sz, mt := statFile(rel)
			snap.Files[rel] = FileState{Status: st, Size: sz, Mtime: mt}
			if (strings.Contains(st, "R") || strings.Contains(st, "C")) && i+1 < len(tokens) {
				i++
				oldRel := string(tokens[i])
				if oldRel != "" {
					osz, omt := statFile(oldRel)
					snap.Files[oldRel] = FileState{Status: st + "<-", Size: osz, Mtime: omt}
				}
			}
		}
		return snap
	}

	// Non-git fallback: walk immediate files excluding heavy/hidden dirs.
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "__pycache__", ".venv", "target":
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if info, serr := d.Info(); serr == nil {
			snap.Files[rel] = FileState{Size: info.Size(), Mtime: info.ModTime().UnixNano()}
		}
		return nil
	})
	return snap
}

func TouchedPaths(before, after RepoSnapshot) []string {
	seen := map[string]struct{}{}
	for k := range before.Files {
		seen[k] = struct{}{}
	}
	for k := range after.Files {
		seen[k] = struct{}{}
	}
	var changed []string
	for k := range seen {
		if before.Files[k] != after.Files[k] {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	return changed
}

type RunRequest struct {
	PeerID     string
	Dimension  string
	Mode       TrustMode
	Cwd        string
	Repo       string
	Prompt     string
	Model      string
	Effort     string
	Resume     string
	Self       string
	TimeoutSec int
	AllowOnce  bool
	Force      bool
	Now        time.Time
	Getenv     func(string) string
	LookPath   func(string) (string, error)
}

type RunResult struct {
	OK                bool          `json:"ok"`
	Status            string        `json:"status"`
	Peer              string        `json:"peer,omitempty"`
	Harness           string        `json:"harness,omitempty"`
	Transport         TransportKind `json:"transport,omitempty"`
	Dimension         string        `json:"dimension"`
	Mode              TrustMode     `json:"mode"`
	Answer            string        `json:"answer,omitempty"`
	SessionID         string        `json:"session_id,omitempty"`
	DurationMS        int64         `json:"duration_ms"`
	NeedsTrust        bool          `json:"needs_trust,omitempty"`
	FallbackPeer      string        `json:"fallback_peer,omitempty"`
	PriorsStale       bool          `json:"priors_stale,omitempty"`
	DeniedPermissions []string      `json:"denied_permissions,omitempty"`
	ReadOnlyViolation bool          `json:"read_only_violation,omitempty"`
	TouchedFiles      []string      `json:"touched_files,omitempty"`
	HeadChanged       bool          `json:"head_changed,omitempty"`
	Error             string        `json:"error,omitempty"`
}

func Run(ctx context.Context, cfgDir string, req RunRequest) (RunResult, error) {
	if err := ValidateSlug("dimension", req.Dimension); err != nil {
		return RunResult{}, err
	}
	mode := req.Mode
	if mode == "" {
		mode = ModeReadOnly
	}
	if mode != ModeReadOnly && mode != ModeIsolatedWrite {
		return RunResult{}, fmt.Errorf("invalid run mode %q (want read-only or isolated-write)", mode)
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return RunResult{}, errors.New("prompt must not be empty")
	}
	now := req.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cwd := req.Cwd
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return RunResult{}, err
		}
	}
	repo := req.Repo
	if repo == "" {
		repo = cwd
	}

	ranked, err := Rank(cfgDir, RankOptions{
		Dimension: req.Dimension,
		Mode:      mode,
		Repo:      repo,
		Self:      req.Self,
		Now:       now,
		Getenv:    req.Getenv,
		LookPath:  req.LookPath,
	})
	if err != nil {
		return RunResult{}, err
	}

	var chosen *RankedPeer
	var fallback string
	if req.PeerID != "" {
		for i := range ranked.Candidates {
			c := &ranked.Candidates[i]
			if c.Peer.ID == req.PeerID {
				chosen = c
			} else if c.Eligible && fallback == "" {
				fallback = c.Peer.ID
			}
		}
		if chosen == nil {
			return RunResult{
				OK:          false,
				Status:      "peer_unavailable",
				Peer:        req.PeerID,
				Dimension:   req.Dimension,
				Mode:        mode,
				PriorsStale: ranked.PriorsStale,
				Error:       fmt.Sprintf("peer %q is not available on this machine", req.PeerID),
			}, nil
		}
	} else {
		for i := range ranked.Candidates {
			c := &ranked.Candidates[i]
			if c.Eligible {
				if chosen == nil {
					chosen = c
				} else if fallback == "" {
					fallback = c.Peer.ID
				}
			}
		}
		// If no trusted candidate exists, surface the top NeedsTrust candidate for TOFU onboarding.
		if chosen == nil {
			for i := range ranked.Candidates {
				c := &ranked.Candidates[i]
				if c.NeedsTrust {
					chosen = c
					break
				}
			}
		}
		if chosen == nil {
			return RunResult{
				OK:          false,
				Status:      "no_peer_available",
				Dimension:   req.Dimension,
				Mode:        mode,
				PriorsStale: ranked.PriorsStale,
				Error:       "no eligible external peer available; fall back to current host",
			}, nil
		}
	}

	res := RunResult{
		Peer:         chosen.Peer.ID,
		Harness:      chosen.Peer.Harness,
		Transport:    chosen.Peer.Transport,
		Dimension:    req.Dimension,
		Mode:         mode,
		FallbackPeer: fallback,
		PriorsStale:  ranked.PriorsStale,
	}

	// 1. Fail-closed TOFU trust enforcement.
	if chosen.Trust == ModeDenied {
		res.Status = "trust_denied"
		res.Error = fmt.Sprintf("peer %q is explicitly denied in trust policy", chosen.Peer.ID)
		return res, nil
	}
	if !Allows(chosen.Trust, mode) && !req.AllowOnce {
		res.Status = "trust_required"
		res.NeedsTrust = true
		res.Error = fmt.Sprintf("peer %q is not trusted for %s mode; grant with `ssotctl peer trust grant %s --mode %s` or pass --allow-once", chosen.Peer.ID, mode, chosen.Peer.ID, mode)
		return res, nil
	}

	// 2. Cooldown guard.
	if chosen.CooldownRemainSec > 0 && !req.Force {
		res.Status = "cooldown"
		res.Error = fmt.Sprintf("peer %q is cooling down for %ds (%s)", chosen.Peer.ID, chosen.CooldownRemainSec, chosen.CooldownReason)
		return res, nil
	}

	// 3. Pre-run snapshot & clean-worktree gate for isolated-write.
	before := TakeSnapshot(cwd)
	if mode == ModeIsolatedWrite && before.IsGit && len(before.Files) > 0 && !req.Force {
		res.Status = "dirty_workspace"
		res.Error = fmt.Sprintf("isolated-write requires a clean git worktree (%d dirty file(s) in %s)", len(before.Files), cwd)
		return res, nil
	}

	timeoutSec := req.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = DefaultRunTimeoutSec
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	started := time.Now()
	var (
		answer     string
		sessionID  string
		deniedPerm []string
		callErr    error
	)

	bin := chosen.Peer.BinaryPath
	if bin == "" {
		bin = chosen.Peer.Command
	}

	switch chosen.Peer.Transport {
	case TransportACP:
		acpRes, err := RunACP(runCtx, ACPCallRequest{
			Command: bin,
			Args:    chosen.Peer.Args,
			Cwd:     cwd,
			Prompt:  req.Prompt,
			Mode:    mode,
			Model:   req.Model,
			Effort:  req.Effort,
			Resume:  req.Resume,
		})
		answer = acpRes.Answer
		sessionID = acpRes.SessionID
		deniedPerm = acpRes.DeniedPermissions
		callErr = err
	case TransportCLI:
		answer, sessionID, callErr = runCLIAdapter(runCtx, chosen.Peer, bin, cwd, req, mode)
	default:
		callErr = fmt.Errorf("unsupported transport %q", chosen.Peer.Transport)
	}

	durMS := time.Since(started).Milliseconds()
	res.DurationMS = durMS
	res.Answer = answer
	res.SessionID = sessionID
	res.DeniedPermissions = deniedPerm

	// 4. Post-run Git snapshot guardrail (double insurance for read-only).
	after := TakeSnapshot(cwd)
	touched := TouchedPaths(before, after)
	headChanged := before.IsGit && after.IsGit && before.Head != after.Head
	res.TouchedFiles = touched
	res.HeadChanged = headChanged

	if mode == ModeReadOnly && (headChanged || len(touched) > 0) {
		res.OK = false
		res.Status = "read_only_violation"
		res.ReadOnlyViolation = true
		res.Error = fmt.Sprintf("read-only guardrail triggered: head_changed=%v touched=%v", headChanged, touched)
		_ = RecordFailure(cfgDir, chosen.Peer.ID, "read_only_violation", DefaultCooldownSec, time.Now().UTC())
		_ = AppendTelemetry(cfgDir, TelemetryEntry{
			Timestamp:   time.Now().UTC(),
			Peer:        chosen.Peer.ID,
			Harness:     chosen.Peer.Harness,
			ModelFamily: chosen.Peer.ModelFamily,
			Dimension:   req.Dimension,
			Mode:        mode,
			OK:          false,
			DurationMS:  durMS,
			Repo:        repo,
			ErrorKind:   "read_only_violation",
		})
		return res, nil
	}

	if callErr != nil {
		res.OK = false
		res.Status = "execution_error"
		res.Error = callErr.Error()
		_ = RecordFailure(cfgDir, chosen.Peer.ID, callErr.Error(), DefaultCooldownSec, time.Now().UTC())
		_ = AppendTelemetry(cfgDir, TelemetryEntry{
			Timestamp:   time.Now().UTC(),
			Peer:        chosen.Peer.ID,
			Harness:     chosen.Peer.Harness,
			ModelFamily: chosen.Peer.ModelFamily,
			Dimension:   req.Dimension,
			Mode:        mode,
			OK:          false,
			DurationMS:  durMS,
			Repo:        repo,
			ErrorKind:   "execution_error",
		})
		return res, nil
	}

	res.OK = true
	res.Status = "ok"
	_ = ClearCooldown(cfgDir, chosen.Peer.ID)
	_ = AppendTelemetry(cfgDir, TelemetryEntry{
		Timestamp:   time.Now().UTC(),
		Peer:        chosen.Peer.ID,
		Harness:     chosen.Peer.Harness,
		ModelFamily: chosen.Peer.ModelFamily,
		Dimension:   req.Dimension,
		Mode:        mode,
		OK:          true,
		DurationMS:  durMS,
		Repo:        repo,
	})
	return res, nil
}

func runCLIAdapter(ctx context.Context, spec PeerSpec, bin, cwd string, req RunRequest, mode TrustMode) (string, string, error) {
	var args []string
	var stdinData []byte
	var outFile string

	switch spec.CLIKind {
	case "codex":
		sandbox := "read-only"
		if mode == ModeIsolatedWrite {
			sandbox = "workspace-write"
		}
		f, err := os.CreateTemp("", "ssotctl-codex-*")
		if err != nil {
			return "", "", err
		}
		outFile = f.Name()
		_ = f.Close()
		defer os.Remove(outFile)

		args = append(args, "exec")
		if req.Resume != "" {
			args = append(args, "resume")
		}
		args = append(args, "--skip-git-repo-check", "-c", fmt.Sprintf("sandbox_mode=%q", sandbox))
		if req.Model != "" {
			args = append(args, "-c", fmt.Sprintf("model=%q", req.Model))
		}
		if req.Effort != "" {
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", req.Effort))
		}
		args = append(args, "-o", outFile)
		if req.Resume != "" {
			args = append(args, req.Resume)
		}
		args = append(args, "-")
		stdinData = []byte(req.Prompt)

	case "claude":
		args = append(args, "-p", "--output-format", "json")
		if mode == ModeReadOnly {
			args = append(args, "--permission-mode", "plan", "--disallowedTools", "Edit,Write,NotebookEdit,Bash")
		}
		if req.Model != "" {
			args = append(args, "--model", req.Model)
		}
		if req.Effort != "" {
			args = append(args, "--effort", req.Effort)
		}
		if req.Resume != "" {
			args = append(args, "--resume", req.Resume)
		}
		stdinData = []byte(req.Prompt)

	case "agy":
		args = append(args, "-p", req.Prompt, "--output-format", "json")
		if req.Model != "" {
			args = append(args, "--model", req.Model)
		}
		if req.Effort != "" {
			args = append(args, "--effort", req.Effort)
		}
		if req.Resume != "" {
			args = append(args, "--conversation", req.Resume)
		}

	case "opencode":
		args = append(args, "run", req.Prompt)
		if req.Model != "" {
			args = append(args, "--model", req.Model)
		}

	default:
		// Generic custom CLI peer: pass configured args, feed prompt via stdin.
		args = append(args, spec.Args...)
		stdinData = []byte(req.Prompt)
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = cwd
	if stdinData != nil {
		cmd.Stdin = bytes.NewReader(stdinData)
	}
	stdoutBuf := &limitedBuffer{max: MaxACPOutputBytes}
	stderrBuf := &limitedBuffer{max: 64 * 1024}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	err := cmd.Run()
	stdoutText := strings.TrimSpace(stdoutBuf.Tail(MaxACPOutputBytes))
	stderrText := stderrBuf.Tail(400)

	if outFile != "" {
		if raw, rerr := os.ReadFile(outFile); rerr == nil && strings.TrimSpace(string(raw)) != "" {
			stdoutText = strings.TrimSpace(string(raw))
		}
	}
	if err != nil {
		detail := stderrText
		if detail == "" {
			detail = stdoutText
		}
		if len(detail) > 400 {
			detail = detail[len(detail)-400:]
		}
		return "", "", fmt.Errorf("cli %s failed: %w (%s)", spec.ID, err, detail)
	}

	// Parse structured JSON replies from claude / agy when present.
	if spec.CLIKind == "claude" || spec.CLIKind == "agy" {
		var obj map[string]any
		if json.Unmarshal([]byte(stdoutText), &obj) == nil {
			if isErr, _ := obj["is_error"].(bool); isErr {
				return "", "", fmt.Errorf("cli %s returned error: %v", spec.ID, obj["result"])
			}
			if resp, ok := obj["result"].(string); ok && strings.TrimSpace(resp) != "" {
				sid, _ := obj["session_id"].(string)
				return strings.TrimSpace(resp), sid, nil
			}
			if resp, ok := obj["response"].(string); ok && strings.TrimSpace(resp) != "" {
				sid, _ := obj["conversation_id"].(string)
				return strings.TrimSpace(resp), sid, nil
			}
		}
	}
	if stdoutText == "" {
		return "", "", fmt.Errorf("cli %s returned empty output", spec.ID)
	}
	return stdoutText, req.Resume, nil
}
