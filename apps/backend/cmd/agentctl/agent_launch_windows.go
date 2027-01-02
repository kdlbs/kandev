//go:build windows

package main

import (
	"fmt"
	"os"
)

// execProcess is unsupported: no execution target that uses the launcher runs Windows.
func execProcess(string, []string, []string) int {
	fmt.Fprintln(os.Stderr, "agent-launch is not supported on Windows")
	return 126
}
