package websession

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"code-kanban/utils"
)

type acpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *acpError       `json:"error,omitempty"`
}

type acpError struct {
	clientName string
	Code       int             `json:"code"`
	Message    string          `json:"message"`
	Data       json.RawMessage `json:"data,omitempty"`
}

func (e *acpError) Error() string {
	if e == nil {
		return "ACP error"
	}
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	return fmt.Sprintf("%s error %d", firstNonEmpty(e.clientName, "ACP"), e.Code)
}

type acpClient struct {
	cmd             *exec.Cmd
	stdin           io.WriteCloser
	stdout          io.ReadCloser
	ctx             context.Context
	protocolVersion int
	name            string

	writeMu   sync.Mutex
	pending   map[string]chan acpMessage
	pendingMu sync.Mutex
	events    chan acpMessage
	closed    chan struct{}
	closeOnce sync.Once
	seq       atomic.Uint64

	terminalMu sync.Mutex
	terminals  map[string]*acpTerminal

	// shell is the resolved shell command (binary + startup args) used to run
	// terminal/create commands, mirroring how interactive terminals resolve it.
	shell []string

	// modeMu guards the attached session's advertised modes, its ACP session
	// id, and whether the mode we mapped from the session record was applied.
	modeMu        sync.Mutex
	modeRequestMu sync.Mutex
	acpSessionID  string
	modes         *acpSessionModes
	modeApplied   bool
}

// acpSessionModes mirrors the `modes` object returned by session/new,
// session/load, and session/resume.
type acpSessionModes struct {
	CurrentModeID    string
	AvailableModeIDs map[string]bool
}

func parseACPSessionModes(raw json.RawMessage) *acpSessionModes {
	var result struct {
		Modes *struct {
			CurrentModeID  string `json:"currentModeId"`
			AvailableModes []struct {
				ID string `json:"id"`
			} `json:"availableModes"`
		} `json:"modes"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &result) != nil || result.Modes == nil {
		return nil
	}
	modes := &acpSessionModes{
		CurrentModeID:    strings.TrimSpace(result.Modes.CurrentModeID),
		AvailableModeIDs: make(map[string]bool, len(result.Modes.AvailableModes)),
	}
	for _, mode := range result.Modes.AvailableModes {
		if id := strings.TrimSpace(mode.ID); id != "" {
			modes.AvailableModeIDs[id] = true
		}
	}
	return modes
}

func (c *acpClient) setSessionModes(sessionID string, modes *acpSessionModes, applied bool) {
	c.modeMu.Lock()
	defer c.modeMu.Unlock()
	c.acpSessionID = sessionID
	c.modes = modes
	c.modeApplied = applied
}

func (c *acpClient) modeAppliedSnapshot() bool {
	c.modeMu.Lock()
	defer c.modeMu.Unlock()
	return c.modeApplied
}

func (c *acpClient) sessionModesSnapshot() (*acpSessionModes, string) {
	c.modeMu.Lock()
	defer c.modeMu.Unlock()
	return c.modes, c.acpSessionID
}

type acpTerminal struct {
	cmd      *exec.Cmd
	outputMu sync.Mutex
	output   bytes.Buffer
	done     chan struct{}
	exitCode *int
}

type acpTerminalWriter struct{ terminal *acpTerminal }

func (w acpTerminalWriter) Write(data []byte) (int, error) {
	w.terminal.outputMu.Lock()
	defer w.terminal.outputMu.Unlock()
	return w.terminal.output.Write(data)
}

func startACPClient(ctx context.Context, path string, extraArgs []string, cwd string, env []string) (*acpClient, error) {
	parts := splitCommandParts(path)
	if len(parts) == 0 {
		return nil, errors.New("ACP CLI path is empty")
	}
	args := append(parts[1:], extraArgs...)
	cmd := exec.CommandContext(ctx, parts[0], args...)
	cmd.Dir = cwd
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	client := &acpClient{
		cmd:             cmd,
		stdin:           stdin,
		stdout:          stdout,
		ctx:             ctx,
		protocolVersion: 1,
		name:            "ACP",
		pending:         make(map[string]chan acpMessage),
		events:          make(chan acpMessage, 64),
		closed:          make(chan struct{}),
		terminals:       make(map[string]*acpTerminal),
	}
	// Drain stderr independently so diagnostic output cannot block the ACP
	// process while the session is streaming events.
	go func() { _, _ = io.Copy(io.Discard, stderr) }()
	go client.readLoop()
	return client, nil
}

func (c *acpClient) readLoop() {
	defer close(c.events)
	defer close(c.closed)
	reader := bufio.NewReaderSize(c.stdout, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			var message acpMessage
			if decodeErr := json.Unmarshal(line, &message); decodeErr != nil {
				continue
			}
			if key := acpIDKey(message.ID); key != "" && message.Method == "" {
				c.pendingMu.Lock()
				response := c.pending[key]
				delete(c.pending, key)
				c.pendingMu.Unlock()
				if response != nil {
					response <- message
					close(response)
				}
			} else {
				select {
				case c.events <- message:
				case <-c.ctx.Done():
					return
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func acpIDKey(raw json.RawMessage) string {
	return strings.TrimSpace(string(raw))
}

func (c *acpClient) send(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func (c *acpClient) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return c.requestAfterSend(ctx, method, params, nil)
}

func (c *acpClient) requestAfterSend(ctx context.Context, method string, params any, sent func()) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := c.seq.Add(1)
	rawID := json.RawMessage(strconv.FormatUint(id, 10))
	response := make(chan acpMessage, 1)
	key := acpIDKey(rawID)
	c.pendingMu.Lock()
	c.pending[key] = response
	c.pendingMu.Unlock()
	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, key)
		c.pendingMu.Unlock()
	}()
	if err := c.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	if sent != nil {
		sent()
	}
	var message acpMessage
	select {
	case message = <-response:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.closed:
		select {
		case message = <-response:
		default:
			return nil, c.processClosedError()
		}
	}
	if message.Error != nil {
		message.Error.clientName = c.name
		return nil, message.Error
	}
	return message.Result, nil
}

func (c *acpClient) respond(id json.RawMessage, result any) error {
	return c.send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "result": result})
}

func (c *acpClient) respondError(id json.RawMessage, code int, message string) error {
	return c.send(map[string]any{
		"jsonrpc": "2.0", "id": json.RawMessage(id),
		"error": map[string]any{"code": code, "message": message},
	})
}

func (c *acpClient) notify(method string, params any) error {
	return c.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (c *acpClient) close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		_ = c.stdin.Close()
		for _, terminal := range c.terminalsSnapshot() {
			if terminal.cmd.Process != nil {
				_ = terminal.cmd.Process.Kill()
			}
		}
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		_ = c.cmd.Wait()
	})
}

func (c *acpClient) terminalsSnapshot() []*acpTerminal {
	c.terminalMu.Lock()
	defer c.terminalMu.Unlock()
	items := make([]*acpTerminal, 0, len(c.terminals))
	for _, terminal := range c.terminals {
		items = append(items, terminal)
	}
	return items
}

type acpConfigOption struct {
	ID           string `json:"id"`
	Category     string `json:"category"`
	CurrentValue string `json:"currentValue"`
	Options      []struct {
		Value       string `json:"value"`
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"options"`
}

func (c *acpClient) processClosedError() error {
	return errors.New(c.name + " process closed")
}

func (c *acpClient) closeSession(ctx context.Context, sessionID string) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.request(ctx, "session/close", map[string]any{"sessionId": sessionID})
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (c *acpClient) negotiateProtocol(raw json.RawMessage) {
	result := struct {
		ProtocolVersion int `json:"protocolVersion"`
	}{ProtocolVersion: 1}
	_ = json.Unmarshal(raw, &result)
	c.protocolVersion = max(result.ProtocolVersion, 1)
}

func parseACPConfigOptions(raw json.RawMessage) []acpConfigOption {
	var result struct {
		ConfigOptions []acpConfigOption `json:"configOptions"`
	}
	_ = json.Unmarshal(raw, &result)
	return result.ConfigOptions
}

func findACPConfigOption(options []acpConfigOption, id string) *acpConfigOption {
	for index := range options {
		option := &options[index]
		if option.ID == id || option.Category == id {
			return option
		}
	}
	return nil
}

func capabilitiesContain(raw any, key string) bool {
	values, _ := raw.(map[string]any)
	if key == "loadSession" || key == "load_session" {
		return values["loadSession"] != nil || values["load_session"] != nil
	}
	return values[key] != nil
}

func sessionCapabilitiesContain(raw any, key string) bool {
	values, _ := raw.(map[string]any)
	return capabilitiesContain(values["sessionCapabilities"], key) || capabilitiesContain(values["session_capabilities"], key)
}

func (c *acpClient) requestDrainingEvents(ctx context.Context, method string, params any, dispatch func(acpMessage)) (json.RawMessage, error) {
	type loadResult struct {
		raw json.RawMessage
		err error
	}
	done := make(chan loadResult, 1)
	go func() {
		raw, err := c.request(ctx, method, params)
		done <- loadResult{raw: raw, err: err}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case res := <-done:
			// The response is ordered after every replayed notification on
			// the wire, so whatever is still queued is history — discard it.
			for {
				select {
				case message, ok := <-c.events:
					if !ok {
						return res.raw, res.err
					}
					if dispatch != nil {
						dispatch(message)
					}
				default:
					return res.raw, res.err
				}
			}
		case message, ok := <-c.events:
			if !ok {
				return nil, c.processClosedError()
			}
			if dispatch != nil {
				dispatch(message)
			}
		}
	}
}

func (c *acpClient) handleACPTerminalRequest(message acpMessage, root string, legacyWaitOutput bool) error {
	var params map[string]any
	if err := json.Unmarshal(message.Params, &params); err != nil {
		_ = c.respondError(message.ID, -32602, err.Error())
		return nil
	}
	var result map[string]any
	var err error
	switch message.Method {
	case "terminal/create":
		result, err = c.terminalCreate(params, root)
	case "terminal/output":
		result, err = c.terminalOutput(params, false)
	case "terminal/wait_for_exit":
		result, err = c.terminalOutput(params, true)
		if !legacyWaitOutput && err == nil {
			result = decodeRawObject(result["exitStatus"])
		}
	case "terminal/kill":
		err = c.terminalKill(params)
		result = map[string]any{}
	case "terminal/release":
		if !legacyWaitOutput {
			_ = c.terminalKill(params)
		}
		err = c.terminalRelease(params)
		result = map[string]any{}
	default:
		_ = c.respondError(message.ID, -32601, "unsupported method: "+message.Method)
		return nil
	}
	if err != nil {
		_ = c.respondError(message.ID, -32603, err.Error())
		return err
	}
	_ = c.respond(message.ID, result)
	return nil
}

func (c *acpClient) terminalCreate(params map[string]any, root string) (map[string]any, error) {
	command := strings.TrimSpace(stringValue(params["command"]))
	if command == "" {
		return nil, errors.New("terminal command is empty")
	}
	cwd := filepath.Clean(firstNonEmpty(stringValue(params["cwd"]), root))
	if !pathWithin(root, cwd) {
		return nil, errors.New("terminal cwd is outside the session workspace")
	}
	args := rawStringSlice(params["args"])
	cmd := acpShellCommand(c.ctx, c.shell, command, args)
	cmd.Dir = cwd
	cmd.Env = os.Environ()
	terminalID := utils.NewID()
	terminal := &acpTerminal{cmd: cmd, done: make(chan struct{})}
	writer := acpTerminalWriter{terminal: terminal}
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c.terminalMu.Lock()
	c.terminals[terminalID] = terminal
	c.terminalMu.Unlock()
	go func() {
		_ = cmd.Wait()
		terminal.outputMu.Lock()
		if cmd.ProcessState != nil {
			code := cmd.ProcessState.ExitCode()
			terminal.exitCode = &code
		}
		terminal.outputMu.Unlock()
		close(terminal.done)
	}()
	return map[string]any{"terminalId": terminalID}, nil
}

func (c *acpClient) terminalOutput(params map[string]any, wait bool) (map[string]any, error) {
	id := strings.TrimSpace(stringValue(params["terminalId"]))
	c.terminalMu.Lock()
	terminal := c.terminals[id]
	c.terminalMu.Unlock()
	if terminal == nil {
		return nil, errors.New("terminal not found")
	}
	if wait {
		select {
		case <-terminal.done:
		case <-c.ctx.Done():
			return nil, c.ctx.Err()
		}
	}
	terminal.outputMu.Lock()
	defer terminal.outputMu.Unlock()
	result := map[string]any{"output": terminal.output.String(), "truncated": false}
	if terminal.exitCode != nil {
		result["exitStatus"] = map[string]any{"exitCode": *terminal.exitCode, "signal": nil}
	}
	return result, nil
}

func (c *acpClient) terminalKill(params map[string]any) error {
	id := strings.TrimSpace(stringValue(params["terminalId"]))
	c.terminalMu.Lock()
	terminal := c.terminals[id]
	c.terminalMu.Unlock()
	if terminal == nil {
		return errors.New("terminal not found")
	}
	if terminal.cmd.Process != nil {
		return terminal.cmd.Process.Kill()
	}
	return nil
}

func (c *acpClient) terminalRelease(params map[string]any) error {
	id := strings.TrimSpace(stringValue(params["terminalId"]))
	c.terminalMu.Lock()
	delete(c.terminals, id)
	c.terminalMu.Unlock()
	return nil
}

// acpShellCommand runs the ACP terminal command through the resolved shell so
// command lines that arrive as a single string (e.g. "git status && git log")
// work, as do plain (command, args) pairs. shell is the resolved shell command
// (binary + startup args) from utils.ResolveShellCommand; when empty it falls
// back to cmd /c on Windows and sh -c elsewhere.
func acpShellCommand(ctx context.Context, shell []string, command string, args []string) *exec.Cmd {
	line := strings.TrimSpace(command)
	for _, arg := range args {
		line += " " + acpShellQuoteArg(arg)
	}
	if len(shell) == 0 {
		if runtime.GOOS == "windows" {
			return exec.CommandContext(ctx, "cmd", "/c", line)
		}
		return exec.CommandContext(ctx, "sh", "-c", line)
	}
	shellArgs := append([]string(nil), shell[1:]...)
	switch name := strings.ToLower(filepath.Base(shell[0])); {
	case strings.HasPrefix(name, "cmd"):
		shellArgs = append(shellArgs, "/c", line)
	case strings.Contains(name, "powershell") || strings.Contains(name, "pwsh"):
		shellArgs = append(shellArgs, "-NoProfile", "-Command", line)
	default:
		shellArgs = append(shellArgs, "-c", line)
	}
	return exec.CommandContext(ctx, shell[0], shellArgs...)
}

func acpShellQuoteArg(arg string) string {
	if runtime.GOOS == "windows" {
		if arg == "" {
			return `""`
		}
		if !strings.ContainsAny(arg, " \t&|<>\"^%") {
			return arg
		}
		return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
	}
	return `'` + strings.ReplaceAll(arg, `'`, `'\''`) + `'`
}

func pathWithin(root, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) && !filepath.IsAbs(rel)
}

func rawStringSlice(value any) []string {
	items, _ := value.([]any)
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, stringValue(item))
	}
	return result
}
