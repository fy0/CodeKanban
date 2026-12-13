package websession

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"code-kanban/model"
	"code-kanban/model/tables"
)

const (
	defaultSessionSearchScanLimit = 50
	maxSessionSearchScanLimit     = 200
)

var ErrInvalidSessionSearchCursor = errors.New("invalid session search cursor")

type sessionSearchCursor struct {
	ActivityAt time.Time `json:"activityAt"`
	ID         string    `json:"id"`
	Total      int       `json:"total"`
}

type sessionSearchCandidate struct {
	ID            string
	ActivityAt    time.Time
	Title         string
	ThreadPreview *string
}

func encodeSessionSearchCursor(record sessionSearchCandidate, total int) string {
	payload, err := json.Marshal(sessionSearchCursor{
		ActivityAt: record.ActivityAt,
		ID:         record.ID,
		Total:      total,
	})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeSessionSearchCursor(value string) (sessionSearchCursor, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return sessionSearchCursor{}, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return sessionSearchCursor{}, ErrInvalidSessionSearchCursor
	}
	var cursor sessionSearchCursor
	if err := json.Unmarshal(payload, &cursor); err != nil ||
		cursor.ActivityAt.IsZero() ||
		strings.TrimSpace(cursor.ID) == "" ||
		cursor.Total < 0 {
		return sessionSearchCursor{}, ErrInvalidSessionSearchCursor
	}
	return cursor, nil
}

func normalizeSessionSearchProjectIDs(projectIDs []string) []string {
	normalized := make([]string, 0, len(projectIDs))
	seen := make(map[string]struct{}, len(projectIDs))
	for _, projectID := range projectIDs {
		projectID = strings.TrimSpace(projectID)
		if projectID == "" {
			continue
		}
		if _, ok := seen[projectID]; ok {
			continue
		}
		seen[projectID] = struct{}{}
		normalized = append(normalized, projectID)
	}
	return normalized
}

func (m *Manager) SearchSessionsChunk(
	ctx context.Context,
	projectIDs []string,
	searchQuery string,
	includeArchived bool,
	includeBody bool,
	messagesOnly bool,
	cursorValue string,
	scanLimit int,
) (SessionSearchChunkResult, error) {
	db := model.GetReaderDB()
	if db == nil {
		return SessionSearchChunkResult{}, model.ErrDBNotInitialized
	}

	projectIDs = normalizeSessionSearchProjectIDs(projectIDs)
	searchQuery = strings.ToLower(strings.TrimSpace(searchQuery))
	if len(projectIDs) == 0 || searchQuery == "" {
		return SessionSearchChunkResult{Items: []SessionSummary{}, Done: true}, nil
	}
	if scanLimit <= 0 {
		scanLimit = defaultSessionSearchScanLimit
	}
	if scanLimit > maxSessionSearchScanLimit {
		scanLimit = maxSessionSearchScanLimit
	}

	cursor, err := decodeSessionSearchCursor(cursorValue)
	if err != nil {
		return SessionSearchChunkResult{}, err
	}

	scope := db.WithContext(ctx).
		Model(&tables.WebSessionTable{}).
		Where("project_id IN ?", projectIDs)
	if !includeArchived {
		scope = scope.Where("archived_at IS NULL")
	}

	total := cursor.Total
	if cursor.ActivityAt.IsZero() {
		var count int64
		if err := scope.Count(&count).Error; err != nil {
			return SessionSearchChunkResult{}, err
		}
		total = int(count)
	}

	candidatesQuery := scope
	if !cursor.ActivityAt.IsZero() {
		candidatesQuery = candidatesQuery.Where("(activity_at, id) < (?, ?)", cursor.ActivityAt, cursor.ID)
	}

	var candidates []sessionSearchCandidate
	if err := candidatesQuery.
		Select("id, activity_at, title, thread_preview").
		Order("activity_at DESC").
		Order("id DESC").
		Limit(scanLimit + 1).
		Find(&candidates).Error; err != nil {
		return SessionSearchChunkResult{}, err
	}

	hasMore := len(candidates) > scanLimit
	if hasMore {
		candidates = candidates[:scanLimit]
	}
	result := SessionSearchChunkResult{
		Items:   []SessionSummary{},
		Done:    !hasMore,
		Scanned: len(candidates),
		Total:   total,
	}
	if len(candidates) == 0 {
		result.Done = true
		return result, nil
	}
	if hasMore {
		result.NextCursor = encodeSessionSearchCursor(candidates[len(candidates)-1], total)
	}

	matchSources := make(map[string][]SessionSearchMatchSource, len(candidates))
	bodyCandidateIDs := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if strings.Contains(strings.ToLower(candidate.Title), searchQuery) {
			matchSources[candidate.ID] = append(matchSources[candidate.ID], SessionSearchMatchTitle)
		}
		if !includeBody {
			continue
		}
		if candidate.ThreadPreview != nil && strings.Contains(strings.ToLower(*candidate.ThreadPreview), searchQuery) {
			matchSources[candidate.ID] = append(matchSources[candidate.ID], SessionSearchMatchBody)
		} else {
			bodyCandidateIDs = append(bodyCandidateIDs, candidate.ID)
		}
	}

	if len(bodyCandidateIDs) > 0 {
		query, args := sessionSearchBodyQuery(bodyCandidateIDs, searchQuery, messagesOnly)
		var rows []struct {
			WebSessionID string
		}
		if err := db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
			return SessionSearchChunkResult{}, err
		}
		for _, row := range rows {
			matchSources[row.WebSessionID] = append(matchSources[row.WebSessionID], SessionSearchMatchBody)
		}
	}

	matchedIDs := make([]string, 0, len(matchSources))
	for _, candidate := range candidates {
		if len(matchSources[candidate.ID]) > 0 {
			matchedIDs = append(matchedIDs, candidate.ID)
		}
	}
	if len(matchedIDs) == 0 {
		return result, nil
	}
	var records []tables.WebSessionTable
	if err := db.WithContext(ctx).Where("id IN ?", matchedIDs).Find(&records).Error; err != nil {
		return SessionSearchChunkResult{}, err
	}
	byID := make(map[string]tables.WebSessionTable, len(records))
	for _, record := range records {
		byID[record.ID] = record
	}
	contextConfig := m.cachedCodexSessionContextConfig()
	for _, id := range matchedIDs {
		if record, ok := byID[id]; ok {
			summary := m.mapSessionSummaryWithContext(record, contextConfig)
			summary.SearchMatchSources = matchSources[id]
			result.Items = append(result.Items, summary)
		}
	}
	if err := m.decorateScheduledInputState(ctx, result.Items); err != nil {
		return SessionSearchChunkResult{}, err
	}
	return result, nil
}

func sessionSearchBodyQuery(candidateIDs []string, query string, messagesOnly bool) (string, []any) {
	values := strings.TrimSuffix(strings.Repeat("(?),", len(candidateIDs)), ",")
	kindFilter := ""
	if messagesOnly {
		kindFilter = " AND i.item_kind IN ('user', 'assistant')"
	}
	args := make([]any, 0, len(candidateIDs)+1)
	for _, id := range candidateIDs {
		args = append(args, id)
	}
	args = append(args, query)
	return `WITH candidates(web_session_id) AS (VALUES ` + values + `)
		SELECT c.web_session_id
		FROM candidates c
		WHERE EXISTS (
			SELECT 1
			FROM web_session_items i
			WHERE i.web_session_id = c.web_session_id` + kindFilter + `
			  AND i.deleted_at IS NULL
			  AND i.text != ''
			  AND instr(lower(i.text), ?) > 0
		)`, args
}
