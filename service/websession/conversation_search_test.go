package websession

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"code-kanban/model"
	"code-kanban/model/tables"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestConversationSearchPreservesTextForOccurrenceNavigation(t *testing.T) {
	cleanup := initTestDB(t)
	defer cleanup()
	project := seedProject(t)
	session := seedWebSession(t, project.ID, "Repeated search hits", 1000)
	rows := []tables.WebSessionItemTable{
		{WebSessionID: session.ID, OrderIndex: 1, ItemKind: "user", Text: "plan plan"},
		{WebSessionID: session.ID, OrderIndex: 1, ItemKind: "assistant", Text: "plan **PLAN** [plan](https://example.com/plan)"},
	}
	for index := range rows {
		rows[index].ID = "item-" + string(rune('a'+index))
		if err := model.GetDB().Create(&rows[index]).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Seed empty-text tool rows and refresh stats so the planner naturally picks
	// idx_web_session_item_active_text_search without forcing INDEXED BY.
	for toolIdx := 0; toolIdx < 6; toolIdx++ {
		toolJSON := `{"output":"tool output"}`
		if toolIdx == 0 {
			toolJSON = `{"id":"linked-tool","commandGroup":{"id":"linked-group"},"output":"tool plan output"}`
		}
		toolRow := tables.WebSessionItemTable{
			WebSessionID: session.ID,
			OrderIndex:   int64(toolIdx + 10),
			ItemKind:     "tool",
			ItemType:     "command_execution",
			Text:         "",
			ToolJSON:     toolJSON,
		}
		toolRow.Init()
		if err := model.GetDB().Create(&toolRow).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := model.RefreshWebSessionSearchStats(model.GetDB()); err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(Config{DataDir: t.TempDir()}, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	db := model.GetReaderDB()
	type statement struct {
		sql  string
		args []any
	}
	var statements []statement
	if err := db.Callback().Query().After("gorm:query").Register(t.Name(), func(query *gorm.DB) {
		statements = append(statements, statement{query.Statement.SQL.String(), append([]any(nil), query.Statement.Vars...)})
	}); err != nil {
		t.Fatal(err)
	}

	first, err := manager.SearchSessionConversation(context.Background(), session.ID, "plan", true, true, false, false, "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.Items[0].ID != rows[1].ID || first.Items[0].Text != rows[1].Text ||
		first.Items[0].ToolID != "" || first.Items[0].CommandGroupID != "" ||
		first.Total != 2 || first.Done || first.NextCursor == "" {
		t.Fatalf("expected original Markdown and a history cursor, got %+v", first)
	}
	if len(statements) != 2 || !strings.Contains(statements[1].sql, "count(*)") {
		t.Fatalf("expected one page query followed by a count, got %+v", statements)
	}
	if strings.Contains(statements[0].sql, "tool_json") {
		t.Fatalf("expected non-tool conversation search to skip tool_json, got %s", statements[0].sql)
	}
	assertSearchUsesActiveTextIndex(t, db, statements[0].sql, statements[0].args...)

	statements = nil
	second, err := manager.SearchSessionConversation(context.Background(), session.ID, "plan", true, true, false, false, "", first.NextCursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || second.Items[0].ID != rows[0].ID || second.Items[0].Text != rows[0].Text ||
		second.Items[0].ToolID != "" || second.Items[0].CommandGroupID != "" ||
		second.Total != first.Total || !second.Done || second.NextCursor != "" {
		t.Fatalf("expected repeated user text on the final page, got %+v", second)
	}
	if len(statements) != 1 || strings.Contains(statements[0].sql, "count(*)") {
		t.Fatalf("expected no count on a cursor page, got %+v", statements)
	}

	statements = nil
	single, err := manager.SearchSessionConversation(context.Background(), session.ID, "plan", true, true, false, false, "", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if single.Total != first.Total || !single.Done || single.NextCursor != "" ||
		!reflect.DeepEqual(single.Items, append(first.Items, second.Items...)) {
		t.Fatalf("single page does not match paged results: %+v", single)
	}
	if len(statements) != 1 || strings.Contains(statements[0].sql, "count(*)") {
		t.Fatalf("expected no count for a complete first page, got %+v", statements)
	}

	withTools, err := manager.SearchSessionConversation(context.Background(), session.ID, "plan", false, false, true, false, "", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(withTools.Items) != 1 || withTools.Items[0].Kind != "tool" ||
		withTools.Items[0].ToolID != "linked-tool" || withTools.Items[0].CommandGroupID != "linked-group" {
		t.Fatalf("expected tool metadata when includeTools=true, got %+v", withTools)
	}
}
