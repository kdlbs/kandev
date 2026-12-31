package orchestrator

import (
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
)

func enableDynamicKeywordContextForTest(svc *Service) {
	svc.profileExecutionResolver = agentruntime.NewProfileExecutionResolver(nil, dynamicruntime.NewEngine(), true)
}
