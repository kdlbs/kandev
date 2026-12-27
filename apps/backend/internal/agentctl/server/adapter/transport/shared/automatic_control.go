package shared

import (
	"context"
	"errors"
	"sync"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type AutomaticControl struct {
	mu          sync.Mutex
	send        func(context.Context, string, uint64, string) (string, error)
	owner       string
	generation  uint64
	stop        string
	retiredStop string
	paused      bool
}

func (c *AutomaticControl) SetAutomaticControl(send func(context.Context, string, uint64, string) (string, error)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.send = send
	c.owner = ""
	c.retiredStop = ""
	c.stop = ""
	c.paused = false
}

func (c *AutomaticControl) InterruptAutomatic(ctx context.Context, b opencodeplugin.ScheduledTurnBinding) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.send == nil {
		return false, nil
	}
	result, err := c.send(ctx, b.NativeSessionID, b.NativeGeneration, "interrupt")
	if err != nil {
		return true, err
	}
	if result == "" {
		return false, nil
	}
	if result != "idle" && result != "interrupted" {
		return true, errors.New("automatic interrupt unconfirmed")
	}
	c.stop = ""
	return true, nil
}

// Resume only for a foreground prompt. A replacement process must reconcile
// the provider's durable pause before dispatching its first message.
func (c *AutomaticControl) BeforeUserPrompt(ctx context.Context, b opencodeplugin.ScheduledTurnBinding) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.send == nil {
		return nil
	}
	if c.owner != b.NativeSessionID || c.generation != b.NativeGeneration || c.paused {
		result, err := c.send(ctx, b.NativeSessionID, b.NativeGeneration, streams.WakeupEnabled)
		if err != nil {
			return err
		}
		if result == streams.WakeupEnabled {
			c.owner = b.NativeSessionID
			c.generation = b.NativeGeneration
			c.paused = false
		}
		if c.paused {
			return errors.New("resume wakeups unconfirmed")
		}
	}
	if c.stop != "" {
		c.retiredStop = c.stop
		c.stop = ""
	}
	return nil
}

func (c *AutomaticControl) ControlWakeups(ctx context.Context, b opencodeplugin.ScheduledTurnBinding, req streams.BackgroundWorkActionRequest) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.send == nil || req.RunID == "" {
		return streams.WakeupNone, nil
	}
	id := b.NativeSessionID
	if c.retiredStop != "" && c.retiredStop == req.RunID {
		if req.Data == streams.WakeupInspect {
			return streams.WakeupNone, nil
		}
		return "", errors.New("stale wakeup control")
	}

	if req.Data != streams.WakeupInspect && (c.owner != id || c.generation != b.NativeGeneration || c.stop != req.RunID) {
		return "", errors.New("stale wakeup control")
	}
	state, err := c.send(ctx, id, b.NativeGeneration, streams.WakeupInspect)
	if err != nil {
		return "", err
	}
	if state == "" {
		return streams.WakeupNone, nil
	}
	c.owner = id
	c.generation = b.NativeGeneration
	c.stop = req.RunID
	c.paused = state == streams.WakeupPaused
	if req.Data == streams.WakeupInspect {
		return state, nil
	}
	return c.changeWakeupsLocked(ctx, b, req.Data, state)
}

// ControlSessionWakeups applies a lifecycle hold that is scoped to the native
// session rather than to one scheduled run.
func (c *AutomaticControl) ControlSessionWakeups(
	ctx context.Context,
	b opencodeplugin.ScheduledTurnBinding,
	mode string,
) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.send == nil {
		return streams.WakeupNone, nil
	}
	if mode != streams.WakeupInspect && mode != streams.WakeupPaused && mode != streams.WakeupEnabled {
		return "", errors.New("invalid wakeup mode")
	}
	state, err := c.send(ctx, b.NativeSessionID, b.NativeGeneration, streams.WakeupInspect)
	if err != nil {
		return "", err
	}
	if state == "" {
		return streams.WakeupNone, nil
	}
	c.owner = b.NativeSessionID
	c.generation = b.NativeGeneration
	c.paused = state == streams.WakeupPaused
	if mode == streams.WakeupInspect {
		return state, nil
	}
	if (mode == streams.WakeupPaused && state == streams.WakeupPaused) ||
		(mode == streams.WakeupEnabled && state == streams.WakeupAvailable) {
		c.retireRunStopLocked()
		return state, nil
	}
	result, err := c.changeWakeupsLocked(ctx, b, mode, state)
	if err != nil {
		return "", err
	}
	c.retireRunStopLocked()
	return result, nil
}

func (c *AutomaticControl) retireRunStopLocked() {
	if c.stop == "" {
		return
	}
	c.retiredStop = c.stop
	c.stop = ""
}

func (c *AutomaticControl) changeWakeupsLocked(ctx context.Context, b opencodeplugin.ScheduledTurnBinding, mode, state string) (string, error) {
	// Only change a state that the provider just confirmed.
	var requiredState string
	switch mode {
	case streams.WakeupPaused:
		requiredState = streams.WakeupAvailable
	case streams.WakeupEnabled:
		requiredState = streams.WakeupPaused
	default:
		return "", errors.New("invalid wakeup mode")
	}
	if state != requiredState {
		return "", errors.New("wakeup state changed")
	}
	c.paused = true
	result, err := c.send(ctx, b.NativeSessionID, b.NativeGeneration, mode)
	if err != nil {
		return "", err
	}
	if result != mode {
		return "", errors.New("wakeup change unconfirmed")
	}
	c.paused = result == streams.WakeupPaused
	if !c.paused {
		return streams.WakeupAvailable, nil
	}
	return result, nil
}
