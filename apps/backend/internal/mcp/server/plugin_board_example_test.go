package mcp

import (
	"testing"

	"github.com/kandev/kandev/internal/plugins"
)

func TestPluginBoardExampleMatchesRecipeSource(t *testing.T) {
	if pluginBoardExample != plugins.TasksBoardExampleSource {
		t.Fatalf("plugin board example drifted from plugins.TasksBoardExampleSource:\n%s", pluginBoardExample)
	}
}
