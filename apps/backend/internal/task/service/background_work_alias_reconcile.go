package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

type claudeShellAliasResolution struct {
	workID          string
	merged          bool
	replacedWorkIDs []string
}

type claudeShellReconcileOutcome int

const (
	claudeShellReconcileRejected claudeShellReconcileOutcome = iota
	claudeShellReconcileCommitted
	claudeShellReconcileSourceRetired
)

// resolveClaudeShellObservationAlias resolves the launch fallback ID and a
// verified Claude shell's provider ID to the launch identity before the
// observation is persisted. It may merge a retained duplicate pair first.
func (s *Service) resolveClaudeShellObservationAlias(
	ctx context.Context,
	_ string, sessionID string,
	obs streams.WorkloadRunObservation,
) (claudeShellAliasResolution, error) {
	canonicalID, providerID, ok := claudeShellAliasIDs(obs, sessionID)
	if !ok {
		return claudeShellAliasResolution{workID: strings.TrimSpace(obs.WorkID)}, nil
	}
	providerRow, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, providerID)
	if err != nil {
		return claudeShellAliasResolution{}, err
	}
	canonicalRow, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, canonicalID)
	if err != nil {
		return claudeShellAliasResolution{}, err
	}
	for _, row := range []*models.BackgroundWorkload{canonicalRow, providerRow} {
		matches, err := s.claudeShellAliasRowMatchesObservation(ctx, sessionID, row, obs)
		if err != nil {
			return claudeShellAliasResolution{}, err
		}
		if !matches {
			return claudeShellAliasResolution{workID: providerID}, nil
		}
	}
	if providerRow == nil {
		return claudeShellAliasResolution{workID: canonicalID}, nil
	}
	if canonicalRow != nil {
		if !claudeShellPairEvidence(canonicalRow, providerRow, true) {
			return claudeShellAliasResolution{workID: providerID}, nil
		}
		return s.resolveClaudeShellPairAlias(ctx, sessionID, canonicalID, providerID, obs)
	}
	return s.resolveClaudeShellRekeyAlias(ctx, sessionID, canonicalID, providerID, obs)
}

func (s *Service) resolveClaudeShellPairAlias(
	ctx context.Context,
	sessionID, canonicalID, providerID string,
	obs streams.WorkloadRunObservation,
) (claudeShellAliasResolution, error) {
	_, outcome, err := s.reconcileClaudeShellPair(ctx, sessionID, canonicalID, providerID, true)
	if err != nil {
		return claudeShellAliasResolution{}, err
	}
	switch outcome {
	case claudeShellReconcileCommitted:
		return claudeShellAliasResolution{
			workID: canonicalID, merged: true, replacedWorkIDs: []string{providerID},
		}, nil
	case claudeShellReconcileSourceRetired:
		return s.resolveRetiredClaudeShellAlias(ctx, sessionID, canonicalID, providerID, obs)
	default:
		return claudeShellAliasResolution{workID: providerID}, nil
	}
}

func (s *Service) resolveClaudeShellRekeyAlias(
	ctx context.Context,
	sessionID, canonicalID, providerID string,
	obs streams.WorkloadRunObservation,
) (claudeShellAliasResolution, error) {
	_, outcome, err := s.rekeyClaudeShellProviderRow(ctx, sessionID, canonicalID, providerID, obs)
	if err != nil {
		return claudeShellAliasResolution{}, err
	}
	switch outcome {
	case claudeShellReconcileCommitted:
		return claudeShellAliasResolution{
			workID: canonicalID, merged: true, replacedWorkIDs: []string{providerID},
		}, nil
	case claudeShellReconcileSourceRetired:
		return s.resolveRetiredClaudeShellAlias(ctx, sessionID, canonicalID, providerID, obs)
	default:
		return claudeShellAliasResolution{workID: providerID}, nil
	}
}

func (s *Service) resolveRetiredClaudeShellAlias(
	ctx context.Context,
	sessionID, canonicalID, providerID string,
	obs streams.WorkloadRunObservation,
) (claudeShellAliasResolution, error) {
	canonicalRow, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, canonicalID)
	if err != nil {
		return claudeShellAliasResolution{}, err
	}
	if canonicalRow == nil {
		return claudeShellAliasResolution{workID: providerID}, nil
	}
	matches, err := s.claudeShellAliasRowMatchesObservation(ctx, sessionID, canonicalRow, obs)
	if err != nil {
		return claudeShellAliasResolution{}, err
	}
	if !matches {
		return claudeShellAliasResolution{workID: providerID}, nil
	}
	return claudeShellAliasResolution{
		workID: canonicalID, replacedWorkIDs: []string{providerID},
	}, nil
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
	if strings.TrimSpace(obs.OriginTurnID) == "" &&
		!claudeShellTerminalMatchesCall(sourceID, workID) {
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
	if row.OriginTurnID == origin && origin != "" {
		return true
	}
	return claudeShellExactObservationMatch(row, obs)
}

// claudeShellExactObservationMatch proves a verified terminal update names the
// same launch call, native session and Kandev session as the stored launch row.
func claudeShellExactObservationMatch(
	row *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) bool {
	if row == nil || row.SourceProvenance == models.BackgroundWorkProvenanceObserved ||
		!obs.SourceVerified || obs.SourceAgentID != claudeShellProviderID ||
		obs.Kind != streams.WorkloadKindShell {
		return false
	}
	workID := strings.TrimSpace(obs.WorkID)
	sourceID := strings.TrimSpace(obs.SourceCallID)
	if row.ID == "" || row.ID != sourceID || workID == "" ||
		(row.SessionID != "" && obs.SessionID != "" && row.SessionID != obs.SessionID) {
		return false
	}
	if !claudeShellTerminalMatchesCall(sourceID, workID) {
		return false
	}
	nativeSession := strings.TrimSpace(obs.SourceNativeSessionID)
	return nativeSession != "" && sameNativeSessionScope(nativeSession, workID, sourceID)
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
) (*models.BackgroundWorkload, claudeShellReconcileOutcome, error) {
	reconciler, ok := s.backgroundWork.(backgroundWorkloadAliasRepository)
	if !ok {
		return nil, claudeShellReconcileRejected, nil
	}
	for attempt := 0; attempt < backgroundWorkWriteAttempts; attempt++ {
		launch, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, launchID)
		if err != nil {
			return nil, claudeShellReconcileRejected, err
		}
		provider, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, providerID)
		if err != nil {
			return nil, claudeShellReconcileRejected, err
		}
		if provider == nil {
			return nil, claudeShellReconcileSourceRetired, nil
		}
		if launch == nil {
			return nil, claudeShellReconcileRejected, nil
		}
		if !claudeShellPairEvidence(launch, provider, allowMissingProviderSource) {
			return nil, claudeShellReconcileRejected, nil
		}
		compatible, err := s.claudeShellPairRunsCompatible(ctx, sessionID, launch, provider)
		if err != nil {
			return nil, claudeShellReconcileRejected, err
		}
		if !compatible {
			return nil, claudeShellReconcileRejected, nil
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
			return nil, claudeShellReconcileRejected, err
		}
		if committed == nil {
			return nil, claudeShellReconcileSourceRetired, nil
		}
		return committed, claudeShellReconcileCommitted, nil
	}
	return nil, claudeShellReconcileRejected, fmt.Errorf("reconcile Claude shell alias %q/%q: %w",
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
) (*models.BackgroundWorkload, claudeShellReconcileOutcome, error) {
	reconciler, ok := s.backgroundWork.(backgroundWorkloadAliasRepository)
	if !ok {
		return nil, claudeShellReconcileRejected, nil
	}
	for attempt := 0; attempt < backgroundWorkWriteAttempts; attempt++ {
		provider, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, providerID)
		if err != nil {
			return nil, claudeShellReconcileRejected, err
		}
		if provider == nil {
			return nil, claudeShellReconcileSourceRetired, nil
		}
		existing, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, canonicalID)
		if err != nil {
			return nil, claudeShellReconcileRejected, err
		}
		if existing != nil {
			return s.reconcileClaudeShellPair(ctx, sessionID, canonicalID, providerID, true)
		}
		if !claudeShellProviderRekeyable(provider, canonicalID, obs) {
			return nil, claudeShellReconcileRejected, nil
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
			return nil, claudeShellReconcileRejected, err
		}
		if committed == nil {
			return nil, claudeShellReconcileSourceRetired, nil
		}
		return committed, claudeShellReconcileCommitted, nil
	}
	return nil, claudeShellReconcileRejected, fmt.Errorf("rekey Claude shell %q: %w",
		providerID, repository.ErrBackgroundWorkVersionConflict)
}

func mergeReplacedWorkIDs(existing []string, additional ...string) []string {
	if len(existing) == 0 && len(additional) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(existing)+len(additional))
	merged := make([]string, 0, len(existing)+len(additional))
	appendID := func(id string) {
		if id == "" {
			return
		}
		if _, duplicate := seen[id]; duplicate {
			return
		}
		seen[id] = struct{}{}
		merged = append(merged, id)
	}
	for _, id := range existing {
		appendID(id)
	}
	for _, id := range additional {
		appendID(id)
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}
