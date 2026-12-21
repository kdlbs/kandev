package promptsync

import (
	"context"
	"encoding/json"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/reposync"
)

// GitCredentialStore persists the git source's credential secret.
// Satisfied by integrations/secretadapter.Adapter; tests use a fake.
type GitCredentialStore interface {
	Set(ctx context.Context, id, name, value string) error
	Delete(ctx context.Context, id string) error
	Exists(ctx context.Context, id string) (bool, error)
}

// GitCacheRemover deletes a git source's fetch cache. Satisfied by
// *gitsync.Client; config removal calls it best-effort.
type GitCacheRemover interface {
	RemoveCache(src reposync.Source) error
}

const (
	gitCredentialSecretPrefix = "promptsync:"
	gitCredentialSecretKey    = "git_credential"
	gitCredentialSecretName   = "Prompt Sync Git Credential"
)

// GitCredentialSecretID returns the workspace-scoped secret ID holding the
// git source's HTTPS credential. The key follows the
// secrets.IsWorkspaceIntegrationID contract, so the encrypted store scopes
// it as service-owned and user-visible APIs exclude it.
func GitCredentialSecretID(workspaceID string) string {
	return gitCredentialSecretPrefix + workspaceID + ":" + gitCredentialSecretKey
}

// gitCredentialValue is the secret's JSON value: the HTTPS username/token
// pair gitsync injects into the git child process through its credential
// helper.
type gitCredentialValue struct {
	Username string `json:"username"`
	Token    string `json:"token"`
}

// SetGitCredentialStore installs the encrypted-store surface used to persist
// and report the git credential. Nil disables credential persistence
// (tests and minimal builds).
func (s *Service) SetGitCredentialStore(store GitCredentialStore) {
	if s != nil {
		s.gitCredentials = store
	}
}

// SetGitCacheRemover installs the fetch-cache remover invoked when a git
// config is deleted. Removal is best-effort.
func (s *Service) SetGitCacheRemover(remover GitCacheRemover) {
	if s != nil {
		s.gitCacheRemover = remover
	}
}

// gitCredentialConfigured reports whether the configured workspace's git
// credential secret exists. Only git configs can have one; a store fault
// reads as "not configured" rather than failing the read.
func (s *Service) gitCredentialConfigured(ctx context.Context, cfg *Config) bool {
	if s.gitCredentials == nil || cfg.Provider != reposync.ProviderGit {
		return false
	}
	exists, err := s.gitCredentials.Exists(ctx, GitCredentialSecretID(cfg.WorkspaceID))
	if err != nil {
		s.logger.Warn("failed to check git credential presence",
			zap.String("workspace_id", cfg.WorkspaceID), zap.Error(err))
		return false
	}
	return exists
}

// applyGitCredential persists the request's git credential after a
// successful config upsert. A Set failure fails the save; removals are
// best-effort because the stored config is already the source of truth.
// Saving any other provider removes the credential, so no orphaned secret
// survives a provider switch.
func (s *Service) applyGitCredential(ctx context.Context, req *SetConfigRequest) error {
	if s.gitCredentials == nil {
		return nil
	}
	if req.Provider != reposync.ProviderGit || (req.GitUsername == "" && req.GitToken == "") {
		s.removeGitCredential(ctx, req.WorkspaceID)
		return nil
	}
	value, err := json.Marshal(gitCredentialValue{Username: req.GitUsername, Token: req.GitToken})
	if err != nil {
		return err
	}
	return s.gitCredentials.Set(ctx, GitCredentialSecretID(req.WorkspaceID), gitCredentialSecretName, string(value))
}

// removeGitCredential deletes the workspace's git credential secret when it
// exists. The existence check keeps ordinary provider saves free of
// not-found delete faults. Without a credential store there is nothing to
// remove, so the call is a no-op.
func (s *Service) removeGitCredential(ctx context.Context, workspaceID string) {
	if s.gitCredentials == nil {
		return
	}
	id := GitCredentialSecretID(workspaceID)
	exists, err := s.gitCredentials.Exists(ctx, id)
	if err != nil {
		s.logger.Warn("failed to check git credential presence",
			zap.String("workspace_id", workspaceID), zap.Error(err))
		return
	}
	if !exists {
		return
	}
	if err := s.gitCredentials.Delete(ctx, id); err != nil {
		s.logger.Warn("failed to remove git credential",
			zap.String("workspace_id", workspaceID), zap.Error(err))
	}
}

// removeOrphanGitCredential deletes the previous workspace's git credential
// when the install-wide configuration moves to another workspace. Prompt
// Sync stores one configuration install-wide, so the former workspace's
// secret would otherwise outlive the config that authorized it.
func (s *Service) removeOrphanGitCredential(ctx context.Context, prev *Config, req *SetConfigRequest) {
	if prev == nil || prev.WorkspaceID == req.WorkspaceID {
		return
	}
	s.removeGitCredential(ctx, prev.WorkspaceID)
}

// removeGitArtifacts deletes a removed git config's secret and fetch cache.
// Both removals are best-effort: config removal must not fail because
// cleanup could not complete.
func (s *Service) removeGitArtifacts(ctx context.Context, cfg *Config) {
	if cfg == nil || cfg.Provider != reposync.ProviderGit {
		return
	}
	s.removeGitCredential(ctx, cfg.WorkspaceID)
	if s.gitCacheRemover == nil {
		return
	}
	if err := s.gitCacheRemover.RemoveCache(cfg.source()); err != nil {
		s.logger.Warn("failed to remove git fetch cache",
			zap.String("workspace_id", cfg.WorkspaceID), zap.Error(err))
	}
}
