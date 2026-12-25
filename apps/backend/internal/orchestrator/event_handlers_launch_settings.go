package orchestrator

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const launchSettingsUnavailableKey = "launch_settings_unavailable"

const (
	launchSettingsBooleanTrue  = "true"
	launchSettingsBooleanFalse = "false"
)

type unavailableLaunchSettingReport struct {
	ID                string
	Name              string
	Value             string
	CurrentValue      string
	CurrentChoiceName string
}

type unavailableLaunchSettingsPendingNotice struct {
	MessageID string                           `json:"message_id"`
	Settings  []unavailableLaunchSettingReport `json:"settings"`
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
	session := s.unavailableLaunchSettingsSession(ctx, payload)
	if session == nil {
		return
	}
	writer, ok := s.repo.(sessionRuntimeConfigRouteWriter)
	if !ok {
		s.logger.Warn("session repository cannot compare-and-delete unavailable launch settings",
			zap.String("session_id", payload.SessionID))
		return
	}
	owner := sessionRuntimeConfigOwner(session)
	var pendingNotices []unavailableLaunchSettingsPendingNotice
	var removed bool
	var pendingMarkerValid bool
	updated, err := writer.UpdateTaskSessionRuntimeConfigIfCurrentRoute(
		context.WithoutCancel(ctx), payload.SessionID, owner, func(metadata map[string]interface{}) {
			pendingNotices, removed, pendingMarkerValid = recordUnavailableLaunchSettingsEvent(
				session, metadata, payload, settings,
			)
		},
	)
	if err != nil {
		s.logger.Warn("failed to remove unavailable launch settings",
			zap.String("session_id", payload.SessionID), zap.Error(err))
		return
	}
	if !updated {
		return
	}
	if !pendingMarkerValid {
		s.logger.Warn("failed to decode pending unavailable launch settings notice",
			zap.String("session_id", payload.SessionID))
		return
	}
	s.persistUnavailableLaunchSettingsNotices(ctx, session, writer, pendingNotices)
	if removed {
		refreshed, err := s.repo.GetTaskSession(context.WithoutCancel(ctx), payload.SessionID)
		if err != nil || refreshed == nil {
			s.logger.Warn("failed to refresh session after removing unavailable launch settings",
				zap.String("session_id", payload.SessionID), zap.Error(err))
			return
		}
		s.publishTaskSessionStateChanged(
			ctx, refreshed.TaskID, refreshed.ID, refreshed.State, refreshed.State,
			refreshed.ErrorMessage, &refreshed.UpdatedAt, refreshed,
		)
	}
}

func (s *Service) unavailableLaunchSettingsSession(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
) *models.TaskSession {
	if payload == nil || payload.Data == nil || s.repo == nil || payload.SessionID == "" {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil {
		s.logger.Warn("failed to load session for unavailable launch settings",
			zap.String("session_id", payload.SessionID), zap.Error(err))
		return nil
	}
	if payload.TaskID == "" || session.TaskID == "" || payload.TaskID == session.TaskID {
		return session
	}
	return nil
}

func recordUnavailableLaunchSettingsEvent(
	session *models.TaskSession,
	metadata map[string]interface{},
	payload *agentruntime.AgentStreamEventPayload,
	settings []unavailableLaunchSettingReport,
) ([]unavailableLaunchSettingsPendingNotice, bool, bool) {
	notices, valid := loadUnavailableLaunchSettingsPendingNotices(
		metadata[models.SessionMetaKeyUnavailableLaunchSettingsPending],
	)
	if !valid {
		return nil, false, false
	}
	removed := false
	if payload.Data.SessionSettingsPolicy != streams.SessionSettingsPolicyProviderRestored &&
		len(settings) > 0 {
		currentSettings := make([]unavailableLaunchSettingReport, 0, len(settings))
		for _, setting := range settings {
			if !unavailableLaunchSettingsEventIsStale(session, metadata, payload, setting) {
				currentSettings = append(currentSettings, setting)
			}
		}
		removedSettings := removeUnavailableLaunchSettings(metadata, currentSettings)
		if len(removedSettings) > 0 {
			removed = true
			messageID := unavailableLaunchSettingsNoticeMessageID(payload, removedSettings)
			if !hasUnavailableLaunchSettingsNotice(notices, messageID) {
				notices = append(notices, unavailableLaunchSettingsPendingNotice{
					MessageID: messageID,
					Settings:  removedSettings,
				})
			}
		}
	}
	if len(notices) == 0 {
		delete(metadata, models.SessionMetaKeyUnavailableLaunchSettingsPending)
	} else {
		metadata[models.SessionMetaKeyUnavailableLaunchSettingsPending] = notices
	}
	return notices, removed, true
}

func (s *Service) retryPendingUnavailableLaunchSettingsNotices(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
) {
	if s.repo == nil || payload == nil || payload.SessionID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil {
		return
	}
	pending, valid := loadUnavailableLaunchSettingsPendingNotices(
		session.Metadata[models.SessionMetaKeyUnavailableLaunchSettingsPending],
	)
	if !valid || len(pending) == 0 {
		return
	}
	writer, ok := s.repo.(sessionRuntimeConfigRouteWriter)
	if !ok {
		return
	}
	s.persistUnavailableLaunchSettingsNotices(ctx, session, writer, pending)
}

func (s *Service) persistUnavailableLaunchSettingsNotices(
	ctx context.Context,
	session *models.TaskSession,
	writer sessionRuntimeConfigRouteWriter,
	notices []unavailableLaunchSettingsPendingNotice,
) {
	if s.messageCreator == nil || session == nil {
		return
	}
	for _, notice := range notices {
		if err := s.messageCreator.CreateSessionMessageIdempotent(
			context.WithoutCancel(ctx), notice.MessageID, session.TaskID,
			"A saved session setting is no longer available.", session.ID, string(v1.MessageTypeStatus),
			s.getActiveTurnID(session.ID), unavailableLaunchSettingsMessageMetadata(notice.Settings), false,
		); err != nil {
			s.logger.Warn("failed to persist unavailable launch settings notice",
				zap.String("task_id", session.TaskID), zap.String("session_id", session.ID), zap.Error(err))
			continue
		}
		cleared, err := writer.UpdateTaskSessionRuntimeConfigIfCurrentRoute(
			context.WithoutCancel(ctx), session.ID, sessionRuntimeConfigOwner(session), func(metadata map[string]interface{}) {
				current, valid := loadUnavailableLaunchSettingsPendingNotices(
					metadata[models.SessionMetaKeyUnavailableLaunchSettingsPending],
				)
				if !valid {
					return
				}
				remaining := current[:0]
				for _, item := range current {
					if item.MessageID != notice.MessageID {
						remaining = append(remaining, item)
					}
				}
				if len(remaining) == 0 {
					delete(metadata, models.SessionMetaKeyUnavailableLaunchSettingsPending)
					return
				}
				metadata[models.SessionMetaKeyUnavailableLaunchSettingsPending] = remaining
			},
		)
		if err != nil || !cleared {
			s.logger.Warn("failed to clear persisted unavailable launch settings notice",
				zap.String("task_id", session.TaskID), zap.String("session_id", session.ID), zap.Error(err))
		}
	}
}

func removeUnavailableLaunchSettings(
	metadata map[string]interface{},
	settings []unavailableLaunchSettingReport,
) []unavailableLaunchSettingReport {
	removed := make([]unavailableLaunchSettingReport, 0, len(settings))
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
	return removed
}

func unavailableLaunchSettingsEventIsStale(
	session *models.TaskSession,
	metadata map[string]interface{},
	payload *agentruntime.AgentStreamEventPayload,
	setting unavailableLaunchSettingReport,
) bool {
	if session == nil || payload == nil || payload.Data == nil {
		return true
	}
	if payload.ExecutionProfileID != "" && session.ExecutionProfileID != "" &&
		payload.ExecutionProfileID != session.ExecutionProfileID {
		return true
	}
	snapshot, ok := agentruntime.LoadSessionModelsSnapshot(metadata[models.SessionMetaKeyACPModelState])
	if !ok {
		return false
	}
	identity := sessionSettingsEventIdentity{
		AttemptID: payload.AttemptID, ExecutionID: payload.ExecutionID,
		ExecutionProfileID: payload.ExecutionProfileID,
		SourceGeneration:   payload.SessionSettingsSourceGeneration,
		SettingsGeneration: payload.Data.SessionSettingsGeneration,
	}
	return unavailableLaunchSettingsSnapshotEventIsStale(snapshot, session, payload, identity, setting)
}

func unavailableLaunchSettingsSnapshotEventIsStale(
	snapshot agentruntime.SessionModelsSnapshot,
	session *models.TaskSession,
	payload *agentruntime.AgentStreamEventPayload,
	identity sessionSettingsEventIdentity,
	setting unavailableLaunchSettingReport,
) bool {
	sourceStale, sameSource := sessionSettingsSourceEventIsStale(snapshot, session.AgentExecutionID, identity)
	if sourceStale {
		return true
	}
	if !sameSource {
		return false
	}
	if payload.Data.CurrentModelID != "" && snapshot.CurrentModelID != "" &&
		payload.Data.CurrentModelID != snapshot.CurrentModelID {
		return true
	}
	if snapshot.SettingsAttemptID != identity.AttemptID || identity.SettingsGeneration == 0 {
		return false
	}
	return identity.SettingsGeneration < snapshot.CurrentModelGeneration &&
		!sessionSnapshotConfirmsSettingUnavailable(snapshot, setting)
}

func sessionSnapshotConfirmsSettingUnavailable(
	snapshot agentruntime.SessionModelsSnapshot,
	setting unavailableLaunchSettingReport,
) bool {
	var match *streams.ConfigOption
	for i := range snapshot.ConfigOptions {
		if snapshot.ConfigOptions[i].ID != setting.ID {
			continue
		}
		if match != nil {
			return false
		}
		match = &snapshot.ConfigOptions[i]
	}
	if match == nil {
		return false
	}

	value := strings.TrimSpace(setting.Value)
	if value == "" {
		return false
	}
	switch match.Type {
	case "select":
		if strings.TrimSpace(match.CurrentValue) == value || len(match.Options) == 0 {
			return false
		}
		for _, option := range match.Options {
			if option.Value == value {
				return false
			}
		}
		return true
	case "boolean":
		switch value {
		case launchSettingsBooleanTrue, launchSettingsBooleanFalse, "on", "off":
			return false
		default:
			return true
		}
	default:
		return false
	}
}

func loadUnavailableLaunchSettingsPendingNotices(raw any) ([]unavailableLaunchSettingsPendingNotice, bool) {
	if raw == nil {
		return nil, true
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, false
	}
	var notices []unavailableLaunchSettingsPendingNotice
	if err := json.Unmarshal(data, &notices); err != nil {
		return nil, false
	}
	return notices, true
}

func hasUnavailableLaunchSettingsNotice(
	notices []unavailableLaunchSettingsPendingNotice,
	messageID string,
) bool {
	for _, notice := range notices {
		if notice.MessageID == messageID {
			return true
		}
	}
	return false
}

func unavailableLaunchSettingsNoticeMessageID(
	payload *agentruntime.AgentStreamEventPayload,
	settings []unavailableLaunchSettingReport,
) string {
	identity := struct {
		SessionID          string
		ExecutionID        string
		AttemptID          string
		SourceGeneration   uint64
		SettingsGeneration uint64
		CurrentModelID     string
		Settings           []unavailableLaunchSettingReport
	}{
		SessionID: payload.SessionID, ExecutionID: payload.ExecutionID,
		AttemptID: payload.AttemptID, SourceGeneration: payload.SessionSettingsSourceGeneration,
		SettingsGeneration: payload.Data.SessionSettingsGeneration,
		CurrentModelID:     payload.Data.CurrentModelID, Settings: settings,
	}
	encoded, _ := json.Marshal(identity)
	return uuid.NewSHA1(uuid.NameSpaceOID, encoded).String()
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
