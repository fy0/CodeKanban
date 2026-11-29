package websession

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

func agyTestInteraction(scenario string) acpMessage {
	message := acpMessage{ID: json.RawMessage(`"interaction"`), Method: "session/request_permission"}
	switch scenario {
	case "url":
		message.Method = "elicitation/create"
		message.Params = json.RawMessage(`{"mode":"url","message":"Open link","url":"https://example.invalid","elicitationId":"url-1"}`)
	case "form":
		message.Method = "elicitation/create"
		message.Params = json.RawMessage(`{"mode":"form","message":"Choose settings","requestedSchema":{
			"type":"object","properties":{
				"name":{"type":"string"},
				"enabled":{"type":"boolean"},
				"count":{"type":"integer"},
				"ratio":{"type":"number"},
				"color":{"type":"string","enum":["blue","red"]},
				"choice":{"type":"string","oneOf":[{"const":"fast","title":"Fast mode"}]},
				"features":{"type":"array","items":{"type":"string","oneOf":[{"const":"logs","title":"Logs"},{"const":"metrics","title":"Metrics"}]}}
			}
		}}`)
	default:
		kind, title := "execute", "Run command"
		switch scenario {
		case "plan-kind":
			kind, title = "exit_plan_mode", "Finish planning"
		case "plan-title":
			kind, title = "other", "ExitPlanMode"
		}
		message.Params = json.RawMessage(fmt.Sprintf(`{"sessionId":"agy-native","toolCall":{"toolCallId":"permission-tool","kind":%q,"title":%q},
			"options":[{"optionId":"allow_always","kind":"allow_always"},{"optionId":"allow_once","kind":"allow_once"}]}`, kind, title))
	}
	return message
}

func TestAgyACPPermission(t *testing.T) {
	for _, test := range []struct {
		name, scenario, action string
		permission             PermissionLevel
		kind                   pendingServerRequestKind
		state                  AssistantState
	}{
		{"approve", "permission", "approve", PermissionLevelDefault, pendingServerRequestCommandApproval, AssistantStateWaitingApproval},
		{"reject", "permission", "reject", PermissionLevelDefault, pendingServerRequestCommandApproval, AssistantStateWaitingApproval},
		{"Yolo auto-approves", "permission", "", PermissionLevelYolo, "", ""},
		{"Yolo pauses for exit_plan_mode", "plan-kind", "reject", PermissionLevelYolo, pendingServerRequestPlanApproval, AssistantStateWaitingPlanApproval},
		{"Yolo pauses for ExitPlanMode", "plan-title", "reject", PermissionLevelYolo, pendingServerRequestPlanApproval, AssistantStateWaitingPlanApproval},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager, session, logPath := newAgyTestManager(t, test.scenario)
			session.PermissionLevel = string(test.permission)
			run, _ := startAgyTestTurn(t, manager, session)
			if test.action != "" {
				if !waitForAssistantState(t, manager, session.ID, test.state, time.Now().Add(5*time.Second)) {
					t.Fatalf("did not reach %s", test.state)
				}
				if request, ok := run.pendingApprovalRequest(); !ok || request.Kind != test.kind {
					t.Fatalf("pending approval = %+v, want kind %s", request, test.kind)
				}
				assertAgyEvent(t, waitForTextDeltaTestEvents(t, manager, session.ID, 1), "approval_req", map[string]any{
					"kind": string(test.kind), "iid": "permission-tool",
				})
				if err := manager.respondToApproval(session.ID, test.action); err != nil {
					t.Fatal(err)
				}
			}
			_, events := finishAgyTestTurn(t, manager, run, StatusDone)
			if test.action != "" {
				assertAgyEvent(t, events, "approval_res", map[string]any{"iid": "permission-tool", "act": test.action})
			} else if slices.ContainsFunc(events, func(event Event) bool { return event.Type == "approval_req" }) {
				t.Error("ordinary Yolo permission must not publish an approval request")
			}
			methods := []string{"initialize", "session/new"}
			if test.permission == PermissionLevelYolo {
				methods = append(methods, "session/set_mode")
			}
			frames := readAgyTestFrames(t, logPath, append(methods, "session/prompt", "", "session/close")...)
			want := map[string]any{"outcome": "selected", "optionId": "allow_once"}
			if test.action == "reject" {
				want = map[string]any{"outcome": "cancelled"}
			}
			if got := decodeRawObject(decodeRawObject(frames[len(frames)-2].Result)["outcome"]); !reflect.DeepEqual(got, want) {
				t.Errorf("permission outcome = %v, want %v", got, want)
			}
		})
	}
}

func TestAgyACPElicitation(t *testing.T) {
	for _, test := range []struct {
		name, scenario string
		answers        map[string][]string
		want           map[string]any
	}{
		{"typed answers", "form", map[string][]string{
			"name": {"demo"}, "enabled": {"Yes"}, "count": {"7"}, "ratio": {"1.25"},
			"color": {"blue"}, "choice": {"Fast mode"}, "features": {"Logs", "Metrics"},
		}, map[string]any{"action": "accept", "content": map[string]any{
			"name": "demo", "enabled": true, "count": float64(7), "ratio": 1.25,
			"color": "blue", "choice": "fast", "features": []any{"logs", "metrics"},
		}}},
		{"empty answers", "form", nil, map[string]any{"action": "cancel"}},
		{"unsupported mode", "url", nil, map[string]any{"action": "decline"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager, session, logPath := newAgyTestManager(t, test.scenario)
			session.PermissionLevel = string(PermissionLevelDefault)
			run, _ := startAgyTestTurn(t, manager, session)
			if test.scenario == "form" {
				request := waitForPendingServerRequest(t, manager, session.ID, pendingServerRequestUserInput)
				if request == nil || len(request.Questions) != 7 {
					t.Fatalf("expected seven questions in waiting_input, got %+v", request)
				}
				assertAgyEvent(t, waitForTextDeltaTestEvents(t, manager, session.ID, 1), "user_input_req", map[string]any{
					"iid": request.ItemID, "txt": "Choose settings",
				})
				if err := manager.respondToUserInput(session.ID, request.ItemID, test.answers); err != nil {
					t.Fatal(err)
				}
			}
			_, events := finishAgyTestTurn(t, manager, run, StatusDone)
			if test.scenario == "url" && slices.ContainsFunc(events, func(event Event) bool { return event.Type == "user_input_req" }) {
				t.Error("unsupported elicitation mode must not publish a user input request")
			}
			frames := readAgyTestFrames(t, logPath, "initialize", "session/new", "session/prompt", "", "session/close")
			if got := decodeRawObject(frames[3].Result); !reflect.DeepEqual(got, test.want) {
				t.Errorf("elicitation response = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestAgyACPSteer(t *testing.T) {
	manager, session, logPath := newAgyTestManager(t, "steer")
	session.PermissionLevel = string(PermissionLevelDefault)
	run, _ := startAgyTestTurn(t, manager, session)
	waitAgyTestPrompt(t, logPath)
	pending, err := manager.queuePendingInput(session.ID, "Use the other file", nil, PendingInputModeRedirect, "agy-steer")
	if err != nil {
		t.Fatal(err)
	}
	_, events := finishAgyTestTurn(t, manager, run, StatusDone)
	assertAgyEvent(t, events, "msg_u", map[string]any{"txt": pending.Text})
	manager.mu.RLock()
	delivered, ok := manager.pendingDelivered[session.ID][pending.ID]
	manager.mu.RUnlock()
	if !ok || delivered.Text != pending.Text || len(manager.pendingInputsSnapshot(session.ID)) != 0 {
		t.Errorf("redirect not marked delivered: %+v", delivered)
	}
	frames := readAgyTestFrames(t, logPath, "initialize", "session/new", "session/prompt", "session/prompt", "session/close")
	for index, text := range []string{"Start turn", pending.Text} {
		want := map[string]any{"sessionId": agyTestSessionID, "prompt": []any{map[string]any{"type": "text", "text": text}}}
		if got := decodeRawObject(frames[index+2].Params); !reflect.DeepEqual(got, want) {
			t.Errorf("prompt %d params = %#v, want %#v", index+1, got, want)
		}
	}
}
