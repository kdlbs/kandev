package hostutility

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/common/opencode"
)

const (
	openCodeAPIKeyEnvName          = "OPENCODE_API_KEY"
	openCodeSavedLoginProbeTimeout = 10 * time.Second
)

type openCodeExportedLogin struct {
	IntegrationID string `json:"integrationID"`
	Active        bool   `json:"active"`
}

func (m *Manager) openCodeSavedLoginOverride(
	ctx context.Context,
	command []string,
	profile ProfileProbeContext,
	localEnv map[string]string,
	workDir string,
) string {
	return m.openCodeSavedLoginOverrideWithTimeout(
		ctx, command, profile, localEnv, workDir, openCodeSavedLoginProbeTimeout,
	)
}

func (m *Manager) openCodeSavedLoginOverrideWithTimeout(
	ctx context.Context,
	command []string,
	profile ProfileProbeContext,
	localEnv map[string]string,
	workDir string,
	timeout time.Duration,
) string {
	if strings.TrimSpace(profile.Env[openCodeAPIKeyEnvName]) == "" || len(profile.CommandPrefix) > 0 {
		return ""
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	exportCommand, ok := openCodeSavedLoginExportCommand(probeCtx, command)
	if !ok {
		return ""
	}
	result, err := m.copilotPluginRunner().Run(
		probeCtx,
		exportCommand,
		mergeInferenceEnv(cloneStringMap(profile.Env), localEnv),
		workDir,
	)
	if err != nil || result.ExitCode != 0 || result.Truncated {
		return ""
	}
	active := hasActiveOpenCodeSavedLogin(result.Stdout)
	result.Stdout = nil
	result.Stderr = nil
	if active {
		return openCodeAPIKeyEnvName
	}
	return ""
}

func openCodeSavedLoginExportCommand(ctx context.Context, command []string) ([]string, bool) {
	openCode := agents.NewOpenCodeACP()
	v2Spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		return nil, false
	}

	version := ""
	if invocation, matched := v2Spec.MatchRuntimeCommand(command); matched {
		version = strings.TrimPrefix(invocation.PackageSpec, v2Spec.Package+"@")
	} else if nativeCommandPrefix(command, v2Spec) {
		native, found, detectErr := agents.DetectOpenCodeNativeRuntime(ctx)
		if detectErr != nil || !found || native.Family != managedruntime.OpenCodeFamilyV2 || native.Prerelease {
			return nil, false
		}
		version = native.Version
	} else {
		return nil, false
	}
	if !opencode.SupportsCredentials(version) {
		return nil, false
	}
	acpIndex := slices.Index(command, "acp")
	if acpIndex < 0 {
		return nil, false
	}
	return append(slices.Clone(command[:acpIndex]), "auth", "export", "--standalone"), true
}

func nativeCommandPrefix(command []string, spec agents.ManagedNPMRuntimeSpec) bool {
	nativeCommand := spec.NativeCommand().Args()
	return len(command) >= len(nativeCommand) &&
		len(command) > 0 && command[0] == spec.NativeBinary &&
		slices.Equal(command[:len(nativeCommand)], nativeCommand)
}

func hasActiveOpenCodeSavedLogin(output []byte) bool {
	var logins []openCodeExportedLogin
	if err := json.Unmarshal(output, &logins); err != nil {
		return false
	}
	for _, login := range logins {
		if login.Active && (login.IntegrationID == "opencode" || login.IntegrationID == "opencode-go") {
			return true
		}
	}
	return false
}
