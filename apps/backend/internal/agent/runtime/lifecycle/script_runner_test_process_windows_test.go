package lifecycle

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func killRunnerTestGroup(pid int) {
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}

func runnerTestGroupStopped(pid int) bool {
	output, err := exec.Command(
		"tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH",
	).Output()
	return err == nil && !strings.Contains(string(output), `"`+strconv.Itoa(pid)+`"`)
}
