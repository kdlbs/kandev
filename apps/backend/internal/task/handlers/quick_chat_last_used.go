package handlers

import (
	"context"

	usermodels "github.com/kandev/kandev/internal/user/models"
	"go.uber.org/zap"
)

func buildQuickChatLastUsed(params quickChatParams) usermodels.QuickChatLastUsed {
	sources := make([]usermodels.TaskCreateLastUsedSource, 0, len(params.sources))
	for _, source := range params.sources {
		stored := usermodels.TaskCreateLastUsedSource{
			Kind:           string(source.Kind),
			RepositoryID:   source.RepositoryID,
			LocalPath:      source.LocalPath,
			GitHubURL:      source.GitHubURL,
			RemoteURL:      source.RemoteURL,
			Provider:       source.Provider,
			ProviderHost:   source.ProviderHost,
			ProviderScope:  source.ProviderScope,
			ProviderRepoID: source.ProviderRepoID,
			ProviderOwner:  source.ProviderOwner,
			ProviderName:   source.ProviderName,
			CheckoutSource: source.CheckoutSource,
			ExpectedOrigin: source.ExpectedOrigin,
			BaseBranch:     source.BaseBranch,
			CheckoutBranch: source.CheckoutBranch,
			BranchPolicyID: source.BranchPolicyID,
			PRNumber:       source.PRNumber,
			DisplayName:    source.DisplayName,
		}
		sources = append(sources, stored)
	}
	if params.sources == nil {
		for _, repository := range params.repos {
			sources = append(sources, usermodels.TaskCreateLastUsedSource{
				Kind:           "repository",
				RepositoryID:   repository.RepositoryID,
				LocalPath:      repository.LocalPath,
				GitHubURL:      repository.GitHubURL,
				RemoteURL:      repository.RemoteURL,
				Provider:       repository.Provider,
				ProviderHost:   repository.ProviderHost,
				ProviderScope:  repository.ProviderScope,
				ProviderRepoID: repository.ProviderRepoID,
				ProviderOwner:  repository.ProviderOwner,
				ProviderName:   repository.ProviderName,
				CheckoutSource: repository.CheckoutSource,
				ExpectedOrigin: repository.ExpectedOrigin,
				BaseBranch:     repository.BaseBranch,
				CheckoutBranch: repository.CheckoutBranch,
				BranchPolicyID: repository.BranchPolicyID,
				PRNumber:       repository.PRNumber,
				DisplayName:    repository.Name,
			})
		}
	}
	return usermodels.QuickChatLastUsed{
		AgentProfileID:    params.agentProfileID,
		ExecutorID:        params.executorID,
		ExecutorProfileID: params.executorProfileID,
		WorkspaceSources:  sources,
	}
}

func (h *TaskHandlers) recordQuickChatLastUsed(ctx context.Context, workspaceID string, params quickChatParams) {
	if h.quickChatLastUsedRecorder == nil {
		return
	}
	if err := h.quickChatLastUsedRecorder.RecordQuickChatLastUsed(ctx, workspaceID, buildQuickChatLastUsed(params)); err != nil {
		h.logger.Warn("failed to record Quick Chat last-used settings", zap.Error(err), zap.String("workspace_id", workspaceID))
	}
}
