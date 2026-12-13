package websession

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"code-kanban/model"
	"code-kanban/model/tables"

	"gorm.io/gorm"
)

const (
	defaultSessionConversationSearchLimit = 100
	maxSessionConversationSearchLimit     = 200
)

var ErrInvalidSessionConversationSearchCursor = errors.New("invalid session conversation search cursor")

type sessionConversationSearchCursor struct {
	OrderIndex int64  `json:"orderIndex"`
	ID         string `json:"id"`
	Total      int    `json:"total"`
}

func encodeSessionConversationSearchCursor(match SessionConversationSearchMatch, total int) string {
	payload, err := json.Marshal(sessionConversationSearchCursor{
		OrderIndex: match.OrderIndex,
		ID:         match.ID,
		Total:      total,
	})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeSessionConversationSearchCursor(value string) (sessionConversationSearchCursor, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return sessionConversationSearchCursor{}, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return sessionConversationSearchCursor{}, ErrInvalidSessionConversationSearchCursor
	}
	var cursor sessionConversationSearchCursor
	if err := json.Unmarshal(payload, &cursor); err != nil ||
		strings.TrimSpace(cursor.ID) == "" || cursor.Total < 0 {
		return sessionConversationSearchCursor{}, ErrInvalidSessionConversationSearchCursor
	}
	return cursor, nil
}

func (m *Manager) SearchSessionConversation(
	ctx context.Context,
	sessionID string,
	query string,
	includeUser bool,
	includeAssistant bool,
	includeTools bool,
	includeSystem bool,
	sourceThreadID string,
	cursorValue string,
	limit int,
) (SessionConversationSearchResult, error) {
	db := model.GetReaderDB()
	if db == nil {
		return SessionConversationSearchResult{}, model.ErrDBNotInitialized
	}

	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" || !(includeUser || includeAssistant || includeTools || includeSystem) {
		return SessionConversationSearchResult{
			Items: []SessionConversationSearchMatch{},
			Done:  true,
		}, nil
	}
	if limit <= 0 {
		limit = defaultSessionConversationSearchLimit
	}
	if limit > maxSessionConversationSearchLimit {
		limit = maxSessionConversationSearchLimit
	}

	cursor, err := decodeSessionConversationSearchCursor(cursorValue)
	if err != nil {
		return SessionConversationSearchResult{}, err
	}

	predicate, predicateArgs := sessionConversationSearchPredicate(
		query,
		includeUser,
		includeAssistant,
		includeTools,
		includeSystem,
	)
	baseScope := db.WithContext(ctx).
		Model(&tables.WebSessionItemTable{}).
		Where("web_session_id = ?", sessionID).
		Where(predicate, predicateArgs...)
	if sourceThreadID = strings.TrimSpace(sourceThreadID); sourceThreadID != "" {
		baseScope = baseScope.Where("source_thread_id = ?", sourceThreadID)
	}

	pageScope := baseScope.Session(&gorm.Session{})
	if cursor.ID != "" {
		pageScope = pageScope.Where("(order_index, id) < (?, ?)", cursor.OrderIndex, cursor.ID)
	}

	columns := "id, source_thread_id, source_turn_id, source_item_id, order_index, item_kind"
	if includeTools {
		if includeUser || includeAssistant || includeSystem {
			columns += ", CASE WHEN item_kind = 'tool' THEN tool_json END AS tool_json"
		} else {
			columns += ", tool_json"
		}
	}
	if includeUser || includeAssistant {
		if includeTools || includeSystem {
			columns += ", CASE WHEN item_kind IN ('user', 'assistant') THEN text END AS text"
		} else {
			columns += ", text"
		}
	}
	var rows []tables.WebSessionItemTable
	if err := pageScope.
		Select(columns).
		Order("order_index DESC").
		Order("id DESC").
		Limit(limit + 1).
		Find(&rows).Error; err != nil {
		return SessionConversationSearchResult{}, err
	}

	hasMore := len(rows) > limit
	total := cursor.Total
	if cursor.ID == "" {
		if hasMore {
			var count int64
			if err := baseScope.Count(&count).Error; err != nil {
				return SessionConversationSearchResult{}, err
			}
			total = int(count)
		} else {
			total = len(rows)
		}
	}
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]SessionConversationSearchMatch, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapSessionConversationSearchMatch(row))
	}

	result := SessionConversationSearchResult{
		Items: items,
		Done:  !hasMore,
		Total: total,
	}
	if hasMore && len(result.Items) > 0 {
		result.NextCursor = encodeSessionConversationSearchCursor(result.Items[len(result.Items)-1], total)
	}
	return result, nil
}

func sessionConversationSearchPredicate(
	query string,
	includeUser bool,
	includeAssistant bool,
	includeTools bool,
	includeSystem bool,
) (string, []any) {
	const messagePredicate = "item_kind IN ? AND text != '' AND instr(lower(text), ?) > 0"
	messageKinds := make([]string, 0, 2)
	if includeUser {
		messageKinds = append(messageKinds, "user")
	}
	if includeAssistant {
		messageKinds = append(messageKinds, "assistant")
	}
	if !includeTools && !includeSystem {
		return messagePredicate, []any{messageKinds, query}
	}

	kinds := make([]string, 0, 4)
	kinds = append(kinds, messageKinds...)
	clauses := make([]string, 0, 3)
	args := make([]any, 1, 11)
	if len(messageKinds) > 0 {
		clauses = append(clauses, "("+messagePredicate+")")
		args = append(args, messageKinds, query)
	}
	if includeTools {
		kinds = append(kinds, "tool")
		clauses = append(clauses, `(item_kind = 'tool' AND (
			instr(lower(text), ?) > 0 OR instr(lower(item_type), ?) > 0 OR
			instr(lower(tool_json), ?) > 0 OR instr(lower(payload_json), ?) > 0))`)
		args = append(args, query, query, query, query)
	}
	if includeSystem {
		kinds = append(kinds, "system")
		clauses = append(clauses, `(item_kind = 'system' AND (
			instr(lower(text), ?) > 0 OR instr(lower(item_type), ?) > 0 OR
			instr(lower(detail_json), ?) > 0 OR instr(lower(payload_json), ?) > 0))`)
		args = append(args, query, query, query, query)
	}
	args[0] = kinds
	return "item_kind IN ? AND (" + strings.Join(clauses, " OR ") + ")", args
}

func mapSessionConversationSearchMatch(
	row tables.WebSessionItemTable,
) SessionConversationSearchMatch {
	match := SessionConversationSearchMatch{
		ID:             row.ID,
		SourceThreadID: row.SourceThreadID,
		SourceTurnID:   row.SourceTurnID,
		SourceItemID:   row.SourceItemID,
		OrderIndex:     row.OrderIndex,
		Kind:           row.ItemKind,
	}
	// Count rendered occurrences on the client, including repeated history hits.
	if match.Kind == "user" || match.Kind == "assistant" {
		match.Text = row.Text
	}
	if match.Kind == "tool" && row.ToolJSON != "" {
		var tool struct {
			ID           string `json:"id"`
			CommandGroup *struct {
				ID string `json:"id"`
			} `json:"commandGroup"`
		}
		decodeJSONText(row.ToolJSON, &tool)
		match.ToolID = tool.ID
		if tool.CommandGroup != nil {
			match.CommandGroupID = tool.CommandGroup.ID
		}
	}
	return match
}
