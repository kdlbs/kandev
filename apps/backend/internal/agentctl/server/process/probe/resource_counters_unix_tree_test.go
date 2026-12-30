//go:build linux || darwin

package probe

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceTreeSeparatesToolGroupsAndDetachedJobs(t *testing.T) {
	const owner = "resource-tree-test-owner"
	t.Setenv("KANDEV_SESSION_ID", "shared-session")
	t.Setenv(ProviderWorkloadEnvKey, "")
	spawn := func(env ...string) int {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(executable, "-test.run=^TestResourceTreeChildProcess$")
		cmd.Env = append(os.Environ(), "KANDEV_RESOURCE_TEST_CHILD=1")
		cmd.Env = append(cmd.Env, env...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
		return cmd.Process.Pid
	}
	root := spawn()
	tagged := spawn(ProviderWorkloadEnvKey + "=" + owner)
	// A user terminal shares the session ID but not the agent marker.
	stranger := spawn()
	time.Sleep(resourceInventoryMaxAge) // Let both platform caches expire after spawning.

	matched, matchErr := platformResourceReader().HasProviderWorkloadID(tagged, owner)
	if matchErr != nil || !matched {
		t.Fatalf("owner marker proof: matched=%v err=%v", matched, matchErr)
	}
	foreign := map[int]int64{}
	snapshot, err := ReadResourceTree(ResourceTreeRequest{RootPID: root, OwnerID: owner, Foreign: foreign})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Partial {
		t.Error("a fully measured tree must not be partial")
	}
	overhead := map[int]bool{}
	for _, entry := range snapshot.Processes {
		overhead[entry.PID] = entry.Overhead
		if entry.CPUSeconds == nil || entry.ResidentBytes == nil || *entry.ResidentBytes == 0 {
			t.Errorf("owned process %d must expose CPU and resident memory", entry.PID)
		}
	}
	if got, ok := overhead[root]; !ok || !got {
		t.Errorf("root must be owned overhead: %v", overhead)
	}
	if got, ok := overhead[tagged]; !ok || got {
		t.Errorf("detached tagged job must be owned workload: %v", overhead)
	}
	if _, ok := overhead[stranger]; ok {
		t.Errorf("a user terminal was adopted: %v", overhead)
	}
	if _, ok := foreign[stranger]; !ok {
		t.Error("foreign process was not cached")
	}
}

func TestResourceTreeChildProcess(t *testing.T) {
	if os.Getenv("KANDEV_RESOURCE_TEST_CHILD") != "1" {
		return
	}
	time.Sleep(30 * time.Second)
}
