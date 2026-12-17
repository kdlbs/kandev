package kubernetes

import (
	"context"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/stretchr/testify/require"
)

const sandboxProfileManifest = `apiVersion: agents.x-k8s.io/v1beta1
kind: Sandbox
spec:
  podTemplate:
    spec:
      containers:
      - name: kandev-agent
        image: busybox
`

// @covers AC-EXECUTORS-K8S-SANDBOX-001.2
func TestParseSandboxProfileSources(t *testing.T) {
	for _, tc := range []struct {
		name, field, value string
	}{
		{"inline Sandbox", "sandbox_manifest_yaml", sandboxProfileManifest},
		{"inline SandboxTemplate", "sandbox_manifest_yaml", `apiVersion: extensions.agents.x-k8s.io/v1beta1
kind: SandboxTemplate
spec:
  networkPolicyManagement: Unmanaged
  podTemplate:
    spec:
      containers:
      - name: kandev-agent
        image: busybox
`},
		{"template reference", "sandbox_template_name", "team-template"},
		{"pool reference", "sandbox_warm_pool_name", "team-pool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseProfileConfig(map[string]string{
				"platform": "linux/amd64", "workspace_mode": "managed_pvc",
				"workspace_size": "1Gi", "workload_type": "sandbox", tc.field: tc.value,
			})
			require.NoError(t, err)
		})
	}
}

func TestParseSandboxProfileRejectsInvalidSource(t *testing.T) {
	tests := map[string]map[string]string{
		"missing":                    {},
		"implicit managed template":  {"sandbox_manifest_yaml": strings.ReplaceAll(strings.ReplaceAll(sandboxProfileManifest, SandboxAPIVersion, SandboxExtensionsAPIVersion), "kind: Sandbox", "kind: SandboxTemplate")},
		"ambiguous":                  {"sandbox_template_name": "template", "sandbox_warm_pool_name": "pool"},
		"other namespace":            {"sandbox_template_name": "other/template"},
		"operating mode":             {"sandbox_manifest_yaml": sandboxProfileManifest + "  operatingMode: Running\n"},
		"shutdown timer":             {"sandbox_manifest_yaml": sandboxProfileManifest + "  shutdownTime: '2030-01-01T00:00:00Z'\n"},
		"unknown field":              {"sandbox_manifest_yaml": sandboxProfileManifest + "  undocumented: true\n"},
		"extension field on Sandbox": {"sandbox_manifest_yaml": sandboxProfileManifest + "  envVarsInjectionPolicy: Disallowed\n"},
		"read-only workspace":        {"sandbox_template_name": "template", "workspace_access_modes": `["ReadOnlyMany"]`},
		"second document":            {"sandbox_manifest_yaml": sandboxProfileManifest + "---\n{}\n"},
		"controller service":         {"sandbox_manifest_yaml": sandboxProfileManifest + "  service: true\n"},
		"ephemeral workspace":        {"sandbox_template_name": "template", "workspace_mode": "empty_dir", "workspace_size": ""},
	}
	for name, values := range tests {
		t.Run(name, func(t *testing.T) {
			config := map[string]string{
				"platform": "linux/amd64", "workspace_mode": "managed_pvc",
				"workspace_size": "1Gi", "workload_type": "sandbox",
			}
			for key, value := range values {
				config[key] = value
			}
			_, err := ParseProfileConfig(config)
			require.ErrorContains(t, err, "config.sandbox")
		})
	}
}

func TestResolveNamedSandboxTemplateWithNeutralExtensionDefaults(t *testing.T) {
	ctx := context.Background()
	template := sandboxSourceObject(SandboxTemplateKind, "workers", map[string]any{
		"podTemplate":                sandboxWorkerBlueprint(),
		"networkPolicyManagement":    "Unmanaged",
		"envVarsInjectionPolicy":     "Disallowed",
		"volumeClaimTemplatesPolicy": "Disallowed",
	})
	profile := sandboxManagedProfile(t, "sandbox_template_name", "workers")
	client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), template)
	resolved, err := ResolveSandboxSource(ctx, client, "tasks", profile)
	require.NoError(t, err)
	require.EqualValues(t, "workers-uid", resolved.UID)
	require.Equal(t, "busybox", resolved.PodTemplate.Template.Spec.Containers[0].Image)
	_, err = ResolveSandboxSource(ctx, client, "other-namespace", profile)
	require.ErrorContains(t, err, "source does not exist in the configured namespace")
}

func TestResolveSandboxPoolDiscoversPrivateAndColdWorkspace(t *testing.T) {
	for _, cold := range []bool{false, true} {
		worker := sandboxWorkerBlueprint()
		spec := worker["spec"].(map[string]any)
		spec["nodeSelector"] = map[string]any{"kubernetes.io/os": "linux", "kubernetes.io/arch": "amd64"}
		main := spec["containers"].([]any)[0].(map[string]any)
		main["command"] = []any{"sh", "-c"}
		main["args"] = []any{WorkerBootstrapCommand()}
		main["workingDir"] = "/workspace"
		main["ports"] = []any{map[string]any{"name": AgentctlContainerPort, "containerPort": int64(DefaultAgentctlPort), "protocol": "TCP"}}
		main["volumeMounts"] = []any{
			map[string]any{"name": RuntimeVolumeName, "mountPath": RuntimeMountPath},
			map[string]any{"name": AuthVolumeName, "mountPath": AuthMountPath},
			map[string]any{"name": WorkspaceVolumeName, "mountPath": WorkspaceMountPath},
		}
		spec["volumes"] = []any{
			map[string]any{"name": RuntimeVolumeName, "emptyDir": map[string]any{}},
			map[string]any{"name": AuthVolumeName, "emptyDir": map[string]any{"medium": "Memory"}},
		}
		blueprint := map[string]any{"podTemplate": worker, "networkPolicyManagement": "Managed"}
		if cold {
			blueprint["volumeClaimTemplatesPolicy"] = "Allowed"
		} else {
			blueprint["volumeClaimTemplates"] = []any{map[string]any{
				"metadata": map[string]any{"name": WorkspaceVolumeName},
				"spec": map[string]any{
					"accessModes": []any{"ReadWriteOnce"},
					"resources":   map[string]any{"requests": map[string]any{"storage": "1Gi"}},
				},
			}}
		}
		template := sandboxSourceObject(SandboxTemplateKind, "workers", blueprint)
		pool := sandboxSourceObject(SandboxWarmPoolKind, "pool", map[string]any{
			"sandboxTemplateRef": map[string]any{"name": "workers"},
		})
		client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), template, pool)
		profile := sandboxManagedProfile(t, "sandbox_warm_pool_name", "pool")
		resolved, err := ResolveSandboxSource(context.Background(), client, "tasks", profile)
		require.NoError(t, err)
		require.EqualValues(t, "workers-uid", resolved.PoolTemplateUID)
		require.EqualValues(t, "pool-uid", resolved.UID)
		require.Equal(t, cold, resolved.ClaimVolumeTemplates)

		args := main["args"]
		main["args"] = []any{legacyWorkerBootstrapCommand()}
		client = dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), sandboxSourceObject(SandboxTemplateKind, "workers", blueprint), pool)
		_, err = ResolveSandboxSource(context.Background(), client, "tasks", profile)
		require.NoError(t, err, "existing warm-pool templates must remain admissible")
		main["args"] = args

		main["args"] = []any{"echo incompatible"}
		client = dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), sandboxSourceObject(SandboxTemplateKind, "workers", blueprint), pool)
		_, err = ResolveSandboxSource(context.Background(), client, "tasks", profile)
		require.ErrorContains(t, err, "bootstrap command")
		main["args"] = args

		volumes := spec["volumes"].([]any)
		spec["volumes"] = append(volumes, map[string]any{
			"name": "shared-storage",
			"nfs":  map[string]any{"server": "storage.example", "path": "/shared"},
		})
		client = dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), sandboxSourceObject(SandboxTemplateKind, "workers", blueprint), pool)
		_, err = ResolveSandboxSource(context.Background(), client, "tasks", profile)
		require.ErrorContains(t, err, "shared writable storage")
	}
}

func sandboxWorkerBlueprint() map[string]any {
	return map[string]any{"spec": map[string]any{"containers": []any{
		map[string]any{"name": DefaultMainContainerName, "image": "busybox"},
	}}}
}

func sandboxSourceObject(kind, name string, spec map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": SandboxExtensionsAPIVersion, "kind": kind,
		"metadata": map[string]any{"name": name, "namespace": "tasks", "uid": name + "-uid"},
		"spec":     spec,
	}}
}

func sandboxManagedProfile(t *testing.T, field, value string) ProfileConfig {
	t.Helper()
	profile, err := ParseProfileConfig(map[string]string{
		"platform": "linux/amd64", "workload_type": "sandbox", "workspace_mode": "managed_pvc",
		"workspace_size": "1Gi", field: value,
	})
	require.NoError(t, err)
	return profile
}

// @covers AC-EXECUTORS-K8S-SANDBOX-001.1
func TestParseLegacyProfileDefaultsToPod(t *testing.T) {
	profile, err := ParseProfileConfig(map[string]string{
		"platform": "linux/amd64", "pod_template_yaml": validPodTemplate(""),
		"workspace_mode": "empty_dir",
	})
	require.NoError(t, err)
	require.Equal(t, WorkloadTypePod, profile.EffectiveWorkloadType())
}
