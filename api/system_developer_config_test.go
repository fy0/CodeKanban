package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"code-kanban/utils"
)

func TestDeveloperConfigUpdatePreservesOmittedPromptCacheRenewal(t *testing.T) {
	cfg, _ := loadSystemDailyTipTestConfig(t, "")
	cfg.Developer.WebSessionPromptCacheRenewal = utils.WebSessionPromptCacheRenewalConfig{
		IntervalSeconds: 900, SampleTimeoutSeconds: 30, FailureBackoffSeconds: 480,
	}
	initial := cfg.Developer.WebSessionPromptCacheRenewal
	app := newSystemDailyTipTestApp(t, cfg)
	data, err := json.Marshal(cfg.Developer)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatal(err)
	}
	delete(body, "webSessionPromptCacheRenewal")
	body["webSessionCodexClientName"] = "codex-tui"
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatal(err)
	}
	resp := mustSystemDailyTipTestRequest(t, app, http.MethodPost, "/api/v1/system/developer-config/update", &buf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if cfg.Developer.WebSessionCodexClientName != "codex-tui" || cfg.Developer.WebSessionPromptCacheRenewal != initial {
		t.Fatalf("client = %q, renewal = %+v", cfg.Developer.WebSessionCodexClientName, cfg.Developer.WebSessionPromptCacheRenewal)
	}
}
