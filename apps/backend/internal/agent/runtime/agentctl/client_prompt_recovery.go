package client

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// ErrDeliveryRecovering marks a prompt that agentctl refused without recording
// it because its delivery journal was reopening or draining unacknowledged
// output. Offering the same prompt again is safe.
var ErrDeliveryRecovering = errors.New("agentctl delivery journal is recovering")

// ErrScheduledTurnActive marks a prompt refused before provider admission
// because a native scheduled turn owns the foreground connection.
var ErrScheduledTurnActive = errors.New("scheduled turn is active")

// promptRecoveryBackoff is the wait before each further attempt after a
// recovering refusal; its length bounds the number of retries.
var promptRecoveryBackoff = []time.Duration{
	250 * time.Millisecond,
	500 * time.Millisecond,
	time.Second,
	2 * time.Second,
	4 * time.Second,
}

func isDeliveryRecoveringRefusal(payload ws.ErrorPayload) bool {
	kind, ok := payload.Details["kind"].(string)
	return ok && kind == streams.PromptRefusalDeliveryRecovering
}

func (c *Client) promptCancelSignal() <-chan struct{} {
	c.promptCancelMu.Lock()
	defer c.promptCancelMu.Unlock()
	if c.promptCancelCh == nil {
		c.promptCancelCh = make(chan struct{})
	}
	return c.promptCancelCh
}

func (c *Client) notifyPromptCancel() {
	c.promptCancelMu.Lock()
	defer c.promptCancelMu.Unlock()
	if c.promptCancelCh != nil {
		close(c.promptCancelCh)
		c.promptCancelCh = nil
	}
}

func waitPromptRecoveryRetry(ctx context.Context, cancelCh <-chan struct{}, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-cancelCh:
		return context.Canceled
	case <-timer.C:
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-cancelCh:
		return context.Canceled
	default:
		return nil
	}
}

// prompt submits once and re-offers the identical submission while agentctl
// reports that its delivery journal is recovering. Any other outcome, the
// caller's context ending, or an explicit Cancel stops retrying immediately.
func (c *Client) prompt(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	cancelCh := c.promptCancelSignal()
	err := c.promptOnce(ctx, text, attachments, promptGeneration, steer, submissionID)
	for attempt, delay := range promptRecoveryBackoff {
		if !errors.Is(err, ErrDeliveryRecovering) {
			return err
		}
		c.logger.Warn("agentctl delivery journal recovering; retrying prompt",
			zap.Int("attempt", attempt+1),
			zap.Duration("delay", delay),
			zap.Error(err))
		if waitErr := waitPromptRecoveryRetry(ctx, cancelCh, delay); waitErr != nil {
			return errors.Join(err, waitErr)
		}
		err = c.promptOnce(ctx, text, attachments, promptGeneration, steer, submissionID)
	}
	return err
}
