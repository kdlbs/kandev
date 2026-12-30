package process

import (
	"context"
	"errors"
	"strings"

	codexadapter "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/codexappserver"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
)

// codexProbeClientName matches the live adapter's client declaration.
const codexProbeClientName = "kandev"

// codexQualification is one exact @openai/codex version whose app-server
// model/list contract passed same-contract native qualification. There are no
// version ranges: a new reviewed pin stays notice-only until it is requalified
// and listed here.
type codexQualification struct {
	capabilityID string
	packageSpec  string
	// userAgentPrefix is the actual process implementation evidence: the
	// provider derives it from the client name and its own version.
	userAgentPrefix string
}

var codexQualifications = []codexQualification{
	{
		capabilityID:    "codex_app_server_model_list_v1@0.169.0",
		packageSpec:     "@openai/codex@0.169.0",
		userAgentPrefix: codexProbeClientName + "/0.169.0 ",
	},
	{
		capabilityID:    "codex_app_server_model_list_v1@0.171.0",
		packageSpec:     "@openai/codex@0.171.0",
		userAgentPrefix: codexProbeClientName + "/0.171.0 ",
	},
	{
		capabilityID:    "codex_app_server_model_list_v1@0.172.0",
		packageSpec:     "@openai/codex@0.172.0",
		userAgentPrefix: codexProbeClientName + "/0.172.0 ",
	},
	{
		capabilityID:    "codex_app_server_model_list_v1@0.179.0",
		packageSpec:     "@openai/codex@0.179.0",
		userAgentPrefix: codexProbeClientName + "/0.179.0 ",
	},
	{
		capabilityID:    "codex_app_server_model_list_v1@0.180.0",
		packageSpec:     "@openai/codex@0.180.0",
		userAgentPrefix: codexProbeClientName + "/0.180.0 ",
	},
}

func codexQualificationFor(packageSpec string) (codexQualification, bool) {
	for _, qualification := range codexQualifications {
		if qualification.packageSpec == packageSpec {
			return qualification, true
		}
	}
	return codexQualification{}, false
}

var errCatalogProbeServerRequest = errors.New("catalog probe does not serve provider requests")

func codexModelListCapability(qualification codexQualification) catalogProbeCapability {
	return catalogProbeCapability{
		id: qualification.capabilityID,
		acquire: func(ctx context.Context, helper *catalogHelper) (sessioncatalog.Discovery, error) {
			return acquireCodexModelCatalog(ctx, helper, qualification.userAgentPrefix)
		},
	}
}

// acquireCodexModelCatalog sends only initialize, initialized and complete
// paginated model/list. No thread, turn, configuration or model setter is
// ever sent, so the helper cannot start or alter a conversation.
func acquireCodexModelCatalog(ctx context.Context, helper *catalogHelper, userAgentPrefix string) (sessioncatalog.Discovery, error) {
	client := protocol.NewClient(helper.stdin, helper.stdout, protocol.Options{
		MaxFrameBytes: sessioncatalog.MaxTaskProbePayloadBytes + 64<<10,
	})
	defer func() { _ = client.Close() }()
	client.SetRequestHandler(func(context.Context, protocol.ServerRequest) (any, error) {
		return nil, errCatalogProbeServerRequest
	})
	title := "Kandev"
	var initialized protocol.InitializeResponse
	if err := client.Call(ctx, protocol.MethodInitialize, protocol.InitializeParams{
		ClientInfo:   protocol.ClientInfo{Name: codexProbeClientName, Title: &title, Version: "1.0.0"},
		Capabilities: protocol.InitializeCapabilities{ExperimentalAPI: true},
	}, &initialized); err != nil {
		return failedCatalogDiscovery(), err
	}
	if !strings.HasPrefix(initialized.UserAgent, userAgentPrefix) {
		return unsupportedCatalogDiscovery(), nil
	}
	if err := client.Notify(ctx, protocol.MethodInitialized, struct{}{}); err != nil {
		return failedCatalogDiscovery(), err
	}
	choices, err := codexadapter.ReadModelCatalog(ctx, client)
	if err != nil {
		return failedCatalogDiscovery(), err
	}
	return sessioncatalog.Discovery{
		Outcome: sessioncatalog.OutcomeComplete,
		Models:  sessioncatalog.Surface{Present: true, Supported: true, Choices: choices},
	}, nil
}

func failedCatalogDiscovery() sessioncatalog.Discovery {
	return sessioncatalog.Discovery{Outcome: sessioncatalog.OutcomeFailed}
}

func unsupportedCatalogDiscovery() sessioncatalog.Discovery {
	return sessioncatalog.Discovery{Outcome: sessioncatalog.OutcomeUnsupported}
}
