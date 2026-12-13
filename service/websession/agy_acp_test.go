package websession

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"code-kanban/model"
	"code-kanban/model/tables"
)

const agyTestSessionID = "agy-native"

type agyTestFrame struct {
	acpMessage
	APIKey *string  `json:"apiKey,omitempty"`
	Args   []string `json:"args,omitempty"`
}

func agyTestAuthStatePath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	geminiDir, _ := agyCommandFlagValue(os.Args, "gemini-dir", "gemini_dir")
	if strings.TrimSpace(geminiDir) == "" || !filepath.IsAbs(geminiDir) {
		geminiDir = filepath.Join(homeDir, ".gemini")
	}
	appDataDir, _ := agyCommandFlagValue(os.Args, "app-data-dir", "app_data_dir")
	if strings.TrimSpace(appDataDir) == "" || filepath.IsAbs(appDataDir) {
		appDataDir = agyDefaultAppDataDir
	}
	return filepath.Join(geminiDir, appDataDir, "cache", "acp-auth-state.json")
}

func TestAgyACPHelperProcess(t *testing.T) {
	if !slices.Contains(os.Args, "agy-acp-helper") {
		return
	}
	scenario := os.Getenv("CODEKANBAN_AGY_TEST_SCENARIO")
	logFile, err := os.Create(os.Getenv("CODEKANBAN_AGY_TEST_LOG"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	log := json.NewEncoder(logFile)
	output := json.NewEncoder(os.Stdout)
	send := func(message acpMessage) {
		message.JSONRPC = "2.0"
		if err := output.Encode(message); err != nil {
			t.Fatal(err)
		}
	}
	update := func(payload string) {
		send(acpMessage{Method: "session/update", Params: json.RawMessage(`{"sessionId":"agy-native","update":` + payload + `}`)})
	}
	const promptEnd = `{"stopReason":"end_turn","usage":{"inputTokens":9488,"outputTokens":94,"totalTokens":9582}}`
	var promptID json.RawMessage
	input := bufio.NewScanner(os.Stdin)
	for input.Scan() {
		var frame agyTestFrame
		if err := json.Unmarshal(input.Bytes(), &frame); err != nil {
			t.Fatal(err)
		}
		if frame.Method == "initialize" {
			if key, ok := os.LookupEnv("GEMINI_API_KEY"); ok {
				frame.APIKey = &key
			}
			frame.Args = append([]string(nil), os.Args...)
		}
		if err := log.Encode(frame); err != nil {
			t.Fatal(err)
		}
		reply := acpMessage{ID: frame.ID, Result: json.RawMessage(`{}`)}
		switch frame.Method {
		case "initialize":
			reply.Result = json.RawMessage(`{"protocolVersion":1}`)
			if scenario == "catalog" || scenario == "v2" || scenario == "steer" || scenario == "auth-state-file" {
				reply.Result = json.RawMessage(`{"protocolVersion":2}`)
			}
		case "session/resume":
			reply.Result = nil
			reply.Error = &acpError{Code: -32601, Message: "not implemented"}
		case "session/load":
			update(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"replayed history"}}`)
			reply.Result = agyTestSessionResult(true)
		case "session/new":
			if scenario == "auth-required" {
				reply.Result = nil
				reply.Error = &acpError{Code: -32000, Message: "login needed"}
			} else if scenario == "auth-state-file" &&
				strings.EqualFold(readAgyACPAuthStateMethod(agyTestAuthStatePath()), "gemini-api-key") &&
				strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) == "" {
				reply.Result = nil
				reply.Error = &acpError{Code: -32000, Message: "Authentication required"}
			} else {
				reply.Result = agyTestSessionResult(scenario != "legacy-model")
			}
		case "session/set_config_option":
			reply.Result = agyTestSessionResult(true)
		case "authenticate":
			if scenario == "auth-state-file" {
				methodID := stringValue(decodeRawObject(frame.Params)["methodId"])
				if methodID != "" {
					statePath := agyTestAuthStatePath()
					if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(statePath, []byte(fmt.Sprintf(`{"methodId":%q}`, methodID)), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
		case "session/set_model", "session/set_mode", "session/close":
		case "session/cancel":
			continue
		case "session/prompt":
			switch scenario {
			case "v1":
				update(`{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Thinking"}}`)
				update(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Fresh answer"}}`)
				update(`{"sessionUpdate":"tool_call","toolCallId":"edit","title":"Edit file","kind":"edit","status":"in_progress"}`)
				update(`{"sessionUpdate":"tool_call_update","toolCallId":"edit","status":"completed","content":[{"type":"diff","path":"example.txt","oldText":"old","newText":"new"}]}`)
				update(`{"sessionUpdate":"plan","entries":[{"content":"Edit example.txt","priority":"medium","status":"completed"}]}`)
				update(`{"sessionUpdate":"session_info_update","title":"Automatic title"}`)
				update(`{"sessionUpdate":"usage_update","used":9582,"size":1048576}`)
			case "v2", "steer":
				send(reply)
				if scenario == "v2" || promptID != nil {
					update(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Fresh answer"}}`)
					update(`{"sessionUpdate":"turn_complete","state":` + promptEnd + `}`)
				}
				promptID = frame.ID
				continue
			case "resume-fallback":
				update(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Fresh answer"}}`)
			case "abort":
				continue
			default:
				promptID = frame.ID
				send(agyTestInteraction(scenario))
				continue
			}
			reply.Result = json.RawMessage(promptEnd)
		case "":
			if string(frame.ID) != `"interaction"` || promptID == nil {
				t.Fatalf("unexpected client response: %s", input.Bytes())
			}
			reply.ID = promptID
			reply.Result = json.RawMessage(promptEnd)
		default:
			t.Fatalf("unexpected client method: %s", frame.Method)
		}
		send(reply)
	}
	if err := input.Err(); err != nil {
		t.Fatal(err)
	}
}

func agyTestCommand(t *testing.T, scenario string) (string, string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "requests.jsonl")
	t.Setenv("CODEKANBAN_AGY_TEST_SCENARIO", scenario)
	t.Setenv("CODEKANBAN_AGY_TEST_LOG", logPath)
	t.Setenv("GEMINI_API_KEY", "inherited-test-key")
	return fmt.Sprintf(`"%s" -test.run=^TestAgyACPHelperProcess$ -- agy-acp-helper`, executable), logPath
}

func readAgyTestFrames(t *testing.T, path string, wantMethods ...string) []agyTestFrame {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var frames []agyTestFrame
	var methods []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var frame agyTestFrame
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, frame)
		methods = append(methods, frame.Method)
	}
	if !slices.Equal(methods, wantMethods) {
		t.Fatalf("ACP methods = %q, want %q", methods, wantMethods)
	}
	return frames
}

func newAgyTestManager(t *testing.T, scenario string) (*Manager, *tables.WebSessionTable, string) {
	t.Helper()
	t.Cleanup(initTestDB(t))
	command, logPath := agyTestCommand(t, scenario)
	manager, err := NewManager(Config{DataDir: t.TempDir(), AgyPath: command}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	return manager, seedWebSessionWithAgent(t, seedProject(t).ID, "Original title", 1, AgentAgy), logPath
}

func startAgyTestTurn(t *testing.T, manager *Manager, session *tables.WebSessionTable) (*activeRun, context.CancelFunc) {
	t.Helper()
	session.Status = string(StatusRunning)
	if err := model.GetDB().Save(session).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	run := &activeRun{runID: "agy-test-turn", sessionID: session.ID, agent: AgentAgy, backend: SessionBackendAgyACP, done: make(chan struct{})}
	manager.runs[session.ID] = run
	go func() {
		defer close(run.done)
		manager.runAgyACPSession(ctx, run, *session, "Start turn", nil)
	}()
	t.Cleanup(func() {
		cancel()
		<-run.done
	})
	return run, cancel
}

func finishAgyTestTurn(t *testing.T, manager *Manager, run *activeRun, status Status) (tables.WebSessionTable, []Event) {
	t.Helper()
	<-run.done
	record, err := manager.GetSession(context.Background(), run.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if record.Status != string(status) {
		t.Fatalf("status = %q, want %q (run error: %s)", record.Status, status, run.lastError)
	}
	return record, readTextDeltaTestEvents(t, manager, run.sessionID)
}

func assertAgyEvent(t *testing.T, events []Event, kind string, fields map[string]any) {
	t.Helper()
	for _, event := range events {
		if event.Type != kind {
			continue
		}
		matches := true
		for key, value := range fields {
			if !reflect.DeepEqual(event.Payload[key], value) {
				matches = false
				break
			}
		}
		if matches {
			return
		}
	}
	t.Fatalf("missing %s event with %#v in %#v", kind, fields, events)
}

func TestAgyACPTurn(t *testing.T) {
	for _, test := range []struct {
		name, scenario, mode, title string
		workflow                    WorkflowMode
		autoTitle                   bool
		contextWindow               int64
	}{
		{"v1 yolo", "v1", "accept-edits", "Automatic title", WorkflowModeDefault, true, 1048576},
		{"v1 manual title", "v1", "accept-edits", "Original title", WorkflowModeDefault, false, 1048576},
		{"v1 plan", "v1", "plan", "Original title", WorkflowModePlan, false, 1048576},
		{"v2 async", "v2", "accept-edits", "Original title", WorkflowModeDefault, false, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager, session, logPath := newAgyTestManager(t, test.scenario)
			session.TitleAuto = test.autoTitle
			session.WorkflowMode = string(test.workflow)
			session.PermissionLevel = string(PermissionLevelYolo)
			run, _ := startAgyTestTurn(t, manager, session)
			record, events := finishAgyTestTurn(t, manager, run, StatusDone)
			if record.Title != test.title {
				t.Errorf("title = %q, want %q", record.Title, test.title)
			}
			if record.SessionContextWindowTokens != test.contextWindow || record.LatestTokenCountTotalTokens != 9582 ||
				record.TotalInputTokens != 9488 || record.TotalOutputTokens != 94 {
				t.Errorf("usage (context, latest, input, output) = (%d, %d, %d, %d), want (%d, 9582, 9488, 94)",
					record.SessionContextWindowTokens, record.LatestTokenCountTotalTokens, record.TotalInputTokens, record.TotalOutputTokens, test.contextWindow)
			}
			assertAgyEvent(t, events, "run_done", map[string]any{"ok": true})
			assertAgyEvent(t, events, "txt_d", map[string]any{"txt": "Fresh answer"})
			usage := map[string]any{"in": float64(9488), "out": float64(94)}
			if test.scenario == "v1" {
				assertAgyEvent(t, events, "tool_end", map[string]any{"kind": "reasoning", "out": "Thinking"})
				assertAgyEvent(t, events, "tool_st", map[string]any{"tid": "edit", "status": "in_progress"})
				assertAgyEvent(t, events, "tool_end", map[string]any{"tid": "edit", "out": "--- example.txt\n+++ example.txt\n-old\n+new"})
				assertAgyEvent(t, events, "plan", map[string]any{"entries": []any{
					map[string]any{"content": "Edit example.txt", "priority": "medium", "status": "completed"},
				}})
				usage["cwt"] = float64(1048576)
			}
			assertAgyEvent(t, events, "usage", usage)
			frames := readAgyTestFrames(t, logPath, "initialize", "session/new", "session/set_mode", "session/prompt", "session/close")
			if got := decodeRawObject(frames[2].Params)["modeId"]; got != test.mode {
				t.Errorf("modeId = %v, want %q", got, test.mode)
			}
			if got := decodeRawObject(frames[4].Params)["sessionId"]; got != agyTestSessionID {
				t.Errorf("closed session = %v, want %q", got, agyTestSessionID)
			}
		})
	}
}

func TestAgyACPMissingAPIKey(t *testing.T) {
	manager, session, logPath := newAgyTestManager(t, "missing-key")
	if err := os.Unsetenv("GEMINI_API_KEY"); err != nil {
		t.Fatal(err)
	}
	manager.cfg.AgyAuthConfig = func() (string, string) { return "api_key", "" }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, apiKeyMode, err := manager.startAgyACP(ctx, session.Cwd)
	if client != nil {
		client.close()
	}
	if client != nil || !apiKeyMode || !isAgyAuthError(err) {
		t.Fatalf("missing key: client started = %v, apiKeyMode = %v, err = %v", client != nil, apiKeyMode, err)
	}
	run, _ := startAgyTestTurn(t, manager, session)
	record, events := finishAgyTestTurn(t, manager, run, StatusError)
	assertAgyEvent(t, events, "run_fail", map[string]any{"code": "agy_auth_required"})
	if shouldAutoRetryFailure(AutoRetryScopeAllFailures, pointerString(record.AutoRetryLastErrorCode), err.Error()) {
		t.Error("AGY authentication failure must not be retried")
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("missing key must fail before starting helper, stat error = %v", err)
	}
}

func TestAgyACPResumeFallbackDrainsReplay(t *testing.T) {
	manager, session, logPath := newAgyTestManager(t, "resume-fallback")
	nativeID := agyTestSessionID
	session.NativeSessionID = &nativeID
	run, _ := startAgyTestTurn(t, manager, session)
	_, events := finishAgyTestTurn(t, manager, run, StatusDone)
	var messages []string
	var starts int
	for _, event := range events {
		switch event.Type {
		case "msg_a_st":
			starts++
		case "txt_d":
			messages = append(messages, stringValue(event.Payload["txt"]))
		}
	}
	if starts != 1 || !slices.Equal(messages, []string{"Fresh answer"}) {
		t.Errorf("projected %d message starts and text %q, want only the fresh answer", starts, messages)
	}
	frames := readAgyTestFrames(t, logPath, "initialize", "session/resume", "session/load", "session/set_mode", "session/prompt", "session/close")
	for _, frame := range frames[1:3] {
		if got := decodeRawObject(frame.Params)["sessionId"]; got != nativeID {
			t.Errorf("%s sessionId = %v, want %q", frame.Method, got, nativeID)
		}
	}
}

func TestAgyACPAbort(t *testing.T) {
	manager, session, logPath := newAgyTestManager(t, "abort")
	run, cancel := startAgyTestTurn(t, manager, session)
	waitAgyTestPrompt(t, logPath)
	client := run.acpClient()
	sent := make(chan []byte, 1)
	client.writeMu.Lock()
	client.stdin = agyCancelRecorder{WriteCloser: client.stdin, sent: sent}
	client.writeMu.Unlock()
	cancel()
	_, events := finishAgyTestTurn(t, manager, run, StatusIdle)
	assertEventTypes(t, events, "run_abort")
	select {
	case data := <-sent:
		var frame acpMessage
		if err := json.Unmarshal(data, &frame); err != nil {
			t.Fatal(err)
		}
		if frame.Method != "session/cancel" || frame.ID != nil || decodeRawObject(frame.Params)["sessionId"] != agyTestSessionID {
			t.Errorf("unexpected cancel notification: %s", data)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelling the turn did not send session/cancel")
	}
}

type agyCancelRecorder struct {
	io.WriteCloser
	sent chan<- []byte
}

func (recorder agyCancelRecorder) Write(data []byte) (int, error) {
	recorder.sent <- data
	return recorder.WriteCloser.Write(data)
}

func waitAgyTestPrompt(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		data, _ := os.ReadFile(path)
		if strings.Contains(string(data), `"method":"session/prompt"`) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("helper did not receive session/prompt")
}
