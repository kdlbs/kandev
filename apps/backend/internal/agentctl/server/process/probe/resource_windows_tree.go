package probe

import "strings"

// Windows retains the original parent PID after exit. A newer process
// holding that PID cannot be the parent, even within the same session.
func clearRecycledParents(table []processInfo) {
	births := make(map[int]int64, len(table))
	for _, p := range table {
		births[p.PID] = p.StartTimeDatum
	}
	for i, p := range table {
		if births[p.PPID] > p.StartTimeDatum || p.PID == p.PPID {
			table[i].PPID = 0
		}
	}
}

// Only follow known launch and adapter edges from the root. A shell or
// compiler starts a workload boundary, including any runtimes below it.
func markWindowsAgentChain(owned map[int]processInfo, root int, overhead map[int]struct{}) {
	children := make(map[int][]int)
	for pid, p := range owned {
		children[p.PPID] = append(children[p.PPID], pid)
	}
	pending := []int{root}
	for len(pending) > 0 {
		parent := pending[0]
		pending = pending[1:]
		for _, pid := range children[parent] {
			if _, seen := overhead[pid]; seen {
				continue
			}
			if !windowsAgentChild(owned[parent].Name, owned[pid].Name) {
				continue
			}
			overhead[pid] = struct{}{}
			pending = append(pending, pid)
		}
	}
}

func windowsAgentChild(parent, child string) bool {
	switch strings.ToLower(child) {
	case "codex.exe", "codex-acp.exe", "claude.exe", "claude-agent-acp.exe", "codex-code-mode-host.exe", "conhost.exe":
		return true
	case "node.exe", "bun.exe":
		switch strings.ToLower(parent) {
		case "cmd.exe", "node.exe", "bun.exe", "powershell.exe", "pwsh.exe":
			return true
		}
	}
	return false
}
