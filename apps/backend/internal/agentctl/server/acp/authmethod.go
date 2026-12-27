package acp

import (
	"context"
	"errors"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
)

// AuthMethodFields collapses upstream's tagged-union acp.AuthMethod
// ({Agent, Terminal}) into the (id, name, description, meta) tuple
// that callers want before storing or transmitting. Adding a new variant
// here is the single place that needs to learn about it.
func AuthMethodFields(m acp.AuthMethod) (id, name string, description *string, meta map[string]any) {
	switch {
	case m.Agent != nil:
		return string(m.Agent.Id), m.Agent.Name, m.Agent.Description, m.Agent.Meta
	case m.Terminal != nil:
		return string(m.Terminal.Id), m.Terminal.Name, m.Terminal.Description, m.Terminal.Meta
	}
	return "", "", nil, nil
}

// CheckZCodeCredentials verifies a provisional catalog before publishing or using it.
func CheckZCodeCredentials(ctx context.Context, conn *acp.ClientSideConnection, method acp.AuthMethodId,
	options []acp.SessionConfigOption,
) error {
	if method == "" || !acpcompat.IsZCodeStartupCatalog(options) {
		return nil
	}
	_, err := conn.Authenticate(ctx, acp.AuthenticateRequest{MethodId: method})
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var rpc *acp.RequestError
	if errors.As(err, &rpc) {
		switch rpc.Code {
		case -32601: // Older bridges advertised the method without implementing it.
			return nil
		case -32000:
			return &acp.RequestError{
				Code: rpc.Code,
				Message: "ZCode authentication required. Select a plan in ZCode Desktop or configure " +
					"your Coding Plan with zcode-acp setup, then refresh capabilities.",
			}
		}
	}
	return errors.New("ACP readiness check failed")
}
