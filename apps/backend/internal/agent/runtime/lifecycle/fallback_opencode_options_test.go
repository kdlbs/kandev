package lifecycle

import (
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	commonopencodeplugin "github.com/kdlbs/kandev/apps/backend/internal/common/opencodeplugin"
)

func TestFallbackOpenCodeCommandOptionsUsesSelectedVersionOnTransientProbeFailure(t *testing.T) {
	m := &Manager{logger: newTestLogger()}
	selected := agents.OpenCodeRuntimeResolution{
		Family:  managedruntime.OpenCodeFamilyV1,
		Source:  managedruntime.OpenCodeSourceNative,
		Version: "1.18.33",
	}
	options := agents.CommandOptions{ManagedRuntimeVersion: "1.18.33"}

	got, err := m.fallbackOpenCodeCommandOptions(
		errors.New("read native OpenCode version: exit status 1"), selected, options)
	if err != nil {
		t.Fatalf("fallback returned error: %v", err)
	}
	if got.NativeRuntimeVersion != "1.18.33" {
		t.Fatalf("NativeRuntimeVersion = %q, want the selected 1.18.33", got.NativeRuntimeVersion)
	}
	if got.NativeRuntimeVersionEvidence != "" {
		t.Fatalf("fallback reported observed evidence: %q", got.NativeRuntimeVersionEvidence)
	}
	if got.ManagedRuntimeVersion != "1.18.33" {
		t.Fatalf("fallback dropped the managed version: %+v", got)
	}
}

func TestFallbackOpenCodeCommandOptionsKeepsV2CommandWithoutPluginEvidence(t *testing.T) {
	m := &Manager{logger: newTestLogger()}
	selected := agents.OpenCodeRuntimeResolution{
		Family:  managedruntime.OpenCodeFamilyV2,
		Source:  managedruntime.OpenCodeSourceNative,
		Version: "2.4.2",
	}
	options := agents.CommandOptions{
		PreferNativeBinary:    true,
		ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
		ManagedRuntimeSource:  managedruntime.OpenCodeSourceNative,
		ManagedRuntimeVersion: "2.4.2",
	}

	got, err := m.fallbackOpenCodeCommandOptions(
		errors.New("read native OpenCode version: exit status 1"), selected, options)
	if err != nil {
		t.Fatalf("fallback returned error: %v", err)
	}
	openCode := agents.NewOpenCodeACP()
	if cmd := openCode.BuildCommand(got); cmd.IsEmpty() {
		t.Fatal("fallback did not keep the native ACP command buildable")
	}
	if got.NativeRuntimeVersionEvidence != "" {
		t.Fatalf("fallback reported observed evidence: %q", got.NativeRuntimeVersionEvidence)
	}
	plugin, reason := openCodePluginRuntimeFor(openCode, got, true)
	if plugin != nil {
		t.Fatalf("fallback activated plugin evidence: %+v", plugin)
	}
	if reason != commonopencodeplugin.ReasonRuntimeVersionMissing {
		t.Fatalf("fallback skip reason = %q, want missing version", reason)
	}
}

func TestFallbackOpenCodeCommandOptionsFailsClosedWithoutAUsableVersion(t *testing.T) {
	m := &Manager{logger: newTestLogger()}
	probeErr := errors.New("read native OpenCode version: exit status 1")
	selected := agents.OpenCodeRuntimeResolution{Version: "not-a-version"}

	if _, err := m.fallbackOpenCodeCommandOptions(probeErr, selected, agents.CommandOptions{}); err == nil {
		t.Fatal("fallback without a usable selected version must preserve the probe error")
	}
}
