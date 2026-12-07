// Package credentialrefresh serializes rotating credential exchanges in the
// backend. One process-owned coordinator is shared by every provider runtime so
// concurrent consumers of the same stored grant perform one upstream exchange.
package credentialrefresh

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// DefaultOperationTimeout bounds the shared operation. The leader runs detached
// from its caller's cancellation but cannot outlive this budget.
const DefaultOperationTimeout = 30 * time.Second

// Provider identifiers scope refresh flights. The metrics boundary maps these
// internal values to its closed label set; they are not LLM proxy wire
// providers and must never be added to the wire contract validators.
const (
	ProviderGitHub = "github"
	ProviderJira   = "jira"
)

// Refresh outcomes reuse the broker's fixed outcome vocabulary.
const (
	OutcomeOK           = "ok"
	OutcomeAuthRequired = "auth_required"
	OutcomeLimited      = "limited"
	OutcomeUnavailable  = "unavailable"
)

// Recorder receives one outcome per attempted upstream exchange.
type Recorder interface {
	RecordRefresh(provider, outcome string)
}

// Coordinator coalesces concurrent rotations for one stored grant.
type Coordinator struct {
	group    singleflight.Group
	recorder Recorder
	timeout  time.Duration

	recorderMu sync.RWMutex
}

// New creates an empty coordinator. A nil recorder records nothing.
func New(recorder Recorder) *Coordinator {
	return &Coordinator{recorder: recorder, timeout: DefaultOperationTimeout}
}

// SetRecorder replaces the recorder. It is safe to call after construction and
// while operations are in flight.
func (c *Coordinator) SetRecorder(recorder Recorder) {
	if c == nil {
		return
	}
	c.recorderMu.Lock()
	c.recorder = recorder
	c.recorderMu.Unlock()
}

// Do joins or starts one shared operation for key. Every caller can cancel
// independently; a canceled leader does not cancel the shared operation, and a
// waiter receives the committed value of the leader that ran.
func (c *Coordinator) Do(
	ctx context.Context,
	key string,
	fn func(context.Context) (any, error),
) (any, error) {
	if c == nil {
		return fn(ctx)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := c.group.DoChan(key, func() (any, error) {
		operationCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
		defer cancel()
		return fn(operationCtx)
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case value := <-result:
		return value.Val, value.Err
	}
}

// Record forwards one exchange outcome to the configured recorder. Callers
// invoke it exactly once per attempted exchange, never for a cache hit.
func (c *Coordinator) Record(provider, outcome string) {
	if c == nil {
		return
	}
	c.recorderMu.RLock()
	recorder := c.recorder
	c.recorderMu.RUnlock()
	if recorder != nil {
		recorder.RecordRefresh(provider, outcome)
	}
}
