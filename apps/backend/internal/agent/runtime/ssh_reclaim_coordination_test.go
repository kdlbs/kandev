package runtime

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"golang.org/x/crypto/ssh"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.9
func TestSSHTaskDirReclaimConcurrentRemoval(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	reclaimer := &sshTaskDirReclaimer{
		open: func(context.Context, SSHTaskDirReclaimRequest) (*ssh.Client, func(), error) {
			return nil, func() {}, nil
		},
		reclaim: func(context.Context, *ssh.Client, string, string, string) (lifecycle.SSHReclaimOutcome, lifecycle.SSHReclaimVerdict, error) {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}
			return lifecycle.SSHReclaimOutcomeRemoved, lifecycle.SSHReclaimVerdict{Safe: true}, nil
		},
	}
	req := SSHTaskDirReclaimRequest{CheckOwnership: func(context.Context) (bool, string, error) { return true, "", nil }, HostFingerprint: "SHA256:pinned", TaskDir: "/root/tasks/removal-race"}
	done := make(chan error, 1)
	go func() { _, err := reclaimer.ReclaimTaskDir(t.Context(), req); done <- err }()
	<-entered
	_, err := reclaimer.ReclaimTaskDir(t.Context(), req)
	close(release)
	if firstErr := <-done; firstErr != nil {
		t.Fatal(firstErr)
	}
	if err == nil || calls.Load() != 1 {
		t.Fatalf("second removal must be busy, got err=%v calls=%d", err, calls.Load())
	}
}

func TestSSHTaskDirReclaimOwnershipUnderLock(t *testing.T) {
	for _, owned := range []bool{false, true} {
		t.Run(map[bool]string{false: "new claim", true: "owned"}[owned], func(t *testing.T) {
			opened := false
			req := SSHTaskDirReclaimRequest{HostFingerprint: "SHA256:pinned", TaskDir: "/root/tasks/ownership-check"}
			req.CheckOwnership = func(context.Context) (bool, string, error) {
				unlock, ok := lifecycle.TryLockSSHWorkspaceRemoval(req.TaskDir)
				if ok {
					unlock()
					t.Fatal("ownership read happened outside removal lock")
				}
				return owned, "new borrower", nil
			}
			r := &sshTaskDirReclaimer{
				open: func(context.Context, SSHTaskDirReclaimRequest) (*ssh.Client, func(), error) {
					opened = true
					return nil, func() {}, nil
				},
				reclaim: func(context.Context, *ssh.Client, string, string, string) (lifecycle.SSHReclaimOutcome, lifecycle.SSHReclaimVerdict, error) {
					return lifecycle.SSHReclaimOutcomeRemoved, lifecycle.SSHReclaimVerdict{Safe: true}, nil
				},
			}
			result, err := r.ReclaimTaskDir(t.Context(), req)
			if err != nil || opened != owned || result.Removed != owned {
				t.Fatalf("opened=%v result=%+v err=%v", opened, result, err)
			}
			unlock, ok := lifecycle.TryLockSSHWorkspaceRemoval(req.TaskDir)
			if !ok {
				t.Fatal("removal lock leaked")
			}
			unlock()
		})
	}
}
