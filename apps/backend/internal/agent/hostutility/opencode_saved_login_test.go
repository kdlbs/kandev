package hostutility

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/kandev/kandev/internal/common/logger"
)

const savedLoginMarker = "saved-login-secret-marker"

type openCodeSavedLoginSelection struct {
	family  managedruntime.OpenCodeFamily
	source  managedruntime.OpenCodeSource
	version string
}

func (s openCodeSavedLoginSelection) Get(context.Context, string, string) (managedruntime.Selection, bool, error) {
	packageName := managedruntime.OpenCodeV1Package
	if s.family == managedruntime.OpenCodeFamilyV2 {
		packageName = managedruntime.OpenCodeV2Package
	}
	return managedruntime.Selection{Package: packageName, Version: s.version}, true, nil
}

func (s openCodeSavedLoginSelection) GetOpenCodeSelection(context.Context) (managedruntime.OpenCodeSelection, bool, error) {
	packageName := managedruntime.OpenCodeV1Package
	if s.family == managedruntime.OpenCodeFamilyV2 {
		packageName = managedruntime.OpenCodeV2Package
	}
	return managedruntime.OpenCodeSelection{
		SchemaVersion: 1, Family: s.family, Source: s.source, Package: packageName,
		SelectedVersion: s.version, AppliedDefaultVersion: s.version, Revision: 1,
	}, true, nil
}

type savedLoginTestRunner struct {
	stdout    []byte
	stderr    []byte
	err       error
	exitCode  int
	truncated bool
	delay     time.Duration
	deadline  time.Time
	timedOut  bool
	calls     [][]string
	envs      []map[string]string
}

func (r *savedLoginTestRunner) Run(ctx context.Context, argv []string, env map[string]string, _ string) (copilotplugins.CommandResult, error) {
	r.calls = append(r.calls, slices.Clone(argv))
	r.envs = append(r.envs, cloneStringMap(env))
	r.deadline, _ = ctx.Deadline()
	if r.delay > 0 {
		timer := time.NewTimer(r.delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			r.timedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
			return copilotplugins.CommandResult{}, ctx.Err()
		case <-timer.C:
		}
	}
	return copilotplugins.CommandResult{
		Stdout: r.stdout, Stderr: r.stderr, ExitCode: r.exitCode, Truncated: r.truncated,
	}, r.err
}

func TestOpenCodeSavedLoginOverride(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	selection := openCodeSavedLoginSelection{
		family: managedruntime.OpenCodeFamilyV2, source: managedruntime.OpenCodeSourceManaged, version: "2.1.2",
	}
	manager, server := newProfileProbeTestManager(t, openCode, selection, func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
		_, _ = w.Write([]byte(`{"success":true,"models":[{"id":"opencode/test","name":"test"}]}`))
	})
	defer server.Close()
	core, observedLogs := observer.New(zap.DebugLevel)
	manager.log, _ = logger.NewFromZap(zap.New(core))
	runner := &savedLoginTestRunner{
		stdout: []byte(`[{"integrationID":"opencode","active":true,"email":"` + savedLoginMarker + `"}]`),
		stderr: []byte("runner diagnostic: " + savedLoginMarker),
	}
	manager.SetCopilotPluginRunner(runner)

	result, err := manager.ProbeProfileCapabilities(context.Background(), agents.OpenCodeACPAgentID, ProfileCapabilityRequest{
		Refresh: true,
		Context: ProfileProbeContext{
			Scope: "user-1:profile-opencode",
			Env: map[string]string{
				"OPENCODE_API_KEY": "profile-api-key-marker",
				"XDG_DATA_HOME":    "/profile/data",
			},
		},
	})
	if err != nil {
		t.Fatalf("ProbeProfileCapabilities: %v", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("saved-login runner calls = %d, want 1", len(runner.calls))
	}
	spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		t.Fatalf("OpenCode v2 runtime spec: %v", err)
	}
	baseCommand := spec.ACPCommand("2.1.2").Args()
	acpIndex := slices.Index(baseCommand, "acp")
	wantCommand := append(slices.Clone(baseCommand[:acpIndex]), "auth", "export", "--standalone")
	if !reflect.DeepEqual(runner.calls[0], wantCommand) {
		t.Fatalf("saved-login command = %#v, want %#v", runner.calls[0], wantCommand)
	}
	if runner.envs[0]["XDG_DATA_HOME"] != "/profile/data" {
		t.Fatalf("saved-login environment omitted profile store: %#v", runner.envs[0])
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(encoded), savedLoginMarker) || strings.Contains(string(encoded), "profile-api-key-marker") {
		t.Fatalf("probe result exposed a credential marker: %s", encoded)
	}
	if !strings.Contains(string(encoded), `"overridden_env_key":"OPENCODE_API_KEY"`) {
		t.Fatalf("probe result omitted the override field: %s", encoded)
	}
	logs, err := json.Marshal(observedLogs.All())
	if err != nil {
		t.Fatalf("marshal logs: %v", err)
	}
	if strings.Contains(string(logs), savedLoginMarker) || strings.Contains(string(logs), "profile-api-key-marker") {
		t.Fatalf("profile probe logs exposed a credential marker: %s", logs)
	}

	cached, err := manager.ProbeProfileCapabilities(context.Background(), agents.OpenCodeACPAgentID, ProfileCapabilityRequest{
		Context: ProfileProbeContext{
			Scope: "user-1:profile-opencode",
			Env: map[string]string{
				"OPENCODE_API_KEY": "profile-api-key-marker",
				"XDG_DATA_HOME":    "/profile/data",
			},
		},
	})
	if err != nil || cached.OverriddenEnvKey != "OPENCODE_API_KEY" || len(runner.calls) != 1 {
		t.Fatalf("cached result = %#v, runner calls %d, err %v", cached, len(runner.calls), err)
	}
	refreshed, err := manager.ProbeProfileCapabilities(context.Background(), agents.OpenCodeACPAgentID, ProfileCapabilityRequest{
		Refresh: true,
		Context: ProfileProbeContext{
			Scope: "user-1:profile-opencode",
			Env: map[string]string{
				"OPENCODE_API_KEY": "profile-api-key-marker",
				"XDG_DATA_HOME":    "/profile/data",
			},
		},
	})
	if err != nil || refreshed.OverriddenEnvKey != "OPENCODE_API_KEY" || len(runner.calls) != 2 {
		t.Fatalf("refreshed result = %#v, runner calls %d, err %v", refreshed, len(runner.calls), err)
	}
}

func TestOpenCodeSavedLoginOverrideRuntimeAndKeyEligibility(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	v1Spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV1)
	if err != nil {
		t.Fatal(err)
	}
	v2Spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name          string
		command       []string
		nativeVersion string
		key           string
		prefix        []string
		wantCall      bool
	}{
		{name: "managed v2 floor", command: v2Spec.ACPCommand("2.1.2").Args(), key: "secret", wantCall: true},
		{name: "managed newer v2", command: v2Spec.ACPCommand("2.8.0").Args(), key: "secret", wantCall: true},
		{name: "managed v2 with profile args", command: append(v2Spec.ACPCommand("2.1.2").Args(), "--model", "opencode/test"), key: "secret", wantCall: true},
		{name: "managed v1", command: v1Spec.ACPCommand("1.18.32").Args(), key: "secret"},
		{name: "old v2", command: v2Spec.ACPCommand("2.1.1").Args(), key: "secret"},
		{name: "managed prerelease", command: v2Spec.ACPCommand("2.2.0-beta.1").Args(), key: "secret"},
		{name: "unknown command", command: append([]string{"wrapper", "--"}, v2Spec.ACPCommand("2.2.0").Args()...), key: "secret"},
		{name: "missing key", command: v2Spec.ACPCommand("2.2.0").Args()},
		{name: "empty key", command: v2Spec.ACPCommand("2.2.0").Args(), key: "  "},
		{name: "command prefix", command: v2Spec.ACPCommand("2.2.0").Args(), key: "secret", prefix: []string{"sandbox", "--"}},
		{name: "native v2", command: v2Spec.NativeCommand().Args(), nativeVersion: "2.1.2", key: "secret", wantCall: true},
		{name: "native v2 with profile args", command: append(v2Spec.NativeCommand().Args(), "--model", "opencode/test"), nativeVersion: "2.1.2", key: "secret", wantCall: true},
		{name: "native v2 below floor", command: v2Spec.NativeCommand().Args(), nativeVersion: "2.1.1", key: "secret"},
		{name: "native v1", command: v2Spec.NativeCommand().Args(), nativeVersion: "1.18.32", key: "secret"},
		{name: "native prerelease", command: v2Spec.NativeCommand().Args(), nativeVersion: "2.2.0-beta.1", key: "secret"},
		{name: "native undetectable", command: v2Spec.NativeCommand().Args(), key: "secret"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if strings.HasPrefix(test.name, "native ") {
				if test.nativeVersion == "" {
					t.Setenv("PATH", t.TempDir())
				} else {
					writeOpenCodeNativeVersion(t, test.nativeVersion)
				}
			}
			runner := &savedLoginTestRunner{stdout: []byte(`[{"integrationID":"opencode-go","active":true}]`)}
			manager := &Manager{}
			manager.SetCopilotPluginRunner(runner)
			got := manager.openCodeSavedLoginOverride(context.Background(), test.command, ProfileProbeContext{
				Env: map[string]string{"OPENCODE_API_KEY": test.key}, CommandPrefix: test.prefix,
			}, nil, t.TempDir())
			wantOverride := ""
			if test.wantCall {
				wantOverride = "OPENCODE_API_KEY"
			}
			if got != wantOverride {
				t.Fatalf("override = %q, want call=%v result according to fixture", got, test.wantCall)
			}
			if called := len(runner.calls) == 1; called != test.wantCall {
				t.Fatalf("runner called = %v, want %v", called, test.wantCall)
			}
			if test.wantCall && !slices.Contains(runner.calls[0], "--standalone") {
				t.Fatalf("export command omitted --standalone: %#v", runner.calls[0])
			}
			if test.wantCall {
				acpIndex := slices.Index(test.command, "acp")
				wantCommand := append(slices.Clone(test.command[:acpIndex]), "auth", "export", "--standalone")
				if !reflect.DeepEqual(runner.calls[0], wantCommand) {
					t.Fatalf("export command = %#v, want %#v", runner.calls[0], wantCommand)
				}
			}
		})
	}
}

func TestOpenCodeSavedLoginOverrideUsesOneBudgetForDetectionAndExport(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	v2Spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		t.Fatal(err)
	}
	writeOpenCodeNativeVersionWithDelay(t, "2.1.2", 40*time.Millisecond)

	runner := &savedLoginTestRunner{
		stdout: []byte(`[{"integrationID":"opencode","active":true}]`),
		delay:  190 * time.Millisecond,
	}
	manager := &Manager{}
	manager.SetCopilotPluginRunner(runner)
	timeout := 200 * time.Millisecond
	startedAt := time.Now()
	got := manager.openCodeSavedLoginOverrideWithTimeout(context.Background(), v2Spec.NativeCommand().Args(), ProfileProbeContext{
		Env: map[string]string{"OPENCODE_API_KEY": "secret"},
	}, nil, t.TempDir(), timeout)

	if got != "" || len(runner.calls) != 1 || !runner.timedOut {
		t.Fatalf("override = %q, runner calls = %d, timed out = %v; want one shared deadline to expire", got, len(runner.calls), runner.timedOut)
	}
	if runner.deadline.IsZero() || runner.deadline.After(startedAt.Add(timeout+10*time.Millisecond)) {
		t.Fatalf("runner deadline = %v, want the original probe deadline near %v", runner.deadline, startedAt.Add(timeout))
	}
}

func TestOpenCodeSavedLoginOverrideIgnoresExportFailures(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		t.Fatal(err)
	}
	command := spec.ACPCommand("2.1.2").Args()
	for _, test := range []struct {
		name      string
		stdout    []byte
		stderr    []byte
		err       error
		exitCode  int
		truncated bool
	}{
		{name: "inactive", stdout: []byte(`[{"integrationID":"opencode","active":false}]`)},
		{name: "unrelated active login", stdout: []byte(`[{"integrationID":"other","active":true}]`)},
		{name: "empty export", stdout: []byte(`[]`)},
		{name: "malformed export", stdout: []byte("not json " + savedLoginMarker)},
		{name: "nonzero exit", stdout: []byte(`[{"integrationID":"opencode","active":true}]`), exitCode: 1},
		{name: "truncated output", stdout: []byte(`[{"integrationID":"opencode","active":true}]`), truncated: true},
		{name: "failed runner", stderr: []byte(savedLoginMarker), err: errors.New(savedLoginMarker)},
		{name: "timed out runner", stderr: []byte(savedLoginMarker), err: context.DeadlineExceeded},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &savedLoginTestRunner{
				stdout: test.stdout, stderr: test.stderr, err: test.err,
				exitCode: test.exitCode, truncated: test.truncated,
			}
			manager := &Manager{}
			manager.SetCopilotPluginRunner(runner)
			got := manager.openCodeSavedLoginOverride(context.Background(), command, ProfileProbeContext{
				Env: map[string]string{"OPENCODE_API_KEY": "profile-api-key-marker"},
			}, nil, t.TempDir())
			if got != "" || len(runner.calls) != 1 {
				t.Fatalf("override = %q, runner calls = %d, want no warning after one check", got, len(runner.calls))
			}
		})
	}
}

func TestOpenCodeSavedLoginOverrideFailureDoesNotChangeDiscovery(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	selection := openCodeSavedLoginSelection{
		family: managedruntime.OpenCodeFamilyV2, source: managedruntime.OpenCodeSourceManaged, version: "2.1.2",
	}
	manager, server := newProfileProbeTestManager(t, openCode, selection, func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
		_, _ = w.Write([]byte(`{"success":true,"models":[{"id":"opencode/test","name":"test"}]}`))
	})
	defer server.Close()
	manager.SetCopilotPluginRunner(&savedLoginTestRunner{
		stderr: []byte(savedLoginMarker), err: errors.New(savedLoginMarker),
	})
	result, err := manager.ProbeProfileCapabilities(context.Background(), agents.OpenCodeACPAgentID, ProfileCapabilityRequest{
		Refresh: true,
		Context: ProfileProbeContext{
			Scope: "user-1:profile-opencode",
			Env:   map[string]string{"OPENCODE_API_KEY": "profile-api-key-marker"},
		},
	})
	if err != nil {
		t.Fatalf("ProbeProfileCapabilities: %v", err)
	}
	if result.Capabilities.Status != StatusOK || len(result.Capabilities.Models) != 1 || result.OverriddenEnvKey != "" {
		t.Fatalf("failed saved-login check changed discovery: %#v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(encoded), savedLoginMarker) || strings.Contains(string(encoded), "profile-api-key-marker") {
		t.Fatalf("failed saved-login check exposed a credential marker: %s", encoded)
	}
}

func writeOpenCodeNativeVersion(t *testing.T, version string) {
	writeOpenCodeNativeVersionWithDelay(t, version, 0)
}

func writeOpenCodeNativeVersionWithDelay(t *testing.T, version string, delay time.Duration) {
	t.Helper()
	binDir := t.TempDir()
	content := fmt.Sprintf("#!/bin/sh\n/bin/sleep %.3f\nprintf '%s\\n'\n", delay.Seconds(), version)
	if err := os.WriteFile(filepath.Join(binDir, "opencode"), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
}
