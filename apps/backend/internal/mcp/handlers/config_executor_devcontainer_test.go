package handlers

import (
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/stretchr/testify/assert"
)

// The switch makes the daemon build and run what a repository describes. An
// agent must neither turn it on nor drop the operator's choice.
// @covers AC-EXECUTORS-DEVCONTAINER-001.3
func TestOperatorConfigKeysCoverDevcontainer(t *testing.T) {
	assert.Equal(t, lifecycle.MetadataKeyDevcontainer, devcontainerProfileConfigKey)
	assert.Equal(t, lifecycle.MetadataKeyDevcontainerRebuild, devcontainerRebuildProfileConfigKey)

	for _, key := range []string{devcontainerProfileConfigKey, devcontainerRebuildProfileConfigKey} {
		assert.ErrorContains(t, rejectOperatorConfigKeys(map[string]string{key: "true"}), key)
		preserved := preserveOperatorConfigKeys(map[string]string{"image_tag": "x:1"}, map[string]string{key: "set"})
		assert.Equal(t, "set", preserved[key])
	}
}
