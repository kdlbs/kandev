package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/secrets"
	spritesutil "github.com/kandev/kandev/internal/sprites"
	"github.com/kandev/kandev/internal/task/models"
)

type RemoteAuthAgentLister interface {
	ListEnabled() []agents.Agent
}

// spriteFileUploader implements FileUploader for a Sprites instance.
type spriteFileUploader struct {
	sprite      *sprites.Sprite
	runtime     *SpritesExecutor
	token       string
	backend     spriteBackend
	allowedRoot string
}

func (u *spriteFileUploader) ReadFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if u.runtime == nil && u.backend != spriteBackendV2 {
		reader, ok := u.sprite.Filesystem().(interface {
			ReadFileContext(context.Context, string) ([]byte, error)
		})
		if ok {
			return reader.ReadFileContext(ctx, path)
		}
		return u.sprite.Filesystem().ReadFile(path)
	}
	data, err := u.runtime.readSpriteFile(ctx, u.token, u.sprite, u.backend, u.allowedRoot, path)
	if err == nil {
		return data, err
	}
	if isSpritesNotFound(err) {
		return nil, &fs.PathError{Op: fileReadOperation, Path: path, Err: fs.ErrNotExist}
	}
	return data, err
}

func isSpritesNotFound(err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "not found") || strings.Contains(message, "http 404") || strings.Contains(message, "status 404")
}

func (u *spriteFileUploader) WriteFile(ctx context.Context, path string, data []byte, mode os.FileMode) error {
	if u.runtime == nil {
		return u.sprite.Filesystem().WriteFileContext(ctx, path, data, mode)
	}
	return u.runtime.writeFileWithRetry(ctx, u.token, u.sprite, u.backend, u.allowedRoot, path, data, mode)
}

func (u *spriteFileUploader) RunCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return u.runtime.runSpriteCommandOutput(ctx, u.token, u.sprite, u.backend, name, args...)
}

type commandOutputRunner interface {
	RunCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error)
}

const (
	spritesAgentctlPort  = 8765
	spritesWorkspacePath = "/workspace"
	spritesNamePrefix    = "kandev-"
	// spriteStepTimeout caps cheap one-shot API calls (create sprite, reconnect,
	// network policy). These are pure JSON round-trips; if they exceed 2 minutes
	// the API is unhealthy and retrying longer won't help.
	spriteStepTimeout       = 120 * time.Second
	spriteAPIRequestTimeout = 30 * time.Second
	// spriteUploadTimeout caps file uploads from the user's machine to the
	// sprite (agentctl ~21 MB, credential files, skill files). Sized for slow
	// home connections — a 21 MB push needs ~1.4 Mbit/s to fit in 2 min, which
	// many residential uplinks can't sustain.
	spriteUploadTimeout = 10 * time.Minute
	// An attempt can use the full budget so progressing transfers are not cut short.
	spriteUploadAttemptTimeout = spriteUploadTimeout
	spriteHealthTimeout        = 15 * time.Second
	spriteDestroyTimeout       = 30 * time.Second
	spriteHealthRetryWait      = 500 * time.Millisecond
	spriteOutputMaxLines       = 20
	spriteUploadMaxRetries     = 3
)

// SpritesProxySession tracks an active port-forwarding session to a sprite.
type SpritesProxySession struct {
	spriteName   string
	localPort    int
	proxySession *sprites.ProxySession
	listener     net.Listener
	done         chan struct{}
	cancel       context.CancelFunc
}

// SpritesExecutor implements ExecutorBackend for Sprites.dev remote sandboxes.
type SpritesExecutor struct {
	secretStore           secrets.SecretStore
	agentList             RemoteAuthAgentLister
	agentctlResolver      *AgentctlResolver
	logger                *logger.Logger
	agentctlPort          int
	spriteAPIBaseURL      string
	recoveryClientFactory func(string) *sprites.Client
	e2eContinuityProvider *e2eContinuitySpritesProvider
	controllerLocks       spriteControllerLocks
	spriteLaunchNames     map[string]string
	spriteNameUseCounts   map[string]int
	mu                    sync.RWMutex
	proxies               map[string]*SpritesProxySession
	tokens                map[string]string // cached API tokens per instance
}

// NewSpritesExecutor creates a new Sprites runtime.
func NewSpritesExecutor(
	secretStore secrets.SecretStore,
	agentList RemoteAuthAgentLister,
	resolver *AgentctlResolver,
	agentctlPort int,
	log *logger.Logger,
) *SpritesExecutor {
	return &SpritesExecutor{
		secretStore:         secretStore,
		agentList:           agentList,
		agentctlResolver:    resolver,
		logger:              log.WithFields(zap.String("runtime", "sprites")),
		agentctlPort:        agentctlPort,
		spriteAPIBaseURL:    defaultSpritesAPIBaseURL,
		proxies:             make(map[string]*SpritesProxySession),
		tokens:              make(map[string]string),
		spriteLaunchNames:   make(map[string]string),
		spriteNameUseCounts: make(map[string]int),
	}
}

func (r *SpritesExecutor) Name() executor.Name {
	return executor.NameSprites
}

func (r *SpritesExecutor) SpriteNamesInUse(names []string) (map[string]bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = r.spriteNameUseCounts[name] > 0
	}
	return result, nil
}

func (r *SpritesExecutor) trackSpriteName(instanceID, name string) {
	if instanceID == "" || name == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.spriteLaunchNames == nil {
		r.spriteLaunchNames = make(map[string]string)
	}
	if r.spriteNameUseCounts == nil {
		r.spriteNameUseCounts = make(map[string]int)
	}
	if previous := r.spriteLaunchNames[instanceID]; previous != "" {
		r.spriteNameUseCounts[previous]--
		if r.spriteNameUseCounts[previous] <= 0 {
			delete(r.spriteNameUseCounts, previous)
		}
	}
	r.spriteLaunchNames[instanceID] = name
	r.spriteNameUseCounts[name]++
}

func (r *SpritesExecutor) untrackSpriteName(instanceID string) {
	if instanceID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.spriteLaunchNames[instanceID]
	if name == "" {
		return
	}
	delete(r.spriteLaunchNames, instanceID)
	r.spriteNameUseCounts[name]--
	if r.spriteNameUseCounts[name] <= 0 {
		delete(r.spriteNameUseCounts, name)
	}
}

// SetE2EContinuityProvider enables the hermetic Sprite provider used by the
// managed Playwright restart journey. It is only available to E2E mock runs.
func (r *SpritesExecutor) SetE2EContinuityProvider(dir string) error {
	if os.Getenv(E2EMockEnvVar) != E2EMockEnabledValue {
		return errors.New("E2E continuity provider requires KANDEV_E2E_MOCK=true")
	}
	provider, err := newE2EContinuitySpritesProvider(dir)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.e2eContinuityProvider = provider
	// Unexpected provider calls in a restart fixture must never reach the public API.
	r.spriteAPIBaseURL = "http://127.0.0.1:0"
	r.mu.Unlock()
	return nil
}

func (r *SpritesExecutor) continuityProvider() *e2eContinuitySpritesProvider {
	r.mu.RLock()
	provider := r.e2eContinuityProvider
	r.mu.RUnlock()
	return provider
}

func (r *SpritesExecutor) newSpritesClient(token string) *sprites.Client {
	return r.newSpritesClientWithHTTPTimeout(token, spriteAPIRequestTimeout)
}

func (r *SpritesExecutor) newSpritesUploadClient(token string) *sprites.Client {
	return r.newSpritesClientWithHTTPTimeout(token, 0)
}

func (r *SpritesExecutor) newSpritesClientWithHTTPTimeout(token string, timeout time.Duration) *sprites.Client {
	baseURL := strings.TrimSpace(r.spriteAPIBaseURL)
	if baseURL == "" {
		baseURL = defaultSpritesAPIBaseURL
	}
	// Use dedicated WebSockets. A pooled control connection can reset the
	// agentctl probe even when the private Sprite proxy is reachable.
	client := &http.Client{Transport: http.DefaultTransport, Timeout: timeout}
	return sprites.New(token, sprites.WithBaseURL(baseURL), sprites.WithHTTPClient(client), sprites.WithDisableControl())
}

func (r *SpritesExecutor) newSpritesV2Client(token string) *spritesv2.Client {
	baseURL := strings.TrimSpace(r.spriteAPIBaseURL)
	if baseURL == "" {
		baseURL = defaultSpritesAPIBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(baseURL, "/v1") {
		baseURL += "/v1"
	}
	return spritesv2.NewClient(spritesv2.WithBaseURL(baseURL), spritesv2.WithToken(token))
}

func (r *SpritesExecutor) HealthCheck(_ context.Context) error {
	return nil
}

func (r *SpritesExecutor) ResumeRemoteInstance(_ context.Context, req *ExecutorCreateRequest) error {
	if req == nil {
		return fmt.Errorf("request is nil")
	}
	return nil
}

func spriteRecoveryError(req *ExecutorCreateRequest, reconnect bool, err error) error {
	if !spritesShouldRecoverController(req, reconnect) {
		return err
	}
	return &agentruntime.SessionRecoveryGuardError{SessionID: req.SessionID, Cause: err, Retryable: true, Reason: agentruntime.RecoveryReasonRemoteRecoveryFailed}
}

func (r *SpritesExecutor) CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	baseCtx := preparationContext(ctx)
	if req.WorkspaceReuseRequired && !spritesShouldReconnect(req) {
		return nil, fmt.Errorf("%w: missing canonical Sprite handle", models.ErrWorkspaceReuseUnsafe)
	}
	if err := validateAgentctlStartupConfig(req.AgentctlStartupConfig); err != nil {
		return nil, fmt.Errorf("invalid agentctl startup configuration: %w", err)
	}
	if _, err := validateRemoteContributions(req.RemoteContributions); err != nil {
		return nil, err
	}
	if _, err := validateContributionDestinations(req.ContributionDestinations); err != nil {
		return nil, err
	}
	token := req.Env["SPRITES_API_TOKEN"]
	if token == "" {
		return nil, fmt.Errorf("SPRITES_API_TOKEN not set in execution environment (configure it in the executor profile)")
	}

	if spritesShouldReconnect(req) && agentruntime.IsPassiveSandboxAccess(ctx) && ResumeAttemptIDFromContext(ctx) == "" {
		// File and Git inspection can attach to a running workspace but cannot wake it.
		state, err := r.spriteStatus(ctx, token, getMetadataString(req.Metadata, MetadataKeySpriteName), req.Metadata)
		if err != nil || state.State != spriteStateRunning {
			return nil, ErrSandboxPaused
		}
		if req.PreviousExecutionID != "" && (req.DurableJournalInitialize == nil || !*req.DurableJournalInitialize) {
			return nil, ErrSessionRecoveryRequired
		}
	}

	r.mu.Lock()
	r.tokens[req.InstanceID] = token
	r.mu.Unlock()

	reconnect := spritesShouldReconnect(req)
	spriteName := r.resolveSpriteName(req, reconnect)
	r.trackSpriteName(req.InstanceID, spriteName)
	keepSpriteNameTracked := false
	defer func() {
		if !keepSpriteNameTracked {
			r.untrackSpriteName(req.InstanceID)
		}
	}()
	client := r.newSpritesClient(token)
	progressPlan := newSpritesProgressPlan(reconnect)
	reportStep := newSpritesStepReporter(req.OnProgress, progressPlan)
	var createStep PrepareStep
	report := func(key spritesStepKey, step PrepareStep) {
		if key == spriteStepCreateSprite {
			createStep = step
		}
		reportStep(key, step)
	}
	destroyOnFailure := !reconnect
	var sprite *sprites.Sprite
	cleanupLaunchFailure := func(cause error) (*ExecutorInstance, error) {
		if cleanupErr := r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure); cleanupErr != nil {
			spriteCleanupWarning(&createStep, spriteName)
			report(spriteStepCreateSprite, createStep)
			return nil, fmt.Errorf("%w (Sprite %q may remain after cleanup failed)", cause, spriteName)
		}
		return nil, cause
	}

	r.logger.Info("creating sprite instance",
		zap.String("instance_id", req.InstanceID),
		zap.String(MetadataKeySpriteName, spriteName),
		zap.Bool("reconnect_required", reconnect))

	// Step 0: Create or reconnect sprite. On reconnect-then-not-found we fall
	// through to fresh provisioning under a new name on the same branch.
	launchCtx, launchCancel := withLaunchPhaseTimeout(baseCtx)
	defer launchCancel()
	sprite, err := r.stepCreateSprite(launchCtx, client, token, spriteName, req.Metadata, reconnect, report)
	if err != nil {
		if reconnect && errors.Is(err, spritesutil.ErrSpriteNotFound) {
			if !spritesMayAutoProvisionFreshOnMissing(req) {
				return cleanupLaunchFailure(fmt.Errorf("%w: %w: existing Sprite workspace is unavailable",
					models.ErrWorkspaceReuseUnsafe, spritesutil.ErrSpriteNotFound))
			}
			oldName := spriteName
			spriteName = r.fallbackToFreshSandbox(req, progressPlan, report, oldName)
			r.trackSpriteName(req.InstanceID, spriteName)
			reconnect = false
			destroyOnFailure = true
			launchCancel()
			launchCtx, launchCancel = withLaunchPhaseTimeout(baseCtx)
			defer launchCancel()
			sprite, err = r.stepCreateSprite(launchCtx, client, token, spriteName, req.Metadata, false, report)
		}
		if err != nil {
			return cleanupLaunchFailure(err)
		}
	}
	backend, err := r.readSpriteBackend(launchCtx, token, spriteName)
	if err != nil {
		return cleanupLaunchFailure(fmt.Errorf("verify Sprite backend: %w", err))
	}
	if err := resolveSpriteBackendBinding(backend, getMetadataString(req.Metadata, MetadataKeySpriteBackend), reconnect); err != nil {
		return cleanupLaunchFailure(err)
	}
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata[MetadataKeySpriteBackend] = string(backend)
	if !reconnect {
		if warning := spriteResourceWarning(backend, req.Metadata); warning != "" {
			r.logger.Warn("sprite resources were not applied",
				zap.String("instance_id", req.InstanceID), zap.String("backend", string(backend)))
			createStep.Warning = warning
			createStep.WarningDetail = spriteResourceWarningDetail
			report(spriteStepCreateSprite, createStep)
		}
		if err := r.stepApplyNetworkPolicy(launchCtx, client, token, backend, spriteName, req, report); err != nil {
			return cleanupLaunchFailure(err)
		}
	}
	remoteHomeDir := ""
	if !reconnect {
		remoteHomeDir, err = r.preflightSpritesNewLaunch(launchCtx, token, sprite, backend, req)
		if err != nil {
			return cleanupLaunchFailure(err)
		}
		r.logger.Info("fresh Sprite preflight complete", zap.String("instance_id", req.InstanceID), zap.String(MetadataKeySpriteName, spriteName))
	}
	if err := r.prepareSpritesDeliveryJournal(launchCtx, sprite, backend, token, req, reconnect); err != nil {
		return cleanupLaunchFailure(err)
	}
	if err := r.preflightGitHubCredentialBroker(launchCtx, sprite, backend, token, req); err != nil {
		return cleanupLaunchFailure(err)
	}
	launchCancel()

	// Steps 1-3: Upload agentctl, credentials, prepare script
	if err := r.stepSetupEnvironment(baseCtx, sprite, req, reconnect, backend, token, remoteHomeDir, report, ctx); err != nil {
		return cleanupLaunchFailure(err)
	}

	launchCtx, launchCancel = withLaunchPhaseTimeout(baseCtx)
	defer launchCancel()

	if err := r.prepareSpritesStateLayout(launchCtx, sprite, backend, token, req, reconnect); err != nil {
		return cleanupLaunchFailure(err)
	}

	// Step 4: Wait for agentctl health
	if err := r.stepWaitHealthy(launchCtx, sprite, backend, token, req, reconnect, report); err != nil {
		return cleanupLaunchFailure(spriteRecoveryError(req, reconnect, err))
	}

	r.reconcileSpritesDurableState(launchCtx, sprite, backend, token, req)

	// Step 5: Create or reuse agent instance
	instanceResponse, reusingExisting, err := r.stepEnsureAgentInstance(launchCtx, sprite, backend, token, req, reconnect, report)
	if err != nil {
		if errors.Is(err, errReconnectOwnerBlocked) {
			return cleanupLaunchFailure(spriteRecoveryError(req, reconnect, err))
		}
		return cleanupLaunchFailure(err)
	}
	instancePort := instanceResponse.Port

	// Port forwarding to the per-instance server
	localPort, err := r.setupPortForwarding(launchCtx, token, sprite, backend, spriteName, req.InstanceID, instancePort)
	if err != nil {
		return cleanupLaunchFailure(spriteRecoveryError(req, reconnect, err))
	}

	r.logger.Info("sprite instance ready",
		zap.String("instance_id", req.InstanceID),
		zap.String(MetadataKeySpriteName, spriteName),
		zap.Int(MetadataKeyLocalPort, localPort),
		zap.Int("instance_port", instancePort))

	instance := r.buildInstanceResult(req, spriteName, backend, sprite, localPort, instanceResponse, reusingExisting)
	keepSpriteNameTracked = true
	return instance, nil
}

func (r *SpritesExecutor) preflightGitHubCredentialBroker(
	ctx context.Context,
	sprite *sprites.Sprite,
	backend spriteBackend,
	token string,
	req *ExecutorCreateRequest,
) error {
	return runBrokerReachabilityPreflight(ctx, req.Env, func(
		ctx context.Context,
		command string,
		env map[string]string,
	) ([]byte, error) {
		stepCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return r.runSpriteLauncher(stepCtx, token, sprite, backend, req,
			r.buildSpriteEnv(env, req.AgentctlStartupConfig), []string{"sh", "-c", command}, nil)
	})
}

// resolveSpriteName determines the sprite name based on request and reconnect state.
func (r *SpritesExecutor) resolveSpriteName(req *ExecutorCreateRequest, reconnect bool) string {
	if !reconnect {
		return spritesNamePrefix + req.InstanceID[:12]
	}
	if name := getMetadataString(req.Metadata, MetadataKeySpriteName); name != "" {
		return name
	}
	suffix := req.PreviousExecutionID
	if len(suffix) > 12 {
		suffix = suffix[:12]
	}
	return spritesNamePrefix + suffix
}

// fallbackToFreshSandbox flips a stalled reconnect into a fresh provision. It
// emits a skipped "Reconnecting cloud sandbox" step carrying the user-facing
// warning that explains why we're reprovisioning, then mutates the live plan
// in place so the rest of CreateInstance streams the normal fresh-provision
// progress rows. Returns the new sprite name. The user-visible explanation is
// the only place we surface this transition.
func (r *SpritesExecutor) fallbackToFreshSandbox(
	req *ExecutorCreateRequest,
	plan *spritesProgressPlan,
	report func(spritesStepKey, PrepareStep),
	oldName string,
) string {
	newName := spritesNamePrefix + req.InstanceID[:12]
	branch := getMetadataString(req.Metadata, MetadataKeyWorktreeBranch)
	if branch == "" {
		branch = getMetadataString(req.Metadata, MetadataKeyBaseBranch)
	}

	r.logger.Info("sprite missing on reconnect, provisioning fresh",
		zap.String("instance_id", req.InstanceID),
		zap.String("old_sprite_name", oldName),
		zap.String("new_sprite_name", newName),
		zap.String("branch", branch))

	plan.replacePlan([]spritesStepKey{
		spriteStepCreateSprite,
		spriteStepApplyNetworkPolicy,
		spriteStepUploadAgentctl,
		spriteStepUploadCredentials,
		spriteStepRunPrepareScript,
		spriteStepWaitHealthy,
		spriteStepAgentInstance,
	})

	notice := beginStep("Reconnecting cloud sandbox")
	notice.Warning = "Previous sandbox is no longer available; provisioning a fresh one for this branch."
	notice.WarningDetail = fmt.Sprintf(
		"The Sprites sandbox %s could not be reached (it was likely destroyed or expired). "+
			"Kandev is starting a fresh sandbox %s on the same branch %s; this typically takes 30–60 seconds.",
		oldName, newName, branchOrPlaceholder(branch),
	)
	notice.Output = fmt.Sprintf("Old sandbox: %s\nNew sandbox: %s\nBranch: %s",
		oldName, newName, branchOrPlaceholder(branch))
	completeStepSkipped(&notice)
	report(spriteStepCreateSprite, notice)

	return newName
}

func branchOrPlaceholder(branch string) string {
	if branch == "" {
		return "(unknown)"
	}
	return branch
}

func spritesShouldReconnect(req *ExecutorCreateRequest) bool {
	if req == nil {
		return false
	}
	return req.PreviousExecutionID != "" || getMetadataString(req.Metadata, MetadataKeySpriteName) != ""
}

func spritesAgentInstanceID(req *ExecutorCreateRequest) string {
	if req == nil {
		return ""
	}
	if req.InstanceID != "" {
		return req.InstanceID
	}
	return req.PreviousExecutionID
}

// stepCreateSprite handles step 0: create or reconnect a sprite.
func (r *SpritesExecutor) stepCreateSprite(
	ctx context.Context,
	client *sprites.Client,
	token, name string,
	metadata map[string]interface{},
	reconnect bool,
	report func(spritesStepKey, PrepareStep),
) (*sprites.Sprite, error) {
	stepName := "Creating cloud sandbox"
	if reconnect {
		stepName = "Reconnecting cloud sandbox"
	}
	step := beginStep(stepName)
	report(spriteStepCreateSprite, step)

	var sprite *sprites.Sprite
	var err error
	if reconnect {
		sprite, err = r.reconnectSprite(ctx, client, name)
	} else {
		sprite, err = r.createSprite(ctx, client, token, name, metadata)
	}
	if err != nil {
		if !reconnect && !isDefiniteSpriteCreateRefusal(err) {
			if cleanupErr := deleteSpriteWithRetry(ctx, func(deleteCtx context.Context) error {
				return client.DeleteSprite(deleteCtx, name)
			}); cleanupErr != nil {
				spriteCleanupWarning(&step, name)
				err = fmt.Errorf("%w (Sprite %q may remain after cleanup failed)", err, name)
			}
		}
		completeStepError(&step, err.Error())
		report(spriteStepCreateSprite, step)
		return sprite, err
	}
	completeStepSuccess(&step)
	report(spriteStepCreateSprite, step)
	return sprite, nil
}

// stepSetupEnvironment handles steps 1-3: upload agentctl, credentials, and prepare script.
// Reconnecting to an existing sprite skips all steps and only refreshes agent instructions.
func (r *SpritesExecutor) stepSetupEnvironment(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	reconnect bool,
	backend spriteBackend,
	token string,
	remoteHomeDir string,
	report func(spritesStepKey, PrepareStep),
	helperContexts ...context.Context,
) error {
	if err := r.prepareSpriteGitHub(ctx, sprite, req, backend, token); err != nil {
		return err
	}
	if reconnect {
		if err := r.uploadInstructionFiles(ctx, sprite, req, backend, token); err != nil {
			return fmt.Errorf("failed to refresh agent instructions in the retained Sprite: %w", err)
		}
		return nil
	}

	// Step 1: Upload agentctl binary
	step := beginStep("Uploading agent controller")
	report(spriteStepUploadAgentctl, step)
	helperCtx := ctx
	if len(helperContexts) > 0 && helperContexts[0] != nil {
		helperCtx = helperContexts[0]
	}
	helperProgress := func(step PrepareStep, _, _ int) { report(spriteStepResolveAgentctl, step) }
	if err := r.uploadAgentctl(ctx, helperCtx, sprite, backend, token, helperProgress); err != nil {
		failure := spriteControllerBootstrapFailure(req, err)
		completeStepError(&step, failure.SafeDetail())
		report(spriteStepUploadAgentctl, step)
		return failure
	}
	completeStepSuccess(&step)
	report(spriteStepUploadAgentctl, step)

	// Step 2: Upload remote credentials (SSH keys, gh CLI, agent auth)
	step = beginStep("Uploading credentials")
	report(spriteStepUploadCredentials, step)
	if err := r.uploadCredentials(ctx, sprite, req, backend, token, remoteHomeDir, func(output, warning, warningDetail string) {
		if output != "" {
			step.Output = output
		}
		if warning != "" {
			step.Warning = warning
			step.WarningDetail = warningDetail
		}
		report(spriteStepUploadCredentials, step)
	}); err != nil {
		completeStepError(&step, "credential files could not be transferred safely")
		report(spriteStepUploadCredentials, step)
		return err
	} else {
		completeStepSuccess(&step)
	}
	report(spriteStepUploadCredentials, step)

	// Step 2.5: Upload office skill files (no-op for normal kanban tasks).
	if err := r.uploadSkillFiles(ctx, sprite, req, backend, token); err != nil {
		return fmt.Errorf("failed to upload selected Sprite files: %w", err)
	}

	// Step 3: Run prepare script (with output streaming)
	step = beginStep("Running prepare script")
	step.Kind = PrepareStepKindPrepareScript
	report(spriteStepRunPrepareScript, step)
	result, err := r.runPrepareScriptWithResult(ctx, sprite, req, backend, token, func(output string) {
		step.Output = output
		report(spriteStepRunPrepareScript, step)
	})
	step.Output = spritePrepareProgress(result.output, req)
	step.ExitCode = result.exitCode
	if projectSkillDir := spriteProjectSkillDir(req.Metadata); projectSkillDir != "" {
		r.ensureSpriteGitExclude(ctx, token, sprite, backend, projectSkillDir)
	}
	if err != nil {
		completeStepError(&step, err.Error())
		report(spriteStepRunPrepareScript, step)
		return err
	}
	if result.failed {
		step.Warning = prepareFailureWarning(result)
		step.WarningDetail = step.Output
		if result.timedOut && step.WarningDetail == "" {
			step.WarningDetail = prepareScriptTimedOutWarning
		}
	}
	completeStepSuccess(&step)
	report(spriteStepRunPrepareScript, step)
	return nil
}

func spriteControllerBootstrapFailure(req *ExecutorCreateRequest, err error) *BootstrapFailure {
	reason := BootstrapClassSpriteControllerUnknown
	detail := "The agent controller could not be uploaded to Sprites. Check the Sprite token's command access and retry."
	var exitCode *int
	var probeErr *spriteControllerProbeError
	var cleanupErr *spriteTransferCleanupError
	var transportErr *spriteCommandTransportError
	var statusErr *spriteCommandHTTPStatusError
	var commandErr *spriteCommandExitError
	switch {
	case errors.As(err, &cleanupErr):
		reason = BootstrapClassSpriteControllerCleanupFailed
		detail = "The agent controller upload failed and temporary files could not be removed. Check Sprite command access before retrying."
	case errors.As(err, &probeErr):
		reason = BootstrapClassSpriteControllerProbeFailed
		detail = "The agent controller was uploaded, but Sprites could not confirm it is executable. Check the Sprite token's command access and retry."
	case errors.As(err, &commandErr) && commandErr.status == 36:
		reason = BootstrapClassSpriteControllerSizeMismatch
		detail = "The agent controller upload did not match the expected size. Check the Sprite's available storage, then retry."
		exitCode = intPointer(commandErr.status)
	case errors.As(err, &commandErr) && commandErr.status == 37:
		reason = BootstrapClassSpriteControllerDigestMismatch
		detail = "The agent controller checksum did not match after upload. Retry the upload and check Sprite storage and network stability if it repeats."
		exitCode = intPointer(commandErr.status)
	case errors.As(err, &transportErr), errors.As(err, &statusErr):
		reason = BootstrapClassSpriteControllerTransportFailed
		detail = "Sprites could not complete the agent controller transfer. Check the Sprite token's command access and network connection, then retry."
	case errors.As(err, &commandErr):
		exitCode = intPointer(commandErr.status)
	}
	operation := models.AgentErrorCauseOperationStart
	if req != nil && req.PreviousExecutionID != "" {
		operation = models.AgentErrorCauseOperationResume
	}
	return &BootstrapFailure{
		Operation: operation,
		Code:      models.AgentErrorCauseCodeUnknown,
		Class:     reason,
		Detail:    detail,
		ExitCode:  exitCode,
		Cause: &prepareResultError{
			message: detail,
			cause:   err,
		},
	}
}

func intPointer(value int) *int { return &value }

// stepWaitHealthy handles step 4: wait for agentctl health inside the sprite.
func (r *SpritesExecutor) stepWaitHealthy(
	ctx context.Context,
	sprite *sprites.Sprite,
	backend spriteBackend,
	token string,
	req *ExecutorCreateRequest,
	reconnect bool,
	report func(spritesStepKey, PrepareStep),
) error {
	step := beginStep("Waiting for agent controller")
	report(spriteStepWaitHealthy, step)
	var err error
	if spritesShouldRecoverController(req, reconnect) {
		err = r.recoverSpriteController(ctx, token, sprite, backend, req)
	} else {
		err = r.waitForHealth(ctx, sprite, backend, token)
	}
	if err != nil {
		completeStepError(&step, err.Error())
		report(spriteStepWaitHealthy, step)
		return err
	}
	completeStepSuccess(&step)
	report(spriteStepWaitHealthy, step)
	return nil
}

// stepEnsureAgentInstance handles step 5: create or reuse an agent instance.
// On reconnect, checks if the existing instance and its subprocess are still running.
func (r *SpritesExecutor) stepEnsureAgentInstance(
	ctx context.Context,
	sprite *sprites.Sprite,
	backend spriteBackend,
	token string,
	req *ExecutorCreateRequest,
	reconnect bool,
	report func(spritesStepKey, PrepareStep),
) (*agentctl.CreateInstanceResponse, bool, error) {
	step := beginStep("Starting agent session")
	report(spriteStepAgentInstance, step)

	var instanceResponse *agentctl.CreateInstanceResponse
	var reusingExisting bool
	if reconnect {
		instanceID := spritesAgentInstanceID(req)
		info, infoErr := r.getExistingInstanceInfo(ctx, token, sprite, backend, instanceID)
		if infoErr != nil && !errors.Is(infoErr, agentctl.ErrInstanceNotFound) {
			completeStepError(&step, "the existing Sprite session could not be verified")
			report(spriteStepAgentInstance, step)
			return nil, false, fmt.Errorf("inspect existing Sprite instance: %w", infoErr)
		}
		if infoErr == nil && info.Port > 0 {
			refresh := shouldRefreshSpriteCredentials(ctx, req)
			running := !refresh && r.isAgentSubprocessRunning(ctx, token, sprite, backend, info.Port)
			switch {
			case refresh || (!running && (spriteHadHostLogin(req) || spriteHostLogin(req))):
				replacement, replaceErr := replaceSpriteReconnectInstance(ctx,
					liveSpriteReconnectInstanceControl{executor: r, sprite: sprite, token: token, backend: backend}, req, instanceID)
				if replaceErr != nil {
					completeStepError(&step, replaceErr.Error())
					report(spriteStepAgentInstance, step)
					return nil, false, replaceErr
				}
				instanceResponse = replacement
				r.logger.Info("deleted existing agent instance to refresh managed GitHub credentials",
					zap.String("instance_id", instanceID))
			case running:
				instanceResponse = &agentctl.CreateInstanceResponse{ID: info.ID, Port: info.Port, ScopedMCPRoutes: info.ScopedMCPRoutes}
				reusingExisting = true
			default:
				if err := r.prepareSpritePush(ctx, token, sprite, backend, req); err != nil {
					completeStepError(&step, err.Error())
					report(spriteStepAgentInstance, step)
					return nil, false, err
				}
				instanceResponse = &agentctl.CreateInstanceResponse{ID: info.ID, Port: info.Port, ScopedMCPRoutes: info.ScopedMCPRoutes}
				r.logger.Info("existing instance found but agent subprocess not running",
					zap.String("instance_id", instanceID),
					zap.Int("port", info.Port))
			}
		}
	}
	if instanceResponse == nil {
		if err := r.reclaimPreviousSpriteJournalOwner(ctx, token, sprite, backend, req); err != nil {
			completeStepError(&step, err.Error())
			report(spriteStepAgentInstance, step)
			return nil, false, err
		}
		response, err := r.createAgentInstance(ctx, token, sprite, backend, req)
		if err != nil {
			completeStepError(&step, err.Error())
			report(spriteStepAgentInstance, step)
			return nil, false, err
		}
		instanceResponse = response
	}
	completeStepSuccess(&step)
	report(spriteStepAgentInstance, step)
	return instanceResponse, reusingExisting, nil
}

// stepApplyNetworkPolicy handles step 6: apply network policy from the executor profile.
func (r *SpritesExecutor) stepApplyNetworkPolicy(
	ctx context.Context,
	client *sprites.Client,
	token string,
	backend spriteBackend,
	spriteName string,
	req *ExecutorCreateRequest,
	report func(spritesStepKey, PrepareStep),
) error {
	step := beginStep("Applying network policy")
	report(spriteStepApplyNetworkPolicy, step)
	if err := r.applyNetworkPolicy(ctx, client, token, backend, spriteName, req); err != nil {
		completeStepError(&step, "required Sprite network policy could not be applied")
		report(spriteStepApplyNetworkPolicy, step)
		return spriteNetworkPolicyError(err)
	}
	completeStepSuccess(&step)
	report(spriteStepApplyNetworkPolicy, step)
	return nil
}

// buildInstanceResult constructs the final ExecutorInstance from sprite creation results.
// Note: Sprites do not use agentctl auth tokens because each sprite is an isolated VM,
// and reconnect scenarios cannot retrieve the original token from the running agentctl.
func (r *SpritesExecutor) buildInstanceResult(
	req *ExecutorCreateRequest,
	spriteName string,
	backend spriteBackend,
	sprite *sprites.Sprite,
	localPort int,
	response *agentctl.CreateInstanceResponse,
	reusingExisting bool,
) *ExecutorInstance {
	helperID := req.InstanceID
	if response != nil && response.ID != "" {
		helperID = response.ID
	}
	metadata := spritesJournalMetadataForInstance(map[string]interface{}{
		MetadataKeySpriteHostLoginUsed:  spriteHostLogin(req) || (reusingExisting && spriteHadHostLogin(req)),
		MetadataKeySpriteName:           spriteName,
		MetadataKeySpriteBackend:        string(backend),
		MetadataKeySpriteState:          strings.TrimSpace(sprite.Status),
		MetadataKeySpriteCreatedAt:      sprite.CreatedAt,
		MetadataKeyLocalPort:            localPort,
		MetadataKeyReuseExistingProcess: reusingExisting,
		MetadataKeyIsRemote:             true,
	}, req.Metadata)
	return &ExecutorInstance{
		InstanceID:  req.InstanceID,
		TaskID:      req.TaskID,
		SessionID:   req.SessionID,
		RuntimeName: r.Name(),
		Client: agentctl.NewClient("127.0.0.1", localPort, r.logger,
			agentctl.WithExecutionID(helperID),
			agentctl.WithSessionID(req.SessionID),
			agentctl.WithBuiltinMCPScopedRoutes(response != nil && response.ScopedMCPRoutes)),
		WorkspacePath: spritesWorkspacePath,
		Metadata:      metadata,
	}
}

func (r *SpritesExecutor) RecoverInstances(ctx context.Context, records []*models.ExecutorRunning) ([]*ExecutorInstance, error) {
	instances, _, err := r.RecoverInstancesDetailed(ctx, records)
	return instances, err
}

func (r *SpritesExecutor) GetInteractiveRunner() *process.InteractiveRunner {
	return nil
}

func (r *SpritesExecutor) RequiresCloneURL() bool          { return true }
func (r *SpritesExecutor) ShouldApplyPreferredShell() bool { return false }
func (r *SpritesExecutor) IsAlwaysResumable() bool         { return true }
