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
	"time"
)

const (
	MaxACPOutputBytes      = 4 * 1024 * 1024
	MaxACPLineBytes        = 2 * 1024 * 1024
	MaxAvailableModelChips = 10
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
	Stream  io.Writer
}

type ACPCallResult struct {
	Answer            string   `json:"answer"`
	SessionID         string   `json:"session_id,omitempty"`
	CurrentModel      string   `json:"current_model,omitempty"`
	StopReason        string   `json:"stop_reason,omitempty"`
	DeniedPermissions []string `json:"denied_permissions,omitempty"`
	StderrTail        string   `json:"stderr_tail,omitempty"`
}

type ACPSessionMeta struct {
	SessionID             string
	CurrentModel          string
	CurrentEffort         string
	CurrentMode           string
	AvailableModelsCount  int
	AvailableModelsSample []string
	ModelConfigID         string
	EffortConfigID        string
}

type ACPProbeResult struct {
	AgentName             string   `json:"agent_name,omitempty"`
	AgentVersion          string   `json:"agent_version,omitempty"`
	CurrentModel          string   `json:"current_model,omitempty"`
	CurrentEffort         string   `json:"current_effort,omitempty"`
	CurrentMode           string   `json:"current_mode,omitempty"`
	AvailableModelsCount  int      `json:"available_models_count,omitempty"`
	AvailableModelsSample []string `json:"available_models_sample,omitempty"`
	StderrTail            string   `json:"stderr_tail,omitempty"`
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
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) String() string {
	if e == nil {
		return ""
	}
	if e.Data != nil {
		if s, ok := e.Data.(string); ok && strings.TrimSpace(s) != "" {
			return fmt.Sprintf("(%d) %s: %s", e.Code, e.Message, strings.TrimSpace(s))
		}
	}
	return fmt.Sprintf("(%d) %s", e.Code, e.Message)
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

func parseACPSessionMeta(raw json.RawMessage) ACPSessionMeta {
	var meta ACPSessionMeta
	if len(raw) == 0 {
		return meta
	}
	var payload struct {
		SessionID     string `json:"sessionId"`
		ConfigOptions []struct {
			ID           string `json:"id"`
			Category     string `json:"category"`
			CurrentValue string `json:"currentValue"`
			Options      []struct {
				Value string `json:"value"`
				ID    string `json:"id"`
				Name  string `json:"name"`
			} `json:"options"`
		} `json:"configOptions"`
		Models *struct {
			CurrentModelID  string            `json:"currentModelId"`
			AvailableModels []json.RawMessage `json:"availableModels"`
		} `json:"models"`
		Modes *struct {
			CurrentModeID string `json:"currentModeId"`
		} `json:"modes"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return meta
	}
	meta.SessionID = payload.SessionID

	for _, opt := range payload.ConfigOptions {
		cat := strings.ToLower(strings.TrimSpace(opt.Category))
		id := strings.ToLower(strings.TrimSpace(opt.ID))
		switch {
		case cat == "model" || id == "model":
			meta.ModelConfigID = opt.ID
			if strings.TrimSpace(opt.CurrentValue) != "" {
				meta.CurrentModel = strings.TrimSpace(opt.CurrentValue)
			}
			meta.AvailableModelsCount = len(opt.Options)
			for i, o := range opt.Options {
				if i >= MaxAvailableModelChips {
					break
				}
				val := firstNonEmpty(o.Value, o.ID, o.Name)
				if val != "" {
					meta.AvailableModelsSample = append(meta.AvailableModelsSample, val)
				}
			}
		case cat == "thought_level" || id == "thinking" || id == "effort":
			meta.EffortConfigID = opt.ID
			if strings.TrimSpace(opt.CurrentValue) != "" {
				meta.CurrentEffort = strings.TrimSpace(opt.CurrentValue)
			}
		case cat == "mode" || id == "mode":
			if strings.TrimSpace(opt.CurrentValue) != "" {
				meta.CurrentMode = strings.TrimSpace(opt.CurrentValue)
			}
		}
	}

	if payload.Models != nil {
		if meta.CurrentModel == "" && strings.TrimSpace(payload.Models.CurrentModelID) != "" {
			meta.CurrentModel = strings.TrimSpace(payload.Models.CurrentModelID)
		}
		if meta.AvailableModelsCount == 0 && len(payload.Models.AvailableModels) > 0 {
			meta.AvailableModelsCount = len(payload.Models.AvailableModels)
			for i, item := range payload.Models.AvailableModels {
				if i >= MaxAvailableModelChips {
					break
				}
				var str string
				if err := json.Unmarshal(item, &str); err == nil && strings.TrimSpace(str) != "" {
					meta.AvailableModelsSample = append(meta.AvailableModelsSample, strings.TrimSpace(str))
					continue
				}
				var obj struct {
					ModelID string `json:"modelId"`
					ID      string `json:"id"`
					Name    string `json:"name"`
				}
				if err := json.Unmarshal(item, &obj); err == nil {
					if val := firstNonEmpty(obj.ModelID, obj.ID, obj.Name); val != "" {
						meta.AvailableModelsSample = append(meta.AvailableModelsSample, val)
					}
				}
			}
		}
	}

	if payload.Modes != nil && meta.CurrentMode == "" {
		meta.CurrentMode = strings.TrimSpace(payload.Modes.CurrentModeID)
	}
	return meta
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

type acpLineItem struct {
	line []byte
	err  error
}

type acpConn struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderrBuf *limitedBuffer
	lines     chan acpLineItem
	writeMu   sync.Mutex
	nextID    int
}

func startACPConn(ctx context.Context, command string, args []string, cwd string) (*acpConn, error) {
	if strings.TrimSpace(command) == "" {
		return nil, errors.New("acp command is empty")
	}
	cmd := exec.CommandContext(ctx, command, args...)
	prepareProcessGroup(cmd)
	if cwd != "" {
		cmd.Dir = cwd
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("acp stdout pipe: %w", err)
	}
	stderrBuf := &limitedBuffer{max: 64 * 1024}
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start acp process %s: %w", command, err)
	}

	lines := make(chan acpLineItem, 64)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 16*1024), MaxACPLineBytes)
		for sc.Scan() {
			cp := append([]byte(nil), sc.Bytes()...)
			lines <- acpLineItem{line: cp}
		}
		if err := sc.Err(); err != nil {
			lines <- acpLineItem{err: err}
		}
	}()

	return &acpConn{
		cmd:       cmd,
		stdin:     stdin,
		stdout:    stdout,
		stderrBuf: stderrBuf,
		lines:     lines,
	}, nil
}

func (c *acpConn) Close() {
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	killProcessTree(c.cmd)
	if c.stdout != nil {
		_ = c.stdout.Close()
	}
	if c.cmd != nil {
		done := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (c *acpConn) sendMsg(payload map[string]any) error {
	payload["jsonrpc"] = "2.0"
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.stdin.Write(raw)
	return err
}

func (c *acpConn) callRPC(ctx context.Context, method string, params map[string]any, onServerMsg func(rpcEnvelope) error) (json.RawMessage, error) {
	c.nextID++
	wantID := fmt.Sprintf("%d", c.nextID)
	if err := c.sendMsg(map[string]any{
		"id":     c.nextID,
		"method": method,
		"params": params,
	}); err != nil {
		return nil, fmt.Errorf("acp send %s: %w", method, err)
	}
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("acp %s timed out or cancelled: %w", method, ctx.Err())
		case item, ok := <-c.lines:
			if !ok {
				tail := c.stderrBuf.Tail(400)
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
					return nil, fmt.Errorf("acp %s error %s", method, env.Error.String())
				}
				return env.Result, nil
			}
			if onServerMsg != nil {
				if err := onServerMsg(env); err != nil {
					return nil, err
				}
			}
		}
	}
}

func (c *acpConn) initialize(ctx context.Context, onServerMsg func(rpcEnvelope) error) (json.RawMessage, error) {
	return c.callRPC(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": map[string]any{
			"name":    "ssotctl-peer",
			"version": "1",
		},
	}, onServerMsg)
}

// ProbeACP performs a zero-prompt ACP handshake (initialize + session/new) to
// verify reachability and discover the peer's currently active model/effort.
func ProbeACP(ctx context.Context, command string, args []string, cwd string) (ACPProbeResult, error) {
	conn, err := startACPConn(ctx, command, args, cwd)
	if err != nil {
		return ACPProbeResult{}, err
	}
	defer conn.Close()

	rejectServerReq := func(env rpcEnvelope) error {
		if env.Method != "" && len(env.ID) > 0 {
			var rawID any
			_ = json.Unmarshal(env.ID, &rawID)
			return conn.sendMsg(map[string]any{
				"id":    rawID,
				"error": map[string]any{"code": -32601, "message": "method not supported during probe"},
			})
		}
		return nil
	}

	initRaw, err := conn.initialize(ctx, rejectServerReq)
	if err != nil {
		return ACPProbeResult{StderrTail: conn.stderrBuf.Tail(400)}, err
	}
	var initRes struct {
		AgentInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"agentInfo"`
	}
	_ = json.Unmarshal(initRaw, &initRes)

	newRaw, err := conn.callRPC(ctx, "session/new", map[string]any{
		"cwd":        cwd,
		"mcpServers": []any{},
	}, rejectServerReq)
	if err != nil {
		return ACPProbeResult{
			AgentName:    initRes.AgentInfo.Name,
			AgentVersion: initRes.AgentInfo.Version,
			StderrTail:   conn.stderrBuf.Tail(400),
		}, err
	}
	meta := parseACPSessionMeta(newRaw)
	return ACPProbeResult{
		AgentName:             initRes.AgentInfo.Name,
		AgentVersion:          initRes.AgentInfo.Version,
		CurrentModel:          meta.CurrentModel,
		CurrentEffort:         meta.CurrentEffort,
		CurrentMode:           meta.CurrentMode,
		AvailableModelsCount:  meta.AvailableModelsCount,
		AvailableModelsSample: meta.AvailableModelsSample,
		StderrTail:            conn.stderrBuf.Tail(400),
	}, nil
}

// RunACP executes a single turn against an ACP v1 stdio server with strict
// read-only permission enforcement, optional streaming progress, and bounded buffers.
func RunACP(ctx context.Context, req ACPCallRequest) (ACPCallResult, error) {
	conn, err := startACPConn(ctx, req.Command, req.Args, req.Cwd)
	if err != nil {
		return ACPCallResult{}, err
	}
	defer conn.Close()

	var (
		parts             = []string{""}
		totalBytes        int
		muteUpdates       bool
		deniedPermissions []string
	)

	collectAnswer := func() string {
		for i := len(parts) - 1; i >= 0; i-- {
			if trimmed := strings.TrimSpace(parts[i]); trimmed != "" {
				return trimmed
			}
		}
		return ""
	}

	handleServerMsg := func(env rpcEnvelope) error {
		switch env.Method {
		case "session/update":
			if muteUpdates {
				return nil
			}
			var p struct {
				Update struct {
					SessionUpdate string `json:"sessionUpdate"`
					Title         string `json:"title"`
					Kind          string `json:"kind"`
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
					if req.Stream != nil && chunk != "" {
						_, _ = io.WriteString(req.Stream, chunk)
					}
				}
			case "tool_call":
				parts = append(parts, "")
				if req.Stream != nil {
					label := firstNonEmpty(p.Update.Title, p.Update.Kind, "tool_call")
					_, _ = fmt.Fprintf(req.Stream, "\n[acp tool: %s]\n", label)
				}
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
				denied := strings.TrimSpace(p.ToolCall.Kind + ": " + p.ToolCall.Title)
				deniedPermissions = append(deniedPermissions, denied)
				if req.Stream != nil {
					_, _ = fmt.Fprintf(req.Stream, "\n[acp denied read-only: %s]\n", denied)
				}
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
			return conn.sendMsg(map[string]any{
				"id":     rawID,
				"result": map[string]any{"outcome": outcome},
			})
		default:
			if env.Method != "" && len(env.ID) > 0 {
				var rawID any
				_ = json.Unmarshal(env.ID, &rawID)
				return conn.sendMsg(map[string]any{
					"id":    rawID,
					"error": map[string]any{"code": -32601, "message": "method not supported by ssotctl ACP client"},
				})
			}
		}
		return nil
	}

	initResRaw, err := conn.initialize(ctx, handleServerMsg)
	if err != nil {
		return ACPCallResult{StderrTail: conn.stderrBuf.Tail(400)}, err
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
	var meta ACPSessionMeta
	if req.Resume != "" {
		switch {
		case initRes.AgentCapabilities.SessionCapabilities.Resume != nil:
			if _, err := conn.callRPC(ctx, "session/resume", map[string]any{"cwd": req.Cwd, "mcpServers": []any{}, "sessionId": req.Resume}, handleServerMsg); err != nil {
				return ACPCallResult{StderrTail: conn.stderrBuf.Tail(400)}, err
			}
		case initRes.AgentCapabilities.LoadSession:
			muteUpdates = true
			if _, err := conn.callRPC(ctx, "session/load", map[string]any{"cwd": req.Cwd, "mcpServers": []any{}, "sessionId": req.Resume}, handleServerMsg); err != nil {
				return ACPCallResult{StderrTail: conn.stderrBuf.Tail(400)}, err
			}
			muteUpdates = false
			parts = []string{""}
		default:
			return ACPCallResult{}, errors.New("acp peer does not advertise session resume/load support")
		}
		sessionID = req.Resume
	} else {
		newRaw, err := conn.callRPC(ctx, "session/new", where, handleServerMsg)
		if err != nil {
			return ACPCallResult{StderrTail: conn.stderrBuf.Tail(400)}, err
		}
		meta = parseACPSessionMeta(newRaw)
		sessionID = meta.SessionID
	}

	if req.Model != "" {
		if meta.ModelConfigID != "" {
			_, _ = conn.callRPC(ctx, "session/set_config_option", map[string]any{
				"sessionId": sessionID,
				"configId":  meta.ModelConfigID,
				"value":     req.Model,
			}, handleServerMsg)
		} else {
			_, _ = conn.callRPC(ctx, "session/set_model", map[string]any{"sessionId": sessionID, "modelId": req.Model}, handleServerMsg)
		}
		meta.CurrentModel = req.Model
	}
	if req.Effort != "" && meta.EffortConfigID != "" {
		_, _ = conn.callRPC(ctx, "session/set_config_option", map[string]any{
			"sessionId": sessionID,
			"configId":  meta.EffortConfigID,
			"value":     req.Effort,
		}, handleServerMsg)
	}

	promptRaw, err := conn.callRPC(ctx, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt": []map[string]any{
			{"type": "text", "text": req.Prompt},
		},
	}, handleServerMsg)
	if err != nil {
		return ACPCallResult{
			Answer:            collectAnswer(),
			SessionID:         sessionID,
			CurrentModel:      meta.CurrentModel,
			DeniedPermissions: deniedPermissions,
			StderrTail:        conn.stderrBuf.Tail(400),
		}, err
	}
	var promptRes struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(promptRaw, &promptRes)

	return ACPCallResult{
		Answer:            collectAnswer(),
		SessionID:         sessionID,
		CurrentModel:      meta.CurrentModel,
		StopReason:        promptRes.StopReason,
		DeniedPermissions: deniedPermissions,
		StderrTail:        conn.stderrBuf.Tail(400),
	}, nil
}
