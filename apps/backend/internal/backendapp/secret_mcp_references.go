package backendapp

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

func (c secretReferenceChecker) mcpReferences(ctx context.Context, secretID string) ([]secrets.Reference, error) {
	if c.mcpCatalog == nil {
		return nil, nil
	}
	workspaces, err := c.tasks.ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list MCP workspaces: %w", err)
	}
	workspaceAccess := make(map[string]error)
	var refs []secrets.Reference
	for _, workspace := range workspaces {
		if workspace == nil {
			continue
		}
		definitions, err := c.mcpCatalog.ListMCPServerDefinitions(ctx, workspace.ID)
		if err != nil {
			return nil, fmt.Errorf("list MCP credential references: %w", err)
		}
		for _, definition := range definitions {
			if definition == nil {
				continue
			}
			for _, binding := range definition.SecretBindings {
				if binding.SecretID != secretID {
					continue
				}
				redacted, err := c.workspaceReferenceRedacted(ctx, workspace.ID, workspaceAccess)
				if err != nil {
					return nil, err
				}
				ref := secrets.Reference{Kind: "mcp_server_definition"}
				if !redacted {
					ref.ID, ref.Name, ref.Key = definition.ID, definition.DisplayName, binding.InputName
				}
				refs = append(refs, ref)
			}
		}
	}
	return refs, nil
}
