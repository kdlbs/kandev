// Package pause implements the Office workspace kill switch
// (docs/specs/office/requirements/workspace-kill-switch.md): a durable,
// workspace-scoped pause record that is authoritative on read, one
// exported gate predicate consulted at every Office launch site, and the
// best-effort halt sweep a confirmed pause triggers.
package pause

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// haltSweepTimeout bounds the halt sweep once it is detached from the
// caller's request context (see Pause), so a sweep stuck on a slow
// dependency doesn't run unbounded after the HTTP response has already
// been written.
const haltSweepTimeout = 30 * time.Second

// maxReasonCodePoints is the trimmed-reason length bound (Unicode code
// points, not bytes — a CJK reason would otherwise cap near 166 characters
// at a byte limit).
const maxReasonCodePoints = 500

// ErrReasonRequired is returned by Pause when the (trimmed) reason is empty.
var ErrReasonRequired = errors.New("pause reason is required")

// ErrReasonTooLong is returned by Pause or Resume when the trimmed reason
// exceeds maxReasonCodePoints Unicode code points.
var ErrReasonTooLong = errors.New("reason exceeds maximum length")

// ErrWorkspaceNotFound is returned by PauseState, Pause, and Resume when
// no workspace exists for the given id (AC-006.9).
var ErrWorkspaceNotFound = errors.New("workspace not found")

// ErrPauseContended is returned by Pause when a resume commits between
// this request's own insert-retry-once attempts, leaving no active pause
// record for either attempt to observe or return (AC-001.3's residual
// three-way race). The caller maps this to 409 with paused:false and no
// reason, distinct from the ordinary blocked-caller 409.
var ErrPauseContended = errors.New("pause request lost to a concurrent resume")

// Repository is the persistence surface Service needs. Defined locally
// (rather than importing a concrete type) per this codebase's narrow-
// consumer-interface convention; satisfied structurally by
// *office/repository/sqlite.Repository.
type Repository interface {
	GetActiveWorkspacePause(ctx context.Context, workspaceID string) (*models.WorkspacePause, error)
	CreateWorkspacePauseWithActivity(ctx context.Context, pause *models.WorkspacePause, activity *models.ActivityEntry) error
	ReleaseWorkspacePauseWithActivity(ctx context.Context, id, workspaceID, releasedBy, releasedByKind, releasedReason string) (bool, error)
	CreateActivityEntry(ctx context.Context, entry *models.ActivityEntry) error
	ListInflightRunsForWorkspace(ctx context.Context, workspaceID string) ([]models.InflightRun, error)
	ListLiveOfficeTaskIDsForWorkspace(ctx context.Context, workspaceID string) ([]string, error)
	ListLiveRoutineTaskIDsForWorkspace(ctx context.Context, workspaceID string) ([]string, error)
	ListLiveRunSessionsForWorkspace(ctx context.Context, workspaceID string) ([]models.RunSession, error)
	RequestRunSessionCancellation(ctx context.Context, sessionID string) (bool, error)
	FinishRunSession(ctx context.Context, sessionID string, state models.RunSessionState, errorMessage string) (bool, error)
	CancelRunsForWorkspace(ctx context.Context, runIDs []string, reason string) (int64, error)
	ReleaseCheckoutsForWorkspace(ctx context.Context, runIDs []string) error
}

// TaskCanceller requests cancellation of a task's in-flight execution.
// Already declared as a consumer-side one-method interface twice elsewhere
// in this codebase (office/dashboard, office/service); this is the third.
type TaskCanceller interface {
	CancelTaskExecution(ctx context.Context, taskID string, reason string, force bool) error
}

// RunExecutionStopper stops a run-owned shared-runtime execution by its
// exact execution identity. It is optional in fixtures and older startup
// compositions, but production pause wiring supplies it.
type RunExecutionStopper interface {
	Stop(ctx context.Context, executionID string, reason string) error
}

// AssignmentReplayer replays every task assignment deferred while
// workspaceID was paused (docs/specs/office/requirements/paused-assignment-replay.md).
// Optional in fixtures and older startup compositions, but production
// pause wiring supplies it via SetAssignmentReplayer; nil-safe when unset.
// Declared locally (not importing office/service) per this package's own
// constraint: pause must not import scheduler or service, to avoid an
// import cycle back into this package.
type AssignmentReplayer interface {
	ReplayDeferredAssignments(ctx context.Context, workspaceID string) error
}

// WorkspaceChecker resolves a workspace by id, used only for the
// existence check every pause/resume/read performs (AC-006.9). No Office
// table carries a foreign key to workspaces(id), so this check-then-act is
// the only enforcement of workspace identity in this feature.
type WorkspaceChecker interface {
	GetWorkspace(ctx context.Context, id string) (*taskmodels.Workspace, error)
}

// Service owns the office_workspace_pauses record, the gate read, the
// halt sweep, and the HTTP handlers (handler.go). It is the only writer
// of office_workspace_pauses.
type Service struct {
	repo       Repository
	canceller  TaskCanceller
	runStopper RunExecutionStopper
	workspaces WorkspaceChecker
	replayer   AssignmentReplayer
	logger     *logger.Logger
}

// NewService constructs the pause service.
func NewService(repo Repository, canceller TaskCanceller, workspaces WorkspaceChecker, log *logger.Logger) *Service {
	return &Service{repo: repo, canceller: canceller, workspaces: workspaces, logger: log}
}

// SetRunExecutionStopper wires the shared runtime stop seam used by the
// workspace halt sweep for taskless Office sessions.
func (s *Service) SetRunExecutionStopper(stopper RunExecutionStopper) {
	s.runStopper = stopper
}

// SetAssignmentReplayer wires the deferred-assignment replay seam Resume
// calls after a successful release.
func (s *Service) SetAssignmentReplayer(replayer AssignmentReplayer) {
	s.replayer = replayer
}

// PauseState is the exported gate predicate every launch site consults.
// It satisfies office/shared.PauseGate structurally. Returns (nil, nil)
// when the workspace is running, the record when paused, and a non-nil
// error when the read itself failed — callers must fail closed on the
// error case, never treat it as "running".
func (s *Service) PauseState(ctx context.Context, workspaceID string) (*models.WorkspacePause, error) {
	return s.repo.GetActiveWorkspacePause(ctx, workspaceID)
}

// normalizeReason trims a reason and enforces the shared length bound.
// required controls whether an empty trimmed value is rejected (pause) or
// accepted as "" (resume, AC-004.8/-004.9).
func normalizeReason(raw string, required bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if required {
			return "", ErrReasonRequired
		}
		return "", nil
	}
	if utf8.RuneCountInString(trimmed) > maxReasonCodePoints {
		return "", ErrReasonTooLong
	}
	return trimmed, nil
}

// PauseResult is what Pause returns on every non-error path: the active
// pause record (the caller's own request if it won, or the pre-existing
// one on a repeat pause) and the halt sweep's counts.
type PauseResult struct {
	Pause *models.WorkspacePause
	Sweep SweepResult
}

// Pause verifies the workspace exists, validates the reason, resolves the
// actor, creates the pause record (or discovers it is already paused),
// and runs the halt sweep. See docs/specs/office/system-design/
// workspace-kill-switch-01.md "### Pause" for the full control flow this
// mirrors step for step, including the insert-retry-once contended path.
func (s *Service) Pause(ctx context.Context, workspaceID, reason, actorID, actorKind string) (*PauseResult, error) {
	if err := s.checkWorkspaceExists(ctx, workspaceID); err != nil {
		return nil, err
	}
	trimmedReason, err := normalizeReason(reason, true)
	if err != nil {
		return nil, err
	}

	active, err := s.attemptPause(ctx, workspaceID, trimmedReason, actorID, actorKind)
	if err != nil {
		return nil, err
	}

	// The pause record is already durable at this point. Detach the sweep
	// from the caller's request context (Gin cancels it on client
	// disconnect) so an operator who has already gone away doesn't
	// silently truncate the cancellations it's about to make.
	sweepCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), haltSweepTimeout)
	defer cancel()
	sweep := s.runHaltSweep(sweepCtx, workspaceID)
	return &PauseResult{Pause: active, Sweep: sweep}, nil
}

// attemptPause performs the insert-retry-once dance: try the insert; on a
// uniqueness violation, re-read the active record. A re-read that itself
// finds nothing means a resume raced in between, so retry the whole
// sequence exactly once more before surfacing ErrPauseContended. The
// lost-race noop is logged here, only once the retry is exhausted — a
// no-row re-read on attempt 1 that then succeeds on attempt 2 is not a
// noop, it's a successful pause, and must not also emit one.
func (s *Service) attemptPause(ctx context.Context, workspaceID, reason, actorID, actorKind string) (*models.WorkspacePause, error) {
	for attempt := 0; attempt < 2; attempt++ {
		active, done, err := s.tryPauseOnce(ctx, workspaceID, reason, actorID, actorKind)
		if err != nil {
			return nil, err
		}
		if done {
			return active, nil
		}
	}
	s.logNoop(ctx, workspaceID, actorID, actorKind, "pause", reason, noopCauseLostRace)
	return nil, ErrPauseContended
}

// tryPauseOnce is one insert-or-discover attempt. done=false means the
// caller should retry (a resume raced the re-read); done=true with a nil
// error and non-nil pause means a result was reached.
func (s *Service) tryPauseOnce(ctx context.Context, workspaceID, reason, actorID, actorKind string) (*models.WorkspacePause, bool, error) {
	candidate := &models.WorkspacePause{
		WorkspaceID:   workspaceID,
		Reason:        reason,
		CreatedBy:     actorID,
		CreatedByKind: actorKind,
	}
	activity := &models.ActivityEntry{
		WorkspaceID: workspaceID,
		ActorType:   models.ActivityActorType(actorKind),
		ActorID:     actorID,
		Action:      models.ActivityActionWorkspacePaused,
		TargetType:  models.ActivityTargetWorkspace,
		TargetID:    workspaceID,
		Details:     reason,
	}
	err := s.repo.CreateWorkspacePauseWithActivity(ctx, candidate, activity)
	if err == nil {
		pauseCreatedTotal.Add(1)
		return candidate, true, nil
	}
	if !errors.Is(err, sqlite.ErrWorkspaceAlreadyPaused) {
		return nil, false, fmt.Errorf("create workspace pause: %w", err)
	}

	active, readErr := s.repo.GetActiveWorkspacePause(ctx, workspaceID)
	if readErr != nil {
		return nil, false, fmt.Errorf("re-read active pause: %w", readErr)
	}
	if active != nil {
		s.logNoop(ctx, workspaceID, actorID, actorKind, "pause", reason, noopCauseAlreadyPaused)
		return active, true, nil
	}
	// No active record: a resume raced this insert. The caller retries
	// once; attemptPause logs the lost-race noop only if that retry is
	// also exhausted, since a successful retry means this wasn't a noop.
	return nil, false, nil
}

// Cause values for a workspace_pause_noop entry's structured Details,
// naming why the request committed nothing (system-design-02.md's
// Observability section).
const (
	noopCauseAlreadyPaused = "already_paused"
	noopCauseLostRace      = "lost_race"
	noopCauseNotPaused     = "not_paused"
)

// noopDetails is the JSON shape written to a workspace_pause_noop entry's
// Details column: the requested operation, the caller's own (possibly
// empty, for resume) reason, and why nothing committed.
type noopDetails struct {
	RequestedOp string `json:"requested_op"`
	Reason      string `json:"reason"`
	Cause       string `json:"cause"`
}

// logNoop writes a standalone (non-transactional, best-effort)
// workspace_pause_noop activity entry for a request that changed nothing:
// a repeat pause, an insert that lost to a concurrent resume, or a resume
// on an already-running workspace.
func (s *Service) logNoop(ctx context.Context, workspaceID, actorID, actorKind, requestedOp, reason, cause string) {
	details, err := json.Marshal(noopDetails{RequestedOp: requestedOp, Reason: reason, Cause: cause})
	if err != nil {
		s.logger.Error("failed to encode pause no-op activity details",
			zap.String("workspace_id", workspaceID), zap.Error(err))
		return
	}
	entry := &models.ActivityEntry{
		WorkspaceID: workspaceID,
		ActorType:   models.ActivityActorType(actorKind),
		ActorID:     actorID,
		Action:      models.ActivityActionWorkspacePauseNoop,
		TargetType:  models.ActivityTargetWorkspace,
		TargetID:    workspaceID,
		Details:     string(details),
	}
	if err := s.repo.CreateActivityEntry(ctx, entry); err != nil {
		s.logger.Error("failed to log pause no-op activity",
			zap.String("workspace_id", workspaceID), zap.Error(err))
	}
}

// ResumeResult is what Resume returns on every non-error path.
type ResumeResult struct {
	Released bool
}

// Resume verifies the workspace exists, validates the optional reason,
// reads the active record, and (if present) CAS-releases it. Idempotent:
// resuming an unpaused workspace, or losing a release race, both report
// success with Released=false and still write their audit entry
// (AC-005.6, F49 — mirrors Pause's "log, don't return" policy for a
// failed standalone audit write).
func (s *Service) Resume(ctx context.Context, workspaceID, reason, actorID, actorKind string) (*ResumeResult, error) {
	if err := s.checkWorkspaceExists(ctx, workspaceID); err != nil {
		return nil, err
	}
	trimmedReason, err := normalizeReason(reason, false)
	if err != nil {
		return nil, err
	}

	active, err := s.repo.GetActiveWorkspacePause(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read active pause: %w", err)
	}
	if active == nil {
		s.logNoop(ctx, workspaceID, actorID, actorKind, "resume", trimmedReason, noopCauseNotPaused)
		return &ResumeResult{Released: false}, nil
	}

	released, err := s.repo.ReleaseWorkspacePauseWithActivity(
		ctx, active.ID, workspaceID, actorID, actorKind, trimmedReason,
	)
	if err != nil {
		return nil, fmt.Errorf("release workspace pause: %w", err)
	}
	if released {
		pauseReleasedTotal.Add(1)
		s.replayDeferredAssignments(ctx, workspaceID)
	}
	return &ResumeResult{Released: released}, nil
}

// replayDeferredAssignments best-effort replays workspaceID's deferred
// assignments after a successful release. Errors are logged, not
// propagated: Resume has already committed the release, and the recovery
// tick's ReplayPendingDeferredAssignments backstop will pick up anything
// missed here (a nil replayer, a transient failure, or a process restart
// between release and this call).
func (s *Service) replayDeferredAssignments(ctx context.Context, workspaceID string) {
	if s.replayer == nil {
		return
	}
	if err := s.replayer.ReplayDeferredAssignments(ctx, workspaceID); err != nil {
		s.logger.Warn("replay deferred assignments after resume failed",
			zap.String("workspace_id", workspaceID), zap.Error(err))
	}
}

// checkWorkspaceExists is the AC-006.9 guard every one of the three
// endpoints performs, because the scope middleware short-circuits when
// authentication is disabled (the default in every shipped profile). Only
// the task service's own not-found sentinel becomes ErrWorkspaceNotFound;
// any other error (a failed read, a cancelled context) propagates so the
// caller's default branch reports it as a 500, not a false 404.
func (s *Service) checkWorkspaceExists(ctx context.Context, workspaceID string) error {
	if _, err := s.workspaces.GetWorkspace(ctx, workspaceID); err != nil {
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			return ErrWorkspaceNotFound
		}
		return fmt.Errorf("check workspace exists: %w", err)
	}
	return nil
}
