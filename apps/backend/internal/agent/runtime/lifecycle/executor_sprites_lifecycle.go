package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/scriptengine"
	spritesutil "github.com/kandev/kandev/internal/sprites"
)

func (r *SpritesExecutor) reconnectSprite(ctx context.Context, client *sprites.Client, name string) (*sprites.Sprite, error) {
	stepCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer cancel()
	sprite, err := client.GetSprite(stepCtx, name)
	if err != nil {
		wrapped := spritesutil.WrapNotFound(err)
		return nil, fmt.Errorf("failed to reconnect sprite %q: %w", name, safeSpriteProviderError(wrapped))
	}
	return sprite, nil
}

func (r *SpritesExecutor) StopInstance(ctx context.Context, instance *ExecutorInstance, _ bool) error {
	if instance == nil {
		return nil
	}
	r.untrackSpriteName(instance.InstanceID)
	spriteName := getMetadataString(instance.Metadata, MetadataKeySpriteName)
	if spriteName == "" {
		return nil
	}

	// Always tear down the local proxy session — it's tied to the agentctl
	// instance we just stopped and would point at a stale TCP connection
	// after the agent process exits.
	r.mu.Lock()
	proxy := r.proxies[instance.InstanceID]
	delete(r.proxies, instance.InstanceID)
	r.mu.Unlock()
	r.closeProxySession(proxy)

	// Session-only removal keeps the sandbox but still runs the configured
	// cleanup script so legacy session-scoped artifacts do not leak.
	if !shouldRunExecutorCleanup(instance.StopReason) && shouldRunSessionScopedCleanup(instance.StopReason) {
		r.mu.RLock()
		token := r.tokens[instance.InstanceID]
		r.mu.RUnlock()
		if token == "" {
			token = r.resolveTokenFromMetadata(ctx, instance)
		}
		if token != "" {
			r.runTerminalCleanupScript(ctx, token, spriteBackend(getMetadataString(instance.Metadata, MetadataKeySpriteBackend)), r.newSpritesClient(token).Sprite(spriteName), instance)
		}
	}

	// Plain "stop the agent" runs (e.g. user clicks Stop, then later wants to
	// resume) must NOT destroy the cloud sandbox: the user's working tree,
	// installed deps, and any in-progress files live there. Only destroy the
	// sandbox for explicit terminal lifecycle events or a failed launch. Resume
	// then re-attaches the same sandbox in seconds.
	if !shouldRunExecutorCleanup(instance.StopReason) {
		r.logger.Info("preserving sprite sandbox after agent stop",
			zap.String(MetadataKeySpriteName, spriteName),
			zap.String("instance_id", instance.InstanceID),
			zap.String("stop_reason", instance.StopReason))
		return nil
	}

	token, profileFallback := r.tokenForDestroy(ctx, instance)
	if token == "" {
		r.forgetSpriteToken(instance.InstanceID)
		r.logger.Warn("no cached API token for sprite instance, cannot destroy",
			zap.String("instance_id", instance.InstanceID))
		return fmt.Errorf("cannot destroy sprite %q: no API token is available", spriteName)
	}
	client := r.newSpritesClient(token)
	sprite := client.Sprite(spriteName)
	r.runTerminalCleanupScript(ctx, token, spriteBackend(getMetadataString(instance.Metadata, MetadataKeySpriteBackend)), sprite, instance)
	if err := sprite.Destroy(); err != nil {
		var apiErr *sprites.APIError
		r.forgetSpriteToken(instance.InstanceID)
		providerNotFound := spritesutil.IsNotFound(err) || (errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound)
		if providerNotFound && !profileFallback {
			r.logger.Info("sprite already destroyed", zap.String(MetadataKeySpriteName, spriteName),
				zap.String("stop_reason", instance.StopReason))
			return nil
		}
		r.logger.Warn("failed to destroy sprite",
			zap.String(MetadataKeySpriteName, spriteName),
			zap.Error(safeSpriteProviderError(err)))
		return fmt.Errorf("failed to destroy sprite: %w", safeSpriteProviderError(err))
	}

	r.forgetSpriteToken(instance.InstanceID)

	r.logger.Info("sprite destroyed", zap.String(MetadataKeySpriteName, spriteName),
		zap.String("stop_reason", instance.StopReason))
	return nil
}

func (r *SpritesExecutor) runTerminalCleanupScript(ctx context.Context, token string, backend spriteBackend, sprite *sprites.Sprite, instance *ExecutorInstance) {
	if sprite == nil || instance == nil {
		return
	}
	if !shouldRunSessionScopedCleanup(instance.StopReason) {
		return
	}
	script := strings.TrimSpace(getMetadataString(instance.Metadata, MetadataKeyCleanupScript))
	if script == "" {
		return
	}

	resolver := scriptengine.NewResolver().
		WithProvider(scriptengine.WorkspaceProvider(spritesWorkspacePath)).
		WithProvider(scriptengine.AgentctlProvider(r.agentctlPort, spritesWorkspacePath)).
		WithProvider(scriptengine.GitIdentityProvider(instance.Metadata)).
		WithProvider(scriptengine.RepositoryProvider(
			instance.Metadata,
			nil,
			getGitRemoteURL,
			injectGitHubTokenIntoCloneURL,
		))
	resolved := resolver.Resolve(script)
	if strings.TrimSpace(resolved) == "" {
		return
	}

	stepCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	if backend == "" {
		var err error
		backend, err = r.readSpriteBackend(stepCtx, token, sprite.Name())
		if err != nil {
			r.logger.Warn("cannot verify Sprite backend for cleanup", zap.String("instance_id", instance.InstanceID))
			return
		}
	}
	out, err := r.runSpriteLauncher(stepCtx, token, sprite, backend, nil, nil, []string{"sh", "-c", resolved}, nil)
	if err != nil {
		r.logger.Warn("cleanup script failed in sprite",
			zap.String("instance_id", instance.InstanceID),
			zap.String("reason", instance.StopReason),
			zap.String("output", strings.TrimSpace(lastLines(string(out), spriteOutputMaxLines))),
			zap.Error(err))
		return
	}
	r.logger.Debug("cleanup script completed in sprite",
		zap.String("instance_id", instance.InstanceID),
		zap.String("reason", instance.StopReason))
}

// Stop reasons that trigger destructive executor cleanup (sandbox teardown,
// container removal, per-instance session-dir removal).
// Anything outside this set is treated as a "preserve" stop — see
// shouldRunExecutorCleanup. Stale execution cleanup is intentionally excluded
// from this shared set: Docker has a runtime-specific helper to remove local
// stale containers, while Sprites preserves cloud sandboxes for faster and less
// destructive recovery. Task-tree reasons are emitted by the archive/delete
// handoff path before its durable cascade cleanup job runs.
const (
	StopReasonTaskArchived    = "task archived"
	StopReasonTaskDeleted     = "task deleted"
	StopReasonSessionArchived = "session archived"
	StopReasonSessionDeleted  = "session deleted"
	// StopReasonSessionRemoved is used while deleting one session. It retains
	// shared compute and native state until the database delete commits.
	StopReasonSessionRemoved   = "session removed"
	StopReasonCascadeArchive   = "cascade archive"
	StopReasonCascadeDelete    = "cascade delete"
	StopReasonTaskTreeArchived = "task tree archived"
	StopReasonTaskTreeDeleted  = "task tree deleted"
	// StopReasonLaunchRollback marks a fresh runtime instance whose launch failed.
	// Executors release its inventory only after destructive cleanup succeeds.
	StopReasonLaunchRollback = "launch rollback"
)

func shouldRunSessionScopedCleanup(reason string) bool {
	return shouldRunExecutorCleanup(reason) || strings.EqualFold(strings.TrimSpace(reason), StopReasonSessionRemoved)
}

func shouldRunExecutorCleanup(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case StopReasonTaskArchived, StopReasonTaskDeleted, StopReasonSessionArchived, StopReasonSessionDeleted,
		StopReasonCascadeArchive, StopReasonCascadeDelete, StopReasonTaskTreeArchived, StopReasonTaskTreeDeleted,
		StopReasonLaunchRollback:
		return true
	default:
		return false
	}
}

func (r *SpritesExecutor) GetRemoteStatus(ctx context.Context, instance *ExecutorInstance) (*RemoteStatus, error) {
	if instance == nil {
		return nil, fmt.Errorf("instance is nil")
	}
	spriteName := strings.TrimSpace(getMetadataString(instance.Metadata, MetadataKeySpriteName))
	if spriteName == "" {
		return &RemoteStatus{
			RuntimeName:   r.Name(),
			State:         "unknown",
			LastCheckedAt: time.Now().UTC(),
		}, nil
	}

	r.mu.RLock()
	token := r.tokens[instance.InstanceID]
	r.mu.RUnlock()
	if token == "" {
		token = r.resolveTokenFromMetadata(ctx, instance)
	}
	if token == "" {
		return &RemoteStatus{
			RuntimeName:   r.Name(),
			RemoteName:    spriteName,
			State:         "unknown",
			LastCheckedAt: time.Now().UTC(),
		}, nil
	}

	return r.spriteStatus(ctx, token, spriteName, instance.Metadata)
}

func (r *SpritesExecutor) spriteStatus(ctx context.Context, token, spriteName string, metadata map[string]interface{}) (*RemoteStatus, error) {
	stepCtx, cancel := context.WithTimeout(ctx, remoteStatusAttemptTimeout)
	defer cancel()

	sprite, err := readSpriteDetails(stepCtx, token, spriteName, r.spriteAPIBaseURL)
	if err != nil {
		return nil, err
	}
	backend, err := spriteBackendFromDetails(spriteName, *sprite)
	if err != nil {
		return nil, err
	}
	if err = resolveSpriteBackendBinding(backend, getMetadataString(metadata, MetadataKeySpriteBackend), true); err != nil {
		return nil, err
	}
	if data := sprite.Data; data != nil {
		if data.Status != "" && sprite.Status != "" && data.Status != sprite.Status {
			return nil, fmt.Errorf("conflicting Sprite states")
		}
		if data.Status != "" {
			sprite.Status = data.Status
		}
		if sprite.CreatedAt.IsZero() {
			sprite.CreatedAt = data.CreatedAt
		}
	}

	return &RemoteStatus{
		RuntimeName:   r.Name(),
		RemoteName:    spriteName,
		State:         spritesutil.NormalizeSpriteStatus(sprite.Status),
		CreatedAt:     nonZeroTimePtr(sprite.CreatedAt),
		LastCheckedAt: time.Now().UTC(),
	}, nil
}

// resolveTokenFromMetadata resolves the Sprites API token from the secret store
// using the secret ID persisted in metadata, or from an in-memory literal token
// override. This handles the post-restart case where the in-memory token cache
// is empty. On success, the token is cached.
func (r *SpritesExecutor) resolveTokenFromMetadata(ctx context.Context, instance *ExecutorInstance) string {
	if instance == nil {
		return ""
	}
	secretID := getMetadataString(instance.Metadata, MetadataKeySpritesTokenSecret)
	if r.secretStore != nil && secretID != "" {
		revealed, err := revealGlobalSecret(ctx, r.secretStore, secretID)
		if err == nil && revealed != "" {
			r.cacheSpriteToken(instance.InstanceID, revealed)
			return revealed
		}
	}
	token := strings.TrimSpace(getMetadataString(instance.Metadata, MetadataKeySpritesAPIToken))
	if token != "" {
		r.cacheSpriteToken(instance.InstanceID, token)
	}
	return token
}

func (r *SpritesExecutor) tokenForDestroy(ctx context.Context, instance *ExecutorInstance) (string, bool) {
	if instance == nil {
		return "", false
	}
	if hasSpritesTokenMetadata(instance.Metadata) {
		if token := r.resolveTokenFromMetadata(ctx, instance); token != "" {
			return token, getMetadataBool(instance.Metadata, MetadataKeySpritesTokenProfileFallback)
		}
	}
	r.mu.RLock()
	token := r.tokens[instance.InstanceID]
	r.mu.RUnlock()
	if token != "" {
		return token, false
	}
	token = r.resolveProfileFallbackToken(ctx, instance.Metadata)
	return token, token != ""
}

func hasSpritesTokenMetadata(metadata map[string]interface{}) bool {
	return strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesTokenSecret)) != "" ||
		strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesAPIToken)) != "" ||
		strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesTokenProfileFallbackSecret)) != "" ||
		strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesTokenProfileFallbackAPIToken)) != ""
}

func (r *SpritesExecutor) resolveProfileFallbackToken(ctx context.Context, metadata map[string]interface{}) string {
	secretID := strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesTokenProfileFallbackSecret))
	if secretID != "" && r.secretStore != nil {
		if revealed, err := revealGlobalSecret(ctx, r.secretStore, secretID); err == nil && revealed != "" {
			return revealed
		}
	}
	return strings.TrimSpace(getMetadataString(metadata, MetadataKeySpritesTokenProfileFallbackAPIToken))
}

func (r *SpritesExecutor) cacheSpriteToken(instanceID, token string) {
	if strings.TrimSpace(instanceID) == "" || strings.TrimSpace(token) == "" {
		return
	}
	r.mu.Lock()
	r.tokens[instanceID] = token
	r.mu.Unlock()
}

func (r *SpritesExecutor) forgetSpriteToken(instanceID string) {
	r.mu.Lock()
	delete(r.tokens, instanceID)
	r.mu.Unlock()
}

func nonZeroTimePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (r *SpritesExecutor) cleanupOnFailure(ctx context.Context, sprite *sprites.Sprite, instanceID string, destroySprite bool) error {
	r.logger.Warn("cleaning up sprite after failure", zap.String("instance_id", instanceID))

	r.mu.Lock()
	proxy := r.proxies[instanceID]
	delete(r.proxies, instanceID)
	delete(r.tokens, instanceID)
	r.mu.Unlock()
	r.closeProxySession(proxy)

	if !destroySprite || sprite == nil {
		if !destroySprite {
			r.logger.Info("preserving sprite during cleanup (reconnect flow)",
				zap.String("instance_id", instanceID))
		}
		return nil
	}

	// The sandbox is known to exist here, so a 404 means it is already gone.
	deleteExisting := func(ctx context.Context) error {
		if err := sprite.Delete(ctx); err != nil && !isSpritesNotFound(err) {
			return err
		}
		return nil
	}
	if err := deleteSpriteWithRetry(ctx, deleteExisting); err != nil {
		r.logger.Warn("failed to destroy sprite during cleanup", zap.Error(err))
		return err
	}
	return nil
}

func deleteSpriteWithRetry(parent context.Context, deleteSprite func(context.Context) error) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 15*time.Second)
	defer cancel()
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := deleteSprite(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt == 2 {
			break
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 100 * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("sprite deletion could not be confirmed: %w", safeSpriteProviderError(lastErr))
		}
	}
	// A sandbox that is still absent after every attempt counts as deleted.
	if isSpritesNotFound(lastErr) {
		return nil
	}
	return fmt.Errorf("sprite deletion could not be confirmed after three attempts: %w", safeSpriteProviderError(lastErr))
}

func spriteCleanupWarning(step *PrepareStep, name string) {
	step.Warning = "The cloud sandbox could not be removed after launch failed."
	step.WarningDetail = fmt.Sprintf("Sprite %q may still exist and continue to use resources. Delete it from the Sprites dashboard.", name)
}

func (r *SpritesExecutor) closeProxySession(proxy *SpritesProxySession) {
	if proxy == nil {
		return
	}
	if proxy.cancel != nil {
		proxy.cancel()
	}
	if proxy.listener != nil {
		_ = proxy.listener.Close()
	}
	if proxy.proxySession != nil {
		_ = proxy.proxySession.Close()
	}
	if proxy.done != nil {
		select {
		case <-proxy.done:
		case <-time.After(6 * time.Second):
		}
	}
}
