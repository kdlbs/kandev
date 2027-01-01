//go:build !unix

package main

import (
	"errors"
	"os/exec"
)

func startWakeupHoldCommand(string) (*exec.Cmd, error) {
	return nil, errors.New("process-group fixtures are unsupported on this platform")
}

func stopWakeupHoldCommand(*exec.Cmd) {}
