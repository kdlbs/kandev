package scriptengine

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func providerTestProcessExists(pid int) bool {
	output, err := exec.Command(
		"tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH",
	).Output()
	return err == nil && strings.Contains(string(output), `"`+strconv.Itoa(pid)+`"`)
}
