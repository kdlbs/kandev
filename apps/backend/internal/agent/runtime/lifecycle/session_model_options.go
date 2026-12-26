package lifecycle

import (
	"context"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
)

type startupModelSelection struct {
	model, appliedModel string
	handled             bool
	decision            ModelSelectionDecision
	err                 error
	configuration       streams.ConfigurationResult
	beforeSelection     *streams.SessionModelState
	previousGeneration  uint64
}

type startupModelApplier struct {
	client *agentctl.Client
	result streams.ConfigurationResult
}

func (a *startupModelApplier) SetModel(ctx context.Context, model string) error {
	var err error
	a.result, err = a.client.SetModelWithResult(ctx, model)
	return err
}

func (s *startupModelSelection) captureModelBeforeSelection(client *agentctl.Client, sessionID string) {
	latest, verified := client.GetSessionModelEvidence()
	if latest != nil && latest.SessionID == sessionID {
		s.beforeSelection = latest
	}
	for _, state := range []*streams.SessionModelState{latest, verified} {
		if state != nil && state.SessionID == sessionID {
			s.previousGeneration = max(s.previousGeneration, state.SessionSettingsGeneration)
		}
	}
}

func startupModelCatalog(ctx context.Context, execution *AgentExecution, sessionID string, selection startupModelSelection) *CachedModelState {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return nil
	}
	// Profile writes invalidate current values for the runtime layer only.
	catalog := waitForStartupModelCatalog(ctx, sessionID, selection, client.GetSessionModelEvidence)
	return cloneCachedModelState(catalog)
}

func waitForStartupModelCatalog(
	ctx context.Context,
	sessionID string,
	selection startupModelSelection,
	readEvidence func() (*streams.SessionModelState, *streams.SessionModelState),
) *CachedModelState {
	modelID := selection.decision.EffectiveModel
	result := selection.configuration
	if result.Confirmed && result.Effective != "" {
		modelID = result.Effective
	}
	latest, verified := readEvidence()
	if result.Confirmed && matchesStartupCatalog(result.ModelState, latest, sessionID, modelID, selection.previousGeneration) &&
		(verified == nil || verified.SessionSettingsGeneration <= result.ModelState.SessionSettingsGeneration) {
		return startupCatalogFromReport(result.ModelState)
	}
	switched := selection.switchedModel(modelID)
	if switched && modelID == "" {
		return nil
	}

	wait, cancel := context.WithTimeout(ctx, freshSessionModelStateWait)
	defer cancel()
	ticker := time.NewTicker(freshSessionModelStatePoll)
	defer ticker.Stop()
	for {
		if !switched {
			if catalog := startupCatalogWithoutSwitch(latest, verified, selection.beforeSelection, sessionID, modelID); catalog != nil {
				return catalog
			}
		} else if matchesStartupCatalog(verified, latest, sessionID, modelID, selection.previousGeneration) {
			return startupCatalogFromReport(verified)
		}
		select {
		case <-wait.Done():
			return nil
		case <-ticker.C:
		}
		latest, verified = readEvidence()
	}
}

func (s startupModelSelection) switchedModel(modelID string) bool {
	return s.decision.SetModelCalled && s.decision.Outcome != ModelSelectionOutcomeProviderDefault &&
		(modelID == "" || s.beforeSelection == nil || modelID != s.beforeSelection.CurrentModelID)
}

func startupCatalogWithoutSwitch(latest, verified, setup *streams.SessionModelState, sessionID, modelID string) *CachedModelState {
	if matchesStartupCatalog(verified, latest, sessionID, modelID, 0) {
		return startupCatalogFromReport(verified)
	}
	if latest != nil && latest.ConfigOptionsDisplayOnly && setup != nil &&
		latest.SessionID == setup.SessionID && latest.CurrentModelID == setup.CurrentModelID &&
		(verified == nil || verified.SessionSettingsGeneration <= setup.SessionSettingsGeneration) {
		latest = setup
	}
	return startupCatalogFromLegacySetup(latest, sessionID, modelID)
}

func startupCatalogFromLegacySetup(state *streams.SessionModelState, sessionID, modelID string) *CachedModelState {
	if state == nil || state.SessionID != sessionID || state.ConfigOptionsDisplayOnly ||
		state.HasConfigOptionEvidence() || (modelID != "" && state.CurrentModelID != modelID) ||
		(len(state.ConfigOptions) == 0 && !state.ConfigOptionsSettled) {
		return nil
	}
	return cachedModelStateFromStream(state)
}

func matchesStartupCatalog(report, latest *streams.SessionModelState, sessionID, modelID string, afterGeneration uint64) bool {
	if !report.HasConfigOptionEvidence() || report.SessionID != sessionID ||
		report.SessionSettingsGeneration <= afterGeneration || report.CurrentModelID == "" ||
		(modelID != "" && report.CurrentModelID != modelID) {
		return false
	}
	if latest == nil || latest.SessionSettingsGeneration < report.SessionSettingsGeneration {
		return true
	}
	return latest.SessionID == sessionID && latest.CurrentModelID == report.CurrentModelID &&
		(latest.SessionSettingsGeneration == report.SessionSettingsGeneration || latest.ConfigOptionsDisplayOnly)
}

func startupCatalogFromReport(report *streams.SessionModelState) *CachedModelState {
	catalog := cachedModelStateFromStream(report)
	if !report.ConfigOptionsComplete {
		catalog.ConfigOptions = streams.ConfigOptionsForIDs(report.ConfigOptions, report.VerifiedConfigOptionIDs)
	}
	return catalog
}

func verifiedStartupOptions(options map[string]string, state *CachedModelState) map[string]string {
	if _, known := capturedRuntimeConfigOptionCatalog(state); !known {
		return nil
	}
	return sanitizeRuntimeConfigOptionsWithCatalog(options, state)
}

// Only a unique advertised option can establish an equivalent saved value.
func startupOptionValue(catalog *CachedModelState, agentID, id, value string) (requested string, matched bool) {
	option, found := uniqueConfigOption(catalog, id)
	if !found {
		return value, false
	}
	codexSpeed := agentID == acpcompat.CodexAgentID && id == "fast-mode"
	if option.Type == "boolean" {
		if codexSpeed && value == codexFast {
			value = boolStringTrue
		}
		return startupBooleanValue(value, option.CurrentValue)
	}
	if codexSpeed && isCodexSpeedSelect(option) {
		switch value {
		case boolStringOn, boolStringTrue, codexFast:
			return codexFast, option.CurrentValue == codexFast
		case boolStringFalse, boolStringOff:
			return boolStringOff, option.CurrentValue == boolStringOff
		}
	}
	if choice, ok := onOffSelectValue(option, value); ok {
		return choice, option.CurrentValue == choice
	}
	return value, false
}

func uniqueConfigOption(catalog *CachedModelState, id string) (*streams.ConfigOption, bool) {
	if catalog == nil {
		return nil, false
	}
	var option *streams.ConfigOption
	for i := range catalog.ConfigOptions {
		if catalog.ConfigOptions[i].ID != id {
			continue
		}
		if option != nil {
			return nil, false
		}
		option = &catalog.ConfigOptions[i]
	}
	return option, option != nil
}

func restoreRuntimeConfigOptionValue(catalog *CachedModelState, id, value string) string {
	return restoreRuntimeConfigOptionValueForAgent("", catalog, id, value)
}

func restoreRuntimeConfigOptionValueForAgent(agentID string, catalog *CachedModelState, id, value string) string {
	resolved, _, _, _ := launchSettingAvailability(agentID, catalog, id, value)
	return resolved
}

type runtimeConfigRestoreCatalog struct {
	filter       *CachedModelState
	typeEvidence *CachedModelState
}

func restoreSessionRuntimeConfigCatalog(
	execution *AgentExecution,
	client *agentctl.Client,
	sessionID, expectedModel string,
) runtimeConfigRestoreCatalog {
	var state *CachedModelState
	if execution != nil {
		state = execution.GetModelState()
	}
	var latest, verified *streams.SessionModelState
	if client != nil {
		latest, verified = client.GetSessionModelEvidence()
	}
	return restoreSessionRuntimeConfigCatalogFromEvidence(state, latest, verified, sessionID, expectedModel)
}

func restoreSessionRuntimeConfigCatalogAfterModelSelection(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	sessionID, effectiveModel string,
	selection startupModelSelection,
) runtimeConfigRestoreCatalog {
	catalog := restoreSessionRuntimeConfigCatalog(execution, client, sessionID, effectiveModel)
	if client == nil || !selection.decision.SetModelCalled {
		return catalog
	}
	if selection.configuration.Confirmed && selection.configuration.Effective != "" &&
		selection.configuration.Effective != effectiveModel {
		return runtimeConfigRestoreCatalog{}
	}
	switched := selection.switchedModel(effectiveModel)
	if !switched && (!selection.configuration.Confirmed || selection.configuration.ModelState == nil) {
		return catalog
	}
	modelCatalog := waitForStartupModelCatalog(ctx, sessionID, selection, client.GetSessionModelEvidence)
	if modelCatalog != nil {
		if catalog.filter == nil {
			catalog.filter = modelCatalog
		}
		catalog.typeEvidence = modelCatalog
		return catalog
	}
	if switched {
		catalog.typeEvidence = nil
	}
	return catalog
}

func restoreSessionRuntimeConfigCatalogFromEvidence(
	state *CachedModelState,
	latest, verified *streams.SessionModelState,
	sessionID, expectedModel string,
) runtimeConfigRestoreCatalog {
	effectiveModel := expectedModel
	if effectiveModel == "" {
		effectiveModel = runtimeConfigRestoreModel(state, latest, sessionID)
	}
	if latest == nil || latest.SessionID != sessionID {
		return cachedSessionRuntimeConfigRestoreCatalog(state, verified, latest, sessionID, effectiveModel)
	}
	if latest.CurrentModelID != effectiveModel {
		return runtimeConfigRestoreCatalog{}
	}
	if latest.ConfigOptionsDisplayOnly {
		catalog := runtimeConfigRestoreCatalog{filter: cachedModelStateFromStream(latest)}
		catalog.typeEvidence = verifiedCurrentSessionRuntimeConfigCatalog(
			verified, latest, sessionID, effectiveModel,
		)
		return catalog
	}
	if latest.HasConfigOptionEvidence() {
		catalog := startupCatalogFromReport(latest)
		return runtimeConfigRestoreCatalog{filter: catalog, typeEvidence: catalog}
	}
	if effectiveModel == "" || state == nil || state.CurrentModelID != effectiveModel ||
		state.SessionSettingsGeneration < latest.SessionSettingsGeneration {
		return runtimeConfigRestoreCatalog{}
	}
	return runtimeConfigRestoreCatalog{
		filter:       state,
		typeEvidence: cachedRuntimeConfigTypeEvidence(state, verified, latest, sessionID, effectiveModel),
	}
}

func cachedSessionRuntimeConfigRestoreCatalog(
	state *CachedModelState,
	verified, latest *streams.SessionModelState,
	sessionID, effectiveModel string,
) runtimeConfigRestoreCatalog {
	if effectiveModel == "" || state == nil || state.CurrentModelID != effectiveModel {
		return runtimeConfigRestoreCatalog{}
	}
	return runtimeConfigRestoreCatalog{
		filter:       state,
		typeEvidence: cachedRuntimeConfigTypeEvidence(state, verified, latest, sessionID, effectiveModel),
	}
}

func cachedRuntimeConfigTypeEvidence(
	state *CachedModelState,
	verified, latest *streams.SessionModelState,
	sessionID, effectiveModel string,
) *CachedModelState {
	if state == nil || !state.ConfigOptionsDisplayOnly {
		return state
	}
	return verifiedCurrentSessionRuntimeConfigCatalog(verified, latest, sessionID, effectiveModel)
}

func verifiedCurrentSessionRuntimeConfigCatalog(
	verified, latest *streams.SessionModelState,
	sessionID, effectiveModel string,
) *CachedModelState {
	if verified == nil || verified.SessionID != sessionID ||
		verified.CurrentModelID != effectiveModel || !verified.HasConfigOptionEvidence() {
		return nil
	}
	if latest != nil && latest.SessionID == sessionID &&
		latest.CurrentModelID == effectiveModel &&
		verified.SessionSettingsGeneration > latest.SessionSettingsGeneration {
		return nil
	}
	return startupCatalogFromReport(verified)
}

func runtimeConfigRestoreModel(
	state *CachedModelState,
	latest *streams.SessionModelState,
	sessionID string,
) string {
	if latest != nil && latest.SessionID == sessionID {
		return latest.CurrentModelID
	}
	if state != nil {
		return state.CurrentModelID
	}
	return ""
}

const (
	configOptionTypeSelect = "select"
	codexFast              = "fast"
)

func isCodexSpeedSelect(option *streams.ConfigOption) bool {
	if option.Type != configOptionTypeSelect || option.Category != "speed" || len(option.Options) != 2 {
		return false
	}
	first, second := option.Options[0].Value, option.Options[1].Value
	return (first == boolStringOff && second == codexFast) || (first == codexFast && second == boolStringOff)
}

// onOffSelectValue maps a canonical boolean to a select whose only choices are
// on and off. Any other choice set keeps its literal values.
func onOffSelectValue(option *streams.ConfigOption, value string) (string, bool) {
	if option.Type != configOptionTypeSelect || len(option.Options) != 2 {
		return "", false
	}
	first, second := option.Options[0].Value, option.Options[1].Value
	if (first != boolStringOn || second != boolStringOff) && (first != boolStringOff || second != boolStringOn) {
		return "", false
	}
	switch value {
	case boolStringTrue:
		return boolStringOn, true
	case boolStringFalse:
		return boolStringOff, true
	default:
		return "", false
	}
}

func startupBooleanValue(value, current string) (string, bool) {
	switch value {
	case boolStringOn, boolStringTrue:
		return boolStringTrue, current == boolStringTrue
	case boolStringOff, boolStringFalse:
		return boolStringFalse, current == boolStringFalse
	default:
		return value, false
	}
}
