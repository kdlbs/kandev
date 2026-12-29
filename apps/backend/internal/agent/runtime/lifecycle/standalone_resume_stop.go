package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/retention"
)

const standaloneResumeStopTimeout = 90 * time.Second

// ErrResumeWorkspaceStopping means the control owner still reports the exact
// workspace instance stopping. It conveys no authority to launch a successor.
var ErrResumeWorkspaceStopping = errors.New("previous workspace instance is still stopping")

// errResumeStopExpired means the instance is still present after the whole stop
// window, so the next Resume sends the stop again.
var errResumeStopExpired = errors.New("stop window elapsed")

type standaloneResumeStop struct {
	epoch      uint64
	started    time.Time
	instanceID string
	port       int
	generation uint64
}

func (r *StandaloneExecutor) stopWorkspaceForResume(ctx context.Context, instance *ExecutorInstance) error {
	control, bound, release, lease, err := r.acquireControl(ctx)
	if err != nil {
		return err
	}
	defer release()
	if lease == nil || instance.Client == nil || instance.Client.RuntimeEpoch() != lease.Epoch() ||
		!r.runtimeOwner.IsEpochCurrent(lease.Epoch()) {
		return agentctl.ErrRuntimeStopUnconfirmed
	}
	if *instance.resumeWorkspaceStop == nil {
		stopped, err := r.requestWorkspaceStopForResume(bound, control, instance, lease.Epoch())
		if err != nil {
			return err
		}
		if stopped {
			return confirmedResumeStop(bound, r, lease.Epoch())
		}
	}
	pending := *instance.resumeWorkspaceStop
	if pending.epoch != lease.Epoch() || pending.instanceID != instance.StandaloneInstanceID {
		return agentctl.ErrRuntimeStopUnconfirmed
	}
	err = r.confirmLateWorkspaceStop(bound, control, instance, pending)
	r.logger.Warn("previous workspace was slow to stop", zap.String("instance_id", pending.instanceID),
		zap.Duration("waited", time.Since(pending.started)), zap.Bool("stopped", err == nil))
	if err == nil || errors.Is(err, errResumeStopExpired) {
		*instance.resumeWorkspaceStop = nil
	}
	return err
}

// requestWorkspaceStopForResume stops the exact instance. The owner serializes
// the request with any teardown in progress. It records a pending stop on the
// instance unless the absence is already confirmed.
func (r *StandaloneExecutor) requestWorkspaceStopForResume(
	ctx context.Context, control *agentctl.ControlClient, instance *ExecutorInstance, epoch uint64,
) (stopped bool, err error) {
	initial, err := control.GetInstanceExact(ctx, instance.StandaloneInstanceID)
	if errors.Is(err, agentctl.ErrInstanceNotFound) {
		return true, nil
	}
	if err != nil || !sameResumeStopOwner(initial, instance) {
		return false, errors.Join(agentctl.ErrRuntimeStopUnconfirmed, err)
	}
	pending := &standaloneResumeStop{
		epoch: epoch, started: time.Now(), instanceID: initial.ID, port: initial.Port, generation: initial.LeaseGeneration,
	}
	guardCtx, releaseRetention, err := retention.AcquireMutation(ctx)
	if err != nil {
		return false, err
	}
	err = control.DeleteInstanceExact(guardCtx, pending.instanceID)
	releaseRetention()
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return false, err
	}
	*instance.resumeWorkspaceStop = pending
	return false, nil
}

func sameResumeStopOwner(info *agentctl.InstanceInfo, instance *ExecutorInstance) bool {
	return info != nil && info.ID == instance.StandaloneInstanceID && info.TaskID == instance.TaskID &&
		info.SessionID == instance.SessionID && info.Port == instance.StandalonePort
}

func confirmedResumeStop(ctx context.Context, r *StandaloneExecutor, epoch uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !r.runtimeOwner.IsEpochCurrent(epoch) {
		return agentctl.ErrRuntimeStopUnconfirmed
	}
	return nil
}

func (r *StandaloneExecutor) confirmLateWorkspaceStop(
	parent context.Context, control *agentctl.ControlClient, instance *ExecutorInstance, pending *standaloneResumeStop,
) error {
	deadline := pending.started.Add(standaloneResumeStopTimeout)
	singleProbe := !time.Now().Before(deadline)
	ctx := parent
	if !singleProbe {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(parent, deadline)
		defer cancel()
	}
	for delay := 250 * time.Millisecond; ; delay = min(delay*2, 2*time.Second) {
		info, err := control.GetInstanceExact(ctx, pending.instanceID)
		if errors.Is(err, agentctl.ErrInstanceNotFound) {
			return r.confirmWorkspaceAbsence(ctx, control, pending)
		}
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			// The wait ended without evidence against the verified pending stop.
			return fmt.Errorf("%w: %w", ErrResumeWorkspaceStopping, ctx.Err())
		}
		if err != nil {
			return errors.Join(agentctl.ErrRuntimeStopUnconfirmed, err)
		}
		if !sameResumeStopOwner(info, instance) || info.Port != pending.port ||
			info.LeaseGeneration != pending.generation {
			return agentctl.ErrRuntimeStopUnconfirmed
		}
		if info.Status != "stopping" {
			if singleProbe {
				return fmt.Errorf("%w: %w", agentctl.ErrRuntimeStopUnconfirmed, errResumeStopExpired)
			}
			return agentctl.ErrRuntimeStopUnconfirmed
		}
		if singleProbe {
			return fmt.Errorf("%w: %w", ErrResumeWorkspaceStopping, errResumeStopExpired)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w: %w", ErrResumeWorkspaceStopping, ctx.Err())
		case <-timer.C:
		}
	}
}

// confirmWorkspaceAbsence rereads the instance while no other mutation can run.
func (r *StandaloneExecutor) confirmWorkspaceAbsence(
	ctx context.Context, control *agentctl.ControlClient, pending *standaloneResumeStop,
) error {
	guardCtx, release, err := retention.AcquireMutation(ctx)
	if err != nil {
		return err
	}
	defer release()
	if _, err := control.GetInstanceExact(guardCtx, pending.instanceID); !errors.Is(err, agentctl.ErrInstanceNotFound) {
		return errors.Join(agentctl.ErrRuntimeStopUnconfirmed, err)
	}
	return confirmedResumeStop(guardCtx, r, pending.epoch)
}
