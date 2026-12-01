//go:build !linux && !windows

package launcher

import "os/exec"

func startManagedCommand(cmd *exec.Cmd, _ string) (func() error, managedProcessTree, error) {
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return cmd.Wait, nil, nil
}
