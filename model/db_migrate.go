package model

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"code-kanban/model/tables"
	"code-kanban/utils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const slowModelMigrationThreshold = 500 * time.Millisecond

func GetAllModels() []any {
	return []any{
		&tables.UserTable{},
		&tables.UserAccessTokenTable{},
		&tables.ProjectTable{},
		&tables.ProjectAgentTrustTable{},
		&tables.WorktreeTable{},
		&tables.NotePadTable{},
		&tables.AISessionTable{},
		&tables.TerminalRestoreSessionTable{},
		&tables.WebSessionTable{},
		&tables.WebSessionScheduledInputTable{},
		&tables.WebSessionTurnTable{},
		&tables.WebSessionItemTable{},
		&tables.WebSessionRunTimingTable{},
		&tables.WebSessionTokenSpeedTable{},
		&tables.WebSessionSubAgentTable{},
	}
}

func DBMigrate(autoMigrate bool) {
	if !autoMigrate || db == nil {
		return
	}

	logger := utils.Logger()
	migrationStartedAt := time.Now()
	logger.Info("database migration started")

	cleanupStartedAt := time.Now()
	dropRemovedKanbanArtifacts(logger)
	logger.Info("database migration legacy cleanup finished",
		zap.Duration("duration", time.Since(cleanupStartedAt)),
	)

	schemaStartedAt := time.Now()
	models := GetAllModels()
	for _, model := range models {
		modelStartedAt := time.Now()
		err := db.AutoMigrate(model)
		duration := time.Since(modelStartedAt)
		modelName := reflect.TypeOf(model).String()
		if err != nil {
			logger.Error("database migration failed",
				zap.Error(err),
				zap.String("model", modelName),
				zap.Duration("duration", duration),
			)
			panic(err)
		}
		level := zap.DebugLevel
		if duration >= slowModelMigrationThreshold {
			level = zap.InfoLevel
		}
		logger.Log(level, "database model migration finished",
			zap.String("model", modelName),
			zap.Duration("duration", duration),
		)
	}
	logger.Info("database schema migration finished",
		zap.Int("modelCount", len(models)),
		zap.Duration("duration", time.Since(schemaStartedAt)),
	)

	runMigrationBackfill(logger, "web_session_item_command_group_ids", backfillWebSessionItemCommandGroupIDs)
	runMigrationBackfill(logger, "web_session_sub_agent_active", backfillWebSessionSubAgentActive)
	runMigrationBackfill(logger, "scheduled_input_context_window_snapshots", backfillScheduledInputContextWindowSnapshots)

	indexesChanged, err := migrateWebSessionSearchIndexes()
	if err != nil {
		logger.Error("web session search index migration failed", zap.Error(err))
		panic(err)
	}
	needsStatsRefresh := indexesChanged
	if !needsStatsRefresh {
		needsStatsRefresh, err = needsWebSessionSearchStatsRefresh(db)
		if err != nil {
			logger.Error("web session search statistics check failed", zap.Error(err))
			panic(err)
		}
	}
	if needsStatsRefresh {
		if err := RefreshWebSessionSearchStats(db); err != nil {
			logger.Error("web session search statistics migration failed", zap.Error(err))
			panic(err)
		}
	}

	logger.Info("database migration finished", zap.Duration("duration", time.Since(migrationStartedAt)))
}

var webSessionSearchLegacyIndexes = []string{
	"idx_web_session_items_web_session_id",
	"idx_web_session_items_web_turn_id",
	"idx_web_session_items_source_thread_id",
	"idx_web_session_items_source_turn_id",
	"idx_web_session_items_source_item_id",
	"idx_web_session_items_item_kind",
	"idx_web_session_items_item_type",
	"idx_web_session_items_timestamp",
	"idx_web_session_items_observed_at",
}

var webSessionSearchIndexes = []struct {
	name string
	ddl  string
}{
	{
		name: "idx_web_session_item_active_text_search",
		ddl: `CREATE INDEX IF NOT EXISTS idx_web_session_item_active_text_search
			 ON web_session_items(web_session_id, item_kind, order_index DESC, id DESC)
			 WHERE deleted_at IS NULL AND text != ''`,
	},
	{
		name: "idx_web_sessions_active_project_activity",
		ddl: `CREATE INDEX IF NOT EXISTS idx_web_sessions_active_project_activity
			 ON web_sessions(project_id, activity_at DESC, id DESC)
			 WHERE deleted_at IS NULL AND archived_at IS NULL`,
	},
	{
		name: "idx_web_sessions_all_activity",
		ddl: `CREATE INDEX IF NOT EXISTS idx_web_sessions_all_activity
			 ON web_sessions(activity_at DESC, id DESC, project_id)
			 WHERE deleted_at IS NULL`,
	},
}

func migrateWebSessionSearchIndexes() (bool, error) {
	var existingNames []string
	if err := db.Raw(
		"SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name IN ('web_session_items', 'web_sessions')",
	).Scan(&existingNames).Error; err != nil {
		return false, err
	}
	existing := make(map[string]struct{}, len(existingNames))
	for _, name := range existingNames {
		existing[name] = struct{}{}
	}

	statements := make([]string, 0, len(webSessionSearchLegacyIndexes)+len(webSessionSearchIndexes))
	for _, name := range webSessionSearchLegacyIndexes {
		if _, ok := existing[name]; ok {
			statements = append(statements, "DROP INDEX IF EXISTS "+name)
		}
	}
	for _, idx := range webSessionSearchIndexes {
		if _, ok := existing[idx.name]; !ok {
			statements = append(statements, idx.ddl)
		}
	}
	if len(statements) == 0 {
		return false, nil
	}

	// Install the indexes and normalize legacy rows atomically. Once the
	// indexes are in place, subsequent starts only inspect sqlite_master.
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := backfillWebSessionItemKinds(tx); err != nil {
			return err
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("%s: %w", statement, err)
			}
		}
		return nil
	})
	return err == nil, err
}

func backfillWebSessionItemKinds(tx *gorm.DB) error {
	var kinds []string
	if err := tx.Raw(
		"SELECT DISTINCT item_kind FROM web_session_items WHERE item_kind NOT IN ('user', 'assistant', 'tool', 'system')",
	).Scan(&kinds).Error; err != nil {
		return err
	}
	for _, raw := range kinds {
		kind := strings.ToLower(strings.TrimSpace(raw))
		if raw != kind {
			if err := tx.Exec("UPDATE web_session_items SET item_kind = ? WHERE item_kind = ?", kind, raw).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func needsWebSessionSearchStatsRefresh(target *gorm.DB) (bool, error) {
	if target == nil {
		return false, ErrDBNotInitialized
	}
	var statTableCount int64
	if err := target.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'sqlite_stat1'").Scan(&statTableCount).Error; err != nil {
		return false, err
	}
	if statTableCount == 0 {
		return true, nil
	}
	names := make([]string, 0, len(webSessionSearchIndexes))
	for _, idx := range webSessionSearchIndexes {
		names = append(names, idx.name)
	}
	var populated int64
	if err := target.Raw(
		"SELECT COUNT(DISTINCT idx) FROM sqlite_stat1 WHERE idx IN ? AND stat != ''", names,
	).Scan(&populated).Error; err != nil {
		return false, err
	}
	return populated < int64(len(names)), nil
}

func RefreshWebSessionSearchStats(target *gorm.DB) error {
	if target == nil {
		return ErrDBNotInitialized
	}
	return target.Connection(func(conn *gorm.DB) error {
		for _, statement := range []string{"PRAGMA analysis_limit = 400", "ANALYZE web_sessions", "ANALYZE web_session_items"} {
			if err := conn.Exec(statement).Error; err != nil {
				return fmt.Errorf("%s: %w", statement, err)
			}
		}
		return nil
	})
}

func runMigrationBackfill(logger *zap.Logger, step string, backfill func() (int64, error)) {
	backfillStartedAt := time.Now()
	backfilledRows, err := backfill()
	duration := time.Since(backfillStartedAt)
	if err != nil {
		logger.Error("database migration backfill failed",
			zap.String("step", step),
			zap.Duration("duration", duration),
			zap.Error(err),
		)
		panic(err)
	}
	logger.Info("database migration backfill finished",
		zap.String("step", step),
		zap.Int64("rowCount", backfilledRows),
		zap.Duration("duration", duration),
	)
}

func backfillWebSessionSubAgentActive() (int64, error) {
	if db == nil {
		return 0, ErrDBNotInitialized
	}
	result := db.Exec(`
		UPDATE web_session_sub_agents
		SET is_active = CASE
			WHEN status IN ('pending_init', 'running') THEN 1
			ELSE 0
		END
		WHERE is_active = 0
		  AND status IN ('pending_init', 'running')
	`)
	return result.RowsAffected, result.Error
}

func backfillWebSessionItemCommandGroupIDs() (int64, error) {
	if db == nil {
		return 0, ErrDBNotInitialized
	}

	var hasUnbackfilledRows int64
	if err := db.Raw(`
		SELECT EXISTS(
			SELECT 1
			FROM web_session_items
			WHERE command_group_id IS NULL
		)
	`).Scan(&hasUnbackfilledRows).Error; err != nil {
		return 0, err
	}
	if hasUnbackfilledRows == 0 {
		return 0, nil
	}

	result := db.Exec(`
		UPDATE web_session_items
		SET command_group_id = CASE
			WHEN json_valid(tool_json) THEN COALESCE(
				NULLIF(TRIM(CAST(json_extract(tool_json, '$.commandGroup.id') AS TEXT)), ''),
				''
			)
			ELSE ''
		END
		WHERE command_group_id IS NULL
	`)
	return result.RowsAffected, result.Error
}

func backfillScheduledInputContextWindowSnapshots() (int64, error) {
	if db == nil {
		return 0, ErrDBNotInitialized
	}

	result := db.Exec(`
		UPDATE web_session_scheduled_inputs
		SET context_window_setting_snapshot = (
			SELECT CASE
				WHEN web_sessions.agent = 'codex' THEN web_sessions.context_window_setting
				ELSE NULL
			END
			FROM web_sessions
			WHERE web_sessions.id = web_session_scheduled_inputs.web_session_id
		)
		WHERE context_window_setting_snapshot IS NULL
		  AND EXISTS (
			SELECT 1
			FROM web_sessions
			WHERE web_sessions.id = web_session_scheduled_inputs.web_session_id
			  AND web_sessions.agent = 'codex'
		  )
	`)
	return result.RowsAffected, result.Error
}

func dropRemovedKanbanArtifacts(logger *zap.Logger) {
	for _, tableName := range []string{"task_ai_sessions", "task_comments", "tasks"} {
		if !db.Migrator().HasTable(tableName) {
			continue
		}
		dropStartedAt := time.Now()
		if err := db.Migrator().DropTable(tableName); err != nil {
			logger.Error("removed kanban table cleanup failed",
				zap.Error(err),
				zap.String("table", tableName),
				zap.Duration("duration", time.Since(dropStartedAt)),
			)
			panic(err)
		}
		logger.Info("removed kanban table",
			zap.String("table", tableName),
			zap.Duration("duration", time.Since(dropStartedAt)),
		)
	}

	legacyRestoreTable := &tables.TerminalRestoreSessionTable{}
	if db.Migrator().HasTable(legacyRestoreTable) && db.Migrator().HasColumn(legacyRestoreTable, "task_id") {
		dropStartedAt := time.Now()
		if err := db.Migrator().DropColumn(legacyRestoreTable, "task_id"); err != nil {
			logger.Error("removed kanban column cleanup failed",
				zap.Error(err),
				zap.String("table", legacyRestoreTable.TableName()),
				zap.String("column", "task_id"),
				zap.Duration("duration", time.Since(dropStartedAt)),
			)
			panic(err)
		}
		logger.Info("removed kanban column",
			zap.String("table", legacyRestoreTable.TableName()),
			zap.String("column", "task_id"),
			zap.Duration("duration", time.Since(dropStartedAt)),
		)
	}
}
