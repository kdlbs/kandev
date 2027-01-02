package workflowsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/authcircuit"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/reposync"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
)

// Applier applies parsed workflow definition files to a workspace and
// releases synced workflows back to manual ownership when syncing stops.
// Satisfied by the workflow service.
type Applier interface {
	ApplySyncedWorkflows(ctx context.Context, workspaceID string, files []workflowservice.SyncFileExport) (*workflowservice.SyncApplyResult, error)
	ReleaseSyncedWorkflows(ctx context.Context, workspaceID string) ([]string, error)
}

// BlockerResolver hydrates persisted sync-blocker references into live groups.
// Satisfied by the workflow service. It is separate from Applier so existing
// hosts and tests keep working without task reads.
type BlockerResolver interface {
	ResolveSyncBlockers(ctx context.Context, workspaceID string, refs []workflowmodels.SyncBlockerRef) ([]workflowmodels.SyncBlockerGroup, error)
}

// GitHubClientProvider exposes workspace-routed GitHub repository reads.
type GitHubClientProvider = reposync.GitHubClientProvider

// GitLabClientProvider exposes workspace-routed GitLab repository reads.
type GitLabClientProvider = reposync.GitLabClientProvider

var errAutomaticSyncNotDue = errors.New("automatic workflow sync is no longer due")

// CredentialFingerprintProvider optionally exposes a non-secret fingerprint
// that changes whenever a workspace's integration credential is replaced,
// rotated, reconnected, or revoked. When the configured GitHubClientProvider
// or GitLabClientProvider also implements this, SyncDueConfigs resets an
// open circuit as soon as the fingerprint changes instead of waiting out the
// backoff schedule. Implementing it is optional: *github.Service does; a
// provider that does not (GitLab today has no credential-generation concept)
// simply keeps the "resume promptly on credential change" fast path
// unavailable — its circuit still resets on any explicit SetConfig call and
// self-probes at the capped backoff interval regardless.
type CredentialFingerprintProvider interface {
	WorkspaceConnectionFingerprint(ctx context.Context, workspaceID string) (string, error)
}

var _ CredentialFingerprintProvider = (*github.Service)(nil)

// Automatic-job control sentinels; never surfaced to users.
var (
	errAutomaticJobInvalidated    = errors.New("automatic workflow sync was invalidated")
	errAutomaticCredentialChanged = errors.New("automatic workflow sync credential changed")
)

// Service owns workflow sync configuration and sync execution.
type Service struct {
	store         *Store
	githubClients GitHubClientProvider
	gitlabClients GitLabClientProvider
	applier       Applier
	blockers      BlockerResolver
	logger        *logger.Logger
	// promptReferences, when set, reports unresolved @name references in
	// parsed workflow and step prompts as sync warnings.
	promptReferences PromptReferenceChecker
	// locks serializes syncs and config mutations per workspace so a force
	// sync cannot interleave with a config delete/replace and apply stale
	// definitions (or re-stamp workflows that were just released). The lock
	// is deliberately held across the fetch too: a config change or delete
	// for that workspace waits (bounded by the HTTP client timeout) rather
	// than racing an in-flight apply.
	locks sync.Map // workspaceID → *sync.Mutex

	// automaticMu guards the bounded periodic execution pool and coalesces
	// queued/active work by workspace. Provider admission can wait for a long
	// retry window, so pending work must remain in the scheduler queue rather
	// than becoming one goroutine per workspace.
	automaticMu       sync.Mutex
	automaticInFlight map[string]*automaticJobState
	automaticPool     *automaticScheduler
	automaticCancel   context.CancelFunc
	automaticWorkers  int

	// workspaceAuthorizer enforces per-user workspace scoping. Nil (unit
	// tests, or a caller with no identity in context — internal callers like
	// the periodic poller) means unscoped, matching every other integration
	// service's default before auth is wired up.
	workspaceAuthorizer      func(context.Context, string) error
	workspaceScopeAuthorizer func(context.Context, string, authz.Scope) error
	// pluginProviderSource reports the providers contributed by installed,
	// active plugins. Evaluated per catalog build (never cached) so plugin
	// installs, removals, and activation changes take effect without a
	// restart. Nil means no plugin contributions.
	pluginProviderSource func() []reposync.PluginProvider
	// pluginSourceFetch fetches a plugin-contributed source over Git.
	// Installed by backendapp; nil means no fetcher is wired.
	pluginSourceFetch reposync.PluginSourceFetch
	now               func() time.Time
	jitter            func(time.Duration) time.Duration
}

// SetPluginProviderSource installs the source of plugin-contributed sync
// providers for the provider catalog.
func (s *Service) SetPluginProviderSource(source func() []reposync.PluginProvider) {
	s.pluginProviderSource = source
}

// SetPluginSourceFetch installs the Git fetcher for plugin-contributed sync
// sources.
func (s *Service) SetPluginSourceFetch(fetch reposync.PluginSourceFetch) {
	s.pluginSourceFetch = fetch
}

// catalog builds the current provider catalog from the plugin registry.
func (s *Service) catalog() *reposync.ProviderCatalog {
	if s.pluginProviderSource == nil {
		return reposync.NewProviderCatalog(nil)
	}
	return reposync.NewProviderCatalog(s.pluginProviderSource())
}

// ProviderCatalog lists the providers the sync settings API serves: the
// built-ins plus the plugin-contributed ones, each flagged.
func (s *Service) ProviderCatalog() []reposync.CatalogEntry {
	return s.catalog().Entries()
}

type syncMode uint8

const (
	syncManual syncMode = iota
	syncAutomatic
)

// SetWorkspaceAuthorizer installs the per-user workspace-read check for
// configuration reads and trusted automatic sync.
func (s *Service) SetWorkspaceAuthorizer(authorizer func(context.Context, string) error) {
	if s != nil {
		s.workspaceAuthorizer = authorizer
	}
}

// SetWorkspaceScopeAuthorizer installs the per-user workspace scope check for mutations.
func (s *Service) SetWorkspaceScopeAuthorizer(authorizer func(context.Context, string, authz.Scope) error) {
	if s != nil {
		s.workspaceScopeAuthorizer = authorizer
	}
}

func (s *Service) authorizeWorkspaceAccess(ctx context.Context, workspaceID string) error {
	if s == nil || s.workspaceAuthorizer == nil {
		return nil
	}
	return s.workspaceAuthorizer(ctx, workspaceID)
}

func (s *Service) authorizeWorkspaceScope(ctx context.Context, workspaceID string, scope authz.Scope) error {
	if s == nil || s.workspaceScopeAuthorizer == nil {
		return s.authorizeWorkspaceAccess(ctx, workspaceID)
	}
	return s.workspaceScopeAuthorizer(ctx, workspaceID, scope)
}

func (s *Service) workspaceLock(workspaceID string) *sync.Mutex {
	lock, _ := s.locks.LoadOrStore(workspaceID, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

// NewService creates a workflow sync service. Either client provider may be
// nil — a workspace configured for the provider whose client is nil gets an
// actionable failure at sync time rather than a construction-time error, so
// backend boot succeeds with either integration unconfigured.
func NewService(
	store *Store, githubClients GitHubClientProvider, gitlabClients GitLabClientProvider,
	applier Applier, log *logger.Logger,
) *Service {
	return &Service{
		store:             store,
		githubClients:     githubClients,
		gitlabClients:     gitlabClients,
		applier:           applier,
		logger:            log.WithFields(zap.String("component", "workflowsync-service")),
		now:               time.Now,
		jitter:            reposync.DefaultJitter,
		automaticInFlight: make(map[string]*automaticJobState),
		automaticWorkers:  automaticSyncWorkerLimit,
	}
}

// Store exposes the config store (e2e reset cascade).
func (s *Service) Store() *Store {
	return s.store
}

// SetBlockerResolver enables live hydration of retained-workflow blockers.
// Without a resolver the stored warnings remain text-only.
func (s *Service) SetBlockerResolver(resolver BlockerResolver) {
	if s != nil {
		s.blockers = resolver
	}
}

// GetConfigForWorkspace returns the workspace's config, or nil when unset.
func (s *Service) GetConfigForWorkspace(ctx context.Context, workspaceID string) (*Config, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return nil, err
	}
	cfg, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil || cfg == nil {
		return cfg, err
	}
	cfg.LastError = safeStoredSyncErrorMessage(cfg.LastError)
	cfg.PollSuspensionReason = safeStoredSyncErrorMessage(cfg.PollSuspensionReason)
	s.hydrateBlockedWorkflows(ctx, workspaceID, cfg)
	return cfg, nil
}

// hydrateBlockedWorkflows attaches live task identities to stored blocker
// references. Any failure leaves the original text warnings untouched and
// publishes no groups, so no action can be offered from unreadable data.
func (s *Service) hydrateBlockedWorkflows(ctx context.Context, workspaceID string, cfg *Config) {
	if cfg == nil || len(cfg.LastBlockedWorkflows) == 0 || s.blockers == nil {
		return
	}
	refs := make([]workflowmodels.SyncBlockerRef, 0, len(cfg.LastBlockedWorkflows))
	for _, group := range cfg.LastBlockedWorkflows {
		refs = append(refs, group.SyncBlockerRef)
	}
	groups, err := s.blockers.ResolveSyncBlockers(ctx, workspaceID, refs)
	if err != nil {
		s.logger.Warn("failed to resolve workflow sync blockers",
			zap.String("workspace_id", workspaceID), zap.Error(err))
		cfg.LastBlockedWorkflows = nil
		return
	}
	valid := make([]workflowmodels.SyncBlockerGroup, 0, len(groups))
	for _, group := range groups {
		if group.WarningIndex < 0 || group.WarningIndex >= len(cfg.LastWarnings) {
			continue
		}
		if group.Tasks == nil {
			group.Tasks = []workflowmodels.SyncBlockerTask{}
		}
		valid = append(valid, group)
	}
	if len(valid) == 0 {
		cfg.LastBlockedWorkflows = nil
		return
	}
	cfg.LastBlockedWorkflows = valid
}

// SetConfigForWorkspace validates and stores the workspace's config.
func (s *Service) SetConfigForWorkspace(ctx context.Context, workspaceID string, req *SetConfigRequest) (*Config, error) {
	if err := s.authorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceConfigure); err != nil {
		return nil, err
	}
	if err := req.Normalize(s.catalog()); err != nil {
		return nil, err
	}
	lock := s.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()
	cfg, err := s.upsertHostBoundConfig(ctx, workspaceID, req)
	if err == nil {
		s.invalidateAutomaticJob(workspaceID)
	}
	return cfg, err
}

// DeleteConfigForWorkspace removes the workspace's config. Previously-synced
// workflows are released back to manual ownership first so they become
// editable again — a failed release keeps the config so the user can retry.
func (s *Service) DeleteConfigForWorkspace(ctx context.Context, workspaceID string) error {
	if err := s.authorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceConfigure); err != nil {
		return err
	}
	lock := s.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()
	released, err := s.applier.ReleaseSyncedWorkflows(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to release synced workflows: %w", err)
	}
	if len(released) > 0 {
		s.logger.Info("released synced workflows",
			zap.String("workspace_id", workspaceID), zap.Int("count", len(released)))
	}
	if err := s.store.DeleteConfigForWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	s.invalidateAutomaticJob(workspaceID)
	return nil
}

// syncableExtensions are the file extensions read from the sync directory.
var syncableExtensions = []string{".yml", ".yaml", ".json"}

func isSyncableFile(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range syncableExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// fetchedFile is one definition file read from the repo.
type fetchedFile struct {
	path    string
	content []byte
}

// SyncWorkspace fetches the configured repo directory and reconciles the
// workspace's synced workflows with it. Every sync applies the definitions —
// including repairing local edits to synced workflows — but the applier only
// writes (and broadcasts) what actually differs, so a no-drift sync is
// silent. The outcome (including failures) is recorded on the config row so
// the UI can surface it.
func (s *Service) SyncWorkspace(ctx context.Context, workspaceID string) (*SyncResult, error) {
	return s.syncWorkspace(ctx, workspaceID, syncManual)
}

func (s *Service) syncWorkspace(
	ctx context.Context,
	workspaceID string,
	mode syncMode,
) (*SyncResult, error) {
	return s.syncWorkspaceWithForce(ctx, workspaceID, mode, false)
}

func (s *Service) syncWorkspaceWithForce(
	ctx context.Context, workspaceID string, mode syncMode, force bool,
) (*SyncResult, error) {
	return s.syncWorkspaceWithAutomaticState(ctx, workspaceID, mode, force, nil)
}

func (s *Service) syncWorkspaceWithAutomaticState(
	ctx context.Context, workspaceID string, mode syncMode, force bool, state *automaticJobState,
) (*SyncResult, error) {
	var authorizationErr error
	if mode == syncManual {
		authorizationErr = s.authorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceConfigure)
	} else {
		authorizationErr = s.authorizeWorkspaceAccess(ctx, workspaceID)
	}
	if authorizationErr != nil {
		return nil, authorizationErr
	}
	lock := s.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()
	if mode == syncManual {
		s.invalidateAutomaticJob(workspaceID)
	}
	return s.syncWorkspaceLocked(ctx, workspaceID, mode, force, state)
}

// checkPluginProviderAvailable fails a stored config whose plugin-contributed
// provider is no longer in the catalog (plugin removed or deactivated), so
// the failure is recorded and actionable instead of the source being silently
// dropped. Built-in providers are always available.
func (s *Service) checkPluginProviderAvailable(cfg *Config) error {
	if cfg.Provider == ProviderGitHub || cfg.Provider == ProviderGitLab {
		return nil
	}
	if s.catalog().IsPluginProvider(cfg.Provider) {
		return nil
	}
	return fmt.Errorf("%w (%q)", reposync.ErrProviderUnavailable, cfg.Provider)
}

// usesPluginFetch reports whether cfg's provider is contributed by a plugin
// and its source is fetched over Git instead of the provider API. Only a
// catalog-known plugin provider takes the Git path; any other unknown value
// keeps the built-in error path.
func (s *Service) usesPluginFetch(cfg *Config) bool {
	return cfg.Provider != ProviderGitHub && cfg.Provider != ProviderGitLab &&
		s.catalog().IsPluginProvider(cfg.Provider)
}

// bindsGitHubHost reports whether cfg reads through the GitHub API and must
// bind the workspace GitHub host boundary. A plugin-contributed provider
// fetches over Git and never touches it.
func (s *Service) bindsGitHubHost(cfg *Config) bool {
	return cfg.Provider != ProviderGitLab && !s.usesPluginFetch(cfg)
}

func (s *Service) syncWorkspaceLocked(
	ctx context.Context, workspaceID string, mode syncMode, force bool, state *automaticJobState,
) (*SyncResult, error) {
	cfg, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, ErrNotConfigured
	}
	if err := s.prepareSyncAttempt(ctx, cfg, mode, force, state); err != nil {
		return nil, err
	}
	if err := s.checkPluginProviderAvailable(cfg); err != nil {
		s.recordFailure(ctx, workspaceID, cfg, err, mode)
		return nil, err
	}
	if s.bindsGitHubHost(cfg) && s.githubClients != nil {
		ctx, err = s.githubClients.BindWorkspaceGitHubHost(ctx, workspaceID, cfg.GitHubHost)
		if err != nil {
			s.recordFailure(ctx, workspaceID, cfg, err, mode)
			return nil, err
		}
	}
	ctx = syncContext(ctx, cfg, mode)

	files, err := s.fetchSyncFiles(ctx, cfg, state)
	if err != nil {
		return nil, s.handleSyncFetchFailure(ctx, workspaceID, cfg, mode, state, err)
	}
	files, err = s.refreshAutomaticFilesAfterCredentialChange(ctx, cfg, mode, state, files)
	if err != nil {
		return nil, err
	}
	var result *SyncResult
	apply := func(applyCtx context.Context) error {
		var applyErr error
		result, applyErr = s.applyFetchedFiles(applyCtx, cfg, files, mode)
		return applyErr
	}
	if s.bindsGitHubHost(cfg) && s.githubClients != nil {
		err = s.githubClients.CommitWorkspaceGitHubHost(ctx, workspaceID, apply)
	} else {
		err = apply(ctx)
	}
	if err != nil {
		s.recordFailure(ctx, workspaceID, cfg, err, mode)
	}
	return result, err
}

func (s *Service) prepareSyncAttempt(
	ctx context.Context, cfg *Config, mode syncMode, force bool, state *automaticJobState,
) error {
	if state != nil {
		if state.isCancelled() {
			return errAutomaticJobInvalidated
		}
		s.refreshCredentialFingerprint(ctx, cfg, s.now().UTC())
		force = state.forceRequested()
	}
	if !s.shouldRunAutomaticSync(cfg, mode, force) {
		return errAutomaticSyncNotDue
	}
	return nil
}

func (s *Service) fetchSyncFiles(ctx context.Context, cfg *Config, state *automaticJobState) ([]fetchedFile, error) {
	if s.usesPluginFetch(cfg) {
		return s.fetchPluginSyncFiles(ctx, cfg)
	}
	if state == nil {
		return s.fetchFiles(ctx, cfg)
	}
	return s.fetchStableAutomaticFiles(ctx, cfg, state)
}

// fetchPluginSyncFiles fetches a plugin-contributed source in one atomic Git
// operation. The automatic continuation machinery (multi-round API fetch with
// credential-change detection between rounds) does not apply: one clone fetch
// returns the whole file set.
func (s *Service) fetchPluginSyncFiles(ctx context.Context, cfg *Config) ([]fetchedFile, error) {
	if s.pluginSourceFetch == nil {
		return nil, fmt.Errorf("%w: plugin sync fetch is not configured", reposync.ErrProviderUnavailable)
	}
	sourceFiles, err := s.pluginSourceFetch(ctx, sourceForConfig(cfg))
	if err != nil {
		return nil, err
	}
	var files []fetchedFile
	for _, source := range sourceFiles {
		if !isSyncableFile(path.Base(source.Path)) {
			continue
		}
		if source.TooLarge {
			return nil, fmt.Errorf("failed to fetch %s: synced file is too large", source.Path)
		}
		files = append(files, fetchedFile{path: source.Path, content: source.Content})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files, nil
}

func (s *Service) handleSyncFetchFailure(
	ctx context.Context,
	workspaceID string,
	cfg *Config,
	mode syncMode,
	state *automaticJobState,
	syncErr error,
) error {
	var deferred *github.AdmissionDeferredError
	if errors.As(syncErr, &deferred) {
		return syncErr
	}
	if state != nil && state.isCancelled() {
		return errAutomaticJobInvalidated
	}
	if errors.Is(syncErr, errAutomaticJobInvalidated) {
		return syncErr
	}
	s.recordFailure(ctx, workspaceID, cfg, syncErr, mode)
	return syncErr
}

func (s *Service) refreshAutomaticFilesAfterCredentialChange(
	ctx context.Context, cfg *Config, mode syncMode, state *automaticJobState, files []fetchedFile,
) ([]fetchedFile, error) {
	if state == nil {
		return files, nil
	}
	validationErr := s.validateAutomaticContinuation(ctx, cfg, state)
	if validationErr == nil {
		return files, nil
	}
	if !errors.Is(validationErr, errAutomaticCredentialChanged) {
		return nil, validationErr
	}
	files, err := s.fetchStableAutomaticFiles(ctx, cfg, state)
	if err != nil {
		return nil, s.handleSyncFetchFailure(ctx, cfg.WorkspaceID, cfg, mode, state, err)
	}
	return files, nil
}

func (s *Service) recordFailure(ctx context.Context, workspaceID string, cfg *Config, syncErr error, mode syncMode) {
	now := s.now().UTC()
	directive := buildFailureDirective(cfg, syncErr, now, s.jitter)
	incSyncFailure(cfg.Provider, directive.CircuitClass)
	persistCtx, cancel := terminalSyncPersistenceContext(ctx, mode)
	defer cancel()
	if err := s.store.RecordSyncFailure(persistCtx, workspaceID, safeSyncErrorMessage(syncErr), directive, now); err != nil {
		s.logger.Warn("failed to record sync failure",
			zap.String("workspace_id", cfg.WorkspaceID), zap.Error(err))
		return
	}
	fields := []zap.Field{
		zap.String("workspace_id", cfg.WorkspaceID),
		zap.String("provider", cfg.Provider),
		zap.String("failure_class", directive.Class),
		zap.Bool("poll_suspended", directive.Suspended),
		zap.String("retry_source", string(directive.RetrySource)),
		zap.String("error", safeSyncErrorMessage(syncErr)),
	}
	if directive.NextAttemptAt != nil {
		fields = append(fields, zap.Time("next_attempt_at", *directive.NextAttemptAt))
	}
	if directive.Suspended && !cfg.PollSuspended {
		incWorkflowSyncTransition(
			"suspended", cfg.Provider, directive.Class, string(directive.RetrySource),
		)
		s.logger.Warn("workflow sync polling suspended", fields...)
		return
	}
	s.logger.Warn("workflow sync attempt failed", fields...)
}

// fetchFiles lists the configured directory and downloads every workflow
// definition file in it (non-recursive), dispatching to the configured
// provider. File selection, ordering, and error wrapping are shared; only
// listing and content-fetch are provider-specific.
func (s *Service) fetchFiles(ctx context.Context, cfg *Config) ([]fetchedFile, error) {
	entries, err := s.listProviderEntries(ctx, cfg)
	if err != nil {
		return nil, err
	}
	get, err := s.fileGetterForConfig(cfg)
	if err != nil {
		return nil, err
	}
	var files []fetchedFile
	for _, entry := range entries {
		if !entry.IsFile || !isSyncableFile(entry.Name) {
			continue
		}
		content, err := get(ctx, entry.Path)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch %s: %w", entry.Path, err)
		}
		files = append(files, fetchedFile{path: entry.Path, content: content})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files, nil
}

type fetchContinuation struct {
	configFingerprint     string
	credentialFingerprint string
	generation            uint64
	entries               []reposync.Entry
	files                 []fetchedFile
	nextEntry             int
	directoryLoaded       bool
}

func (s *Service) fetchStableAutomaticFiles(
	ctx context.Context, cfg *Config, state *automaticJobState,
) ([]fetchedFile, error) {
	for {
		files, err := s.fetchAutomaticFiles(ctx, cfg, state)
		if err != nil {
			return nil, err
		}
		if err := s.validateAutomaticContinuation(ctx, cfg, state); err != nil {
			if errors.Is(err, errAutomaticCredentialChanged) {
				continue
			}
			return nil, err
		}
		return files, nil
	}
}

func (s *Service) fetchAutomaticFiles(
	ctx context.Context, cfg *Config, state *automaticJobState,
) ([]fetchedFile, error) {
	for {
		continuation, err := s.automaticFetchContinuation(ctx, cfg, state)
		if errors.Is(err, errAutomaticCredentialChanged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := s.loadAutomaticContinuationDirectory(ctx, cfg, state, continuation); errors.Is(err, errAutomaticCredentialChanged) {
			continue
		} else if err != nil {
			return nil, err
		}
		if err := s.fetchAutomaticContinuationEntries(ctx, cfg, state, continuation); errors.Is(err, errAutomaticCredentialChanged) {
			continue
		} else if err != nil {
			return nil, err
		}
		if err := s.validateAutomaticContinuation(ctx, cfg, state); errors.Is(err, errAutomaticCredentialChanged) {
			continue
		} else if err != nil {
			return nil, err
		}
		files := append([]fetchedFile(nil), continuation.files...)
		sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
		return files, nil
	}
}

func (s *Service) automaticFetchContinuation(
	ctx context.Context, cfg *Config, state *automaticJobState,
) (*fetchContinuation, error) {
	if state.isCancelled() {
		return nil, errAutomaticJobInvalidated
	}
	credentialFingerprint, err := s.currentCredentialFingerprint(ctx, cfg)
	if err != nil {
		return nil, err
	}
	continuation := state.getContinuation()
	if continuation == nil {
		continuation = &fetchContinuation{
			configFingerprint:     cfg.ConfigFingerprint,
			credentialFingerprint: credentialFingerprint,
			generation:            state.currentGeneration(),
		}
		if !state.setContinuation(continuation) {
			return nil, errAutomaticJobInvalidated
		}
	}
	if continuation.configFingerprint != cfg.ConfigFingerprint ||
		continuation.generation != state.currentGeneration() {
		return nil, errAutomaticJobInvalidated
	}
	if continuation.credentialFingerprint != credentialFingerprint {
		s.refreshCredentialFingerprint(ctx, cfg, s.now().UTC())
		state.restartContinuation()
		return nil, errAutomaticCredentialChanged
	}
	if err := s.validateAutomaticContinuation(ctx, cfg, state); err != nil {
		return nil, err
	}
	return continuation, nil
}

func (s *Service) loadAutomaticContinuationDirectory(
	ctx context.Context, cfg *Config, state *automaticJobState, continuation *fetchContinuation,
) error {
	if continuation.directoryLoaded {
		return nil
	}
	entries, err := s.listProviderEntries(ctx, cfg)
	if err != nil {
		if validationErr := s.validateAutomaticContinuation(ctx, cfg, state); validationErr != nil {
			return validationErr
		}
		return err
	}
	if err := s.validateAutomaticContinuation(ctx, cfg, state); err != nil {
		return err
	}
	continuation.entries = entries
	continuation.directoryLoaded = true
	return nil
}

func (s *Service) fetchAutomaticContinuationEntries(
	ctx context.Context, cfg *Config, state *automaticJobState, continuation *fetchContinuation,
) error {
	get, err := s.fileGetterForConfig(cfg)
	if err != nil {
		return err
	}
	for continuation.nextEntry < len(continuation.entries) {
		if err := s.validateAutomaticContinuation(ctx, cfg, state); err != nil {
			return err
		}
		entry := continuation.entries[continuation.nextEntry]
		if !entry.IsFile || !isSyncableFile(entry.Name) {
			continuation.nextEntry++
			continue
		}
		content, err := get(ctx, entry.Path)
		if err != nil {
			if validationErr := s.validateAutomaticContinuation(ctx, cfg, state); validationErr != nil {
				return validationErr
			}
			return fmt.Errorf("failed to fetch %s: %w", entry.Path, err)
		}
		continuation.files = append(continuation.files, fetchedFile{path: entry.Path, content: content})
		continuation.nextEntry++
	}
	return nil
}

func (s *Service) validateAutomaticContinuation(
	ctx context.Context, cfg *Config, state *automaticJobState,
) error {
	if state.isCancelled() {
		return errAutomaticJobInvalidated
	}
	continuation := state.getContinuation()
	if continuation == nil {
		return nil
	}
	if continuation.configFingerprint != cfg.ConfigFingerprint ||
		continuation.generation != state.currentGeneration() {
		return errAutomaticJobInvalidated
	}
	credentialFingerprint, err := s.currentCredentialFingerprint(ctx, cfg)
	if err != nil {
		return err
	}
	if credentialFingerprint != continuation.credentialFingerprint {
		s.refreshCredentialFingerprint(ctx, cfg, s.now().UTC())
		state.restartContinuation()
		return errAutomaticCredentialChanged
	}
	return nil
}

func (s *Service) currentCredentialFingerprint(ctx context.Context, cfg *Config) (string, error) {
	provider := s.credentialFingerprintProvider(cfg.Provider)
	if provider == nil {
		return cfg.CredentialFingerprint, nil
	}
	fingerprint, err := provider.WorkspaceConnectionFingerprint(ctx, cfg.WorkspaceID)
	if err != nil {
		return "", err
	}
	if fingerprint == "" {
		return cfg.CredentialFingerprint, nil
	}
	return fingerprint, nil
}

func (s *Service) reader() reposync.Reader {
	return reposync.Reader{GitHub: s.githubClients, GitLab: s.gitlabClients}
}

func sourceForConfig(cfg *Config) reposync.Source {
	return reposync.Source{
		WorkspaceID: cfg.WorkspaceID, Provider: cfg.Provider, RepoOwner: cfg.RepoOwner, RepoName: cfg.RepoName,
		ProjectPath: cfg.ProjectPath, GitRemote: cfg.GitRemote, Branch: cfg.Branch, Path: cfg.Path,
	}
}

// listProviderEntries lists the configured directory for cfg.Provider.
func (s *Service) listProviderEntries(ctx context.Context, cfg *Config) ([]reposync.Entry, error) {
	return s.reader().List(ctx, sourceForConfig(cfg))
}

func (s *Service) fileGetterForConfig(cfg *Config) (reposync.FileGetter, error) {
	return s.reader().Getter(sourceForConfig(cfg))
}

// contentHash is a stable digest of the fetched file set. It is recorded on
// the config row for observability only — every sync reconciles regardless
// (repairing local drift), with the applier writing only actual differences.
func contentHash(files []fetchedFile) string {
	h := sha256.New()
	for _, f := range files {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", f.path, len(f.content))
		h.Write(f.content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// parseFiles decodes and validates each fetched file. Files that fail to
// parse are reported as warnings and passed through with a nil export, which
// tells the applier to leave their previously-synced workflows untouched.
func parseFiles(files []fetchedFile) ([]workflowservice.SyncFileExport, []string) {
	parsed := make([]workflowservice.SyncFileExport, 0, len(files))
	var warnings []string
	for _, f := range files {
		export, err := parseExport(f.path, f.content)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", f.path, err))
			parsed = append(parsed, workflowservice.SyncFileExport{Path: f.path})
			continue
		}
		parsed = append(parsed, workflowservice.SyncFileExport{Path: f.path, Export: export})
	}
	return parsed, warnings
}

func parseExport(path string, data []byte) (*workflowmodels.WorkflowExport, error) {
	export := &workflowmodels.WorkflowExport{}
	var err error
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		err = json.Unmarshal(data, export)
	} else {
		err = yaml.Unmarshal(data, export)
	}
	if err != nil {
		return nil, fmt.Errorf("not a valid workflow export file: %w", err)
	}
	if err := export.Validate(); err != nil {
		return nil, err
	}
	return export, nil
}

// SyncDueConfigs runs a periodic sync for every workspace whose interval has
// elapsed. Failures are recorded on the config row and logged, never fatal.
// Before deciding whether to sync, each config's credential fingerprint is
// re-checked: a changed fingerprint (reconnect/rotate/revoke) resets an open
// circuit and forces an immediate attempt, so a fixed credential resumes
// syncing on this tick rather than waiting out the remaining backoff. A
// config whose circuit is still open after that check is skipped without
// ever calling the provider — this is the behavior AC-9 (auth backoff)
// requires: a broken credential/config does not keep costing GitHub/GitLab
// requests every tick.
func (s *Service) SyncDueConfigs(ctx context.Context) {
	configs, err := s.store.ListConfigs(ctx)
	if err != nil {
		s.logger.Warn("failed to list workflow sync configs", zap.Error(err))
		return
	}
	now := s.now().UTC()
	for _, cfg := range configs {
		if ctx.Err() != nil {
			return
		}
		lock := s.workspaceLock(cfg.WorkspaceID)
		if !lock.TryLock() {
			continue
		}
		forceSync := s.refreshCredentialFingerprint(ctx, cfg, now)
		if cfg.circuitOpen(now) || cfg.PollSuspended {
			incCircuitSkip(cfg.Provider)
			lock.Unlock()
			continue
		}
		if !cfg.PollEnabled {
			lock.Unlock()
			continue
		}
		if !forceSync && !isSyncDue(cfg, now) {
			lock.Unlock()
			continue
		}
		lock.Unlock()
		s.dispatchAutomaticSync(cfg.WorkspaceID, forceSync)
	}
}

func (s *Service) dispatchAutomaticSync(workspaceID string, force bool) {
	s.automaticMu.Lock()
	if state := s.automaticInFlight[workspaceID]; state != nil {
		if force {
			state.requestForceAndRestart()
		}
		s.automaticMu.Unlock()
		return
	}
	state := newAutomaticJobState(force)
	s.automaticInFlight[workspaceID] = state
	var pool *automaticScheduler
	if s.automaticPool == nil {
		poolCtx, cancel := context.WithCancel(context.Background())
		s.automaticCancel = cancel
		pool = newAutomaticScheduler(poolCtx, s.automaticWorkers, s.runAutomaticJob, func() {
			s.automaticPoolIdle(pool)
		})
		s.automaticPool = pool
	} else {
		pool = s.automaticPool
	}
	s.automaticMu.Unlock()
	if !pool.enqueue(automaticJob{workspaceID: workspaceID, force: force, state: state}) {
		s.finishAutomaticJob(workspaceID, state)
	}
}

func (s *Service) automaticPoolIdle(pool *automaticScheduler) {
	s.automaticMu.Lock()
	if s.automaticPool != pool || len(s.automaticInFlight) != 0 {
		s.automaticMu.Unlock()
		return
	}
	s.automaticPool = nil
	cancel := s.automaticCancel
	s.automaticCancel = nil
	pool.close()
	s.automaticMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Service) runAutomaticJob(ctx context.Context, job automaticJob) automaticJobResult {
	if job.state == nil || job.state.isCancelled() {
		s.finishAutomaticJob(job.workspaceID, job.state)
		return automaticJobResult{}
	}
	jobCtx := github.WithNonBlockingGitHubAdmission(
		github.WithGitHubWorkClass(ctx, github.WorkClassBackground),
	)
	jobGeneration := job.state.currentGeneration()
	_, err := s.syncWorkspaceWithAutomaticState(jobCtx, job.workspaceID, syncAutomatic, job.force, job.state)
	if errors.Is(err, errAutomaticSyncNotDue) || errors.Is(err, errAutomaticJobInvalidated) {
		s.finishAutomaticJob(job.workspaceID, job.state)
		return automaticJobResult{}
	}
	var deferred *github.AdmissionDeferredError
	if errors.As(err, &deferred) {
		return automaticJobResult{
			wait: func(ctx context.Context) error {
				return waitAutomaticJobAdmission(ctx, deferred, job.state, jobGeneration)
			},
			discard: func() { s.finishAutomaticJob(job.workspaceID, job.state) },
		}
	}
	s.finishAutomaticJob(job.workspaceID, job.state)
	return automaticJobResult{}
}

func (s *Service) finishAutomaticJob(workspaceID string, state *automaticJobState) {
	s.automaticMu.Lock()
	if s.automaticInFlight[workspaceID] == state {
		delete(s.automaticInFlight, workspaceID)
	}
	s.automaticMu.Unlock()
	if state != nil {
		state.finish()
	}
}

func (s *Service) waitAutomaticSyncs() {
	s.automaticMu.Lock()
	pool := s.automaticPool
	cancel := s.automaticCancel
	states := make([]*automaticJobState, 0, len(s.automaticInFlight))
	for _, state := range s.automaticInFlight {
		states = append(states, state)
	}
	s.automaticPool = nil
	s.automaticCancel = nil
	s.automaticInFlight = make(map[string]*automaticJobState)
	s.automaticMu.Unlock()
	for _, state := range states {
		state.invalidate(true)
	}
	if cancel != nil {
		cancel()
	}
	if pool != nil {
		pool.stop()
	}
}

func (s *Service) invalidateAutomaticJob(workspaceID string) {
	s.automaticMu.Lock()
	state := s.automaticInFlight[workspaceID]
	s.automaticMu.Unlock()
	if state != nil {
		state.invalidate(true)
	}
}

func waitAutomaticJobAdmission(
	ctx context.Context, deferred *github.AdmissionDeferredError, state *automaticJobState,
	expectedGeneration uint64,
) error {
	changed, ready, err := state.admissionWaitSnapshot(expectedGeneration)
	if err != nil || ready {
		return err
	}
	var timer *time.Timer
	var timerC <-chan time.Time
	if deferred.Delay > 0 {
		timer = time.NewTimer(deferred.Delay)
		timerC = timer.C
		defer timer.Stop()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-changed:
		if state.isCancelled() {
			return errAutomaticJobInvalidated
		}
		return nil
	case <-deferred.TrackerChanged:
		return nil
	case <-deferred.Changed:
		return nil
	case <-timerC:
		return nil
	}
}

func terminalSyncPersistenceContext(ctx context.Context, mode syncMode) (context.Context, context.CancelFunc) {
	if mode != syncManual {
		return ctx, func() {}
	}
	return context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
}

func syncContext(ctx context.Context, cfg *Config, mode syncMode) context.Context {
	if mode == syncAutomatic && cfg.Provider == ProviderGitHub {
		return github.WithGitHubWorkClass(ctx, github.WorkClassBackground)
	}
	return ctx
}

func (s *Service) shouldRunAutomaticSync(cfg *Config, mode syncMode, force bool) bool {
	if mode != syncAutomatic {
		return true
	}
	if cfg.circuitOpen(s.now().UTC()) || cfg.PollSuspended || !cfg.PollEnabled {
		return false
	}
	return force || isSyncDue(cfg, s.now().UTC())
}

// refreshCredentialFingerprint re-derives the workspace's current credential
// fingerprint (when the configured provider exposes one) and resets cfg's
// circuit if it changed, persisting the reset immediately so it survives
// even if this tick does not go on to attempt a sync. Returns true when a
// reset happened, telling the caller to sync now regardless of the normal
// interval.
func (s *Service) refreshCredentialFingerprint(ctx context.Context, cfg *Config, now time.Time) bool {
	provider := s.credentialFingerprintProvider(cfg.Provider)
	if provider == nil {
		return false
	}
	fingerprint, err := provider.WorkspaceConnectionFingerprint(ctx, cfg.WorkspaceID)
	if err != nil || fingerprint == "" {
		return false
	}
	state := cfg.circuitState()
	previousFingerprint := state.Fingerprint
	changed := state.ResetIfFingerprintChanged(fingerprint)
	if !changed && previousFingerprint == "" && cfg.PollSuspended {
		// A suspended config may have failed before its first fingerprint was
		// available. Probe once when a credential identity becomes visible.
		state.RecordSuccess()
		changed = true
	}
	if !changed {
		cfg.applyCircuitState(state) // still record the first-observed fingerprint
		if previousFingerprint == "" && state.Fingerprint == fingerprint {
			if err := s.store.RecordCircuitState(ctx, cfg.WorkspaceID, state); err != nil {
				s.logger.Warn("failed to persist credential fingerprint",
					zap.String("workspace_id", cfg.WorkspaceID), zap.Error(err))
			}
		}
		return false
	}
	cfg.applyCircuitState(state)
	cfg.LastErrorClass = ""
	cfg.PollSuspended = false
	cfg.PollSuspensionReason = ""
	incCircuitReset(cfg.Provider, "credential")
	if err := s.store.RecordCircuitState(ctx, cfg.WorkspaceID, state); err != nil {
		s.logger.Warn("failed to persist credential-triggered circuit reset",
			zap.String("workspace_id", cfg.WorkspaceID), zap.Error(err))
	}
	return true
}

func (s *Service) credentialFingerprintProvider(provider string) CredentialFingerprintProvider {
	switch provider {
	case ProviderGitHub:
		if p, ok := s.githubClients.(CredentialFingerprintProvider); ok {
			return p
		}
		return nil
	case ProviderGitLab:
		if p, ok := s.gitlabClients.(CredentialFingerprintProvider); ok {
			return p
		}
		return nil
	default:
		return nil
	}
}

// WorkflowSyncCircuitSummary aggregates the current circuit-breaker state
// across every configured workflow-sync target, for the health checker
// (internal/health.WorkflowSyncStatusProvider). It returns only bounded
// counts by failure class — never workspace IDs, repository/project
// identifiers, or error text.
func (s *Service) WorkflowSyncCircuitSummary(ctx context.Context) (workflowSyncCircuitSummary, error) {
	configs, err := s.store.ListConfigs(ctx)
	if err != nil {
		return workflowSyncCircuitSummary{}, err
	}
	now := time.Now().UTC()
	summary := workflowSyncCircuitSummary{Total: len(configs)}
	for _, cfg := range configs {
		if !cfg.circuitOpen(now) && !cfg.PollSuspended {
			continue
		}
		switch cfg.FailureClass {
		case authcircuit.FailureClassAuth:
			summary.OpenAuth++
		case authcircuit.FailureClassConfig:
			summary.OpenConfig++
		default:
			summary.OpenTransient++
		}
	}
	return summary, nil
}

// workflowSyncCircuitSummary mirrors health.WorkflowSyncCircuitSummary
// field-for-field. It is defined locally (rather than importing the health
// package here) to avoid making workflowsync depend on health; the health
// package's checker consumes this through structural typing via its own
// WorkflowSyncStatusProvider interface, matching the rest of this file's
// provider-interface pattern.
type workflowSyncCircuitSummary struct {
	Total         int
	OpenAuth      int
	OpenConfig    int
	OpenTransient int
}

func isSyncDue(cfg *Config, now time.Time) bool {
	if !cfg.PollEnabled || cfg.PollSuspended {
		return false
	}
	if cfg.NextAttemptAt != nil {
		return !now.Before(*cfg.NextAttemptAt)
	}
	if cfg.LastSyncedAt == nil {
		return true
	}
	return now.Sub(*cfg.LastSyncedAt) >= time.Duration(cfg.IntervalSeconds)*time.Second
}
