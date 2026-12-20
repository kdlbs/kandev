//go:build linux || darwin

package processidentity

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestOriginalOwnerConfirmedAliveTracksRealProcesses(t *testing.T) {
	child := exec.Command("sleep", "60")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := child.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	identity, err := Capture(child.Process.Pid)
	if err != nil {
		t.Fatalf("capture child identity: %v", err)
	}
	alive, err := OriginalOwnerConfirmedAlive(identity)
	if err != nil || !alive {
		t.Fatalf("OriginalOwnerConfirmedAlive(live) = %t, %v; want true, nil", alive, err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatalf("kill child: %v", err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("expected killed child to exit with an error")
	}
	alive, err = OriginalOwnerConfirmedAlive(identity)
	if err != nil {
		t.Fatalf("OriginalOwnerConfirmedAlive(exited) error = %v", err)
	}
	if alive {
		t.Fatal("exited owner is still reported alive")
	}
}

func TestOriginalOwnerConfirmedAliveTreatsIncompleteIdentityAsRecoverable(t *testing.T) {
	alive, err := OriginalOwnerConfirmedAlive(Identity{})
	if err != nil || alive {
		t.Fatalf("OriginalOwnerConfirmedAlive(incomplete) = %t, %v; want false, nil", alive, err)
	}
}

func TestOriginalOwnerConfirmedAliveTracksSharedRuntimeAgentGroup(t *testing.T) {
	root, err := Capture(os.Getpid())
	if err != nil {
		t.Fatalf("capture shared runtime: %v", err)
	}
	agent := exec.Command("sleep", "60")
	agent.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := agent.Start(); err != nil {
		t.Fatalf("start agent: %v", err)
	}
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })
	agentIdentity, err := Capture(agent.Process.Pid)
	if err != nil {
		t.Fatalf("capture agent identity: %v", err)
	}
	owner := root.WithAgentGroup(agentIdentity)
	alive, err := OriginalOwnerConfirmedAlive(owner)
	if err != nil || !alive {
		t.Fatalf("OriginalOwnerConfirmedAlive(live shared runtime) = %t, %v; want true, nil", alive, err)
	}
	if err := agent.Process.Kill(); err != nil {
		t.Fatalf("kill agent: %v", err)
	}
	if err := agent.Wait(); err == nil {
		t.Fatal("expected killed agent to exit with an error")
	}
	alive, err = OriginalOwnerConfirmedAlive(owner)
	if err != nil {
		t.Fatalf("OriginalOwnerConfirmedAlive(exited agent group) error = %v", err)
	}
	if alive {
		t.Fatal("shared runtime must not confirm an exited session agent as alive")
	}
}
