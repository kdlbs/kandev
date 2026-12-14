package backendapp

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type profileSlotReferenceStore interface {
	ListProfileSecretBindings(context.Context, string) ([]models.ProfileSecretBinding, error)
}

type profileSlotReferenceDefinition struct {
	kind        string
	profileID   string
	workspaceID string
	name        string
	key         string
}

func (c secretReferenceChecker) workspaceProfileSlotReferences(ctx context.Context, secretID string) ([]secrets.Reference, error) {
	store, ok := c.tasks.(profileSlotReferenceStore)
	if !ok {
		return nil, nil
	}
	slots, err := c.currentProfileSlotReferences(ctx)
	if err != nil {
		return nil, err
	}
	workspaces, err := c.tasks.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]secrets.Reference, 0)
	access := make(map[string]error)
	for _, workspace := range workspaces {
		bindings, err := store.ListProfileSecretBindings(ctx, workspace.ID)
		if err != nil {
			return nil, err
		}
		for _, binding := range bindings {
			if binding.SecretID != secretID {
				continue
			}
			declaration, ok := slots[binding.SlotID]
			if !ok || declaration.kind != binding.ProfileKind || declaration.profileID != binding.ProfileID || (declaration.workspaceID != "" && declaration.workspaceID != workspace.ID) {
				continue
			}
			redacted, err := c.workspaceReferenceRedacted(ctx, workspace.ID, access)
			if err != nil {
				return nil, err
			}
			reference := secrets.Reference{Kind: "workspace_profile_slot"}
			if !redacted {
				reference.ID = declaration.profileID
				reference.Name = declaration.name
				reference.Key = declaration.key
			}
			refs = append(refs, reference)
		}
	}
	return refs, nil
}

func (c secretReferenceChecker) currentProfileSlotReferences(ctx context.Context) (map[string]profileSlotReferenceDefinition, error) {
	slots := make(map[string]profileSlotReferenceDefinition)
	addEnv := func(kind, id, workspaceID, name string, env []models.ProfileEnvVar) {
		for _, entry := range env {
			if entry.WorkspaceSecretSlotID != "" {
				slots[entry.WorkspaceSecretSlotID] = profileSlotReferenceDefinition{kind: kind, profileID: id, workspaceID: workspaceID, name: name, key: entry.Key}
			}
		}
	}
	agents, err := c.agents.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for _, agent := range agents {
		profiles, err := c.agents.ListAgentProfiles(ctx, agent.ID)
		if err != nil {
			return nil, err
		}
		for _, profile := range profiles {
			if profile == nil || profile.DeletedAt != nil {
				continue
			}
			addEnv(models.ProfileSecretKindAgent, profile.ID, profile.WorkspaceID, profile.Name, profile.EnvVars)
			if profile.ProviderAPIKeyWorkspaceSlotID != "" {
				slots[profile.ProviderAPIKeyWorkspaceSlotID] = profileSlotReferenceDefinition{kind: models.ProfileSecretKindAgent, profileID: profile.ID, workspaceID: profile.WorkspaceID, name: profile.Name, key: "provider_api_key"}
			}
		}
	}
	profiles, err := c.liveExecutorProfilesForSlotReferences(ctx)
	if err != nil {
		return nil, err
	}
	for _, profile := range profiles {
		addEnv(models.ProfileSecretKindExecutor, profile.ID, "", profile.Name, profile.EnvVars)
	}
	return slots, nil
}

func (c secretReferenceChecker) liveExecutorProfilesForSlotReferences(ctx context.Context) ([]*models.ExecutorProfile, error) {
	profiles, err := c.tasks.ListAllExecutorProfiles(ctx)
	if err != nil {
		return nil, err
	}
	parents, err := c.tasks.ListExecutors(ctx)
	if err != nil {
		return nil, err
	}
	live := make(map[string]bool, len(parents))
	for _, parent := range parents {
		if parent != nil && parent.DeletedAt == nil {
			live[parent.ID] = true
		}
	}
	result := make([]*models.ExecutorProfile, 0, len(profiles))
	for _, profile := range profiles {
		if profile != nil && live[profile.ExecutorID] {
			result = append(result, profile)
		}
	}
	return result, nil
}
