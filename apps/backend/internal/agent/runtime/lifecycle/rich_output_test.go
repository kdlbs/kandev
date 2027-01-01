package lifecycle

import (
	"context"
	"encoding/json"
	"testing"

	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestRichOutputPublicationRollout(t *testing.T) {
	profile := builtinDispatchProfile(p.PackageCore)
	req := &ExecutorCreateRequest{TaskID: "task-a", McpProfile: &profile}
	for _, supported := range []bool{false, true, false} {
		capabilities := []string{p.BuiltinPackagesCapability}
		if supported {
			capabilities = append(capabilities, p.RichOutputCapability)
		}
		err := requireBuiltinRemoteHelper(t.Context(), req, func(context.Context) ([]byte, error) {
			return json.Marshal(map[string]any{"capabilities": capabilities, "builtin_mcp_catalog_version": 1})
		})
		require.NoError(t, err)
		require.Equal(t, supported, req.RichOutputPublication)
	}
}
