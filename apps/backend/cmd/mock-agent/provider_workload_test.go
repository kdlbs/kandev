package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProviderWorkloadWaitsForRelease(t *testing.T) {
	releaseFile := filepath.Join(t.TempDir(), "release")
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = os.WriteFile(releaseFile, nil, 0o600)
		<-done
	})
	go func() {
		waitForProviderWorkloadRelease(releaseFile)
		close(done)
	}()

	pidFile := releaseFile + ".pid"
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(pidFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("provider workload did not publish its PID")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(releaseFile + ".finished"); !os.IsNotExist(err) {
		t.Fatalf("workload finished before release: stat error = %v", err)
	}
	if err := os.WriteFile(releaseFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("provider workload did not exit after release")
	}
	if _, err := os.Stat(releaseFile + ".finished"); err != nil {
		t.Fatalf("provider workload completion marker: %v", err)
	}
}

func TestMockAgentSessionLoadFlags(t *testing.T) {
	t.Setenv("E2E_MOCK_AGENT_DISABLE_SESSION_LOAD", "")
	t.Setenv("E2E_MOCK_AGENT_LOAD_ONLY", "")
	if mockResumeCapability() == nil {
		t.Fatal("live sessions should support in-place resume by default")
	}
	t.Setenv("E2E_MOCK_AGENT_LOAD_ONLY", "true")
	if mockResumeCapability() != nil || !mockAgentLoadSessionEnabled() {
		t.Fatal("load-only profiles should advertise only session/load")
	}
	t.Setenv("E2E_MOCK_AGENT_LOAD_ONLY", "")
	t.Setenv("E2E_MOCK_AGENT_CONNECT_DURING_LOAD", "")
	if !mockAgentConnectDuringLoad() {
		t.Fatal("load-time connection should remain enabled by default")
	}
	t.Setenv("E2E_MOCK_AGENT_CONNECT_DURING_LOAD", "false")
	if mockAgentConnectDuringLoad() {
		t.Fatal("load-time connection should be disabled by the false flag")
	}
	t.Setenv("E2E_MOCK_AGENT_DISABLE_SESSION_LOAD", "true")
	if mockAgentLoadSessionEnabled() || mockResumeCapability() != nil {
		t.Fatal("the test flag should disable both restore methods")
	}
}
