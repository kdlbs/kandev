package backendapp

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/registry"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	agentsettingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	automationpkg "github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/common/gitref"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/delivery"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/gitcredentials"
	githubpkg "github.com/kandev/kandev/internal/github"
	jirapkg "github.com/kandev/kandev/internal/jira"
	linearpkg "github.com/kandev/kandev/internal/linear"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/orchestrator"
	executorpkg "github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/secrets"
	sentrypkg "github.com/kandev/kandev/internal/sentry"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/system/queuesettings"
	"github.com/kandev/kandev/internal/system/sessioncapacity"
	systemsettings "github.com/kandev/kandev/internal/system/settings"
	taskchanges "github.com/kandev/kandev/internal/task/changes"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/task/statussummary"
	userservice "github.com/kandev/kandev/internal/user/service"
	userstore "github.com/kandev/kandev/internal/user/store"
	utilitymodels "github.com/kandev/kandev/internal/utility/models"
	utilityservice "github.com/kandev/kandev/internal/utility/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
)

const (
	defaultMainBranch   = "main"
	defaultMasterBranch = "master"
)

const defaultEventNamespace = "default"

func provideOrchestrator(
	ctx context.Context,
	cfg *config.Config,
	log *logger.Logger,
	pool *db.Pool,
	eventBus bus.EventBus,
	taskRepo *sqliterepo.Repository,
	taskSvc *taskservice.Service,
	historyStore *taskchanges.GitHistoryStore,
	authSvc *auth.Service,
	userSvc *userservice.Service,
	lifecycleMgr *lifecycle.Manager,
	agentRegistry *registry.Registry,
	workflowSvc *workflowservice.Service,
	secretStore secrets.SecretStore,
	repoCloner *repoclone.Cloner,
	promptSvc *promptservice.Service,
	githubSvc *githubpkg.Service,
	gitCredentialBroker *gitcredentials.Broker,
	settingsStore *systemsettings.Store,
	sessionCapacityEnvironment sessioncapacity.Environment,
	retryClock *e2eCapacityRetryClock,
	trackers ...*requiredstores.Tracker,
) (*orchestrator.Service, *messageCreatorAdapter, error) {
	if lifecycleMgr == nil {
		return nil, nil, errors.New("lifecycle manager is required: configure agent runtime (docker or standalone)")
	}

	taskRepoAdapter := &taskRepositoryAdapter{repo: taskRepo, svc: taskSvc}
	agentManagerClient := newLifecycleAdapter(lifecycleMgr, agentRegistry, log)

	serviceCfg := orchestrator.DefaultServiceConfig()
	if retryClock != nil {
		serviceCfg.RetryClock = retryClock
	}
	serviceCfg.AutoStartPendingWork = cfg != nil && cfg.Features.AutoStartPendingWork
	serviceCfg.AutoContinueFromHistory = cfg != nil && cfg.Features.AutoContinueFromHistory
	serviceCfg.AutoRetryUnsentRequests = cfg != nil && cfg.Features.AutoRetryUnsentRequests
	serviceCfg.ClaudeBackgroundPromptHandoff =
		cfg != nil && cfg.Features.ClaudeBackgroundPromptHandoff
	serviceCfg.ClaudeMidTurnSteering =
		cfg != nil && cfg.Features.ClaudeMidTurnSteering
	serviceCfg.CodexAppServerEnabled = cfg != nil && cfg.Features.CodexAppServer
	serviceCfg.ProviderKeywordContext = cfg != nil && cfg.Features.ProviderKeywordContext
	sessionCapacityResolution, err := resolveSessionCapacityWithStore(
		settingsStore, sessionCapacityEnvironment, log,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve session capacity settings: %w", err)
	}
	serviceCfg.SessionCapacity = effectiveSessionCapacity(sessionCapacityResolution)
	log.Info("Session capacity initialized",
		zap.Int("ceiling", serviceCfg.SessionCapacity),
		zap.String("source", string(sessionCapacityResolution.Effective.Source)),
		zap.Bool("enabled", sessionCapacityResolution.Effective.Enabled))
	namespace := resolveEventNamespace(cfg)
	serviceCfg.QueueGroup = "orchestrator." + namespace
	busMode := "memory"
	if cfg != nil && strings.TrimSpace(cfg.NATS.URL) != "" {
		busMode = "nats"
	}
	log.Debug("orchestrator queue group resolved",
		zap.String("event_bus", busMode),
		zap.String("event_namespace", namespace),
		zap.String("queue_group", serviceCfg.QueueGroup),
		zap.Int("agent_standalone_port", cfg.Agent.StandalonePort))

	queueRepo, err := messagequeue.NewSQLiteRepository(pool.Writer(), pool.Reader())
	if len(trackers) > 0 && trackers[0] != nil {
		if recordErr := recordRequiredStore(ctx, trackers[0], "message-queue", err); recordErr != nil {
			return nil, nil, fmt.Errorf("message queue store: %w", recordErr)
		}
	}
	if err != nil {
		return nil, nil, fmt.Errorf("init message queue repo: %w", err)
	}
	queueResolution := resolveQueueSettingsWithStore(settingsStore, pool, log, queueConfiguration(cfg))
	queueSettings := queueResolution.Effective
	maxPerSession := queueSettings.MaxPerSession
	mergeEnabled := queueSettings.MergeEnabled
	autoMergeEnabled := queueSettings.AutoMergeEnabled
	msgQueue := messagequeue.NewService(queueRepo, maxPerSession, log)
	msgQueue.SetMergeEnabled(mergeEnabled)
	msgQueue.SetGlobalAutoMergePolicy(queueResolution.Settings.GlobalAutoMergePolicy())
	log.Info("Message queue initialized",
		zap.Int("max_per_session", maxPerSession),
		zap.Bool("merge_enabled", mergeEnabled),
		zap.Bool("auto_merge_enabled", autoMergeEnabled))
	if taskSvc.AttachmentService() == nil && taskSvc.AttachmentRepository() != nil {
		attachmentSvc, attachmentErr := taskservice.NewAttachmentService(
			taskSvc.AttachmentRepository(), cfg.ResolvedHomeDir(), taskSvc.AuthorizeWorkspaceAccess, log,
		)
		if attachmentErr != nil {
			return nil, nil, fmt.Errorf("initialize prompt attachment storage: %w", attachmentErr)
		}
		taskSvc.SetAttachmentService(attachmentSvc)
	}
	if attachmentSvc := taskSvc.AttachmentService(); attachmentSvc != nil {
		attachmentSvc.SetTaskAuthorizer(taskSvc.AuthorizeTaskAccess)
	}

	orchestratorSvc := orchestrator.NewService(serviceCfg, eventBus, agentManagerClient, taskRepoAdapter, taskRepo, userSvc, secretStore, msgQueue, log)
	orchestratorSvc.SetWorkflowCompletionStateStore(taskRepo)
	orchestratorSvc.SetManagedRuntimeSingleUserOwner(singleUserManagedRuntimeOwner(authSvc))
	orchestratorSvc.SetExecutionCapacity(sessionCapacityResolution.Effective)
	orchestratorSvc.SetStartupRecoveryOwnerContextResolver(func(ctx context.Context, ownerID, orgID string) (context.Context, error) {
		return startupRecoveryOwnerContext(ctx, authSvc, ownerID, orgID)
	})
	orchestratorSvc.SetCanvasesEnabled(cfg != nil && cfg.Features.Canvases)
	orchestratorSvc.SetWorkspaceCollaborationEnabled(cfg != nil && cfg.Features.WorkspaceCollaboration)
	orchestratorSvc.SetAgentProfileRecentUseRecorder(userSvc)
	if gitCredentialBroker != nil {
		orchestratorSvc.SetGitHubCredentialBroker(gitCredentialBroker, githubCredentialBrokerEndpoint(cfg))
	}
	orchestratorSvc.SetAttachmentReader(taskSvc.AttachmentService())
	orchestratorSvc.SetLaunchAttachmentClaimer(taskSvc)
	if attachmentSvc := taskSvc.AttachmentService(); attachmentSvc != nil {
		orchestratorSvc.SetSessionAttachmentCleaner(taskSvc)
	}
	orchestratorSvc.SetSessionAttachmentTransferer(taskSvc)
	orchestratorSvc.SetTitleBranchRuntime(lifecycleMgr)
	orchestratorSvc.SetWorkflowProcessObserver(lifecycleMgr)
	if githubSvc != nil {
		orchestratorSvc.SetWorkflowCompletionVerifier(workflowCompletionEvidenceReader{
			tasks: taskSvc, provider: githubSvc,
			candidates: newTaskChangeRequestReader(taskSvc, githubSvc, nil),
		})
		orchestratorSvc.SetTaskGitCredentialPolicyResolver(githubExecutorCredentialPolicyAdapter{service: githubSvc})
		orchestratorSvc.SetPRBaseResolver(githubPRBaseResolver{service: githubSvc})
	}
	taskSvc.SetExecutionStopper(orchestratorSvc)
	// Runtime-aware liveness lets durable cleanup treat a not-found stop for a
	// confirmed-dead local runtime as already stopped instead of retrying forever.
	taskSvc.SetRowLivenessProber(agentManagerClient)
	// The orphan-session sweep preserves stale sessions unless neither a live
	// local execution nor an exact pending remote owner backs them, so a remote
	// conversation remains available for authenticated recovery after restart.
	taskSvc.SetExecutionLivenessChecker(agentManagerClient)
	taskSvc.SetPendingRemoteRecoveryChecker(agentManagerClient.HasPendingRemoteRecovery)
	// The session reconciliation sweep's active-task pass (stall detection and
	// orphaned-session healing) checks local execution liveness through this
	// registry and separately checks exact pending remote ownership above.
	taskSvc.SetSessionExecutionRegistry(agentManagerClient)
	taskSvc.SetContextWindowResetter(orchestratorSvc.ResetContextWindow)
	taskSvc.SetGitArchiveCapture(orchestratorSvc)
	// Automation runs keep their worktrees so they stay repliable, which makes
	// them the one task kind nothing else ever cleans up; the orchestrator needs
	// the manager to enforce the per-automation retention window.
	orchestratorSvc.SetWorktreeManager(lifecycleMgr.WorktreeManager())
	orchestratorSvc.SetTaskLaunchRecoveryService(taskSvc)
	orchestratorSvc.SetWorkspaceRecoveryErrorReporter(taskSvc)
	orchestratorSvc.SetWorkspaceRecoveryStatusReader(taskSvc)

	msgCreator := &messageCreatorAdapter{svc: taskSvc, logger: log}
	if cfg != nil && cfg.Features.NeedsYouInbox {
		msgCreator.duplicates = taskRepo
	}
	orchestratorSvc.SetMessageCreator(msgCreator)
	orchestratorSvc.SetTaskTurnErrorRecorder(taskSvc)
	orchestratorSvc.SetTransientRetryMessageService(taskSvc)
	orchestratorSvc.SetStreamingMessageRetractionService(taskSvc)
	orchestratorSvc.SetSubagentContextRecorder(&subagentContextAdapter{svc: taskSvc})

	orchestratorSvc.SetTurnService(newTurnServiceAdapter(taskSvc))
	turnChangeContent := taskchanges.NewContentService(taskRepo, nil)
	turnChangeContent.SetHistoryStore(historyStore)
	taskSvc.SetTurnChangeContentService(turnChangeContent)
	turnChangeCoordinator := taskchanges.NewCoordinator(taskRepo, taskSvc, userSvc, turnChangeContent, nil)
	turnChangeCoordinator.SetLogger(log.Zap())
	turnChangeCoordinator.SetTurnChangeOperationGuard(runtimeTurnChangeOperationGuard{reader: lifecycleMgr})
	exportLimiter := taskchanges.NewExportLimiter()
	turnChangeCoordinator.SetExportLimiter(exportLimiter)
	turnChangeCoordinator.SetSummaryPublisher(taskSvc)
	turnChangeExportProcessor := taskchanges.NewExportProcessor(taskRepo, turnChangeCoordinator)
	turnChangeExportProcessor.SetClientProvider(runtimeTurnChangeExportProviderAdapter{manager: lifecycleMgr})
	turnChangeExportProcessor.SetSummaryPublisher(taskSvc)
	turnChangeExportProcessor.SetLogger(log.Zap())
	preservationRetrier := taskchanges.NewPreservationRetrier(taskRepo, turnChangeContent,
		func(_ context.Context, sessionID string) (taskchanges.ArchiveClient, func(), error) {
			execution, ok := lifecycleMgr.GetExecutionBySessionID(sessionID)
			if !ok || execution == nil {
				return nil, func() {}, errors.New("turn-change preservation execution is unavailable")
			}
			client, release := execution.AcquireAgentCtlClient()
			if client == nil {
				release()
				return nil, func() {}, errors.New("turn-change preservation client is unavailable")
			}
			return client, release, nil
		},
		func(ctx context.Context, taskID, sessionID, changeSetID string) {
			if err := taskSvc.PublishTurnChangeSummary(ctx, taskID, sessionID, changeSetID); err != nil {
				log.Warn("failed to publish recovered turn-change summary", zap.Error(err))
			}
		}, nil)
	taskSvc.SetTurnChangePreservationRetrier(preservationRetrier)
	taskSvc.SetTurnHistoryCleanup(taskchanges.NewHistoryService(taskRepo, historyStore, nil))
	if ctx != nil {
		context.AfterFunc(ctx, turnChangeExportProcessor.Stop)
		startup.AfterReady(ctx, func() {
			if err := turnChangeCoordinator.ReconcileUnfinished(context.Background()); err != nil {
				log.Warn("failed to reconcile unfinished turn-change captures", zap.Error(err))
			}
			turnChangeExportProcessor.Start(ctx)
		})
	}
	agentruntime.InstallTurnChangeCaptureHandler(
		lifecycleMgr,
		&runtimeTurnChangeCaptureHandler{coordinator: turnChangeCoordinator, publisher: taskSvc},
	)

	// Route orchestrator task.updated events through the task service, which
	// owns the canonical rich payload. Covers workflow transitions, workflow
	// step moves, and the primary-session-set callback below.
	orchestratorSvc.SetTaskEventPublisher(taskSvc)
	// Feeder promotion after an admitted manual move must wait for the
	// orchestrator's task lifecycle. The task service keeps ownership of the
	// candidate filter and promotion rules.
	orchestratorSvc.SetFeederPullReconciler(taskSvc)

	// Let the task service read the live per-session busy substate so it can
	// compute the task-level MOST-ACTIVE-WINS activity aggregate carried on the
	// boot payload and task.updated events.
	taskSvc.SetForegroundActivityProvider(orchestratorSvc)

	// Task dependencies gate every automated launch and drive chain advancement.
	// Wired unconditionally: dependencies are a core Kanban relationship, not an
	// Office feature.
	orchestratorSvc.SetTaskDependencyReader(taskSvc)
	orchestratorSvc.SetBackgroundWorkObserver(taskSvc)
	taskSvc.SetBackgroundWorkActionDispatcher(lifecycleMgr)
	taskSvc.SetWakeupHoldActionDispatcher(orchestratorSvc)

	// Let the task service read the orchestrator's task-level
	// parked_on_background_work OR-aggregate and its own monotonic revision so
	// task.updated events carry it (spec: docs/specs/disambiguate-waiting/spec.md).
	taskSvc.SetTaskParkedProvider(orchestratorSvc)

	// Let the task service stamp status_summary.queued_prompt_count on task
	// list/snapshot payloads (initial-load backstop for the sidebar badge; the
	// status-summary projector keeps the field live between loads).
	taskSvc.SetQueuedPromptCounter(orchestratorSvc.GetMessageQueue())
	// Rebuild task summaries with one current ceiling observation for the whole
	// batch. A failed population read retains queue ownership but leaves the
	// displayed count unavailable.
	taskSvc.SetTaskStatusSummaryLaunchQueueReader(func(ctx context.Context, tasks []*taskmodels.Task) map[string]*statussummary.LaunchQueueSummary {
		observation, observationErr := orchestratorSvc.CurrentSessionCeilingObservation(ctx)
		capacity := &statussummary.LaunchQueueCapacityObservation{
			Policy:             observation.Policy,
			GradeInUse:         observation.GradeInUse,
			GradeLimits:        observation.GradeLimits,
			NeedsConfiguration: observation.NeedsConfiguration,
			InUse:              observation.InUse,
			Limit:              observation.Limit,
			ObservedAt:         observation.ObservedAt,
			Known:              observationErr == nil && observation.Known,
		}
		queues := make(map[string]*statussummary.LaunchQueueSummary, len(tasks))
		for _, task := range tasks {
			if task == nil || task.ID == "" {
				continue
			}
			queues[task.ID] = statussummary.LaunchQueueSummaryFromTaskWithCapacity(task, capacity)
		}
		return queues
	})

	// An explicit deferred-launch discard needs the orchestrator's automation
	// settlement and ceiling-record ownership; the task service keeps the
	// task-write authorization and never learns the record's shape.
	taskSvc.SetDeferredLaunchDiscarder(orchestratorSvc)

	// Per-user scoping for the session-keyed WS actions. The orchestrator
	// resolves sessions through its own repo handle, so it does not inherit the
	// task service's authorize* checks.
	orchestratorSvc.SetSessionAccessChecker(taskSvc.AuthorizeSessionAccess)
	orchestratorSvc.SetSessionControlChecker(func(ctx context.Context, sessionID string) error {
		return taskSvc.AuthorizeSessionScope(ctx, sessionID, authz.ScopeSessionControl)
	})
	// Starting, resuming, steering and dispatching a turn are writes, so they
	// need session.prompt rather than mere reach.
	orchestratorSvc.SetSessionPromptChecker(func(ctx context.Context, sessionID string) error {
		return taskSvc.AuthorizeSessionScope(ctx, sessionID, authz.ScopeSessionPrompt)
	})
	// session.launch is a separate transport from message.add and must enforce
	// the same coordinator attended-only scope upgrade
	// (copilot.md#attended-only): AuthorizeTaskPromptScope requires
	// workspace.manage, not session.prompt, to start a turn on a coordinator
	// conversation task.
	orchestratorSvc.SetTaskPromptChecker(taskSvc.AuthorizeTaskPromptScope)
	orchestratorSvc.SetExecutorAdmission(taskSvc.PrepareExecutorAdmission)
	orchestratorSvc.SetAutonomousExecutorContext(taskSvc.PrepareAutonomousExecutor)
	orchestratorSvc.SetTaskAccessChecker(taskSvc.AuthorizeTaskAccess)

	// Publish task.updated when the first session is marked primary so the
	// frontend receives primary_session_id for newly created tasks.
	orchestratorSvc.SetOnPrimarySessionSet(func(ctx context.Context, taskID, _ string) {
		task, err := taskRepo.GetTask(ctx, taskID)
		if err != nil {
			log.Warn("failed to get task for primary session event",
				zap.String("task_id", taskID),
				zap.Error(err))
			return
		}
		taskSvc.PublishTaskUpdated(ctx, task)
	})

	// Wire workflow step getter for prompt building. The recorder is wired
	// first: SetStepHistoryRecorder's own initWorkflowEngine() call is a
	// no-op while workflowStepGetter is still nil, so the store/engine only
	// get built once, by SetWorkflowStepGetter below, instead of twice.
	if workflowSvc != nil {
		// Wire the ADR 0015 audit-trail writer for auto-advance step
		// transitions. workflowSvc.CreateStepTransition already matches
		// orchestrator.StepHistoryRecorder structurally, so no adapter is
		// needed.
		orchestratorSvc.SetStepHistoryRecorder(workflowSvc)
		orchestratorSvc.SetWorkflowStepGetter(&orchestratorWorkflowStepGetterAdapter{svc: workflowSvc})
	}

	// Wire agent family resolution so configure_session rules can name an agent
	// the way a workflow author writes it ("Claude") and still match the
	// canonical ID a session stores ("claude-acp").
	if agentRegistry != nil {
		orchestratorSvc.SetAgentFamilyResolver(agentRegistry)
	}

	// Wire "@name" saved-prompt reference expansion into workflow-step prompt
	// building.
	if promptSvc != nil {
		orchestratorSvc.SetPromptReferenceExpander(promptSvc)
	}

	// Wire review task creator for auto-creating tasks from review watch PRs
	orchestratorSvc.SetReviewTaskCreator(&reviewTaskCreatorAdapter{svc: taskSvc})

	// Wire issue task creator for auto-creating tasks from issue watch events
	orchestratorSvc.SetIssueTaskCreator(&issueTaskCreatorAdapter{svc: taskSvc})

	// Wire the per-watcher throttle gate. taskRepo exposes the JSON-scoped
	// count of open watcher-created tasks; the orchestrator combines it with
	// an in-process pending counter so a poll-tick burst can't overshoot.
	orchestratorSvc.SetWatcherTaskCounter(taskRepo)

	// Wire repository resolver for auto-cloning repos during review task creation
	if repoCloner != nil {
		orchestratorSvc.SetRepositoryResolver(&repositoryResolverAdapter{
			cloner:  repoCloner,
			taskSvc: taskSvc,
			logger:  log,
		})

		// Wire repo cloner into executor for provider-backed repos with no local path
		orchestratorSvc.SetRepoCloner(repoCloner, &repoLocalPathUpdater{svc: taskSvc})
	}
	// Worktree fallback self-healing updates the exact task repository row
	// after a successful launch. Keep this seam on the task service so the
	// lifecycle and worktree packages remain task-agnostic.
	orchestratorSvc.SetTaskRepositoryBaseBranchUpdater(&repoLocalPathUpdater{svc: taskSvc})

	return orchestratorSvc, msgCreator, nil
}

// singleUserManagedRuntimeOwner permits the established single-user repair
// owner only while the live auth service explicitly reports disabled mode.
func singleUserManagedRuntimeOwner(authSvc *auth.Service) func() (string, bool) {
	return func() (string, bool) {
		if authSvc == nil || authSvc.Mode() != auth.ModeDisabled {
			return "", false
		}
		return userstore.DefaultUserID, true
	}
}

func startupRecoveryOwnerContext(
	ctx context.Context,
	authSvc *auth.Service,
	ownerID, orgID string,
) (context.Context, error) {
	if authSvc == nil {
		return nil, errors.New("startup recovery authentication service is unavailable")
	}
	if authSvc.Mode() == auth.ModeDisabled {
		return ctx, nil
	}
	identity, ok := authSvc.IdentityForUser(ctx, ownerID)
	if !ok || identity.UserID != ownerID || identity.OrgID != orgID {
		return nil, errors.New("workspace owner identity is unavailable or changed organizations")
	}
	return authn.WithIdentity(taskmodels.WithExecutorActor(ctx, ""), identity), nil
}

type githubCredentialPolicyService interface {
	DescribeTaskGitCredentialPolicy(context.Context, string) (githubpkg.TaskGitCredentialPolicy, error)
}

type githubExecutorCredentialPolicyAdapter struct {
	service githubCredentialPolicyService
}

type githubPRBaseLookupService interface {
	GetPRForAutomation(context.Context, string, string, string, int) (*githubpkg.PR, error)
	ListTaskPRs(context.Context, []string) (map[string][]*githubpkg.TaskPR, error)
}

type githubPRBaseResolver struct {
	service githubPRBaseLookupService
}

func (r githubPRBaseResolver) ResolvePRBase(
	ctx context.Context, workspaceID string, lookup executorpkg.PRBaseLookup,
) (taskmodels.PRBase, error) {
	owner, repo, err := r.prBaseRepository(ctx, lookup)
	if err != nil {
		return taskmodels.PRBase{}, err
	}
	knownCrossRepository := !strings.EqualFold(owner, lookup.AttachedOwner) ||
		!strings.EqualFold(repo, lookup.AttachedRepository)
	pr, err := r.service.GetPRForAutomation(ctx, workspaceID, owner, repo, lookup.Number)
	if err != nil {
		if knownCrossRepository {
			return taskmodels.PRBase{}, executorpkg.NewPRBaseResolutionError(err, true, false)
		}
		return taskmodels.PRBase{}, err
	}
	base, err := githubPRBaseFromPR(pr, owner, repo, lookup.Number, lookup.CheckoutBranch)
	if err != nil {
		return taskmodels.PRBase{}, executorpkg.NewPRBaseResolutionError(err, knownCrossRepository, true)
	}
	return base, nil
}

func githubPRBaseFromPR(pr *githubpkg.PR, owner, repo string, number int, checkoutBranch string) (taskmodels.PRBase, error) {
	if err := validateGitHubPRBaseLookup(pr, owner, repo, number, checkoutBranch); err != nil {
		return taskmodels.PRBase{}, err
	}
	headOwner, headName := strings.TrimSpace(pr.HeadRepoOwner), strings.TrimSpace(pr.HeadRepoName)
	host, err := githubPRBaseHost(pr.GitHubHost)
	if err != nil {
		return taskmodels.PRBase{}, err
	}
	candidate := taskmodels.ComparisonTargetCandidate{
		Provider:         taskmodels.ComparisonTargetProviderGitHub,
		Kind:             taskmodels.ComparisonTargetKindPullRequest,
		Number:           number,
		HeadBranch:       pr.HeadBranch,
		TargetBranch:     pr.BaseBranch,
		HeadRepository:   githubComparisonRepository(host, headOwner, headName, pr.HeadRepoID),
		TargetRepository: githubComparisonRepository(host, owner, repo, pr.BaseRepoID),
	}
	target, err := candidate.Build()
	if err != nil {
		return taskmodels.PRBase{}, fmt.Errorf("validate GitHub PR base identity: %w", err)
	}
	base := taskmodels.PRBase{Target: target, OID: pr.BaseSHA, HeadRepositoryNodeID: strings.TrimSpace(pr.HeadRepoNodeID)}
	if err := base.Validate(); err != nil {
		return taskmodels.PRBase{}, err
	}
	return base, nil
}

func validateGitHubPRBaseLookup(pr *githubpkg.PR, owner, repo string, number int, checkoutBranch string) error {
	if pr == nil || pr.Number != number {
		return fmt.Errorf("GitHub PR identity did not match %s/%s#%d", owner, repo, number)
	}
	if checkoutBranch != "" && pr.HeadBranch != checkoutBranch {
		return fmt.Errorf("GitHub PR head branch did not match checkout branch")
	}
	if (pr.RepoOwner != "" && !strings.EqualFold(pr.RepoOwner, owner)) ||
		(pr.RepoName != "" && !strings.EqualFold(pr.RepoName, repo)) {
		return fmt.Errorf("GitHub PR repository did not match %s/%s", owner, repo)
	}
	if (pr.BaseRepoOwner != "" || pr.BaseRepoName != "") &&
		(!strings.EqualFold(pr.BaseRepoOwner, owner) || !strings.EqualFold(pr.BaseRepoName, repo)) {
		return fmt.Errorf("GitHub PR base repository did not match %s/%s", owner, repo)
	}
	headOwner, headName := strings.TrimSpace(pr.HeadRepoOwner), strings.TrimSpace(pr.HeadRepoName)
	if headOwner == "" || headName == "" {
		return fmt.Errorf("GitHub PR head repository identity is incomplete")
	}
	return nil
}

func (r githubPRBaseResolver) prBaseRepository(
	ctx context.Context, lookup executorpkg.PRBaseLookup,
) (string, string, error) {
	if lookup.Target != nil {
		checkoutBranch := lookup.CheckoutBranch
		if checkoutBranch == "" {
			checkoutBranch = lookup.Target.HeadBranch
		}
		if err := lookup.Target.Validate(); err != nil || lookup.Target.Number != lookup.Number ||
			lookup.Target.HeadBranch != checkoutBranch {
			return "", "", fmt.Errorf("PR comparison target did not match task repository %q", lookup.TaskRepositoryID)
		}
		owner, repo, ok := splitGitHubRepositoryPath(lookup.Target.TargetRepository.Path)
		if !ok {
			return "", "", fmt.Errorf("PR comparison target repository is invalid")
		}
		return owner, repo, nil
	}
	linked, err := r.linkedTaskPR(ctx, lookup)
	if err != nil {
		return "", "", err
	}
	if linked != nil {
		return linked.Owner, linked.Repo, nil
	}
	if lookup.AttachedOwner == "" || lookup.AttachedRepository == "" {
		return "", "", fmt.Errorf("task repository %q has no GitHub repository identity", lookup.TaskRepositoryID)
	}
	return lookup.AttachedOwner, lookup.AttachedRepository, nil
}

func (r githubPRBaseResolver) linkedTaskPR(
	ctx context.Context, lookup executorpkg.PRBaseLookup,
) (*githubpkg.TaskPR, error) {
	if lookup.TaskID == "" || lookup.RepositoryID == "" || lookup.CheckoutBranch == "" {
		return nil, nil
	}
	byTask, err := r.service.ListTaskPRs(ctx, []string{lookup.TaskID})
	if err != nil {
		return nil, err
	}
	linked, err := selectLinkedTaskPRForBase(byTask[lookup.TaskID], lookup)
	if err != nil {
		return nil, executorpkg.NewPRBaseResolutionError(err, false, true)
	}
	return linked, nil
}

func selectLinkedTaskPRForBase(
	prs []*githubpkg.TaskPR, lookup executorpkg.PRBaseLookup,
) (*githubpkg.TaskPR, error) {
	var match *githubpkg.TaskPR
	for _, pr := range prs {
		if pr == nil || pr.RepositoryID != lookup.RepositoryID || pr.PRNumber != lookup.Number ||
			pr.HeadBranch != lookup.CheckoutBranch {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("multiple linked GitHub PRs match task repository %q", lookup.TaskRepositoryID)
		}
		match = pr
	}
	return match, nil
}

func splitGitHubRepositoryPath(path string) (string, string, bool) {
	parts := strings.Split(path, "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// githubPRBaseHost returns the host the PR was fetched from. An unstamped PR
// keeps the legacy github.com meaning.
func githubPRBaseHost(raw string) (githubhost.Host, error) {
	if strings.TrimSpace(raw) == "" {
		return githubhost.Public(), nil
	}
	host, err := githubhost.Parse(raw)
	if err != nil {
		return githubhost.Host{}, fmt.Errorf("GitHub PR host is invalid: %w", err)
	}
	return host, nil
}

func githubComparisonRepository(host githubhost.Host, owner, repo string, id int64) taskmodels.ComparisonTargetRepository {
	providerID := ""
	if id > 0 {
		providerID = strconv.FormatInt(id, 10)
	}
	return taskmodels.ComparisonTargetRepository{
		Host: host.String(), Path: owner + "/" + repo, ProviderID: providerID,
		RemoteURL: fmt.Sprintf("%s/%s/%s.git", host.WebURL(), owner, repo),
	}
}

func (a githubExecutorCredentialPolicyAdapter) ResolveTaskGitCredentialPolicy(
	ctx context.Context,
	workspaceID string,
) (executorpkg.TaskGitCredentialPolicy, error) {
	policy, err := a.service.DescribeTaskGitCredentialPolicy(ctx, workspaceID)
	if err != nil {
		return executorpkg.TaskGitCredentialPolicy{}, err
	}
	return executorpkg.TaskGitCredentialPolicy{
		WorkspaceHost:   policy.WorkspaceHost,
		Generation:      policy.Generation,
		Mode:            policy.Mode,
		WorkspaceMethod: policy.WorkspaceMethod,
		WorkspaceActor:  policy.WorkspaceActor,
	}, nil
}

// pluginRuntimeAPIURL is the Kandev API URL plugin executor environments call
// back to. It exists only when an externally reachable base URL is configured.
func pluginRuntimeAPIURL(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	publicBaseURL := strings.TrimRight(strings.TrimSpace(cfg.GitHubCredentialBroker.PublicBaseURL), "/")
	if publicBaseURL == "" {
		return ""
	}
	return publicBaseURL + "/api/v1"
}

func githubCredentialBrokerEndpoint(cfg *config.Config) string {
	if cfg != nil {
		if publicBaseURL := strings.TrimRight(strings.TrimSpace(cfg.GitHubCredentialBroker.PublicBaseURL), "/"); publicBaseURL != "" {
			return publicBaseURL + "/api/v1/git/credentials/resolve"
		}
		if cfg.Server.Port != 0 {
			return fmt.Sprintf("http://localhost:%d/api/v1/git/credentials/resolve", cfg.Server.Port)
		}
	}
	return fmt.Sprintf("http://localhost:%d/api/v1/git/credentials/resolve", portsBackendDefault)
}

// resolveQueueMaxPerSession honors the KANDEV_QUEUE_MAX_PER_SESSION env var,
// falling back to messagequeue.DefaultMaxPerSession (10) when unset or invalid.
// Values <= 0 disable the cap entirely (callers can still flood queues — only
// useful in tests / specialized deployments).
func resolveQueueMaxPerSession(pool *db.Pool, log *logger.Logger, startup ...queuesettings.Configuration) int {
	return resolveQueueSettings(pool, log, startup...).Effective.MaxPerSession
}

// resolveQueueMergeEnabled honors the persisted message queue setting,
// falling back to enabled (the shipped default) when unset or invalid.
// Unlike max_per_session it has no environment override.
func resolveQueueMergeEnabled(pool *db.Pool, log *logger.Logger) bool {
	return resolveQueueSettings(pool, log).Effective.MergeEnabled
}

// resolveQueueAutoMergeEnabled honors the persisted automatic merge setting,
// defaulting to enabled when unset or invalid.
func resolveQueueAutoMergeEnabled(pool *db.Pool, log *logger.Logger) bool {
	return resolveQueueSettings(pool, log).Effective.AutoMergeEnabled
}

// resolveQueueSettings loads the persisted message queue settings — falling
// back to defaults when unset, invalid, or the store is unavailable — and
// resolves them against the KANDEV_QUEUE_MAX_PER_SESSION environment
// override.
func resolveQueueSettings(
	pool *db.Pool,
	log *logger.Logger,
	startup ...queuesettings.Configuration,
) queuesettings.Resolution {
	return resolveQueueSettingsWithStore(nil, pool, log, startup...)
}

func resolveQueueSettingsWithStore(
	settingsStore *systemsettings.Store,
	pool *db.Pool,
	log *logger.Logger,
	startup ...queuesettings.Configuration,
) queuesettings.Resolution {
	var configured *queuesettings.Settings
	if settingsStore == nil && pool != nil {
		var err error
		settingsStore, err = systemsettings.NewStore(pool)
		if err != nil {
			log.Warn("Failed to initialize message queue settings store", zap.Error(err))
		}
	}
	if settingsStore != nil {
		loaded, err := queuesettings.NewStore(settingsStore).Load(context.Background())
		if err != nil {
			log.Warn("Ignoring invalid persisted message queue settings", zap.Error(err))
		} else {
			configured = loaded
		}
	}
	resolution, err := queuesettings.Resolve(configured, queuesettings.ReadEnvironment(), startup...)
	if err != nil {
		log.Warn("Failed to resolve message queue settings, using defaults", zap.Error(err))
		return queuesettings.Resolution{Response: queuesettings.Response{
			Settings: queuesettings.DefaultSettings(),
			Effective: queuesettings.Effective{
				MaxPerSession:    messagequeue.DefaultMaxPerSession,
				MergeEnabled:     true,
				AutoMergeEnabled: true,
			},
		}}
	}
	if resolution.InvalidEnvironment {
		log.Warn("Ignoring invalid message queue capacity environment value",
			zap.String("environment_variable", queuesettings.EnvironmentVariable))
	}
	return resolution
}

func queueConfiguration(cfg *config.Config) queuesettings.Configuration {
	if cfg == nil || cfg.SourceFor("messageQueue.maxPerSession") != config.SourceConfiguration {
		return queuesettings.Configuration{}
	}
	return queuesettings.Configuration{Value: cfg.MessageQueue.MaxPerSession, Present: true}
}

func resolveSessionCapacityWithStore(
	settingsStore *systemsettings.Store,
	environment sessioncapacity.Environment,
	log *logger.Logger,
) (sessioncapacity.Resolution, error) {
	var configured *sessioncapacity.Settings
	if settingsStore != nil {
		loaded, err := sessioncapacity.NewStore(settingsStore).Load(context.Background())
		if err != nil {
			return sessioncapacity.Resolution{}, err
		}
		configured = loaded
	}
	resolution, err := sessioncapacity.Resolve(configured, environment)
	if err != nil {
		return sessioncapacity.Resolution{}, err
	}
	if resolution.InvalidEnvironment && log != nil {
		log.Warn("Ignoring invalid session capacity environment value",
			zap.String("environment_variable", sessioncapacity.EnvironmentVariable))
	}
	return resolution, nil
}

func effectiveSessionCapacity(resolution sessioncapacity.Resolution) int {
	if !resolution.Effective.Enabled {
		return 0
	}
	return resolution.Effective.MaxSessions
}

func resolveEventNamespace(cfg *config.Config) string {
	if cfg == nil {
		return defaultEventNamespace
	}
	if explicit := strings.TrimSpace(cfg.Events.Namespace); explicit != "" {
		return sanitizeNamespace(explicit)
	}
	identity := resolveDatabaseIdentity(cfg)
	if identity == "" {
		return defaultEventNamespace
	}
	return hashNamespace(identity)
}

func resolveDatabaseIdentity(cfg *config.Config) string {
	if strings.EqualFold(cfg.Database.Driver, "sqlite") {
		path := cfg.Database.Path
		if path == "" {
			path = "./kandev.db"
		}
		absPath, err := filepath.Abs(path)
		if err == nil {
			return "sqlite:" + absPath
		}
		return "sqlite:" + path
	}
	return fmt.Sprintf("pg:%s:%d:%s:%s", cfg.Database.Host, cfg.Database.Port, cfg.Database.DBName, cfg.Database.User)
}

func hashNamespace(identity string) string {
	sum := sha1.Sum([]byte(identity))
	return fmt.Sprintf("%x", sum[:6])
}

func sanitizeNamespace(namespace string) string {
	lower := strings.ToLower(namespace)
	var b strings.Builder
	for _, r := range lower {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" {
		return defaultEventNamespace
	}
	return out
}

// orchestratorWorkflowStepGetterAdapter adapts workflow service to orchestrator's WorkflowStepGetter interface.
// Since orchestrator now uses wfmodels.WorkflowStep directly, the adapter simply delegates to the service.
type orchestratorWorkflowStepGetterAdapter struct {
	svc *workflowservice.Service
}

// GetStep implements orchestrator.WorkflowStepGetter.
func (a *orchestratorWorkflowStepGetterAdapter) GetStep(ctx context.Context, stepID string) (*wfmodels.WorkflowStep, error) {
	return a.svc.GetStep(ctx, stepID)
}

// GetNextStepByPosition implements orchestrator.WorkflowStepGetter.
func (a *orchestratorWorkflowStepGetterAdapter) GetNextStepByPosition(ctx context.Context, workflowID string, currentPosition int) (*wfmodels.WorkflowStep, error) {
	return a.svc.GetNextStepByPosition(ctx, workflowID, currentPosition)
}

// GetPreviousStepByPosition implements orchestrator.WorkflowStepGetter.
func (a *orchestratorWorkflowStepGetterAdapter) GetPreviousStepByPosition(ctx context.Context, workflowID string, currentPosition int) (*wfmodels.WorkflowStep, error) {
	return a.svc.GetPreviousStepByPosition(ctx, workflowID, currentPosition)
}

// GetWorkflowMeta implements orchestrator.WorkflowStepGetter.
func (a *orchestratorWorkflowStepGetterAdapter) GetWorkflowMeta(ctx context.Context, workflowID string) (orchestrator.WorkflowMeta, error) {
	meta, err := a.svc.GetWorkflowMeta(ctx, workflowID)
	if err != nil {
		return orchestrator.WorkflowMeta{}, err
	}
	return orchestrator.WorkflowMeta{
		AgentProfileID: meta.AgentProfileID,
		Prompt:         meta.Prompt,
	}, nil
}

// reviewTaskCreatorAdapter adapts the task service to the orchestrator's ReviewTaskCreator interface.
type reviewTaskCreatorAdapter struct {
	svc *taskservice.Service
}

// CreateReviewTask implements orchestrator.ReviewTaskCreator.
func (a *reviewTaskCreatorAdapter) CreateReviewTask(ctx context.Context, req *orchestrator.ReviewTaskRequest) (*taskmodels.Task, error) {
	var repos []taskservice.TaskRepositoryInput
	for _, r := range req.Repositories {
		repos = append(repos, taskservice.TaskRepositoryInput{
			RepositoryID:   r.RepositoryID,
			BaseBranch:     r.BaseBranch,
			CheckoutBranch: r.CheckoutBranch,
			PRNumber:       r.PRNumber,
		})
	}
	result, err := a.svc.CreateTask(ctx, &taskservice.CreateTaskRequest{
		BuiltinMCPPreferences: req.BuiltinMCPPreferences, MCPServerIDs: req.MCPServerIDs,
		WorkspaceID:    req.WorkspaceID,
		WorkflowID:     req.WorkflowID,
		WorkflowStepID: req.WorkflowStepID,
		Title:          req.Title,
		Description:    req.Description,
		Metadata:       req.Metadata,
		Repositories:   repos,
		IsEphemeral:    req.IsEphemeral,
		Origin:         req.Origin,

		AutomationStartOwned: req.AutomationStartOwned,
		AutomationStartOwner: req.AutomationStartOwner,
		ExternalID:           req.ExternalID,
	})
	if err != nil {
		return nil, err
	}
	return result.Task, nil
}

func (a *reviewTaskCreatorAdapter) GetReviewTaskByExternalID(ctx context.Context, workspaceID, externalID string) (*taskmodels.Task, error) {
	return a.svc.GetTaskByExternalID(ctx, workspaceID, externalID)
}

// issueTaskCreatorAdapter adapts the task service to the orchestrator's IssueTaskCreator interface.
type issueTaskCreatorAdapter struct {
	svc *taskservice.Service
}

// CreateIssueTask implements orchestrator.IssueTaskCreator.
func (a *issueTaskCreatorAdapter) CreateIssueTask(ctx context.Context, req *orchestrator.IssueTaskRequest) (*taskmodels.Task, error) {
	var repos []taskservice.TaskRepositoryInput
	for _, r := range req.Repositories {
		repos = append(repos, taskservice.TaskRepositoryInput{
			RepositoryID: r.RepositoryID,
			BaseBranch:   r.BaseBranch,
		})
	}
	result, err := a.svc.CreateTask(ctx, &taskservice.CreateTaskRequest{
		WorkspaceID:    req.WorkspaceID,
		WorkflowID:     req.WorkflowID,
		WorkflowStepID: req.WorkflowStepID,
		Title:          req.Title,
		Description:    req.Description,
		Metadata:       req.Metadata,
		Repositories:   repos,
	})
	if err != nil {
		return nil, err
	}
	return result.Task, nil
}

// jiraServiceAdapter exposes the JIRA service's issue-watch dedup methods to
// the orchestrator without leaking the rest of the package surface area.
type jiraServiceAdapter struct {
	svc *jirapkg.Service
}

func (a *jiraServiceAdapter) ReserveIssueWatchTask(ctx context.Context, watchID, issueKey, issueURL string) (bool, error) {
	return a.svc.Store().ReserveIssueWatchTask(ctx, watchID, issueKey, issueURL)
}

func (a *jiraServiceAdapter) AssignIssueWatchTaskID(ctx context.Context, watchID, issueKey, taskID string) error {
	return a.svc.Store().AssignIssueWatchTaskID(ctx, watchID, issueKey, taskID)
}

func (a *jiraServiceAdapter) ReleaseIssueWatchTask(ctx context.Context, watchID, issueKey string) error {
	return a.svc.Store().ReleaseIssueWatchTask(ctx, watchID, issueKey)
}

func (a *jiraServiceAdapter) DisableIssueWatchWithError(ctx context.Context, watchID, cause string) error {
	return a.svc.Store().DisableIssueWatchWithError(ctx, watchID, cause)
}

// linearServiceAdapter exposes the Linear service's issue-watch dedup methods
// to the orchestrator without leaking the rest of the package surface area.
type linearServiceAdapter struct {
	svc *linearpkg.Service
}

func (a *linearServiceAdapter) ReserveIssueWatchTask(ctx context.Context, watchID, identifier, issueURL string) (bool, error) {
	return a.svc.Store().ReserveIssueWatchTask(ctx, watchID, identifier, issueURL)
}

func (a *linearServiceAdapter) AssignIssueWatchTaskID(ctx context.Context, watchID, identifier, taskID string) error {
	return a.svc.Store().AssignIssueWatchTaskID(ctx, watchID, identifier, taskID)
}

func (a *linearServiceAdapter) ReleaseIssueWatchTask(ctx context.Context, watchID, identifier string) error {
	return a.svc.Store().ReleaseIssueWatchTask(ctx, watchID, identifier)
}

// sentryServiceAdapter exposes the Sentry service's issue-watch dedup methods
// to the orchestrator without leaking the rest of the package surface area.
type sentryServiceAdapter struct {
	svc *sentrypkg.Service
}

func (a *sentryServiceAdapter) ReserveIssueWatchTask(ctx context.Context, watchID, shortID, issueURL string) (bool, error) {
	return a.svc.Store().ReserveIssueWatchTask(ctx, watchID, shortID, issueURL)
}

func (a *sentryServiceAdapter) AssignIssueWatchTaskID(ctx context.Context, watchID, shortID, taskID string) error {
	return a.svc.Store().AssignIssueWatchTaskID(ctx, watchID, shortID, taskID)
}

func (a *sentryServiceAdapter) ReleaseIssueWatchTask(ctx context.Context, watchID, shortID string) error {
	return a.svc.Store().ReleaseIssueWatchTask(ctx, watchID, shortID)
}

func (a *sentryServiceAdapter) DisableIssueWatchWithError(ctx context.Context, watchID, cause string) error {
	return a.svc.Store().DisableIssueWatchWithError(ctx, watchID, cause)
}

func (a *linearServiceAdapter) DisableIssueWatchWithError(ctx context.Context, watchID, cause string) error {
	return a.svc.Store().DisableIssueWatchWithError(ctx, watchID, cause)
}

// profileLookupAdapter satisfies orchestrator.ProfileLookup by delegating to
// the agent settings store. Returns (true, name, nil) when the row exists
// but is soft-deleted, which the orchestrator treats as a signal to self-heal
// the bound watcher (set enabled=0 + last_error). All other shapes — live
// row, missing row, driver error — are returned verbatim so the dispatch
// pipeline fails open on transient failures.
type profileLookupAdapter struct {
	store settingsstore.Repository
}

func (a *profileLookupAdapter) LookupProfile(ctx context.Context, profileID string) (bool, string, error) {
	if _, err := a.store.GetAgentProfile(ctx, profileID); err == nil {
		return false, "", nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, "", err
	}
	profile, err := a.store.GetAgentProfileIncludingDeleted(ctx, profileID)
	if err != nil || profile == nil || profile.DeletedAt == nil {
		return false, "", err
	}
	return true, profile.Name, nil
}

// watcherDepsAdapter enumerates linear / jira / github_issue / github_review
// watcher rows that reference an agent profile. The profile-delete confirm
// dialog uses the list to render "this will also disable N watchers — are
// you sure?".
//
// Each integration's package is optional in dev mode; nil-safe so the
// adapter degrades gracefully when one isn't wired.
// automationDepsAdapter lets the agent-settings controller name the enabled
// automations bound to a profile without importing the automation package's
// types into it.
type automationDepsAdapter struct {
	store *automationpkg.Store
}

type utilityDepsAdapter struct {
	svc     *utilityservice.Service
	userSvc *userservice.Service
}

func (a *utilityDepsAdapter) ListUtilityAgentsByAgentProfile(ctx context.Context, profileID string) ([]agentsettingscontroller.UtilityAgentReference, error) {
	if a == nil || a.svc == nil {
		return nil, nil
	}
	agents, err := a.svc.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]agentsettingscontroller.UtilityAgentReference, 0)
	defaultProfileID := ""
	if a.userSvc != nil {
		defaultProfileID, err = a.userSvc.GetDefaultUtilityAgentProfileID(ctx)
		if err != nil {
			return nil, err
		}
	}
	for _, agent := range agents {
		if agent != nil && (agent.AgentProfileID == profileID ||
			(utilitymodels.UsesDefaultProfile(agent) && defaultProfileID == profileID)) {
			refs = append(refs, agentsettingscontroller.UtilityAgentReference{ID: agent.ID, Name: agent.Name})
		}
	}
	return refs, nil
}

func (a *utilityDepsAdapter) ClearUtilityAgentProfileBindings(ctx context.Context, profileID string) error {
	if a == nil || a.svc == nil {
		return nil
	}
	if err := a.svc.ClearAgentProfileBindings(ctx, profileID); err != nil {
		return err
	}
	return nil
}

func (a *automationDepsAdapter) ListEnabledAutomationsByAgentProfile(
	ctx context.Context, profileID string,
) ([]agentsettingscontroller.AutomationReference, error) {
	if a == nil || a.store == nil {
		return nil, nil
	}
	bindings, err := a.store.ListEnabledByAgentProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	refs := make([]agentsettingscontroller.AutomationReference, 0, len(bindings))
	for _, b := range bindings {
		refs = append(refs, agentsettingscontroller.AutomationReference{
			ID:          b.ID,
			Name:        b.Name,
			WorkspaceID: b.WorkspaceID,
		})
	}
	return refs, nil
}

func (a *automationDepsAdapter) DisableAutomationsByAgentProfile(
	ctx context.Context, profileID string,
) ([]agentsettingscontroller.AutomationReference, error) {
	if a == nil || a.store == nil {
		return nil, nil
	}
	bindings, err := a.store.DisableByAgentProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	refs := make([]agentsettingscontroller.AutomationReference, 0, len(bindings))
	for _, b := range bindings {
		refs = append(refs, agentsettingscontroller.AutomationReference{
			ID:          b.ID,
			Name:        b.Name,
			WorkspaceID: b.WorkspaceID,
		})
	}
	return refs, nil
}

type watcherDepsAdapter struct {
	linear *linearpkg.Service
	jira   *jirapkg.Service
	github githubWatcherLister
	log    *logger.Logger
}

// githubWatcherLister is the slice of github.Service the adapter needs.
// Local alias so the adapter file stays free of the wider GitHubService
// orchestrator interface, which carries many unrelated methods. Uses the
// enabled-only listers so already-disabled (self-healed) watchers do not
// inflate the dependency count surfaced in ErrProfileInUseDetail. Disable
// methods are the same store-level helpers the dispatch coordinator's
// self-heal path uses.
type githubWatcherLister interface {
	ListEnabledIssueWatches(ctx context.Context) ([]*githubpkg.IssueWatch, error)
	ListEnabledReviewWatches(ctx context.Context) ([]*githubpkg.ReviewWatch, error)
	DisableIssueWatchWithError(ctx context.Context, watchID, cause string) error
	DisableReviewWatchWithError(ctx context.Context, watchID, cause string) error
}

func (a *watcherDepsAdapter) ListWatchersByAgentProfile(ctx context.Context, profileID string) ([]agentsettingscontroller.WatcherReference, error) {
	if profileID == "" {
		return nil, nil
	}
	var refs []agentsettingscontroller.WatcherReference
	more, err := a.listLinearRefs(ctx, profileID)
	if err != nil {
		return nil, err
	}
	refs = append(refs, more...)
	more, err = a.listJiraRefs(ctx, profileID)
	if err != nil {
		return nil, err
	}
	refs = append(refs, more...)
	more, err = a.listGitHubRefs(ctx, profileID)
	if err != nil {
		return nil, err
	}
	refs = append(refs, more...)
	return refs, nil
}

// DisableWatchersByAgentProfile enumerates the enabled watcher rows that
// reference profileID and flips each to enabled=0 with the supplied cause.
// Returns the list it disabled so the caller can log. Best-effort across
// integrations: a failure for one integration logs and continues to the
// next so a single broken store doesn't strand the rest of the user's
// orphaned watchers.
func (a *watcherDepsAdapter) DisableWatchersByAgentProfile(ctx context.Context, profileID, cause string) ([]agentsettingscontroller.WatcherReference, error) {
	refs, err := a.ListWatchersByAgentProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	disabled := make([]agentsettingscontroller.WatcherReference, 0, len(refs))
	for _, ref := range refs {
		if err := a.disableByKind(ctx, ref.Kind, ref.ID, cause); err != nil {
			a.log.Warn("failed to disable referencing watcher",
				zap.String("profile_id", profileID),
				zap.String("watcher_kind", ref.Kind),
				zap.String("watcher_id", ref.ID),
				zap.Error(err))
			continue
		}
		disabled = append(disabled, ref)
	}
	return disabled, nil
}

type routingTierDepsAdapter struct {
	repo *officesqlite.Repository
}

func (a *routingTierDepsAdapter) ListRoutingTierReferencesByAgentProfile(
	ctx context.Context,
	profileID string,
) ([]agentsettingscontroller.RoutingTierReference, error) {
	if a == nil || a.repo == nil || profileID == "" {
		return nil, nil
	}
	refs, err := a.repo.ListRoutingTierReferencesByAgentProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	out := make([]agentsettingscontroller.RoutingTierReference, 0, len(refs))
	for _, ref := range refs {
		out = append(out, agentsettingscontroller.RoutingTierReference{
			WorkspaceID: ref.WorkspaceID,
			ProviderID:  string(ref.ProviderID),
			Tier:        string(ref.Tier),
		})
	}
	return out, nil
}

func (a *watcherDepsAdapter) disableByKind(ctx context.Context, kind, watchID, cause string) error {
	switch kind {
	case "linear":
		if a.linear == nil {
			return nil
		}
		return a.linear.Store().DisableIssueWatchWithError(ctx, watchID, cause)
	case "jira":
		if a.jira == nil {
			return nil
		}
		return a.jira.Store().DisableIssueWatchWithError(ctx, watchID, cause)
	case "github_issue":
		if a.github == nil {
			return nil
		}
		return a.github.DisableIssueWatchWithError(ctx, watchID, cause)
	case "github_review":
		if a.github == nil {
			return nil
		}
		return a.github.DisableReviewWatchWithError(ctx, watchID, cause)
	default:
		return fmt.Errorf("unknown watcher kind: %s", kind)
	}
}

func (a *watcherDepsAdapter) listLinearRefs(ctx context.Context, profileID string) ([]agentsettingscontroller.WatcherReference, error) {
	if a.linear == nil {
		return nil, nil
	}
	watches, err := a.linear.Store().ListEnabledIssueWatches(ctx)
	if err != nil {
		return nil, fmt.Errorf("linear watchers: %w", err)
	}
	var out []agentsettingscontroller.WatcherReference
	for _, w := range watches {
		if w.AgentProfileID == profileID {
			out = append(out, agentsettingscontroller.WatcherReference{
				ID: w.ID, Kind: "linear", Label: linearWatchLabel(w),
			})
		}
	}
	return out, nil
}

func (a *watcherDepsAdapter) listJiraRefs(ctx context.Context, profileID string) ([]agentsettingscontroller.WatcherReference, error) {
	if a.jira == nil {
		return nil, nil
	}
	watches, err := a.jira.Store().ListEnabledIssueWatches(ctx)
	if err != nil {
		return nil, fmt.Errorf("jira watchers: %w", err)
	}
	var out []agentsettingscontroller.WatcherReference
	for _, w := range watches {
		if w.AgentProfileID == profileID {
			out = append(out, agentsettingscontroller.WatcherReference{
				ID: w.ID, Kind: "jira", Label: truncateWatcherLabel(w.JQL),
			})
		}
	}
	return out, nil
}

func (a *watcherDepsAdapter) listGitHubRefs(ctx context.Context, profileID string) ([]agentsettingscontroller.WatcherReference, error) {
	if a.github == nil {
		return nil, nil
	}
	issues, err := a.github.ListEnabledIssueWatches(ctx)
	if err != nil {
		return nil, fmt.Errorf("github issue watchers: %w", err)
	}
	var out []agentsettingscontroller.WatcherReference
	for _, w := range issues {
		if w.AgentProfileID == profileID {
			out = append(out, agentsettingscontroller.WatcherReference{
				ID: w.ID, Kind: "github_issue", Label: githubIssueWatchLabel(w),
			})
		}
	}
	reviews, err := a.github.ListEnabledReviewWatches(ctx)
	if err != nil {
		return nil, fmt.Errorf("github review watchers: %w", err)
	}
	for _, w := range reviews {
		if w.AgentProfileID == profileID {
			out = append(out, agentsettingscontroller.WatcherReference{
				ID: w.ID, Kind: "github_review", Label: githubReviewWatchLabel(w),
			})
		}
	}
	return out, nil
}

// linearWatchLabel renders a Linear filter into a short human-readable label
// for the confirmation dialog. The team key is the most-recognisable scoping
// fact; the query string is a fallback. Capped at watcherLabelMaxLen.
func linearWatchLabel(w *linearpkg.IssueWatch) string {
	switch {
	case w.Filter.TeamKey != "":
		return truncateWatcherLabel("team " + w.Filter.TeamKey)
	case w.Filter.Query != "":
		return truncateWatcherLabel(w.Filter.Query)
	default:
		return "all teams"
	}
}

func githubIssueWatchLabel(w *githubpkg.IssueWatch) string {
	if w.CustomQuery != "" {
		return truncateWatcherLabel(w.CustomQuery)
	}
	return truncateWatcherLabel(githubReposJoin(w.Repos))
}

func githubReviewWatchLabel(w *githubpkg.ReviewWatch) string {
	if w.CustomQuery != "" {
		return truncateWatcherLabel(w.CustomQuery)
	}
	return truncateWatcherLabel(githubReposJoin(w.Repos))
}

func githubReposJoin(repos []githubpkg.RepoFilter) string {
	if len(repos) == 0 {
		return "all repos"
	}
	parts := make([]string, 0, len(repos))
	for _, r := range repos {
		parts = append(parts, r.Owner+"/"+r.Name)
	}
	return strings.Join(parts, ", ")
}

const watcherLabelMaxLen = 80

// truncateWatcherLabel caps a watcher's human-readable label at
// watcherLabelMaxLen runes, appending "…" when truncation happens. Counted
// in runes (not bytes) so a JQL or filter ending in multi-byte UTF-8
// (Japanese, emoji) is not split mid-codepoint — slicing a byte string
// would emit invalid UTF-8 and the UI would render the replacement
// character.
func truncateWatcherLabel(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= watcherLabelMaxLen {
		return s
	}
	return string(runes[:watcherLabelMaxLen-1]) + "…"
}

// repoLocalPathUpdater adapts the task service's UpdateRepository to the executor.RepoUpdater interface.
type repoLocalPathUpdater struct {
	svc *taskservice.Service
}

func (u *repoLocalPathUpdater) UpdateRepositoryLocalPath(ctx context.Context, repositoryID, localPath string) error {
	if repositoryID == "" || localPath == "" {
		return fmt.Errorf("UpdateRepositoryLocalPath: repositoryID and localPath must be non-empty")
	}
	_, err := u.svc.UpdateRepository(ctx, repositoryID, &taskservice.UpdateRepositoryRequest{
		LocalPath: &localPath,
	})
	return err
}

// UpdateVerifiedRepositoryLocalPath retains the repository snapshot validated by attachment.
func (u *repoLocalPathUpdater) UpdateVerifiedRepositoryLocalPath(ctx context.Context, repository *taskmodels.Repository, localPath string) error {
	if repository == nil || repository.ID == "" || localPath == "" {
		return fmt.Errorf("verified repository identity and path are required")
	}
	return u.svc.UpdateVerifiedManagedRepositoryPath(ctx, repository, localPath)
}

func (u *repoLocalPathUpdater) UpdateRepositoryDefaultBranch(ctx context.Context, repositoryID, defaultBranch string) error {
	if repositoryID == "" || defaultBranch == "" {
		return fmt.Errorf("UpdateRepositoryDefaultBranch: repositoryID and defaultBranch must be non-empty")
	}
	_, err := u.svc.UpdateRepository(ctx, repositoryID, &taskservice.UpdateRepositoryRequest{
		DefaultBranch: &defaultBranch,
	})
	return err
}

func (u *repoLocalPathUpdater) UpdateTaskRepositoryBaseBranch(ctx context.Context, taskID, taskRepositoryID, baseBranch string) error {
	_, err := u.svc.UpdateRepositoryBaseBranchFromSystem(ctx, taskservice.UpdateRepositoryBaseBranchRequest{
		TaskID:           taskID,
		TaskRepositoryID: taskRepositoryID,
		BaseBranch:       baseBranch,
	})
	return err
}

// repositoryResolverAdapter resolves GitHub repos by cloning + finding/creating DB records.
type repositoryResolverAdapter struct {
	cloner  reviewRepositoryCloner
	taskSvc *taskservice.Service
	logger  *logger.Logger
}

type reviewRepositoryCloner interface {
	EnsureWorkspaceCloned(context.Context, string, string, string, string, string) (string, error)
	BuildCloneURLWithHost(context.Context, string, string, string, string) (string, error)
}

// ResolveForReview implements orchestrator.RepositoryResolver.
//
// If the workspace already has a Repository configured for the given provider
// info with a non-empty LocalPath, that repo is reused and no clone is
// performed. Otherwise the repo is cloned into the kandev-managed location and
// a Repository entity is created.
func (a *repositoryResolverAdapter) ResolveForReview(
	ctx context.Context, workspaceID, provider, owner, name, defaultBranch string,
) (string, string, error) {
	hostname, err := defaultProviderHostname(provider)
	if err != nil {
		return "", "", err
	}
	providerHost := "https://" + hostname
	existing, err := a.taskSvc.GetRepositoryByProviderInfo(ctx, workspaceID, provider, providerHost, owner, name)
	if err != nil {
		return "", "", fmt.Errorf("lookup repository by provider info: %w", err)
	}
	if existing != nil && existing.LocalPath != "" {
		baseBranch := a.resolveReviewBaseBranch(ctx, existing, existing.LocalPath, defaultBranch)
		return existing.ID, baseBranch, nil
	}

	cloneURL, err := a.cloner.BuildCloneURLWithHost(ctx, provider, providerHost, owner, name)
	if err != nil {
		return "", "", fmt.Errorf("unsupported provider: %w", err)
	}

	localPath, err := a.cloner.EnsureWorkspaceCloned(ctx, workspaceID, provider, cloneURL, owner, name)
	if err != nil {
		return "", "", fmt.Errorf("clone repository: %w", err)
	}

	repo, _, err := a.taskSvc.FindOrCreateRepository(ctx, &taskservice.FindOrCreateRepositoryRequest{
		WorkspaceID:   workspaceID,
		Provider:      provider,
		ProviderHost:  providerHost,
		ProviderOwner: owner,
		ProviderName:  name,
		DefaultBranch: defaultBranch,
		LocalPath:     localPath,
	})
	if err != nil {
		return "", "", fmt.Errorf("find/create repository: %w", err)
	}

	baseBranch := a.resolveReviewBaseBranch(ctx, repo, localPath, defaultBranch)
	return repo.ID, baseBranch, nil
}

func defaultProviderHostname(provider string) (string, error) {
	switch strings.ToLower(provider) {
	case "gitlab":
		return "gitlab.com", nil
	case gitCredentialGitHubProviderID, "":
		return gitCredentialGitHubHost, nil
	default:
		return "", fmt.Errorf("unsupported review repository provider %q", provider)
	}
}

func (a *repositoryResolverAdapter) resolveReviewBaseBranch(
	ctx context.Context,
	repo *taskmodels.Repository,
	localPath string,
	requestedBranch string,
) string {
	if requestedBranch != "" {
		return requestedBranch
	}
	stored := strings.TrimSpace(repo.DefaultBranch)
	if stored == defaultMasterBranch && localPath != "" {
		if detected := detectGitDefaultBranch(localPath); detected == defaultMainBranch {
			return a.persistDetectedDefaultBranch(ctx, repo, detected)
		}
	}
	if stored != "" {
		return stored
	}
	return a.detectAndPersistDefaultBranch(ctx, repo, localPath)
}

// detectAndPersistDefaultBranch reads the default branch from the local clone
// and persists it to the repository record for future lookups.
func (a *repositoryResolverAdapter) detectAndPersistDefaultBranch(
	ctx context.Context, repo *taskmodels.Repository, localPath string,
) string {
	detected := detectGitDefaultBranch(localPath)
	if detected == "" {
		return ""
	}
	return a.persistDetectedDefaultBranch(ctx, repo, detected)
}

func (a *repositoryResolverAdapter) persistDetectedDefaultBranch(
	ctx context.Context,
	repo *taskmodels.Repository,
	detected string,
) string {
	if strings.TrimSpace(repo.DefaultBranch) == detected {
		return detected
	}
	// detected is still the correct base branch for the review in progress
	// even when the write below fails, so it is always returned. But a
	// failure here is not a transient blip to shrug off: it leaves
	// repositories.default_branch empty, which (per spec "Degraded
	// evaluation") permanently degrades every future delivery-ledger
	// evaluation of this repository to default_branch_unknown until some
	// later write succeeds — and this call site retries with the same
	// detected value on every future invocation, so a rejection driven by
	// validation (as opposed to a transient DB error) will repeat forever.
	if _, err := a.taskSvc.UpdateRepository(ctx, repo.ID, &taskservice.UpdateRepositoryRequest{
		DefaultBranch: &detected,
	}); err != nil {
		delivery.RecordDefaultBranchPersistError()
		a.logger.Error("failed to persist detected default branch: repository row keeps its prior "+
			"default_branch and will read as default_branch_unknown in the delivery ledger until a "+
			"future write succeeds",
			zap.String("repository_id", repo.ID),
			zap.String(branchFieldKey, detected),
			zap.Error(err))
	}
	return detected
}

// detectGitDefaultBranch reads the default branch of a git repository.
// Returns empty string on any failure.
func detectGitDefaultBranch(repoPath string) string {
	branch, err := gitref.DefaultBranchOrEmpty(repoPath)
	if err != nil {
		return ""
	}
	return branch
}
