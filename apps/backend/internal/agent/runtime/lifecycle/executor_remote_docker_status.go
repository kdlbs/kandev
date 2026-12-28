package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/containerd/errdefs"
)

const (
	remoteDockerStatusDisconnected = "disconnected"
	remoteDockerStatusMissing      = "missing"
)

var _ RemoteStatusProvider = (*RemoteDockerExecutor)(nil)

// GetRemoteStatus reports the state of the instance's container over the
// connection the instance already holds. It never dials the host.
func (r *RemoteDockerExecutor) GetRemoteStatus(ctx context.Context, instance *ExecutorInstance) (*RemoteStatus, error) {
	if instance == nil {
		return nil, errors.New("remote docker: instance is nil")
	}
	r.mu.Lock()
	session := r.sessions[instance.InstanceID]
	_, launched := r.targets[instance.InstanceID]
	r.mu.Unlock()

	status := &RemoteStatus{RuntimeName: r.Name(), LastCheckedAt: time.Now().UTC()}
	if session == nil || session.dockerClient == nil {
		// The watchdog drops a lost session and keeps the target. Without a
		// target this backend has not attached to the container, so its state
		// is not known.
		if !launched {
			return nil, nil
		}
		status.State = remoteDockerStatusDisconnected
		status.ErrorMessage = "remote docker: connection to the host was lost"
		return status, nil
	}
	if instance.ContainerID == "" {
		return nil, nil
	}
	info, err := session.dockerClient.GetContainerInfo(ctx, instance.ContainerID)
	// The inspect runs unlocked, so its outcome is discarded unless the session
	// it was read through is still the instance's session.
	if !r.holdsSession(instance.InstanceID, session) {
		return nil, nil
	}
	if errdefs.IsNotFound(err) {
		status.State = remoteDockerStatusMissing
		return status, nil
	}
	if err != nil {
		return nil, fmt.Errorf("remote docker: read container status: %w", err)
	}
	status.State = info.State
	status.RemoteName = strings.TrimPrefix(info.Name, "/")
	// The manager checks this again at publication, so a connection that ends
	// after this inspect cannot make its running result current.
	status.connectionCurrent = func() bool { return r.holdsSession(instance.InstanceID, session) }
	return status, nil
}

func (r *RemoteDockerExecutor) holdsSession(instanceID string, session *remoteDockerSession) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[instanceID] == session
}
