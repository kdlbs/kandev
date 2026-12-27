//go:build unix

package main

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"
)

func startWakeupHoldCommand(command string) (*exec.Cmd, error) {
	fields := strings.Fields(command)
	if len(fields) != 2 || fields[0] != "sleep" {
		return nil, errors.New("unsupported wakeup hold command")
	}
	cmd := exec.Command(fields[0], fields[1])
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func stopWakeupHoldCommand(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil || cmd.ProcessState != nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = cmd.Wait()
}
