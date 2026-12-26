package lifecycle

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type startupNoticeResolution struct {
	sessionID      string
	attemptKey     string
	requestedModel string
	confirmedModel string
}

type startupNoticeDeliveryRepository struct {
	recordingAgentDeliveryRepository
	mu              sync.Mutex
	decisions       []models.SessionNoticeVisibilityDecision
	ordinaryEvents  []models.AgentDeliveryEvent
	projectErr      error
	resolveErr      error
	resolveCalls    int
	resolveFailures int
	resolveBlock    chan struct{}
	resolved        []startupNoticeResolution
	exposed         []models.SessionNotice
}

type startupNoticePublications struct {
	mu      sync.Mutex
	notices []models.SessionNotice
}

func (p *startupNoticePublications) add(notice models.SessionNotice) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.notices = append(p.notices, notice)
}

func (p *startupNoticePublications) snapshot() []models.SessionNotice {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]models.SessionNotice(nil), p.notices...)
}

func (p *startupNoticePublications) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.notices)
}

func (r *startupNoticeDeliveryRepository) resolvedCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.resolved)
}

func (r *startupNoticeDeliveryRepository) resolveCallCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.resolveCalls
}

func (r *startupNoticeDeliveryRepository) ProjectSessionNoticeEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
) (models.SessionNoticeProjection, error) {
	if event != nil {
		r.mu.Lock()
		copy := *event
		copy.Payload = append([]byte(nil), event.Payload...)
		r.ordinaryEvents = append(r.ordinaryEvents, copy)
		r.mu.Unlock()
	}
	if r.projectErr != nil {
		return models.SessionNoticeProjection{}, r.projectErr
	}
	return models.SessionNoticeProjection{
		Changed: true,
		Notice:  models.SessionNotice{Key: "receipt:stream:1"},
	}, nil
}

func (r *startupNoticeDeliveryRepository) ProjectSessionNoticeEventWithVisibility(
	_ context.Context,
	_ *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
	decision models.SessionNoticeVisibilityDecision,
) (models.SessionNoticeProjection, error) {
	r.mu.Lock()
	r.decisions = append(r.decisions, decision)
	r.mu.Unlock()
	if r.projectErr != nil {
		return models.SessionNoticeProjection{}, r.projectErr
	}
	if decision.Pending || decision.Suppress {
		return models.SessionNoticeProjection{Withheld: true}, nil
	}
	return models.SessionNoticeProjection{
		Changed: true,
		Notice:  models.SessionNotice{Key: "receipt:stream:1"},
	}, nil
}

func (r *startupNoticeDeliveryRepository) ResolveSessionNoticeAttempt(
	ctx context.Context,
	sessionID, attemptKey, requestedModel, confirmedModel string,
) ([]models.SessionNotice, error) {
	r.mu.Lock()
	r.resolveCalls++
	failures := r.resolveFailures
	if failures > 0 {
		r.resolveFailures--
	}
	exposed := append([]models.SessionNotice(nil), r.exposed...)
	resolveErr := r.resolveErr
	block := r.resolveBlock
	r.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if failures > 0 {
		return nil, errors.New("injected resolve failure")
	}
	r.mu.Lock()
	r.resolved = append(r.resolved, startupNoticeResolution{
		sessionID: sessionID, attemptKey: attemptKey,
		requestedModel: requestedModel, confirmedModel: confirmedModel,
	})
	r.mu.Unlock()
	return exposed, resolveErr
}

// @covers AC-AGENTS-ACP-SESSION-EVENTS-003.9 AC-AGENTS-ACP-SESSION-EVENTS-003.10 AC-AGENTS-ACP-SESSION-EVENTS-003.11 AC-AGENTS-ACP-SESSION-EVENTS-003.12
func TestStartupModelWarningSettlement(t *testing.T) {
	t.Run("confirmed recorded model hides the occurrence", func(t *testing.T) {
		execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		require.Equal(t, []models.SessionNoticeVisibilityDecision{{
			Pending: true, Token: token, AttemptKey: "attempt-1", RecordedModel: "model-a",
		}}, repo.decisions)
		require.Empty(t, published.snapshot())

		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-a"))
		require.Equal(t, []startupNoticeResolution{{
			sessionID: "session-1", attemptKey: "attempt-1",
			requestedModel: "model-a", confirmedModel: "model-a",
		}}, repo.resolved)
		require.Empty(t, published.snapshot())
	})

	t.Run("mismatched confirmation exposes the original warning once", func(t *testing.T) {
		execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
		repo.exposed = []models.SessionNotice{{
			Key: "receipt:stream:1",
			SessionNotice: streams.SessionNotice{
				AgentType: "codex-acp", Severity: streams.SessionNoticeWarning,
				Title: codexStartupWarningTitle("model-a", "model-b"),
				StartupModel: &streams.SessionNoticeStartupModel{
					RecordedModel: "model-a", StartingModel: "model-b",
				},
			},
		}}
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-c"))
		require.Equal(t, []startupNoticeResolution{{
			sessionID: "session-1", attemptKey: "attempt-1",
			requestedModel: "model-a", confirmedModel: "",
		}}, repo.resolved)
		require.Len(t, published.snapshot(), 1)
		require.Nil(t, published.snapshot()[0].StartupModel, "internal evidence must not reach the browser")
	})

	t.Run("deferred confirmation resolves a projection that settled in flight", func(t *testing.T) {
		execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
		decision := execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-a", StartingModel: "model-b",
		}, "", "", false)
		require.True(t, decision.Pending)
		_, ready := execution.settleStartupModelNoticeWindow(token, startupProof("model-a"))
		require.False(t, ready, "an in-flight projection defers settlement")

		settlement, ready := execution.finishStartupModelNoticeProjection(token, decision.AttemptKey, true)
		require.True(t, ready)
		manager.streamManager.resolveStartupModelNoticesWithRetry(context.Background(), execution, settlement)
		require.Equal(t, []startupNoticeResolution{{
			sessionID: "session-1", attemptKey: "attempt-1",
			requestedModel: "model-a", confirmedModel: "model-a",
		}}, repo.resolved)
		require.Empty(t, published.snapshot())
	})

	t.Run("prompt dispatch exposes a warning without confirmation", func(t *testing.T) {
		execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
		repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		manager.closeStartupModelNotices(context.Background(), execution, token)
		require.Equal(t, []startupNoticeResolution{{
			sessionID: "session-1", attemptKey: "attempt-1", requestedModel: "model-a",
		}}, repo.resolved)
		require.Len(t, published.snapshot(), 1)

		manager.closeStartupModelNotices(context.Background(), execution, token)
		require.Len(t, repo.resolved, 1, "the close decision is final")
	})

	t.Run("projection failure can retry and settle once", func(t *testing.T) {
		execution, manager, repo, _, token := newStartupNoticeHarness(t, "model-a")
		repo.projectErr = errors.New("projection failed")
		require.Error(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		repo.projectErr = nil
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		require.Len(t, repo.decisions, 2)
		require.True(t, repo.decisions[0].Pending)
		require.True(t, repo.decisions[1].Pending)

		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-a"))
		require.Equal(t, 1, repo.resolvedCount())
		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-a"))
		require.Len(t, repo.resolved, 1, "settlement is idempotent")
	})

	t.Run("late receipts use the settled decision for the same attempt", func(t *testing.T) {
		execution, manager, repo, _, token := newStartupNoticeHarness(t, "model-a")
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-a"))

		decision := execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-a", StartingModel: "model-b",
		}, "", "", false)
		require.True(t, decision.Suppress)
		decision = execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-z", StartingModel: "model-b",
		}, "", "", false)
		require.False(t, decision.Suppress, "a different recorded model stays visible")
		require.False(t, decision.Pending)

		// Once prompt dispatch or ready closes admission, a live advisory keeps
		// normal delivery; only a replayed occurrence with positive same-attempt
		// provenance can reuse the completed decision.
		execution.closeStartupModelNoticeWindow(token)
		decision = execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-a", StartingModel: "model-b",
		}, "", "", false)
		require.False(t, decision.Suppress)
		require.False(t, decision.Pending)
		decision = execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-a", StartingModel: "model-b",
		}, "", "", true)
		require.False(t, decision.Suppress, "recovery without an attempt ID is not provenance")
		decision = execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-a", StartingModel: "model-b",
		}, "attempt-1", "", true)
		require.True(t, decision.Suppress)
		decision = execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-a", StartingModel: "model-b",
		}, "attempt-old", "", true)
		require.False(t, decision.Suppress, "another attempt cannot borrow the proof")

		// A new attempt starts a fresh window and cannot borrow the old proof.
		execution.ResumeAttemptID = "attempt-2"
		execution.beginStartupModelNoticeWindow("model-z")
		decision = execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
			RecordedModel: "model-z", StartingModel: "model-b",
		}, "", "", false)
		require.True(t, decision.Pending)
		require.Equal(t, "attempt-2", decision.AttemptKey)
	})

	t.Run("staged resume warning delivered after ready", func(t *testing.T) {
		execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
		execution.acceptStartupModelNoticeOrigin(token, "attachment-1")
		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-a"))
		manager.closeStartupModelNotices(context.Background(), execution, token)

		staged := startupNoticePrepared(t, "model-a")
		staged.event.OperationID = "attachment-1"
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, staged))
		require.Equal(t, []models.SessionNoticeVisibilityDecision{{
			Suppress: true, Token: token, AttemptKey: "attempt-1", RecordedModel: "model-a",
		}}, repo.decisions)
		require.Empty(t, published.snapshot(), "a delayed startup occurrence must not appear")
	})

	t.Run("post-ready warning without matching origin stays visible", func(t *testing.T) {
		execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
		execution.acceptStartupModelNoticeOrigin(token, "attachment-1")
		manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-a"))
		manager.closeStartupModelNotices(context.Background(), execution, token)
		repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}

		for _, origin := range []string{"", "attachment-old"} {
			prepared := startupNoticePrepared(t, "model-a")
			prepared.event.OperationID = origin
			require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
				repo, prepared))
		}
		require.Empty(t, repo.decisions, "missing or stale origin cannot reuse the decision")
		require.Len(t, published.snapshot(), 2, "identical later advice keeps normal delivery")
	})

	t.Run("delayed warning stays visible without confirmed proof", func(t *testing.T) {
		for name, settle := range map[string]bool{
			"unresolved":      false,
			"different model": true,
		} {
			t.Run(name, func(t *testing.T) {
				execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
				execution.acceptStartupModelNoticeOrigin(token, "attachment-1")
				if settle {
					manager.settleStartupModelNotices(context.Background(), execution, token, startupProof("model-c"))
				}
				manager.closeStartupModelNotices(context.Background(), execution, token)
				repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}

				staged := startupNoticePrepared(t, "model-a")
				staged.event.OperationID = "attachment-1"
				require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
					repo, staged))
				require.Empty(t, repo.decisions)
				require.Len(t, published.snapshot(), 1)
			})
		}
	})

	t.Run("replaced origin before successor settlement stays visible", func(t *testing.T) {
		for name, bindSuccessor := range map[string]bool{
			"before accepted origin": false,
			"after accepted origin":  true,
		} {
			t.Run(name, func(t *testing.T) {
				execution, manager, repo, published, second := newReplacedStartupNoticeHarness(t)
				if bindSuccessor {
					execution.acceptStartupModelNoticeOrigin(second, "attachment-2")
				}

				stale := startupNoticePrepared(t, "model-a")
				stale.event.OperationID = "attachment-1"
				require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
					repo, stale))
				require.Empty(t, repo.decisions,
					"a retired origin must not enter the successor window")
				require.Len(t, published.snapshot(), 1)
			})
		}
	})

	t.Run("replaced origin after successor settlement before close stays visible", func(t *testing.T) {
		execution, manager, repo, published, second := newReplacedStartupNoticeHarness(t)
		execution.acceptStartupModelNoticeOrigin(second, "attachment-2")
		manager.settleStartupModelNotices(context.Background(), execution, second, startupProof("model-a"))

		stale := startupNoticePrepared(t, "model-a")
		stale.event.OperationID = "attachment-1"
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, stale))
		require.Empty(t, repo.decisions,
			"a retired origin cannot reuse the successor settlement")
		require.Len(t, published.snapshot(), 1)

		matching := startupNoticePrepared(t, "model-a")
		matching.event.OperationID = "attachment-2"
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, matching))
		require.Equal(t, []models.SessionNoticeVisibilityDecision{{
			Suppress: true, Token: second, AttemptKey: "attempt-2", RecordedModel: "model-a",
		}}, repo.decisions)
		require.Len(t, published.snapshot(), 1, "the surviving operation still reuses its decision")
	})

	t.Run("matching successor origin stays timely before settlement", func(t *testing.T) {
		for name, bindSuccessor := range map[string]bool{
			"before accepted origin": false,
			"after accepted origin":  true,
		} {
			t.Run(name, func(t *testing.T) {
				execution, manager, repo, _, second := newReplacedStartupNoticeHarness(t)
				if bindSuccessor {
					execution.acceptStartupModelNoticeOrigin(second, "attachment-2")
				}

				matching := startupNoticePrepared(t, "model-a")
				matching.event.OperationID = "attachment-2"
				require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
					repo, matching))
				require.Equal(t, []models.SessionNoticeVisibilityDecision{{
					Pending: true, Token: second, AttemptKey: "attempt-2", RecordedModel: "model-a",
				}}, repo.decisions)
			})
		}
	})

	t.Run("untagged startup notice keeps pending admission", func(t *testing.T) {
		execution, manager, repo, _, second := newReplacedStartupNoticeHarness(t)
		execution.acceptStartupModelNoticeOrigin(second, "attachment-2")
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		require.Equal(t, []models.SessionNoticeVisibilityDecision{{
			Pending: true, Token: second, AttemptKey: "attempt-2", RecordedModel: "model-a",
		}}, repo.decisions)
	})

	t.Run("replaced origin after close stays visible", func(t *testing.T) {
		execution, manager, repo, published, second := newReplacedStartupNoticeHarness(t)
		execution.acceptStartupModelNoticeOrigin(second, "attachment-2")
		manager.settleStartupModelNotices(context.Background(), execution, second, startupProof("model-a"))
		manager.closeStartupModelNotices(context.Background(), execution, second)

		stale := startupNoticePrepared(t, "model-a")
		stale.event.OperationID = "attachment-1"
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, stale))
		require.Empty(t, repo.decisions)
		require.Len(t, published.snapshot(), 1)

		matching := startupNoticePrepared(t, "model-a")
		matching.event.OperationID = "attachment-2"
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, matching))
		require.Equal(t, []models.SessionNoticeVisibilityDecision{{
			Suppress: true, Token: second, AttemptKey: "attempt-2", RecordedModel: "model-a",
		}}, repo.decisions)
		require.Len(t, published.snapshot(), 1, "the surviving operation still reuses its decision")
	})

	t.Run("empty request or missing evidence keeps ordinary delivery", func(t *testing.T) {
		execution, manager, repo, _, _ := newStartupNoticeHarness(t, "")
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, startupNoticePrepared(t, "model-a")))
		require.Empty(t, repo.decisions)
		execution.beginStartupModelNoticeWindow("model-a")
		prepared := startupNoticePrepared(t, "model-a")
		prepared.event.SessionNotice.StartupModel = nil
		require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
			repo, prepared))
		require.Empty(t, repo.decisions)
	})
}

func TestStartupModelWarningSettlementRetriesResolutionFailure(t *testing.T) {
	execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
	repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}
	require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
		repo, startupNoticePrepared(t, "model-a")))
	repo.resolveFailures = 1
	manager.closeStartupModelNotices(context.Background(), execution, token)
	require.Eventually(t, func() bool {
		return repo.resolvedCount() == 1 && published.count() == 1
	}, time.Second, 5*time.Millisecond)
	require.GreaterOrEqual(t, repo.resolveCallCount(), 2)
}

func TestStartupModelWarningRetriesContinueAfterScheduledAttempts(t *testing.T) {
	execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
	repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}
	require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
		repo, startupNoticePrepared(t, "model-a")))
	repo.resolveFailures = 4
	manager.streamManager.startupNoticeRetryDelays = []time.Duration{time.Millisecond}
	manager.streamManager.startupNoticeRetryInterval = time.Millisecond
	manager.closeStartupModelNotices(context.Background(), execution, token)
	require.Eventually(t, func() bool {
		return repo.resolvedCount() == 1 && published.count() == 1
	}, 2*time.Second, 5*time.Millisecond)
	require.GreaterOrEqual(t, repo.resolveCallCount(), 5)
}

func TestStartupModelWarningFinalProjectionFailureReleasesEarlierRows(t *testing.T) {
	execution, manager, repo, published, token := newStartupNoticeHarness(t, "model-a")
	repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}
	require.NoError(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
		repo, startupNoticePrepared(t, "model-a")))

	repo.projectErr = errors.New("final projection failed")
	require.Error(t, manager.streamManager.processSessionNotice(context.Background(), execution, nil,
		repo, startupNoticePrepared(t, "model-a")))
	repo.projectErr = nil
	repo.resolveFailures = 1
	manager.closeStartupModelNotices(context.Background(), execution, token)
	require.Eventually(t, func() bool {
		return repo.resolvedCount() == 1 && published.count() == 1
	}, time.Second, 5*time.Millisecond)
}

func TestStartupModelWarningSettlementSkipsResolverWithoutPendingRows(t *testing.T) {
	execution, manager, repo, _, token := newStartupNoticeHarness(t, "model-a")
	repo.resolveBlock = make(chan struct{})
	manager.closeStartupModelNotices(context.Background(), execution, token)
	require.Zero(t, repo.resolveCallCount(), "a window with no admitted rows must not take the session write lock")

	execution.beginStartupModelNoticeWindow("model-b")
	manager.settleStartupModelNotices(context.Background(), execution,
		execution.currentStartupNoticeToken(), startupProof("model-b"))
	require.Zero(t, repo.resolveCallCount())
}

func TestStartupModelWarningReleaseOnExecutionRemoval(t *testing.T) {
	execution, manager, repo, published, _ := newStartupNoticeHarness(t, "model-a")
	repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}
	decision := execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
		RecordedModel: "model-a", StartingModel: "model-b",
	}, "", "", false)
	require.True(t, decision.Pending)
	_, ready := execution.finishStartupModelNoticeProjection(
		execution.currentStartupNoticeToken(), decision.AttemptKey, true,
	)
	require.False(t, ready)

	owner := &Manager{sessionManager: manager, logger: newTestLogger()}
	owner.releaseStartupModelNotices(execution)
	require.Equal(t, 1, repo.resolvedCount())
	require.Len(t, published.snapshot(), 1)
}

func TestStartupModelWarningCloseIsScopedToOriginatingWindow(t *testing.T) {
	execution, manager, repo, _, first := newStartupNoticeHarness(t, "model-a")
	second := execution.beginStartupModelNoticeWindow("model-b")
	require.NotEqual(t, first, second)
	decision := execution.admitStartupModelNotice(&streams.SessionNoticeStartupModel{
		RecordedModel: "model-b", StartingModel: "model-c",
	}, "", "", false)
	require.True(t, decision.Pending)
	_, ready := execution.finishStartupModelNoticeProjection(second, decision.AttemptKey, true)
	require.False(t, ready, "the window is still open")

	manager.closeStartupModelNotices(context.Background(), execution, first)
	require.Zero(t, repo.resolveCallCount(), "a stale close must not touch the successor window")
	manager.settleStartupModelNotices(context.Background(), execution, first, startupProof("model-b"))
	require.Zero(t, repo.resolveCallCount())

	repo.exposed = []models.SessionNotice{{Key: "receipt:stream:1"}}
	manager.closeStartupModelNotices(context.Background(), execution, second)
	require.Equal(t, 1, repo.resolvedCount())
}

func TestStartupModelWarningProofAuthority(t *testing.T) {
	displayOnly := startupModelProofFromState(&CachedModelState{
		CurrentModelID: "model-b", ConfigOptionsDisplayOnly: true,
		ConfigSource: streams.ConfigOptionsSourceProviderUpdate,
	}, 0)
	require.False(t, displayOnly.valid)

	unverified := startupModelProofFromState(&CachedModelState{
		CurrentModelID: "model-b",
	}, 0)
	require.False(t, unverified.valid, "a catalog-only current model is not provider proof")

	authoritative := startupModelProofFromState(&CachedModelState{
		CurrentModelID: "model-b", SessionSettingsGeneration: 6,
		ConfigSource: streams.ConfigOptionsSourceProviderResponse,
	}, 0)
	require.True(t, authoritative.valid)

	stale := startupModelProofFromState(&CachedModelState{
		CurrentModelID: "model-b", SessionSettingsGeneration: 3,
		ConfigSource: streams.ConfigOptionsSourceProviderResponse,
	}, 5)
	require.False(t, stale.valid)

	earlier := startupModelProof{model: "model-a", generation: 5, valid: true}
	require.Equal(t, startupModelProof{},
		mergeStartupModelProofs(earlier,
			startupModelProof{model: "model-b", generation: 6, valid: true}),
		"newer conflicting evidence invalidates the proof")
	require.Equal(t, earlier, mergeStartupModelProofs(earlier,
		startupModelProof{model: "model-b", generation: 3, valid: true}),
		"a stale baseline cannot override the correlated response")
	require.Equal(t, startupModelProof{model: "model-a", generation: 6, valid: true},
		mergeStartupModelProofs(earlier, startupModelProof{model: "model-a", generation: 6, valid: true}))
}

func TestStartupModelWarningSelectionProofRejectsDisplayOnlyState(t *testing.T) {
	selection := startupModelSelection{
		configuration: streams.ConfigurationResult{
			Confirmed: true, Effective: "model-a",
			ModelState: &streams.SessionModelState{ConfigOptionsDisplayOnly: true},
		},
	}
	require.False(t, startupModelProofFromSelection(selection).valid)
}

func startupProof(model string) startupModelProof {
	return startupModelProof{model: model, valid: true}
}

func newStartupNoticeHarness(
	t *testing.T,
	requestedModel string,
) (*AgentExecution, *SessionManager, *startupNoticeDeliveryRepository, *startupNoticePublications, uint64) {
	t.Helper()
	execution := &AgentExecution{
		ID: "execution-1", TaskID: "task-1", SessionID: "session-1",
		ResumeAttemptID: "attempt-1",
	}
	token := execution.beginStartupModelNoticeWindow(requestedModel)
	repo := &startupNoticeDeliveryRepository{}
	published := &startupNoticePublications{}
	manager := NewStreamManager(newTestLogger(), StreamCallbacks{
		OnSessionNotice: func(_ context.Context, _ *AgentExecution, notice models.SessionNotice) {
			published.add(notice)
		},
	}, nil, nil)
	manager.startupNoticeRetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(manager.Wait)
	manager.setAgentDeliveryRepository(repo)
	return execution, &SessionManager{streamManager: manager, logger: newTestLogger()}, repo, published, token
}

func newReplacedStartupNoticeHarness(
	t *testing.T,
) (*AgentExecution, *SessionManager, *startupNoticeDeliveryRepository, *startupNoticePublications, uint64) {
	t.Helper()
	execution, manager, repo, published, first := newStartupNoticeHarness(t, "model-a")
	execution.acceptStartupModelNoticeOrigin(first, "attachment-1")
	manager.settleStartupModelNotices(context.Background(), execution, first, startupProof("model-a"))
	manager.closeStartupModelNotices(context.Background(), execution, first)
	execution.ResumeAttemptID = "attempt-2"
	second := execution.beginStartupModelNoticeWindow("model-a")
	return execution, manager, repo, published, second
}

func startupNoticePrepared(t *testing.T, recordedModel string) preparedAgentEvent {
	t.Helper()
	notice := &streams.SessionNotice{
		AgentType: "codex-acp", Severity: streams.SessionNoticeWarning,
		Title: codexStartupWarningTitle(recordedModel, "model-b"),
		StartupModel: &streams.SessionNoticeStartupModel{
			RecordedModel: recordedModel, StartingModel: "model-b",
		},
	}
	return preparedAgentEvent{
		event:               agentctl.AgentEvent{Type: streams.EventTypeSessionNotice, SessionNotice: notice},
		durableEvent:        &models.AgentDeliveryEvent{StreamID: "stream", Sequence: 1},
		skipAcknowledgement: true,
	}
}

func codexStartupWarningTitle(recorded, starting string) string {
	return "This session was recorded with model `" + recorded +
		"` but is resuming with `" + starting + "`. Consider switching back to `" +
		recorded + "` as it may affect Codex performance."
}
