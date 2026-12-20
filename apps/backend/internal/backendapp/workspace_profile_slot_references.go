package backendapp

import (
	"context"
	"errors"
	"sort"

	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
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

// workspacesReferencingProfileSlot returns distinct workspaces in the same
// tenant that actively reference secretID through profile slot bindings.
func (c secretReferenceChecker) workspacesReferencingProfileSlot(ctx context.Context, secretID, orgID string) ([]string, error) {
	if c.tasks == nil || secretID == "" {
		return nil, nil
	}
	store, ok := c.tasks.(profileSlotReferenceStore)
	if !ok {
		return nil, errors.New("workspace profile slot reference storage is unavailable")
	}
	slots, err := c.currentProfileSlotReferences(ctx)
	if err != nil {
		return nil, err
	}
	workspaces, err := c.tasks.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	result := make([]string, 0)
	for _, workspace := range workspaces {
		if !profileSlotWorkspaceInOrg(workspace, orgID) {
			continue
		}
		referenced, err := workspaceReferencesProfileSlot(ctx, store, slots, workspace.ID, secretID)
		if err != nil {
			return nil, err
		}
		if referenced && !seen[workspace.ID] {
			seen[workspace.ID] = true
			result = append(result, workspace.ID)
		}
	}
	sort.Strings(result)
	return result, nil
}

func profileSlotWorkspaceInOrg(workspace *models.Workspace, orgID string) bool {
	return workspace != nil && workspace.ID != "" && workspace.OrgID == orgID
}

func workspaceReferencesProfileSlot(
	ctx context.Context,
	store profileSlotReferenceStore,
	slots map[string]profileSlotReferenceDefinition,
	workspaceID, secretID string,
) (bool, error) {
	bindings, err := store.ListProfileSecretBindings(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	for _, binding := range bindings {
		if binding.SecretID == secretID && profileSlotBindingActive(binding, slots, workspaceID) {
			return true, nil
		}
	}
	return false, nil
}

func profileSlotBindingActive(
	binding models.ProfileSecretBinding,
	slots map[string]profileSlotReferenceDefinition,
	workspaceID string,
) bool {
	declaration, ok := slots[binding.SlotID]
	if !ok || declaration.kind != binding.ProfileKind || declaration.profileID != binding.ProfileID {
		return false
	}
	return declaration.workspaceID == "" || declaration.workspaceID == workspaceID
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
