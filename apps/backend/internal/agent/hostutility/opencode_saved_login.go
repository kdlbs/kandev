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

const openCodeSavedLoginProbeTimeout = 10 * time.Second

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
	if strings.TrimSpace(profile.Env["OPENCODE_API_KEY"]) == "" || len(profile.CommandPrefix) > 0 {
		return ""
	}
	exportCommand, ok := openCodeSavedLoginExportCommand(ctx, command)
	if !ok {
		return ""
	}
	probeCtx, cancel := context.WithTimeout(ctx, openCodeSavedLoginProbeTimeout)
	defer cancel()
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
		return "OPENCODE_API_KEY"
	}
	return ""
}

func openCodeSavedLoginExportCommand(ctx context.Context, command []string) ([]string, bool) {
	openCode := agents.NewOpenCodeACP()
	v2Spec, err := openCode.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		return nil, false
	}

	runtime := opencode.Runtime{Family: opencode.FamilyV2}
	if version := managedRuntimeCommandVersion(agents.NewCommand(command...), v2Spec); version != "" {
		runtime.Source = opencode.SourceManaged
		runtime.Version = version
	} else if slices.Equal(command, v2Spec.NativeCommand().Args()) {
		detectCtx, cancel := context.WithTimeout(ctx, openCodeSavedLoginProbeTimeout)
		native, found, detectErr := agents.DetectOpenCodeNativeRuntime(detectCtx)
		cancel()
		if detectErr != nil || !found || native.Family != managedruntime.OpenCodeFamilyV2 || native.Prerelease {
			return nil, false
		}
		runtime.Source = opencode.SourceNative
		runtime.Version = native.Version
	} else {
		return nil, false
	}
	if !runtime.SupportsCredentialExport() {
		return nil, false
	}
	acpIndex := slices.Index(command, "acp")
	if acpIndex < 0 {
		return nil, false
	}
	return append(slices.Clone(command[:acpIndex]), "auth", "export", "--standalone"), true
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
