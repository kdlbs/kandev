package utility

import (
	"errors"
	"fmt"
	"slices"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/antigravityruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/acpcompat"
	"github.com/kdlbs/kandev/apps/backend/internal/common/launchwrapper"
	"github.com/kdlbs/kandev/apps/backend/pkg/agent"
)

func prepareACPLaunch(cfg *InferenceConfigDTO, agentID, admitted string, args, env []string) ([]string, error) {
	if !cfg.LaunchWrapper.IsZero() && (len(cfg.CommandPrefix) != 0 || (cfg.Protocol != "" && cfg.Protocol != agent.ProtocolACP)) {
		return nil, launchwrapper.ErrInvalid
	}
	inner := append(slices.Clone(args), cfg.CLIFlags...)
	inner[0] = admitted
	if cfg.AuthPolicy != nil && cfg.AuthPolicy.RuntimeVariant == acpcompat.AntigravityRuntimeCLI {
		inner = antigravityruntime.RequireWorkerMode(inner)
	}
	if agentID == acpcompat.AntigravityAgentID {
		inner = antigravityruntime.FilterDangerouslySkipPermissions(inner, false)
	}
	if !cfg.LaunchWrapper.IsZero() {
		return launchwrapper.Prepare(cfg.LaunchWrapper, inner, launchwrapper.Context{WorkDir: cfg.WorkDir, Env: env})
	}
	if err := managedruntime.PrepareNPMProjectPrefix(inner); err != nil {
		return nil, err
	}
	if len(cfg.CommandPrefix) == 0 {
		return inner, nil
	}
	prefix := slices.Clone(cfg.CommandPrefix)
	prefix[0] = resolveACPCommandPrefix(prefix[0])
	if prefix[0] == "" {
		return nil, errors.New("profile command prefix is unsupported")
	}
	return append(prefix, inner...), nil
}

func utilityStartError(cfg *InferenceConfigDTO, err error) string {
	if !cfg.LaunchWrapper.IsZero() {
		return "wrapped utility process failed to start"
	}
	return fmt.Sprintf("start: %v", err)
}
