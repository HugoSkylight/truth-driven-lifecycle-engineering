package peer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
)

const (
	MaxACPOutputBytes = 4 * 1024 * 1024
	MaxACPLineBytes   = 2 * 1024 * 1024
)

type ACPCallRequest struct {
	Command string
	Args    []string
	Cwd     string
	Prompt  string
	Mode    TrustMode
	Model   string
	Effort  string
	Resume  string
}

type ACPCallResult struct {
	Answer            string   `json:"answer"`
	SessionID         string   `json:"session_id,omitempty"`
	StopReason        string   `json:"stop_reason,omitempty"`
	DeniedPermissions []string `json:"denied_permissions,omitempty"`
	StderrTail        string   `json:"stderr_tail,omitempty"`
}

var readOnlyACPKinds = map[string]struct{}{
	"read":      {},
	"search":    {},
	"think":     {},
	"list":      {},
	"grep":      {},
	"glob":      {},
	"fetch":     {},
	"read_file": {},
}

func isReadOnlyPermission(kind, title string) bool {
	k := strings.ToLower(strings.TrimSpace(kind))
	if _, ok := readOnlyACPKinds[k]; ok {
		// Double-check title doesn't explicitly request mutation/execution.
		lt := strings.ToLower(title)
		for _, danger := range []string{"write", "edit", "delete", "remove", "rm ", "git commit", "git push", "shell", "bash"} {
			if strings.Contains(lt, danger) {
				return false
			}
		}
		return true
	}
	return false
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type limitedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	orig := len(p)
	if l.buf.Len() >= l.max {
		return orig, nil
	}
	rem := l.max - l.buf.Len()
	if len(p) > rem {
		p = p[:rem]
	}
	_, _ = l.buf.Write(p)
	return orig, nil
}

func (l *limitedBuffer) Tail(n int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := strings.TrimSpace(l.buf.String())
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

// RunACP executes a single turn against an ACP v1 stdio server with strict
// read-only permission enforcement and bounded buffers.
func RunACP(ctx context.Context, req ACPCallRequest) (ACPCallResult, error) {
	if strings.TrimSpace(req.Command) == "" {
		return ACPCallResult{}, errors.New("acp command is empty")
	}
	cmd := exec.CommandContext(ctx, req.Command, req.Args...)
	if req.Cwd != "" {
		cmd.Dir = req.Cwd
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return ACPCallResult{}, fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ACPCallResult{}, fmt.Errorf("acp stdout pipe: %w", err)
	}
	stderrBuf := &limitedBuffer{max: 64 * 1024}
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		return ACPCallResult{}, fmt.Errorf("start acp process %s: %w", req.Command, err)
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	type lineItem struct {
		line []byte
		err  error
	}
	lines := make(chan lineItem, 64)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 16*1024), MaxACPLineBytes)
		for sc.Scan() {
			cp := append([]byte(nil), sc.Bytes()...)
			lines <- lineItem{line: cp}
		}
		if err := sc.Err(); err != nil {
			lines <- lineItem{err: err}
		}
	}()

	var writeMu sync.Mutex
	sendMsg := func(payload map[string]any) error {
		payload["jsonrpc"] = "2.0"
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		raw = append(raw, '\n')
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err = stdin.Write(raw)
		return err
	}

	var (
		nextID            int
		parts             = []string{""}
		totalBytes        int
		muteUpdates       bool
		deniedPermissions []string
	)

	handleServerMsg := func(env rpcEnvelope) error {
		switch env.Method {
		case "session/update":
			if muteUpdates {
				return nil
			}
			var p struct {
				Update struct {
					SessionUpdate string `json:"sessionUpdate"`
					Content       struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"update"`
			}
			if err := json.Unmarshal(env.Params, &p); err != nil {
				return nil
			}
			switch p.Update.SessionUpdate {
			case "agent_message_chunk":
				if p.Update.Content.Type == "text" && totalBytes < MaxACPOutputBytes {
					chunk := p.Update.Content.Text
					if rem := MaxACPOutputBytes - totalBytes; len(chunk) > rem {
						chunk = chunk[:rem]
					}
					parts[len(parts)-1] += chunk
					totalBytes += len(chunk)
				}
			case "tool_call":
				parts = append(parts, "")
			}
		case "session/request_permission":
			var p struct {
				ToolCall struct {
					Kind  string `json:"kind"`
					Title string `json:"title"`
				} `json:"toolCall"`
				Options []struct {
					OptionID string `json:"optionId"`
					Kind     string `json:"kind"`
				} `json:"options"`
			}
			_ = json.Unmarshal(env.Params, &p)
			allow := req.Mode == ModeIsolatedWrite || isReadOnlyPermission(p.ToolCall.Kind, p.ToolCall.Title)

			var outcome map[string]any
			if allow {
				chosen := ""
				for _, wantKind := range []string{"allow_once", "allow_always"} {
					for _, o := range p.Options {
						if o.Kind == wantKind {
							chosen = o.OptionID
							break
						}
					}
					if chosen != "" {
						break
					}
				}
				if chosen != "" {
					outcome = map[string]any{"outcome": "selected", "optionId": chosen}
				} else {
					outcome = map[string]any{"outcome": "cancelled"}
				}
			} else {
				deniedPermissions = append(deniedPermissions, strings.TrimSpace(p.ToolCall.Kind+": "+p.ToolCall.Title))
				chosen := ""
				for _, wantKind := range []string{"reject_once", "reject_always"} {
					for _, o := range p.Options {
						if o.Kind == wantKind {
							chosen = o.OptionID
							break
						}
					}
					if chosen != "" {
						break
					}
				}
				if chosen != "" {
					outcome = map[string]any{"outcome": "selected", "optionId": chosen}
				} else {
					outcome = map[string]any{"outcome": "cancelled"}
				}
			}
			var rawID any
			_ = json.Unmarshal(env.ID, &rawID)
			return sendMsg(map[string]any{
				"id":     rawID,
				"result": map[string]any{"outcome": outcome},
			})
		default:
			if env.Method != "" && len(env.ID) > 0 {
				var rawID any
				_ = json.Unmarshal(env.ID, &rawID)
				return sendMsg(map[string]any{
					"id":    rawID,
					"error": map[string]any{"code": -32601, "message": "method not supported by ssotctl ACP client"},
				})
			}
		}
		return nil
	}

	callRPC := func(method string, params map[string]any) (json.RawMessage, error) {
		nextID++
		wantID := fmt.Sprintf("%d", nextID)
		if err := sendMsg(map[string]any{
			"id":     nextID,
			"method": method,
			"params": params,
		}); err != nil {
			return nil, fmt.Errorf("acp send %s: %w", method, err)
		}
		for {
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("acp %s timed out or cancelled: %w", method, ctx.Err())
			case item, ok := <-lines:
				if !ok {
					tail := stderrBuf.Tail(400)
					if tail != "" {
						return nil, fmt.Errorf("acp server exited during %s: %s", method, tail)
					}
					return nil, fmt.Errorf("acp server closed stdout during %s", method)
				}
				if item.err != nil {
					if errors.Is(item.err, io.EOF) {
						return nil, fmt.Errorf("acp EOF during %s", method)
					}
					return nil, fmt.Errorf("acp read error during %s: %w", method, item.err)
				}
				var env rpcEnvelope
				if err := json.Unmarshal(item.line, &env); err != nil {
					continue
				}
				if env.Method == "" && strings.TrimSpace(string(env.ID)) == wantID {
					if env.Error != nil {
						return nil, fmt.Errorf("acp %s error (%d): %s", method, env.Error.Code, env.Error.Message)
					}
					return env.Result, nil
				}
				if err := handleServerMsg(env); err != nil {
					return nil, err
				}
			}
		}
	}

	initResRaw, err := callRPC("initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": map[string]any{
			"name":    "ssotctl-peer",
			"version": "1",
		},
	})
	if err != nil {
		return ACPCallResult{StderrTail: stderrBuf.Tail(400)}, err
	}

	var initRes struct {
		AgentCapabilities struct {
			LoadSession         bool `json:"loadSession"`
			SessionCapabilities struct {
				Resume map[string]any `json:"resume"`
			} `json:"sessionCapabilities"`
		} `json:"agentCapabilities"`
	}
	_ = json.Unmarshal(initResRaw, &initRes)

	where := map[string]any{
		"cwd":        req.Cwd,
		"mcpServers": []any{},
	}
	var sessionID string
	if req.Resume != "" {
		switch {
		case initRes.AgentCapabilities.SessionCapabilities.Resume != nil:
			if _, err := callRPC("session/resume", map[string]any{"cwd": req.Cwd, "mcpServers": []any{}, "sessionId": req.Resume}); err != nil {
				return ACPCallResult{StderrTail: stderrBuf.Tail(400)}, err
			}
		case initRes.AgentCapabilities.LoadSession:
			muteUpdates = true
			if _, err := callRPC("session/load", map[string]any{"cwd": req.Cwd, "mcpServers": []any{}, "sessionId": req.Resume}); err != nil {
				return ACPCallResult{StderrTail: stderrBuf.Tail(400)}, err
			}
			muteUpdates = false
			parts = []string{""}
		default:
			return ACPCallResult{}, errors.New("acp peer does not advertise session resume/load support")
		}
		sessionID = req.Resume
	} else {
		newRaw, err := callRPC("session/new", where)
		if err != nil {
			return ACPCallResult{StderrTail: stderrBuf.Tail(400)}, err
		}
		var newRes struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(newRaw, &newRes)
		sessionID = newRes.SessionID
	}

	if req.Model != "" {
		_, _ = callRPC("session/set_model", map[string]any{"sessionId": sessionID, "modelId": req.Model})
	}

	promptRaw, err := callRPC("session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt": []map[string]any{
			{"type": "text", "text": req.Prompt},
		},
	})
	if err != nil {
		return ACPCallResult{
			SessionID:         sessionID,
			DeniedPermissions: deniedPermissions,
			StderrTail:        stderrBuf.Tail(400),
		}, err
	}
	var promptRes struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(promptRaw, &promptRes)

	answer := ""
	for i := len(parts) - 1; i >= 0; i-- {
		if trimmed := strings.TrimSpace(parts[i]); trimmed != "" {
			answer = trimmed
			break
		}
	}
	return ACPCallResult{
		Answer:            answer,
		SessionID:         sessionID,
		StopReason:        promptRes.StopReason,
		DeniedPermissions: deniedPermissions,
		StderrTail:        stderrBuf.Tail(400),
	}, nil
}
