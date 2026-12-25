package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/common/modelcatalog"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const (
	catalogRefreshPageSize    = 128
	catalogRefreshConcurrency = 2
)

var errCatalogPublication = errors.New("session catalog publication could not be completed")

type catalogRefreshStore interface {
	ListCatalogRefreshSessions(context.Context, string, string, int) ([]*models.TaskSession, error)
	PublishSessionCatalog(context.Context, string, string, string, any, sessioncatalog.Observation) (*sessioncatalog.Observation, error)
}

// catalogRefreshRuntime is the lifecycle-owned capability the publisher uses.
// The target of a task probe is always derived from the execution's runtime.
type catalogRefreshRuntime interface {
	CurrentCatalogSavedSource(context.Context, string) (string, error)
	CatalogRefreshExecution(context.Context, string, string) (sessioncatalog.ExecutionEvidence, error)
	DiscoverTaskCatalogCandidates(context.Context, string, sessioncatalog.Owner) (sessioncatalog.TaskProbeReply, error)
}

// catalogCommit runs a write behind the saved-source fences captured by the
// settings request: refresh generation, saved mutation, secret and runtime.
type catalogCommit func(context.Context, func() error) error

type catalogRefresh struct {
	service     *Service
	store       catalogRefreshStore
	runtime     catalogRefreshRuntime
	profileID   string
	agentName   string
	savedSource string
	commit      catalogCommit
	failed      atomic.Bool
}

// PublishProfileCatalog runs only after a successful saved-profile probe. That
// probe gates the work but supplies no candidates: each authorized eligible
// host execution is probed in its own sealed context, at most two at a time
// within one bounded request; every other session receives an honest notice.
func (s *Service) PublishProfileCatalog(ctx context.Context, profileID, agentName string, commit func(context.Context, func() error) error) error {
	if profileID == "" || commit == nil {
		return errors.New("invalid catalog publication")
	}
	store, storeOK := s.repo.(catalogRefreshStore)
	runtime, runtimeOK := s.agentManager.(catalogRefreshRuntime)
	if !storeOK || !runtimeOK {
		return errors.New("catalog publication is unavailable")
	}
	// A lookup error is not an empty token: without the saved source no session
	// can be classified, so nothing is listed, probed or written.
	savedSource, err := runtime.CurrentCatalogSavedSource(ctx, profileID)
	if err != nil {
		return errors.Join(errCatalogPublication, err)
	}
	fanout, cancel := context.WithTimeout(ctx, sessioncatalog.TaskProbeFanoutTimeout)
	defer cancel()
	refresh := &catalogRefresh{service: s, store: store, runtime: runtime, profileID: profileID, agentName: agentName, savedSource: savedSource, commit: commit}
	for after := ""; ; {
		if err := fanout.Err(); err != nil {
			return errors.Join(errCatalogPublication, err)
		}
		sessions, err := store.ListCatalogRefreshSessions(fanout, profileID, after, catalogRefreshPageSize)
		if err != nil {
			return errors.Join(errCatalogPublication, err)
		}
		refresh.publishPage(fanout, sessions)
		if len(sessions) < catalogRefreshPageSize {
			break
		}
		after = sessions[len(sessions)-1].ID
	}
	if err := fanout.Err(); err != nil {
		return errors.Join(errCatalogPublication, err)
	}
	if refresh.failed.Load() {
		return errCatalogPublication
	}
	return nil
}

// publishPage authorizes each owning task before any task-side request and
// admits at most catalogRefreshConcurrency sessions; the request owns them all.
func (r *catalogRefresh) publishPage(ctx context.Context, sessions []*models.TaskSession) {
	slots := make(chan struct{}, catalogRefreshConcurrency)
	var wg sync.WaitGroup
	defer wg.Wait()
	for _, session := range sessions {
		if ctx.Err() != nil {
			return
		}
		if err := r.service.authorizeTask(ctx, session.TaskID); err != nil {
			if !catalogAccessDenied(err) && ctx.Err() == nil {
				r.recordFailure(session, catalogPublishReasonAuthorization, err)
			}
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		wg.Add(1)
		go func(session *models.TaskSession) {
			defer wg.Done()
			defer func() { <-slots }()
			if reason, err := r.publishSession(ctx, session); err != nil {
				r.recordFailure(session, reason, err)
			}
		}(session)
	}
}

// recordFailure leaves the publication incomplete and logs only a stable
// category and a sanitized cause.
func (r *catalogRefresh) recordFailure(session *models.TaskSession, reason string, err error) {
	r.failed.Store(true)
	r.service.logger.Warn("session catalog publication failed",
		zap.String("profile_id", r.profileID), zap.String("task_id", session.TaskID),
		zap.String("session_id", session.ID), zap.String("execution_id", session.AgentExecutionID),
		zap.String("reason", reason), zap.String("cause", sessioncatalog.FailureCause(err)))
}

// catalogAccessDenied reports a task access denial: the caller cannot reach
// the task or lacks the scope. Such sessions are filtered without disclosure.
// Any other authorization error, including a not-found answer caused by a
// failed membership or unit-reach lookup, is not a denial and leaves the
// publication incomplete.
func catalogAccessDenied(err error) bool {
	if errors.Is(err, taskservice.ErrAccessLookupUnavailable) {
		return false
	}
	return errors.Is(err, repoerrors.ErrTaskNotFound) || taskservice.IsForbidden(err)
}

// catalogEvidenceExcluded reports a session that left the eligible set or the
// caller's reach after admission: its execution was torn down, its row was
// removed, or the evidence read's own access check resolved a denial. Any
// other evidence error leaves the publication incomplete.
func catalogEvidenceExcluded(err error) bool {
	if errors.Is(err, agentruntime.ErrNoExecutionForSession) || errors.Is(err, models.ErrTaskSessionNotFound) {
		return true
	}
	return catalogAccessDenied(err)
}

// Stable per-session publication failure categories. Logs record a category
// and a sanitized cause, never error text, launch input or catalog content.
const (
	catalogPublishReasonAuthorization = "authorization_failed"
	catalogPublishReasonEvidence      = "execution_evidence_failed"
	catalogPublishReasonBusy          = "helper_busy"
	catalogPublishReasonDeadline      = "fanout_deadline"
	catalogPublishReasonCommit        = "commit_failed"
)

func (r *catalogRefresh) publishSession(ctx context.Context, observed *models.TaskSession) (string, error) {
	evidence, err := r.runtime.CatalogRefreshExecution(ctx, observed.ID, r.savedSource)
	if catalogEvidenceExcluded(err) {
		return "", nil
	}
	if err != nil {
		return catalogPublishReasonEvidence, err
	}
	if !evidence.Initialized || evidence.ProfileID != r.profileID || evidence.Owner.ExecutionID != observed.AgentExecutionID {
		return "", nil
	}
	projection, err := r.acquire(ctx, observed.ID, &evidence)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return catalogPublishReasonDeadline, ctxErr
	}
	var accessErr *sessioncatalog.TaskProbeAccessError
	if errors.As(err, &accessErr) {
		return catalogProbeAccessOutcome(accessErr)
	}
	if err != nil {
		return catalogPublishReasonBusy, err
	}
	if err := r.commitSession(ctx, observed, &evidence, projection); err != nil {
		return catalogPublishReasonCommit, err
	}
	return "", nil
}

// catalogProbeAccessOutcome classifies a task probe stopped by its own session
// access check. A resolved denial or a departed session is excluded silently;
// any other failure, including a not-found answer caused by a failed lookup,
// is an authorization failure and never a probe result.
func catalogProbeAccessOutcome(err *sessioncatalog.TaskProbeAccessError) (string, error) {
	if catalogEvidenceExcluded(err.Err) {
		return "", nil
	}
	return catalogPublishReasonAuthorization, err
}

// acquire classifies the actual execution. Only a host process launched under
// the current saved source enters fresh task-side acquisition; remote,
// isolated and unknown executors never receive an automatic probe.
//
// A busy instance and a failed probe access check are the only errors: the
// target produced no result of its own. Recording either as a failed discovery
// would replace the owner's task-owned evidence with a false failure, so the
// caller writes nothing and classifies the session. Neither is retried
// automatically.
func (r *catalogRefresh) acquire(ctx context.Context, sessionID string, evidence *sessioncatalog.ExecutionEvidence) (sessioncatalog.Observation, error) {
	projection := sessioncatalog.Observation{
		Version: 1, ProfileID: r.profileID, Owner: evidence.Owner,
		Disposition: sessioncatalog.DispositionRediscoveryRequired, Reason: sessioncatalog.ReasonContextUnverified,
	}
	switch catalogExecutorLocality(evidence.ExecutorType) {
	case catalogLocalityRemote:
		projection.Reason = sessioncatalog.ReasonExecutorScoped
		return projection, nil
	case catalogLocalityUnknown:
		return projection, nil
	}
	if !evidence.SavedSourceCurrent || evidence.AgentID != r.agentName {
		return projection, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, sessioncatalog.TaskProbeAcquireTimeout)
	defer cancel()
	reply, err := r.runtime.DiscoverTaskCatalogCandidates(probeCtx, sessionID, evidence.Owner)
	var accessErr *sessioncatalog.TaskProbeAccessError
	if errors.Is(err, sessioncatalog.ErrTaskProbeBusy) || errors.As(err, &accessErr) {
		return projection, err
	}
	return taskProbeProjection(projection, reply, err), nil
}

func (r *catalogRefresh) commitSession(ctx context.Context, observed *models.TaskSession, evidence *sessioncatalog.ExecutionEvidence, projection sessioncatalog.Observation) error {
	s := r.service
	lock := s.sessionSettingsSnapshotLock(observed.ID)
	lock.Lock()
	defer lock.Unlock()
	session, err := s.repo.GetTaskSession(ctx, observed.ID)
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.authorizeTask(ctx, session.TaskID); err != nil {
		if catalogAccessDenied(err) || ctx.Err() != nil {
			return nil
		}
		return err
	}
	if session.AgentExecutionID != evidence.Owner.ExecutionID {
		return nil
	}
	prior := session.Metadata[sessioncatalog.MetadataKey]
	if previous, ok := loadCatalogObservation(prior); ok && catalogProjectionMatches(&previous, &projection) {
		return nil
	}
	var stored *sessioncatalog.Observation
	err = r.commit(ctx, func() error {
		if err := s.authorizeTask(ctx, session.TaskID); err != nil {
			if catalogAccessDenied(err) {
				return nil
			}
			return err
		}
		var writeErr error
		stored, writeErr = r.store.PublishSessionCatalog(ctx, session.ID, evidence.Owner.ExecutionID, evidence.ProfileID, prior, projection)
		return writeErr
	})
	if err != nil || stored == nil {
		return err
	}
	return s.publishCatalogObservation(ctx, session.TaskID, session.ID, *stored)
}

type catalogLocality int

const (
	catalogLocalityUnknown catalogLocality = iota
	catalogLocalityHost
	catalogLocalityRemote
)

const catalogExecutorUnknown = "unknown"

// catalogExecutorLocality uses the actual executor. Worktree isolation is not
// container isolation; the legacy local_pc alias is host. Empty is unknown.
func catalogExecutorLocality(executorType string) catalogLocality {
	switch models.ExecutorType(executorType) {
	case models.ExecutorTypeLocal, models.ExecutorTypeWorktree, models.ExecutorType("local_pc"):
		return catalogLocalityHost
	case "", catalogExecutorUnknown:
		return catalogLocalityUnknown
	default:
		return catalogLocalityRemote
	}
}

// taskProbeProjection turns one target's own result into its record. Only a
// complete result supplies candidates; unsupported and failed probes keep an
// honest notice and are never provider startup evidence.
func taskProbeProjection(projection sessioncatalog.Observation, reply sessioncatalog.TaskProbeReply, err error) sessioncatalog.Observation {
	projection.Reason = sessioncatalog.ReasonTaskDiscoveryFailed
	if err != nil {
		return projection
	}
	result := reply.Result
	switch result.Outcome {
	case sessioncatalog.OutcomeUnsupported:
		projection.Reason = sessioncatalog.ReasonTaskDiscoveryUnsupported
		return projection
	case sessioncatalog.OutcomeComplete:
	default:
		return projection
	}
	if sessioncatalog.ValidateDiscovery(&result) != nil || validateCatalogChoices(result.Models.Choices) != nil || validateCatalogChoices(result.Modes.Choices) != nil {
		return projection
	}
	digest, digestErr := catalogProbeDigest(&result)
	if digestErr != nil {
		return projection
	}
	projection.Disposition, projection.Reason = sessioncatalog.DispositionHostCandidates, sessioncatalog.ReasonNewCandidates
	projection.Source, projection.Probe, projection.Digest = sessioncatalog.SourceTaskProbeV1, taskProbeSupport(result), digest
	if result.Models.Present && result.Models.Supported {
		projection.Models, projection.Catalog = result.Models.Choices, result.Models.Catalog
	}
	if result.Modes.Present && result.Modes.Supported {
		projection.Modes = result.Modes.Choices
	}
	return projection
}

// taskProbeSupport keeps only the per-surface support of a task probe. Its
// candidates live once in the record's top-level fields; the digest still
// covers the full result.
func taskProbeSupport(result sessioncatalog.Discovery) *sessioncatalog.Discovery {
	return &sessioncatalog.Discovery{
		Outcome:    result.Outcome,
		Generation: result.Generation,
		Models:     sessioncatalog.Surface{Present: result.Models.Present, Supported: result.Models.Supported},
		Modes:      sessioncatalog.Surface{Present: result.Modes.Present, Supported: result.Modes.Supported},
	}
}

func catalogProbeDigest(result *sessioncatalog.Discovery) (string, error) {
	payload, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func catalogProjectionMatches(previous, next *sessioncatalog.Observation) bool {
	return previous.Result == nil && previous.Digest == next.Digest && previous.Owner == next.Owner &&
		previous.ProfileID == next.ProfileID && previous.Disposition == next.Disposition &&
		previous.Reason == next.Reason && previous.Source == next.Source
}

func loadCatalogObservation(raw any) (sessioncatalog.Observation, bool) {
	var observation sessioncatalog.Observation
	payload, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(payload, &observation) != nil || observation.Version != 1 || observation.Revision == 0 {
		return observation, false
	}
	return observation, true
}

func validateCatalogChoices(choices []sessioncatalog.Choice) error {
	if len(choices) > sessioncatalog.MaxTaskProbeChoices {
		return errors.New("catalog exceeds choice limit")
	}
	for _, choice := range choices {
		if choice.ID == "" || len(choice.ID) > modelcatalog.MaxIDLength || len(choice.Name) > modelcatalog.MaxStringLength || len(choice.Description) > modelcatalog.MaxStringLength {
			return errors.New("invalid catalog choice")
		}
	}
	return nil
}
