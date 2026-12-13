package websession

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"code-kanban/model/tables"
)

func agyTestSessionResult(configOptions bool) json.RawMessage {
	const session = `{"sessionId":"agy-native",
		"modes":{"currentModeId":"default","availableModes":[{"id":"default"},{"id":"accept-edits"},{"id":"plan"}]},
		"models":{"availableModels":[
			{"modelId":"gemini-2.5-pro-high","name":"Gemini Pro","maxContextTokens":524288},
			{"modelId":"gemini-2.5-pro-low","name":"Gemini Pro","maxContextTokens":262144},
			{"modelId":"gemini-2.5-pro-xhigh","name":"Gemini Pro","maxContextTokens":1048576},
			{"modelId":"gemini-2.5-pro-medium","name":"Gemini Pro","maxContextTokens":524288},
			{"modelId":"gemini-fixed","name":"Gemini Fixed","maxContextTokens":32768}
		]}`
	if !configOptions {
		return json.RawMessage(session + `}`)
	}
	return json.RawMessage(session + `,"configOptions":[
		{"id":"model","currentValue":"gemini-fixed","options":[{"value":"gemini-2.5-pro","name":"Gemini 2.5 Pro"},{"value":"gemini-fixed","name":"Gemini Fixed"}]},
		{"id":"thought_level","currentValue":"medium","options":[{"value":"medium"},{"value":"high"}]}
	]}`)
}

func TestParseAgySessionModels(t *testing.T) {
	for _, test := range []struct {
		name, displayName string
		configOptions     bool
	}{
		{"config options", "Gemini 2.5 Pro", true},
		{"available models only", "Gemini Pro", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := []AgyModelInfo{
				{
					Model: "gemini-2.5-pro", DisplayName: test.displayName, DefaultReasoningEffort: ReasoningEffortMedium,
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

func TestParseAgySessionCatalogDefaults(t *testing.T) {
	t.Run("config options model and thought_level", func(t *testing.T) {
		raw := json.RawMessage(`{
			"sessionId":"agy-native",
			"models":{
				"currentModelId":"gemini-4-neon-high",
				"availableModels":[
					{"modelId":"gemini-4-neon-low","name":"Gemini 4 Neon (Low)"},
					{"modelId":"gemini-4-neon-medium","name":"Gemini 4 Neon (Medium)"},
					{"modelId":"gemini-4-neon-high","name":"Gemini 4 Neon (High)"},
					{"modelId":"gemini-4-neon-xhigh","name":"Gemini 4 Neon (XHigh)"}
				]
			},
			"configOptions":[
				{"id":"model","currentValue":"gemini-4-neon","options":[{"value":"gemini-4-neon","name":"Gemini 4 Neon"}]},
				{"id":"thought_level","currentValue":"high","options":[{"value":"low"},{"value":"medium"},{"value":"high"},{"value":"xhigh"}]}
			]
		}`)
		models, defaultModel, defaultEffort := parseAgySessionCatalog(raw)
		if defaultModel != "gemini-4-neon" || defaultEffort != ReasoningEffortHigh {
			t.Fatalf("defaults = (%q, %q), want (%q, %q)", defaultModel, defaultEffort, "gemini-4-neon", ReasoningEffortHigh)
		}
		if len(models) != 1 || models[0].DefaultReasoningEffort != ReasoningEffortHigh {
			t.Fatalf("model default reasoning effort = %+v, want high", models)
		}
	})

	t.Run("fallback to models.currentModelId without configOptions", func(t *testing.T) {
		raw := json.RawMessage(`{
			"sessionId":"agy-native",
			"models":{
				"currentModelId":"gemini-4-neon-xhigh",
				"availableModels":[
					{"modelId":"gemini-4-neon-low","name":"Gemini 4 Neon (Low)"},
					{"modelId":"gemini-4-neon-xhigh","name":"Gemini 4 Neon (XHigh)"}
				]
			}
		}`)
		models, defaultModel, defaultEffort := parseAgySessionCatalog(raw)
		if defaultModel != "gemini-4-neon" || defaultEffort != ReasoningEffortXHigh {
			t.Fatalf("defaults = (%q, %q), want (%q, %q)", defaultModel, defaultEffort, "gemini-4-neon", ReasoningEffortXHigh)
		}
		if len(models) != 1 || models[0].DefaultReasoningEffort != ReasoningEffortXHigh {
			t.Fatalf("model default reasoning effort = %+v, want xhigh", models)
		}
	})

	t.Run("non-adjustable default model clears default effort", func(t *testing.T) {
		_, defaultModel, defaultEffort := parseAgySessionCatalog(agyTestSessionResult(true))
		if defaultModel != "gemini-fixed" || defaultEffort != ReasoningEffortDefault {
			t.Fatalf("defaults = (%q, %q), want (%q, %q)", defaultModel, defaultEffort, "gemini-fixed", ReasoningEffortDefault)
		}
	})
}

func setTestHomeDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

func writeTestAgyAuthState(t *testing.T, homeDir, appDataDir, methodID string) string {
	t.Helper()
	path := filepath.Join(homeDir, ".gemini", appDataDir, "cache", "acp-auth-state.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"methodId":"`+methodID+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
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
			setTestHomeDir(t, t.TempDir())
			command, logPath := agyTestCommand(t, test.scenario)
			manager := &Manager{cfg: Config{
				AgyPath:       command,
				AgyAuthConfig: func() (string, string) { return test.authMode, "configured-test-key" },
			}}
			catalog, err := manager.probeAgyModelCatalog()
			if err != nil || catalog.authRequired != test.authRequired {
				t.Fatalf("probe authRequired = %v, err = %v; want %v, nil", catalog.authRequired, err, test.authRequired)
			}
			if catalog.authIssue != "" || catalog.authStatePath != "" {
				t.Fatalf("unexpected auth conflict fields: issue=%q path=%q", catalog.authIssue, catalog.authStatePath)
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
				if gotDir, ok := agyCommandFlagValue(frames[0].Args, "app-data-dir", "app_data_dir"); !ok || gotDir != agyAPIKeyAppDataDir {
					t.Errorf("api_key mode --app-data-dir = (%q, %v), want (%q, true)", gotDir, ok, agyAPIKeyAppDataDir)
				}
			} else {
				if key != nil {
					t.Error("GEMINI_API_KEY must not be defined in account mode")
				}
				if slices.Contains(frames[0].Args, "--app-data-dir") {
					t.Errorf("account mode must not override --app-data-dir, got args %v", frames[0].Args)
				}
			}
			if catalog.authRequired {
				if len(catalog.models) != 0 {
					t.Errorf("auth-required probe returned models: %+v", catalog.models)
				}
				return
			}
			if len(catalog.models) != 2 || catalog.models[0].Model != "gemini-2.5-pro" || catalog.models[1].Model != "gemini-fixed" {
				t.Errorf("unexpected catalog: %+v", catalog.models)
			}
			if got := decodeRawObject(frames[len(frames)-1].Params)["sessionId"]; got != agyTestSessionID {
				t.Errorf("closed session = %v, want %q", got, agyTestSessionID)
			}
		})
	}
}

func TestAgyACPArgsRespectsExplicitAppDataDir(t *testing.T) {
	if got := agyACPArgs("agy", false); !reflect.DeepEqual(got, []string{"acp", "--stdio"}) {
		t.Fatalf("account args = %v", got)
	}
	if got := agyACPArgs("agy", true); !reflect.DeepEqual(got, []string{"acp", "--stdio", "--app-data-dir", agyAPIKeyAppDataDir}) {
		t.Fatalf("api_key args = %v", got)
	}
	if got := agyACPArgs("agy --app-data-dir custom-dir", true); !reflect.DeepEqual(got, []string{"acp", "--stdio"}) {
		t.Fatalf("custom --app-data-dir args = %v", got)
	}
	if got := agyACPArgs("agy --app_data_dir=custom-dir", true); !reflect.DeepEqual(got, []string{"acp", "--stdio"}) {
		t.Fatalf("custom --app_data_dir args = %v", got)
	}
}

func TestAgyResetPreservesActiveOrAmbiguousAuthState(t *testing.T) {
	home := t.TempDir()
	setTestHomeDir(t, home)
	account := writeTestAgyAuthState(t, home, agyDefaultAppDataDir, "gemini-api-key")
	custom := writeTestAgyAuthState(t, home, "custom", "gemini-api-key")
	for _, test := range []struct{ mode, command string }{
		{"api_key", "agy --app-data-dir custom"},
		{"account", "agy --gemini-dir relative"},
		{"account", "agy --app-data-dir " + home},
		{"account", "agy --app-data-dir="},
		{"account", "agy --app-data-dir"},
	} {
		manager := &Manager{cfg: Config{
			AgyPath:       test.command,
			AgyAuthConfig: func() (string, string) { return test.mode, "" },
		}}
		if reset, err := manager.ResetAgyAPIKeyAuthStateConflict(); err != nil || reset {
			t.Fatalf("%s %q: reset=%v err=%v", test.mode, test.command, reset, err)
		}
	}
	for _, path := range []string{account, custom} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAgyAPIKeyModeIsolationAndAuthStateConflict(t *testing.T) {
	homeDir := t.TempDir()
	setTestHomeDir(t, homeDir)

	command, _ := agyTestCommand(t, "auth-state-file")
	authMode := "api_key"
	manager := &Manager{cfg: Config{
		AgyPath:       command,
		AgyAuthConfig: func() (string, string) { return authMode, "configured-test-key" },
	}}
	manager.runtimeCapabilityProbes.agyCapabilities = func() (agyBinaryCapabilities, error) {
		version := "1.5.19"
		return agyBinaryCapabilities{installed: true, version: &version}, nil
	}
	manager.codexContextWindow.agyModels.ttlForValue = agyModelCatalogTTL

	// 1. Running in api_key mode writes acp-auth-state.json into the isolated
	//    antigravity-cli-api-key directory, leaving the default account state untouched.
	catalog, err := manager.probeAgyModelCatalog()
	if err != nil || catalog.authRequired || len(catalog.models) != 2 {
		t.Fatalf("api_key probe = %+v, err = %v", catalog, err)
	}
	isolatedState := filepath.Join(homeDir, ".gemini", agyAPIKeyAppDataDir, "cache", "acp-auth-state.json")
	if got := readAgyACPAuthStateMethod(isolatedState); got != "gemini-api-key" {
		t.Fatalf("isolated auth state method = %q, want gemini-api-key", got)
	}
	defaultState := filepath.Join(homeDir, ".gemini", agyDefaultAppDataDir, "cache", "acp-auth-state.json")
	if _, statErr := os.Stat(defaultState); !os.IsNotExist(statErr) {
		t.Fatalf("default auth state should not be created by api_key mode, statErr = %v", statErr)
	}

	// 2. Switching back to account mode succeeds cleanly because default state was not polluted.
	authMode = "account"
	catalog, err = manager.probeAgyModelCatalog()
	if err != nil || catalog.authRequired || len(catalog.models) != 2 {
		t.Fatalf("account probe after api_key = %+v, err = %v", catalog, err)
	}

	// 3. Simulate pre-existing / external pollution in default acp-auth-state.json.
	conflictPath := writeTestAgyAuthState(t, homeDir, agyDefaultAppDataDir, "gemini-api-key")
	config := manager.RefreshWebSessionRuntimeConfigWithModels()
	if !config.AgyAuthRequired {
		t.Fatalf("expected AgyAuthRequired=true when default acp-auth-state.json is gemini-api-key")
	}
	if config.AgyAuthIssue != agyAuthIssueAPIKeyStateConflict {
		t.Fatalf("AgyAuthIssue = %q, want %q", config.AgyAuthIssue, agyAuthIssueAPIKeyStateConflict)
	}
	if config.AgyAuthStatePath != conflictPath {
		t.Fatalf("AgyAuthStatePath = %q, want %q", config.AgyAuthStatePath, conflictPath)
	}
	if len(config.AgyModels) != 0 {
		t.Fatalf("expected empty AgyModels on conflict, got %+v", config.AgyModels)
	}
	// Detection must not silently delete the user's file.
	if _, statErr := os.Stat(conflictPath); statErr != nil {
		t.Fatalf("detection should not delete %q: %v", conflictPath, statErr)
	}
	// Session runtime auth error should also mention the conflicting file.
	if authErr := manager.agyAuthenticationError(false); !strings.Contains(authErr.Error(), conflictPath) {
		t.Fatalf("agyAuthenticationError(false) = %q, want path %q", authErr.Error(), conflictPath)
	}

	// 4. Explicit reset removes the conflicting file and recovers models on refresh.
	reset, err := manager.ResetAgyAPIKeyAuthStateConflict()
	if err != nil || !reset {
		t.Fatalf("ResetAgyAPIKeyAuthStateConflict() = (%v, %v), want (true, nil)", reset, err)
	}
	if _, statErr := os.Stat(conflictPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected %q to be removed after reset, statErr = %v", conflictPath, statErr)
	}
	recovered := manager.RefreshWebSessionRuntimeConfigWithModels()
	if recovered.AgyAuthRequired || recovered.AgyAuthIssue != "" || recovered.AgyAuthStatePath != "" {
		t.Fatalf("expected conflict cleared after reset, got required=%v issue=%q path=%q", recovered.AgyAuthRequired, recovered.AgyAuthIssue, recovered.AgyAuthStatePath)
	}
	if len(recovered.AgyModels) != 2 {
		t.Fatalf("expected 2 recovered AgyModels, got %+v", recovered.AgyModels)
	}

	// 5. Non-conflicting oauth-personal state is never flagged or deleted.
	oauthPath := writeTestAgyAuthState(t, homeDir, agyDefaultAppDataDir, "oauth-personal")
	reset, err = manager.ResetAgyAPIKeyAuthStateConflict()
	if err != nil || reset {
		t.Fatalf("reset on oauth-personal state = (%v, %v), want (false, nil)", reset, err)
	}
	if _, statErr := os.Stat(oauthPath); statErr != nil {
		t.Fatalf("oauth-personal state file must not be deleted: %v", statErr)
	}
}

func TestRefreshAgyWebSessionRuntimeConfigReusesOtherAgentCaches(t *testing.T) {
	homeDir := t.TempDir()
	setTestHomeDir(t, homeDir)

	command, _ := agyTestCommand(t, "catalog")
	manager := &Manager{cfg: Config{
		AgyPath:       command,
		AgyAuthConfig: func() (string, string) { return "account", "" },
	}}
	codexBinaryCalls := 0
	piCalls := 0
	agyCapCalls := 0
	manager.runtimeCapabilityProbes.codexBinary = func() (WebSessionRuntimeConfig, error) {
		codexBinaryCalls++
		return WebSessionRuntimeConfig{HasCodex: false, HasClaudeCode: false, HasDevin: false}, nil
	}
	manager.runtimeCapabilityProbes.pi = func() (piRuntimeProbeResult, error) {
		piCalls++
		return piRuntimeProbeResult{}, nil
	}
	manager.runtimeCapabilityProbes.agyCapabilities = func() (agyBinaryCapabilities, error) {
		agyCapCalls++
		version := "1.5.19"
		return agyBinaryCapabilities{installed: true, version: &version}, nil
	}
	manager.codexContextWindow.agyModels.ttlForValue = agyModelCatalogTTL

	// Warm all caches first.
	_ = manager.RefreshWebSessionRuntimeConfigWithModels()
	if codexBinaryCalls != 1 || piCalls != 1 || agyCapCalls != 1 {
		t.Fatalf("warm probe counts = (codex=%d, pi=%d, agy=%d), want (1, 1, 1)", codexBinaryCalls, piCalls, agyCapCalls)
	}

	// Targeted Agy refresh must refresh Agy synchronously without re-probing Codex or Pi.
	refreshed := manager.RefreshAgyWebSessionRuntimeConfigWithModels()
	if codexBinaryCalls != 1 || piCalls != 1 {
		t.Fatalf("RefreshAgyWebSessionRuntimeConfigWithModels re-probed other agents: codex=%d pi=%d", codexBinaryCalls, piCalls)
	}
	if agyCapCalls != 2 {
		t.Fatalf("agyCapCalls = %d, want 2", agyCapCalls)
	}
	if !refreshed.HasAgy || refreshed.AgyAuthRequired || len(refreshed.AgyModels) != 2 {
		t.Fatalf("unexpected targeted refresh config: hasAgy=%v authRequired=%v models=%d", refreshed.HasAgy, refreshed.AgyAuthRequired, len(refreshed.AgyModels))
	}
	if !refreshed.Agents[AgentAgy].SupportsWebSession {
		t.Fatalf("expected refreshed.Agents[AgentAgy].SupportsWebSession = true")
	}
}

// Opt-in live check against the installed agy CLI (read-only: never deletes or
// modifies the user's acp-auth-state.json).
func TestAgyInstalledCLIAuthStateConflict(t *testing.T) {
	if os.Getenv("CODEKANBAN_TEST_AGY_ACP") != "1" {
		t.Skip("set CODEKANBAN_TEST_AGY_ACP=1 to check the installed Antigravity CLI")
	}
	path, err := exec.LookPath("agy")
	if err != nil {
		t.Fatal(err)
	}
	manager := &Manager{cfg: Config{
		AgyPath:       path,
		AgyAuthConfig: func() (string, string) { return "account", "" },
	}}
	conflictPath, hasConflict := detectAgyAPIKeyAuthStateConflict(path)
	if !hasConflict {
		t.Skipf("default %q is not set to gemini-api-key; skipping conflict verification", agyACPAuthStatePath(path))
	}
	catalog, err := manager.probeAgyModelCatalog()
	if err != nil {
		t.Fatalf("probeAgyModelCatalog() error = %v", err)
	}
	if !catalog.authRequired {
		t.Fatalf("expected authRequired=true when %q is set to gemini-api-key", conflictPath)
	}
	if catalog.authIssue != agyAuthIssueAPIKeyStateConflict {
		t.Fatalf("authIssue = %q, want %q", catalog.authIssue, agyAuthIssueAPIKeyStateConflict)
	}
	if catalog.authStatePath != conflictPath {
		t.Fatalf("authStatePath = %q, want %q", catalog.authStatePath, conflictPath)
	}
	if _, statErr := os.Stat(conflictPath); statErr != nil {
		t.Fatalf("read-only live check must not remove %q: %v", conflictPath, statErr)
	}
}

func TestApplyAgySessionModel(t *testing.T) {
	for _, test := range []struct {
		scenario string
		methods  []string
		params   []map[string]any
	}{
		{"catalog", []string{"session/set_config_option", "session/set_config_option"}, []map[string]any{
			{"sessionId": agyTestSessionID, "configId": "model", "value": "gemini-2.5-pro"},
			{"sessionId": agyTestSessionID, "configId": "thought_level", "value": "high"},
		}},
		{"legacy-model", []string{"session/set_model"}, []map[string]any{
			{"sessionId": agyTestSessionID, "modelId": "gemini-2.5-pro-high"},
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
			session := tables.WebSessionTable{Model: "gemini-2.5-pro", ReasoningEffort: "high"}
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
