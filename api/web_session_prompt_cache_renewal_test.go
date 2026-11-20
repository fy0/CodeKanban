package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"code-kanban/api/h"
	"code-kanban/model"
	"code-kanban/model/tables"
	"code-kanban/service/websession"
	"code-kanban/utils"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

func TestWebSessionPromptCacheRenewalRoutes(t *testing.T) {
	model.DBClose()
	if err := model.InitWithDSN(filepath.Join(t.TempDir(), "renewal.db"), 0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(model.DBClose)
	session := tables.WebSessionTable{ProjectID: "renewal-project", Agent: "codex", Backend: "codex_app_server", Cwd: t.TempDir()}
	session.Init()
	if err := model.GetDB().Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	manager, err := websession.NewManager(websession.Config{DataDir: t.TempDir()}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.StopAllPromptCacheRenewals)
	app := fiber.New(fiber.Config{Immutable: true})
	_, group := h.NewAPI(app, &utils.AppConfig{})
	registerWebSessionRoutes(app, group, manager, zap.NewNop())
	for _, test := range []struct {
		method, projectID, body string
		status                  int
		remaining               int
	}{
		{http.MethodGet, session.ProjectID, "", http.StatusOK, 0},
		{http.MethodPost, session.ProjectID, `{"action":"cycle"}`, http.StatusOK, 1},
		{http.MethodGet, session.ProjectID, "", http.StatusOK, 1},
		{http.MethodPost, session.ProjectID, `{"action":"off"}`, http.StatusOK, 0},
		{http.MethodPost, session.ProjectID, `{"action":"unknown"}`, http.StatusUnprocessableEntity, 0},
		{http.MethodGet, "other-project", "", http.StatusNotFound, 0},
	} {
		path := "/api/v1/projects/" + test.projectID + "/web-sessions/" + session.ID + "/prompt-cache-renewal"
		response, body := requestWebSessionTree(t, app, test.method, path, test.body)
		response.Body.Close()
		if response.StatusCode != test.status {
			t.Fatalf("%s %s: status %d, want %d: %s", test.method, path, response.StatusCode, test.status, body)
		}
		if test.status == http.StatusOK {
			var envelope struct {
				Item websession.PromptCacheRenewalState `json:"item"`
			}
			if err := json.Unmarshal([]byte(body), &envelope); err != nil || envelope.Item.Availability != "ready" || envelope.Item.Infinite || envelope.Item.Remaining != test.remaining || (envelope.Item.NextAttemptAt != nil) != (test.remaining > 0) {
				t.Fatalf("renewal must be configurable before any turn completes: %s", body)
			}
		}
	}
}
