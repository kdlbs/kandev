package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
)

var errSpritesJournalUnavailable = errors.New("sprites retained journal storage is unavailable")

type spriteJournalCommandRunner interface {
	RunCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error)
}

type spritesSpriteCommandRunner struct {
	runtime *SpritesExecutor
	token   string
	backend spriteBackend
	sprite  *sprites.Sprite
}

func (r spritesSpriteCommandRunner) RunCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return r.runtime.runSpriteCommandOutput(ctx, r.token, r.sprite, r.backend, name, args...)
}

func (r *SpritesExecutor) prepareSpritesDeliveryJournal(
	ctx context.Context,
	sprite *sprites.Sprite,
	backend spriteBackend,
	token string,
	req *ExecutorCreateRequest,
	reconnect bool,
) error {
	if req == nil || req.DurableJournalOwnerID == "" {
		if req != nil && req.Metadata != nil && getMetadataString(req.Metadata, MetadataKeyDeliveryRetention) == "" &&
			reconnect {
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionLimited
		}
		return nil
	}
	fresh := spriteJournalIsFresh(req, reconnect)
	journalPath, err := resolveSpriteDeliveryJournal(ctx, req, spritesSpriteCommandRunner{runtime: r, token: token, backend: backend, sprite: sprite}, reconnect)
	if err != nil {
		return err
	}
	if journalPath != "" {
		req.DurableJournalInitialize = boolPtr(fresh)
	}
	return nil
}

// resolveSpriteDeliveryJournal prepares a private per-owner journal on new
// robots or verifies the recorded existing journal on reconnect. It never
// initializes over an existing owner or falls back to legacy acceptance for a
// journaled binding.
func resolveSpriteDeliveryJournal(
	ctx context.Context,
	req *ExecutorCreateRequest,
	runner spriteJournalCommandRunner,
	reconnect bool,
) (string, error) {
	if req == nil {
		return "", nil
	}
	owner := strings.TrimSpace(req.DurableJournalOwnerID)
	if owner == "" {
		if req.Metadata != nil && reconnect && getMetadataString(req.Metadata, MetadataKeyDeliveryRetention) == "" {
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionLimited
		}
		return "", nil
	}
	if !journal.ValidOwnerID(owner) {
		return "", fmt.Errorf("%w: journal owner id is invalid", errSpritesJournalUnavailable)
	}
	recorded := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
	if !spriteJournalIsFresh(req, reconnect) {
		return resolveSpriteReconnectJournal(ctx, req, runner, owner, recorded)
	}
	return prepareSpriteNewJournal(ctx, req, runner, owner)
}

// Reuse of the Sprite is independent of reuse of a session's journal.
func spriteJournalIsFresh(req *ExecutorCreateRequest, reconnect bool) bool {
	return !reconnect || (req.PreviousExecutionID == "" &&
		getMetadataString(req.Metadata, MetadataKeyDurableJournalPath) == "" &&
		getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID) == "" &&
		getMetadataString(req.Metadata, MetadataKeyDeliveryRetention) == "")
}

func (r *SpritesExecutor) reclaimPreviousSpriteJournalOwner(ctx context.Context, token string, sprite *sprites.Sprite, backend spriteBackend, req *ExecutorCreateRequest) error {
	if req.PreviousExecutionID == "" || req.PreviousExecutionID == req.InstanceID ||
		req.DurableJournalInitialize == nil || *req.DurableJournalInitialize {
		return nil
	}
	if !journal.ValidOwnerID(req.PreviousExecutionID) || req.SessionID == "" || req.TaskID == "" {
		return fmt.Errorf("%w: invalid previous Sprite instance identity", errReconnectOwnerBlocked)
	}
	stepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	proxy, err := r.createPortForwardingSession(stepCtx, token, sprite, backend, sprite.Name(), r.agentctlPort)
	if err != nil {
		return fmt.Errorf("%w: open Sprite control proxy: %w", errReconnectOwnerBlocked, err)
	}
	defer r.closeProxySession(proxy)
	control := agentctl.NewControlClient("127.0.0.1", proxy.localPort, r.logger)
	defer control.Close()
	return reclaimStoppedSpriteJournalOwner(stepCtx, control, req, func(ctx context.Context, port int) (string, error) {
		return r.spriteAgentSubprocessStatus(ctx, token, sprite, backend, port)
	})
}

// Stop leaves the helper serving the retained journal until idle reclaim closes it.
func reclaimStoppedSpriteJournalOwner(
	ctx context.Context,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	readStatus func(context.Context, int) (string, error),
) error {
	if ctx == nil || ResumeAttemptIDFromContext(ctx) == "" || ctx.Err() != nil {
		return fmt.Errorf("%w: owner reclaim requires an authorized Resume attempt", errReconnectOwnerBlocked)
	}
	previousID := req.PreviousExecutionID
	info, err := control.GetInstanceExact(ctx, previousID)
	if errors.Is(err, agentctl.ErrInstanceNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: inspect previous Sprite instance: %w", errReconnectOwnerBlocked, err)
	}
	if info.ID != previousID || info.TaskID != req.TaskID || info.SessionID != req.SessionID || info.Port <= 0 {
		return fmt.Errorf("%w: previous Sprite instance ownership changed", errReconnectOwnerBlocked)
	}
	// A prior reclaim may have closed the instance listener before process
	// cleanup finished. The control server still verifies the exact owner.
	if info.Status != "stopping" {
		status, err := readStatus(ctx, info.Port)
		if err != nil {
			return fmt.Errorf("%w: read previous Sprite agent status: %w", errReconnectOwnerBlocked, err)
		}
		if status != spriteAgentStatusStopped && status != spriteAgentStatusRunning {
			return fmt.Errorf("%w: previous Sprite agent is neither stopped nor verifiably running", errReconnectOwnerBlocked)
		}
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: Resume attempt ended before owner reclaim", errReconnectOwnerBlocked)
	}
	if err := control.ReclaimIdleInstanceForOwner(ctx, previousID, req.SessionID, req.TaskID); err != nil {
		return fmt.Errorf("%w: reclaim stopped Sprite instance: %w", errReconnectOwnerBlocked, err)
	}
	return nil
}

func resolveSpriteReconnectJournal(
	ctx context.Context,
	req *ExecutorCreateRequest,
	runner spriteJournalCommandRunner,
	owner, recorded string,
) (string, error) {
	if recorded == "" {
		if strings.EqualFold(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled) {
			return "", fmt.Errorf("%w: journaled owner has no recorded journal path", errSpritesJournalUnavailable)
		}
		setSpriteJournalMetadata(req, "", "", DeliveryRetentionLimited)
		return "", nil
	}
	home, err := resolveSpriteJournalHome(ctx, req, runner)
	if err != nil {
		return "", err
	}
	if err := validateSpritesJournalPath(recorded, home, owner); err != nil {
		return "", err
	}
	if err := runSpriteJournalScript(ctx, runner, spritesJournalReconnectScript(recorded, owner)); err != nil {
		return "", err
	}
	setSpriteJournalMetadata(req, recorded, owner, DeliveryRetentionJournaled)
	return recorded, nil
}

func prepareSpriteNewJournal(
	ctx context.Context,
	req *ExecutorCreateRequest,
	runner spriteJournalCommandRunner,
	owner string,
) (string, error) {
	home, err := resolveSpriteJournalHome(ctx, req, runner)
	if err != nil {
		return "", err
	}
	journalPath, err := spritesJournalPath(home, owner)
	if err != nil {
		return "", err
	}
	if err := runSpriteJournalScript(ctx, runner, spritesJournalPrepareScript(journalPath, owner)); err != nil {
		return "", err
	}
	setSpriteJournalMetadata(req, journalPath, owner, DeliveryRetentionJournaled)
	return journalPath, nil
}

func resolveSpriteJournalHome(
	ctx context.Context,
	req *ExecutorCreateRequest,
	runner spriteJournalCommandRunner,
) (string, error) {
	if req != nil {
		if override := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyRemoteAuthHome)); override != "" {
			return validateSpriteJournalHome(override)
		}
	}
	if runner == nil {
		return "", fmt.Errorf("%w: Sprite home directory is unavailable", errSpritesJournalUnavailable)
	}
	out, err := runner.RunCommandOutput(ctx, "sh", "-lc", `printf %s "$HOME"`)
	if err != nil {
		return "", fmt.Errorf("%w: resolve Sprite home directory: %v", errSpritesJournalUnavailable, err)
	}
	return validateSpriteJournalHome(strings.TrimSpace(string(out)))
}

func validateSpriteJournalHome(raw string) (string, error) {
	home := strings.TrimSpace(raw)
	if home == "" || strings.ContainsAny(home, "\r\n\x00") || !path.IsAbs(home) {
		return "", fmt.Errorf("%w: invalid Sprite home directory", errSpritesJournalUnavailable)
	}
	home = path.Clean(home)
	if home == "/" || home == spritesWorkspacePath || strings.HasPrefix(home, spritesWorkspacePath+"/") {
		return "", fmt.Errorf("%w: Sprite home directory is not private storage", errSpritesJournalUnavailable)
	}
	return home, nil
}

func spritesJournalPath(home, owner string) (string, error) {
	home, err := validateSpriteJournalHome(home)
	if err != nil {
		return "", err
	}
	if !journal.ValidOwnerID(owner) {
		return "", fmt.Errorf("%w: journal owner id is invalid", errSpritesJournalUnavailable)
	}
	return path.Join(home, ".kandev", "agentctl-journals", owner, "delivery.bbolt"), nil
}

func validateSpritesJournalPath(recorded, home, owner string) error {
	expected, err := spritesJournalPath(home, owner)
	if err != nil {
		return err
	}
	cleaned := path.Clean(strings.TrimSpace(recorded))
	if cleaned != strings.TrimSpace(recorded) || !path.IsAbs(cleaned) || cleaned != expected {
		return fmt.Errorf("%w: recorded journal path does not match the retained owner directory",
			errSpritesJournalUnavailable)
	}
	if cleaned == spritesWorkspacePath || strings.HasPrefix(cleaned, spritesWorkspacePath+"/") {
		return fmt.Errorf("%w: journal path is inside the checkout", errSpritesJournalUnavailable)
	}
	return nil
}

func setSpriteJournalMetadata(req *ExecutorCreateRequest, journalPath, owner, retention string) {
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata[MetadataKeyDeliveryRetention] = retention
	if journalPath != "" {
		req.Metadata[MetadataKeyDurableJournalPath] = journalPath
	}
	if owner != "" {
		req.Metadata[MetadataKeyDurableJournalOwnerID] = owner
	}
}

func runSpriteJournalScript(
	ctx context.Context,
	runner spriteJournalCommandRunner,
	script string,
) error {
	if runner == nil {
		return fmt.Errorf("%w: Sprite command runner is unavailable", errSpritesJournalUnavailable)
	}
	if _, err := runner.RunCommandOutput(ctx, "sh", "-c", script); err != nil {
		return fmt.Errorf("%w: %v", errSpritesJournalUnavailable, err)
	}
	return nil
}

func spritesJournalPrepareScript(journalPath, owner string) string {
	dir := path.Dir(journalPath)
	init := shellQuote(journal.InitializeMarkerName)
	return "set -eu\n" +
		"umask 077\n" +
		"dir=" + shellQuote(dir) + "\n" +
		"db=" + shellQuote(journalPath) + "\n" +
		"owner=" + shellQuote(owner) + "\n" +
		"init=" + init + "\n" +
		`if [ -L "$dir" ] || [ -L "$db" ] || [ -L "$dir/.owner" ] || [ -L "$dir/.lost" ] || [ -L "$dir/$init" ]; then exit 41; fi` + "\n" +
		`if [ -e "$dir" ] && [ ! -d "$dir" ]; then exit 42; fi` + "\n" +
		`if [ -d "$dir" ]; then` + "\n" +
		`  if [ -e "$dir/.owner" ] && [ "$(cat "$dir/.owner")" != "$owner" ]; then exit 43; fi` + "\n" +
		`  if [ -e "$dir/.lost" ]; then exit 44; fi` + "\n" +
		`  if [ -e "$db" ]; then exit 45; fi` + "\n" +
		"else\n" +
		`  mkdir -p "$dir" || exit 46` + "\n" +
		"fi\n" +
		`chmod 700 "$dir" || exit 47` + "\n" +
		`if [ ! -e "$dir/.owner" ]; then printf '%s\n' "$owner" > "$dir/.owner" || exit 48; fi` + "\n" +
		`[ "$(cat "$dir/.owner")" = "$owner" ] || exit 49` + "\n" +
		`if ! ( : > "$dir/.write-probe" ) 2>/dev/null; then exit 50; fi` + "\n" +
		`rm -f "$dir/.write-probe" || exit 51` + "\n" +
		`[ -d "$dir" ] && [ ! -L "$dir" ] && [ ! -L "$db" ] && [ ! -L "$dir/$init" ] || exit 52` + "\n" +
		`printf '%s\n' "$owner" > "$dir/$init" || exit 53` + "\n"
}

func spritesJournalReconnectScript(journalPath, owner string) string {
	dir := path.Dir(journalPath)
	return "set -eu\n" +
		"umask 077\n" +
		"dir=" + shellQuote(dir) + "\n" +
		"db=" + shellQuote(journalPath) + "\n" +
		"owner=" + shellQuote(owner) + "\n" +
		`if [ -L "$dir" ] || [ -L "$db" ] || [ -L "$dir/.owner" ] || [ -L "$dir/.lost" ]; then exit 41; fi` + "\n" +
		`if [ -e "$dir/.lost" ]; then exit 42; fi` + "\n" +
		`[ -d "$dir" ] || exit 43` + "\n" +
		`[ -f "$dir/.owner" ] || exit 44` + "\n" +
		`[ "$(cat "$dir/.owner")" = "$owner" ] || exit 45` + "\n" +
		`[ -f "$db" ] || exit 46` + "\n" +
		`[ -r "$db" ] && [ -w "$db" ] || exit 47` + "\n" +
		`[ -s "$db" ] || exit 50` + "\n" +
		`magic=$(od -An -tx1 -N4 -j16 "$db" 2>/dev/null | tr -d ' \n') || exit 51` + "\n" +
		`[ "$magic" = "edda0ced" ] || exit 51` + "\n" +
		`if ! ( : > "$dir/.write-probe" ) 2>/dev/null; then exit 48; fi` + "\n" +
		`rm -f "$dir/.write-probe" || exit 49` + "\n"
}

func spritesAgentctlJournalPath(req *ExecutorCreateRequest) (string, error) {
	if req == nil {
		return "", nil
	}
	recorded := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
	if recorded == "" {
		if strings.EqualFold(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled) {
			return "", fmt.Errorf("%w: journaled owner has no durable journal path", errSpritesJournalUnavailable)
		}
		return "", nil
	}
	owner := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
	if !journal.ValidOwnerID(owner) {
		return "", fmt.Errorf("%w: journal owner id is invalid", errSpritesJournalUnavailable)
	}
	return recorded, nil
}

func spritesMayAutoProvisionFreshOnMissing(req *ExecutorCreateRequest) bool {
	if req == nil {
		return true
	}
	if req.WorkspaceReuseRequired || recordRequiresDurableDelivery(req.Metadata) {
		return false
	}
	return strings.TrimSpace(req.TaskEnvironmentID) == ""
}

func spritesJournalMetadataForInstance(metadata, requestMetadata map[string]interface{}) map[string]interface{} {
	if len(requestMetadata) == 0 {
		return metadata
	}
	for _, key := range []string{
		MetadataKeyDurableJournalPath, MetadataKeyDurableJournalOwnerID, MetadataKeyDeliveryRetention,
	} {
		value, ok := requestMetadata[key]
		if !ok {
			continue
		}
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata[key] = value
	}
	return metadata
}
