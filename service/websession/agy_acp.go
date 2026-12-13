package websession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"code-kanban/model/tables"
	"code-kanban/utils"
)

const (
	agyAuthErrorCode                = "agy_auth_required"
	agyAuthIssueAPIKeyStateConflict = "api_key_auth_state_conflict"
	agyDefaultAppDataDir            = "antigravity-cli"
	agyAPIKeyAppDataDir             = "antigravity-cli-api-key"
	agyAutoCompactOverrideEnvName   = "AGY_CLI_AUTO_COMPACT_OVERRIDE"
)

var errAgyAuthentication = errors.New("Antigravity authentication required")

func isAgyAuthError(err error) bool {
	if err == nil {
		return false
	}
	var rpc *acpError
	return errors.Is(err, errAgyAuthentication) || (errors.As(err, &rpc) && rpc.Code == -32000) ||
		strings.Contains(strings.ToLower(err.Error()), "authentication required")
}

func agyCommandFlagValue(parts []string, names ...string) (string, bool) {
	var (
		value string
		found bool
	)
	for index := 1; index < len(parts); index++ {
		arg := parts[index]
		if !strings.HasPrefix(arg, "-") || arg == "-" || arg == "--" {
			continue
		}
		trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		name, eqValue, hasEquals := strings.Cut(trimmed, "=")
		if !slices.Contains(names, name) {
			continue
		}
		value, found = "", true
		if hasEquals {
			value = eqValue
		} else if index+1 < len(parts) && !strings.HasPrefix(parts[index+1], "-") {
			value = parts[index+1]
			index++
		}
	}
	return value, found
}

func agyACPArgs(command string, apiKeyMode bool) []string {
	args := []string{"acp", "--stdio"}
	if apiKeyMode {
		if _, ok := agyCommandFlagValue(splitCommandParts(command), "app-data-dir", "app_data_dir"); !ok {
			args = append(args, "--app-data-dir", agyAPIKeyAppDataDir)
		}
	}
	return args
}

func agyACPAuthStatePath(command string) string {
	parts := splitCommandParts(command)
	if len(parts) == 0 {
		return ""
	}
	// A relative Gemini root depends on the CLI working directory. Never
	// substitute the default account cache for an ambiguous explicit path.
	geminiDir, supplied := agyCommandFlagValue(parts, "gemini-dir", "gemini_dir")
	if supplied {
		if !filepath.IsAbs(geminiDir) {
			return ""
		}
	} else {
		homeDir, err := os.UserHomeDir()
		if err != nil || homeDir == "" {
			return ""
		}
		geminiDir = filepath.Join(homeDir, ".gemini")
	}
	appDataDir, supplied := agyCommandFlagValue(parts, "app-data-dir", "app_data_dir")
	if !supplied {
		appDataDir = agyDefaultAppDataDir
	} else if !filepath.IsLocal(appDataDir) || filepath.Clean(appDataDir) == "." {
		return ""
	}
	return filepath.Join(geminiDir, appDataDir, "cache", "acp-auth-state.json")
}

func readAgyACPAuthStateMethod(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	var state struct {
		MethodID string `json:"methodId"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return ""
	}
	return strings.TrimSpace(state.MethodID)
}

func detectAgyAPIKeyAuthStateConflict(command string) (string, bool) {
	path := agyACPAuthStatePath(command)
	if !strings.EqualFold(readAgyACPAuthStateMethod(path), "gemini-api-key") {
		return "", false
	}
	return path, true
}

func (m *Manager) ResetAgyAPIKeyAuthStateConflict() (bool, error) {
	if m == nil {
		return false, nil
	}
	if apiKeyMode, _ := m.agyAuthSettings(); apiKeyMode {
		return false, nil
	}
	path, conflict := detectAgyAPIKeyAuthStateConflict(m.cfg.AgyPath)
	if !conflict {
		return false, nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	m.codexContextWindow.agyModels.invalidate()
	return true, nil
}

func (m *Manager) agyAuthenticationError(apiKeyMode bool) error {
	if apiKeyMode {
		return fmt.Errorf("%w: set a valid Gemini API Key in settings or GEMINI_API_KEY", errAgyAuthentication)
	}
	if conflictPath, conflict := detectAgyAPIKeyAuthStateConflict(m.cfg.AgyPath); conflict {
		return fmt.Errorf(
			"%w: ACP auth state file %s is set to gemini-api-key; delete that file or run agy acp --login to use Google account mode",
			errAgyAuthentication,
			conflictPath,
		)
	}
	return fmt.Errorf("%w: run agy or agy acp --login, or switch to Gemini API Key mode in settings", errAgyAuthentication)
}

func (m *Manager) agyAuthSettings() (apiKeyMode bool, key string) {
	if m.cfg.AgyAuthConfig == nil {
		return false, ""
	}
	mode, configuredKey := m.cfg.AgyAuthConfig()
	return strings.EqualFold(strings.TrimSpace(mode), "api_key"), strings.TrimSpace(configuredKey)
}

func (m *Manager) agyProcessEnv(contextWindowSetting int64) (env []string, apiKeyMode bool, err error) {
	apiKeyMode, key := m.agyAuthSettings()
	if apiKeyMode {
		key = firstNonEmpty(key, strings.TrimSpace(os.Getenv("GEMINI_API_KEY")))
		if key == "" {
			return nil, true, m.agyAuthenticationError(true)
		}
	}
	env = os.Environ()
	filtered := env[:0]
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if name != "GEMINI_API_KEY" && (runtime.GOOS != "windows" || !strings.EqualFold(name, "GEMINI_API_KEY")) {
			filtered = append(filtered, entry)
		}
	}
	if apiKeyMode {
		filtered = append(filtered, "GEMINI_API_KEY="+key)
	}
	if contextWindowSetting > 0 {
		filtered = withEnvironmentValue(filtered, agyAutoCompactOverrideEnvName, strconv.FormatInt(contextWindowSetting, 10))
	}
	return filtered, apiKeyMode, nil
}

func (m *Manager) startAgyACP(ctx context.Context, cwd string) (*acpClient, bool, error) {
	return m.startAgyACPWithContextWindow(ctx, cwd, 0)
}

func (m *Manager) startAgyACPWithContextWindow(ctx context.Context, cwd string, contextWindowSetting int64) (*acpClient, bool, error) {
	env, apiKeyMode, err := m.agyProcessEnv(contextWindowSetting)
	if err != nil {
		return nil, apiKeyMode, err
	}
	client, err := startACPClient(ctx, m.cfg.AgyPath, agyACPArgs(m.cfg.AgyPath, apiKeyMode), cwd, env)
	if err != nil {
		return nil, apiKeyMode, fmt.Errorf("start Antigravity ACP: %w", err)
	}
	client.name = "Antigravity ACP"
	client.shell, _ = utils.ResolveShellCommand("", m.terminalShellConfig())
	discard := func(message acpMessage) { rejectDetachedAgyRequest(client, message) }
	result, err := client.requestDrainingEvents(ctx, "initialize", map[string]any{
		"protocolVersion":    2,
		"clientCapabilities": map[string]any{"elicitation": map[string]any{"form": map[string]any{}}},
		"clientInfo":         map[string]any{"name": "codekanban", "version": firstNonEmpty(m.cfg.ClientVersion, "0.0.0")},
	}, discard)
	if err == nil {
		client.negotiateProtocol(result)
		if apiKeyMode {
			_, err = client.requestDrainingEvents(ctx, "authenticate", map[string]any{"methodId": "gemini-api-key"}, discard)
		}
	}
	if err != nil {
		client.close()
		if isAgyAuthError(err) {
			return nil, apiKeyMode, m.agyAuthenticationError(apiKeyMode)
		}
		return nil, apiKeyMode, fmt.Errorf("initialize Antigravity ACP: %w", err)
	}
	return client, apiKeyMode, nil
}

func agySessionParams(cwd, sessionID string) map[string]any {
	params := map[string]any{"cwd": cwd, "mcpServers": []any{}}
	if sessionID != "" {
		params["sessionId"] = sessionID
	}
	return params
}

func agyCreatedSessionID(raw json.RawMessage) (string, error) {
	var result struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || strings.TrimSpace(result.SessionID) == "" {
		return "", errors.New("Antigravity session/new returned no sessionId")
	}
	return result.SessionID, nil
}

func rejectDetachedAgyRequest(client *acpClient, message acpMessage) {
	if message.ID == nil {
		return
	}
	switch message.Method {
	case "elicitation/create":
		_ = client.respond(message.ID, map[string]any{"action": "decline"})
	case "session/request_permission":
		_ = client.respond(message.ID, agyPermissionResponse("reject", nil))
	default:
		_ = client.respondError(message.ID, -32601, "unsupported method: "+message.Method)
	}
}

func (m *Manager) runAgyACPSession(ctx context.Context, run *activeRun, session tables.WebSessionTable, text string, attachments []Attachment) {
	images, err := m.piPromptImages(attachments)
	if err != nil {
		m.handleRunFailure(session.ID, session, run, err)
		return
	}
	client, apiKeyMode, err := m.startAgyACPWithContextWindow(ctx, session.Cwd, session.ContextWindowSetting)
	if err != nil {
		m.handleRunFailure(session.ID, session, run, err)
		return
	}
	defer client.close()
	run.setACPClient(client)
	run.setCommand(client.cmd)

	nativeID := pointerString(session.NativeSessionID)
	params := agySessionParams(session.Cwd, nativeID)
	discard := func(message acpMessage) { rejectDetachedAgyRequest(client, message) }
	var sessionResult json.RawMessage
	if nativeID == "" {
		sessionResult, err = client.requestDrainingEvents(ctx, "session/new", params, discard)
		if err == nil {
			nativeID, err = agyCreatedSessionID(sessionResult)
		}
		if err == nil {
			session.NativeSessionID = &nativeID
			applied := session.ContextWindowSetting
			session.AppliedContextWindowSetting = &applied
			err = m.updateRuntimeState(ctx, session.ID, map[string]any{
				"native_session_id":              nativeID,
				"applied_context_window_setting": applied,
				"updated_at":                     time.Now(),
			})
		}
	} else {
		sessionResult, err = client.requestDrainingEvents(ctx, "session/resume", params, discard)
		if err != nil && !isAgyAuthError(err) && ctx.Err() == nil {
			sessionResult, err = client.requestDrainingEvents(ctx, "session/load", params, discard)
		}
		if err == nil {
			applied := session.ContextWindowSetting
			session.AppliedContextWindowSetting = &applied
			_ = m.updateRuntimeState(ctx, session.ID, map[string]any{
				"applied_context_window_setting": applied,
				"updated_at":                     time.Now(),
			})
		}
	}
	if err != nil {
		m.handleRunFailure(session.ID, session, run, m.agyRuntimeError("attach session", apiKeyMode, err))
		return
	}
	proj := agyRunProjection{manager: m, session: session, run: run, tools: make(map[string]map[string]any)}
	var live atomic.Bool
	terminal := make(chan agyPromptEnd, 1)
	eventsDone := make(chan struct{})
	go func() {
		defer close(eventsDone)
		for message := range client.events {
			m.dispatchAgyACPMessage(client, &proj, message, live.Load(), terminal)
		}
	}()
	client.setSessionModes(nativeID, parseACPSessionModes(sessionResult), false)
	run.mu.Lock()
	run.acpSessionID = nativeID
	run.mu.Unlock()
	err = m.syncACPSessionMode(ctx, session.ID)

	promptCtx, cancelPrompt := context.WithCancel(ctx)
	defer cancelPrompt()
	var end agyPromptEnd
	if err == nil {
		err = applyAgySessionModel(ctx, client, session, nativeID, sessionResult)
	}
	if err == nil {
		if current, readErr := m.GetSession(ctx, session.ID); readErr == nil {
			text = agyPromptText(client, current, text)
		}
		live.Store(true)
		var result json.RawMessage
		result, err = client.requestAfterSend(promptCtx, "session/prompt", agyPromptParams(nativeID, text, images), func() {
			run.mu.Lock()
			run.agySteer = &agySteerState{ctx: promptCtx}
			run.mu.Unlock()
			m.triggerPendingProcessing(session.ID)
		})
		if err == nil && client.protocolVersion >= 2 {
			end, err = waitAgyPromptEnd(ctx, client, terminal, eventsDone)
			if len(end.usage) == 0 {
				end.usage = decodeRawObject(decodeRawObject(result)["usage"])
			}
		} else if err == nil {
			end = parseAgyPromptEnd(decodeRawObject(result))
		}
	}
	run.mu.Lock()
	steer := run.agySteer
	run.agySteer = nil
	run.mu.Unlock()
	aborted := ctx.Err() != nil || run.abortRequestedSnapshot() || end.cancelled
	failed := err != nil || end.err != nil
	if aborted || failed {
		live.Store(false)
		if aborted {
			run.cancelAgyTurn()
		}
		cancelPrompt()
		client.close()
	}
	if steer != nil {
		steer.Wait()
	}
	live.Store(false)
	if ctx.Err() != nil || run.abortRequestedSnapshot() {
		run.cancelAgyTurn()
	} else if !failed {
		client.closeSession(ctx, nativeID)
	}
	client.close()
	<-eventsDone
	proj.closeMessage()
	if end.usage != nil {
		m.observeAgyTokenSpeed(session, run, "prompt_end", end.usage)
		if !proj.streamedTokens {
			proj.applyUsage(end.usage)
		}
	}
	if ctx.Err() != nil || run.abortRequestedSnapshot() || end.cancelled {
		_ = m.finalizeLatestTurnUsage(context.Background(), session.ID)
		m.finishAbortedRun(session.ID, session, run)
		return
	}
	if err = errors.Join(err, end.err); err != nil {
		m.handleRunFailure(session.ID, session, run, m.agyRuntimeError("run session", apiKeyMode, err))
		return
	}
	m.finishAgyRun(session, run)
}

func (m *Manager) agyRuntimeError(operation string, apiKeyMode bool, err error) error {
	if isAgyAuthError(err) {
		return m.agyAuthenticationError(apiKeyMode)
	}
	return fmt.Errorf("Antigravity ACP %s: %w", operation, err)
}

func agyPromptParams(nativeID, text string, images []piRPCImage) map[string]any {
	prompt := make([]map[string]any, 0, 1+len(images))
	if strings.TrimSpace(text) != "" {
		prompt = append(prompt, map[string]any{"type": "text", "text": text})
	}
	for _, image := range images {
		prompt = append(prompt, map[string]any{"type": image.Type, "data": image.Data, "mimeType": image.MimeType})
	}
	return map[string]any{"sessionId": nativeID, "prompt": prompt}
}

func (r *activeRun) cancelAgyTurn() {
	r.mu.Lock()
	r.abortRequested = true
	client, sessionID := r.acpApp, r.acpSessionID
	r.mu.Unlock()
	if client == nil || sessionID == "" {
		return
	}
	r.acpCancelOnce.Do(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = client.notify("session/cancel", map[string]any{"sessionId": sessionID})
		}()
		timer := time.NewTimer(100 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
		}
	})
}

func (m *Manager) syncACPSessionMode(ctx context.Context, sessionID string) error {
	m.mu.RLock()
	run := m.runs[sessionID]
	m.mu.RUnlock()
	if run == nil {
		return nil
	}
	if run.backend == SessionBackendDevinACP {
		m.syncDevinSessionMode(ctx, sessionID)
		return nil
	}
	if run.backend != SessionBackendAgyACP {
		return nil
	}
	client, nativeID := run.acpTarget()
	if client == nil || nativeID == "" {
		return nil
	}
	client.modeRequestMu.Lock()
	defer client.modeRequestMu.Unlock()
	if pending, ok := run.pendingApprovalRequest(); ok && pending.Kind == pendingServerRequestPlanApproval {
		return nil
	}
	session, err := m.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}
	modes, _ := client.sessionModesSnapshot()
	mode := agySessionModeID(session, modes)
	if mode == "" || mode == modes.CurrentModeID {
		return nil
	}
	modeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := client.request(modeCtx, "session/set_mode", map[string]any{"sessionId": nativeID, "modeId": mode}); err != nil {
		if isAgyAuthError(err) {
			return err
		}
		m.appendRunNote(sessionID, session, run, "warning", "Antigravity mode switch failed: "+err.Error(), nil)
		return nil
	}
	updated := *modes
	updated.CurrentModeID = mode
	client.setSessionModes(nativeID, &updated, true)
	return nil
}

func agySessionModeID(session tables.WebSessionTable, modes *acpSessionModes) string {
	if modes == nil {
		return ""
	}
	mode := "default"
	if effectiveWorkflowMode(session) == WorkflowModePlan {
		mode = "plan"
	} else if effectivePermissionLevel(session) != PermissionLevelDefault {
		mode = "accept-edits"
		if modes.AvailableModeIDs["auto"] {
			mode = "auto"
		}
	}
	if modes.AvailableModeIDs[mode] {
		return mode
	}
	return ""
}

func agyPromptText(client *acpClient, session tables.WebSessionTable, text string) string {
	mode := effectiveWorkflowMode(session)
	modes, _ := client.sessionModesSnapshot()
	if mode == WorkflowModePlan && (modes == nil || modes.CurrentModeID != "plan") {
		return preparePromptText(text, mode)
	}
	return text
}

type agySteerState struct {
	ctx     context.Context
	writing bool
	sync.WaitGroup
}

func (m *Manager) steerActiveAgyTurn(ctx context.Context, run *activeRun, pending PendingInput) (bool, error) {
	session, err := m.GetSession(ctx, run.sessionID)
	if err != nil {
		return false, err
	}
	attachments := make([]Attachment, 0, len(pending.AttachmentIDs))
	for _, id := range pending.AttachmentIDs {
		attachment, err := m.loadAttachment(id)
		if err != nil {
			return false, err
		}
		attachments = append(attachments, attachment)
	}
	images, err := m.piPromptImages(attachments)
	if err != nil {
		return false, err
	}
	run.mu.Lock()
	steer := run.agySteer
	if steer == nil || steer.writing || run.pendingServerReq != nil || run.abortRequested {
		run.mu.Unlock()
		return false, nil
	}
	steer.writing = true
	steer.Add(1)
	client, sessionID := run.acpApp, run.acpSessionID
	run.mu.Unlock()
	go func() {
		defer steer.Done()
		released := false
		release := func() {
			run.mu.Lock()
			steer.writing = false
			run.mu.Unlock()
			released = true
			m.triggerPendingProcessing(session.ID)
		}
		delivered := func() {
			messageID := utils.NewID()
			_, _ = m.appendAndBroadcast(context.Background(), session.ID, session, Event{
				ID: utils.NewID(), Type: "msg_u", RunID: run.runID, ParentID: messageID, Timestamp: time.Now(),
				Payload: map[string]any{"mid": messageID, "txt": pending.Text, "atts": attachmentPayloads(attachments)},
			})
			m.markPendingInputDelivered(session.ID, pending)
			release()
		}
		text := agyPromptText(client, session, pending.Text)
		var onSent func()
		if client.protocolVersion <= 1 {
			onSent = delivered
		}
		_, err := client.requestAfterSend(steer.ctx, "session/prompt", agyPromptParams(sessionID, text, images), onSent)
		if released {
			if err != nil && steer.ctx.Err() == nil {
				m.appendRunNote(session.ID, session, run, "warning", "Antigravity steer failed: "+err.Error(), nil)
			}
			return
		}
		if err == nil {
			delivered()
			return
		}
		if steer.ctx.Err() == nil {
			pending = failedPendingInput(pending, "agy_steer", err)
		}
		m.prependPendingInput(session.ID, pending)
		m.broadcastPendingInputs(session.ID)
		release()
	}()
	return true, nil
}

type agyPromptEnd struct {
	terminal  bool
	cancelled bool
	usage     map[string]any
	err       error
}

func parseAgyPromptEnd(update map[string]any) agyPromptEnd {
	kind := stringValue(update["sessionUpdate"])
	switch kind {
	case "tool_call", "tool_call_update":
		return agyPromptEnd{}
	}
	state := decodeRawObject(update["state"])
	stopReason := firstNonEmpty(stringValue(update["stopReason"]), stringValue(state["stopReason"]))
	rawError := update["error"]
	if rawError == nil {
		rawError = state["error"]
	}
	end := agyPromptEnd{terminal: kind == "turn_complete" || stopReason != "" || rawError != nil}
	for _, value := range []string{stringValue(state["status"]), stringValue(state["state"]), stringValue(update["status"]), stringValue(update["state"]), stopReason} {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "idle", "completed", "done", "end_turn":
			end.terminal = true
		case "cancelled", "canceled":
			end.terminal = true
			end.cancelled = true
		case "failed", "error":
			end.terminal = true
			end.err = errors.New("Antigravity turn failed")
		}
	}
	if rawError != nil {
		data := decodeRawObject(rawError)
		message := firstNonEmpty(stringValue(data["message"]), stringValue(rawError), "Antigravity turn failed")
		end.err = &acpError{Code: int(numberValue(data["code"])), Message: message}
	}
	end.usage = decodeRawObject(update["usage"])
	if len(end.usage) == 0 {
		end.usage = decodeRawObject(state["usage"])
	}
	return end
}

func waitAgyPromptEnd(ctx context.Context, client *acpClient, terminal <-chan agyPromptEnd, eventsDone <-chan struct{}) (agyPromptEnd, error) {
	select {
	case end := <-terminal:
		return end, nil
	case <-ctx.Done():
		return agyPromptEnd{}, ctx.Err()
	case <-eventsDone:
		select {
		case end := <-terminal:
			return end, nil
		default:
			return agyPromptEnd{}, client.processClosedError()
		}
	}
}

func (m *Manager) dispatchAgyACPMessage(client *acpClient, proj *agyRunProjection, message acpMessage, live bool, terminal chan<- agyPromptEnd) {
	if message.ID != nil {
		if !live {
			rejectDetachedAgyRequest(client, message)
			return
		}
		params := decodeRawObject(message.Params)
		switch message.Method {
		case "elicitation/create":
			m.handleAgyElicitation(client, proj, message.ID, params)
		case "session/request_permission":
			m.handleAgyPermission(client, proj, message.ID, params)
		case "terminal/wait_for_exit":
			go client.handleACPTerminalRequest(message, proj.session.Cwd, false)
		case "terminal/create", "terminal/output", "terminal/kill", "terminal/release":
			client.handleACPTerminalRequest(message, proj.session.Cwd, false)
		default:
			_ = client.respondError(message.ID, -32601, "unsupported method: "+message.Method)
		}
		return
	}
	params := decodeRawObject(message.Params)
	_, kind, _ := strings.Cut(message.Method, "/")
	if kind == "" {
		kind = message.Method
	}
	update := params
	if nested, ok := params["update"].(map[string]any); ok {
		update = nested
		for _, field := range []string{"state", "status", "stopReason", "usage", "error"} {
			if value, present := params[field]; present && update[field] == nil {
				update[field] = value
			}
		}
	}
	if update["sessionUpdate"] == nil {
		if kind == "update" {
			update["sessionUpdate"] = update["type"]
		} else {
			update["sessionUpdate"] = kind
		}
	}
	if update["sessionUpdate"] == "available_commands_update" {
		return
	}
	proj.update(update)
	if live && client.protocolVersion >= 2 {
		if end := parseAgyPromptEnd(update); end.terminal {
			select {
			case terminal <- end:
			default:
			}
		}
	}
}

func agyPermissionResponse(action string, params map[string]any) map[string]any {
	outcome := map[string]any{"outcome": "cancelled"}
	options, _ := params["options"].([]any)
	for _, item := range options {
		option := decodeRawObject(item)
		kind := stringValue(option["kind"])
		optionID := stringValue(option["optionId"])
		if action != "reject" && optionID != "" && strings.HasPrefix(kind, "allow") {
			outcome = map[string]any{"outcome": "selected", "optionId": optionID}
			if kind == "allow_once" {
				break
			}
		}
	}
	return map[string]any{"outcome": outcome}
}

func (m *Manager) handleAgyPermission(client *acpClient, proj *agyRunProjection, id json.RawMessage, params map[string]any) {
	session, err := m.GetSession(context.Background(), proj.session.ID)
	if err != nil {
		_ = client.respond(id, agyPermissionResponse("reject", params))
		return
	}
	tool := decodeRawObject(params["toolCall"])
	itemID := stringValue(tool["toolCallId"])
	tracked := proj.tools[itemID]
	title := firstNonEmpty(stringValue(tool["title"]), stringValue(tracked["title"]))
	toolName := strings.NewReplacer(" ", "", "_", "", "-", "").Replace(strings.ToLower(title))
	planExit := devinPermissionIsPlanExit(params) || devinToolCallIsPlanExit(tracked) ||
		strings.EqualFold(stringValue(tool["kind"]), "exit_plan_mode") || toolName == "exitplanmode"
	if !planExit && effectivePermissionLevel(session) == PermissionLevelYolo {
		_ = client.respond(id, agyPermissionResponse("approve", params))
		return
	}
	kind := pendingServerRequestCommandApproval
	assistantState := AssistantStateWaitingApproval
	if planExit {
		kind = pendingServerRequestPlanApproval
		assistantState = AssistantStateWaitingPlanApproval
		title = "Exit plan mode"
		proj.run.markCompletedPlanTool()
	}
	if itemID == "" {
		itemID = utils.NewID()
	}
	request := &pendingServerRequest{RawID: id, Kind: kind, ItemID: itemID, Permissions: params,
		Prompt:  firstNonEmpty(stringValue(params["reason"]), title, "Antigravity is waiting for permission to continue."),
		Command: devinToolInputCommand(firstNonNilValue(tool["rawInput"], tracked["rawInput"]))}
	if !m.publishAgyServerRequest(proj, request, assistantState, "approval_req", map[string]any{
		"iid": itemID, "kind": string(kind), "prompt": request.Prompt, "command": request.Command,
	}) {
		_ = client.respond(id, agyPermissionResponse("reject", params))
	}
}

func (m *Manager) publishAgyServerRequest(proj *agyRunProjection, request *pendingServerRequest, state AssistantState, eventType string, payload map[string]any) bool {
	run, session := proj.run, proj.session
	now := time.Now()
	request.RequestedAt = &now
	run.mu.Lock()
	if run.pendingServerReq != nil || run.abortRequested {
		run.mu.Unlock()
		return false
	}
	run.pendingServerReq = request
	run.mu.Unlock()
	m.pauseActiveCallTimeout(run)
	_ = m.updateRuntimeState(context.Background(), session.ID, applyAssistantStateUpdates(map[string]any{"updated_at": now}, state, now))
	proj.emit(eventType, run.assistantMessageIDSnapshot(), payload)
	m.broadcastSessionSummary(context.Background(), session.ID)
	return true
}

func agyElicitationProperties(params map[string]any) map[string]any {
	return decodeRawObject(decodeRawObject(params["requestedSchema"])["properties"])
}

func agyElicitationOptions(property map[string]any) []toolRequestOption {
	var options []toolRequestOption
	if stringValue(property["type"]) == "boolean" {
		return []toolRequestOption{{Label: "Yes"}, {Label: "No"}}
	}
	if stringValue(property["type"]) == "array" {
		property = decodeRawObject(property["items"])
	}
	enum, _ := property["enum"].([]any)
	for _, value := range enum {
		options = append(options, toolRequestOption{Label: fmt.Sprint(value)})
	}
	choices, _ := property["oneOf"].([]any)
	for _, raw := range choices {
		choice := decodeRawObject(raw)
		if value, ok := choice["const"]; ok && value != nil {
			options = append(options, toolRequestOption{
				Label: firstNonEmpty(stringValue(choice["title"]), fmt.Sprint(value)), Description: stringValue(choice["description"]),
			})
		}
	}
	return options
}

func (m *Manager) handleAgyElicitation(client *acpClient, proj *agyRunProjection, id json.RawMessage, params map[string]any) {
	mode := stringValue(params["mode"])
	if mode != "" && mode != "form" {
		_ = client.respond(id, map[string]any{"action": "decline"})
		return
	}
	message := stringValue(params["message"])
	properties := agyElicitationProperties(params)
	questions := make([]toolRequestQuestion, 0, len(properties))
	for _, key := range slices.Sorted(maps.Keys(properties)) {
		property := decodeRawObject(properties[key])
		options := agyElicitationOptions(property)
		questions = append(questions, toolRequestQuestion{
			ID: key, Header: firstNonEmpty(stringValue(property["title"]), key),
			Question: firstNonEmpty(stringValue(property["description"]), stringValue(property["title"]), key),
			IsOther:  len(options) == 0, MultiSelect: stringValue(property["type"]) == "array" && len(options) > 0, Options: options,
		})
	}
	request := &pendingServerRequest{RawID: id, Kind: pendingServerRequestUserInput, ItemID: utils.NewID(), Prompt: message, Questions: questions, Permissions: params}
	if len(questions) == 0 || !m.publishAgyServerRequest(proj, request, AssistantStateWaitingInput, "user_input_req", map[string]any{
		"iid": request.ItemID, "txt": message, "qs": questions,
	}) {
		_ = client.respond(id, map[string]any{"action": "decline"})
	}
}

func agyMapChoiceValue(property map[string]any, value string) string {
	choices, _ := property["oneOf"].([]any)
	for _, rawChoice := range choices {
		choice := decodeRawObject(rawChoice)
		if choice["const"] != nil && value == stringValue(choice["title"]) {
			return fmt.Sprint(choice["const"])
		}
	}
	return value
}

func agyElicitationResponse(params map[string]any, answers map[string][]string) (map[string]any, error) {
	content := make(map[string]any)
	for key, raw := range agyElicitationProperties(params) {
		values := answers[key]
		if len(values) == 0 {
			continue
		}
		property := decodeRawObject(raw)
		value := agyMapChoiceValue(property, values[0])
		var err error
		switch stringValue(property["type"]) {
		case "array":
			itemSchema := decodeRawObject(property["items"])
			mapped := make([]string, len(values))
			for i, item := range values {
				mapped[i] = agyMapChoiceValue(itemSchema, item)
			}
			content[key] = mapped
		case "boolean":
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "yes":
				content[key] = true
			case "no":
				content[key] = false
			default:
				content[key], err = strconv.ParseBool(strings.TrimSpace(value))
			}
		case "integer":
			content[key], err = strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		case "number":
			content[key], err = strconv.ParseFloat(strings.TrimSpace(value), 64)
		default:
			content[key] = value
		}
		if err != nil {
			return nil, fmt.Errorf("invalid Antigravity answer for %q: %w", key, err)
		}
	}
	if len(content) == 0 {
		return map[string]any{"action": "cancel"}, nil
	}
	return map[string]any{"action": "accept", "content": content}, nil
}
