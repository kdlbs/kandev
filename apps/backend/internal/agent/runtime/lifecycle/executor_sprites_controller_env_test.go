package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSpriteControllerLaunchEnv(t *testing.T) {
	executor := &SpritesExecutor{}
	req := &ExecutorCreateRequest{
		StateLayout:       string(models.TaskSessionStateLayoutDurableStateV1),
		Env:               map[string]string{"AGENTCTL_AUTH_TOKEN": "untrusted"},
		TaskEnvironmentID: "owner",
	}
	_, err := executor.spriteControllerLaunchEnv(req)
	require.Error(t, err)
	req.Metadata = map[string]any{MetadataKeySpritesControlToken: "saved-token"}
	env, err := executor.spriteControllerLaunchEnv(req)
	require.NoError(t, err)
	values := spriteEnvironmentValues(env)
	require.Equal(t, "saved-token", values["AGENTCTL_AUTH_TOKEN"])
	require.Equal(t, "owner", values["AGENTCTL_DURABLE_STATE_OWNER"])
}
