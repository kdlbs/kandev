package lifecycle

import (
	"context"
	"errors"
	"github.com/kandev/kandev/internal/sshconnections"
	"golang.org/x/crypto/ssh"
	"testing"
	"testing/synctest"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.9
func TestSSHWorkspaceLockCoordinatesBorrowers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var locks sshWorkspaceLocks
		release, err := locks.acquireLaunch(context.Background(), "/root/tasks/shared")
		if err != nil {
			t.Fatal(err)
		}
		if unlock, ok := locks.tryRemoval("C:/root/tasks/SHARED"); ok {
			unlock()
			t.Fatal("removal admitted while a borrower launches")
		}
		release()
		remove, ok := locks.tryRemoval("/root/tasks/shared")
		if !ok {
			t.Fatal("removal remained busy after launch")
		}
		entered := make(chan struct{})
		go func() {
			unlock, err := locks.acquireLaunch(context.Background(), "/alias/tasks/shared")
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			close(entered)
		}()
		synctest.Wait()
		select {
		case <-entered:
			t.Fatal("borrower entered during removal")
		default:
		}
		remove()
		synctest.Wait()
		select {
		case <-entered:
		default:
			t.Fatal("borrower did not resume")
		}
	})
}

func TestSSHWorkspaceLockCancelledWait(t *testing.T) {
	var locks sshWorkspaceLocks
	release, ok := locks.tryRemoval("/root/tasks/shared")
	if !ok {
		t.Fatal("initial removal busy")
	}
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	unlock, err := locks.acquireLaunch(ctx, "/root/tasks/shared")
	if unlock != nil {
		unlock()
		t.Fatal("cancelled launch acquired lock")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestSSHWorkspaceLockPreservesPOSIXBackslashName(t *testing.T) {
	var locks sshWorkspaceLocks
	release, err := locks.acquireLaunch(t.Context(), `/root/tasks/shared\name`)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if unlock, ok := locks.tryRemoval(`/alias/tasks/shared\name`); ok {
		unlock()
		t.Fatal("POSIX backslash name bypassed the workspace lock")
	}
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.9
func TestSSHWorkspaceLockLaunchEntryPoints(t *testing.T) {
	for _, resume := range []bool{false, true} {
		t.Run(map[bool]string{false: "create", true: "resume"}[resume], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release, ok := sshWorkspaces.tryRemoval("/root/tasks/borrowed")
				if !ok {
					t.Fatal("removal busy")
				}
				defer release()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				executor := NewSSHExecutor(nil, nil, nil, newTestLogger())
				req := &ExecutorCreateRequest{TaskID: "borrower", WorkspaceReuseRequired: true, Metadata: map[string]interface{}{
					MetadataKeySSHRemoteTaskDir:      "/root/tasks/borrowed",
					MetadataKeySSHRemoteSessionDir:   "/root/tasks/borrowed/sessions/borrower",
					MetadataKeySSHRemoteAgentctlPID:  "123",
					MetadataKeySSHRemoteAgentctlPort: "12345",
				}}
				done := make(chan error, 1)
				go func() {
					if resume {
						done <- executor.ResumeRemoteInstance(ctx, req)
						return
					}
					_, err := executor.CreateInstance(ctx, req)
					done <- err
				}()
				synctest.Wait()
				select {
				case err := <-done:
					t.Fatalf("launch bypassed removal lock: %v", err)
				default:
				}
				cancel()
				synctest.Wait()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Fatalf("got %v", err)
				}
			})
		})
	}
}

type workspaceLaunchBarrier struct {
	managedSSHTestResolver
	entered chan struct{}
}

func (r *workspaceLaunchBarrier) DialRuntime(ctx context.Context, _ sshconnections.RuntimeSnapshot) (*ssh.Client, error) {
	close(r.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.9
func TestSSHWorkspaceLockLaunchFirst(t *testing.T) {
	for _, resume := range []bool{false, true} {
		t.Run(map[bool]string{false: "create", true: "resume"}[resume], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				resolver := &workspaceLaunchBarrier{entered: make(chan struct{})}
				executor := NewSSHExecutor(nil, nil, nil, newTestLogger())
				executor.SetManagedConnections(resolver)
				req := &ExecutorCreateRequest{TaskID: "borrower", SessionID: "borrower-session", WorkspaceReuseRequired: true, AuthToken: "fixture-auth", Metadata: map[string]interface{}{
					MetadataKeySSHConnectionID: "connection", MetadataKeySSHRouteStamp: "recorded", MetadataKeySSHIdentityGeneration: "generation",
					MetadataKeySSHRemoteTaskDir: "/root/tasks/launch-first", MetadataKeySSHRemoteSessionDir: "/root/tasks/launch-first/sessions/borrower",
					MetadataKeySSHRemoteAgentctlPID: "123", MetadataKeySSHRemoteAgentctlPort: "12345",
				}}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				done := make(chan error, 1)
				go func() {
					if resume {
						done <- executor.ResumeRemoteInstance(ctx, req)
						return
					}
					_, err := executor.CreateInstance(ctx, req)
					done <- err
				}()
				synctest.Wait()
				select {
				case <-resolver.entered:
				default:
					t.Fatal("launch did not reach SSH admission")
				}
				unlock, ok := TryLockSSHWorkspaceRemoval("/alias/tasks/LAUNCH-FIRST")
				if ok {
					unlock()
					t.Error("removal entered during launch")
				}
				cancel()
				synctest.Wait()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Fatalf("launch error=%v", err)
				}
				unlock, ok = TryLockSSHWorkspaceRemoval("/root/tasks/launch-first")
				if !ok {
					t.Fatal("launch lock leaked")
				}
				unlock()
			})
		})
	}
}
