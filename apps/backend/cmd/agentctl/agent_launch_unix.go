//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// execProcess replaces the launcher, so the agent keeps its PID, process group,
// pipes and terminal.
func execProcess(path string, argv, env []string) int {
	err := syscall.Exec(path, argv, env)
	fmt.Fprintf(os.Stderr, "agent-launch: start failed: %v\n", err)
	return 126
}
