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

// prompt submits once and re-offers the identical submission while agentctl
// reports that its delivery journal is recovering. Any other outcome, or the
// caller's context ending, returns immediately.
func (c *Client) prompt(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	err := c.promptOnce(ctx, text, attachments, promptGeneration, steer, submissionID)
	for attempt, delay := range promptRecoveryBackoff {
		if !errors.Is(err, ErrDeliveryRecovering) {
			return err
		}
		c.logger.Warn("agentctl delivery journal recovering; retrying prompt",
			zap.Int("attempt", attempt+1),
			zap.Duration("delay", delay),
			zap.Error(err))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(err, ctx.Err())
		case <-timer.C:
		}
		err = c.promptOnce(ctx, text, attachments, promptGeneration, steer, submissionID)
	}
	return err
}
