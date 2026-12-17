package retro

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScanSessionsMultiHarnessRepoFilterAndAnomalyRanking(t *testing.T) {
	home := t.TempDir()
	repoA := filepath.Join(t.TempDir(), "alpha-repo")
	repoB := filepath.Join(t.TempDir(), "beta-repo")
	if err := os.MkdirAll(repoA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repoB, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()

	// 1. Codex session in repoA with aborted turn + array output non-zero exit + exec apply_patch edit.
	codexDir := filepath.Join(home, ".codex", "sessions", "2026", "12", "16")
	mustWrite(t, filepath.Join(codexDir, "rollout-codex-a.jsonl"), strings.Join([]string{
		fmt.Sprintf(`{"type":"session_meta","payload":{"id":"codex-a","cwd":%q}}`, repoA),
		`{"type":"response_item","payload":{"type":"message","role":"user"}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"go test ./...","status":"completed"}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call_output","output":[{"type":"input_text","text":"{\"exit_code\":2,\"stderr\":\"fail\"}"}]}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"apply_patch <<'EOF'\n*** Update File: main.go\nEOF","status":"completed"}}`,
		`{"type":"event_msg","payload":{"type":"turn_aborted"}}`,
	}, "\n")+"\n")

	// 2. OMP session in repoA with 10 consecutive read/bash turns & 0 edits + 3 tool errors (highest anomaly).
	ompLines := []string{
		fmt.Sprintf(`{"type":"session","id":"omp-thrash","cwd":%q}`, repoA),
		`{"type":"message","message":{"role":"user","content":[{"type":"text","text":"implement"}]}}`,
	}
	for i := 0; i < 10; i++ {
		ompLines = append(ompLines, `{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"bash"},{"type":"toolCall","name":"read"}]}}`)
		if i < 3 {
			ompLines = append(ompLines, `{"type":"message","message":{"role":"toolResult","isError":true}}`)
		}
	}
	mustWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "alpha", "omp-a.jsonl"), strings.Join(ompLines, "\n")+"\n")

	// 3. Claude session in repoB (must be excluded by default repoA filter, included under --all-repos).
	mustWrite(t, filepath.Join(home, ".claude", "projects", "beta", "claude-b.jsonl"), strings.Join([]string{
		fmt.Sprintf(`{"type":"user","sessionId":"claude-b","cwd":%q,"message":{"role":"user","content":"hi"}}`, repoB),
		`{"type":"assistant","sessionId":"claude-b","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit"}]}}`,
		`{"type":"user","sessionId":"claude-b","message":{"role":"user","content":[{"type":"tool_result","is_error":true}]}}`,
	}, "\n")+"\n")

	// 4. Antigravity session touching a file inside repoA.
	agyPath := filepath.Join(home, ".gemini", "antigravity", "brain", "conv-agy-1", ".system_generated", "logs", "transcript.jsonl")
	mustWrite(t, agyPath, strings.Join([]string{
		`{"type":"USER_INPUT"}`,
		fmt.Sprintf(`{"type":"PLANNER_RESPONSE","tool_calls":[{"name":"read_file","args":{"Path":%q}}]}`, filepath.Join(repoA, "main.go")),
		`{"type":"GENERIC","exit_code":1}`,
	}, "\n")+"\n")

	// 5. OpenCode SQLite DB -> reported honestly in skipped_sources.
	mustWrite(t, filepath.Join(home, ".local", "share", "opencode", "opencode.db"), "sqlite-placeholder")

	// 6. Stale Codex session older than 7 days -> skipped when Days=7.
	stalePath := filepath.Join(codexDir, "rollout-stale.jsonl")
	mustWrite(t, stalePath, fmt.Sprintf(`{"type":"session_meta","payload":{"id":"codex-stale","cwd":%q}}`+"\n", repoA))
	oldTime := now.Add(-20 * 24 * time.Hour)
	if err := os.Chtimes(stalePath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	emptyEnv := func(string) string { return "" }

	res, err := ScanSessions(ScanOptions{
		Repo:    repoA,
		Days:    7,
		HomeDir: home,
		Getenv:  emptyEnv,
		Now:     now,
	})
	if err != nil {
		t.Fatalf("ScanSessions failed: %v", err)
	}
	if res.TotalMatched != 3 {
		t.Fatalf("expected 3 repoA sessions (omp, codex, antigravity), got %d: %+v", res.TotalMatched, res.Sessions)
	}
	// OMP thrashing session must rank #1 by anomaly score!
	top := res.Sessions[0]
	if top.Harness != "omp" || top.SessionID != "omp-thrash" {
		t.Fatalf("expected omp-thrash ranked first, got %+v", top)
	}
	if top.MaxNoEditStreak != 10 || top.ToolCalls != 20 || top.EditCalls != 0 || top.ToolErrors != 3 {
		t.Fatalf("unexpected omp counters: %+v", top)
	}
	if !contains(top.Signals, "exploration_thrash") || !contains(top.Signals, "zero_edit_long_run") || !contains(top.Signals, "high_tool_errors") {
		t.Fatalf("missing expected thrash signals: %v", top.Signals)
	}
	// Codex session should rank #2 (aborted + error).
	if res.Sessions[1].Harness != "codex" || res.Sessions[1].AbortedTurns != 1 || res.Sessions[1].ToolErrors != 1 || res.Sessions[1].EditCalls != 1 {
		t.Fatalf("unexpected codex summary: %+v", res.Sessions[1])
	}
	// Antigravity session should match via args.Path inside repoA.
	if res.Sessions[2].Harness != "antigravity" || res.Sessions[2].SessionID != "conv-agy-1" || res.Sessions[2].ToolErrors != 1 {
		t.Fatalf("unexpected antigravity summary: %+v", res.Sessions[2])
	}
	// OpenCode sqlite reported as skipped.
	if len(res.SkippedSources) != 1 || res.SkippedSources[0].Harness != "opencode" || res.SkippedSources[0].Reason != "sqlite_not_indexed" {
		t.Fatalf("expected opencode sqlite skipped, got %+v", res.SkippedSources)
	}

	// AllRepos=true + Days=0 should include repoB Claude session and stale Codex session.
	allRes, err := ScanSessions(ScanOptions{
		AllRepos: true,
		Days:     0,
		HomeDir:  home,
		Getenv:   emptyEnv,
		Now:      now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if allRes.TotalMatched != 5 {
		t.Fatalf("expected 5 total sessions with AllRepos+Days=0, got %d", allRes.TotalMatched)
	}

	// Custom --extra-dir works for future unknown JSONL harnesses.
	customDir := t.TempDir()
	mustWrite(t, filepath.Join(customDir, "sess1.jsonl"), fmt.Sprintf(`{"type":"session","id":"future-1","cwd":%q}`+"\n", repoA))
	customRes, err := ScanSessions(ScanOptions{
		Repo:      repoA,
		Days:      7,
		Harnesses: []string{"future-harness"},
		ExtraDirs: map[string]string{"future-harness": customDir},
		HomeDir:   home,
		Getenv:    emptyEnv,
		Now:       now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if customRes.TotalMatched != 1 || customRes.Sessions[0].Harness != "future-harness" {
		t.Fatalf("expected custom extra-dir session, got %+v", customRes)
	}
}

func TestReadOnlyReviewSubagentsSuppressZeroEditButKeepErrors(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "sample-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()

	// 1. Read-only review subagent with 20 reads, 0 edits, and 4 errors -> ReadOnly=true, keeps high_tool_errors, suppresses zero_edit_long_run & exploration_thrash.
	reviewLines := []string{
		fmt.Sprintf(`{"type":"session","id":"rev-1","cwd":%q}`, repo),
		`{"type":"message","message":{"role":"user","content":[{"type":"text","text":"作为独立只读架构评审者，审查 diff 是否对齐契约"}]}}`,
	}
	for i := 0; i < 20; i++ {
		reviewLines = append(reviewLines, `{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"read","arguments":{"path":"a.go"}}]}}`)
		if i < 4 {
			reviewLines = append(reviewLines, `{"type":"message","message":{"role":"toolResult","isError":true}}`)
		}
	}
	mustWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "sample", "RootReviewArch.jsonl"), strings.Join(reviewLines, "\n")+"\n")

	// 2. Read-only audit subagent with 18 reads, 0 edits, 0 errors -> ReadOnly=true, score=0, no signals.
	auditLines := []string{
		fmt.Sprintf(`{"type":"session","id":"audit-1","cwd":%q}`, repo),
		`{"type":"message","message":{"role":"user","content":"Read-only dead code audit of module"}}`,
	}
	for i := 0; i < 18; i++ {
		auditLines = append(auditLines, `{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"grep"}]}}`)
	}
	mustWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "sample", "SlopAuditModule.jsonl"), strings.Join(auditLines, "\n")+"\n")

	// 3. Real implementation task stuck at 0 edits -> ReadOnly=false, MUST keep zero_edit_long_run & exploration_thrash!
	stuckImplLines := []string{
		fmt.Sprintf(`{"type":"session","id":"stuck-impl","cwd":%q}`, repo),
		`{"type":"message","message":{"role":"user","content":[{"type":"text","text":"修复 auth 并发竞态 bug 并补单测"}]}}`,
	}
	for i := 0; i < 16; i++ {
		stuckImplLines = append(stuckImplLines, `{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"read"}]}}`)
	}
	mustWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "sample", "ImplAuthFix.jsonl"), strings.Join(stuckImplLines, "\n")+"\n")

	res, err := ScanSessions(ScanOptions{
		Repo:    repo,
		Days:    7,
		HomeDir: home,
		Getenv:  func(string) string { return "" },
		Now:     now,
	})
	if err != nil {
		t.Fatalf("ScanSessions failed: %v", err)
	}
	if res.TotalMatched != 3 {
		t.Fatalf("expected 3 sessions, got %d", res.TotalMatched)
	}

	// Stuck implementation session must rank #1 ahead of read-only reviewers.
	if res.Sessions[0].SessionID != "stuck-impl" {
		t.Fatalf("expected stuck-impl ranked #1, got %+v", res.Sessions[0])
	}
	if res.Sessions[0].ReadOnly {
		t.Fatalf("implementation session must not be marked read_only: %+v", res.Sessions[0])
	}
	if !contains(res.Sessions[0].Signals, "zero_edit_long_run") || !contains(res.Sessions[0].Signals, "exploration_thrash") {
		t.Fatalf("stuck implementation session lost thrash signals: %v", res.Sessions[0].Signals)
	}

	byID := map[string]SessionSummary{}
	for _, s := range res.Sessions {
		byID[s.SessionID] = s
	}
	rev := byID["rev-1"]
	if !rev.ReadOnly || rev.AnomalyScore != 8 || contains(rev.Signals, "zero_edit_long_run") || contains(rev.Signals, "exploration_thrash") || !contains(rev.Signals, "high_tool_errors") {
		t.Fatalf("unexpected read-only reviewer summary: %+v", rev)
	}
	aud := byID["audit-1"]
	if !aud.ReadOnly || aud.AnomalyScore != 0 || len(aud.Signals) != 0 {
		t.Fatalf("unexpected clean read-only audit summary: %+v", aud)
	}
}

func TestShellAndEvalEditDetectionPositiveAndNegative(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "edit-detect")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()

	// 1. OMP session editing via python eval + bash sed -i / gofmt -w / git commit (mixed with read-only bash sed -n / open().read()).
	ompLines := []string{
		fmt.Sprintf(`{"type":"session","id":"omp-bash-eval","cwd":%q}`, repo),
		`{"type":"message","message":{"role":"user","content":"apply behavior-preserving refactor findings"}}`,
		`{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"bash","arguments":{"command":"sed -n 1,50p main.go"}}]}}`,
		`{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"eval","arguments":{"language":"py","code":"s = open('main.go').read()"}}]}}`,
		`{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"eval","arguments":{"language":"py","code":"open('main.go','w').write('ok')"}}]}}`,
		`{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"bash","arguments":{"command":"sed -i '' 's/a/b/' main.go"}}]}}`,
		`{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","name":"bash","arguments":{"command":"gofmt -w main.go && git commit -m fix"}}]}}`,
	}
	mustWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "edit", "SlopFixAgentHost.jsonl"), strings.Join(ompLines, "\n")+"\n")

	// 2. Claude session with read-only Bash vs write Bash (cat > ...).
	claudeLines := []string{
		fmt.Sprintf(`{"type":"user","sessionId":"claude-bash","cwd":%q,"message":{"role":"user","content":"update config"}}`, repo),
		`{"type":"assistant","sessionId":"claude-bash","message":{"role":"assistant","content":[{"type":"tool_use","name":"Bash","input":{"command":"git status && go test ./..."}}]}}`,
		`{"type":"assistant","sessionId":"claude-bash","message":{"role":"assistant","content":[{"type":"tool_use","name":"Bash","input":{"command":"cat > cfg.yaml <<'EOF'\na: 1\nEOF"}}]}}`,
	}
	mustWrite(t, filepath.Join(home, ".claude", "projects", "edit", "claude-bash.jsonl"), strings.Join(claudeLines, "\n")+"\n")

	// 3. Antigravity session with read-only run_command vs sed -i run_command.
	agyPath := filepath.Join(home, ".gemini", "antigravity", "brain", "conv-agy-shell", ".system_generated", "logs", "transcript.jsonl")
	mustWrite(t, agyPath, strings.Join([]string{
		`{"type":"USER_INPUT","content":"fix typo in file"}`,
		fmt.Sprintf(`{"type":"PLANNER_RESPONSE","tool_calls":[{"name":"run_command","args":{"Cwd":%q,"CommandLine":"sed -n 1,10p main.go"}}]}`, repo),
		fmt.Sprintf(`{"type":"PLANNER_RESPONSE","tool_calls":[{"name":"run_command","args":{"Cwd":%q,"CommandLine":"sed -i '' 's/x/y/' main.go"}}]}`, repo),
	}, "\n")+"\n")

	res, err := ScanSessions(ScanOptions{
		Repo:    repo,
		Days:    7,
		HomeDir: home,
		Getenv:  func(string) string { return "" },
		Now:     now,
	})
	if err != nil {
		t.Fatalf("ScanSessions failed: %v", err)
	}
	byID := map[string]SessionSummary{}
	for _, s := range res.Sessions {
		byID[s.SessionID] = s
	}

	omp := byID["omp-bash-eval"]
	if omp.EditCalls != 3 || omp.MaxNoEditStreak != 2 || omp.ReadOnly {
		t.Fatalf("expected omp-bash-eval edit_calls=3 max_no_edit_streak=2 read_only=false, got %+v", omp)
	}
	cl := byID["claude-bash"]
	if cl.EditCalls != 1 || cl.MaxNoEditStreak != 1 {
		t.Fatalf("expected claude-bash edit_calls=1 max_no_edit_streak=1, got %+v", cl)
	}
	agy := byID["conv-agy-shell"]
	if agy.EditCalls != 1 || agy.MaxNoEditStreak != 1 {
		t.Fatalf("expected conv-agy-shell edit_calls=1 max_no_edit_streak=1, got %+v", agy)
	}
}

func mustWrite(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
