//go:build unix

package probe

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestListTurnProcessGroups_RealDescendantOwnGroup(t *testing.T) {
	skipUnlessRealTreeSupported(t)

	turnStartedAt := turnStartBeforeSpawn()
	child := startRealChild(t, true)
	agentctlPGID, err := unix.Getpgid(os.Getpid())
	if err != nil {
		t.Fatalf("get agentctl process group: %v", err)
	}

	groups, err := ListTurnProcessGroups(os.Getpid(), agentctlPGID, turnStartedAt, "", nil)
	if err != nil {
		t.Fatalf("list turn process groups: %v", err)
	}
	for _, group := range groups {
		if group.LeaderPID != child.Process.Pid {
			continue
		}
		if group.ProcessGroupID != child.Process.Pid {
			t.Fatalf("group id = %d, want child process group %d", group.ProcessGroupID, child.Process.Pid)
		}
		if group.StartedAt.Before(turnStartedAt.Truncate(time.Millisecond)) {
			t.Fatalf("group started before the turn: %s < %s", group.StartedAt, turnStartedAt)
		}
		if len(group.Commands) == 0 || len(group.Commands[0]) == 0 {
			t.Fatal("group command line was not captured")
		}
		return
	}
	t.Fatalf("new descendant process group %d was not listed; groups=%+v", child.Process.Pid, groups)
}

func TestListTurnProcessGroups_ExcludesAgentAndAgentctlGroups(t *testing.T) {
	skipUnlessRealTreeSupported(t)

	agentctlPGID, err := unix.Getpgid(os.Getpid())
	if err != nil {
		t.Fatalf("get agentctl process group: %v", err)
	}
	groups, err := ListTurnProcessGroups(os.Getpid(), agentctlPGID, time.Now().Add(-time.Hour), "", nil)
	if err != nil {
		t.Fatalf("list turn process groups: %v", err)
	}
	for _, group := range groups {
		if group.ProcessGroupID == agentctlPGID {
			t.Fatalf("agentctl process group %d was included: %+v", agentctlPGID, group)
		}
		if group.LeaderPID == os.Getpid() || group.ProcessGroupID == syscall.Getpgrp() {
			t.Fatalf("agent process group was included: %+v", group)
		}
	}
}

func TestListTurnProcessGroups_FindsAgentOwnedProcessAfterAgentExit(t *testing.T) {
	skipUnlessRealTreeSupported(t)

	sessionID := "turn-process-group-session"
	processManagerID := "turn-process-group-manager"
	child := exec.Command("sleep", "30")
	child.Env = environmentWithSessionAndProviderID(sessionID, processManagerID)
	withOwnProcessGroup(child)
	turnStartedAt := turnStartBeforeSpawn()
	if err := child.Start(); err != nil {
		t.Fatalf("spawn session child: %v", err)
	}
	_, hasSessionEnvironmentReader := platformProcessTableReader().(environmentReader)
	switch runtime.GOOS {
	case "darwin":
		if hasSessionEnvironmentReader {
			t.Fatal("Darwin process-table reader must not scan KANDEV_SESSION_ID")
		}
	default:
		if !hasSessionEnvironmentReader {
			t.Fatal("Linux process-table reader must keep the KANDEV_SESSION_ID capability")
		}
		envReader := platformProcessTableReader().(environmentReader)
		matchesSession, err := envReader.HasSessionID(child.Process.Pid, sessionID)
		if err != nil || !matchesSession {
			t.Fatalf("session child env match = %v, %v", matchesSession, err)
		}
	}
	matchesOwner, err := platformProcessTableReader().(providerEnvironmentReader).
		HasProviderWorkloadID(child.Process.Pid, processManagerID)
	if runtime.GOOS == "darwin" {
		if !errors.Is(err, errProcessEnvironmentUnavailable) {
			t.Fatalf("Darwin provider identity error = %v, want unavailable", err)
		}
	} else if err != nil || !matchesOwner {
		t.Fatalf("provider identity match = %v, %v", matchesOwner, err)
	}
	childPGID, err := unix.Getpgid(child.Process.Pid)
	if err != nil || childPGID != child.Process.Pid {
		t.Fatalf("session child process group = %d, %v; want pid %d", childPGID, err, child.Process.Pid)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	})

	agentctlPGID, err := unix.Getpgid(os.Getpid())
	if err != nil {
		t.Fatalf("get agentctl process group: %v", err)
	}
	if _, err := ListTurnProcessGroups(0, agentctlPGID, turnStartedAt, processManagerID, nil); !errors.Is(err, errTurnProcessGroupInventoryUnavailable) {
		t.Fatalf("inventory without an agent or recorded snapshot returned %v, want unknown", err)
	}
}

func environmentWithSessionAndProviderID(sessionID, processManagerID string) []string {
	env := os.Environ()
	filtered := env[:0]
	for _, entry := range env {
		if !strings.HasPrefix(entry, kandevSessionIDEnvVar+"=") &&
			!strings.HasPrefix(entry, ProviderWorkloadEnvKey+"=") {
			filtered = append(filtered, entry)
		}
	}
	filtered = append(filtered, kandevSessionIDEnvVar+"="+sessionID)
	return append(filtered, ProviderWorkloadEnvKey+"="+processManagerID)
}

// turnStartBeforeSpawn leaves room for the error in start times rebuilt from
// process-table ticks, which can place a child spawned immediately after the
// turn start before it.
func turnStartBeforeSpawn() time.Time {
	return time.Now().Add(-100 * time.Millisecond)
}
