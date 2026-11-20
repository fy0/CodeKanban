package websession

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"time"

	"code-kanban/model/tables"
)

func (m *Manager) samplePersistedPromptCache(ctx context.Context, session tables.WebSessionTable) (codexSampleUsage, codexTurnScope, string) {
	var scope codexTurnScope
	var usage codexSampleUsage
	if session.NativeSessionID == nil || strings.TrimSpace(*session.NativeSessionID) == "" {
		return usage, scope, "parent_missing"
	}
	scope.threadID = strings.TrimSpace(*session.NativeSessionID)
	if err := ctx.Err(); err != nil {
		return usage, scope, codexSampleError(nil, err)
	}
	client, stderr, err := startCodexAppServer(context.WithoutCancel(ctx), m.cfg.CodexPath, session.Cwd)
	if err != nil {
		return usage, scope, "connection_closed"
	}
	go func() { _, _ = io.Copy(io.Discard, stderr) }()
	go func() {
		for range client.incoming {
		}
	}()
	exited := make(chan struct{})
	go func() {
		_ = client.cmd.Wait()
		close(exited)
	}()
	defer func() {
		_ = client.closeStdin()
		select {
		case <-exited:
		case <-time.After(codexRunDrainGracePeriod):
			killCmdTree(client.cmd)
			client.closeTransport()
			select {
			case <-exited:
			case <-time.After(codexAppServerProcessExitTimeout):
			}
		}
	}()
	if _, err := client.request(ctx, "initialize", m.codexRunInitializeParams()); err != nil {
		return usage, scope, codexSampleError(client, err)
	}
	if err := client.writeMessage(codexAppServerOutgoing{Method: "initialized"}); err != nil {
		return usage, scope, codexSampleError(client, err)
	}
	params := codexThreadResumeParams(session, scope.threadID, true)
	params["excludeTurns"] = true
	if _, err := client.request(ctx, "thread/resume", params); err != nil {
		return usage, scope, codexSampleError(client, err)
	}
	response, err := client.request(ctx, "thread/turns/list", map[string]any{
		"threadId": scope.threadID, "limit": 1, "sortDirection": "desc", "itemsView": "notLoaded",
	})
	if err != nil {
		return usage, scope, codexSampleError(client, err)
	}
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Result, &result); err != nil || len(result.Data) == 0 || strings.TrimSpace(result.Data[0].ID) == "" {
		return usage, scope, "expected_turn_changed"
	}
	scope.turnID = result.Data[0].ID
	usage, category := m.requestPromptCacheSample(ctx, client, scope)
	return usage, scope, category
}
