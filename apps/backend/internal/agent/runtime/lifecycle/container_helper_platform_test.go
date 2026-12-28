package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/common/config"
)

// TestLocalContainerHelperMatchesImage covers the helper of a local container.
// An amd64 helper cannot run in an arm64 container without emulation.
// A containerd image store reports no architecture for a multi-platform image
// that lacks the daemon's own variant.
//
// @covers AC-EXECUTORS-LOCAL-DOCKER-004.1
// @covers AC-EXECUTORS-LOCAL-DOCKER-004.2
// @covers AC-EXECUTORS-LOCAL-DOCKER-004.3
// @covers AC-EXECUTORS-LOCAL-DOCKER-004.4
func TestLocalContainerHelperMatchesImage(t *testing.T) {
	architectures := map[string]string{"native": "arm64", "emulated": "amd64", "other": "386", "unreported": ""}
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		name := strings.TrimSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "/images/")+len("/images/"):], "/json")
		arch, ok := architectures[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"No such image: ` + name + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"Os":"linux","Architecture":"` + arch + `"}`))
	}))
	t.Cleanup(daemon.Close)
	client, err := docker.NewClient(config.DockerConfig{
		Host:       "tcp://" + strings.TrimPrefix(daemon.URL, "http://"),
		APIVersion: "1.44",
	}, newTestDockerLogger())
	require.NoError(t, err)

	helpers := t.TempDir()
	for _, arch := range []string{"AMD64", "ARM64"} {
		path := filepath.Join(helpers, arch)
		require.NoError(t, os.WriteFile(path, nil, 0o755))
		t.Setenv("KANDEV_AGENTCTL_LINUX_"+arch+"_BINARY", path)
	}
	cm := NewContainerManager(client, t.TempDir(), newTestDockerLogger())

	for image, helper := range map[string]string{"native": "ARM64", "emulated": "AMD64", "other": "AMD64", "unreported": "AMD64"} {
		got, err := cm.buildContainerConfigWithContext(context.Background(), ContainerConfig{
			AgentConfig: newConfigStubAgent(), InstanceID: "0123456789abcdef", ImageTagOverride: image,
		})
		require.NoError(t, err, image)
		require.Contains(t, mountPairs(got.Mounts),
			filepath.Join(helpers, helper)+"->"+remoteAgentctlExecutablePath+":ro", image)
	}

	_, err = cm.buildContainerConfigWithContext(context.Background(), ContainerConfig{
		AgentConfig: newConfigStubAgent(), InstanceID: "0123456789abcdef", ImageTagOverride: "missing",
	})
	require.ErrorContains(t, err, "No such image: missing")

	t.Setenv("KANDEV_AGENTCTL_LINUX_ARM64_BINARY", filepath.Join(helpers, "absent"))
	_, err = cm.buildContainerConfigWithContext(context.Background(), ContainerConfig{
		AgentConfig: newConfigStubAgent(), InstanceID: "0123456789abcdef", ImageTagOverride: "native",
	})
	require.ErrorContains(t, err, "KANDEV_AGENTCTL_LINUX_ARM64_BINARY")
}
