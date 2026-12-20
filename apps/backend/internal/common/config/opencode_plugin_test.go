package config

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAgentctlStartupConfigOmitsRetiredOpenCodePluginFlag(t *testing.T) {
	cfg := &Config{Agentctl: AgentctlConfig{
		IdleTimeout:               time.Minute,
		IdleReaperInterval:        time.Minute,
		NotificationQueueCapacity: 1024,
	}}
	startup := cfg.ManagedAgentctlStartupConfig()
	encoded, err := EncodeAgentctlStartupConfig(startup)
	if err != nil {
		t.Fatalf("EncodeAgentctlStartupConfig: %v", err)
	}
	if strings.Contains(encoded, "opencodePluginEnabled") {
		t.Fatalf("startup configuration still carries the retired plugin flag: %s", encoded)
	}
	decoded, err := DecodeAgentctlStartupConfig(encoded)
	if err != nil {
		t.Fatalf("DecodeAgentctlStartupConfig: %v", err)
	}
	if !decoded.Configured {
		t.Fatal("startup configuration did not survive the child-process encoding round trip")
	}
	var legacy AgentctlStartupConfig
	if err := json.Unmarshal([]byte(`{"configured":true,"opencodePluginEnabled":true}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if !legacy.Configured {
		t.Fatal("a legacy payload that includes the retired flag must still decode")
	}
}
