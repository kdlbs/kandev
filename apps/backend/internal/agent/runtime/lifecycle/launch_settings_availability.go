package lifecycle

import (
	"sort"
	"strings"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func savedLaunchSettingValueForReport(raw, replayed string) (string, bool) {
	if strings.TrimSpace(raw) != replayed {
		return "", false
	}
	return raw, true
}

type unavailableLaunchSetting struct {
	ID                string
	Name              string
	Value             string
	CurrentValue      string
	CurrentChoiceName string
}

func launchSettingAvailability(
	agentID string,
	catalog *CachedModelState,
	id, value string,
) (resolved string, matched, unavailable bool, option *streams.ConfigOption) {
	resolved, matched = startupOptionValue(catalog, agentID, id, value)
	option, found := uniqueConfigOption(catalog, id)
	if !found {
		return resolved, matched, false, nil
	}
	switch option.Type {
	case configOptionTypeSelect:
		if len(option.Options) == 0 {
			return resolved, matched, false, option
		}
		for i := range option.Options {
			if option.Options[i].Value == resolved {
				return resolved, matched, false, option
			}
		}
		return resolved, matched, true, option
	case "boolean":
		return resolved, matched, resolved != boolStringTrue && resolved != boolStringFalse, option
	default:
		return resolved, matched, false, option
	}
}

func unavailableLaunchSettingFromOption(id, value string, option *streams.ConfigOption) unavailableLaunchSetting {
	entry := unavailableLaunchSetting{ID: id, Value: value}
	if option == nil {
		return entry
	}
	entry.Name = option.Name
	entry.CurrentValue = option.CurrentValue
	for i := range option.Options {
		if option.Options[i].Value == option.CurrentValue {
			entry.CurrentChoiceName = option.Options[i].Name
			break
		}
	}
	return entry
}

func unavailableLaunchSettingPayloads(settings []unavailableLaunchSetting) []map[string]any {
	if len(settings) == 0 {
		return nil
	}
	payloads := make([]map[string]any, 0, len(settings))
	for _, setting := range settings {
		payload := map[string]any{
			"id":    setting.ID,
			"value": setting.Value,
		}
		if setting.Name != "" {
			payload["name"] = setting.Name
		}
		if setting.CurrentValue != "" {
			payload["current_value"] = setting.CurrentValue
		}
		if setting.CurrentChoiceName != "" {
			payload["current_choice_name"] = setting.CurrentChoiceName
		}
		payloads = append(payloads, payload)
	}
	return payloads
}

func mergeUnavailableLaunchSettings(groups ...[]unavailableLaunchSetting) []unavailableLaunchSetting {
	byID := make(map[string]unavailableLaunchSetting)
	for _, group := range groups {
		for _, setting := range group {
			if _, exists := byID[setting.ID]; !exists {
				byID[setting.ID] = setting
			}
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	settings := make([]unavailableLaunchSetting, 0, len(ids))
	for _, id := range ids {
		settings = append(settings, byID[id])
	}
	return settings
}

func unavailableLaunchSettingsAllowedForModel(decision ModelSelectionDecision) bool {
	if decision.RequestedModel == "" {
		return true
	}
	return decision.Outcome == ModelSelectionOutcomeApplied && decision.EffectiveModel == decision.RequestedModel
}

func (sm *SessionManager) publishUnavailableLaunchSettingsEvent(
	execution *AgentExecution,
	acpSessionID string,
	settings []unavailableLaunchSetting,
	availabilityState *CachedModelState,
) {
	if sm.eventPublisher == nil || len(settings) == 0 {
		return
	}
	event := agentctl.AgentEvent{
		Type:      streams.EventTypeSessionModels,
		SessionID: acpSessionID,
		Data: map[string]any{
			"launch_settings_unavailable": unavailableLaunchSettingPayloads(settings),
		},
	}
	if availabilityState != nil {
		event.CurrentModelID = availabilityState.CurrentModelID
		event.SessionSettingsGeneration = availabilityState.SessionSettingsGeneration
	}
	if err := sm.eventPublisher.PublishAgentStreamEvent(execution, event); err != nil {
		sm.logger.Warn("failed to publish unavailable launch settings",
			zap.String("session_id", acpSessionID), zap.Error(err))
	}
}
