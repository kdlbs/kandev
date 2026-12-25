package orchestrator

import (
	"context"
	"sort"
	"strings"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const launchSettingsUnavailableKey = "launch_settings_unavailable"

type unavailableLaunchSettingReport struct {
	ID                string
	Name              string
	Value             string
	CurrentValue      string
	CurrentChoiceName string
}

func unavailableLaunchSettings(raw any) ([]unavailableLaunchSettingReport, bool) {
	data, ok := raw.(map[string]any)
	if !ok || data == nil {
		return nil, false
	}
	rawSettings, exists := data[launchSettingsUnavailableKey]
	if !exists {
		return nil, false
	}
	settings := make([]unavailableLaunchSettingReport, 0)
	appendRaw := func(rawSetting any) {
		setting, ok := rawSetting.(map[string]any)
		if !ok {
			return
		}
		id, _ := setting["id"].(string)
		value, _ := setting["value"].(string)
		if strings.TrimSpace(id) == "" || value == "" {
			return
		}
		entry := unavailableLaunchSettingReport{ID: id, Value: value}
		entry.Name, _ = setting["name"].(string)
		entry.CurrentValue, _ = setting["current_value"].(string)
		entry.CurrentChoiceName, _ = setting["current_choice_name"].(string)
		settings = append(settings, entry)
	}
	switch values := rawSettings.(type) {
	case []map[string]any:
		for _, setting := range values {
			appendRaw(setting)
		}
	case []any:
		for _, setting := range values {
			appendRaw(setting)
		}
	}
	sort.Slice(settings, func(i, j int) bool { return settings[i].ID < settings[j].ID })
	return settings, true
}

func (s *Service) handleUnavailableLaunchSettingsEvent(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
	settings []unavailableLaunchSettingReport,
) {
	if payload == nil || payload.Data == nil || payload.Data.SessionSettingsPolicy == streams.SessionSettingsPolicyProviderRestored ||
		s.repo == nil || payload.SessionID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil {
		s.logger.Warn("failed to load session for unavailable launch settings",
			zap.String("session_id", payload.SessionID), zap.Error(err))
		return
	}
	if payload.TaskID != "" && session.TaskID != "" && payload.TaskID != session.TaskID {
		return
	}
	writer, ok := s.repo.(sessionRuntimeConfigRouteWriter)
	if !ok {
		s.logger.Warn("session repository cannot compare-and-delete unavailable launch settings",
			zap.String("session_id", payload.SessionID))
		return
	}
	owner := sessionRuntimeConfigOwner(session)
	removed := make([]unavailableLaunchSettingReport, 0, len(settings))
	updated, err := writer.UpdateTaskSessionRuntimeConfigIfCurrentRoute(
		context.WithoutCancel(ctx), payload.SessionID, owner, func(metadata map[string]interface{}) {
			for _, setting := range settings {
				removedAny := false
				if config, exists := models.LoadSessionRuntimeConfigOverrides(metadata); exists &&
					removeUnavailableOption(&config, setting.ID, setting.Value) {
					removedAny = true
					if config.IsZero() {
						delete(metadata, models.SessionMetaKeyRuntimeConfigOverrides)
					} else {
						metadata[models.SessionMetaKeyRuntimeConfigOverrides] = config
					}
				}
				if config, exists := models.LoadUserSessionSettings(metadata); exists &&
					removeUnavailableOption(&config, setting.ID, setting.Value) {
					removedAny = true
					if config.IsZero() {
						delete(metadata, models.SessionMetaKeyUserSessionSettings)
					} else {
						metadata[models.SessionMetaKeyUserSessionSettings] = config
					}
				}
				if config, exists := models.LoadStartingConfigSeed(metadata); exists &&
					removeUnavailableOption(&config, setting.ID, setting.Value) {
					removedAny = true
					if config.IsZero() {
						delete(metadata, models.SessionMetaKeyStartingConfigSeed)
					} else {
						metadata[models.SessionMetaKeyStartingConfigSeed] = config
					}
				}
				if removedAny {
					removed = append(removed, setting)
				}
			}
		},
	)
	if err != nil {
		s.logger.Warn("failed to remove unavailable launch settings",
			zap.String("session_id", payload.SessionID), zap.Error(err))
		return
	}
	if !updated || len(removed) == 0 {
		return
	}
	refreshed, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || refreshed == nil {
		s.logger.Warn("failed to refresh session after removing unavailable launch settings",
			zap.String("session_id", payload.SessionID), zap.Error(err))
		return
	}
	s.publishTaskSessionStateChanged(
		ctx, refreshed.TaskID, refreshed.ID, refreshed.State, refreshed.State,
		refreshed.ErrorMessage, &refreshed.UpdatedAt, refreshed,
	)
	if s.messageCreator == nil {
		return
	}
	if err := s.messageCreator.CreateSessionMessage(
		ctx, refreshed.TaskID, "A saved session setting is no longer available.", refreshed.ID, string(v1.MessageTypeStatus),
		s.getActiveTurnID(refreshed.ID), unavailableLaunchSettingsMessageMetadata(removed), false,
	); err != nil {
		s.logger.Warn("failed to persist unavailable launch settings notice",
			zap.String("task_id", refreshed.TaskID), zap.String("session_id", refreshed.ID), zap.Error(err))
	}
}

func removeUnavailableOption(config *models.SessionRuntimeConfig, id, expected string) bool {
	if config == nil || config.ConfigOptions[id] != expected {
		return false
	}
	delete(config.ConfigOptions, id)
	return true
}

func unavailableLaunchSettingsMessageMetadata(settings []unavailableLaunchSettingReport) map[string]interface{} {
	options := make([]map[string]interface{}, 0, len(settings))
	for _, setting := range settings {
		option := map[string]interface{}{"id": setting.ID, "value": setting.Value}
		if setting.Name != "" {
			option["name"] = setting.Name
		}
		if setting.CurrentValue != "" {
			option["current_value"] = setting.CurrentValue
		}
		if setting.CurrentChoiceName != "" {
			option["current_choice_name"] = setting.CurrentChoiceName
		}
		options = append(options, option)
	}
	return map[string]interface{}{
		"variant": "notice",
		"kind":    launchSettingsUnavailableKey,
		"options": options,
	}
}
