package acpv2

import (
	"strings"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type configurationCommandTracker struct {
	session          wire.SessionID
	promptGeneration uint64
	configID         string
	requestedID      string
	requested        string
	baseline         string
	configGeneration uint64
	observed         map[string]string
}

func (a *Adapter) beginConfigChange() {
	a.mu.Lock()
	a.configGeneration++
	a.mu.Unlock()
}

func (a *Adapter) configurationCommandForPromptLocked(
	session wire.SessionID, message string, generation uint64, eligible bool,
) *configurationCommandTracker {
	if !eligible || session == "" || session != a.session {
		return nil
	}
	parts := strings.Fields(message)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "/model") {
		return nil
	}
	model := optionForCategory(a.settings, modelOptionCategory)
	if model.ID == "" {
		return nil
	}
	requestedID := parts[1]
	requested, found := "", false
	for _, choice := range model.Options {
		if choice.Value == requestedID {
			requested, found = strings.TrimSpace(choice.Name), true
			break
		}
	}
	if !found {
		return nil
	}
	if requested == "" {
		requested = requestedID
	}
	return &configurationCommandTracker{
		session: session, promptGeneration: generation,
		configID: model.ID, requestedID: requestedID, requested: requested,
		baseline: model.CurrentValue, configGeneration: a.configGeneration,
		observed: make(map[string]string),
	}
}

func (a *Adapter) observeConfigurationCommandOptionsLocked(options []streams.ConfigOption) {
	turn := a.turn
	if turn == nil || turn.configurationCommand == nil {
		return
	}
	tracker := turn.configurationCommand
	if tracker.session != a.session || tracker.promptGeneration != turn.generation {
		return
	}
	for _, option := range options {
		if option.ID != tracker.configID || option.CurrentValue == "" {
			continue
		}
		display := option.CurrentValue
		for _, choice := range option.Options {
			if choice.Value == option.CurrentValue && strings.TrimSpace(choice.Name) != "" {
				display = choice.Name
				break
			}
		}
		tracker.observed[option.CurrentValue] = display
	}
}

func (a *Adapter) configurationCommandResult(
	turn *promptTurn, session wire.SessionID,
) *streams.ConfigurationCommandResult {
	if turn == nil || turn.configurationCommand == nil ||
		a.session != session || session != turn.session {
		return nil
	}
	tracker := turn.configurationCommand
	if tracker.session != session || tracker.promptGeneration != turn.generation {
		return nil
	}
	result := &streams.ConfigurationCommandResult{
		Status: "unconfirmed", ConfigID: tracker.configID, Requested: tracker.requested,
	}
	if len(tracker.observed) != 1 {
		return result
	}
	for effectiveID, effectiveName := range tracker.observed {
		result.Effective = effectiveName
		if tracker.configGeneration == 0 || tracker.configGeneration != a.configGeneration ||
			effectiveID == tracker.baseline || effectiveID != tracker.requestedID {
			return result
		}
		result.Confirmed = true
		result.Status = "applied"
	}
	return result
}
