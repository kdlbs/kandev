package executor

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type kubernetesCloneURLCapabilities struct{ mockCapabilities }

func (c *kubernetesCloneURLCapabilities) RequiresCloneURL(executorType string) bool {
	return executorType == string(models.ExecutorTypeKubernetes) || c.mockCapabilities.RequiresCloneURL(executorType)
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.4
func TestQuickChatKubernetesRepositoryRequestRequiresCloneURL(t *testing.T) {
	for _, remoteURL := range []string{"", "https://git.example.test/team/context.git"} {
		t.Run(remoteURL, func(t *testing.T) {
			e := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
			e.capabilities = &kubernetesCloneURLCapabilities{}
			source := t.TempDir()
			req := &LaunchAgentRequest{TaskID: "quick-chat"}
			task := &v1.Task{ID: "quick-chat", WorkspaceID: "workspace-1", IsEphemeral: true}
			info := &repoInfo{RepositoryID: "context", RepositoryPath: source, BaseBranch: "context", Repository: &models.Repository{ID: "context", Name: "context", LocalPath: source, RemoteURL: remoteURL}}
			cfg := executorConfig{ExecutorID: "cluster", ExecutorType: string(models.ExecutorTypeKubernetes)}
			_, err := e.applyRepositoryConfig(req, task, info, cfg, nil)
			if remoteURL == "" {
				require.ErrorIs(t, err, ErrNoCloneURL, "an existing host directory cannot substitute for Kubernetes clone identity")
				require.Empty(t, req.RepositoryURL)
			} else {
				require.NoError(t, err)
				require.Equal(t, remoteURL, req.RepositoryURL)
				require.Equal(t, "context", req.BaseBranch)
			}
		})
	}
}
