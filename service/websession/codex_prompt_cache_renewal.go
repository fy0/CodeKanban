package websession

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"code-kanban/model"
	"code-kanban/model/tables"
	"code-kanban/utils"

	"go.uber.org/zap"
)

const (
	codexSampleMethod        = "thread/sample"
	codexSamplePrompt        = "Reply exactly OK. No tools, file access, changes, network, MCP, or questions."
	promptCacheCancelTimeout = 3 * time.Second
	promptCacheFailureLimit  = 3
)

type PromptCacheRenewalState struct {
	Availability  string                    `json:"availability"`
	Remaining     int                       `json:"remaining"`
	Infinite      bool                      `json:"infinite"`
	LastError     string                    `json:"lastError,omitempty"`
	Sampling      bool                      `json:"sampling,omitempty"`
	NextAttemptAt *time.Time                `json:"nextAttemptAt,omitempty"`
	LastSample    *PromptCacheRenewalSample `json:"lastSample,omitempty"`
}

type PromptCacheRenewalSample struct {
	ObservedAt        time.Time `json:"observedAt"`
	Model             string    `json:"model"`
	InputTokens       *int64    `json:"inputTokens"`
	CachedInputTokens *int64    `json:"cachedInputTokens"`
	OutputTokens      *int64    `json:"outputTokens"`
}

type promptCacheSampleRecord struct {
	Sample       PromptCacheRenewalSample `json:"sample"`
	ThreadID     string                   `json:"threadId"`
	HistoryEpoch int64                    `json:"historyEpoch"`
}

func promptCacheLastSample(session tables.WebSessionTable) *PromptCacheRenewalSample {
	var record promptCacheSampleRecord
	if json.Unmarshal([]byte(session.PromptCacheSampleJSON), &record) != nil ||
		record.Sample.Model != session.Model || record.HistoryEpoch != session.HistoryEpoch ||
		!stringPointerEqual(session.NativeSessionID, record.ThreadID) || record.Sample.ObservedAt.IsZero() ||
		(session.LastContextCompactionAt != nil && record.Sample.ObservedAt.Before(*session.LastContextCompactionAt)) {
		return nil
	}
	return &record.Sample
}

type promptCacheRenewal struct {
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	done   chan struct{}
	config utils.WebSessionPromptCacheRenewalConfig

	mu            sync.Mutex
	observedAt    time.Time
	nextAt        time.Time
	remaining     int
	infinite      bool
	failures      int
	generation    uint64
	attemptCancel context.CancelFunc
}

type codexSampleParams struct {
	ThreadID       string `json:"threadId"`
	ExpectedTurnID string `json:"expectedTurnId"`
	Prompt         string `json:"prompt"`
}

func promptCacheObservationTime(session tables.WebSessionTable, now time.Time) time.Time {
	var latest time.Time
	for _, observedAt := range []*time.Time{session.LatestTokenCountUpdatedAt, session.LatestTurnUsageUpdatedAt} {
		if observedAt != nil && observedAt.After(latest) && !observedAt.After(now) &&
			(session.LastContextCompactionAt == nil || !observedAt.Before(*session.LastContextCompactionAt)) {
			latest = *observedAt
		}
	}
	if sample := promptCacheLastSample(session); sample != nil && sample.ObservedAt.After(latest) && !sample.ObservedAt.After(now) {
		latest = sample.ObservedAt
	}
	return latest
}

func (renewal *promptCacheRenewal) observe(session tables.WebSessionTable, now time.Time) {
	observedAt := promptCacheObservationTime(session, now)
	if observedAt.After(renewal.observedAt) {
		renewal.observedAt = observedAt
		renewal.nextAt = observedAt.Add(time.Duration(renewal.config.IntervalSeconds) * time.Second)
		renewal.signal()
	}
}

func (m *Manager) PromptCacheRenewal(_ context.Context, session tables.WebSessionTable, action string) PromptCacheRenewalState {
	state := PromptCacheRenewalState{Availability: "disabled"}
	if effectiveSessionBackend(session) != SessionBackendCodexAppServer {
		return state
	}
	state.LastSample = promptCacheLastSample(session)
	if session.ArchivedAt != nil {
		state.Availability = "unavailable"
		return state
	}
	state.Availability = "ready"
	m.mu.Lock()
	defer m.mu.Unlock()
	state.LastError = m.promptCacheFailures[session.ID]
	renewal := m.promptCacheRenewals[session.ID]
	if renewal == nil || renewal.ctx.Err() != nil {
		if action != "cycle" {
			return state
		}
		ctx, cancel := context.WithCancel(context.Background())
		config := utils.NormalizeWebSessionPromptCacheRenewalConfig(m.cfg.PromptCacheRenewal)
		renewal = &promptCacheRenewal{
			ctx: ctx, cancel: cancel, config: config, wake: make(chan struct{}, 1), done: make(chan struct{}),
			nextAt: time.Now().Add(time.Duration(config.IntervalSeconds) * time.Second),
		}
		if m.promptCacheRenewals == nil {
			m.promptCacheRenewals = make(map[string]*promptCacheRenewal)
		}
		m.promptCacheRenewals[session.ID] = renewal
		delete(m.promptCacheFailures, session.ID)
		state.LastError = ""
		go m.runPromptCacheRenewal(session.ID, renewal)
	}
	renewal.mu.Lock()
	defer renewal.mu.Unlock()
	renewal.observe(session, time.Now())
	renewal.updateMode(action)
	state.Remaining, state.Infinite = renewal.remaining, renewal.infinite
	state.Sampling = renewal.attemptCancel != nil
	if renewal.active() {
		nextAt := renewal.nextAt
		state.NextAttemptAt = &nextAt
	}
	return state
}

func (renewal *promptCacheRenewal) active() bool {
	return renewal.infinite || renewal.remaining > 0
}

func (renewal *promptCacheRenewal) updateMode(action string) {
	switch {
	case action == "off" || (action == "cycle" && renewal.infinite):
		renewal.generation++
		renewal.remaining, renewal.infinite, renewal.failures = 0, false, 0
		if renewal.attemptCancel != nil {
			renewal.attemptCancel()
		}
	case action == "cycle" && renewal.remaining == 3:
		renewal.remaining, renewal.infinite = 0, true
	case action == "cycle":
		renewal.remaining++
	default:
		return
	}
	renewal.signal()
}

func (renewal *promptCacheRenewal) signal() {
	select {
	case renewal.wake <- struct{}{}:
	default:
	}
}

func (m *Manager) stopPromptCacheRenewal(sessionID string) {
	m.mu.Lock()
	if renewal := m.promptCacheRenewals[sessionID]; renewal != nil {
		renewal.cancel()
	}
	delete(m.promptCacheFailures, sessionID)
	m.mu.Unlock()
}

func (m *Manager) StopAllPromptCacheRenewals() {
	m.mu.RLock()
	done := make([]<-chan struct{}, 0, len(m.promptCacheRenewals))
	for _, renewal := range m.promptCacheRenewals {
		renewal.cancel()
		done = append(done, renewal.done)
	}
	m.mu.RUnlock()
	timer := time.NewTimer(codexRunDrainWaitTimeout)
	defer timer.Stop()
	for _, worker := range done {
		select {
		case <-worker:
		case <-timer.C:
			return
		}
	}
}

func (m *Manager) runPromptCacheRenewal(sessionID string, renewal *promptCacheRenewal) {
	defer func() {
		renewal.cancel()
		m.mu.Lock()
		if m.promptCacheRenewals[sessionID] == renewal {
			delete(m.promptCacheRenewals, sessionID)
		}
		close(renewal.done)
		m.mu.Unlock()
	}()
	for renewal.ctx.Err() == nil {
		m.mu.Lock()
		renewal.mu.Lock()
		if !renewal.active() {
			if m.promptCacheRenewals[sessionID] == renewal {
				delete(m.promptCacheRenewals, sessionID)
			}
			renewal.mu.Unlock()
			m.mu.Unlock()
			return
		}
		delay := time.Until(renewal.nextAt)
		renewal.mu.Unlock()
		m.mu.Unlock()
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-renewal.ctx.Done():
			case <-renewal.wake:
			case <-timer.C:
			}
			timer.Stop()
			continue
		}

		session, err := m.GetSession(renewal.ctx, sessionID)
		if err != nil || session.ArchivedAt != nil || effectiveSessionBackend(session) != SessionBackendCodexAppServer {
			return
		}
		renewal.mu.Lock()
		now := time.Now()
		renewal.observe(session, now)
		if !renewal.active() || now.Before(renewal.nextAt) || renewal.ctx.Err() != nil {
			renewal.mu.Unlock()
			continue
		}
		attemptCtx, cancel := context.WithTimeout(renewal.ctx, time.Duration(renewal.config.SampleTimeoutSeconds)*time.Second)
		generation := renewal.generation
		renewal.attemptCancel = cancel
		renewal.mu.Unlock()

		usage, scope, category := m.samplePersistedPromptCache(attemptCtx, session)
		cancel()
		now = time.Now()
		if category == "" && renewal.ctx.Err() == nil {
			m.recordPromptCacheSample(renewal.ctx, session, scope.threadID, usage, now)
		}
		m.recordPromptCacheFailure(sessionID, renewal, category)
		renewal.mu.Lock()
		renewal.attemptCancel = nil
		renewal.finishAttempt(generation, category, now)
		renewal.mu.Unlock()
	}
}

func (renewal *promptCacheRenewal) finishAttempt(generation uint64, category string, now time.Time) {
	if generation != renewal.generation {
		return
	}
	interval := renewal.config.IntervalSeconds
	if category == "" {
		renewal.observedAt = now
		renewal.failures = 0
	} else {
		interval = max(interval, renewal.config.FailureBackoffSeconds)
		renewal.failures++
		if renewal.failures >= promptCacheFailureLimit {
			renewal.infinite = false
		}
	}
	renewal.nextAt = now.Add(time.Duration(interval) * time.Second)
	if renewal.remaining > 0 {
		renewal.remaining--
	}
}

func (m *Manager) requestPromptCacheSample(ctx context.Context, client *codexAppServerClient, scope codexTurnScope) (codexSampleUsage, string) {
	requestID := client.nextRequestID()
	startedAt := time.Now()
	response, err := client.requestWithID(ctx, requestID, codexSampleMethod, codexSampleParams{
		ThreadID: scope.threadID, ExpectedTurnID: scope.turnID, Prompt: codexSamplePrompt,
	})
	duration := time.Since(startedAt)
	category := codexSampleError(client, err)
	var usage codexSampleUsage
	if err == nil {
		usage = decodeCodexSampleUsage(response.Result)
	} else if ctx.Err() != nil || isCodexAppServerRequestTimeout(err) {
		cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptCacheCancelTimeout)
		_, _ = client.request(cancelCtx, "thread/sample/cancel", map[string]string{"requestId": requestID})
		cancel()
	}
	m.logger.Info("Codex prompt cache sample",
		zap.String("parent_thread_id", scope.threadID), zap.String("expected_turn_id", scope.turnID),
		zap.Bool("success", category == ""), zap.Duration("rpc_duration", duration),
		zap.Int64p("input_tokens", usage.Input), zap.Int64p("cached_input_tokens", usage.Cached),
		zap.Int64p("output_tokens", usage.Output), zap.String("error_category", category),
	)
	return usage, category
}

func (m *Manager) recordPromptCacheSample(ctx context.Context, parent tables.WebSessionTable, threadID string, usage codexSampleUsage, now time.Time) {
	record := promptCacheSampleRecord{
		Sample:   PromptCacheRenewalSample{ObservedAt: now, Model: parent.Model, InputTokens: usage.Input, CachedInputTokens: usage.Cached, OutputTokens: usage.Output},
		ThreadID: threadID, HistoryEpoch: parent.HistoryEpoch,
	}
	encoded, err := json.Marshal(record)
	if err == nil {
		err = model.GetDB().WithContext(ctx).Model(&tables.WebSessionTable{}).
			Where("id = ? AND native_session_id = ? AND model = ? AND history_epoch = ? AND archived_at IS NULL", parent.ID, record.ThreadID, record.Sample.Model, record.HistoryEpoch).
			UpdateColumn("prompt_cache_sample_json", string(encoded)).Error
	}
	if err != nil && ctx.Err() == nil {
		m.logger.Warn("Failed to save Codex prompt cache sample", zap.String("sessionId", parent.ID), zap.Error(err))
	}
}

func (m *Manager) recordPromptCacheFailure(sessionID string, renewal *promptCacheRenewal, category string) {
	if renewal.ctx.Err() != nil || category == "sample_cancelled" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.promptCacheRenewals[sessionID] != renewal || renewal.ctx.Err() != nil {
		return
	}
	if category == "" {
		delete(m.promptCacheFailures, sessionID)
		return
	}
	if m.promptCacheFailures == nil {
		m.promptCacheFailures = make(map[string]string)
	}
	m.promptCacheFailures[sessionID] = category
}

func codexSampleError(client *codexAppServerClient, err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "sample_cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "sample_timeout"
	}
	select {
	case <-client.closed:
		return "connection_closed"
	default:
	}
	var rpcErr *codexAppServerErr
	if !errors.As(err, &rpcErr) {
		return "rpc_error"
	}
	message := strings.ToLower(rpcErr.Message)
	switch {
	case strings.Contains(message, "experimental") && (strings.Contains(message, "disabled") || strings.Contains(message, "requires") || strings.Contains(message, "not enabled")):
		return "experimental_api_disabled"
	case rpcErr.Code == -32601 || strings.Contains(message, "method not found") || strings.Contains(message, "unknown method") || strings.Contains(message, "unknown variant `thread/sample`"):
		return "method_not_found"
	case isCodexActiveWriterError(err), strings.Contains(message, "must be idle"), strings.Contains(message, "thread is busy"):
		return "parent_busy"
	case strings.Contains(message, "persistent root") || strings.Contains(message, "ephemeral"):
		return "parent_not_root"
	case strings.Contains(message, "latest finished turn") || strings.Contains(message, "sample source changed"):
		return "expected_turn_changed"
	case strings.Contains(message, "requires a loaded source") || strings.Contains(message, "thread not loaded") || strings.Contains(message, "thread not found"):
		return "parent_missing"
	case strings.Contains(message, "sample timed out"):
		return "sample_timeout"
	case strings.Contains(message, "sample canceled"):
		return "sample_cancelled"
	case strings.Contains(message, "sample turn requires client interaction"):
		return "sample_interaction_requested"
	case rpcErr.Code == -32602 || strings.Contains(message, "invalid param") || strings.Contains(message, "unknown field") ||
		strings.Contains(message, "missing field") || strings.Contains(message, "invalid type") ||
		strings.Contains(message, "unsupported") || strings.Contains(message, "requires expectedturnid"):
		return "protocol_incompatible"
	default:
		return "rpc_error"
	}
}

type codexSampleUsage struct {
	Input  *int64
	Cached *int64
	Output *int64
}

func decodeCodexSampleUsage(raw json.RawMessage) codexSampleUsage {
	result := decodeRawObject(raw)
	usage := decodeRawObject(result["usage"])
	if len(usage) == 0 {
		usage = decodeRawObject(decodeRawObject(result["response"])["usage"])
	}
	if len(usage) == 0 {
		usage = result
	}
	input := codexSampleTokenCount(usage, "input_tokens", "inputTokens")
	output := codexSampleTokenCount(usage, "output_tokens", "outputTokens")
	cached := codexSampleTokenCount(usage, "cached_input_tokens", "cachedInputTokens")
	if cached == nil {
		cached = codexSampleTokenCount(decodeRawObject(usage["input_tokens_details"]), "cached_tokens")
	}
	return codexSampleUsage{Input: input, Cached: cached, Output: output}
}

func codexSampleTokenCount(values map[string]any, keys ...string) *int64 {
	for _, key := range keys {
		if number, ok := values[key].(float64); ok && number >= 0 && number < 1<<53 && number == float64(int64(number)) {
			return ptr(int64(number))
		}
	}
	return nil
}
