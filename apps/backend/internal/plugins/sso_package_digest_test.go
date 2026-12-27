package plugins

import (
	"testing"

	"github.com/stretchr/testify/require"

	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
)

func TestSSOV2PackageDigestTracksLoadedIdentity(t *testing.T) {
	h := newSSOV2Harness(t, &ssoV2TestPlugin{})
	digest, err := h.svc.SSOV2PackageDigest(h.record.ID)
	require.NoError(t, err)
	require.Equal(t, h.binding.PackageDigest, digest)

	h.rt.setLoaded(pluginruntime.LoadedIdentity{
		PluginID: h.record.ID, Generation: 8, PackageDigest: "replacement-package-digest",
	}, true)
	digest, err = h.svc.SSOV2PackageDigest(h.record.ID)
	require.NoError(t, err)
	require.Equal(t, "replacement-package-digest", digest)

	h.rt.setLoaded(pluginruntime.LoadedIdentity{}, false)
	_, err = h.svc.SSOV2PackageDigest(h.record.ID)
	require.ErrorIs(t, err, ErrSSOV2Unavailable)
}
