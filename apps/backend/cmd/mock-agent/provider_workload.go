package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const providerWorkloadReleaseFileEnv = "E2E_MOCK_AGENT_PROVIDER_WORKLOAD_RELEASE_FILE"

func startProviderWorkload() error {
	releaseFile := strings.TrimSpace(os.Getenv(providerWorkloadReleaseFileEnv))
	if releaseFile == "" {
		return errors.New("release-file environment is not configured")
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate mock-agent executable: %w", err)
	}
	cmd := exec.Command(executable, "--provider-workload-worker", releaseFile)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start provider workload: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func waitForProviderWorkloadRelease(releaseFile string) {
	_ = os.MkdirAll(filepath.Dir(releaseFile), 0o700)
	_ = os.WriteFile(releaseFile+".pid", []byte(fmt.Sprint(os.Getpid())), 0o600)
	for {
		if _, err := os.Stat(releaseFile); err == nil {
			_ = os.WriteFile(releaseFile+".finished", []byte("done"), 0o600)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
