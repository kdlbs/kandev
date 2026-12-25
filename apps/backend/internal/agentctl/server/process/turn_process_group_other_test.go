//go:build !linux

package process

import "os/exec"

func setWorkloadProcessGroup(cmd *exec.Cmd) {
	setProcGroup(cmd)
}
