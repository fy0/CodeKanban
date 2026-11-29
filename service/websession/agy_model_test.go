package websession

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"code-kanban/model/tables"
)

func agyTestSessionResult(configOptions bool) json.RawMessage {
	const session = `{"sessionId":"agy-native",
		"modes":{"currentModeId":"default","availableModes":[{"id":"default"},{"id":"accept-edits"},{"id":"plan"}]},
		"models":{"availableModels":[
			{"modelId":"gemini-4-neon-high","name":"Gemini Neon","maxContextTokens":524288},
			{"modelId":"gemini-4-neon-low","name":"Gemini Neon","maxContextTokens":262144},
			{"modelId":"gemini-4-neon-xhigh","name":"Gemini Neon","maxContextTokens":1048576},
			{"modelId":"gemini-4-neon-medium","name":"Gemini Neon","maxContextTokens":524288},
			{"modelId":"gemini-fixed","name":"Gemini Fixed","maxContextTokens":32768}
		]}`
	if !configOptions {
		return json.RawMessage(session + `}`)
	}
	return json.RawMessage(session + `,"configOptions":[
		{"id":"model","currentValue":"gemini-fixed","options":[{"value":"gemini-4-neon","name":"Gemini 4 Neon"},{"value":"gemini-fixed","name":"Gemini Fixed"}]},
		{"id":"thought_level","currentValue":"medium","options":[{"value":"medium"},{"value":"high"}]}
	]}`)
}

func TestParseAgySessionModels(t *testing.T) {
	for _, test := range []struct {
		name, displayName string
		configOptions     bool
	}{
		{"config options", "Gemini 4 Neon", true},
		{"available models only", "Gemini Neon", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := []AgyModelInfo{
				{
					Model: "gemini-4-neon", DisplayName: test.displayName, DefaultReasoningEffort: ReasoningEffortMedium,
					SupportedReasoningEfforts: []ReasoningEffort{ReasoningEffortLow, ReasoningEffortMedium, ReasoningEffortHigh, ReasoningEffortXHigh},
					EffortAdjustable:          true, MaxContextTokens: 1048576, SupportsImages: true,
				},
				{
					Model: "gemini-fixed", DisplayName: "Gemini Fixed", DefaultReasoningEffort: ReasoningEffortDefault,
					SupportedReasoningEfforts: []ReasoningEffort{}, MaxContextTokens: 32768, SupportsImages: true,
				},
			}
			if got := parseAgySessionModels(agyTestSessionResult(test.configOptions)); !reflect.DeepEqual(got, want) {
				t.Fatalf("models = %+v, want %+v", got, want)
			}
		})
	}
}

func TestProbeAgyModelCatalog(t *testing.T) {
	for _, test := range []struct {
		name, scenario, authMode string
		wantKey                  bool
		authRequired             bool
		methods                  []string
	}{
		{"account", "catalog", "account", false, false, []string{"initialize", "session/new", "session/close"}},
		{"api key", "catalog", "api_key", true, false, []string{"initialize", "authenticate", "session/new", "session/close"}},
		{"auth required", "auth-required", "account", false, true, []string{"initialize", "session/new"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			command, logPath := agyTestCommand(t, test.scenario)
			manager := &Manager{cfg: Config{
				AgyPath:       command,
				AgyAuthConfig: func() (string, string) { return test.authMode, "configured-test-key" },
			}}
			models, authRequired, err := manager.probeAgyModelCatalog()
			if err != nil || authRequired != test.authRequired {
				t.Fatalf("probe authRequired = %v, err = %v; want %v, nil", authRequired, err, test.authRequired)
			}
			frames := readAgyTestFrames(t, logPath, test.methods...)
			initialize := decodeRawObject(frames[0].Params)
			if numberValue(initialize["protocolVersion"]) != 2 || decodeRawObject(initialize["clientInfo"])["name"] != "codekanban" {
				t.Errorf("unexpected initialize params: %s", frames[0].Params)
			}
			if key := frames[0].APIKey; test.wantKey {
				if key == nil || *key != "configured-test-key" {
					t.Error("configured API key was not injected")
				}
				if got := decodeRawObject(frames[1].Params); !reflect.DeepEqual(got, map[string]any{"methodId": "gemini-api-key"}) {
					t.Errorf("unexpected authenticate params: %v", got)
				}
			} else if key != nil {
				t.Error("GEMINI_API_KEY must not be defined in account mode")
			}
			if authRequired {
				if len(models) != 0 {
					t.Errorf("auth-required probe returned models: %+v", models)
				}
				return
			}
			if len(models) != 2 || models[0].Model != "gemini-4-neon" || models[1].Model != "gemini-fixed" {
				t.Errorf("unexpected catalog: %+v", models)
			}
			if got := decodeRawObject(frames[len(frames)-1].Params)["sessionId"]; got != agyTestSessionID {
				t.Errorf("closed session = %v, want %q", got, agyTestSessionID)
			}
		})
	}
}

func TestApplyAgySessionModel(t *testing.T) {
	for _, test := range []struct {
		scenario string
		methods  []string
		params   []map[string]any
	}{
		{"catalog", []string{"session/set_config_option", "session/set_config_option"}, []map[string]any{
			{"sessionId": agyTestSessionID, "configId": "model", "value": "gemini-4-neon"},
			{"sessionId": agyTestSessionID, "configId": "thought_level", "value": "high"},
		}},
		{"legacy-model", []string{"session/set_model"}, []map[string]any{
			{"sessionId": agyTestSessionID, "modelId": "gemini-4-neon-high"},
		}},
	} {
		t.Run(test.scenario, func(t *testing.T) {
			command, logPath := agyTestCommand(t, test.scenario)
			manager := &Manager{cfg: Config{AgyPath: command}}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cwd := t.TempDir()
			client, _, err := manager.startAgyACP(ctx, cwd)
			if err != nil {
				t.Fatal(err)
			}
			defer client.close()
			result, err := client.request(ctx, "session/new", agySessionParams(cwd, ""))
			if err != nil {
				t.Fatal(err)
			}
			session := tables.WebSessionTable{Model: "gemini-4-neon", ReasoningEffort: "high"}
			if err := applyAgySessionModel(ctx, client, session, agyTestSessionID, result); err != nil {
				t.Fatal(err)
			}
			frames := readAgyTestFrames(t, logPath, append([]string{"initialize", "session/new"}, test.methods...)...)
			for index, frame := range frames[2:] {
				if got, want := decodeRawObject(frame.Params), test.params[index]; !reflect.DeepEqual(got, want) {
					t.Errorf("%s params = %v, want %v", frame.Method, got, want)
				}
			}
		})
	}
}
