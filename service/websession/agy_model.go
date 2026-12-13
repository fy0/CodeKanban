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

type agyACPModelsPayload struct {
	CurrentModelID string        `json:"currentModelId"`
	Available      []agyACPModel `json:"availableModels"`
}

func agyModelsPayload(raw json.RawMessage) agyACPModelsPayload {
	var result struct {
		Models agyACPModelsPayload `json:"models"`
	}
	_ = json.Unmarshal(raw, &result)
	return result.Models
}

func agyAvailableModels(raw json.RawMessage) []agyACPModel {
	return agyModelsPayload(raw).Available
}

func splitAgyModelVariant(modelID string) (string, ReasoningEffort) {
	trimmed := strings.TrimSpace(modelID)
	for _, candidate := range agyReasoningEfforts {
		if prefix, ok := strings.CutSuffix(trimmed, "-"+string(candidate)); ok && prefix != "" {
			return prefix, candidate
		}
	}
	return trimmed, ReasoningEffortDefault
}

func parseAgySessionCatalog(raw json.RawMessage) ([]AgyModelInfo, string, ReasoningEffort) {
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
	configOptions := parseACPConfigOptions(raw)
	modelOption := findACPConfigOption(configOptions, "model")
	if modelOption != nil {
		for _, option := range modelOption.Options {
			if option.Value != "" {
				add(option.Value, option.Name, option.Description)
			}
		}
	}
	payload := agyModelsPayload(raw)
	for _, variant := range payload.Available {
		if variant.ID == "" {
			continue
		}
		base, effort := variant.ID, ReasoningEffortDefault
		if _, exact := indices[base]; modelOption == nil || !exact {
			base, effort = splitAgyModelVariant(variant.ID)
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

	defaultModel := ""
	defaultEffort := ReasoningEffortDefault
	if modelOption != nil {
		defaultModel = strings.TrimSpace(modelOption.CurrentValue)
	}
	if thoughtOption := findACPConfigOption(configOptions, "thought_level"); thoughtOption != nil {
		if value := strings.TrimSpace(thoughtOption.CurrentValue); value != "" {
			defaultEffort = normalizeReasoningEffort(ReasoningEffort(value))
		}
	}
	if currentModelID := strings.TrimSpace(payload.CurrentModelID); currentModelID != "" {
		base, effort := currentModelID, ReasoningEffortDefault
		if _, exact := indices[base]; !exact {
			base, effort = splitAgyModelVariant(currentModelID)
		}
		if defaultModel == "" {
			defaultModel = base
		}
		if defaultEffort == ReasoningEffortDefault && effort != ReasoningEffortDefault {
			defaultEffort = effort
		}
	}
	if defaultModel != "" {
		if index, ok := indices[defaultModel]; ok {
			entry := &models[index]
			if !entry.EffortAdjustable {
				defaultEffort = ReasoningEffortDefault
			} else if defaultEffort != ReasoningEffortDefault && slices.Contains(entry.SupportedReasoningEfforts, defaultEffort) {
				entry.DefaultReasoningEffort = defaultEffort
			} else if defaultEffort == ReasoningEffortDefault {
				defaultEffort = entry.DefaultReasoningEffort
			}
		}
	}
	return models, defaultModel, defaultEffort
}

func parseAgySessionModels(raw json.RawMessage) []AgyModelInfo {
	models, _, _ := parseAgySessionCatalog(raw)
	return models
}

func (m *Manager) agyAuthRequiredCatalog(apiKeyMode bool) agyModelCatalog {
	catalog := agyModelCatalog{
		models:       []AgyModelInfo{},
		authRequired: true,
	}
	if !apiKeyMode {
		if path, conflict := detectAgyAPIKeyAuthStateConflict(m.cfg.AgyPath); conflict {
			catalog.authIssue = agyAuthIssueAPIKeyStateConflict
			catalog.authStatePath = path
		}
	}
	return catalog
}

func (m *Manager) probeAgyModelCatalog() (agyModelCatalog, error) {
	catalog := agyModelCatalog{models: []AgyModelInfo{}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cwd := os.TempDir()
	client, apiKeyMode, err := m.startAgyACP(ctx, cwd)
	if err != nil {
		if isAgyAuthError(err) {
			return m.agyAuthRequiredCatalog(apiKeyMode), nil
		}
		return catalog, err
	}
	defer client.close()
	discard := func(message acpMessage) { rejectDetachedAgyRequest(client, message) }
	result, err := client.requestDrainingEvents(ctx, "session/new", agySessionParams(cwd, ""), discard)
	if isAgyAuthError(err) {
		return m.agyAuthRequiredCatalog(apiKeyMode), nil
	}
	if err != nil {
		return catalog, err
	}
	sessionID, err := agyCreatedSessionID(result)
	if err != nil {
		return catalog, err
	}
	catalog.models, catalog.defaultModel, catalog.defaultReasoningEffort = parseAgySessionCatalog(result)
	client.closeSession(ctx, sessionID)
	return catalog, nil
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
