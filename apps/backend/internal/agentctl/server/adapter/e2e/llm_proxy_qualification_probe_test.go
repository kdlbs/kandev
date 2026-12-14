//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"

	llmproxyserver "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	agenttypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	commonopencode "github.com/kdlbs/kandev/apps/backend/internal/common/opencode"
)

func qualificationProxyStatus(proxy *llmproxyserver.Server, contract qualificationRouteContract, nonce string) int {
	req, err := http.NewRequest(http.MethodPost, proxy.Endpoint()+qualificationProxyProbePath(contract), strings.NewReader(`{}`))
	if err != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := qualificationHTTPClient().Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func qualificationProxyProbePath(contract qualificationRouteContract) string {
	switch contract.Provider {
	case agentctltypes.ProviderAnthropic:
		return contract.ID + "/v1/messages"
	case agentctltypes.ProviderGateway:
		return contract.ID + "/v1/responses"
	default:
		return contract.ID + "/responses"
	}
}

func TestQualificationStagedSpecUsesCandidateVersion(t *testing.T) {
	t.Setenv(qualifyCaseVersionEnv, "2.4.5")
	spec := qualificationStagedSpec(t, proxyQualificationCase{
		OpenCodeRuntime: &commonopencode.Runtime{Family: commonopencode.FamilyV2, Source: commonopencode.SourceManaged, Version: "2.4.2"},
		OpenCodePlugin:  &agenttypes.OpenCodePluginRuntime{Family: "v2", Version: "2.4.2"},
	})
	if spec.OpenCodeRuntime.Version != "2.4.5" || spec.OpenCodePlugin.Version != "2.4.5" {
		t.Fatalf("staged versions = %q/%q", spec.OpenCodeRuntime.Version, spec.OpenCodePlugin.Version)
	}
}
