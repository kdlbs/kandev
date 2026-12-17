package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/server/process"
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
	sprite  *sprites.Sprite
	runtime *SpritesExecutor
}

func (u *spriteFileUploader) ReadFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	filesystem := u.sprite.Filesystem()
	reader, ok := filesystem.(interface {
		ReadFileContext(context.Context, string) ([]byte, error)
	})
	if !ok {
		return filesystem.ReadFile(path)
	}
	data, err := reader.ReadFileContext(ctx, path)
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
	return u.runtime.writeFileWithRetry(ctx, u.sprite, path, data, mode)
}

func (u *spriteFileUploader) RunCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return u.sprite.CommandContext(ctx, name, args...).Output()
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
	spriteStepTimeout = 120 * time.Second
	// spriteUploadTimeout caps file uploads from the user's machine to the
	// sprite (agentctl ~21 MB, credential files, skill files). Sized for slow
	// home connections — a 21 MB push needs ~1.4 Mbit/s to fit in 2 min, which
	// many residential uplinks can't sustain.
	spriteUploadTimeout    = 10 * time.Minute
	spriteHealthTimeout    = 15 * time.Second
	spriteDestroyTimeout   = 30 * time.Second
	spriteHealthRetryWait  = 500 * time.Millisecond
	spriteOutputMaxLines   = 20
	spriteUploadMaxRetries = 3
)

// SpritesProxySession tracks an active port-forwarding session to a sprite.
type SpritesProxySession struct {
	spriteName   string
	localPort    int
	proxySession *sprites.ProxySession
	cancel       context.CancelFunc
}

// SpritesExecutor implements ExecutorBackend for Sprites.dev remote sandboxes.
type SpritesExecutor struct {
	secretStore           secrets.SecretStore
	agentList             RemoteAuthAgentLister
	agentctlResolver      *AgentctlResolver
	logger                *logger.Logger
	agentctlPort          int
	recoveryClientFactory func(string) *sprites.Client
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
		secretStore:      secretStore,
		agentList:        agentList,
		agentctlResolver: resolver,
		logger:           log.WithFields(zap.String("runtime", "sprites")),
		agentctlPort:     agentctlPort,
		proxies:          make(map[string]*SpritesProxySession),
		tokens:           make(map[string]string),
	}
}

func (r *SpritesExecutor) Name() executor.Name {
	return executor.NameSprites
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

	r.mu.Lock()
	r.tokens[req.InstanceID] = token
	r.mu.Unlock()

	reconnect := spritesShouldReconnect(req)
	spriteName := r.resolveSpriteName(req, reconnect)
	client := sprites.New(token, sprites.WithDisableControl())
	progressPlan := newSpritesProgressPlan(reconnect)
	report := newSpritesStepReporter(req.OnProgress, progressPlan)
	destroyOnFailure := !reconnect

	r.logger.Info("creating sprite instance",
		zap.String("instance_id", req.InstanceID),
		zap.String(MetadataKeySpriteName, spriteName),
		zap.Bool("reconnect_required", reconnect))

	// Step 0: Create or reconnect sprite. On reconnect-then-not-found we fall
	// through to fresh provisioning under a new name on the same branch.
	launchCtx, launchCancel := withLaunchPhaseTimeout(baseCtx)
	defer launchCancel()
	sprite, err := r.stepCreateSprite(launchCtx, client, spriteName, reconnect, report)
	if err != nil {
		if reconnect && errors.Is(err, spritesutil.ErrSpriteNotFound) {
			if !spritesMayAutoProvisionFreshOnMissing(req) {
				return nil, fmt.Errorf("%w: %w: existing Sprite workspace is unavailable",
					models.ErrWorkspaceReuseUnsafe, spritesutil.ErrSpriteNotFound)
			}
			oldName := spriteName
			spriteName = r.fallbackToFreshSandbox(req, progressPlan, report, oldName)
			reconnect = false
			destroyOnFailure = true
			launchCancel()
			launchCtx, launchCancel = withLaunchPhaseTimeout(baseCtx)
			defer launchCancel()
			sprite, err = r.stepCreateSprite(launchCtx, client, spriteName, false, report)
		}
		if err != nil {
			r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
			return nil, err
		}
	}
	if err := r.prepareSpritesDeliveryJournal(launchCtx, sprite, req, reconnect); err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}
	if err := r.preflightGitHubCredentialBroker(launchCtx, sprite, req); err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}
	launchCancel()

	// Steps 1-3: Upload agentctl, credentials, prepare script
	if err := r.stepSetupEnvironment(baseCtx, sprite, req, reconnect, report, ctx); err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}

	launchCtx, launchCancel = withLaunchPhaseTimeout(baseCtx)
	defer launchCancel()

	if err := r.prepareSpritesStateLayout(launchCtx, sprite, req, reconnect); err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}

	// Step 4: Wait for agentctl health
	if err := r.stepWaitHealthy(launchCtx, sprite, report); err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}

	r.reconcileSpritesDurableState(launchCtx, sprite, req)

	// Step 5: Create or reuse agent instance
	instanceResponse, reusingExisting, err := r.stepEnsureAgentInstance(launchCtx, sprite, req, reconnect, report)
	if err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}
	instancePort := instanceResponse.Port

	// Step 6: Network policy
	if progressPlan.has(spriteStepApplyNetworkPolicy) {
		r.stepApplyNetworkPolicy(launchCtx, client, spriteName, req, report)
	}

	// Port forwarding to the per-instance server
	localPort, err := r.setupPortForwarding(launchCtx, sprite, spriteName, req.InstanceID, instancePort)
	if err != nil {
		r.cleanupOnFailure(baseCtx, sprite, req.InstanceID, destroyOnFailure)
		return nil, err
	}

	r.logger.Info("sprite instance ready",
		zap.String("instance_id", req.InstanceID),
		zap.String(MetadataKeySpriteName, spriteName),
		zap.Int(MetadataKeyLocalPort, localPort),
		zap.Int("instance_port", instancePort))

	return r.buildInstanceResult(req, spriteName, sprite, localPort, instanceResponse, reusingExisting), nil
}

func (r *SpritesExecutor) preflightGitHubCredentialBroker(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
) error {
	return runBrokerReachabilityPreflight(ctx, req.Env, func(
		ctx context.Context,
		command string,
		env map[string]string,
	) ([]byte, error) {
		stepCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd := sprite.CommandContext(stepCtx, "sh", "-c", command)
		cmd.Env = r.buildSpriteEnv(env, req.AgentctlStartupConfig)
		return cmd.CombinedOutput()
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
		spriteStepUploadAgentctl,
		spriteStepUploadCredentials,
		spriteStepRunPrepareScript,
		spriteStepWaitHealthy,
		spriteStepAgentInstance,
		spriteStepApplyNetworkPolicy,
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
	name string,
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
		sprite, err = r.createSprite(ctx, client, name)
	}
	if err != nil {
		completeStepError(&step, err.Error())
		report(spriteStepCreateSprite, step)
		return sprite, err
	}
	completeStepSuccess(&step)
	report(spriteStepCreateSprite, step)
	return sprite, nil
}

// stepSetupEnvironment handles steps 1-3: upload agentctl, credentials, and prepare script.
// All steps are skipped when reconnecting to an existing sprite.
func (r *SpritesExecutor) stepSetupEnvironment(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	reconnect bool,
	report func(spritesStepKey, PrepareStep),
	helperContexts ...context.Context,
) error {
	if reconnect {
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
	if err := r.uploadAgentctl(ctx, helperCtx, sprite, helperProgress); err != nil {
		completeStepError(&step, err.Error())
		report(spriteStepUploadAgentctl, step)
		return err
	}
	completeStepSuccess(&step)
	report(spriteStepUploadAgentctl, step)

	// Step 2: Upload remote credentials (SSH keys, gh CLI, agent auth)
	step = beginStep("Uploading credentials")
	report(spriteStepUploadCredentials, step)
	if err := r.uploadCredentials(ctx, sprite, req, func(output string) {
		step.Output = output
		report(spriteStepUploadCredentials, step)
	}); err != nil {
		if errors.Is(err, ErrSelectedAuthUnavailable) {
			completeStepError(&step, err.Error())
			report(spriteStepUploadCredentials, step)
			return err
		}
		r.logger.Warn("failed to upload credentials (non-fatal)", zap.Error(err))
		completeStepSkipped(&step)
	} else {
		completeStepSuccess(&step)
	}
	report(spriteStepUploadCredentials, step)

	// Step 2.5: Upload office skill files (no-op for normal kanban tasks).
	if err := r.uploadSkillFiles(ctx, sprite, req); err != nil {
		r.logger.Warn("failed to upload skill files (non-fatal)", zap.Error(err))
	}

	// Step 3: Run prepare script (with output streaming)
	step = beginStep("Running prepare script")
	report(spriteStepRunPrepareScript, step)
	err := r.runPrepareScript(ctx, sprite, req, func(output string) {
		step.Output = output
		report(spriteStepRunPrepareScript, step)
	})
	if projectSkillDir := spriteProjectSkillDir(req.Metadata); projectSkillDir != "" {
		r.ensureSpriteGitExclude(ctx, sprite, projectSkillDir)
	}
	if err != nil {
		completeStepError(&step, err.Error())
		report(spriteStepRunPrepareScript, step)
		return err
	}
	completeStepSuccess(&step)
	report(spriteStepRunPrepareScript, step)
	return nil
}

// stepWaitHealthy handles step 4: wait for agentctl health inside the sprite.
func (r *SpritesExecutor) stepWaitHealthy(
	ctx context.Context,
	sprite *sprites.Sprite,
	report func(spritesStepKey, PrepareStep),
) error {
	step := beginStep("Waiting for agent controller")
	report(spriteStepWaitHealthy, step)
	if err := r.waitForHealth(ctx, sprite); err != nil {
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
		info, infoErr := r.getExistingInstanceInfo(ctx, sprite, instanceID)
		if infoErr == nil && info.Port > 0 {
			switch {
			case hasManagedGitHubBrokerEnv(req.Env):
				replacement, replaceErr := replaceSpriteReconnectInstance(ctx,
					liveSpriteReconnectInstanceControl{executor: r, sprite: sprite}, req, instanceID)
				if replaceErr != nil {
					completeStepError(&step, replaceErr.Error())
					report(spriteStepAgentInstance, step)
					return nil, false, replaceErr
				}
				instanceResponse = replacement
				r.logger.Info("deleted existing agent instance to refresh managed GitHub credentials",
					zap.String("instance_id", instanceID))
			case r.isAgentSubprocessRunning(ctx, sprite, info.Port):
				instanceResponse = &agentctl.CreateInstanceResponse{ID: info.ID, Port: info.Port, ScopedMCPRoutes: info.ScopedMCPRoutes}
				reusingExisting = true
			default:
				instanceResponse = &agentctl.CreateInstanceResponse{ID: info.ID, Port: info.Port, ScopedMCPRoutes: info.ScopedMCPRoutes}
				r.logger.Info("existing instance found but agent subprocess not running",
					zap.String("instance_id", instanceID),
					zap.Int("port", info.Port))
			}
		}
	}
	if instanceResponse == nil {
		if err := r.reclaimPreviousSpriteJournalOwner(ctx, sprite, req); err != nil {
			completeStepError(&step, err.Error())
			report(spriteStepAgentInstance, step)
			return nil, false, err
		}
		response, err := r.createAgentInstance(ctx, sprite, req)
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
	spriteName string,
	req *ExecutorCreateRequest,
	report func(spritesStepKey, PrepareStep),
) {
	step := beginStep("Applying network policy")
	report(spriteStepApplyNetworkPolicy, step)
	if err := r.applyNetworkPolicy(ctx, client, spriteName, req); err != nil {
		r.logger.Warn("failed to apply network policy from profile", zap.Error(err))
		completeStepSkipped(&step)
	} else {
		completeStepSuccess(&step)
	}
	report(spriteStepApplyNetworkPolicy, step)
}

// buildInstanceResult constructs the final ExecutorInstance from sprite creation results.
// Note: Sprites do not use agentctl auth tokens because each sprite is an isolated VM,
// and reconnect scenarios cannot retrieve the original token from the running agentctl.
func (r *SpritesExecutor) buildInstanceResult(
	req *ExecutorCreateRequest,
	spriteName string,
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
		MetadataKeySpriteName:           spriteName,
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
