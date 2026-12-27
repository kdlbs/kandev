package acpdbg

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// @covers AC-AGENTS-GROK-003.1
func TestMCPProbeGrokObservesToolsList(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runner, err := NewRunner(ctx, filepath.Join(t.TempDir(), "probe.jsonl"), RunConfig{
		AgentID: "grok-acp",
		Command: []string{executable, "-test.run=^TestMCPProbeGrokPeer$"},
		Env:     append(os.Environ(), "KANDEV_TEST_MCP_GROK_PEER=1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { runner.Close("test complete") })
	got, err := MCPProbe(ctx, runner)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Delivered || !got.MCPHTTP || got.MCPSSE || !got.Sentinel.InitializeObserved ||
		!got.Sentinel.ToolsListObserved || got.Sentinel.ToolCount != 1 || got.Sentinel.ToolCallObserved {
		t.Fatalf("unexpected probe result: %+v", got)
	}
}

func TestMCPProbeGrokPeer(t *testing.T) {
	if os.Getenv("KANDEV_TEST_MCP_GROK_PEER") != "1" {
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		os.Exit(1)
	}
	fmt.Println(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"mcpCapabilities":{"http":true,"sse":false}}}}`)
	if !scanner.Scan() || !observeGrokSentinel(scanner.Bytes()) {
		os.Exit(1)
	}
	fmt.Println(`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"grok-session"}}`)
	for scanner.Scan() {
	}
	os.Exit(0)
}

func observeGrokSentinel(frame []byte) bool {
	var request struct {
		Method string
		Params struct {
			MCPServers []struct {
				URL     string
				Headers []json.RawMessage
			}
		}
	}
	if json.Unmarshal(frame, &request) != nil || request.Method != "session/new" || len(request.Params.MCPServers) != 1 {
		return false
	}
	server := request.Params.MCPServers[0]
	if server.Headers == nil || len(server.Headers) != 0 {
		return false
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	for _, method := range []string{"initialize", "tools/list"} {
		body := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{}}`)
		resp, err := client.Post(server.URL, "application/json", body)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return false
		}
	}
	return true
}
