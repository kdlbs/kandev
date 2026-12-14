package kubernetes

import (
	"context"
	"fmt"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
)

const (
	sandboxControllerStep = "sandbox.controller"
	sandboxSourceStep     = "sandbox.source"
)

func (h *Handler) testSandboxConnection(
	ctx context.Context, client *agentkubernetes.Client, config agentkubernetes.ExecutorConfig,
	profile agentkubernetes.ProfileConfig, result *TestResult,
) {
	started := time.Now()
	resources := sandboxDiagnosticResources(profile)
	if err := discoverSandboxResources(client.Clientset.Discovery(), resources); err != nil {
		result.addFailedStep("sandbox.discovery", started, "Sandbox API discovery failed", err)
		return
	}
	result.Steps = append(result.Steps, passedSandboxStep("sandbox.discovery", started, "Required Sandbox APIs are installed"))
	step := runPermissionStep(ctx, client.Clientset, config.Namespace, "rbac", sandboxDiagnosticPermissions(profile, resources))
	result.Steps = append(result.Steps, step)
	if !step.Success {
		return
	}
	transport := runPermissionStep(ctx, client.Clientset, config.Namespace, "streaming", streamingPermissions(config.EffectiveTransport()))
	result.Steps = append(result.Steps, transport)
	if !transport.Success {
		return
	}
	dynamicClient, err := client.SandboxClient()
	if err != nil {
		result.addFailedStep(sandboxSourceStep, started, "Sandbox client is unavailable", err)
		return
	}
	h.runSandboxAdmission(ctx, client, dynamicClient, config, profile, result)
}

func (h *Handler) runSandboxAdmission(
	ctx context.Context, client *agentkubernetes.Client, dynamicClient dynamic.Interface, config agentkubernetes.ExecutorConfig,
	profile agentkubernetes.ProfileConfig, result *TestResult,
) {
	started := time.Now()
	source, err := agentkubernetes.ResolveSandboxSource(ctx, dynamicClient, config.Namespace, profile)
	if err != nil {
		result.addFailedStep(sandboxSourceStep, started, "Sandbox source validation failed", err)
		return
	}
	result.Steps = append(result.Steps, passedSandboxStep(sandboxSourceStep, started, "Sandbox source is valid"))
	if source.ClaimVolumeTemplates {
		result.Warnings = append(result.Warnings, agentkubernetes.Warning{
			Path: "config.sandbox_warm_pool_name", Message: "Claim-level workspace storage forces cold provisioning",
		})
	}
	if source.Kind != agentkubernetes.SandboxWarmPoolKind && profile.Workspace.Mode == agentkubernetes.WorkspaceModeExistingClaim {
		runExistingClaimCheck(ctx, client.Clientset, config.Namespace, profile.Workspace.ClaimName, result)
		if !result.Steps[len(result.Steps)-1].Success {
			return
		}
	}
	if err := h.runSandboxControllerProbe(ctx, client, dynamicClient, config, profile, source, result); err != nil {
		result.addFailedStep(sandboxControllerStep, started, "Sandbox reconciliation or worker verification failed", err)
		return
	}
	result.Steps = append(result.Steps, passedSandboxStep(sandboxControllerStep, started, "Sandbox controller reconciled a verified worker"))
	result.Warnings = append(result.Warnings, agentkubernetes.Warning{
		Path: "config.transport", Message: "Sandbox transport is unconfirmed because Kubernetes streaming requests cannot require the verified Pod UID",
	})
}

func sandboxDiagnosticResources(profile agentkubernetes.ProfileConfig) []schema.GroupVersionResource {
	resources := []schema.GroupVersionResource{agentkubernetes.SandboxResource}
	if profile.SandboxTemplateName != "" || profile.SandboxWarmPoolName != "" {
		resources = append(resources, agentkubernetes.SandboxTemplateResource)
	}
	if profile.SandboxWarmPoolName != "" {
		resources = append(resources, agentkubernetes.SandboxWarmPoolResource, agentkubernetes.SandboxClaimResource)
	}
	return resources
}

func discoverSandboxResources(client discovery.DiscoveryInterface, resources []schema.GroupVersionResource) error {
	lists := make(map[schema.GroupVersion]*metav1.APIResourceList)
	for _, resource := range resources {
		version := resource.GroupVersion()
		if lists[version] == nil {
			list, err := client.ServerResourcesForGroupVersion(version.String())
			switch {
			case apierrors.IsNotFound(err):
				return fmt.Errorf("required Sandbox API %s is not installed", version)
			case apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err):
				return fmt.Errorf("required Sandbox API discovery is forbidden for %s", version)
			case err != nil:
				return fmt.Errorf("required Sandbox API discovery failed for %s", version)
			case list == nil:
				return fmt.Errorf("required Sandbox API discovery returned no resources for %s", version)
			}
			lists[version] = list
		}
		if !slices.ContainsFunc(lists[version].APIResources, func(api metav1.APIResource) bool {
			return api.Namespaced && api.Name == resource.Resource
		}) {
			return fmt.Errorf("required namespaced Sandbox API %s is not installed", resource.Resource)
		}
	}
	return nil
}

func sandboxDiagnosticPermissions(profile agentkubernetes.ProfileConfig, resources []schema.GroupVersionResource) []requiredPermission {
	permissions := []requiredPermission{
		{verb: verbGet, resource: resourcePods},
		{verb: verbGet, resource: resourcePersistentClaims},
	}
	for _, resource := range resources {
		verbs := []string{verbGet}
		switch resource {
		case agentkubernetes.SandboxResource:
			verbs = append(verbs, "patch")
			if profile.SandboxWarmPoolName == "" {
				verbs = append(verbs, verbCreate, "delete")
			}
		case agentkubernetes.SandboxClaimResource:
			verbs = append(verbs, verbCreate, "delete")
		}
		for _, verb := range verbs {
			permissions = append(permissions, requiredPermission{group: resource.Group, resource: resource.Resource, verb: verb})
		}
	}
	return permissions
}

func passedSandboxStep(key string, started time.Time, detail string) TestStep {
	return TestStep{Key: key, Success: true, DurationMS: time.Since(started).Milliseconds(), Detail: detail}
}

func sandboxProbeIdentity(name string) agentkubernetes.ResourceIdentity {
	return agentkubernetes.ResourceIdentity{
		ExecutorID: connectionTestIdentity, ProfileID: connectionTestIdentity, InstanceID: name,
		TaskID: connectionTestIdentity, SessionID: name, EnvironmentID: connectionTestIdentity,
	}
}

func buildSandboxControllerProbe(namespace, name string, profile agentkubernetes.ProfileConfig, source *agentkubernetes.ResolvedSandboxSource, result *TestResult) (*unstructured.Unstructured, *corev1.Pod, error) {
	labels, err := agentkubernetes.OwnershipLabels(sandboxProbeIdentity(name))
	if err != nil {
		return nil, nil, err
	}
	root := &unstructured.Unstructured{Object: map[string]any{}}
	root.SetName(name)
	root.SetNamespace(namespace)
	root.SetLabels(labels)
	if err := agentkubernetes.StampCreateNonce(root); err != nil {
		return nil, nil, err
	}
	claims, err := sandboxProbeClaimTemplates(namespace, name, profile, source)
	if err != nil {
		return nil, nil, err
	}
	if source.Kind == agentkubernetes.SandboxWarmPoolKind {
		root.SetAPIVersion(agentkubernetes.SandboxExtensionsAPIVersion)
		root.SetKind(agentkubernetes.SandboxClaimKind)
		root.Object["spec"] = map[string]any{"warmPoolRef": map[string]any{"name": source.Name}}
		return root, nil, setSandboxProbeClaims(root, claims)
	}
	pod, warnings, err := composeSandboxProbePod(namespace, name, profile, source, claims)
	if err != nil {
		return nil, nil, err
	}
	result.Warnings = append(result.Warnings, warnings...)
	root.SetAPIVersion(agentkubernetes.SandboxAPIVersion)
	root.SetKind(agentkubernetes.SandboxKind)
	spec, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&pod.Spec)
	if err != nil {
		return nil, nil, err
	}
	root.Object["spec"] = map[string]any{
		"operatingMode": "Running",
		"podTemplate": map[string]any{
			"metadata": map[string]any{"labels": stringMapObject(pod.Labels), "annotations": stringMapObject(pod.Annotations)},
			"spec":     spec,
		},
	}
	if source.FailedPodPolicy != "" {
		root.Object["spec"].(map[string]any)["failedPodPolicy"] = source.FailedPodPolicy
	}
	return root, pod, setSandboxProbeClaims(root, claims)
}

func sandboxProbeClaimTemplates(namespace, name string, profile agentkubernetes.ProfileConfig, source *agentkubernetes.ResolvedSandboxSource) ([]agentkubernetes.SandboxVolumeClaimTemplate, error) {
	claims := slices.Clone(source.VolumeClaimTemplates)
	if source.Kind == agentkubernetes.SandboxWarmPoolKind {
		if !source.ClaimVolumeTemplates {
			return nil, nil
		}
		claims = nil
	} else if profile.Workspace.Mode != agentkubernetes.WorkspaceModeManagedPVC {
		return claims, nil
	}
	pvc, err := agentkubernetes.BuildPersistentVolumeClaim(profile.Workspace, agentkubernetes.PVCOptions{
		Name: agentkubernetes.WorkspaceVolumeName, Namespace: namespace, Identity: sandboxProbeIdentity(name),
	})
	if err != nil {
		return nil, err
	}
	return append(claims, agentkubernetes.SandboxVolumeClaimTemplate{
		SandboxClaimMetadata: agentkubernetes.SandboxClaimMetadata{Name: pvc.Name},
		Spec:                 pvc.Spec,
	}), nil
}

func setSandboxProbeClaims(root *unstructured.Unstructured, claims []agentkubernetes.SandboxVolumeClaimTemplate) error {
	if len(claims) == 0 {
		return nil
	}
	items := make([]any, 0, len(claims))
	for _, claim := range claims {
		object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&claim)
		if err != nil {
			return err
		}
		items = append(items, object)
	}
	return unstructured.SetNestedSlice(root.Object, items, "spec", "volumeClaimTemplates")
}

func composeSandboxProbePod(namespace, name string, profile agentkubernetes.ProfileConfig, source *agentkubernetes.ResolvedSandboxSource, claims []agentkubernetes.SandboxVolumeClaimTemplate) (*corev1.Pod, []agentkubernetes.Warning, error) {
	pod, warnings, err := agentkubernetes.ComposePod(source.PodTemplate, profile, agentkubernetes.PodOptions{
		Name: name, Namespace: namespace, Identity: sandboxProbeIdentity(name),
		Command: []string{"sh"}, Args: []string{"-c", "while :; do sleep 30; done"},
		WorkingDir: agentkubernetes.WorkspaceMountPath, AgentctlPort: agentkubernetes.DefaultAgentctlPort,
		ManagedPVCName: agentkubernetes.WorkspaceVolumeName + "-" + name,
	})
	if err != nil {
		return nil, nil, err
	}
	// Validate the real claim configuration before substituting isolated probe storage.
	if profile.Workspace.Mode == agentkubernetes.WorkspaceModeExistingClaim {
		for i := range pod.Spec.Volumes {
			volume := &pod.Spec.Volumes[i]
			if volume.Name == agentkubernetes.WorkspaceVolumeName {
				volume.VolumeSource = corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}
			}
		}
	}
	grace := int64(1)
	pod.Spec.TerminationGracePeriodSeconds = &grace
	for _, claim := range claims {
		if claim.Name != agentkubernetes.WorkspaceVolumeName {
			appendSandboxProbePVCVolume(pod, claim.Name)
		}
	}
	return pod, warnings, nil
}

func stringMapObject(values map[string]string) map[string]any {
	object := make(map[string]any, len(values))
	for key, value := range values {
		object[key] = value
	}
	return object
}
