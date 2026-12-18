package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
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

// resolveClaudeShellObservationAlias resolves the launch fallback ID and a
// verified Claude shell's provider ID to the launch identity before the
// observation is persisted. It may merge a retained duplicate pair first.
func (s *Service) resolveClaudeShellObservationAlias(
	ctx context.Context,
	taskID, sessionID string,
	obs streams.WorkloadRunObservation,
) (string, bool, error) {
	canonicalID, providerID, ok := claudeShellAliasIDs(obs, sessionID)
	if !ok {
		return strings.TrimSpace(obs.WorkID), false, nil
	}
	providerRow, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, providerID)
	if err != nil {
		return "", false, err
	}
	canonicalRow, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, canonicalID)
	if err != nil {
		return "", false, err
	}
	for _, row := range []*models.BackgroundWorkload{canonicalRow, providerRow} {
		matches, err := s.claudeShellAliasRowMatchesObservation(ctx, sessionID, row, obs)
		if err != nil {
			return "", false, err
		}
		if !matches {
			return providerID, false, nil
		}
	}
	if providerRow == nil {
		return canonicalID, false, nil
	}
	if canonicalRow != nil {
		if !claudeShellPairEvidence(canonicalRow, providerRow, true) {
			return providerID, false, nil
		}
		committed, err := s.reconcileClaudeShellPair(ctx, sessionID, canonicalID, providerID, true)
		if err != nil {
			return "", false, err
		}
		return canonicalID, committed != nil, nil
	}
	committed, err := s.rekeyClaudeShellProviderRow(ctx, sessionID, canonicalID, providerID, obs)
	if err != nil {
		return "", false, err
	}
	return canonicalID, committed != nil, nil
}

func claudeShellAliasIDs(
	obs streams.WorkloadRunObservation,
	sessionID string,
) (canonicalID, providerID string, ok bool) {
	if !obs.SourceVerified || obs.SourceAgentID != claudeShellProviderID ||
		obs.Kind != streams.WorkloadKindShell {
		return "", "", false
	}
	if obs.SessionID != "" && obs.SessionID != sessionID {
		return "", "", false
	}
	workID := strings.TrimSpace(obs.WorkID)
	sourceID := strings.TrimSpace(obs.SourceCallID)
	if workID == "" || sourceID == "" || workID == sourceID ||
		claudeShellTerminalFallbackSource(workID, sourceID) {
		return "", "", false
	}
	nativeSession := strings.TrimSpace(obs.SourceNativeSessionID)
	if nativeSession == "" || !sameNativeSessionScope(nativeSession, workID, sourceID) {
		return "", "", false
	}
	if strings.TrimSpace(obs.OriginTurnID) == "" {
		return "", "", false
	}
	return sourceID, workID, true
}

// claudeShellTerminalFallbackSource identifies the ACP v2 terminal entity the
// adapter uses before a launch tool call binds the terminal. That fallback is
// not the launch call identity and must not become the canonical job ID.
func claudeShellTerminalFallbackSource(workID, sourceID string) bool {
	workSession, workEntity, ok := backgroundWorkEntityIdentity(workID)
	if !ok {
		return false
	}
	sourceSession, sourceEntity, ok := backgroundWorkEntityIdentity(sourceID)
	if !ok || sourceSession != workSession {
		return false
	}
	terminal, ok := strings.CutPrefix(workEntity, "shell:")
	if !ok || terminal == "" {
		return false
	}
	return sourceEntity == "terminal:"+terminal
}

func sameNativeSessionScope(nativeSession string, ids ...string) bool {
	nativeSession = strings.TrimSpace(nativeSession)
	if nativeSession == "" || len(ids) == 0 {
		return false
	}
	scope := ""
	for _, id := range ids {
		session, _, ok := backgroundWorkEntityIdentity(id)
		if !ok {
			return false
		}
		if scope == "" {
			scope = session
		} else if scope != session {
			return false
		}
	}
	return scope == nativeSession
}

func backgroundWorkEntityIdentity(id string) (string, string, bool) {
	prefix, err := strconv.QuotedPrefix(id)
	if err != nil || prefix == "" || len(prefix) >= len(id) || id[len(prefix)] != ':' {
		return "", "", false
	}
	session, err := strconv.Unquote(prefix)
	if err != nil || session == "" {
		return "", "", false
	}
	return session, id[len(prefix)+1:], true
}

func claudeShellObservationOriginMatches(
	row *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) bool {
	if row == nil {
		return true
	}
	origin := strings.TrimSpace(obs.OriginTurnID)
	return row.OriginTurnID == origin && origin != ""
}

func (s *Service) claudeShellAliasRowMatchesObservation(
	ctx context.Context,
	sessionID string,
	row *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) (bool, error) {
	if row == nil {
		return true, nil
	}
	if row.SourceProvenance == models.BackgroundWorkProvenanceObserved {
		return false, nil
	}
	if row.Kind != string(streams.WorkloadKindShell) ||
		!claudeShellObservationOriginMatches(row, obs) {
		return false, nil
	}
	return s.claudeShellAliasRunMatchesObservation(ctx, sessionID, row, obs)
}

func (s *Service) claudeShellAliasRunMatchesObservation(
	ctx context.Context,
	sessionID string,
	row *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) (bool, error) {
	if row == nil {
		return true, nil
	}
	runs, err := s.backgroundWork.ListBackgroundRunsByWorkload(ctx, sessionID, row.ID)
	if err != nil {
		return false, err
	}
	if len(runs) == 0 {
		return true, nil
	}
	runID := strings.TrimSpace(obs.RunID)
	if runID == "" {
		return len(runs) <= 1, nil
	}
	for _, run := range runs {
		if run.ID == runID || run.ProviderRunKey == runID {
			return true, nil
		}
	}
	return false, nil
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
	return claudeShellRowsShareNativeSession(launch, provider) &&
		claudeShellPairOptionalFieldsMatch(launch, provider)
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
	if launch.OriginTurnID == "" || launch.OriginTurnID != provider.OriginTurnID {
		return false
	}
	if launch.SourceMessageID != "" && provider.SourceMessageID != "" &&
		launch.SourceMessageID != provider.SourceMessageID {
		return false
	}
	return launch.ParentWorkID == nil || provider.ParentWorkID == nil ||
		*launch.ParentWorkID == *provider.ParentWorkID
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
		launchCaps.Output != "none" || providerCaps.Output != "stream" {
		return false
	}
	stop, ok := launchCaps.Actions[streams.WorkloadActionStop]
	return ok && stop.Supported && stop.Available
}

func claudeShellProductionCapabilityAttribution(
	launchCaps, providerCaps streams.WorkloadCapabilities,
) bool {
	return launchCaps.Discovery == "events_only" &&
		launchCaps.Output == "none" &&
		!launchCaps.Transcript &&
		providerCaps.Discovery == claudeShellDiscoverySnapshot &&
		providerCaps.Output == claudeShellDiscoverySnapshot &&
		providerCaps.Transcript
}

func claudeShellTerminalMatchesLaunchCall(launch, provider *models.BackgroundWorkload) bool {
	if launch == nil || provider == nil {
		return false
	}
	launchNative, launchEntity, launchOK := backgroundWorkEntityIdentity(launch.ID)
	providerNative, providerEntity, providerOK := backgroundWorkEntityIdentity(provider.ID)
	if !launchOK || !providerOK || launchNative == "" || launchNative != providerNative ||
		launchEntity == "" || strings.HasPrefix(launchEntity, "shell:") {
		return false
	}
	terminal, ok := strings.CutPrefix(providerEntity, "shell:")
	return ok && terminal == launchEntity
}

func (s *Service) claudeShellPairRunsCompatible(
	ctx context.Context,
	sessionID string,
	launch, provider *models.BackgroundWorkload,
) (bool, error) {
	launchRuns, err := s.backgroundWork.ListBackgroundRunsByWorkload(ctx, sessionID, launch.ID)
	if err != nil {
		return false, err
	}
	providerRuns, err := s.backgroundWork.ListBackgroundRunsByWorkload(ctx, sessionID, provider.ID)
	if err != nil {
		return false, err
	}
	if len(launchRuns) > 0 && len(providerRuns) > 0 {
		return false, nil
	}
	for _, run := range append(launchRuns, providerRuns...) {
		if run.ProviderRunKey != "" && run.ProviderRunKey != launch.SourceCallID {
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) reconcileClaudeShellPair(
	ctx context.Context,
	sessionID, launchID, providerID string,
	allowMissingProviderSource bool,
) (*models.BackgroundWorkload, error) {
	reconciler, ok := s.backgroundWork.(backgroundWorkloadAliasRepository)
	if !ok {
		return nil, nil
	}
	for attempt := 0; attempt < backgroundWorkWriteAttempts; attempt++ {
		launch, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, launchID)
		if err != nil {
			return nil, err
		}
		provider, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, providerID)
		if err != nil {
			return nil, err
		}
		if launch == nil || provider == nil {
			return nil, nil
		}
		if !claudeShellPairEvidence(launch, provider, allowMissingProviderSource) {
			return nil, nil
		}
		compatible, err := s.claudeShellPairRunsCompatible(ctx, sessionID, launch, provider)
		if err != nil || !compatible {
			return nil, err
		}
		target := mergeClaudeShellWorkloadModels(launch, provider, time.Now().UTC())
		expectedLaunch := launch.Revision
		committed, err := reconciler.ReconcileBackgroundWorkloadAlias(
			ctx, target, providerID, &expectedLaunch, provider.Revision,
		)
		if errors.Is(err, repository.ErrBackgroundWorkVersionConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return committed, nil
	}
	return nil, fmt.Errorf("reconcile Claude shell alias %q/%q: %w",
		launchID, providerID, repository.ErrBackgroundWorkVersionConflict)
}

func claudeShellProviderRekeyable(
	provider *models.BackgroundWorkload,
	canonicalID string,
	obs streams.WorkloadRunObservation,
) bool {
	if provider == nil || provider.Kind != string(streams.WorkloadKindShell) || provider.ID == canonicalID {
		return false
	}
	if provider.SourceProvenance == models.BackgroundWorkProvenanceObserved {
		return false
	}
	if provider.SourceCallID != "" && provider.SourceCallID != canonicalID &&
		!claudeShellTerminalFallbackSource(provider.ID, provider.SourceCallID) {
		return false
	}
	if provider.OriginTurnID != "" && provider.OriginTurnID != strings.TrimSpace(obs.OriginTurnID) {
		return false
	}
	return sameNativeSessionScope(strings.TrimSpace(obs.SourceNativeSessionID), provider.ID, canonicalID)
}

func (s *Service) rekeyClaudeShellProviderRow(
	ctx context.Context,
	sessionID, canonicalID, providerID string,
	obs streams.WorkloadRunObservation,
) (*models.BackgroundWorkload, error) {
	reconciler, ok := s.backgroundWork.(backgroundWorkloadAliasRepository)
	if !ok {
		return nil, nil
	}
	for attempt := 0; attempt < backgroundWorkWriteAttempts; attempt++ {
		provider, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, providerID)
		if err != nil {
			return nil, err
		}
		if provider == nil {
			return nil, nil
		}
		existing, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, canonicalID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return s.reconcileClaudeShellPair(ctx, sessionID, canonicalID, providerID, true)
		}
		if !claudeShellProviderRekeyable(provider, canonicalID, obs) {
			return nil, nil
		}
		target := *provider
		target.ID = canonicalID
		target.SourceCallID = canonicalID
		if target.OriginTurnID == "" {
			target.OriginTurnID = strings.TrimSpace(obs.OriginTurnID)
		}
		target.Revision = provider.Revision + 1
		target.UpdatedAt = time.Now().UTC()
		committed, err := reconciler.ReconcileBackgroundWorkloadAlias(
			ctx, &target, providerID, nil, provider.Revision,
		)
		if errors.Is(err, repository.ErrBackgroundWorkVersionConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return committed, nil
	}
	return nil, fmt.Errorf("rekey Claude shell %q: %w", providerID, repository.ErrBackgroundWorkVersionConflict)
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
	if merged.Title == "" {
		merged.Title = provider.Title
	}
	if merged.Command == "" {
		merged.Command = provider.Command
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
	if len(merged.Actions) == 0 && len(providerCaps.Actions) > 0 {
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
		committed, err := s.reconcileClaudeShellPair(ctx, sessionID, launchID, provider.ID, false)
		if err != nil {
			return nil, err
		}
		if committed != nil {
			reconciled = append(reconciled, committedWorkloadObservation(committed))
		}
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
		if len(group) != 1 || !claudeShellLegacyRepairable(byID[launchID], group[0]) {
			continue
		}
		candidates[launchID] = group[0]
	}
	return candidates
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
