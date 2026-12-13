package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"code-kanban/api/h"
	"code-kanban/model"
	"code-kanban/service/websession"
	"code-kanban/utils"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

func TestAgyAuthResetAPIHelperProcess(t *testing.T) {
	if !slices.Contains(os.Args, "agy-api-auth-helper") {
		return
	}
	if slices.Contains(os.Args, "--version") {
		fmt.Println("1.5.19")
		return
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(homeDir, ".gemini", "antigravity-cli", "cache", "acp-auth-state.json")
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			t.Fatal(err)
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			resp["result"] = map[string]any{"protocolVersion": 1}
		case "session/new":
			data, readErr := os.ReadFile(statePath)
			var state struct {
				MethodID string `json:"methodId"`
			}
			if readErr == nil && json.Unmarshal(data, &state) == nil &&
				strings.EqualFold(strings.TrimSpace(state.MethodID), "gemini-api-key") &&
				strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) == "" {
				resp["error"] = map[string]any{"code": -32000, "message": "Authentication required"}
			} else {
				resp["result"] = map[string]any{
					"sessionId": "agy-api-session",
					"configOptions": []map[string]any{
						{
							"id":           "model",
							"category":     "model",
							"currentValue": "gemini-2.5-pro",
							"options": []map[string]any{
								{"value": "gemini-2.5-pro", "name": "Gemini 2.5 Pro"},
							},
						},
					},
					"models": map[string]any{
						"availableModels": []map[string]any{
							{"modelId": "gemini-2.5-pro-high", "name": "Gemini 2.5 Pro (High)"},
						},
					},
				}
			}
		default:
			resp["result"] = map[string]any{}
		}
		if err := encoder.Encode(resp); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWebSessionAgyAuthStateConflictAndResetRoute(t *testing.T) {
	model.DBClose()
	if err := model.InitWithDSN(filepath.Join(t.TempDir(), "web-session-agy-auth.db"), 0, true); err != nil {
		t.Fatalf("InitWithDSN: %v", err)
	}
	t.Cleanup(model.DBClose)

	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)

	statePath := filepath.Join(homeDir, ".gemini", "antigravity-cli", "cache", "acp-auth-state.json")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(`{"methodId":"gemini-api-key"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	agyCmd := fmt.Sprintf(`"%s" -test.run=^TestAgyAuthResetAPIHelperProcess$ -- agy-api-auth-helper`, executable)
	missingBin := filepath.Join(t.TempDir(), "missing-bin")
	manager, err := websession.NewManager(websession.Config{
		DataDir:    t.TempDir(),
		CodexPath:  missingBin,
		ClaudePath: missingBin,
		DevinPath:  missingBin,
		PiPath:     missingBin,
		AgyPath:    agyCmd,
		AgyAuthConfig: func() (string, string) {
			return "account", ""
		},
	}, zap.NewNop())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	app := fiber.New(fiber.Config{Immutable: true})
	_, group := h.NewAPI(app, &utils.AppConfig{})
	registerAISessionRoutes(app, group)
	registerWebSessionRoutes(app, group, manager, zap.NewNop())

	// 1. Runtime config detects the stale gemini-api-key acp-auth-state.json conflict.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/web-sessions/runtime-config?refresh=true", nil)
	resp, err := app.Test(req, 10_000)
	if err != nil {
		t.Fatalf("GET runtime-config: %v", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET runtime-config status = %d: %s", resp.StatusCode, bodyBytes)
	}
	var runtimeEnv struct {
		Item websession.WebSessionRuntimeConfig `json:"item"`
	}
	if err := json.Unmarshal(bodyBytes, &runtimeEnv); err != nil {
		t.Fatalf("decode runtime-config: %v (%s)", err, bodyBytes)
	}
	if !runtimeEnv.Item.HasAgy || !runtimeEnv.Item.AgyAuthRequired {
		t.Fatalf("expected hasAgy=true and agyAuthRequired=true, got %+v", runtimeEnv.Item)
	}
	if runtimeEnv.Item.AgyAuthIssue != "api_key_auth_state_conflict" {
		t.Fatalf("agyAuthIssue = %q, want api_key_auth_state_conflict", runtimeEnv.Item.AgyAuthIssue)
	}
	if runtimeEnv.Item.AgyAuthStatePath != statePath {
		t.Fatalf("agyAuthStatePath = %q, want %q", runtimeEnv.Item.AgyAuthStatePath, statePath)
	}
	if len(runtimeEnv.Item.AgyModels) != 0 {
		t.Fatalf("expected 0 agyModels during conflict, got %+v", runtimeEnv.Item.AgyModels)
	}
	if _, statErr := os.Stat(statePath); statErr != nil {
		t.Fatalf("GET runtime-config must not delete auth state file: %v", statErr)
	}

	// 2. Explicit reset endpoint removes the conflicting file and returns recovered models.
	resetReq := httptest.NewRequest(http.MethodPost, "/api/v1/web-sessions/agy/reset-auth-state", nil)
	resetResp, err := app.Test(resetReq, 10_000)
	if err != nil {
		t.Fatalf("POST reset-auth-state: %v", err)
	}
	resetBytes, _ := io.ReadAll(resetResp.Body)
	resetResp.Body.Close()
	if resetResp.StatusCode != http.StatusOK {
		t.Fatalf("POST reset-auth-state status = %d: %s", resetResp.StatusCode, resetBytes)
	}
	var resetEnv struct {
		Item struct {
			Reset         bool                               `json:"reset"`
			RuntimeConfig websession.WebSessionRuntimeConfig `json:"runtimeConfig"`
		} `json:"item"`
	}
	if err := json.Unmarshal(resetBytes, &resetEnv); err != nil {
		t.Fatalf("decode reset-auth-state: %v (%s)", err, resetBytes)
	}
	if !resetEnv.Item.Reset {
		t.Fatalf("expected reset=true")
	}
	if resetEnv.Item.RuntimeConfig.AgyAuthRequired || resetEnv.Item.RuntimeConfig.AgyAuthIssue != "" {
		t.Fatalf("expected auth conflict cleared after reset, got %+v", resetEnv.Item.RuntimeConfig)
	}
	if len(resetEnv.Item.RuntimeConfig.AgyModels) != 1 || resetEnv.Item.RuntimeConfig.AgyModels[0].Model != "gemini-2.5-pro" {
		t.Fatalf("expected recovered agyModels, got %+v", resetEnv.Item.RuntimeConfig.AgyModels)
	}
}
