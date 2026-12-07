package docker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/moby/moby/client"
)

// ErrContainerNotRunning lets callers defer a filesystem operation to a later
// sweep when the retained container is no longer available.
var ErrContainerNotRunning = errors.New("container is not running")

// RemovePathInContainer removes one path inside a running container through
// the daemon. It is the transport-safe alternative to reading a volume
// mountpoint on the backend host.
func (c *Client) RemovePathInContainer(ctx context.Context, containerID, target string) error {
	if containerID == "" || target == "" {
		return fmt.Errorf("container and target path are required")
	}
	info, err := c.GetContainerInfo(ctx, containerID)
	if err != nil {
		return err
	}
	if info.State != "running" {
		return fmt.Errorf("%w: %s is %s", ErrContainerNotRunning, containerID, info.State)
	}
	created, err := c.cli.ExecCreate(ctx, containerID, client.ExecCreateOptions{
		Cmd: []string{"rm", "-rf", "--", target},
	})
	if err != nil {
		return fmt.Errorf("create container exec: %w", err)
	}
	if _, err := c.cli.ExecStart(ctx, created.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return fmt.Errorf("start container exec: %w", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		info, err := c.cli.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
		if err != nil {
			return fmt.Errorf("inspect container exec: %w", err)
		}
		if !info.Running {
			if info.ExitCode != 0 {
				return fmt.Errorf("remove %s in container: exit code %d", target, info.ExitCode)
			}
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("remove %s in container: timed out", target)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
