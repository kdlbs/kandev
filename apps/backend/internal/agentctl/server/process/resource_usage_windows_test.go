//go:build windows

package process

import (
	"os"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestResourceTreeWindowsManager(t *testing.T) {
	m := &Manager{}
	pid := os.Getpid()
	m.recordAgentProcessIdentity(pid)
	if m.AgentProcessIdentity() != nil {
		t.Fatal("Windows PID exposed as process group")
	}
	tree, err := m.ReadResourceTree(streams.ResourceCountersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.MemoryBasis != "working_set" {
		t.Fatalf("basis = %q", tree.MemoryBasis)
	}
	m.clearAgentProcessIdentity(pid)
	if _, err := m.ReadResourceTree(streams.ResourceCountersRequest{}); err == nil {
		t.Fatal("sampled cleared agent")
	}
}
