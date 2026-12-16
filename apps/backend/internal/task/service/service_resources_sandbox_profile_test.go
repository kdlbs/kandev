package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// @covers AC-EXECUTORS-K8S-SANDBOX-001.2
func TestAdminCanPersistSandboxProfileSource(t *testing.T) {
	svc, _, _ := createTestService(t)
	profile := createKubernetesProfile(t, svc)
	ctx := kubernetesAdminContext()
	podTemplate := `
  podTemplate:
    spec:
      containers:
      - name: kandev-agent
        image: busybox
`
	for _, test := range []struct {
		name  string
		field string
		value string
	}{
		{"Sandbox", "sandbox_manifest_yaml", "apiVersion: agents.x-k8s.io/v1beta1\nkind: Sandbox\nspec:" + podTemplate},
		{"SandboxTemplate", "sandbox_manifest_yaml", "apiVersion: extensions.agents.x-k8s.io/v1beta1\nkind: SandboxTemplate\nspec:\n  networkPolicyManagement: Unmanaged" + podTemplate},
		{"named template", "sandbox_template_name", "team-template"},
		{"named pool", "sandbox_warm_pool_name", "team-pool"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := map[string]string{
				"platform": "linux/amd64", "workload_type": "sandbox",
				"workspace.mode": "managed_pvc", "workspace.size": "1Gi",
				test.field: test.value,
			}
			_, err := svc.UpdateExecutorProfile(ctx, profile.ID, &UpdateExecutorProfileRequest{Config: config})
			require.NoError(t, err)
			persisted, err := svc.GetExecutorProfile(ctx, profile.ID)
			require.NoError(t, err)
			require.Equal(t, config, persisted.Config)
		})
	}
}
