//go:build linux

package probe

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceTreeSeparatesToolGroupsAndDetachedJobs(t *testing.T) {
	const session = "resource-tree-test-session"
	spawn := func(env ...string) int {
		cmd := exec.Command("sleep", "30")
		cmd.Env = append(os.Environ(), env...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
		return cmd.Process.Pid
	}
	root := spawn()
	tagged := spawn("KANDEV_SESSION_ID=" + session)
	stranger := spawn("KANDEV_SESSION_ID=someone-else")
	sharedResourceInventory.sampledAt = sharedResourceInventory.sampledAt.Add(-resourceInventoryMaxAge)

	foreign := map[int]int64{}
	snapshot, err := ReadResourceTree(ResourceTreeRequest{RootPID: root, SessionID: session, Foreign: foreign})
	if err != nil {
		t.Fatal(err)
	}
	overhead := map[int]bool{}
	for _, entry := range snapshot.Processes {
		overhead[entry.PID] = entry.Overhead
	}
	if got, ok := overhead[root]; !ok || !got {
		t.Errorf("root must be owned overhead: %v", overhead)
	}
	if got, ok := overhead[tagged]; !ok || got {
		t.Errorf("detached tagged job must be owned workload: %v", overhead)
	}
	if _, ok := overhead[stranger]; ok {
		t.Errorf("another session's process was adopted: %v", overhead)
	}
	if _, ok := foreign[stranger]; !ok {
		t.Error("foreign process was not cached")
	}
}
