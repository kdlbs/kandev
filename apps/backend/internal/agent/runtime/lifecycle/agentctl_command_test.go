package lifecycle

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

type scriptedCommandClient struct {
	mu          sync.Mutex
	startReq    agentctl.StartProcessRequest
	output      []string
	getCalls    int
	stops       []string
	startErr    error
	processInfo func(req agentctl.StartProcessRequest) *agentctl.ProcessInfo
}

func (c *scriptedCommandClient) StartProcess(_ context.Context, req agentctl.StartProcessRequest) (*agentctl.ProcessInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startReq = req
	if c.startErr != nil {
		return nil, c.startErr
	}
	if c.processInfo != nil {
		return c.processInfo(req), nil
	}
	return &agentctl.ProcessInfo{ID: "proc-1", Status: agentctltypes.ProcessStatusRunning}, nil
}

func (c *scriptedCommandClient) GetProcess(_ context.Context, _ string, _ bool) (*agentctl.ProcessInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.getCalls++
	output := c.output
	if c.getCalls > len(c.output) {
		output = []string{""}
	}
	chunks := make([]agentctl.ProcessOutputChunk, 0, len(output))
	for _, chunk := range output {
		chunks = append(chunks, agentctl.ProcessOutputChunk{Data: chunk})
	}
	return &agentctl.ProcessInfo{
		ID: "proc-1", Status: agentctltypes.ProcessStatusRunning, Output: chunks,
	}, nil
}

func (c *scriptedCommandClient) StopProcess(_ context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stops = append(c.stops, id)
	return nil
}

func (c *scriptedCommandClient) stopCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.stops)
}

func TestAgentctlCommandExitStatusOutputAndEnvironment(t *testing.T) {
	client := &scriptedCommandClient{output: []string{"tool-ready\nsecret\n", "__kandev_exit=0\n"}}
	output, err := runAgentctlCommand(context.Background(), agentctlCommandRequest{
		Client:    client,
		SessionID: "session-1",
		Command:   `printf 'tool-ready\n'; printf '%s' "$KANDEV_CHECK_TOKEN"`,
		Env:       map[string]string{"KANDEV_CHECK_TOKEN": "env-secret-value"},
		Timeout:   time.Second,
	})
	if err != nil {
		t.Fatalf("runAgentctlCommand success: %v", err)
	}
	if got, want := string(output), "tool-ready\nsecret"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if client.startReq.Env["KANDEV_CHECK_TOKEN"] != "env-secret-value" {
		t.Fatalf("env = %#v, want secret value passed in process env", client.startReq.Env)
	}
	if strings.Contains(client.startReq.Command, "env-secret-value") {
		t.Fatalf("command line leaked environment value: %q", client.startReq.Command)
	}
	if client.stopCount() != 1 {
		t.Fatalf("stop calls = %d, want 1", client.stopCount())
	}
}

func TestAgentctlCommandFailurePreservesExitStatusAndOutput(t *testing.T) {
	client := &scriptedCommandClient{output: []string{"__kandev_exit=0\n"}}
	client.output = []string{"check failed\n", "__kandev_exit=7\n"}
	output, err := runAgentctlCommand(context.Background(), agentctlCommandRequest{
		Client: client, SessionID: "session-1",
		Command: "exit 7", Timeout: time.Second,
	})
	if err == nil {
		t.Fatal("expected command failure")
	}
	var processErr *agentctlProcessError
	if !errors.As(err, &processErr) || processErr.exitCode == nil || *processErr.exitCode != 7 {
		t.Fatalf("error = %v, want exit code 7", err)
	}
	if string(output) != "check failed" {
		t.Fatalf("output = %q, want check failed", output)
	}
	if client.stopCount() != 1 {
		t.Fatalf("stop calls = %d, want 1", client.stopCount())
	}
}

func TestAgentctlCommandTimeoutReturnsPartialOutputAndStopsProcess(t *testing.T) {
	client := &scriptedCommandClient{
		processInfo: func(agentctl.StartProcessRequest) *agentctl.ProcessInfo {
			return &agentctl.ProcessInfo{
				ID: "proc-1", Status: agentctltypes.ProcessStatusRunning,
				Output: []agentctl.ProcessOutputChunk{{Data: "partial"}},
			}
		},
	}
	output, err := runAgentctlCommand(context.Background(), agentctlCommandRequest{
		Client: client, SessionID: "session-1",
		Command: "sleep 5", Timeout: 30 * time.Millisecond,
	})
	if !errors.Is(err, errAgentctlCommandTimedOut) {
		t.Fatalf("error = %v, want timeout", err)
	}
	if string(output) != "partial" {
		t.Fatalf("output = %q, want partial", output)
	}
	if client.stopCount() != 1 {
		t.Fatalf("stop calls = %d, want 1", client.stopCount())
	}
}

func TestAgentctlCommandCancellationStopsOwnedProcess(t *testing.T) {
	client := &scriptedCommandClient{output: []string{"partial"}}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	_, err := runAgentctlCommand(ctx, agentctlCommandRequest{
		Client: client, SessionID: "session-1",
		Command: "sleep 5", Timeout: time.Second,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want canceled", err)
	}
	if client.stopCount() != 1 {
		t.Fatalf("stop calls = %d, want 1", client.stopCount())
	}
}

func TestAgentctlCommandStartFailureDoesNotCountAsStop(t *testing.T) {
	client := &scriptedCommandClient{startErr: errors.New("start failed")}
	if _, err := runAgentctlCommand(context.Background(), agentctlCommandRequest{
		Client: client, SessionID: "session-1", Command: "true", Timeout: time.Second,
	}); err == nil {
		t.Fatal("expected start error")
	}
	if client.stopCount() != 0 {
		t.Fatalf("stop calls = %d, want 0 for failed start", client.stopCount())
	}
}
