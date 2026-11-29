package websession

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	"code-kanban/model/tables"
)

type AgyModelInfo struct {
	Model                     string            `json:"model"`
	DisplayName               string            `json:"displayName"`
	Description               string            `json:"description"`
	DefaultReasoningEffort    ReasoningEffort   `json:"defaultReasoningEffort"`
	SupportedReasoningEfforts []ReasoningEffort `json:"supportedReasoningEfforts"`
	EffortAdjustable          bool              `json:"effortAdjustable"`
	MaxContextTokens          int64             `json:"maxContextTokens"`
	SupportsImages            bool              `json:"supportsImages"`
}

var agyReasoningEfforts = []ReasoningEffort{
	ReasoningEffortNone, ReasoningEffortMinimal, ReasoningEffortLow, ReasoningEffortMedium,
	ReasoningEffortHigh, ReasoningEffortXHigh, ReasoningEffortMax,
}

type agyACPModel struct {
	ID               string `json:"modelId"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	MaxContextTokens int64  `json:"maxContextTokens"`
}

func agyAvailableModels(raw json.RawMessage) []agyACPModel {
	var result struct {
		Models struct {
			Available []agyACPModel `json:"availableModels"`
		} `json:"models"`
	}
	_ = json.Unmarshal(raw, &result)
	return result.Models.Available
}

func parseAgySessionModels(raw json.RawMessage) []AgyModelInfo {
	models := make([]AgyModelInfo, 0)
	indices := make(map[string]int)
	add := func(id, name, description string) int {
		if index, ok := indices[id]; ok {
			return index
		}
		index := len(models)
		indices[id] = index
		models = append(models, AgyModelInfo{Model: id, DisplayName: firstNonEmpty(name, id), Description: description,
			DefaultReasoningEffort: ReasoningEffortDefault, SupportedReasoningEfforts: []ReasoningEffort{}, SupportsImages: true})
		return index
	}
	modelOption := findACPConfigOption(parseACPConfigOptions(raw), "model")
	if modelOption != nil {
		for _, option := range modelOption.Options {
			if option.Value != "" {
				add(option.Value, option.Name, option.Description)
			}
		}
	}
	for _, variant := range agyAvailableModels(raw) {
		if variant.ID == "" {
			continue
		}
		base, effort := variant.ID, ReasoningEffortDefault
		if _, exact := indices[base]; modelOption == nil || !exact {
			for _, candidate := range agyReasoningEfforts {
				if prefix, ok := strings.CutSuffix(variant.ID, "-"+string(candidate)); ok {
					base, effort = prefix, candidate
					break
				}
			}
		}
		index, ok := indices[base]
		if !ok {
			if modelOption != nil {
				continue
			}
			name := variant.Name
			if effort != ReasoningEffortDefault && variant.ID == name {
				name = base
			}
			index = add(base, name, variant.Description)
		}
		entry := &models[index]
		if variant.MaxContextTokens > entry.MaxContextTokens {
			entry.MaxContextTokens = variant.MaxContextTokens
		}
		entry.Description = firstNonEmpty(entry.Description, variant.Description)
		if effort != ReasoningEffortDefault && !slices.Contains(entry.SupportedReasoningEfforts, effort) {
			entry.SupportedReasoningEfforts = append(entry.SupportedReasoningEfforts, effort)
		}
	}
	for index := range models {
		entry := &models[index]
		efforts := entry.SupportedReasoningEfforts
		if len(efforts) == 0 {
			continue
		}
		slices.SortFunc(efforts, func(left, right ReasoningEffort) int {
			return slices.Index(agyReasoningEfforts, left) - slices.Index(agyReasoningEfforts, right)
		})
		entry.EffortAdjustable = true
		entry.DefaultReasoningEffort = efforts[0]
		if slices.Contains(efforts, ReasoningEffortMedium) {
			entry.DefaultReasoningEffort = ReasoningEffortMedium
		}
	}
	return models
}

func (m *Manager) probeAgyModelCatalog() ([]AgyModelInfo, bool, error) {
	models := []AgyModelInfo{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cwd := os.TempDir()
	client, _, err := m.startAgyACP(ctx, cwd)
	if err != nil {
		if isAgyAuthError(err) {
			return models, true, nil
		}
		return models, false, err
	}
	defer client.close()
	discard := func(message acpMessage) { rejectDetachedAgyRequest(client, message) }
	result, err := client.requestDrainingEvents(ctx, "session/new", agySessionParams(cwd, ""), discard)
	if isAgyAuthError(err) {
		return models, true, nil
	}
	if err != nil {
		return models, false, err
	}
	sessionID, err := agyCreatedSessionID(result)
	if err != nil {
		return models, false, err
	}
	models = parseAgySessionModels(result)
	client.closeSession(ctx, sessionID)
	return models, false, nil
}

func applyAgySessionModel(ctx context.Context, client *acpClient, session tables.WebSessionTable, nativeSessionID string, sessionResult json.RawMessage) error {
	options := parseACPConfigOptions(sessionResult)
	effort := normalizeReasoningEffort(ReasoningEffort(session.ReasoningEffort))
	model := strings.TrimSpace(session.Model)
	setOption := func(id, value string) (json.RawMessage, error) {
		return client.request(ctx, "session/set_config_option", map[string]any{
			"sessionId": nativeSessionID, "configId": id, "value": value,
		})
	}
	if model != "" {
		if option := findACPConfigOption(options, "model"); option != nil {
			result, err := setOption(option.ID, model)
			if err != nil {
				return err
			}
			options = parseACPConfigOptions(result)
		} else if len(options) == 0 {
			available := agyAvailableModels(sessionResult)
			if !slices.ContainsFunc(available, func(variant agyACPModel) bool { return variant.ID == model }) {
				for _, entry := range parseAgySessionModels(sessionResult) {
					if entry.Model == model && entry.EffortAdjustable {
						selected := entry.DefaultReasoningEffort
						if slices.Contains(entry.SupportedReasoningEfforts, effort) {
							selected = effort
						}
						model += "-" + string(selected)
						break
					}
				}
			}
			_, err := client.request(ctx, "session/set_model", map[string]any{"sessionId": nativeSessionID, "modelId": model})
			return err
		}
	}
	if effort != ReasoningEffortDefault {
		if option := findACPConfigOption(options, "thought_level"); option != nil {
			for _, choice := range option.Options {
				if choice.Value == string(effort) {
					_, err := setOption(option.ID, choice.Value)
					return err
				}
			}
		}
	}
	return nil
}
