package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
)

const spritesProbeOutput = "kandev-sprites-probe"

// ProbeSpritesToken creates a disposable sandbox, runs the same command path
// used by launches, and confirms that the sandbox is removed.
func (r *SpritesExecutor) ProbeSpritesToken(ctx context.Context, token string, report func(id, state, reason string)) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", errors.New("sprites API token is required")
	}
	if report == nil {
		report = func(string, string, string) {}
	}

	name := "kandev-test-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	client := r.newSpritesClient(token)
	defer func() { _ = client.Close() }()

	report("create", "running", "")
	createCtx, createCancel := context.WithTimeout(ctx, spriteStepTimeout)
	sprite, createErr := client.CreateSprite(createCtx, name, nil)
	createCancel()
	if createErr != nil {
		report("create", "failure", safeSpritesProbeReason(createErr))
		report("command", "skipped", "")
		if isDefiniteSpriteCreateRefusal(createErr) {
			report("delete", "skipped", "")
			return "", safeSpriteProviderError(createErr)
		}
		return r.finishSpriteProbe(ctx, client, name, false, createErr, report)
	}
	report("create", "success", "")

	commandCtx, commandCancel := context.WithTimeout(ctx, spriteStepTimeout)
	report("command", "running", "")
	backend, commandErr := r.readSpriteBackend(commandCtx, token, name)
	if commandErr == nil {
		var output []byte
		output, commandErr = r.runSpriteCommandOutput(commandCtx, token, sprite, backend, "sh", "-c", "printf '%s' "+shellQuote(spritesProbeOutput))
		if commandErr == nil {
			commandErr = commandCtx.Err()
		}
		if commandErr == nil && strings.TrimSpace(string(output)) != spritesProbeOutput {
			commandErr = errors.New("sprite command returned an unexpected result")
		}
	}
	commandCancel()
	if commandErr != nil {
		report("command", "failure", safeSpritesProbeReason(commandErr))
	} else {
		report("command", "success", "")
	}
	return r.finishSpriteProbe(ctx, client, name, true, commandErr, report)
}

func (r *SpritesExecutor) finishSpriteProbe(
	ctx context.Context,
	client *sprites.Client,
	name string,
	created bool,
	operationErr error,
	report func(id, state, reason string),
) (string, error) {
	report("delete", "running", "")
	deleteCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), spriteDestroyTimeout)
	defer cancel()
	var lastDeleteErr error
	deleteErr := deleteSpriteWithRetry(deleteCtx, func(deleteCtx context.Context) error {
		err := client.DeleteSprite(deleteCtx, name)
		if created && err != nil && isSpritesNotFound(err) {
			return nil
		}
		lastDeleteErr = err
		return err
	})
	if deleteErr != nil {
		report("delete", "failure", safeSpritesProbeReason(lastDeleteErr))
		return name, deleteErr
	}
	report("delete", "success", "")
	if operationErr != nil {
		return "", safeSpriteProviderError(operationErr)
	}
	return "", nil
}

func safeSpritesProbeReason(err error) string {
	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return fmt.Sprintf("provider returned HTTP %d", apiErr.StatusCode)
	}
	var apiV2Err *spritesv2.Error
	if errors.As(err, &apiV2Err) && apiV2Err.StatusCode > 0 {
		return fmt.Sprintf("provider returned HTTP %d", apiV2Err.StatusCode)
	}
	var commandHTTP *spriteCommandHTTPStatusError
	if errors.As(err, &commandHTTP) && commandHTTP.statusCode > 0 {
		return fmt.Sprintf("provider returned HTTP %d", commandHTTP.statusCode)
	}
	var commandExit *spriteCommandExitError
	if errors.As(err, &commandExit) {
		return fmt.Sprintf("command exited with status %d", commandExit.status)
	}
	var transport *spriteCommandTransportError
	if errors.As(err, &transport) {
		return transport.reason
	}
	return "provider operation failed"
}
