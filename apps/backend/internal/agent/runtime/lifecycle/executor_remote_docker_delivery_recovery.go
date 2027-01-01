package lifecycle

import (
	"context"
	"errors"
	"sync"

	"github.com/kandev/kandev/internal/task/models"
)

// ReconnectDeliveryInstance stages a new connection to the running container
// after the SSH transport was lost. It never starts a container or an agent.
func (r *RemoteDockerExecutor) ReconnectDeliveryInstance(
	ctx context.Context, instance *ExecutorInstance,
) (*RemoteInstanceRefresh, error) {
	if instance == nil || instance.RuntimeName != r.Name() {
		return nil, ErrDeliveryOwnerMismatch
	}
	r.mu.Lock()
	connected := r.sessions[instance.InstanceID] != nil
	_, launched := r.targets[instance.InstanceID]
	r.mu.Unlock()
	if connected {
		return nil, nil
	}
	// The watchdog drops a lost session and keeps the target. A stop removes both.
	if !launched {
		return nil, ErrDeliveryTransportUnavailable
	}
	_, session, recovered, outcome := r.connectRemoteDockerRecord(ctx, &models.ExecutorRunning{
		SessionID: instance.SessionID, TaskID: instance.TaskID, AgentExecutionID: instance.InstanceID,
		ContainerID: instance.ContainerID, Runtime: r.Name(), Metadata: cloneKubernetesMetadata(instance.Metadata),
		TransientAuthToken: instance.AuthToken, TransientBootstrapNonce: instance.BootstrapNonce,
	})
	if recovered == nil {
		return nil, errors.Join(ErrDeliveryTransportUnavailable, errors.New(string(outcome)))
	}
	return r.stagedDeliveryRefresh(ctx, recovered, session), nil
}

func (r *RemoteDockerExecutor) stagedDeliveryRefresh(
	ctx context.Context, instance *ExecutorInstance, session *remoteDockerSession,
) *RemoteInstanceRefresh {
	var mu sync.Mutex
	finished := false
	return &RemoteInstanceRefresh{
		Instance: instance,
		Abort: func() {
			mu.Lock()
			defer mu.Unlock()
			if !finished {
				finished = true
				_ = session.close()
			}
		},
		Commit: func(publish func()) error {
			mu.Lock()
			defer mu.Unlock()
			if finished {
				return ErrDeliveryOwnerMismatch
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			r.mu.Lock()
			if _, launched := r.targets[instance.InstanceID]; !launched || r.sessions[instance.InstanceID] != nil {
				r.mu.Unlock()
				return ErrDeliveryOwnerMismatch
			}
			r.sessions[instance.InstanceID] = session
			publish()
			finished = true
			r.mu.Unlock()
			if r.watchTransport != nil {
				r.watchTransport(instance.InstanceID, session)
			}
			return nil
		},
	}
}

var _ deliveryInstanceReconnector = (*RemoteDockerExecutor)(nil)
