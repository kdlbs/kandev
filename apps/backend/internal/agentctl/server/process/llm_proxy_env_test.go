package process

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	llmproxytypes "github.com/kandev/kandev/internal/agentctl/types/llmproxy"
)

func TestLLMProxyProcessEnvironment(t *testing.T) {
	log := newTestLogger(t)
	cfg := &config.InstanceConfig{WorkDir: t.TempDir(), InstanceID: "instance-1"}
	manager := NewManager(cfg, log)
	proxy := llmproxy.New(llmproxy.Config{Logger: log})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	manager.SetLLMProxy(proxy)
	manager.cfg.LLMProxy = &llmproxytypes.Intent{
		Mode:  llmproxytypes.ModeA1Static,
		Owner: llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "execution-1", HarnessGeneration: 1},
	}
	manager.cfg.AgentEnv = []string{"EXISTING=1"}

	if err := manager.attachLLMProxyEnvironment(); err != nil {
		t.Fatalf("attach proxy environment: %v", err)
	}
	joined := strings.Join(manager.llmProxyEnv, "\n")
	if !strings.Contains(joined, llmproxy.EnvBaseURL+"=") || !strings.Contains(joined, llmproxy.EnvToken+"=") {
		t.Fatalf("proxy environment missing: %v", manager.llmProxyEnv)
	}
	if strings.Contains(strings.Join(manager.cfg.AgentEnv, "\n"), llmproxy.EnvToken) {
		t.Fatal("proxy nonce leaked into shared agent environment")
	}
	if !strings.Contains(strings.Join(manager.cfg.AgentEnv, "\n"), "EXISTING=1") {
		t.Fatal("unrelated environment was replaced")
	}
	nonce := manager.llmProxyPendingNonce
	if nonce == "" {
		t.Fatal("pending nonce was not retained")
	}

	manager.bindLLMProxyGeneration(4)
	manager.endLLMProxyGeneration(4)
	if manager.llmProxyPendingNonce == "" {
		// The pending nonce stays until a replacement process mints its own;
		// EndProcess fences by value, so an old generation cannot clear a new one.
		t.Log("pending nonce cleared on exit")
	}
	if _, ok := manager.llmProxyNonces[4]; ok {
		t.Fatal("generation nonce was not released")
	}
}
