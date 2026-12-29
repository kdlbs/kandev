//go:build windows

package probe

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceTreeWindowsChild(t *testing.T) {
	const session = "probe-test-session"
	cmd := exec.Command("cmd.exe", "/d", "/q")
	cmd.Env = append(os.Environ(), kandevSessionIDEnvVar+"="+session)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = input.Close(); _ = cmd.Wait() })
	pid := cmd.Process.Pid
	r := windowsResourceReader{}
	table, err := r.ReadProcessTable()
	if err != nil {
		t.Fatal(err)
	}
	inventory := indexResourceProcesses(table)
	child := inventory.processes[pid]
	if child.PPID != os.Getpid() {
		t.Fatalf("unexpected parent %d", child.PPID)
	}
	args, err := r.ReadCommandLine(pid)
	if err != nil || len(args) != 3 || args[2] != "/q" {
		t.Fatalf("command match failed: %v", err)
	}
	tree := map[int]processInfo{os.Getpid(): inventory.processes[os.Getpid()], pid: child}
	req := ResourceTreeRequest{RootPID: os.Getpid()}
	if _, hidden := agentOverhead(r, tree, req)[pid]; hidden {
		t.Fatal("ordinary tool counted as agent overhead")
	}
	req.MCPCommands = []MCPCommand{{Command: args[0], Args: args[1:]}}
	if _, hidden := agentOverhead(r, tree, req)[pid]; !hidden {
		t.Fatal("configured MCP command counted as workload")
	}
	// Restrict detached checks to the fixture child.
	child.PPID = 0
	inventory = indexResourceProcesses([]processInfo{child})
	owned := map[int]processInfo{}
	inventory.addDetached(r, owned, child.StartTimeDatum, session+"-other", nil, 0)
	if len(owned) != 0 {
		t.Fatal("adopted mismatched session")
	}
	inventory.addDetached(r, owned, child.StartTimeDatum, session, nil, 0)
	if len(owned) != 1 {
		t.Fatal("missing tagged child")
	}
	child.StartTimeDatum++
	stale, err := r.readCounters(map[int]processInfo{pid: child}, time.Now())
	if err != nil || len(stale) != 0 {
		t.Fatal("accepted recycled PID")
	}
}
