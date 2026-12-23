package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	claudeShellProviderID        = "claude-acp"
	claudeShellDiscoverySnapshot = "snapshot"
)

// backgroundWorkloadAliasRepository atomically reconciles a retained duplicate
// workload into its canonical launch identity. It is optional so focused
// observer fakes keep their existing store contract.
type backgroundWorkloadAliasRepository interface {
	ReconcileBackgroundWorkloadAlias(
		ctx context.Context,
		target *models.BackgroundWorkload,
		sourceID string,
		expectedTargetRevision *int64,
		expectedSourceRevision int64,
	) (*models.BackgroundWorkload, error)
}

func claudeShellPairEvidence(
	launch, provider *models.BackgroundWorkload,
	allowMissingProviderSource bool,
) bool {
	if !claudeShellPairBaseEvidence(launch, provider) {
		return false
	}
	if !claudeShellPairSourceMatches(launch, provider, allowMissingProviderSource) {
		return false
	}
	if !claudeShellRowsShareNativeSession(launch, provider) ||
		!claudeShellPairOptionalFieldsMatch(launch, provider) {
		return false
	}
	return claudeShellPairOriginMatches(launch, provider)
}

func claudeShellPairBaseEvidence(
	launch, provider *models.BackgroundWorkload,
) bool {
	if launch == nil || provider == nil {
		return false
	}
	if launch.SourceProvenance == models.BackgroundWorkProvenanceObserved ||
		provider.SourceProvenance == models.BackgroundWorkProvenanceObserved {
		return false
	}
	if launch.Kind != string(streams.WorkloadKindShell) ||
		provider.Kind != string(streams.WorkloadKindShell) {
		return false
	}
	return launch.SourceCallID != "" && launch.ID == launch.SourceCallID &&
		provider.ID != launch.ID
}

func claudeShellPairSourceMatches(
	launch, provider *models.BackgroundWorkload,
	allowMissingProviderSource bool,
) bool {
	if provider.SourceCallID == launch.SourceCallID {
		return true
	}
	if allowMissingProviderSource && provider.SourceCallID == "" {
		return true
	}
	return claudeShellTerminalFallbackSource(provider.ID, provider.SourceCallID)
}

func claudeShellPairOptionalFieldsMatch(
	launch, provider *models.BackgroundWorkload,
) bool {
	if launch.SourceMessageID != "" && provider.SourceMessageID != "" &&
		launch.SourceMessageID != provider.SourceMessageID {
		return false
	}
	return launch.ParentWorkID == nil || provider.ParentWorkID == nil ||
		*launch.ParentWorkID == *provider.ParentWorkID
}

func claudeShellPairOriginMatches(launch, provider *models.BackgroundWorkload) bool {
	if claudeShellPairExactVerified(launch, provider) {
		return true
	}
	return launch.OriginTurnID != "" && launch.OriginTurnID == provider.OriginTurnID
}

// claudeShellPairExactVerified identifies the exact Claude shell pair written
// after the terminal binding was proven. Its launch owns the origin turn even
// when a retained terminal row has an empty or different origin.
func claudeShellPairExactVerified(launch, provider *models.BackgroundWorkload) bool {
	if launch == nil || provider == nil ||
		launch.SourceProvenance != models.BackgroundWorkProvenanceClaudeVerified ||
		provider.SourceProvenance != models.BackgroundWorkProvenanceClaudeVerified {
		return false
	}
	if launch.ID == "" || launch.ID != launch.SourceCallID || provider.SourceCallID != launch.ID {
		return false
	}
	if launch.SessionID != "" && provider.SessionID != "" &&
		launch.SessionID != provider.SessionID {
		return false
	}
	if launch.TaskID != "" && provider.TaskID != "" && launch.TaskID != provider.TaskID {
		return false
	}
	return claudeShellTerminalMatchesCall(launch.ID, provider.ID) &&
		claudeShellRowsShareNativeSession(launch, provider)
}

func claudeShellRowsShareNativeSession(launch, provider *models.BackgroundWorkload) bool {
	launchNative, launchEntity, launchOK := backgroundWorkEntityIdentity(launch.ID)
	providerNative, providerEntity, providerOK := backgroundWorkEntityIdentity(provider.ID)
	if !launchOK || !providerOK || launchNative == "" || launchNative != providerNative {
		return false
	}
	if strings.HasPrefix(launchEntity, "shell:") || !validClaudeShellEntity(providerEntity) {
		return false
	}
	for _, source := range []string{launch.SourceCallID, provider.SourceCallID} {
		if source == "" {
			continue
		}
		sourceNative, _, ok := backgroundWorkEntityIdentity(source)
		if !ok || sourceNative != launchNative {
			return false
		}
	}
	return true
}

func validClaudeShellEntity(entity string) bool {
	terminal, ok := strings.CutPrefix(entity, "shell:")
	return ok && strings.TrimSpace(terminal) != ""
}

func claudeShellLegacyRepairable(
	launch, provider *models.BackgroundWorkload,
) bool {
	if launch == nil || provider == nil ||
		launch.SourceProvenance != models.BackgroundWorkProvenanceLegacy ||
		provider.SourceProvenance != models.BackgroundWorkProvenanceLegacy ||
		provider.SourceCallID != launch.SourceCallID {
		return false
	}
	if !claudeShellLegacyCapabilityAttribution(launch, provider) {
		return false
	}
	return claudeShellPairEvidence(launch, provider, false)
}

// claudeShellLegacyCapabilityAttribution accepts either the verified streaming
// bridge split or the production inspection-to-snapshot split whose provider
// terminal entity names the exact launch call.
func claudeShellLegacyCapabilityAttribution(
	launch, provider *models.BackgroundWorkload,
) bool {
	launchCaps, launchOK := streams.DecodeWorkloadCapabilities(launch.Capabilities)
	providerCaps, providerOK := streams.DecodeWorkloadCapabilities(provider.Capabilities)
	if !launchOK || !providerOK {
		return false
	}
	if claudeShellStreamingCapabilityAttribution(launchCaps, providerCaps) {
		return true
	}
	return claudeShellTerminalMatchesLaunchCall(launch, provider) &&
		claudeShellProductionCapabilityAttribution(launchCaps, providerCaps)
}

func claudeShellStreamingCapabilityAttribution(
	launchCaps, providerCaps streams.WorkloadCapabilities,
) bool {
	if launchCaps.Discovery != claudeShellDiscoverySnapshot ||
		providerCaps.Discovery != claudeShellDiscoverySnapshot ||
		!launchCaps.Transcript || !providerCaps.Transcript ||
		launchCaps.Output != streams.WorkloadOutputNone || providerCaps.Output != "stream" {
		return false
	}
	stop, ok := launchCaps.Actions[streams.WorkloadActionStop]
	return ok && stop.Supported && stop.Available
}

func claudeShellProductionCapabilityAttribution(
	launchCaps, providerCaps streams.WorkloadCapabilities,
) bool {
	return launchCaps.Discovery == "events_only" &&
		launchCaps.Output == streams.WorkloadOutputNone &&
		!launchCaps.Transcript &&
		providerCaps.Discovery == claudeShellDiscoverySnapshot &&
		providerCaps.Output == claudeShellDiscoverySnapshot &&
		providerCaps.Transcript
}

func claudeShellTerminalMatchesLaunchCall(launch, provider *models.BackgroundWorkload) bool {
	if launch == nil || provider == nil {
		return false
	}
	return claudeShellTerminalMatchesCall(launch.ID, provider.ID)
}

func claudeShellTerminalMatchesCall(callID, workID string) bool {
	callNative, callEntity, callOK := backgroundWorkEntityIdentity(callID)
	workNative, workEntity, workOK := backgroundWorkEntityIdentity(workID)
	if !callOK || !workOK || callNative == "" || callNative != workNative ||
		callEntity == "" || strings.HasPrefix(callEntity, "shell:") {
		return false
	}
	terminal, ok := strings.CutPrefix(workEntity, "shell:")
	return ok && terminal == callEntity
}

func mergeClaudeShellWorkloadModels(
	launch, provider *models.BackgroundWorkload,
	now time.Time,
) *models.BackgroundWorkload {
	merged := *launch
	if merged.SourceProvenance == models.BackgroundWorkProvenanceLegacy {
		// An exact repaired Claude legacy pair becomes verified so a delayed
		// verified replay is idempotent and readback can never select it again.
		merged.SourceProvenance = models.BackgroundWorkProvenanceClaudeVerified
	}
	if merged.SourceMessageID == "" {
		merged.SourceMessageID = provider.SourceMessageID
	}
	if merged.ParentWorkID == nil {
		merged.ParentWorkID = provider.ParentWorkID
	}
	if merged.Command == "" {
		merged.Command = provider.Command
	}
	if merged.Title == "" || claudeShellPlaceholderTitle(merged.Title) {
		switch {
		case provider.Title != "" && !claudeShellPlaceholderTitle(provider.Title):
			merged.Title = provider.Title
		case merged.Title == "":
			merged.Title = provider.Title
		}
	}
	if claudeShellPlaceholderTitle(merged.Title) && merged.Command != "" {
		merged.Title = merged.Command
	}
	if merged.SourceCallID == "" {
		merged.SourceCallID = provider.SourceCallID
	}
	applyMergedShellOutput(&merged, launch, provider)
	merged.Capabilities = mergeClaudeShellCapabilities(launch.Capabilities, provider.Capabilities)
	merged.StartedAt = earlierBackgroundTime(launch.StartedAt, provider.StartedAt)
	applyMergedShellState(&merged, launch, provider)
	merged.Revision = max(launch.Revision, provider.Revision) + 1
	merged.UpdatedAt = now
	return &merged
}

func applyMergedShellOutput(
	target, launch, provider *models.BackgroundWorkload,
) {
	if provider.Output != "" {
		target.Output = provider.Output
		target.OutputTruncated = provider.OutputTruncated
		target.OutputOffset = provider.OutputOffset
		return
	}
	if launch.Output != "" || provider.Output == "" {
		target.Output = launch.Output
		target.OutputTruncated = launch.OutputTruncated
		target.OutputOffset = launch.OutputOffset
	}
}

func mergeClaudeShellCapabilities(launchEncoded, providerEncoded string) string {
	launchCaps, launchOK := streams.DecodeWorkloadCapabilities(launchEncoded)
	providerCaps, providerOK := streams.DecodeWorkloadCapabilities(providerEncoded)
	if !launchOK {
		if providerOK {
			return providerEncoded
		}
		if providerEncoded != "" {
			return providerEncoded
		}
		return launchEncoded
	}
	if !providerOK {
		return launchEncoded
	}
	merged := launchCaps
	if workloadOutputRank(providerCaps.Output) > workloadOutputRank(merged.Output) {
		merged.Output = providerCaps.Output
	}
	if providerCaps.Discovery == claudeShellDiscoverySnapshot {
		merged.Discovery = providerCaps.Discovery
	}
	merged.Transcript = merged.Transcript || providerCaps.Transcript
	merged.Parentage = merged.Parentage || providerCaps.Parentage
	merged.ReasoningSummary = merged.ReasoningSummary || providerCaps.ReasoningSummary
	merged.AttributableUsage = merged.AttributableUsage || providerCaps.AttributableUsage
	if len(providerCaps.Actions) > 0 {
		merged.Actions = providerCaps.Actions
	}
	return streams.EncodeWorkloadCapabilities(merged)
}

func workloadOutputRank(output string) int {
	switch output {
	case "stream":
		return 2
	case claudeShellDiscoverySnapshot:
		return 1
	default:
		return 0
	}
}

func earlierBackgroundTime(a, b *time.Time) *time.Time {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case b.Before(*a):
		return b
	default:
		return a
	}
}

func applyMergedShellState(
	target, launch, provider *models.BackgroundWorkload,
) {
	chosen := chooseMergedShellState(launch, provider)
	target.State = chosen.State
	target.ExitCode = chosen.ExitCode
	target.FinishedAt = chosen.FinishedAt
	if streams.RunState(target.State).IsTerminal() {
		if target.FinishedAt == nil {
			target.FinishedAt = laterBackgroundTime(launch.FinishedAt, provider.FinishedAt)
		}
		if target.ExitCode == nil {
			target.ExitCode = firstBackgroundExitCode(launch.ExitCode, provider.ExitCode)
		}
		return
	}
	target.ExitCode = nil
	target.FinishedAt = nil
}

func chooseMergedShellState(
	launch, provider *models.BackgroundWorkload,
) *models.BackgroundWorkload {
	launchTerminal := streams.RunState(launch.State).IsTerminal()
	providerTerminal := streams.RunState(provider.State).IsTerminal()
	if launchTerminal && providerTerminal {
		return chooseMergedTerminalShellState(launch, provider)
	}
	if providerTerminal {
		return provider
	}
	if launchTerminal {
		return launch
	}
	if shellStateActive(launch.State) {
		return launch
	}
	if shellStateActive(provider.State) {
		return provider
	}
	return launch
}

func chooseMergedTerminalShellState(
	launch, provider *models.BackgroundWorkload,
) *models.BackgroundWorkload {
	if launch.ExitCode != nil && provider.ExitCode == nil {
		return launch
	}
	if provider.ExitCode != nil && launch.ExitCode == nil {
		return provider
	}
	if launch.FinishedAt != nil &&
		(provider.FinishedAt == nil || !provider.FinishedAt.Before(*launch.FinishedAt)) {
		return launch
	}
	return provider
}

func shellStateActive(state string) bool {
	return state == string(streams.RunStateRunning) || state == string(streams.RunStateWaiting)
}

func laterBackgroundTime(a, b *time.Time) *time.Time {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case b.After(*a):
		return b
	default:
		return a
	}
}

func firstBackgroundExitCode(values ...*int) *int {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

// reconcileClaudeShellAliases repairs exact retained duplicate pairs for one
// session. Candidate pairs without complete evidence remain separate.
func (s *Service) reconcileClaudeShellAliases(
	ctx context.Context,
	sessionID string,
) ([]streams.WorkloadRunObservation, error) {
	if _, ok := s.backgroundWork.(backgroundWorkloadAliasRepository); !ok {
		return nil, nil
	}
	rows, err := s.backgroundWork.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	candidates := claudeShellAliasCandidates(rows)
	if len(candidates) == 0 {
		return nil, nil
	}
	launchIDs := make([]string, 0, len(candidates))
	for launchID := range candidates {
		launchIDs = append(launchIDs, launchID)
	}
	sort.Strings(launchIDs)
	var reconciled []streams.WorkloadRunObservation
	for _, launchID := range launchIDs {
		provider := candidates[launchID]
		committed, outcome, err := s.reconcileClaudeShellPair(ctx, sessionID, launchID, provider.ID, false)
		if err != nil {
			return nil, err
		}
		if outcome != claudeShellReconcileCommitted || committed == nil {
			continue
		}
		observation := committedWorkloadObservation(committed)
		observation.ReplacedWorkIDs = []string{provider.ID}
		reconciled = append(reconciled, observation)
	}
	return reconciled, nil
}

func claudeShellAliasCandidates(
	rows []*models.BackgroundWorkload,
) map[string]*models.BackgroundWorkload {
	byID := make(map[string]*models.BackgroundWorkload, len(rows))
	for _, row := range rows {
		if row != nil {
			byID[row.ID] = row
		}
	}
	grouped := make(map[string][]*models.BackgroundWorkload)
	for _, provider := range rows {
		if provider == nil || provider.Kind != string(streams.WorkloadKindShell) ||
			provider.SourceCallID == "" || provider.ID == provider.SourceCallID {
			continue
		}
		launch := byID[provider.SourceCallID]
		if launch == nil {
			continue
		}
		grouped[launch.ID] = append(grouped[launch.ID], provider)
	}
	candidates := make(map[string]*models.BackgroundWorkload, len(grouped))
	for launchID, group := range grouped {
		if len(group) != 1 {
			continue
		}
		launch := byID[launchID]
		provider := group[0]
		if claudeShellLegacyRepairable(launch, provider) ||
			claudeShellVerifiedPairRepairable(launch, provider) {
			candidates[launchID] = provider
		}
	}
	return candidates
}

func claudeShellVerifiedPairRepairable(launch, provider *models.BackgroundWorkload) bool {
	return claudeShellPairExactVerified(launch, provider) &&
		claudeShellPairEvidence(launch, provider, false)
}

func mergeBackgroundWorkObservations(
	first, second []streams.WorkloadRunObservation,
) []streams.WorkloadRunObservation {
	merged := make([]streams.WorkloadRunObservation, 0, len(first)+len(second))
	indexByID := make(map[string]int, len(first)+len(second))
	appendOne := func(obs streams.WorkloadRunObservation) {
		if index, ok := indexByID[obs.WorkID]; ok {
			merged[index] = obs
			return
		}
		indexByID[obs.WorkID] = len(merged)
		merged = append(merged, obs)
	}
	for _, obs := range first {
		appendOne(obs)
	}
	for _, obs := range second {
		appendOne(obs)
	}
	return merged
}
