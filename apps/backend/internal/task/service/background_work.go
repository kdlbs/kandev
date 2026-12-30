package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

func truncateUTF8End(s string, maxBytes int) (string, bool) {
	if len(s) <= maxBytes {
		return s, false
	}
	truncated := s[len(s)-maxBytes:]
	for len(truncated) > 0 && !utf8.RuneStart(truncated[0]) {
		truncated = truncated[1:]
	}
	return truncated, true
}

// ListBackgroundWorkloads returns all background workloads for a session.
func (s *Service) ListBackgroundWorkloads(ctx context.Context, sessionID string) ([]*models.BackgroundWorkload, error) {
	if s.backgroundWork == nil {
		return []*models.BackgroundWorkload{}, nil
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, errors.New("session id is required")
	}
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return nil, err
	}
	if _, err := s.reconcileClaudeShellAliases(ctx, sessionID); err != nil {
		return nil, err
	}
	workloads, err := s.backgroundWork.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return workloads, nil
}

// GetBackgroundWorkload returns a specific workload by ID within a session.
func (s *Service) GetBackgroundWorkload(ctx context.Context, sessionID, workID string) (*models.BackgroundWorkload, error) {
	if s.backgroundWork == nil {
		return nil, nil
	}
	sessionID = strings.TrimSpace(sessionID)
	workID = strings.TrimSpace(workID)
	if sessionID == "" || workID == "" {
		return nil, errors.New("session id and work id are required")
	}
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return nil, err
	}
	work, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil || work == nil {
		return work, err
	}
	return work, nil
}

type backgroundWorkRunContext struct {
	currentRunID  string
	incomingKnown bool
}

func (runContext backgroundWorkRunContext) isNewRun(runID string) bool {
	return runID != "" && runID != runContext.currentRunID && !runContext.incomingKnown
}

// replacesKnownRun excludes the first run ID of a workload recorded without
// one, which identifies the run already observed.
func (runContext backgroundWorkRunContext) replacesKnownRun(runID string) bool {
	return runContext.currentRunID != "" && runContext.isNewRun(runID)
}

func (runContext backgroundWorkRunContext) isStaleRun(runID string) bool {
	return runID != "" && runID != runContext.currentRunID && runContext.incomingKnown
}

func (runContext backgroundWorkRunContext) projectionRunID(runID string) string {
	if runID == "" || runContext.isStaleRun(runID) {
		return runContext.currentRunID
	}
	return runID
}

func (s *Service) loadBackgroundWorkRunContext(
	ctx context.Context,
	sessionID, workID, incomingRunID string,
) (backgroundWorkRunContext, error) {
	runs, err := s.backgroundWork.ListBackgroundRunsByWorkload(ctx, sessionID, workID)
	if err != nil {
		return backgroundWorkRunContext{}, err
	}
	var runContext backgroundWorkRunContext
	if len(runs) > 0 {
		runContext.currentRunID = runs[len(runs)-1].ID
	}
	for _, run := range runs {
		if run.ID == incomingRunID {
			runContext.incomingKnown = true
			break
		}
	}
	return runContext, nil
}

func applyWorkloadOutputBounds(work *models.BackgroundWorkload, obsOutput string, obsTruncated bool, obsOffset int64, existing *models.BackgroundWorkload) {
	const maxOutputLength = 200 * 1024
	if obsOutput != "" {
		out, trunc := truncateUTF8End(obsOutput, maxOutputLength)
		work.Output = out
		if trunc || obsTruncated {
			work.OutputTruncated = true
		}
		work.OutputOffset = obsOffset
		return
	}
	if existing != nil {
		work.Output = existing.Output
		work.OutputTruncated = existing.OutputTruncated
		work.OutputOffset = existing.OutputOffset
	}
}

// applyWorkloadObservationPrecedence commits the accepted projection for one
// observation. A launch fills missing history and preserves stronger live or
// terminal state. An explicit Unknown withdraws an open run's liveness.
// Current live evidence establishes its own run. A terminal observation may
// refine an existing terminal outcome but never replaces a live sibling. The
// stored start belongs to the current run, so a run that replaces an open one
// brings its own.
func applyWorkloadObservationPrecedence(
	work *models.BackgroundWorkload,
	existing *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
	replacesRun bool,
) {
	if existing == nil {
		if work.Revision == 0 {
			work.Revision = 1
		}
		return
	}
	existingState := streams.RunState(existing.State)
	work.ReplaceStart = replacesRun && !existingState.IsTerminal()
	if existing.StartedAt != nil && !work.ReplaceStart {
		work.StartedAt = existing.StartedAt
	}
	if existingState.IsTerminal() {
		work.FinishedAt = terminalWorkloadFinish(existing, obs)
		if !obs.State.IsTerminal() {
			work.State = existing.State
			work.ExitCode = existing.ExitCode
		}
		return
	}
	if existing.FinishedAt != nil {
		work.FinishedAt = existing.FinishedAt
	}
	switch {
	case obs.LaunchOnly:
		work.State = existing.State
		work.ExitCode = existing.ExitCode
		work.FinishedAt = existing.FinishedAt
	case obs.State == "":
		work.State = existing.State
		work.ExitCode = existing.ExitCode
		work.FinishedAt = existing.FinishedAt
	case obs.State == streams.RunStateUnknown:
		work.State = string(streams.RunStateUnknown)
		work.ExitCode = existing.ExitCode
		work.FinishedAt = existing.FinishedAt
	default:
		work.State = string(obs.State)
	}
}

// terminalWorkloadFinish keeps the finish recorded when the workload ended. An
// outcome learned after settlement has none: the settlement time is only when
// Kandev noticed the end, and the late report does not say when the job ended.
func terminalWorkloadFinish(
	existing *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) *time.Time {
	lateOutcome := streams.RunState(existing.State) == streams.RunStateEnded &&
		obs.State.IsTerminal() && obs.State != streams.RunStateEnded
	if lateOutcome {
		return nil
	}
	return existing.FinishedAt
}

func applyWorkloadRevision(
	work *models.BackgroundWorkload,
	existing *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) {
	if existing == nil {
		return
	}
	revision := existing.Revision
	if obs.Revision > revision {
		revision = obs.Revision
	}
	if (work.RunID != existing.RunID || backgroundWorkloadDataChanged(existing, work)) && revision <= existing.Revision {
		revision = existing.Revision + 1
	}
	work.Revision = revision
}

// backgroundWorkloadDataChanged compares accepted workload data without the
// revision and repository timestamps. Equal data must preserve the revision.
func backgroundWorkloadDataChanged(before, after *models.BackgroundWorkload) bool {
	if before == nil || after == nil {
		return before != after
	}
	a, b := *before, *after
	a.Revision, b.Revision = 0, 0
	a.CreatedAt, b.CreatedAt = time.Time{}, time.Time{}
	a.UpdatedAt, b.UpdatedAt = time.Time{}, time.Time{}
	a.RunID, b.RunID = "", ""
	a.ClearCommand, b.ClearCommand = false, false
	a.ReplaceStart, b.ReplaceStart = false, false
	return !reflect.DeepEqual(a, b)
}

func backgroundWorkloadSourceProvenance(
	obs streams.WorkloadRunObservation,
	existing *models.BackgroundWorkload,
) string {
	if existing != nil && existing.SourceProvenance != models.BackgroundWorkProvenanceLegacy {
		return existing.SourceProvenance
	}
	if obs.SourceVerified && obs.SourceAgentID == claudeShellProviderID &&
		obs.Kind == streams.WorkloadKindShell {
		return models.BackgroundWorkProvenanceClaudeVerified
	}
	return models.BackgroundWorkProvenanceObserved
}

func isVerifiedClaudeShellObservation(obs streams.WorkloadRunObservation) bool {
	return obs.SourceVerified && obs.SourceAgentID == claudeShellProviderID &&
		obs.Kind == streams.WorkloadKindShell
}

func claudeShellMergesCapabilities(
	obs streams.WorkloadRunObservation,
	existing *models.BackgroundWorkload,
) bool {
	return existing != nil && existing.Capabilities != "" &&
		isVerifiedClaudeShellObservation(obs)
}

func claudeShellPlaceholderTitle(title string) bool {
	return strings.TrimSpace(title) == "Terminal"
}

// preserveClaudeShellDescription keeps a stored Claude description when a
// launch replay or terminal update only repeats the command as its title.
func preserveClaudeShellDescription(
	work, existing *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) {
	if existing == nil || existing.Title == "" ||
		claudeShellPlaceholderTitle(existing.Title) ||
		existing.Title == existing.Command || !isVerifiedClaudeShellObservation(obs) {
		return
	}
	if work.Title == "" || work.Title == existing.Command || work.Title == work.Command {
		work.Title = existing.Title
	}
}

// preserveTerminalShellObservation keeps accepted terminal metadata when a
// delayed nonterminal replay arrives for an already completed shell job.
func preserveTerminalShellObservation(
	work *models.BackgroundWorkload,
	existing *models.BackgroundWorkload,
	obs streams.WorkloadRunObservation,
) {
	if existing == nil || !streams.RunState(existing.State).IsTerminal() || obs.State.IsTerminal() {
		return
	}
	if existing.Title != "" {
		work.Title = existing.Title
	}
	if existing.Output != "" {
		work.Output = existing.Output
		work.OutputTruncated = existing.OutputTruncated
		work.OutputOffset = existing.OutputOffset
	}
	if existing.Capabilities != "" {
		work.Capabilities = existing.Capabilities
	}
}

func (s *Service) buildBackgroundWorkloadModel(
	obs streams.WorkloadRunObservation,
	existing *models.BackgroundWorkload,
	runContext backgroundWorkRunContext,
	taskID, sessionID, workID string,
) *models.BackgroundWorkload {
	if existing != nil && runContext.isStaleRun(obs.RunID) {
		work := *existing
		work.RunID = runContext.currentRunID
		work.ClearCommand = false
		work.ReplaceStart = false
		return &work
	}

	work := &models.BackgroundWorkload{
		ID:               workID,
		TaskID:           taskID,
		SessionID:        sessionID,
		RunID:            runContext.projectionRunID(obs.RunID),
		Kind:             string(obs.Kind),
		Title:            obs.Title,
		Command:          obs.Command,
		State:            string(obs.State),
		OriginTurnID:     obs.OriginTurnID,
		SourceMessageID:  obs.SourceMessageID,
		SourceCallID:     obs.SourceCallID,
		SourceProvenance: backgroundWorkloadSourceProvenance(obs, existing),
		ExitCode:         obs.ExitCode,
		StartedAt:        obs.StartedAt,
		FinishedAt:       obs.FinishedAt,
		Revision:         obs.Revision,
	}
	if obs.ParentWorkID != "" {
		parentID := obs.ParentWorkID
		work.ParentWorkID = &parentID
	}

	if obs.LaunchOnly {
		if existing != nil {
			work.Output = existing.Output
			work.OutputTruncated = existing.OutputTruncated
			work.OutputOffset = existing.OutputOffset
		}
	} else {
		applyWorkloadOutputBounds(work, obs.Output, obs.OutputTruncated, obs.OutputOffset, existing)
	}

	// Source and parent identity are immutable once observed. A later state
	// update (for example the unknown settlement that has no turn context)
	// must not erase the launch association. A launch replay fills only absent
	// metadata and never replaces a label or binding already established by a
	// stronger observation.
	if existing != nil {
		if work.Command == "" && !runContext.isNewRun(obs.RunID) {
			work.Command = existing.Command
		}
		if runContext.isNewRun(obs.RunID) && obs.Command == "" && existing.Command != "" {
			work.ClearCommand = true
		}
		if work.Title == "" || obs.LaunchOnly {
			if existing.Title != "" {
				work.Title = existing.Title
			}
		}
		preserveClaudeShellDescription(work, existing, obs)
		if work.SourceCallID == "" ||
			(existing.SourceCallID != "" &&
				(obs.LaunchOnly || (obs.SourceVerified && obs.SourceAgentID == claudeShellProviderID &&
					obs.Kind == streams.WorkloadKindShell))) {
			work.SourceCallID = existing.SourceCallID
		}
		if existing.OriginTurnID != "" {
			work.OriginTurnID = existing.OriginTurnID
		}
		if work.SourceMessageID == "" || (obs.LaunchOnly && existing.SourceMessageID != "") {
			work.SourceMessageID = existing.SourceMessageID
		}
		if existing.ParentWorkID != nil && (work.ParentWorkID == nil || obs.LaunchOnly) {
			work.ParentWorkID = existing.ParentWorkID
		}
	}

	// Capability declarations are adapter evidence. Keep the recorded one when
	// an update does not carry a new declaration. A launch replay may add the
	// inspection-only declaration when none exists, but never replaces a live
	// workload's supported controls.
	encodedCapabilities := streams.EncodeWorkloadCapabilities(obs.Capabilities)
	switch {
	case existing != nil && obs.LaunchOnly && existing.Capabilities != "":
		work.Capabilities = existing.Capabilities
	case encodedCapabilities != "" && claudeShellMergesCapabilities(obs, existing):
		work.Capabilities = mergeClaudeShellCapabilities(existing.Capabilities, encodedCapabilities)
	case encodedCapabilities != "":
		work.Capabilities = encodedCapabilities
	case existing != nil:
		work.Capabilities = existing.Capabilities
	}
	preserveTerminalShellObservation(work, existing, obs)

	applyWorkloadObservationPrecedence(work, existing, obs, runContext.replacesKnownRun(obs.RunID))
	applyWorkloadRevision(work, existing, obs)
	if existing != nil {
		work.CreatedAt = existing.CreatedAt
	}

	return work
}

func buildBackgroundRunModel(
	work *models.BackgroundWorkload,
	existing *models.BackgroundRun,
	obs streams.WorkloadRunObservation,
) *models.BackgroundRun {
	if obs.RunID == "" {
		return nil
	}
	run := &models.BackgroundRun{
		ID:             obs.RunID,
		WorkloadID:     work.ID,
		SessionID:      work.SessionID,
		ProviderRunKey: obs.SourceCallID,
		State:          string(obs.State),
		ExitCode:       obs.ExitCode,
		StartedAt:      obs.StartedAt,
		FinishedAt:     obs.FinishedAt,
	}
	if existing == nil {
		if run.State == "" {
			run.State = work.State
		}
		return run
	}
	if existing.StartedAt != nil {
		run.StartedAt = existing.StartedAt
	}
	if obs.LaunchOnly {
		run.State = existing.State
		run.ExitCode = existing.ExitCode
		run.FinishedAt = existing.FinishedAt
		return run
	}
	if streams.RunState(existing.State).IsTerminal() {
		if !obs.State.IsTerminal() {
			run.State = existing.State
			run.ExitCode = existing.ExitCode
		} else if obs.ExitCode == nil {
			run.ExitCode = existing.ExitCode
		}
		if existing.FinishedAt != nil {
			run.FinishedAt = existing.FinishedAt
		}
		return run
	}
	if obs.State == "" {
		run.State = existing.State
		run.ExitCode = existing.ExitCode
		run.FinishedAt = existing.FinishedAt
	}
	return run
}

// RecordBackgroundWorkloadObservation records an observed background workload or run state.
func (s *Service) RecordBackgroundWorkloadObservation(
	ctx context.Context,
	obs streams.WorkloadRunObservation,
	taskID, sessionID string,
) error {
	_, _, err := s.RecordBackgroundWorkloadObservationWithResult(ctx, obs, taskID, sessionID)
	return err
}

// RecordBackgroundWorkloadObservationWithResult records an observation and
// returns the committed projection and whether it changed, so publishers can
// carry the durable revision without duplicating an equal cleanup update.
func (s *Service) RecordBackgroundWorkloadObservationWithResult(
	ctx context.Context,
	obs streams.WorkloadRunObservation,
	taskID, sessionID string,
) (streams.WorkloadRunObservation, bool, error) {
	if s.backgroundWork == nil {
		return obs, true, nil
	}
	workID := strings.TrimSpace(obs.WorkID)
	if workID == "" {
		return obs, false, nil
	}
	aliasMerged := false
	var replacedWorkIDs []string
	if obs.SourceVerified && obs.SourceAgentID == claudeShellProviderID &&
		obs.Kind == streams.WorkloadKindShell {
		resolution, err := s.resolveClaudeShellObservationAlias(ctx, taskID, sessionID, obs)
		if err != nil {
			return streams.WorkloadRunObservation{}, false, err
		}
		workID = resolution.workID
		obs.WorkID = resolution.workID
		aliasMerged = resolution.merged
		replacedWorkIDs = resolution.replacedWorkIDs
	}
	for attempt := 0; attempt < backgroundWorkWriteAttempts; attempt++ {
		existing, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, workID)
		if err != nil {
			return streams.WorkloadRunObservation{}, false, err
		}
		runContext, err := s.loadBackgroundWorkRunContext(ctx, sessionID, workID, obs.RunID)
		if err != nil {
			return streams.WorkloadRunObservation{}, false, err
		}
		var existingRun *models.BackgroundRun
		if obs.RunID != "" {
			existingRun, err = s.backgroundWork.GetBackgroundRun(ctx, sessionID, obs.RunID)
			if err != nil {
				return streams.WorkloadRunObservation{}, false, err
			}
		}

		work := s.buildBackgroundWorkloadModel(obs, existing, runContext, taskID, sessionID, workID)
		run := buildBackgroundRunModel(work, existingRun, obs)
		if !s.recordCommandFact(ctx, obs, work, run, existingRun) {
			return obs, false, nil
		}
		if existing != nil && run != nil && run.CommandWaitJSON != nil && work.Revision <= existing.Revision {
			work.Revision = existing.Revision + 1
		}
		var expectedRevision *int64
		if existing != nil {
			revision := existing.Revision
			expectedRevision = &revision
		}
		committedWork, committedRun, err := s.backgroundWork.CompareAndSwapBackgroundWorkloadAndRun(
			ctx, work, run, expectedRevision,
		)
		if errors.Is(err, repository.ErrBackgroundWorkVersionConflict) {
			continue
		}
		if err != nil {
			return streams.WorkloadRunObservation{}, false, err
		}
		if committedWork == nil {
			committedWork = work
		}
		committedWork.RunID = work.RunID
		changed := aliasMerged || len(replacedWorkIDs) > 0 || existing == nil ||
			backgroundWorkloadDataChanged(existing, committedWork) ||
			committedWork.Revision != existing.Revision ||
			backgroundRunDataChanged(existingRun, committedRun)
		result := committedWorkloadObservation(committedWork)
		result.ReplacedWorkIDs = replacedWorkIDs
		if obs.SourceVerified && obs.SourceAgentID == claudeShellProviderID &&
			obs.Kind == streams.WorkloadKindShell {
			merged, mergeErr := s.reconcileClaudeShellAliases(ctx, sessionID)
			if mergeErr != nil {
				return streams.WorkloadRunObservation{}, false, mergeErr
			}
			result, changed = mergeRecordedAliasObservation(result, changed, merged, workID, obs.SourceCallID)
			result.ReplacedWorkIDs = mergeReplacedWorkIDs(result.ReplacedWorkIDs, replacedWorkIDs...)
		}
		return result, changed, nil
	}
	return streams.WorkloadRunObservation{}, false, fmt.Errorf(
		"record background workload %q: %w", workID, repository.ErrBackgroundWorkVersionConflict,
	)
}

func mergeRecordedAliasObservation(
	result streams.WorkloadRunObservation,
	changed bool,
	merged []streams.WorkloadRunObservation,
	workID, sourceCallID string,
) (streams.WorkloadRunObservation, bool) {
	sourceCallID = strings.TrimSpace(sourceCallID)
	for _, observation := range merged {
		if observation.WorkID != workID && observation.WorkID != sourceCallID {
			continue
		}
		observation.ReplacedWorkIDs = mergeReplacedWorkIDs(
			result.ReplacedWorkIDs, observation.ReplacedWorkIDs...,
		)
		return observation, true
	}
	return result, changed
}

const backgroundWorkWriteAttempts = 4

func backgroundRunDataChanged(before, after *models.BackgroundRun) bool {
	if before == nil || after == nil {
		return before != after
	}
	a, b := *before, *after
	a.CreatedAt, b.CreatedAt = time.Time{}, time.Time{}
	a.UpdatedAt, b.UpdatedAt = time.Time{}, time.Time{}
	return !reflect.DeepEqual(a, b)
}

// committedWorkloadObservation projects the durable row back onto the
// observation contract for publication.
func committedWorkloadObservation(work *models.BackgroundWorkload) streams.WorkloadRunObservation {
	obs := settledWorkloadObservation(work)
	obs.Output = work.Output
	obs.OutputTruncated = work.OutputTruncated
	obs.OutputOffset = work.OutputOffset
	return obs
}

// SettleOpenBackgroundWorkloads atomically ends open workloads and runs after
// the owning agent process is gone, returning committed observations to publish.
func (s *Service) SettleOpenBackgroundWorkloads(ctx context.Context, sessionID string) ([]streams.WorkloadRunObservation, error) {
	if s.backgroundWork == nil || strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	workloads, err := s.backgroundWork.SettleBackgroundWorkloads(ctx, sessionID, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	settled := make([]streams.WorkloadRunObservation, 0, len(workloads))
	for _, work := range workloads {
		settled = append(settled, settledWorkloadObservation(work))
	}
	return settled, nil
}

// RepairUnverifiedBackgroundWorkloads reclassifies retained legacy launches
// from running to unknown when their persisted launch evidence is explicitly
// unverified. It returns the committed workloads to publish.
func (s *Service) RepairUnverifiedBackgroundWorkloads(
	ctx context.Context,
	sessionID string,
) ([]streams.WorkloadRunObservation, error) {
	if s.backgroundWork == nil || strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	repaired, err := s.backgroundWork.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	observations := make([]streams.WorkloadRunObservation, 0, len(repaired))
	for _, work := range repaired {
		observations = append(observations, committedWorkloadObservation(work))
	}
	reconciled, err := s.reconcileClaudeShellAliases(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return mergeBackgroundWorkObservations(observations, reconciled), nil
}

// ListSessionIDsWithOpenBackgroundWork returns the sessions that still have a
// non-terminal workload.
func (s *Service) ListSessionIDsWithOpenBackgroundWork(ctx context.Context) ([]string, error) {
	if s.backgroundWork == nil {
		return nil, nil
	}
	return s.backgroundWork.ListSessionIDsWithOpenBackgroundWork(ctx)
}

func settledWorkloadObservation(work *models.BackgroundWorkload) streams.WorkloadRunObservation {
	obs := streams.WorkloadRunObservation{
		SessionID:       work.SessionID,
		WorkID:          work.ID,
		RunID:           work.RunID,
		Kind:            streams.NormalizeWorkloadKind(work.Kind),
		Title:           work.Title,
		Command:         work.Command,
		State:           streams.RunState(work.State),
		OriginTurnID:    work.OriginTurnID,
		SourceMessageID: work.SourceMessageID,
		SourceCallID:    work.SourceCallID,
		ExitCode:        work.ExitCode,
		StartedAt:       work.StartedAt,
		FinishedAt:      work.FinishedAt,
		Revision:        work.Revision,
	}
	if work.ParentWorkID != nil {
		obs.ParentWorkID = *work.ParentWorkID
	}
	if capabilities, ok := streams.DecodeWorkloadCapabilities(work.Capabilities); ok {
		obs.Capabilities = streams.ApplyWorkloadActionAvailability(capabilities, obs.State)
	}
	return obs
}

func mergeChunkIntoOutput(
	currentOutput string,
	workOffset int64,
	chunk string,
	chunkOffset int64,
) (string, int64, bool, bool) {
	if chunkOffset <= 0 || workOffset <= 0 {
		return currentOutput + chunk, max(workOffset, chunkOffset) + int64(len(chunk)), false,
			chunkOffset > workOffset && chunkOffset > 0
	}
	if chunkOffset+int64(len(chunk)) <= workOffset {
		return currentOutput, workOffset, true, false
	}
	if chunkOffset < workOffset {
		overlap := workOffset - chunkOffset
		if int(overlap) < len(chunk) {
			currentOutput += chunk[overlap:]
		}
		return currentOutput, chunkOffset + int64(len(chunk)), false, false
	}
	return currentOutput + chunk, chunkOffset + int64(len(chunk)), false, chunkOffset > workOffset
}

// AppendBackgroundWorkloadOutput appends an incremental output stream chunk to a workload.
func (s *Service) AppendBackgroundWorkloadOutput(
	ctx context.Context,
	chunk streams.WorkloadOutputChunk,
	sessionID string,
) error {
	if s.backgroundWork == nil {
		return nil
	}
	workID := strings.TrimSpace(chunk.WorkID)
	if workID == "" || chunk.Chunk == "" {
		return nil
	}
	work, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil || work == nil {
		return err
	}

	newOutput, newOffset, isDuplicate, hasGap := mergeChunkIntoOutput(
		work.Output, work.OutputOffset, chunk.Chunk, chunk.Offset,
	)
	if isDuplicate {
		return nil
	}

	const maxOutputLength = 200 * 1024
	out, trunc := truncateUTF8End(newOutput, maxOutputLength)
	work.Output = out
	work.OutputOffset = newOffset
	if trunc || chunk.Truncated || hasGap {
		work.OutputTruncated = true
	}
	work.Revision++
	work.UpdatedAt = time.Now().UTC()
	return s.backgroundWork.UpsertBackgroundWorkload(ctx, work)
}

// MarkBackgroundWorkloadOutputTruncated records a gap when retaining a streamed
// chunk fails but the workload state itself can still be saved.
func (s *Service) MarkBackgroundWorkloadOutputTruncated(
	ctx context.Context,
	sessionID, workID string,
) error {
	if s.backgroundWork == nil {
		return nil
	}
	work, err := s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil || work == nil {
		return err
	}
	if work.OutputTruncated {
		return nil
	}
	work.OutputTruncated = true
	work.Revision++
	work.UpdatedAt = time.Now().UTC()
	return s.backgroundWork.UpsertBackgroundWorkload(ctx, work)
}

// ReconcileReplayShellExits intersects historical terminal evidence with
// retained jobs. Foreground terminals never enter the background inventory.
func (s *Service) ReconcileReplayShellExits(ctx context.Context, taskID, sessionID, root string, exits map[string]streams.ReplayShellExit) ([]streams.WorkloadRunObservation, error) {
	if s.backgroundWork == nil || root == "" || sessionID == "" || len(exits) == 0 {
		return nil, nil
	}
	jobs, err := s.backgroundWork.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	var changed []streams.WorkloadRunObservation
	var failures []error
	prefix := strconv.Quote(root) + ":shell:"
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		exit, ok := exits[job.ID]
		if !ok || !exit.State.IsTerminal() || job.TaskID != taskID || !strings.HasPrefix(job.ID, prefix) {
			continue
		}
		saved, err := s.applyReplayShellExit(ctx, job, exit)
		if err != nil {
			failures = append(failures, fmt.Errorf("settle replayed shell %q: %w", job.ID, err))
			continue
		}
		if saved != nil {
			changed = append(changed, committedWorkloadObservation(saved))
		}
	}
	return changed, errors.Join(failures...)
}

func (s *Service) applyReplayShellExit(ctx context.Context, job *models.BackgroundWorkload, exit streams.ReplayShellExit) (*models.BackgroundWorkload, error) {
	sessionID, workID := job.SessionID, job.ID
	var lastErr error
	for attempt := 0; attempt < backgroundWorkWriteAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if attempt > 0 {
			var err error
			job, err = s.backgroundWork.GetBackgroundWorkload(ctx, sessionID, workID)
			if err != nil {
				lastErr = err
				continue
			}
		}
		// Codex ACP terminals have one lifetime per native ID. An explicit run
		// identity belongs to another execution and cannot be inferred from replay.
		if job == nil || job.Kind != string(streams.WorkloadKindShell) || job.RunID != "" || streams.RunState(job.State).IsTerminal() {
			return nil, nil
		}
		next := *job
		// Replay reports the outcome but not when the shell exited.
		next.State, next.ExitCode, next.FinishedAt = string(exit.State), exit.ExitCode, nil
		next.Revision++
		saved, _, err := s.backgroundWork.CompareAndSwapBackgroundWorkloadAndRun(ctx, &next, nil, &job.Revision)
		if err == nil {
			return saved, nil
		}
		lastErr = err
	}
	return nil, lastErr
}
