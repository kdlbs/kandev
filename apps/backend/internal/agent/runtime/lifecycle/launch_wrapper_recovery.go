package lifecycle

import (
	"context"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/launchwrapper"
)

func recoveredLaunchWrapper(ctx context.Context, execution *AgentExecution, current launchwrapper.Spec) (launchwrapper.Spec, error) {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	// Sprite helpers without a control credential cannot accept a wrapper at
	// launch or expose a protected snapshot. Never infer a configured wrapper.
	if client == nil || (execution.RuntimeName == agentruntime.RuntimeSprites && client.AuthToken() == "") {
		if !current.IsZero() {
			return launchwrapper.Spec{}, launchwrapper.ErrContext
		}
		return launchwrapper.Spec{}, nil
	}
	retained, supported, err := client.GetLaunchWrapper(ctx)
	if err != nil {
		return launchwrapper.Spec{}, err
	}
	if supported {
		return retained, nil
	}
	if !current.IsZero() {
		return launchwrapper.Spec{}, launchwrapper.ErrContext
	}
	return launchwrapper.Spec{}, nil
}
