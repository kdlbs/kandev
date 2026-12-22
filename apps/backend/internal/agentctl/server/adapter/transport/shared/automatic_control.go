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
	if c.stop != "" {
		c.retiredStop = c.stop
	}
	c.stop = ""
	if c.owner == b.NativeSessionID && c.generation == b.NativeGeneration && !c.paused {
		return nil
	}
	result, err := c.send(ctx, b.NativeSessionID, b.NativeGeneration, "enabled")
	if err != nil {
		return err
	}
	if result == "enabled" {
		c.owner = b.NativeSessionID
		c.generation = b.NativeGeneration
		c.paused = false
	}
	if c.paused {
		return errors.New("resume wakeups unconfirmed")
	}
	return nil
}

func (c *AutomaticControl) ControlWakeups(ctx context.Context, b opencodeplugin.ScheduledTurnBinding, req streams.BackgroundWorkActionRequest) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.send == nil || req.RunID == "" {
		return "none", nil
	}
	id := b.NativeSessionID
	if c.retiredStop != "" && c.retiredStop == req.RunID {
		if req.Data == "inspect" {
			return "none", nil
		}
		return "", errors.New("stale wakeup control")
	}

	if req.Data != "inspect" && (c.owner != id || c.generation != b.NativeGeneration || c.stop != req.RunID) {
		return "", errors.New("stale wakeup control")
	}
	state, err := c.send(ctx, id, b.NativeGeneration, "inspect")
	if err != nil {
		return "", err
	}
	if state == "" {
		return "none", nil
	}
	c.owner = id
	c.generation = b.NativeGeneration
	c.stop = req.RunID
	c.paused = state == "paused"
	if req.Data == "inspect" {
		return state, nil
	}
	if !(req.Data == "paused" && state == "available" || req.Data == "enabled" && state == "paused") {
		return "", errors.New("wakeup state changed")
	}
	c.paused = true
	result, err := c.send(ctx, id, b.NativeGeneration, req.Data)
	if err != nil {
		return "", err
	}
	if result != req.Data {
		return "", errors.New("wakeup change unconfirmed")
	}
	c.paused = result == "paused"
	if !c.paused {
		return "available", nil
	}
	return result, nil
}
