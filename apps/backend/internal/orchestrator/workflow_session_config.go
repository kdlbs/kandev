package orchestrator

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// sessionConfigOptionSetter is intentionally narrower than the executor's
// agent-manager contract. Older test and plugin implementations can continue
// to run; providers that support ACP config options opt into this seam.
type sessionConfigOptionSetter interface {
	SetSessionConfigOptionBySessionID(context.Context, string, string, string) error
}

type sessionModelConfigurationResultSetter interface {
	SetSessionModelBySessionIDWithResult(context.Context, string, string) (agentruntime.SessionConfigurationResult, error)
}

type sessionConfigOptionConfigurationResultSetter interface {
	SetSessionConfigOptionBySessionIDWithResult(context.Context, string, string, string) (agentruntime.SessionConfigurationResult, error)
}

type sessionConfigurationTarget struct {
	model         string
	configOptions map[string]string
}

func (t sessionConfigurationTarget) isZero() bool {
	return t.model == "" && len(t.configOptions) == 0
}

type resolvedSessionConfiguration struct {
	target        sessionConfigurationTarget
	operation     wfmodels.ConfigureSessionOperation
	appliedManual bool
}

type sessionRuntimeConfigRouteWriter interface {
	UpdateTaskSessionRuntimeConfigIfCurrentRoute(
		context.Context,
		string,
		models.SessionRuntimeConfigOwner,
		func(map[string]interface{}),
	) (bool, error)
}

type sessionModelStateReader interface {
	GetModelStateForSession(string) *agentruntime.CachedModelState
}

func (s *Service) applyWorkflowSessionConfigBeforeLaunch(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) {
	s.applyWorkflowSessionConfig(ctx, taskID, session, step, false)
}

// applyWorkflowSessionConfigOnEnter applies a matching rule to the active
// conversation. It runs after context reset and before the step's auto-start
// prompt.
func (s *Service) applyWorkflowSessionConfigOnEnter(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) {
	s.applyWorkflowSessionConfig(ctx, taskID, session, step, true)
}

func (s *Service) applyWorkflowSessionConfig(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	preferLive bool,
) {
	if session == nil || step == nil || s.repo == nil {
		return
	}
	session = s.latestSession(ctx, session)
	resolved, ok := s.resolveWorkflowSessionConfigTarget(ctx, taskID, session, step)
	if !ok || resolved.target.isZero() {
		return
	}
	owner := sessionRuntimeConfigOwner(session)

	// A launch path has no ready ACP session. Persisting the target is enough;
	// lifecycle initialization consumes it as the runtime layer. On-enter paths
	// prefer the live ACP session, but fall back to the same durable layer when
	// the process is still booting or has been stopped.
	if !preferLive || !s.agentManager.IsAgentReadyForPrompt(ctx, session.ID) {
		s.persistWorkflowSessionConfigBeforeStart(ctx, taskID, session, step, owner, resolved.target)
		return
	}

	failed := s.applyLiveWorkflowSessionConfig(ctx, session, owner, resolved.target)
	if len(failed) > 0 {
		family := sessionAgentFamily(session)
		if family == "" {
			family = "this session"
		}
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
			fmt.Sprintf("Some session settings for %s could not be applied: %s. Failed fields kept their previous values.", family, strings.Join(failed, ", ")))
	}
}

func sessionRuntimeConfigOwner(session *models.TaskSession) models.SessionRuntimeConfigOwner {
	if session == nil {
		return models.SessionRuntimeConfigOwner{}
	}
	return models.SessionRuntimeConfigOwner{
		ExecutionProfileID: session.ExecutionProfileID,
		RouteGeneration:    session.RouteGeneration,
	}
}

// moveSessionConfigTarget returns a one-off move's model and agent options as
// a set operation. It applies to whichever conversation receives the entry
// after profile routing and is a workflow write, never a manual preference.
func (s *Service) moveSessionConfigTarget(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) (resolvedSessionConfiguration, bool) {
	if session.IsPassthrough {
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
			"The one-time model and agent settings were not applied because this agent uses passthrough mode.")
		return resolvedSessionConfiguration{}, false
	}
	return moveOverrideSessionConfiguration(step.EntryOverride()), true
}

// moveOverrideSessionConfiguration is the pure move-override resolver shared
// with move preview.
func moveOverrideSessionConfiguration(override *wfmodels.StepEntryOverride) resolvedSessionConfiguration {
	model, options := normalizeConfiguredSessionSettings(override.Model, override.ConfigOptions)
	return resolvedSessionConfiguration{
		target:    sessionConfigurationTarget{model: model, configOptions: options},
		operation: wfmodels.ConfigureSessionSet,
	}
}

func (s *Service) latestSession(ctx context.Context, session *models.TaskSession) *models.TaskSession {
	if session == nil || s.repo == nil {
		return session
	}
	latest, err := s.repo.GetTaskSession(ctx, session.ID)
	if err == nil && latest != nil {
		return latest
	}
	return session
}

func (s *Service) resolveWorkflowSessionConfigTarget(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
) (resolvedSessionConfiguration, bool) {
	if step.EntryOverride().HasSessionConfig() {
		return s.moveSessionConfigTarget(ctx, taskID, session, step)
	}
	action, ok := configureSessionAction(step)
	if !ok {
		return resolvedSessionConfiguration{}, false
	}
	rules, err := wfmodels.ParseConfigureSessionRules(action)
	if err != nil {
		s.logger.Warn("skipping invalid configure_session action",
			zap.String("task_id", taskID), zap.String("step_id", step.ID), zap.Error(err))
		return resolvedSessionConfiguration{}, false
	}
	if taskID != "" && session.TaskID != "" && taskID != session.TaskID {
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
			"This step's session settings were not applied because the session does not belong to this task.")
		return resolvedSessionConfiguration{}, false
	}
	if session.IsPassthrough {
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
			"This step's ACP session settings were not applied because the active agent uses passthrough mode.")
		return resolvedSessionConfiguration{}, false
	}
	agentName := sessionAgentFamily(session)
	if agentName == "" {
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
			"This step's session settings were not applied because the active agent family is unknown.")
		return resolvedSessionConfiguration{}, false
	}
	selection := s.selectConfigureSessionRule(rules, agentName)
	if selection.rule == nil {
		// A rule for a real but different agent is a deliberate no-op and stays
		// silent. Every other way of not applying a rule is a workflow-authoring
		// problem, and dropping those silently is what let per-step model
		// selection fail unnoticed.
		if selection.warning != "" {
			s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID, selection.warning)
		}
		return resolvedSessionConfiguration{}, false
	}
	if selection.rule.Operation == wfmodels.ConfigureSessionKeep {
		return resolvedSessionConfiguration{}, false
	}
	resolved, ok := resolveConfigureSessionTarget(session, *selection.rule)
	if !ok {
		if !startingConfigCaptureInProgress(session) {
			s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
				"This step's session settings restoration is unavailable because this legacy or incomplete session has no trustworthy starting configuration.")
		}
		return resolvedSessionConfiguration{}, false
	}
	if resolved.operation != wfmodels.ConfigureSessionSet {
		resolved.target = filterUnchangedRestoreTarget(session, resolved.target)
		if resolved.target.isZero() {
			return resolvedSessionConfiguration{}, false
		}
	}
	if resolved.target.isZero() {
		return resolvedSessionConfiguration{}, false
	}
	return resolved, true
}

// resolveConfigureSessionTarget is the pure rule-to-settings resolver shared
// with move preview. It never reads provider state or writes metadata.
func resolveConfigureSessionTarget(
	session *models.TaskSession,
	rule wfmodels.ConfigureSessionRule,
) (resolvedSessionConfiguration, bool) {
	if rule.Operation == wfmodels.ConfigureSessionSet {
		model, options := normalizeConfiguredSessionSettings(rule.Model, rule.ConfigOptions)
		return resolvedSessionConfiguration{
			target:    sessionConfigurationTarget{model: model, configOptions: options},
			operation: wfmodels.ConfigureSessionSet,
		}, true
	}
	if session == nil {
		return resolvedSessionConfiguration{}, false
	}
	if rule.Operation != wfmodels.ConfigureSessionRestoreOriginal &&
		rule.Operation != wfmodels.ConfigureSessionRestoreUserSettings {
		return resolvedSessionConfiguration{}, false
	}
	original, ok := models.LoadOriginalSessionEffectiveConfiguration(session.Metadata)
	if !ok {
		return resolvedSessionConfiguration{}, false
	}
	model, options := normalizeConfiguredSessionSettings(original.Model, original.ConfigOptions)
	resolved := resolvedSessionConfiguration{
		target:    sessionConfigurationTarget{model: model, configOptions: options},
		operation: rule.Operation,
	}
	if rule.Operation != wfmodels.ConfigureSessionRestoreUserSettings {
		return resolved, true
	}
	preferences, _ := models.LoadUserSessionSettings(session.Metadata)
	manualModel, manualOptions := normalizeConfiguredSessionSettings(preferences.Model, preferences.ConfigOptions)
	if manualModel != "" {
		resolved.target.model = manualModel
		resolved.appliedManual = true
	}
	if len(manualOptions) > 0 {
		if resolved.target.configOptions == nil {
			resolved.target.configOptions = make(map[string]string, len(manualOptions))
		}
		for id, value := range manualOptions {
			resolved.target.configOptions[id] = value
		}
		resolved.appliedManual = true
	}
	return resolved, true
}

func startingConfigCaptureInProgress(session *models.TaskSession) bool {
	if session == nil || !models.SessionStartingConfigCapturePending(session.Metadata) {
		return false
	}
	return session.State == models.TaskSessionStateCreated ||
		session.State == models.TaskSessionStateStarting
}

func filterUnchangedRestoreTarget(
	session *models.TaskSession,
	target sessionConfigurationTarget,
) sessionConfigurationTarget {
	effective, _ := models.LoadEffectiveSessionRuntimeConfig(session)
	filtered := sessionConfigurationTarget{}
	modelChanging := target.model != "" && target.model != strings.TrimSpace(effective.Model)
	if modelChanging {
		filtered.model = target.model
	}
	for id, value := range target.configOptions {
		// A model change can reset options to provider defaults. Reapply every
		// required option so the resulting model reaches the target state.
		if !modelChanging {
			if current, ok := effective.ConfigOptions[id]; ok && strings.TrimSpace(current) == value {
				continue
			}
		}
		if filtered.configOptions == nil {
			filtered.configOptions = make(map[string]string)
		}
		filtered.configOptions[id] = value
	}
	return filtered
}

// configureSessionRuleSelection is the outcome of choosing the rule that governs
// a session's agent family. A nil rule with an empty warning is the one silent
// outcome: the step deliberately configures some other agent.
type configureSessionRuleSelection struct {
	rule       *wfmodels.ConfigureSessionRule
	warning    string
	noticeCode string
}

// selectConfigureSessionRule returns the single rule governing the session's
// agent family. Workflow rules are hand-authored and name families the way a
// person writes them ("Claude") while sessions store the canonical agent ID
// ("claude-acp"), so both sides are resolved before comparison.
//
// Resolution makes two authoring mistakes reachable that a raw string comparison
// could not express, and neither may be guessed at: a reference that names more
// than one installed agent, and two textually different rules that turn out to
// name the same family. Both refuse to apply anything and say why, because
// picking one silently is indistinguishable from the defect this resolution
// exists to fix.
//
// Both refusals are scoped to rules that could actually govern this session. A
// step configuring several agents carries rules this session will never match,
// and a mistake in one of those is not a reason to drop the rule that does
// match — that would turn one colliding agent name into per-step model
// selection silently failing for every agent at once.
func (s *Service) selectConfigureSessionRule(
	rules []wfmodels.ConfigureSessionRule,
	agentName string,
) configureSessionRuleSelection {
	return selectConfigureSessionRuleWithResolver(rules, agentName, s.agentFamilyResolver)
}

func selectConfigureSessionRuleWithResolver(
	rules []wfmodels.ConfigureSessionRule,
	agentName string,
	resolver AgentFamilyResolver,
) configureSessionRuleSelection {
	sessionFamily, sessionAmbiguous := resolveSessionAgentFamilyWithResolver(agentName, resolver)
	if sessionAmbiguous {
		return configureSessionRuleSelection{
			warning:    ambiguousAgentFamilyWarning(agentName),
			noticeCode: "ambiguous_session_configuration",
		}
	}

	matched := make([]*wfmodels.ConfigureSessionRule, 0, 1)
	anyKnownFamily := false
	for index := range rules {
		switch classifyRuleAgentFamilyWithResolver(rules[index].AgentName, sessionFamily, resolver) {
		case ruleGovernsSession:
			anyKnownFamily = true
			matched = append(matched, &rules[index])
		case ruleAmbiguousForSession:
			return configureSessionRuleSelection{
				warning:    ambiguousAgentFamilyWarning(rules[index].AgentName),
				noticeCode: "ambiguous_session_configuration",
			}
		case ruleNamesOtherAgents:
			anyKnownFamily = true
		case ruleNamesNothingKnown:
		}
	}

	switch {
	case len(matched) > 1:
		return configureSessionRuleSelection{
			warning:    conflictingRulesWarning(len(matched), sessionFamily),
			noticeCode: "conflicting_session_configuration",
		}
	case len(matched) == 1:
		return configureSessionRuleSelection{rule: matched[0]}
	case !anyKnownFamily:
		return configureSessionRuleSelection{
			warning:    noKnownAgentFamilyWarning,
			noticeCode: "session_configuration_unavailable",
		}
	default:
		return configureSessionRuleSelection{}
	}
}

// ruleAgentFamilyVerdict is how one rule's agent reference relates to the agent
// family of the session being configured.
type ruleAgentFamilyVerdict int

const (
	// ruleNamesNothingKnown: the reference names no agent the registry knows and
	// is not the session's family verbatim either.
	ruleNamesNothingKnown ruleAgentFamilyVerdict = iota
	// ruleGovernsSession: the reference names this session's family.
	ruleGovernsSession
	// ruleNamesOtherAgents: the reference names one or more known agents, none of
	// them this session's family. A deliberate no-op for this step.
	ruleNamesOtherAgents
	// ruleAmbiguousForSession: the reference names several agents and this
	// session's family is one of them, so which agent the author meant decides
	// this session's model and cannot be guessed.
	ruleAmbiguousForSession
)

const noKnownAgentFamilyWarning = "This step's session settings were not applied because its " +
	"configure_session rules name no known agent."

func ambiguousAgentFamilyWarning(name string) string {
	return fmt.Sprintf("This step's session settings were not applied because %q matches more than one "+
		"agent installed here. Name the agent by its exact ID in the workflow rule.", name)
}

func conflictingRulesWarning(count int, family string) string {
	return fmt.Sprintf("This step's session settings were not applied because %d configure_session rules "+
		"target the same agent (%s). Keep one rule per agent.", count, family)
}

// resolveSessionAgentFamily maps the session's stored agent family onto its
// canonical ID, reporting whether the stored value is itself ambiguous. Sessions
// store the canonical ID, so this is normally an exact hit; without a resolver
// wired, or for a value the registry does not know, the trimmed input is
// returned so rule matching degrades to the exact comparison this used to
// perform.
func (s *Service) resolveSessionAgentFamily(name string) (string, bool) {
	return resolveSessionAgentFamilyWithResolver(name, s.agentFamilyResolver)
}

func resolveSessionAgentFamilyWithResolver(name string, resolver AgentFamilyResolver) (string, bool) {
	trimmed := strings.TrimSpace(name)
	if resolver == nil {
		return trimmed, false
	}
	switch candidates := resolver.ResolveFamilyIDs(trimmed); len(candidates) {
	case 0:
		return trimmed, false
	case 1:
		return candidates[0], false
	default:
		return trimmed, true
	}
}

// classifyRuleAgentFamily reports how one rule's agent reference relates to the
// session's already-canonical family. An unrecognized reference falls back to an
// exact comparison, so it can still match an equally unrecognized session family
// the way it did before resolution existed.
func (s *Service) classifyRuleAgentFamily(ruleAgentName, sessionFamily string) ruleAgentFamilyVerdict {
	return classifyRuleAgentFamilyWithResolver(ruleAgentName, sessionFamily, s.agentFamilyResolver)
}

func classifyRuleAgentFamilyWithResolver(
	ruleAgentName, sessionFamily string,
	resolver AgentFamilyResolver,
) ruleAgentFamilyVerdict {
	trimmed := strings.TrimSpace(ruleAgentName)
	if resolver == nil {
		// Nothing is knowable about an agent family without a resolver, so a
		// reference that does not match verbatim is treated as naming some other
		// agent rather than reported to the user as a workflow typo.
		return verbatimRuleVerdict(trimmed, sessionFamily)
	}
	candidates := resolver.ResolveFamilyIDs(trimmed)
	switch {
	case len(candidates) == 0:
		if trimmed == sessionFamily {
			return ruleGovernsSession
		}
		return ruleNamesNothingKnown
	case len(candidates) == 1:
		if candidates[0] == sessionFamily {
			return ruleGovernsSession
		}
		return ruleNamesOtherAgents
	case slices.Contains(candidates, sessionFamily):
		return ruleAmbiguousForSession
	default:
		return ruleNamesOtherAgents
	}
}

func verbatimRuleVerdict(trimmed, sessionFamily string) ruleAgentFamilyVerdict {
	if trimmed == sessionFamily {
		return ruleGovernsSession
	}
	return ruleNamesOtherAgents
}

func (s *Service) persistWorkflowSessionConfigBeforeStart(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	step *wfmodels.WorkflowStep,
	owner models.SessionRuntimeConfigOwner,
	target sessionConfigurationTarget,
) {
	if err := s.persistWorkflowSessionConfigOverride(ctx, session.ID, owner, target); err != nil {
		s.warnWorkflowSessionConfig(ctx, taskID, session.ID, step.ID,
			"The requested session settings could not be saved for the next agent start.")
	}
}

func (s *Service) applyLiveWorkflowSessionConfig(
	ctx context.Context,
	session *models.TaskSession,
	owner models.SessionRuntimeConfigOwner,
	target sessionConfigurationTarget,
) []string {
	failed := make([]string, 0)
	applied := sessionConfigurationTarget{configOptions: make(map[string]string)}
	if target.model != "" {
		if confirmed, err := s.applyLiveWorkflowSessionModel(ctx, session.ID, target.model); err != nil || !confirmed {
			failed = append(failed, sessionModelConfigKey)
		} else {
			applied.model = target.model
		}
	}
	state := liveWorkflowSessionModelState(s.agentManager, session.ID)
	if target.model != "" && applied.model == target.model && state != nil &&
		state.CurrentModelID != "" && state.CurrentModelID != target.model {
		// The provider has not published the new model's option catalog yet.
		// Do not reject options against the previous model's catalog.
		state = nil
	}
	for _, configID := range sortedSessionConfigOptionKeys(target.configOptions) {
		value := target.configOptions[configID]
		if stateOptionCatalogKnown(state) && !workflowOptionAdvertised(state, configID) {
			failed = append(failed, configID)
			continue
		}
		confirmed, err := s.applyLiveWorkflowSessionConfigOption(ctx, session.ID, configID, value)
		if err != nil || !confirmed {
			failed = append(failed, configID)
			continue
		}
		applied.configOptions[configID] = value
	}
	if applied.model != "" || len(applied.configOptions) > 0 {
		if err := s.persistWorkflowSessionConfigOverride(ctx, session.ID, owner, applied); err != nil {
			failed = append(failed, "settings persistence (applied values may not survive restart)")
		}
	}
	return failed
}

func (s *Service) applyLiveWorkflowSessionModel(
	ctx context.Context,
	sessionID, modelID string,
) (bool, error) {
	if setter, ok := s.agentManager.(sessionModelConfigurationResultSetter); ok {
		result, err := setter.SetSessionModelBySessionIDWithResult(ctx, sessionID, modelID)
		if err != nil {
			return false, err
		}
		return confirmationResult(result, modelID), nil
	}
	if err := s.agentManager.SetSessionModelBySessionID(ctx, sessionID, modelID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) applyLiveWorkflowSessionConfigOption(
	ctx context.Context,
	sessionID, configID, value string,
) (bool, error) {
	if setter, ok := s.agentManager.(sessionConfigOptionConfigurationResultSetter); ok {
		result, err := setter.SetSessionConfigOptionBySessionIDWithResult(ctx, sessionID, configID, value)
		if err != nil {
			return false, err
		}
		return confirmationResult(result, value), nil
	}
	setter, ok := s.agentManager.(sessionConfigOptionSetter)
	if !ok {
		return false, nil
	}
	if err := setter.SetSessionConfigOptionBySessionID(ctx, sessionID, configID, value); err != nil {
		return false, err
	}
	return true, nil
}

func confirmationResult(result agentruntime.SessionConfigurationResult, requested string) bool {
	return result.Confirmed && result.Effective == requested
}

func liveWorkflowSessionModelState(manager interface{}, sessionID string) *agentruntime.CachedModelState {
	reader, ok := manager.(sessionModelStateReader)
	if !ok {
		return nil
	}
	return reader.GetModelStateForSession(sessionID)
}

func stateOptionCatalogKnown(state *agentruntime.CachedModelState) bool {
	return state != nil && !state.ConfigOptionsDisplayOnly &&
		(len(state.ConfigOptions) > 0 || state.ConfigOptionsSettled)
}

func workflowOptionAdvertised(state *agentruntime.CachedModelState, configID string) bool {
	if state == nil {
		return true
	}
	for _, option := range state.ConfigOptions {
		if option.ID != configID {
			continue
		}
		if strings.EqualFold(option.Category, sessionModelConfigKey) ||
			strings.EqualFold(option.Category, sessionModeConfigKey) ||
			strings.EqualFold(option.ID, sessionModelConfigKey) ||
			strings.EqualFold(option.ID, sessionModeConfigKey) {
			return false
		}
		return option.Type == "" || strings.EqualFold(option.Type, "select")
	}
	return false
}

func sortedSessionConfigOptionKeys(options map[string]string) []string {
	keys := make([]string, 0, len(options))
	for key := range options {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func configureSessionAction(step *wfmodels.WorkflowStep) (wfmodels.OnEnterAction, bool) {
	for _, action := range step.Events.OnEnter {
		if action.Type == wfmodels.OnEnterConfigureSession {
			return action, true
		}
	}
	return wfmodels.OnEnterAction{}, false
}

func sessionAgentFamily(session *models.TaskSession) string {
	if session == nil || session.AgentProfileSnapshot == nil {
		return ""
	}
	return strings.TrimSpace(stringFromAny(session.AgentProfileSnapshot["agent_name"]))
}

func normalizeConfiguredSessionSettings(
	model string,
	options map[string]string,
) (string, map[string]string) {
	model = strings.TrimSpace(model)
	if len(options) == 0 {
		return model, nil
	}
	clean := make(map[string]string, len(options))
	for rawKey, rawValue := range options {
		key := strings.TrimSpace(rawKey)
		value := strings.TrimSpace(rawValue)
		if key == "" || value == "" || key == sessionModeConfigKey {
			continue
		}
		if key == sessionModelConfigKey {
			if model == "" {
				model = value
			}
			continue
		}
		clean[key] = value
	}
	if len(clean) == 0 {
		return model, nil
	}
	return model, clean
}

func (s *Service) persistWorkflowSessionConfigOverride(
	ctx context.Context,
	sessionID string,
	owner models.SessionRuntimeConfigOwner,
	target sessionConfigurationTarget,
) error {
	if s.repo == nil {
		return fmt.Errorf("session repository is unavailable")
	}
	writer, ok := s.repo.(sessionRuntimeConfigRouteWriter)
	if !ok {
		return fmt.Errorf("session repository does not support route-guarded runtime configuration updates")
	}
	changed, err := writer.UpdateTaskSessionRuntimeConfigIfCurrentRoute(
		ctx, sessionID, owner, func(metadata map[string]interface{}) {
			overrides, _ := models.LoadSessionRuntimeConfigOverrides(metadata)
			if target.model != "" {
				overrides.Model = target.model
				delete(overrides.ConfigOptions, sessionModelConfigKey)
			}
			if len(target.configOptions) > 0 {
				if overrides.ConfigOptions == nil {
					overrides.ConfigOptions = make(map[string]string, len(target.configOptions))
				}
				for key, value := range target.configOptions {
					if key == "" || value == "" || key == sessionModelConfigKey ||
						key == sessionModeConfigKey {
						continue
					}
					overrides.ConfigOptions[key] = value
				}
			}
			if overrides.IsZero() {
				delete(metadata, models.SessionMetaKeyRuntimeConfigOverrides)
				return
			}
			metadata[models.SessionMetaKeyRuntimeConfigOverrides] = overrides
		},
	)
	if err != nil {
		return err
	}
	if !changed {
		return fmt.Errorf("session route changed while applying workflow session settings")
	}
	return nil
}

// originalTaskSession returns the immutable task-initial session. The marker
// is authoritative; the timestamp fallback is deliberately conservative for
// sessions created before the marker existed.
func (s *Service) originalTaskSession(ctx context.Context, taskID string) (*models.TaskSession, error) {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task, taskErr := s.repo.GetTask(ctx, taskID); taskErr == nil && task != nil {
		if snapshot, ok := models.LoadWorkflowInitialSessionSnapshot(task.Metadata); ok {
			for _, candidate := range sessions {
				if candidate != nil && candidate.ID == snapshot.SessionID {
					return candidate, nil
				}
			}
			return nil, nil
		}
	}
	if original, resolved := markedOriginalTaskSession(sessions); resolved {
		return original, nil
	}
	original := legacyOriginalTaskSession(sessions)
	if original != nil {
		if writer, ok := s.repo.(interface {
			SetTaskMetadataKeyIfAbsent(context.Context, string, string, interface{}) (bool, error)
		}); ok {
			_, _ = writer.SetTaskMetadataKeyIfAbsent(ctx, taskID, models.MetaKeyWorkflowInitialSession, models.WorkflowInitialSessionSnapshot{
				SessionID:      original.ID,
				AgentProfileID: original.AgentProfileID,
			})
		}
	}
	return original, nil
}

func markedOriginalTaskSession(sessions []*models.TaskSession) (*models.TaskSession, bool) {
	marked := make([]*models.TaskSession, 0, 1)
	for _, candidate := range sessions {
		if candidate != nil && models.IsOriginalTaskSession(candidate.Metadata) {
			marked = append(marked, candidate)
		}
	}
	if len(marked) == 1 {
		return marked[0], true
	}
	if len(marked) > 1 {
		return nil, true
	}
	return nil, false
}

func legacyOriginalTaskSession(sessions []*models.TaskSession) *models.TaskSession {
	legacy := make([]*models.TaskSession, 0, len(sessions))
	for _, candidate := range sessions {
		if candidate == nil || candidate.Metadata[models.SessionMetaKeyCreatedBy] == models.SessionCreatedByWorkflowSwitch {
			continue
		}
		legacy = append(legacy, candidate)
	}
	if len(legacy) == 0 {
		return nil
	}
	sort.SliceStable(legacy, func(i, j int) bool {
		left, right := legacy[i].StartedAt, legacy[j].StartedAt
		if left.Equal(right) {
			return legacy[i].ID < legacy[j].ID
		}
		if left.IsZero() {
			return false
		}
		if right.IsZero() {
			return true
		}
		return left.Before(right)
	})
	if len(legacy) > 1 && legacy[0].StartedAt.Equal(legacy[1].StartedAt) {
		return nil
	}
	return legacy[0]
}

func (s *Service) warnWorkflowSessionConfig(ctx context.Context, taskID, sessionID, stepID, content string) {
	s.logger.Warn("workflow session configuration warning",
		zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.String("step_id", stepID), zap.String("message", content))
	if s.messageCreator == nil {
		return
	}
	metadata := map[string]interface{}{
		"variant":                 "warning",
		"workflow_session_config": true,
		"workflow_step_id":        stepID,
	}
	if err := s.messageCreator.CreateSessionMessage(
		ctx, taskID, content, sessionID, string(v1.MessageTypeStatus), s.getActiveTurnID(sessionID), metadata, false,
	); err != nil {
		s.logger.Warn("failed to persist workflow session configuration warning",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
	}
}

func stringFromAny(value interface{}) string {
	valueString, _ := value.(string)
	return valueString
}
