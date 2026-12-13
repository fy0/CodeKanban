package model

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"code-kanban/model/tables"
)

func TestMigrateWebSessionSearchIndexesKindsAndStats(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "web-session-search-migration.db")
	if err := InitWithDSN(dsn, 0, true); err != nil {
		t.Fatalf("InitWithDSN: %v", err)
	}
	t.Cleanup(DBClose)

	legacyRedundantIndexes := []struct {
		name   string
		column string
	}{
		{"idx_web_session_items_web_session_id", "web_session_id"},
		{"idx_web_session_items_web_turn_id", "web_turn_id"},
		{"idx_web_session_items_source_thread_id", "source_thread_id"},
		{"idx_web_session_items_source_turn_id", "source_turn_id"},
		{"idx_web_session_items_source_item_id", "source_item_id"},
		{"idx_web_session_items_item_kind", "item_kind"},
		{"idx_web_session_items_item_type", "item_type"},
		{"idx_web_session_items_timestamp", "timestamp"},
		{"idx_web_session_items_observed_at", "observed_at"},
	}
	for _, idx := range legacyRedundantIndexes {
		if err := db.Exec("CREATE INDEX " + idx.name + " ON web_session_items(" + idx.column + ")").Error; err != nil {
			t.Fatal(err)
		}
	}
	session := tables.WebSessionTable{ProjectID: "project-1"}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	items := []tables.WebSessionItemTable{
		{WebSessionID: session.ID, OrderIndex: 1, ItemKind: "user", Text: "message"},
		{WebSessionID: session.ID, OrderIndex: 2, ItemKind: "\tUSER ", Text: "message"},
		{WebSessionID: session.ID, OrderIndex: 3, ItemKind: " Assistant ", Text: "reply"},
		{WebSessionID: session.ID, OrderIndex: 4, ItemKind: " Tool ", Text: ""},
	}
	if err := db.Create(&items).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&items[3]).Error; err != nil {
		t.Fatal(err)
	}

	DBMigrate(true)

	for _, idx := range legacyRedundantIndexes {
		if db.Migrator().HasIndex(&tables.WebSessionItemTable{}, idx.name) {
			t.Fatalf("redundant index %s remains after migration", idx.name)
		}
	}
	for name, definition := range map[string]string{
		"idx_web_session_item_active_text_search":  "ON web_session_items(web_session_id, item_kind, order_index DESC, id DESC) WHERE deleted_at IS NULL AND text != ''",
		"idx_web_sessions_active_project_activity": "ON web_sessions(project_id, activity_at DESC, id DESC) WHERE deleted_at IS NULL AND archived_at IS NULL",
		"idx_web_sessions_all_activity":            "ON web_sessions(activity_at DESC, id DESC, project_id) WHERE deleted_at IS NULL",
	} {
		var ddl string
		if err := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?", name).Scan(&ddl).Error; err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(strings.Join(strings.Fields(ddl), " "), definition) {
			t.Errorf("%s definition = %q, want columns and predicate %q", name, ddl, definition)
		}
		var stats string
		if err := db.Raw("SELECT stat FROM sqlite_stat1 WHERE idx = ?", name).Scan(&stats).Error; err != nil {
			t.Fatal(err)
		}
		if stats == "" {
			t.Errorf("no sqlite_stat1 entry for %s", name)
		}
	}

	var kinds []string
	if err := db.Unscoped().Model(&tables.WebSessionItemTable{}).Order("order_index").Pluck("item_kind", &kinds).Error; err != nil {
		t.Fatal(err)
	}
	if want := []string{"user", "user", "assistant", "tool"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("normalized kinds = %v, want %v", kinds, want)
	}
	if changed, err := migrateWebSessionSearchIndexes(); err != nil || changed {
		t.Fatalf("second index migration = (%v, %v), want (false, nil)", changed, err)
	}
	if needsRefresh, err := needsWebSessionSearchStatsRefresh(db); err != nil || needsRefresh {
		t.Fatalf("needsWebSessionSearchStatsRefresh after migration = (%v, %v), want (false, nil)", needsRefresh, err)
	}
}

func TestBackfillWebSessionItemCommandGroupIDs(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "command-group-backfill.db")
	if err := InitWithDSN(dsn, 0, true); err != nil {
		t.Fatalf("InitWithDSN: %v", err)
	}
	t.Cleanup(DBClose)

	rows := []tables.WebSessionItemTable{
		{WebSessionID: "session-1", ItemKind: "tool", ItemType: "command_execution", ToolJSON: `{"commandGroup":{"id":"  cmdgrp_one  "}}`},
		{WebSessionID: "session-1", ItemKind: "tool", ItemType: "command_execution", ToolJSON: `{"id":"plain-tool"}`},
		{WebSessionID: "session-1", ItemKind: "tool", ItemType: "command_execution", ToolJSON: ""},
		{WebSessionID: "session-1", ItemKind: "tool", ItemType: "command_execution", ToolJSON: "{invalid"},
	}
	for index := range rows {
		rows[index].ID = "item-" + string(rune('a'+index))
		if err := db.Create(&rows[index]).Error; err != nil {
			t.Fatalf("create legacy row %d: %v", index, err)
		}
	}

	backfilled, err := backfillWebSessionItemCommandGroupIDs()
	if err != nil {
		t.Fatalf("backfillWebSessionItemCommandGroupIDs: %v", err)
	}
	if backfilled != int64(len(rows)) {
		t.Fatalf("backfilled rows = %d, want %d", backfilled, len(rows))
	}

	var persisted []tables.WebSessionItemTable
	if err := db.Order("id ASC").Find(&persisted).Error; err != nil {
		t.Fatalf("load backfilled rows: %v", err)
	}
	got := make([]string, 0, len(persisted))
	for _, row := range persisted {
		if row.CommandGroupID == nil {
			t.Fatalf("row %s command_group_id remains NULL", row.ID)
		}
		got = append(got, *row.CommandGroupID)
	}
	want := []string{"cmdgrp_one", "", "", ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("command group ids = %#v, want %#v", got, want)
	}

	backfilled, err = backfillWebSessionItemCommandGroupIDs()
	if err != nil {
		t.Fatalf("second backfillWebSessionItemCommandGroupIDs: %v", err)
	}
	if backfilled != 0 {
		t.Fatalf("second backfill changed %d rows, want 0", backfilled)
	}
}

func TestBackfillWebSessionSubAgentActive(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "sub-agent-active-backfill.db")
	if err := InitWithDSN(dsn, 0, true); err != nil {
		t.Fatalf("InitWithDSN: %v", err)
	}
	t.Cleanup(DBClose)

	rows := []tables.WebSessionSubAgentTable{
		{WebSessionID: "session-1", ThreadID: "thread-running", Status: "running"},
		{WebSessionID: "session-1", ThreadID: "thread-idle", Status: "idle"},
	}
	for index := range rows {
		rows[index].ID = "sub-agent-" + string(rune('a'+index))
		if err := db.Create(&rows[index]).Error; err != nil {
			t.Fatalf("create sub-agent row %d: %v", index, err)
		}
	}

	backfilled, err := backfillWebSessionSubAgentActive()
	if err != nil {
		t.Fatalf("backfillWebSessionSubAgentActive: %v", err)
	}
	if backfilled != 1 {
		t.Fatalf("backfilled rows = %d, want 1", backfilled)
	}
	var running, idle tables.WebSessionSubAgentTable
	if err := db.First(&running, "thread_id = ?", "thread-running").Error; err != nil {
		t.Fatalf("load running sub-agent: %v", err)
	}
	if err := db.First(&idle, "thread_id = ?", "thread-idle").Error; err != nil {
		t.Fatalf("load idle sub-agent: %v", err)
	}
	if !running.IsActive || idle.IsActive {
		t.Fatalf("unexpected active states: running=%v idle=%v", running.IsActive, idle.IsActive)
	}
}

func TestWebSessionItemCommandGroupIndexColumns(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "command-group-index.db")
	if err := InitWithDSN(dsn, 0, true); err != nil {
		t.Fatalf("InitWithDSN: %v", err)
	}
	t.Cleanup(DBClose)

	if !db.Migrator().HasIndex(&tables.WebSessionItemTable{}, "idx_web_session_item_group") {
		t.Fatal("missing idx_web_session_item_group")
	}

	var columns []struct {
		Seq  int    `gorm:"column:seqno"`
		Name string `gorm:"column:name"`
	}
	if err := db.Raw("PRAGMA index_info('idx_web_session_item_group')").Scan(&columns).Error; err != nil {
		t.Fatalf("load command group index columns: %v", err)
	}
	got := make([]string, 0, len(columns))
	for _, column := range columns {
		got = append(got, column.Name)
	}
	want := []string{"web_session_id", "command_group_id", "source_thread_id", "order_index"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("command group index columns = %#v, want %#v", got, want)
	}

	if !db.Migrator().HasIndex(&tables.WebSessionItemTable{}, "idx_web_session_item_event") {
		t.Fatal("missing idx_web_session_item_event")
	}
	columns = nil
	if err := db.Raw("PRAGMA index_info('idx_web_session_item_event')").Scan(&columns).Error; err != nil {
		t.Fatalf("load event cursor index columns: %v", err)
	}
	got = got[:0]
	for _, column := range columns {
		got = append(got, column.Name)
	}
	want = []string{"web_session_id", "last_event_seq", "order_index"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("event cursor index columns = %#v, want %#v", got, want)
	}
}
