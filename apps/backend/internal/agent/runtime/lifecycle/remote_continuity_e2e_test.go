//go:build remote_continuity_e2e

package lifecycle

import "testing"

func TestRemoteContinuityHostRestart(t *testing.T) {
	providers := []remoteContinuityProviderSpec{
		{Name: "SSH", EnvKey: "SSH", ExecutorType: "ssh", Journaled: true, PersistentFiles: true},
		{Name: "RemoteDocker", EnvKey: "REMOTE_DOCKER", ExecutorType: "remote_docker", Journaled: true, PersistentFiles: true},
		{Name: "KubernetesManagedPVC", EnvKey: "KUBERNETES_MANAGED_PVC", ExecutorType: "k8s", Journaled: true, PersistentFiles: true},
		{Name: "KubernetesExistingClaim", EnvKey: "KUBERNETES_EXISTING_CLAIM", ExecutorType: "k8s", Journaled: true, PersistentFiles: true},
		{Name: "KubernetesEphemeral", EnvKey: "KUBERNETES_EPHEMERAL", ExecutorType: "k8s", Journaled: false, PersistentFiles: false},
		{Name: "PluginFixture", EnvKey: "PLUGIN_FIXTURE", ExecutorType: "plugin_remote", Journaled: true, PersistentFiles: true, PluginFixture: true},
	}
	for _, provider := range providers {
		t.Run(provider.Name, func(t *testing.T) {
			requireRemoteContinuityHarness(t, provider)
			runRemoteContinuityRestartTrials(t, provider)
			runRemoteContinuityAbsentWorkerScenario(t, provider)
			runRemoteContinuityExplicitStopScenario(t, provider)
			runRemoteContinuityRestartNoDispatchScenario(t, provider)
		})
	}
}
