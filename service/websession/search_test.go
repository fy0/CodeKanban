package websession

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"code-kanban/model"
	"code-kanban/model/tables"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestSessionSearchBodyUsesActiveTextIndex(t *testing.T) {
	cleanup := initTestDB(t)
	defer cleanup()

	db := model.GetReaderDB()
	var stats int
	if err := db.Raw("SELECT count(*) FROM sqlite_stat1 WHERE tbl = 'web_session_items'").Scan(&stats).Error; err != nil {
		t.Fatal(err)
	}
	if stats != 0 {
		t.Fatalf("expected no optimizer statistics for the empty item table, got %d", stats)
	}
	candidates := make([]string, 12)
	for index := range candidates {
		candidates[index] = fmt.Sprintf("candidate-%d", index)
	}
	// Even without optimizer statistics, messagesOnly=true seeks the partial active text index
	// and neither mode can regress to scanning idx_web_session_items_deleted_at.
	query, args := sessionSearchBodyQuery(candidates, "needle", true)
	assertSearchUsesActiveTextIndex(t, db, query, args...)

	// Seed realistic dialogue + empty-text tool rows and refresh stats; both modes should
	// then seek through idx_web_session_item_active_text_search without brittle INDEXED BY hints.
	project := seedProject(t)
	for index := range candidates {
		session := seedWebSession(t, project.ID, fmt.Sprintf("Session %d", index), float64(index+1))
		candidates[index] = session.ID
		items := []tables.WebSessionItemTable{
			{WebSessionID: session.ID, OrderIndex: 1, ItemKind: "user", ItemType: "user_message", Text: "prompt"},
			{WebSessionID: session.ID, OrderIndex: 2, ItemKind: "assistant", ItemType: "agent_message", Text: "reply"},
			{WebSessionID: session.ID, OrderIndex: 3, ItemKind: "tool", ItemType: "command_execution", Text: "", ToolJSON: `{"output":"tool output"}`},
			{WebSessionID: session.ID, OrderIndex: 4, ItemKind: "tool", ItemType: "command_execution", Text: "", ToolJSON: `{"output":"tool output 2"}`},
			{WebSessionID: session.ID, OrderIndex: 5, ItemKind: "tool", ItemType: "command_execution", Text: "", ToolJSON: `{"output":"tool output 3"}`},
		}
		for itemIdx := range items {
			items[itemIdx].Init()
		}
		if err := model.GetDB().Create(&items).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := model.RefreshWebSessionSearchStats(model.GetDB()); err != nil {
		t.Fatal(err)
	}
	for _, messagesOnly := range []bool{true, false} {
		t.Run(fmt.Sprintf("analyzed/messagesOnly=%t", messagesOnly), func(t *testing.T) {
			q, a := sessionSearchBodyQuery(candidates, "needle", messagesOnly)
			assertSearchUsesActiveTextIndex(t, db, q, a...)
		})
	}
}

func assertSearchUsesActiveTextIndex(t *testing.T, db *gorm.DB, query string, args ...any) {
	t.Helper()
	var plan []struct{ Detail string }
	if err := db.Raw("EXPLAIN QUERY PLAN "+query, args...).Scan(&plan).Error; err != nil {
		t.Fatal(err)
	}
	usedSearchIndex := false
	for _, step := range plan {
		if strings.Contains(step.Detail, "idx_web_session_items_deleted_at") || strings.Contains(step.Detail, "GROUP BY") {
			t.Fatalf("unexpected search plan: %+v", plan)
		}
		if strings.Contains(step.Detail, "SEARCH") && strings.Contains(step.Detail, "idx_web_session_item_active_text_search") {
			usedSearchIndex = true
		}
	}
	if !usedSearchIndex {
		t.Fatalf("search plan does not seek through the active text index: %+v", plan)
	}
}

func TestWebSessionSearchDoesNotWaitForUncommittedWriter(t *testing.T) {
	if err := model.InitWithDSN(filepath.Join(t.TempDir(), "session-search-reader.db"), 0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(model.DBClose)
	project := seedProject(t)
	session := seedWebSession(t, project.ID, "Search isolation", 1000)
	item := tables.WebSessionItemTable{
		WebSessionID: session.ID, OrderIndex: 1, ItemKind: "assistant", Text: "committed needle",
	}
	if err := model.GetDB().Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(Config{DataDir: t.TempDir()}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}

	tx := model.GetDB().Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	if err := tx.Model(&tables.WebSessionItemTable{}).
		Where("id = ?", item.ID).
		Update("text", "uncommitted replacement").Error; err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sessions, err := manager.SearchSessionsChunk(ctx, []string{project.ID}, "needle", false, true, true, "", 50)
	if err != nil {
		t.Fatalf("session search with an open write transaction: %v", err)
	}
	if len(sessions.Items) != 1 || sessions.Items[0].ID != session.ID ||
		!reflect.DeepEqual(sessions.Items[0].SearchMatchSources, []SessionSearchMatchSource{SessionSearchMatchBody}) {
		t.Fatalf("session search did not see the committed message: %+v", sessions)
	}
	matches, err := manager.SearchSessionConversation(ctx, session.ID, "needle", false, true, false, false, "", "", 50)
	if err != nil {
		t.Fatalf("conversation search with an open write transaction: %v", err)
	}
	if len(matches.Items) != 1 || matches.Items[0].ID != item.ID || matches.Items[0].Text != item.Text || matches.Total != 1 {
		t.Fatalf("conversation search did not see the committed message: %+v", matches)
	}
}

func TestManagerSearchSessionsChunkOnlyMatchesConversationMessages(t *testing.T) {
	cleanup := initTestDB(t)
	defer cleanup()
	manager, err := NewManager(Config{DataDir: t.TempDir()}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}

	const needle = "conversation-only-needle"
	tests := []struct {
		name     string
		kind     string
		itemType string
		text     string
		title    string
		preview  string
		want     []SessionSearchMatchSource
		wantAll  []SessionSearchMatchSource
	}{
		{name: "user message", kind: "user", itemType: "user_message", text: needle, want: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "assistant reply", kind: "assistant", itemType: "agent_message", text: needle, want: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "native assistant reply", kind: "assistant", itemType: "agentMessage", text: needle, want: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "tool call text", kind: "tool", itemType: "command_execution", text: needle, wantAll: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "reasoning text", kind: "tool", itemType: "reasoning", text: needle, wantAll: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "system message", kind: "system", itemType: "notification", text: needle, wantAll: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "unknown message type", kind: "other", text: needle, wantAll: []SessionSearchMatchSource{SessionSearchMatchBody}},
		{name: "tool parameters and output", kind: "tool", itemType: "command_execution"},
		{name: "reasoning output", kind: "tool", itemType: "reasoning"},
		{name: "assistant metadata", kind: "assistant", itemType: "agent_message", text: "ordinary reply"},
		{name: "title still matches", kind: "tool", text: needle, title: needle, want: []SessionSearchMatchSource{SessionSearchMatchTitle}, wantAll: []SessionSearchMatchSource{SessionSearchMatchTitle, SessionSearchMatchBody}},
		{name: "prompt preview still matches", kind: "tool", preview: needle, want: []SessionSearchMatchSource{SessionSearchMatchBody}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := seedProject(t)
			title := tt.title
			if title == "" {
				title = tt.name
			}
			session := seedWebSession(t, project.ID, title, 1000)
			if tt.preview != "" {
				if err := model.GetDB().Model(session).Update("thread_preview", tt.preview).Error; err != nil {
					t.Fatal(err)
				}
			}
			row := tables.WebSessionItemTable{
				WebSessionID: session.ID,
				OrderIndex:   1,
				ItemKind:     tt.kind,
				ItemType:     tt.itemType,
				Text:         tt.text,
				ToolJSON:     `{"input":"` + needle + `","output":"` + needle + `"}`,
				PayloadJSON:  `{"text":"` + needle + `"}`,
			}
			row.Init()
			if err := model.GetDB().Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			checkSearch := func(messagesOnly bool, want []SessionSearchMatchSource) {
				t.Helper()
				result, err := manager.SearchSessionsChunk(context.Background(), []string{project.ID}, needle, false, true, messagesOnly, "", 50)
				if err != nil {
					t.Fatal(err)
				}
				if !result.Done || result.Scanned != 1 || result.Total != 1 {
					t.Fatalf("unexpected search progress: %+v", result)
				}
				if len(want) == 0 {
					if len(result.Items) != 0 {
						t.Fatalf("messagesOnly=%v: unexpected match: %+v", messagesOnly, result.Items)
					}
					return
				}
				if len(result.Items) != 1 || result.Items[0].ID != session.ID || !reflect.DeepEqual(result.Items[0].SearchMatchSources, want) {
					t.Fatalf("messagesOnly=%v: unexpected search matches: %+v, want sources %v", messagesOnly, result.Items, want)
				}
			}
			checkSearch(true, tt.want)
			wantAll := tt.wantAll
			if wantAll == nil {
				wantAll = tt.want
			}
			checkSearch(false, wantAll)
		})
	}
}
