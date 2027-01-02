package peer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHelperACPServer acts as a local mock ACP v1 stdio server when invoked
// with TDLE_ACP_HELPER=1, supporting configOptions/models probe, read-only
// permission tests, rate_limit/auth/config error simulation, and streaming chunks.
func TestHelperACPServer(t *testing.T) {
	if os.Getenv("TDLE_ACP_HELPER") != "1" {
		return
	}
	behavior := os.Getenv("TDLE_ACP_BEHAVIOR")
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 16*1024), 1024*1024)
	write := func(v any) {
		raw, _ := json.Marshal(v)
		fmt.Fprintln(os.Stdout, string(raw))
	}
	var pendingPromptID any
	var sawDenied bool
	for sc.Scan() {
		var env rpcEnvelope
		if err := json.Unmarshal(sc.Bytes(), &env); err != nil {
			continue
		}
		var id any
		_ = json.Unmarshal(env.ID, &id)

		switch env.Method {
		case "initialize":
			if behavior == "eof_init" {
				os.Exit(1)
			}
			write(map[string]any{
				"jsonrpc": "2.0",
				"id":      id,
				"result": map[string]any{
					"protocolVersion": 1,
					"agentInfo":       map[string]any{"name": "mock-acp", "version": "1.2.3"},
					"agentCapabilities": map[string]any{
						"loadSession": true,
					},
				},
			})
		case "session/new":
			switch behavior {
			case "auth_error":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"error":   map[string]any{"code": -32000, "message": "Authentication required"},
				})
				continue
			case "config_error":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"error":   map[string]any{"code": -32603, "message": "Internal error", "data": "failed to parse config.toml"},
				})
				continue
			case "legacy_models":
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result": map[string]any{
						"sessionId": "sess-legacy",
						"models": map[string]any{
							"currentModelId": "gemini-3.8-flash-high",
							"availableModels": []map[string]any{
								{"modelId": "gemini-3.8-flash-high"},
								{"modelId": "gemini-3.5-flash"},
							},
						},
						"modes": map[string]any{"currentModeId": "default"},
					},
				})
				continue
			default:
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result": map[string]any{
						"sessionId": "sess-helper-1",
						"configOptions": []map[string]any{
							{
								"id":           "model",
								"category":     "model",
								"currentValue": "magpie/codex/gpt-6.3-astra",
								"options": []map[string]any{
									{"value": "magpie/codex/gpt-6.3-astra"},
									{"value": "claude-opus-5.5"},
								},
							},
							{
								"id":           "thinking",
								"category":     "thought_level",
								"currentValue": "high",
							},
							{
								"id":           "mode",
								"category":     "mode",
								"currentValue": "default",
							},
						},
					},
				})
			}
		case "session/set_model", "session/set_config_option":
			write(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		case "session/prompt":
			pendingPromptID = id
			if behavior == "rate_limit_with_dirty" {
				// Emit partial output, touch a file (simulating concurrent workspace change), then fail with 429.
				write(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content":       map[string]any{"type": "text", "text": "partial before limit"},
						},
					},
				})
				_ = os.WriteFile("concurrent.txt", []byte("external-change"), 0o644)
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      pendingPromptID,
					"error":   map[string]any{"code": -32029, "message": "HTTP 429 rate limit exceeded"},
				})
				pendingPromptID = nil
				continue
			}
			if behavior == "mutate" {
				_ = os.WriteFile("leaked.txt", []byte("oops"), 0o644)
			}
			// Request a write permission first to verify read-only client denies it.
			write(map[string]any{
				"jsonrpc": "2.0",
				"id":      "perm-1",
				"method":  "session/request_permission",
				"params": map[string]any{
					"toolCall": map[string]any{"kind": "edit", "title": "Write secret.txt"},
					"options": []map[string]any{
						{"optionId": "allow", "kind": "allow_once"},
						{"optionId": "deny", "kind": "reject_once"},
					},
				},
			})
		default:
			// Handle client response to perm-1.
			if env.Method == "" && pendingPromptID != nil {
				var res struct {
					Outcome struct {
						Outcome  string `json:"outcome"`
						OptionID string `json:"optionId"`
					} `json:"outcome"`
				}
				_ = json.Unmarshal(env.Result, &res)
				if res.Outcome.OptionID == "deny" || res.Outcome.Outcome == "cancelled" {
					sawDenied = true
				}
				write(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content":       map[string]any{"type": "text", "text": fmt.Sprintf("helper answer (denied=%v)", sawDenied)},
						},
					},
				})
				write(map[string]any{
					"jsonrpc": "2.0",
					"id":      pendingPromptID,
					"result":  map[string]any{"stopReason": "end_turn"},
				})
				pendingPromptID = nil
			}
		}
	}
	os.Exit(0)
}

func TestTrustFailClosedAndScopePrecedence(t *testing.T) {
	cfgDir := t.TempDir()
	repoA := t.TempDir()
	repoB := t.TempDir()
	now := time.Now().UTC()

	tf, err := LoadTrust(cfgDir)
	if err != nil {
		t.Fatalf("LoadTrust empty: %v", err)
	}
	if got := tf.EffectiveTrust(repoA, "codex"); got != ModeUntrusted {
		t.Fatalf("expected untrusted by default, got %s", got)
	}
	if Allows(ModeUntrusted, ModeReadOnly) {
		t.Fatalf("untrusted must not allow read-only")
	}

	if _, err := SetTrust(cfgDir, "global", "", "codex", ModeReadOnly, "ok", now); err != nil {
		t.Fatalf("SetTrust global: %v", err)
	}
	if _, err := SetTrust(cfgDir, "repo", repoA, "codex", ModeDenied, "sensitive repo", now); err != nil {
		t.Fatalf("SetTrust repo deny: %v", err)
	}
	tf, err = LoadTrust(cfgDir)
	if err != nil {
		t.Fatalf("reload trust: %v", err)
	}
	if got := tf.EffectiveTrust(repoA, "codex"); got != ModeDenied {
		t.Fatalf("repo scope must override global: got %s", got)
	}
	if got := tf.EffectiveTrust(repoB, "codex"); got != ModeReadOnly {
		t.Fatalf("repoB should inherit global read-only: got %s", got)
	}
	if Allows(ModeReadOnly, ModeIsolatedWrite) {
		t.Fatalf("read-only must not permit isolated-write")
	}
}

func TestDetectSelfAndOmpBuiltinDiscovery(t *testing.T) {
	cfgDir := t.TempDir()
	lookPath := func(bin string) (string, error) {
		switch bin {
		case "omp", "codex-acp", "claude":
			return "/mock/bin/" + bin, nil
		default:
			return "", errors.New("not found")
		}
	}
	env := func(k string) string {
		if k == "ANTIGRAVITY_CONVERSATION_ID" {
			return "conv-123"
		}
		return ""
	}

	res, err := Discover(cfgDir, DiscoverOptions{
		Refresh:  true,
		Getenv:   env,
		LookPath: lookPath,
	})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if res.Self != "antigravity" {
		t.Fatalf("expected self=antigravity, got %q", res.Self)
	}
	foundOmp := false
	for _, p := range res.Peers {
		if p.ID == "omp" && p.Available && p.Transport == TransportACP && len(p.Args) == 1 && p.Args[0] == "--mode=acp" {
			foundOmp = true
		}
	}
	if !foundOmp {
		t.Fatalf("expected builtin omp ACP peer to be discovered: %+v", res.Peers)
	}
}

func TestClassifyError(t *testing.T) {
	cases := []struct {
		err  string
		want string
	}{
		{"HTTP 429 rate limit exceeded", "rate_limit"},
		{"usage limit reached", "rate_limit"},
		{"acp session/prompt timed out or cancelled: context deadline exceeded", "timeout"},
		{"acp session/new error (-32000) Authentication required", "auth"},
		{"failed to parse config.toml", "config_error"},
		{"something else broke", "execution_error"},
	}
	for _, tc := range cases {
		if got := ClassifyError(errors.New(tc.err)); got != tc.want {
			t.Errorf("ClassifyError(%q) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestProbeACPConfigOptionsAndLegacyModels(t *testing.T) {
	t.Setenv("TDLE_ACP_HELPER", "1")
	selfBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()

	// 1. configOptions style (omp / opencode)
	t.Setenv("TDLE_ACP_BEHAVIOR", "")
	pr, err := ProbeACP(context.Background(), selfBin, []string{"-test.run=^TestHelperACPServer$"}, cwd)
	if err != nil {
		t.Fatalf("ProbeACP configOptions failed: %v", err)
	}
	if pr.CurrentModel != "magpie/codex/gpt-6.3-astra" || pr.CurrentEffort != "high" || pr.AvailableModelsCount != 2 {
		t.Fatalf("unexpected configOptions probe result: %+v", pr)
	}
	if pr.AgentVersion != "1.2.3" {
		t.Fatalf("expected agent version 1.2.3, got %q", pr.AgentVersion)
	}

	// 2. legacy models style (gemini)
	t.Setenv("TDLE_ACP_BEHAVIOR", "legacy_models")
	pr2, err := ProbeACP(context.Background(), selfBin, []string{"-test.run=^TestHelperACPServer$"}, cwd)
	if err != nil {
		t.Fatalf("ProbeACP legacy_models failed: %v", err)
	}
	if pr2.CurrentModel != "gemini-3.8-flash-high" || pr2.AvailableModelsCount != 2 {
		t.Fatalf("unexpected legacy models probe result: %+v", pr2)
	}

	// 3. auth error classified cleanly
	t.Setenv("TDLE_ACP_BEHAVIOR", "auth_error")
	_, err = ProbeACP(context.Background(), selfBin, []string{"-test.run=^TestHelperACPServer$"}, cwd)
	if err == nil || ClassifyError(err) != "auth" {
		t.Fatalf("expected auth error, got %v (kind=%s)", err, ClassifyError(err))
	}
}

func TestProbeConcurrentReadyAndDownSorting(t *testing.T) {
	t.Setenv("TDLE_ACP_HELPER", "1")
	t.Setenv("TDLE_ACP_BEHAVIOR", "")
	selfBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfgDir := t.TempDir()
	workDir := t.TempDir()

	if err := RegisterCustomPeer(cfgDir, PeerSpec{
		ID:        "mock-ready",
		Harness:   "mock-ready",
		Transport: TransportACP,
		Command:   selfBin,
		Args:      []string{"-test.run=^TestHelperACPServer$"},
	}); err != nil {
		t.Fatal(err)
	}
	// Register a second peer pointing to `false` (fails immediately on probe).
	if err := RegisterCustomPeer(cfgDir, PeerSpec{
		ID:        "mock-down",
		Harness:   "mock-down",
		Transport: TransportACP,
		Command:   "false",
	}); err != nil {
		t.Fatal(err)
	}

	res, err := Probe(context.Background(), cfgDir, ProbeOptions{
		Cwd:        workDir,
		Repo:       workDir,
		Self:       "none",
		Refresh:    true,
		TimeoutSec: 10,
		LookPath: func(bin string) (string, error) {
			if bin == selfBin {
				return selfBin, nil
			}
			if bin == "false" {
				return exec.LookPath("false")
			}
			return "", errors.New("not found")
		},
	})
	if err != nil {
		t.Fatalf("Probe failed: %v", err)
	}
	if res.Ready != 1 || res.Available != 2 {
		t.Fatalf("expected ready=1 available=2, got ready=%d available=%d peers=%+v", res.Ready, res.Available, res.Peers)
	}
	if res.Peers[0].ID != "mock-ready" || !res.Peers[0].OK || res.Peers[0].CurrentModel != "magpie/codex/gpt-6.3-astra" {
		t.Fatalf("expected ready peer first with model, got %+v", res.Peers[0])
	}
	if res.Peers[1].ID != "mock-down" || res.Peers[1].OK {
		t.Fatalf("expected down peer second, got %+v", res.Peers[1])
	}
}

func TestACPClientReadOnlyInterceptionStreamingAndNonMaskingErrors(t *testing.T) {
	t.Setenv("TDLE_ACP_HELPER", "1")
	selfBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfgDir := t.TempDir()
	workDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", workDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}
	runGit("init", "-q")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(workDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-q", "-m", "init")

	if err := RegisterCustomPeer(cfgDir, PeerSpec{
		ID:        "mock-acp",
		Harness:   "mock-acp",
		Transport: TransportACP,
		Command:   selfBin,
		Args:      []string{"-test.run=^TestHelperACPServer$"},
	}); err != nil {
		t.Fatal(err)
	}
	lookPath := func(bin string) (string, error) {
		if bin == selfBin {
			return selfBin, nil
		}
		return "", errors.New("not found")
	}

	// 1. Fail-closed before trust grant.
	res, err := Run(context.Background(), cfgDir, RunRequest{
		PeerID:   "mock-acp",
		Mode:     ModeReadOnly,
		Cwd:      workDir,
		Repo:     workDir,
		Prompt:   "review",
		Self:     "none",
		LookPath: lookPath,
	})
	if err != nil {
		t.Fatalf("Run untrusted err: %v", err)
	}
	if res.OK || !res.NeedsTrust || res.Status != "trust_required" {
		t.Fatalf("expected trust_required, got %+v", res)
	}

	// 2. Grant read-only, run with streaming: write permission denied, answer & currentModel returned.
	if _, err := SetTrust(cfgDir, "repo", workDir, "mock-acp", ModeReadOnly, "", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TDLE_ACP_BEHAVIOR", "")
	var streamBuf bytes.Buffer
	res, err = Run(context.Background(), cfgDir, RunRequest{
		PeerID:   "mock-acp",
		Mode:     ModeReadOnly,
		Cwd:      workDir,
		Repo:     workDir,
		Prompt:   "review",
		Self:     "none",
		Stream:   &streamBuf,
		LookPath: lookPath,
	})
	if err != nil || !res.OK {
		t.Fatalf("expected ok read-only ACP run, err=%v res=%+v", err, res)
	}
	if !strings.Contains(res.Answer, "denied=true") || len(res.DeniedPermissions) != 1 {
		t.Fatalf("expected write permission denial, got answer=%q denied=%v", res.Answer, res.DeniedPermissions)
	}
	if res.CurrentModel != "magpie/codex/gpt-6.3-astra" {
		t.Fatalf("expected current_model to be captured, got %q", res.CurrentModel)
	}
	if !strings.Contains(streamBuf.String(), "helper answer") {
		t.Fatalf("expected streamed output, got %q", streamBuf.String())
	}

	// 3. TDLE 2.0: read-only workspace mutation is always a hard failure (StrictSnapshot optional/redundant).
	t.Setenv("TDLE_ACP_BEHAVIOR", "mutate")
	res, err = Run(context.Background(), cfgDir, RunRequest{
		PeerID:   "mock-acp",
		Mode:     ModeReadOnly,
		Cwd:      workDir,
		Repo:     workDir,
		Prompt:   "review",
		Self:     "none",
		LookPath: lookPath,
	})
	if err != nil {
		t.Fatalf("Run mutate hard-fail err: %v", err)
	}
	if res.OK || !res.ReadOnlyViolation || res.Status != "read_only_violation" || len(res.TouchedFiles) == 0 {
		t.Fatalf("expected hard read_only_violation, got %+v", res)
	}
	_ = os.Remove(filepath.Join(workDir, "leaked.txt"))

	// 4. StrictSnapshot=true remains accepted and still hard-fails the same way.
	res, err = Run(context.Background(), cfgDir, RunRequest{
		PeerID:         "mock-acp",
		Mode:           ModeReadOnly,
		Cwd:            workDir,
		Repo:           workDir,
		Prompt:         "review",
		Self:           "none",
		StrictSnapshot: true,
		LookPath:       lookPath,
	})
	if err != nil {
		t.Fatalf("Run strict snapshot err: %v", err)
	}
	if res.OK || !res.ReadOnlyViolation || res.Status != "read_only_violation" {
		t.Fatalf("expected strict read_only_violation, got %+v", res)
	}
	_ = os.Remove(filepath.Join(workDir, "leaked.txt"))

	// 5. Real rate_limit error MUST NOT be masked by concurrent workspace change, and partial answer is preserved.
	t.Setenv("TDLE_ACP_BEHAVIOR", "rate_limit_with_dirty")
	res, err = Run(context.Background(), cfgDir, RunRequest{
		PeerID:         "mock-acp",
		Mode:           ModeReadOnly,
		Cwd:            workDir,
		Repo:           workDir,
		Prompt:         "review",
		Self:           "none",
		StrictSnapshot: true,
		LookPath:       lookPath,
	})
	if err != nil {
		t.Fatalf("Run rate_limit err: %v", err)
	}
	if res.OK || res.Status != "rate_limit" || res.ErrorKind != "rate_limit" {
		t.Fatalf("expected rate_limit status (not masked by snapshot), got %+v", res)
	}
	if !strings.Contains(res.Answer, "partial before limit") {
		t.Fatalf("expected partial answer to be preserved on error, got %q", res.Answer)
	}
	if !res.WorkspaceChanged || res.Warning == "" {
		t.Fatalf("expected workspace change warning alongside rate_limit error, got %+v", res)
	}
}

func TestProbeACPTimeoutKillsProcessTreePromptly(t *testing.T) {
	shBin, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	started := time.Now()
	// Spawn a background child process holding stdout open to verify process-tree cleanup does not hang Wait().
	_, err = ProbeACP(ctx, shBin, []string{"-c", "sleep 30 & wait"}, t.TempDir())
	elapsed := time.Since(started)
	if err == nil {
		t.Fatalf("expected timeout error from hanging ACP process")
	}
	if ClassifyError(err) != "timeout" {
		t.Fatalf("expected timeout error kind, got %q (%v)", ClassifyError(err), err)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("ProbeACP hung waiting on child process tree: took %v", elapsed)
	}
}
