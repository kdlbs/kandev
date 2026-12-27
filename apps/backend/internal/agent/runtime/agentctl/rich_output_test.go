package client

import (
	"testing"

	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestRichOutputRollout(t *testing.T) {
	for _, surface := range []p.Surface{p.SurfaceKanbanTask, p.SurfaceOfficeTask, p.SurfaceExternal, p.SurfaceConfiguration} {
		profile := &p.Context{Surface: surface, BuiltinPackages: &p.BuiltinManifest{}}
		old := &IdentityInfo{Capabilities: []string{p.BuiltinPackagesCapability}}
		require.False(t, SupportsRichOutput(profile, old))
		fresh := &IdentityInfo{Capabilities: []string{p.BuiltinPackagesCapability, p.RichOutputCapability}}
		require.Equal(t, surface == p.SurfaceKanbanTask || surface == p.SurfaceOfficeTask, SupportsRichOutput(profile, fresh))
	}
}
