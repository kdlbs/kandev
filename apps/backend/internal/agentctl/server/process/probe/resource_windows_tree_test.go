package probe

import "testing"

func TestResourceTreeWindowsParentReuseAndOverhead(t *testing.T) {
	table := []processInfo{
		{PID: 1, Name: "codex.exe", StartTimeDatum: 1},
		{PID: 2, PPID: 1, Name: "codex-code-mode-host.exe", StartTimeDatum: 2},
		{PID: 3, PPID: 1, Name: "pwsh.exe", StartTimeDatum: 4},
		{PID: 4, PPID: 3, Name: "node.exe", StartTimeDatum: 5},
		{PID: 5, PPID: 3, Name: "old.exe", StartTimeDatum: 3},
		{PID: 6, PPID: 5, Name: "child.exe", StartTimeDatum: 6},
	}
	clearRecycledParents(table)
	owned := indexResourceProcesses(table).owned(1, 1, nil)
	if len(owned) != 4 || owned[5].PID != 0 || owned[6].PID != 0 {
		t.Fatal("followed recycled parent")
	}
	overhead := map[int]struct{}{1: {}}
	markWindowsAgentChain(owned, 1, overhead)
	if _, ok := overhead[2]; !ok || len(overhead) != 2 {
		t.Fatalf("unexpected overhead %v", overhead)
	}
}
