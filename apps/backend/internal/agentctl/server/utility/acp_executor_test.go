package utility

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"go.uber.org/zap"
)

func ptr[T any](v T) *T { return &v }

// A probe that outlives its deadline is killed by cleanup, so the ACP client
// reports the dead pipe rather than the deadline. Reporting that verbatim sends
// readers after a crashed agent that never crashed.
func TestDescribeACPFailureNamesTheContextCause(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := describeACPFailure(ctx, "initialize", errors.New("peer disconnected before response"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want it to wrap context.Canceled", err)
	}
	if strings.Contains(err.Error(), "peer disconnected") {
		t.Fatalf("err = %q, want the context cause instead of the wire symptom", err)
	}
}

// The deadline is the case the change exists for: the probe timeout kills the
// child, the SDK reports the dead pipe, and the timeout has to win over it.
func TestDescribeACPFailureNamesTheDeadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	<-ctx.Done()

	err := describeACPFailure(ctx, "initialize", errors.New("peer disconnected before response"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want it to wrap context.DeadlineExceeded", err)
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %q, want it to say the phase timed out", err)
	}
}

func TestDescribeACPFailureKeepsGenuineErrors(t *testing.T) {
	t.Parallel()

	inner := errors.New("peer disconnected before response")
	err := describeACPFailure(context.Background(), "initialize", inner)
	if !errors.Is(err, inner) {
		t.Fatalf("err = %v, want the original failure preserved", err)
	}
	if strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %q, must not claim a timeout while the context is live", err)
	}
}

func TestStderrBufferTailKeepsTheEnd(t *testing.T) {
	t.Parallel()

	var buf stderrBuffer
	if _, err := buf.Write([]byte(strings.Repeat("a", stderrTailLimit))); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := buf.Write([]byte("\nnpm error code ECONNREFUSED")); err != nil {
		t.Fatalf("write: %v", err)
	}

	tail := buf.tail()
	if len(tail) > stderrTailLimit {
		t.Fatalf("tail is %d bytes, want at most %d", len(tail), stderrTailLimit)
	}
	if !strings.HasSuffix(tail, "npm error code ECONNREFUSED") {
		t.Fatalf("tail = %q, want the final line kept", tail)
	}
}

// Retention is bounded on write, not on read, so a chatty child cannot hold
// everything it ever printed in memory until something asks for the tail.
func TestStderrBufferBoundsRetentionOnWrite(t *testing.T) {
	t.Parallel()

	var buf stderrBuffer
	chunk := []byte(strings.Repeat("b", 1024))
	for range 64 {
		if n, err := buf.Write(chunk); err != nil || n != len(chunk) {
			t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len(chunk))
		}
	}

	if got := buf.buf.Len(); got > stderrTailLimit {
		t.Fatalf("retained %d bytes after 64 KiB of writes, want at most %d", got, stderrTailLimit)
	}
}

// os/exec writes into this buffer from its stderr-copying goroutine while the
// tail is read during teardown. Exercising both at once means the race detector
// asserts the synchronisation rather than it being assumed.
func TestStderrBufferSurvivesConcurrentUse(t *testing.T) {
	t.Parallel()

	var buf stderrBuffer
	written := make(chan struct{})
	go func() {
		defer close(written)
		for range 200 {
			_, _ = buf.Write([]byte("npm error code ECONNREFUSED\n"))
		}
	}()
	for range 200 {
		_ = buf.tail()
		_, _ = buf.probeTails()
	}
	<-written

	if buf.tail() == "" {
		t.Fatal("tail is empty after concurrent writes")
	}
}

// @covers AC-AGENTS-MANAGED-RUNTIME-RECOVERY-001.6
func TestProbeClassifiesTrustedManagedRuntimeETarget(t *testing.T) {
	if runtime.GOOS == windowsGOOS {
		t.Skip("test uses a POSIX npx fixture")
	}

	binDir := t.TempDir()
	npxPath := filepath.Join(binDir, "npx")
	fixture := "#!/bin/sh\n" +
		"printf '%s' \"$4\" > \"$NPM_PREFIX_FILE\"\n" +
		"printf '%s\\n' 'npm error code ETARGET' " +
		"'npm error notarget No matching version found for @scope/managed-acp@1.2.3.' >&2\n" +
		"exit 1\n"
	if err := os.WriteFile(npxPath, []byte(fixture), 0o755); err != nil {
		t.Fatalf("write npx fixture: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	workDir := t.TempDir()
	prefixFile := filepath.Join(t.TempDir(), "npm-prefix")

	executor := NewACPInferenceExecutor(zap.NewNop())
	response, err := executor.Probe(context.Background(), &ProbeRequest{
		AgentID: "managed-acp",
		InferenceConfig: &InferenceConfigDTO{
			Command: []string{"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime", "@scope/managed-acp@1.2.3"},
			WorkDir: workDir,
			Env:     map[string]string{"HOME": home, "NPM_PREFIX_FILE": prefixFile},
		},
	})
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if response.FailureCode != ProbeFailureManagedRuntimeNPMResolution {
		t.Fatalf("failure code = %q, want %q", response.FailureCode, ProbeFailureManagedRuntimeNPMResolution)
	}
	if strings.Contains(response.Error, "@scope/managed-acp") || strings.Contains(response.Error, "npm error") {
		t.Fatalf("probe error exposed subprocess diagnostics: %q", response.Error)
	}
	actualPrefixBytes, err := os.ReadFile(prefixFile)
	if err != nil {
		t.Fatalf("read probe npm prefix: %v", err)
	}
	actualPrefix := string(actualPrefixBytes)
	if !filepath.IsAbs(actualPrefix) || !strings.HasPrefix(filepath.Clean(actualPrefix), filepath.Clean(os.TempDir())+string(filepath.Separator)) {
		t.Fatalf("probe npm prefix = %q, want absolute path under %q", actualPrefix, os.TempDir())
	}
	if info, err := os.Stat(actualPrefix); err != nil || !info.IsDir() {
		t.Fatalf("probe did not prepare managed npm prefix: info=%v err=%v", info, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".kandev", "managed-npm-runtime")); !os.IsNotExist(err) {
		t.Fatalf("probe created managed npm prefix under agent home, stat error = %v", err)
	}
}

func TestManagedRuntimeProbeFailureCodeRejectsUntrustedEvidence(t *testing.T) {
	matching := "npm error code ETARGET\nnpm error notarget No matching version found for managed-acp@1.2.3."
	tests := []struct {
		name    string
		command []string
		stderr  string
	}{
		{
			name:    "unversioned package",
			command: []string{"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime", "managed-acp"},
			stderr:  matching,
		},
		{
			name:    "online command",
			command: []string{"npx", "--yes", "--prefer-online", "--prefix", "~/.kandev/managed-npm-runtime", "managed-acp@1.2.3"},
			stderr:  matching,
		},
		{
			name:    "different package",
			command: []string{"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime", "managed-acp@1.2.3"},
			stderr:  "npm error code ETARGET\nnpm error notarget No matching version found for dependency@9.9.9.",
		},
		{
			name:    "different npm error",
			command: []string{"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime", "managed-acp@1.2.3"},
			stderr:  "npm error code ECONNREFUSED",
		},
		{
			name:    "missing isolated prefix",
			command: []string{"npx", "--yes", "--prefer-offline", "managed-acp@1.2.3"},
			stderr:  matching,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := managedRuntimeProbeFailureCode(test.command, test.stderr); got != "" {
				t.Fatalf("failure code = %q, want empty", got)
			}
		})
	}
}

func TestManagedRuntimeProbeClassifiesReleaseAgePolicyFailure(t *testing.T) {
	command := []string{
		"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime",
		"@agentclientprotocol/claude-agent-acp@0.81.0",
	}
	stderr := "npm error code ETARGET\n" +
		"npm error notarget No matching version found for @agentclientprotocol/claude-agent-acp@0.81.0 with a date before 9/22/2026, 12:28:47 PM."
	if got, want := managedRuntimeProbeFailureCode(command, stderr), ProbeFailureCode("managed_runtime_npm_policy"); got != want {
		t.Fatalf("failure code = %q, want %q", got, want)
	}
}

func TestProbeConfigOptions_PreservesDescriptions(t *testing.T) {
	t.Parallel()

	options := acp.SessionConfigSelectOptionsUngrouped{{
		Value:       "high",
		Name:        "High",
		Description: ptr("More thorough reasoning."),
	}}

	converted := probeConfigOptions([]acp.SessionConfigOption{{
		Select: &acp.SessionConfigOptionSelect{
			Type:         "select",
			Id:           "reasoning_effort",
			Name:         "Reasoning effort",
			Description:  ptr("Controls reasoning depth."),
			CurrentValue: "high",
			Options:      acp.SessionConfigSelectOptions{Ungrouped: &options},
		},
	}})

	raw, err := json.Marshal(converted)
	if err != nil {
		t.Fatalf("marshal config options: %v", err)
	}
	var payload []map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal config options: %v", err)
	}
	if got := payload[0]["description"]; got != "Controls reasoning depth." {
		t.Errorf("option description = %#v, want %q", got, "Controls reasoning depth.")
	}
	values := payload[0]["options"].([]any)
	if got := values[0].(map[string]any)["description"]; got != "More thorough reasoning." {
		t.Errorf("value description = %#v, want %q", got, "More thorough reasoning.")
	}
}

func TestApplySessionCompatibility_PreservesDescriptions(t *testing.T) {
	t.Parallel()

	out := &ProbeResponse{ConfigOptions: []ProbeConfigOption{{
		Type:         "select",
		ID:           "reasoning_effort",
		Name:         "Reasoning effort",
		Description:  "Controls reasoning depth.",
		CurrentValue: "high",
		Options: []ProbeConfigOptionChoice{{
			Value:       "high",
			Name:        "High",
			Description: "More thorough reasoning.",
		}},
	}}}

	applySessionCompatibility(out, "mock-agent")

	if got := out.ConfigOptions[0].Description; got != "Controls reasoning depth." {
		t.Errorf("option description = %q, want provider description", got)
	}
	if got := out.ConfigOptions[0].Options[0].Description; got != "More thorough reasoning." {
		t.Errorf("value description = %q, want provider description", got)
	}
}

func TestResolveProbeCommand_AllowsEveryListedBinary(t *testing.T) {
	t.Parallel()

	for _, name := range slices.Sorted(maps.Keys(allowedProbeCommands)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := resolveProbeCommand(name); got != name {
				t.Fatalf("resolveProbeCommand(%q) = %q, want %q", name, got, name)
			}
			path := filepath.Join("/usr/local/bin", name)
			if got := resolveProbeCommand(path); got != name {
				t.Fatalf("resolveProbeCommand(%q) = %q, want %q", path, got, name)
			}
		})
	}
}

func TestResolveProbeCommand_RejectsUnknown(t *testing.T) {
	t.Parallel()
	if got := resolveProbeCommand("claude"); got != "" {
		t.Fatalf("resolveProbeCommand(claude) = %q, want empty", got)
	}
}

// The mock agent is the one allow-listed command launched from an absolute
// path, so on Windows it reaches this lookup as "mock-agent.exe". The coverage
// above builds Unix-style paths, whose base name never carries an executable
// suffix, which is why the gap passed on every runner including Windows.
func TestResolveProbeCommand_ExecutableSuffix(t *testing.T) {
	t.Parallel()

	const name = "mock-agent"
	dir := t.TempDir()

	for _, tc := range []struct {
		file        string
		wantWindows string
	}{
		{file: name + ".exe", wantWindows: name},
		{file: name + ".EXE", wantWindows: name},
		{file: name + ".cmd", wantWindows: ""},
		{file: name + ".txt", wantWindows: ""},
		{file: name + ".exe.txt", wantWindows: ""},
	} {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(dir, tc.file)
			got := resolveProbeCommand(path)

			// Only Windows trims, and only ".exe" — any other suffix, and any
			// suffix at all on Unix, leaves the name unmatched.
			want := ""
			if runtime.GOOS == windowsGOOS {
				want = tc.wantWindows
			}
			if got != want {
				t.Fatalf("resolveProbeCommand(%q) = %q, want %q", path, got, want)
			}
		})
	}
}

// TestIsOpenCodeACPCommand verifies that the fallback only applies to
// OpenCode's ACP transport command.
func TestIsOpenCodeACPCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		command []string
		want    bool
	}{
		{name: "opencode acp", command: []string{openCodeCommand, openCodeACPSubcommand}, want: true},
		{name: "path opencode acp", command: []string{filepath.Join("/usr/local/bin", openCodeCommand), openCodeACPSubcommand}, want: true},
		{name: "opencode non acp", command: []string{openCodeCommand, "run"}, want: false},
		{name: "too short", command: []string{openCodeCommand}, want: false},
		{name: "other acp", command: []string{"claude", openCodeACPSubcommand}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := isOpenCodeACPCommand(tt.command); got != tt.want {
				t.Fatalf("isOpenCodeACPCommand(%v) = %v, want %v", tt.command, got, tt.want)
			}
		})
	}
}

// TestParseOpenCodeModelsOutput verifies parsing, deduplication, and filtering
// of non-model lines from OpenCode CLI output.
func TestParseOpenCodeModelsOutput(t *testing.T) {
	t.Parallel()

	got := parseOpenCodeModelsOutput("\nAvailable models:\nopenai/gpt-5.5\nanthropic/claude-sonnet-4-5\nloading models\nopenrouter/anthropic/claude-sonnet-4\nopenai/gpt-5.5\n")
	want := []ProbeModel{
		{ID: "openai/gpt-5.5", Name: "openai/gpt-5.5"},
		{ID: "anthropic/claude-sonnet-4-5", Name: "anthropic/claude-sonnet-4-5"},
		{ID: "openrouter/anthropic/claude-sonnet-4", Name: "openrouter/anthropic/claude-sonnet-4"},
	}
	if !slices.EqualFunc(got, want, func(a, b ProbeModel) bool {
		return a.ID == b.ID && a.Name == b.Name && a.Description == b.Description
	}) {
		t.Fatalf("parseOpenCodeModelsOutput() = %#v, want %#v", got, want)
	}
}

// TestEnvironWithNoColorOverridesExistingValue verifies that NO_COLOR=1 wins
// over any pre-existing environment value.
func TestEnvironWithNoColorOverridesExistingValue(t *testing.T) {
	t.Parallel()

	got := environWithNoColor([]string{"PATH=/usr/bin", "NO_COLOR=0", "HOME=/tmp"})
	want := []string{"PATH=/usr/bin", "HOME=/tmp", "NO_COLOR=1"}
	if !slices.Equal(got, want) {
		t.Fatalf("environWithNoColor() = %#v, want %#v", got, want)
	}
}

// TestIsOpenCodeModelID verifies the lightweight format guard for OpenCode
// model IDs parsed from CLI output.
func TestIsOpenCodeModelID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		id   string
		want bool
	}{
		{id: "openai/gpt-5.5", want: true},
		{id: "openrouter/anthropic/claude-sonnet-4", want: true},
		{id: "Available models:", want: false},
		{id: "loading models", want: false},
		{id: "", want: false},
		{id: "openai /gpt-5.5", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			if got := isOpenCodeModelID(tt.id); got != tt.want {
				t.Fatalf("isOpenCodeModelID(%q) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestSanitizeInferenceChunk_DropsPiVersionBanner(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("pi v0.74.0")
	if got != "" {
		t.Fatalf("sanitizeInferenceChunk() = %q, want empty string", got)
	}
}

func TestSanitizeInferenceChunk_PreservesNormalText(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("fix: avoid duplicate commit message generation")
	want := "fix: avoid duplicate commit message generation"
	if got != want {
		t.Fatalf("sanitizeInferenceChunk() = %q, want %q", got, want)
	}
}

func TestSanitizeInferenceChunk_RemovesBannerLineFromMultilineChunk(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("pi v0.74.0\nfix: tighten prompt parsing")
	want := "fix: tighten prompt parsing"
	if got != want {
		t.Fatalf("sanitizeInferenceChunk() = %q, want %q", got, want)
	}
}

func TestSanitizeInferenceChunk_EmptyInput(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("")
	if got != "" {
		t.Fatalf("sanitizeInferenceChunk() = %q, want empty string", got)
	}
}

func TestSanitizeInferenceChunk_BannerWithWhitespace(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("  pi v0.74.0  ")
	if got != "" {
		t.Fatalf("sanitizeInferenceChunk() = %q, want empty string", got)
	}
}

func TestSanitizeInferenceChunk_RemovesBannerLineAtEnd(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("fix: tighten prompt parsing\npi v0.74.0")
	want := "fix: tighten prompt parsing"
	if got != want {
		t.Fatalf("sanitizeInferenceChunk() = %q, want %q", got, want)
	}
}

func TestSanitizeInferenceChunk_RemovesMultipleBannerLines(t *testing.T) {
	t.Parallel()

	got := sanitizeInferenceChunk("pi v0.74.0\nfix: tighten prompt parsing\npi v1.0.0")
	want := "fix: tighten prompt parsing"
	if got != want {
		t.Fatalf("sanitizeInferenceChunk() = %q, want %q", got, want)
	}
}

// Reproduces the regression behind "Claude advertised no models": newer
// claude-agent-acp (v0.42+) drops the unstable `models` / `modes` fields and
// publishes the same data through `configOptions[]`. The probe must fall back
// to that shape so the inference-agents endpoint still surfaces the model
// list.
func TestApplySessionProbeFields_FallsBackToConfigOptions(t *testing.T) {
	t.Parallel()

	modelCat := acp.SessionConfigOptionCategoryModel
	thoughtCat := acp.SessionConfigOptionCategoryThoughtLevel
	resp := acp.NewSessionResponse{
		ConfigOptions: []acp.SessionConfigOption{
			{Select: &acp.SessionConfigOptionSelect{
				Category:     &modelCat,
				CurrentValue: "opus",
				Id:           "model",
				Name:         "Model",
				Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
					{Value: "default", Name: "Default (recommended)", Description: ptr("Sonnet 4.6")},
					{Value: "opus", Name: "Opus", Description: ptr("Opus 4.7")},
					{Value: "haiku", Name: "Haiku"},
				}},
				Type: "select",
			}},
			{Select: &acp.SessionConfigOptionSelect{
				Category:     &thoughtCat,
				CurrentValue: "medium",
				Id:           "reasoning_effort",
				Name:         "Reasoning effort",
				Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
					{Value: "low", Name: "Low"},
					{Value: "medium", Name: "Medium"},
					{Value: "high", Name: "High"},
				}},
				Type: "select",
			}},
		},
	}

	out := &ProbeResponse{}
	applySessionProbeFields(out, resp, "")

	if got, want := out.CurrentModelID, "opus"; got != want {
		t.Fatalf("CurrentModelID = %q, want %q", got, want)
	}
	if got, want := len(out.Models), 3; got != want {
		t.Fatalf("len(Models) = %d, want %d", got, want)
	}
	if got, want := out.Models[1].ID, "opus"; got != want {
		t.Fatalf("Models[1].ID = %q, want %q", got, want)
	}
	if got, want := out.Models[0].Description, "Sonnet 4.6"; got != want {
		t.Fatalf("Models[0].Description = %q, want %q", got, want)
	}
	if got, want := len(out.ConfigOptions), 2; got != want {
		t.Fatalf("len(ConfigOptions) = %d, want %d", got, want)
	}
	if got, want := out.ConfigOptions[1].ID, "reasoning_effort"; got != want {
		t.Fatalf("ConfigOptions[1].ID = %q, want %q", got, want)
	}
	if got, want := out.ConfigOptions[1].Options[2].Name, "High"; got != want {
		t.Fatalf("ConfigOptions[1].Options[2].Name = %q, want %q", got, want)
	}
}

// auggie 0.29.x hasn't migrated to configOptions[category=model] and still
// emits the pre-v0.13.5 top-level `models` field. The kdlbs SDK fork keeps
// parsing it as acp.LegacyModels; the probe must fall through to that surface
// so the inference-agents endpoint still surfaces auggie's model list.
func TestApplySessionProbeFields_FallsBackToLegacyModels(t *testing.T) {
	t.Parallel()

	opusDesc := "Great for complex coding"
	resp := acp.NewSessionResponse{
		LegacyModels: &acp.LegacyModels{
			CurrentModelId: "claude-opus-4-7",
			AvailableModels: []acp.LegacyModelInfo{
				{ModelId: "claude-opus-4-7", Name: "Opus 4.7", Description: &opusDesc},
				{ModelId: "claude-sonnet-4-5", Name: "Sonnet 4.5"},
			},
		},
	}

	out := &ProbeResponse{}
	applySessionProbeFields(out, resp, "")

	if got, want := out.CurrentModelID, "claude-opus-4-7"; got != want {
		t.Fatalf("CurrentModelID = %q, want %q", got, want)
	}
	if got, want := len(out.Models), 2; got != want {
		t.Fatalf("len(Models) = %d, want %d", got, want)
	}
	if got, want := out.Models[0].ID, "claude-opus-4-7"; got != want {
		t.Fatalf("Models[0].ID = %q, want %q", got, want)
	}
	if got, want := out.Models[0].Description, "Great for complex coding"; got != want {
		t.Fatalf("Models[0].Description = %q, want %q", got, want)
	}
}

func TestApplySessionProbeFields_GrokLegacyModelsExposeReasoning(t *testing.T) {
	t.Parallel()

	resp := acp.NewSessionResponse{
		LegacyModels: &acp.LegacyModels{
			CurrentModelId: "grok-4.5",
			AvailableModels: []acp.LegacyModelInfo{{
				ModelId: "grok-4.5",
				Name:    "Grok 4.5",
				Meta: map[string]any{
					"supportsReasoningEffort": true,
					"reasoningEffort":         "high",
					"reasoningEfforts":        []any{"high", "medium", "low"},
				},
			}},
		},
	}

	out := &ProbeResponse{}
	applySessionProbeFields(out, resp, "grok-acp")

	if got, want := len(out.ConfigOptions), 2; got != want {
		t.Fatalf("len(ConfigOptions) = %d, want model + reasoning", got)
	}
	if got, want := out.ConfigOptions[1].ID, "reasoning_effort"; got != want {
		t.Fatalf("ConfigOptions[1].ID = %q, want %q", got, want)
	}
}

// @covers AC-AGENTS-GROK-002.2
func TestApplySessionProbeFields_GrokAdvertisedModelAddsNoReasoning(t *testing.T) {
	t.Parallel()

	modelCat := acp.SessionConfigOptionCategoryModel
	choices := acp.SessionConfigSelectOptionsUngrouped{{Value: "grok-4.5", Name: "Grok 4.5"}}
	resp := acp.NewSessionResponse{
		ConfigOptions: []acp.SessionConfigOption{{Select: &acp.SessionConfigOptionSelect{
			Category:     &modelCat,
			CurrentValue: "grok-4.5",
			Id:           "model",
			Name:         "Model",
			Options:      acp.SessionConfigSelectOptions{Ungrouped: &choices},
		}}},
		LegacyModels: &acp.LegacyModels{
			CurrentModelId: "grok-4.5",
			AvailableModels: []acp.LegacyModelInfo{{
				ModelId: "grok-4.5",
				Meta: map[string]any{
					"supportsReasoningEffort": true,
					"reasoningEfforts":        []any{"high", "low"},
				},
			}},
		},
	}

	out := &ProbeResponse{}
	applySessionProbeFields(out, resp, "grok-acp")

	if len(out.ConfigOptions) != 1 || out.ConfigOptions[0].ID != "model" {
		t.Fatalf("ConfigOptions = %+v, want only the advertised model", out.ConfigOptions)
	}
}

// When both surfaces are present the typed configOptions list wins — the
// legacy field is only a fallback for unmigrated agents.
func TestApplySessionProbeFields_TypedConfigOptionsBeatLegacyModels(t *testing.T) {
	t.Parallel()

	modelCat := acp.SessionConfigOptionCategoryModel
	resp := acp.NewSessionResponse{
		ConfigOptions: []acp.SessionConfigOption{
			{Select: &acp.SessionConfigOptionSelect{
				Category:     &modelCat,
				CurrentValue: "opus",
				Id:           "model",
				Name:         "Model",
				Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
					{Value: "opus", Name: "Opus"},
				}},
				Type: "select",
			}},
		},
		LegacyModels: &acp.LegacyModels{
			CurrentModelId:  "claude-opus-4-7",
			AvailableModels: []acp.LegacyModelInfo{{ModelId: "claude-opus-4-7", Name: "Opus 4.7"}},
		},
	}

	out := &ProbeResponse{}
	applySessionProbeFields(out, resp, "")

	if got, want := out.CurrentModelID, "opus"; got != want {
		t.Fatalf("CurrentModelID = %q, want %q (typed configOptions must win)", got, want)
	}
	if got, want := len(out.Models), 1; got != want {
		t.Fatalf("len(Models) = %d, want %d", got, want)
	}
	if got, want := out.Models[0].ID, "opus"; got != want {
		t.Fatalf("Models[0].ID = %q, want %q", got, want)
	}
}

// Grouped select-option payloads are flattened group-by-group so the
// fallback works regardless of whether the agent groups its options.
func TestApplySessionProbeFields_FlattensGroupedConfigOptions(t *testing.T) {
	t.Parallel()

	modeCat := acp.SessionConfigOptionCategoryMode
	resp := acp.NewSessionResponse{
		ConfigOptions: []acp.SessionConfigOption{
			{Select: &acp.SessionConfigOptionSelect{
				Category:     &modeCat,
				CurrentValue: "default",
				Options: acp.SessionConfigSelectOptions{Grouped: &acp.SessionConfigSelectOptionsGrouped{
					{Group: "safe", Name: "Safe", Options: []acp.SessionConfigSelectOption{
						{Value: "default", Name: "Default"},
					}},
					{Group: "danger", Name: "Danger", Options: []acp.SessionConfigSelectOption{
						{Value: "bypass", Name: "Bypass"},
					}},
				}},
				Type: "select",
			}},
		},
	}

	out := &ProbeResponse{}
	applySessionProbeFields(out, resp, "")

	if got, want := len(out.Modes), 2; got != want {
		t.Fatalf("len(Modes) = %d, want %d", got, want)
	}
	if out.Modes[0].ID != "default" || out.Modes[1].ID != "bypass" {
		t.Fatalf("Modes = %+v, want [default bypass]", out.Modes)
	}
}

func TestRemoveEnvEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  []string
		key  string
		want []string
	}{
		{
			name: "removes single match",
			env:  []string{"ACP_BACKEND=windsurf", "PATH=/usr/bin"},
			key:  "ACP_BACKEND",
			want: []string{"PATH=/usr/bin"},
		},
		{
			name: "removes all matches",
			env:  []string{"ACP_BACKEND=a", "PATH=/usr/bin", "ACP_BACKEND=b"},
			key:  "ACP_BACKEND",
			want: []string{"PATH=/usr/bin"},
		},
		{
			name: "no match returns unchanged",
			env:  []string{"PATH=/usr/bin", "HOME=/root"},
			key:  "ACP_BACKEND",
			want: []string{"PATH=/usr/bin", "HOME=/root"},
		},
		{
			name: "prefix-only key not removed",
			env:  []string{"ACP_BACKEND_URL=http://x", "ACP_BACKEND=windsurf"},
			key:  "ACP_BACKEND",
			want: []string{"ACP_BACKEND_URL=http://x"},
		},
		{
			name: "empty env",
			env:  []string{},
			key:  "ACP_BACKEND",
			want: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := RemoveEnvEntry(tc.env, tc.key)
			if !slices.Equal(got, tc.want) {
				t.Errorf("RemoveEnvEntry(%v, %q) = %v, want %v", tc.env, tc.key, got, tc.want)
			}
		})
	}
}

func TestSanitizeEnvForAgent(t *testing.T) {
	// Core case: strip listed vars while keeping the rest. This covers the
	// main RemoveEnvEntry + sanitizeEnvForAgent path.
	t.Setenv("ACP_BACKEND", "windsurf")
	t.Setenv("TEST_KEEP_ME", "yes")

	env := sanitizeEnvForAgent(&InferenceConfigDTO{
		StripEnv: []string{"ACP_BACKEND"},
	})
	for _, e := range env {
		if strings.HasPrefix(e, "ACP_BACKEND=") {
			t.Errorf("ACP_BACKEND not stripped: %q", e)
		}
	}
	found := false
	for _, e := range env {
		if e == "TEST_KEEP_ME=yes" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("TEST_KEEP_ME was stripped but should have been kept")
	}
}

func TestSanitizeEnvForAgentAppliesRuntimeOverrides(t *testing.T) {
	const envKey = "HERMES_ACP_SKIP_CONFIGURED_MCP"
	t.Setenv(envKey, "0")

	var cfg InferenceConfigDTO
	err := json.Unmarshal([]byte(`{"env":{"HERMES_ACP_SKIP_CONFIGURED_MCP":"1"}}`), &cfg)
	if err != nil {
		t.Fatalf("unmarshal inference config: %v", err)
	}

	env := sanitizeEnvForAgent(&cfg)
	if !slices.Contains(env, envKey+"=1") {
		t.Errorf("runtime override missing from subprocess env: %v", env)
	}
}

// @covers AC-AGENTS-GROK-001.2
func TestGrokInitializeProbeVersion(t *testing.T) {
	response := acp.InitializeResponse{Meta: map[string]any{"agentVersion": "2.0.25"}}
	if got := buildInitProbeFields("grok-acp", response).AgentVersion; got != "2.0.25" {
		t.Fatalf("Grok metadata version = %q", got)
	}
	if got := buildInitProbeFields("cursor-acp", response).AgentVersion; got != "" {
		t.Fatalf("Cursor metadata version = %q", got)
	}
	response.AgentInfo = &acp.Implementation{Version: "2.0.24"}
	if got := buildInitProbeFields("grok-acp", response).AgentVersion; got != "2.0.24" {
		t.Fatalf("standard version = %q", got)
	}
}
