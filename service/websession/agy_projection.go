package websession

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"code-kanban/model"
	"code-kanban/model/tables"
	"code-kanban/utils"

	"gorm.io/gorm"
)

type agyRunProjection struct {
	manager *Manager
	session tables.WebSessionTable
	run     *activeRun
	tools   map[string]map[string]any

	messageID       string
	messageHasText  bool
	thinkingID      string
	thinkingText          strings.Builder
	lastThinkEmit         time.Time
	streamedTokens        bool
	observedContext       bool
	observedContextWindow int64
}

func (proj *agyRunProjection) emit(eventType, parentID string, payload map[string]any) {
	_, _ = proj.manager.appendAndBroadcast(context.Background(), proj.session.ID, proj.session, Event{
		ID: utils.NewID(), Type: eventType, RunID: proj.run.runID, ParentID: parentID, Timestamp: time.Now(), Payload: payload,
	})
}

func (proj *agyRunProjection) ensureMessage() string {
	if proj.messageID == "" {
		proj.messageID = utils.NewID()
		proj.run.setAssistantMessageID(proj.messageID)
		proj.emit("msg_a_st", proj.messageID, map[string]any{"mid": proj.messageID})
	}
	return proj.messageID
}

func (proj *agyRunProjection) finishThinking() {
	if proj.thinkingID == "" {
		return
	}
	proj.emit("tool_end", proj.messageID, map[string]any{
		"tid": proj.thinkingID, "name": "Reasoning", "kind": "reasoning", "ok": true,
		"out": truncateToolOutput("reasoning", proj.thinkingText.String()),
	})
	proj.thinkingID = ""
	proj.thinkingText.Reset()
	proj.lastThinkEmit = time.Time{}
}

func (proj *agyRunProjection) closeMessage() {
	proj.finishThinking()
	if proj.messageHasText {
		proj.emit("txt_end", proj.messageID, map[string]any{"mid": proj.messageID})
	}
	proj.messageID = ""
	proj.messageHasText = false
}

func (proj *agyRunProjection) update(update map[string]any) {
	kind := stringValue(update["sessionUpdate"])
	switch kind {
	case "agent_thought_chunk":
		text := devinChunkText(update)
		if text == "" || (proj.thinkingID == "" && strings.TrimSpace(text) == "") {
			return
		}
		proj.manager.observeAgyTokenSpeed(proj.session, proj.run, kind, update)
		if proj.thinkingID == "" {
			if proj.messageHasText {
				proj.closeMessage()
			}
			proj.ensureMessage()
			proj.thinkingID = utils.NewID()
		}
		proj.thinkingText.WriteString(text)
		if now := time.Now(); now.Sub(proj.lastThinkEmit) >= piToolProgressInterval {
			proj.lastThinkEmit = now
			proj.emit("tool_st", proj.messageID, map[string]any{
				"tid": proj.thinkingID, "name": "Reasoning", "kind": "reasoning", "ok": true,
				"out": truncateToolOutput("reasoning", proj.thinkingText.String()),
			})
		}
	case "agent_message_chunk":
		text := devinChunkText(update)
		if text == "" || (!proj.messageHasText && strings.TrimSpace(text) == "") {
			return
		}
		proj.manager.observeAgyTokenSpeed(proj.session, proj.run, kind, update)
		proj.finishThinking()
		messageID := proj.ensureMessage()
		proj.emit("txt_d", messageID, map[string]any{"mid": messageID, "txt": text})
		proj.run.markAssistantDeltaSeen(messageID)
		proj.messageHasText = true
	case "tool_call", "tool_call_update":
		proj.upsertTool(update)
	case "plan":
		proj.emit("plan", proj.run.assistantMessageIDSnapshot(), update)
	case "session_info_update":
		proj.updateTitle(strings.TrimSpace(stringValue(update["title"])))
	case "usage_update":
		proj.streamedTokens = proj.applyUsage(update) || proj.streamedTokens
	}
}

func (proj *agyRunProjection) upsertTool(update map[string]any) {
	id := stringValue(update["toolCallId"])
	if id == "" {
		return
	}
	tool, exists := proj.tools[id]
	if !exists {
		proj.manager.observeAgyTokenSpeed(proj.session, proj.run, "tool_call", update)
		proj.finishThinking()
		tool = map[string]any{"parentID": proj.ensureMessage()}
		proj.tools[id] = tool
		proj.closeMessage()
	}
	for _, field := range []string{"title", "kind", "status", "rawInput", "rawOutput", "content", "locations"} {
		if value, present := update[field]; present {
			tool[field] = value
		}
	}
	parentID := stringValue(tool["parentID"])
	title := firstNonEmpty(stringValue(tool["title"]), "Tool")
	rawKind := stringValue(tool["kind"])
	kind := devinToolHistoryKind(rawKind)
	status := strings.ToLower(strings.TrimSpace(stringValue(tool["status"])))
	terminal := status == "completed" || status == "failed" || status == "cancelled" || status == "canceled"
	payload := map[string]any{
		"tid": id, "name": title, "kind": kind, "status": status, "in": tool["rawInput"],
		"out": truncateToolOutput(kind, agyToolOutput(tool)), "ok": !terminal || status == "completed",
		"meta": map[string]any{"title": title, "acpKind": tool["kind"], "locations": tool["locations"]},
	}
	if !exists || !terminal {
		proj.emit("tool_st", parentID, payload)
	}
	if terminal {
		proj.emit("tool_end", parentID, payload)
	}
}

func agyToolOutput(tool map[string]any) string {
	var parts []string
	blocks, _ := tool["content"].([]any)
	for _, raw := range blocks {
		block := decodeRawObject(raw)
		switch stringValue(block["type"]) {
		case "content":
			if text := stringValue(decodeRawObject(block["content"])["text"]); text != "" {
				parts = append(parts, text)
			}
		case "diff":
			path := firstNonEmpty(stringValue(block["path"]), "file")
			diff := []string{"--- " + path, "+++ " + path}
			for _, version := range []struct{ field, prefix string }{{"oldText", "-"}, {"newText", "+"}} {
				if text := stringValue(block[version.field]); text != "" {
					for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
						diff = append(diff, version.prefix+line)
					}
				}
			}
			parts = append(parts, strings.Join(diff, "\n"))
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	if raw := tool["rawOutput"]; raw != nil {
		if text, ok := raw.(string); ok {
			return text
		}
		encoded, _ := json.Marshal(raw)
		return string(encoded)
	}
	return ""
}

func (proj *agyRunProjection) applyUsage(update map[string]any) bool {
	usage := decodeRawObject(update["usage"])
	if len(usage) == 0 {
		usage = update
	}
	used := int64(numberValue(update["used"]))
	size := int64(numberValue(update["size"]))
	hasTokens := usage["inputTokens"] != nil || usage["outputTokens"] != nil || usage["cachedReadTokens"] != nil ||
		usage["cachedWriteTokens"] != nil || usage["thoughtTokens"] != nil || usage["totalTokens"] != nil
	if !hasTokens && size <= 0 && update["used"] == nil {
		return false
	}
	ctx := context.Background()
	now := time.Now()
	updates := map[string]any{"updated_at": now}
	if size > 0 {
		proj.observedContextWindow = size
		updates["session_context_window_tokens"] = size
		updates["session_context_window_observed_at"] = now
	}
	if update["used"] != nil {
		proj.observedContext = true
		updates["latest_token_count_total_tokens"] = used
		updates["latest_token_count_updated_at"] = now
	}
	if hasTokens {
		input := int64(numberValue(usage["inputTokens"]))
		cached := int64(numberValue(usage["cachedReadTokens"])) + int64(numberValue(usage["cachedWriteTokens"]))
		output := int64(numberValue(usage["outputTokens"]))
		updates["total_input_tokens"] = gorm.Expr("total_input_tokens + ?", input)
		updates["total_cached_input_tokens"] = gorm.Expr("total_cached_input_tokens + ?", cached)
		updates["total_output_tokens"] = gorm.Expr("total_output_tokens + ?", output)
		updates["latest_token_count_input_tokens"] = input
		updates["latest_token_count_cached_input_tokens"] = cached
		updates["latest_token_count_output_tokens"] = output
		updates["latest_token_count_updated_at"] = now
		if !proj.observedContext {
			total := int64(numberValue(usage["totalTokens"]))
			if sum := input + output; sum > total {
				total = sum
			}
			updates["latest_token_count_total_tokens"] = total
		}
		_ = proj.manager.updateRuntimeState(ctx, proj.session.ID, updates)
		eventPayload := map[string]any{"in": input, "cin": cached, "out": output}
		if contextWindow := proj.observedContextWindow; contextWindow > 0 {
			eventPayload["cwt"] = contextWindow
		}
		proj.emit("usage", "", eventPayload)
	} else {
		_ = proj.manager.updateRuntimeState(ctx, proj.session.ID, updates)
	}
	proj.manager.broadcastSessionSummary(ctx, proj.session.ID)
	return hasTokens
}

func (proj *agyRunProjection) updateTitle(title string) {
	if title == "" {
		return
	}
	db := model.GetDB()
	if db == nil {
		return
	}
	ctx := context.Background()
	result := db.WithContext(ctx).Model(&tables.WebSessionTable{}).
		Where("id = ? AND title_auto = ? AND title <> ?", proj.session.ID, true, title).
		Updates(withSnapshotRevisionIncrement(map[string]any{"title": title, "updated_at": time.Now()}))
	if result.Error == nil && result.RowsAffected > 0 {
		proj.manager.broadcastSessionSummary(ctx, proj.session.ID)
	}
}

func (m *Manager) finishAgyRun(session tables.WebSessionTable, run *activeRun) {
	ctx := context.Background()
	_ = m.finalizeLatestTurnUsage(ctx, session.ID)
	status, assistantState := m.completedRunState(ctx, session, run)
	now := time.Now()
	_, _ = m.appendAndBroadcast(ctx, session.ID, session, Event{
		ID: utils.NewID(), Type: "run_done", RunID: run.runID, Timestamp: now, Payload: map[string]any{"ok": true, "st": string(status)},
	})
	_ = m.updateRuntimeState(ctx, session.ID, applyAssistantStateUpdates(map[string]any{
		"status": string(status), "updated_at": now, "auto_retry_attempt": 0, "auto_retry_next_at": nil, "auto_retry_last_error_code": nil,
	}, assistantState, now))
	m.cancelAutoRetryTimer(session.ID)
	m.broadcastSessionSummary(ctx, session.ID)
}
