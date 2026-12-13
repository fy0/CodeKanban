package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	goGit "github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"code-kanban/model"
	"code-kanban/model/tables"
	"code-kanban/utils/git"
)

func TestMimeTypeForDownloadTreatsModAsText(t *testing.T) {
	t.Parallel()

	if got := mimeTypeForDownload("go.mod"); got != "text/plain" {
		t.Fatalf("mimeTypeForDownload(go.mod) = %q, want text/plain", got)
	}
}

func TestFileManagerHTMLPreview(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Chdir(t.TempDir())
	model.DBClose()
	if err := model.InitWithDSN(filepath.Join(t.TempDir(), "file-manager.db"), 0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(model.DBClose)
	project := &tables.ProjectTable{Name: "HTML preview", Path: t.TempDir()}
	project.Init()
	if err := model.GetDB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	if err := registerFileManagerRoutes(app, nil, zap.NewNop(), ctx); err != nil {
		t.Fatal(err)
	}
	const page = "pages/示例 #100%.HTML"
	const css = "body { color: blue }"
	html := `<link rel="stylesheet" href="../style.css">` + strings.Repeat(" ", 300*1024) + "<p>End</p>"
	if err := os.Mkdir(filepath.Join(project.Path, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{page: html, "style.css": css} {
		if err := os.WriteFile(filepath.Join(project.Path, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := "/api/v1/projects/" + project.ID + "/files"
	for _, scopeID := range []string{"", "project:" + project.ID} {
		request := httptest.NewRequest("GET", base+"/preview?scopeId="+url.QueryEscape(scopeID)+"&path="+url.QueryEscape(page), nil)
		response, err := app.Test(request, -1)
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Body struct {
				Item struct {
					InlineURL string
					Truncated bool
				}
			}
		}
		err = json.NewDecoder(response.Body).Decode(&result)
		response.Body.Close()
		item := result.Body.Item
		if err != nil || !item.Truncated || !strings.HasPrefix(item.InlineURL, base+"/site/") {
			t.Fatalf("unexpected preview: %+v, %v", item, err)
		}
		location, err := url.Parse(item.InlineURL)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ ref, mime, body string }{
			{"", "text/html", html},
			{"../style.css", "text/css", css},
		} {
			target := location.ResolveReference(&url.URL{Path: tc.ref}).String()
			resp, err := app.Test(httptest.NewRequest("GET", target, nil), -1)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || resp.StatusCode != http.StatusOK || string(body) != tc.body || !strings.HasPrefix(resp.Header.Get("Content-Type"), tc.mime) {
				t.Fatalf("GET %s: HTTP %d, %s, %d bytes, %v", target, resp.StatusCode, resp.Header.Get("Content-Type"), len(body), err)
			}
			csp := resp.Header.Get("Content-Security-Policy")
			if !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
				t.Fatalf("unexpected sandbox policy %q", csp)
			}
		}
	}
}

func TestFileManagerChangeRoutes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !git.ProbeSystemGit(ctx, false).Available {
		t.Skip("requires system Git")
	}
	previous := git.CurrentEngineSettings()
	git.ConfigureEngines(git.EngineSettings{Read: git.EnginePreferenceSystem, Write: git.EnginePreferenceSystem, Executable: previous.Executable})
	t.Cleanup(func() { git.ConfigureEngines(previous) })
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Chdir(t.TempDir())
	model.DBClose()
	if err := model.InitWithDSN(filepath.Join(t.TempDir(), "file-manager.db"), 0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(model.DBClose)
	project := &tables.ProjectTable{Name: "File Manager API", Path: t.TempDir()}
	project.Init()
	repository, err := goGit.PlainInit(project.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	configData, err := repository.Config()
	if err != nil {
		t.Fatal(err)
	}
	configData.User.Name = "Test User"
	configData.User.Email = "test@example.com"
	configData.Commit.GpgSign = config.OptBoolTrue
	if err := repository.SetConfig(configData); err != nil {
		t.Fatal(err)
	}
	if err := model.GetDB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	if err := registerFileManagerRoutes(app, nil, zap.NewNop(), ctx); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/projects/" + project.ID + "/files"
	const ok = `"message":"ok"`
	for _, test := range []struct {
		method, path, body string
		status             int
		want               []string
	}{
		{"POST", "/create", `{"name":"draft.txt","content":"initial"}`, http.StatusCreated, []string{`"path":"draft.txt"`, `"size":7`}},
		{"POST", "/create", `{"name":"draft.txt"}`, http.StatusConflict, nil},
		{"PUT", "/content", `{"path":"draft.txt","content":"updated"}`, http.StatusOK, []string{`"textContent":"updated"`, `"inlineUrl":`, `"downloadUrl":`}},
		{"GET", "/diff?path=draft.txt", "", http.StatusOK, []string{`"available":false`, `"reason":"untracked"`, `"comparedTo":"HEAD"`}},
		{"GET", "/diff?path=draft.txt&target=bad", "", http.StatusBadRequest, nil},
		{"POST", "/changes/stage", `{"paths":["draft.txt"]}`, http.StatusOK, []string{ok}},
		{"GET", "/diff?path=draft.txt&target=staged", "", http.StatusOK, []string{`"comparedTo":"HEAD"`, `"staged":true`, `+updated`}},
		{"PUT", "/content", `{"path":"draft.txt","content":"working copy"}`, http.StatusOK, []string{`"textContent":"working copy"`}},
		{"POST", "/changes/unstage", `{"all":true}`, http.StatusOK, []string{ok}},
		{"GET", "/preview?path=draft.txt", "", http.StatusOK, []string{`"textContent":"working copy"`}},
		{"POST", "/changes/discard", `{"paths":["draft.txt"]}`, http.StatusOK, []string{ok}},
		{"POST", "/create", `{"name":"draft.txt","content":"ready"}`, http.StatusCreated, nil},
		{"POST", "/changes/commit", `{"message":" "}`, http.StatusBadRequest, nil},
		{"POST", "/changes/commit", `{"message":"Initial commit","stageAll":true,"noGpgSign":true}`, http.StatusOK, []string{ok}},
		{"GET", "/diff?path=draft.txt&target=unstaged", "", http.StatusOK, []string{`"comparedTo":"INDEX"`, `"reason":"clean"`}},
	} {
		request := httptest.NewRequest(test.method, base+test.path, strings.NewReader(test.body))
		if test.body != "" {
			request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		}
		response, err := app.Test(request, -1)
		if err != nil {
			t.Fatalf("%s %s: %v", test.method, test.path, err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != test.status {
			t.Fatalf("%s %s = HTTP %d, %s, %v; want %d", test.method, test.path, response.StatusCode, body, err, test.status)
		}
		for _, fragment := range test.want {
			if !strings.Contains(string(body), fragment) {
				t.Fatalf("%s %s response = %s; missing %s", test.method, test.path, body, fragment)
			}
		}
	}
}
