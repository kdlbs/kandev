package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
)

func (h *Handler) runSandboxControllerProbe(
	ctx context.Context, client *agentkubernetes.Client, dynamicClient dynamic.Interface,
	config agentkubernetes.ExecutorConfig, profile agentkubernetes.ProfileConfig, source *agentkubernetes.ResolvedSandboxSource, result *TestResult,
) (probeErr error) {
	name := "kandev-sandbox-probe-" + uuid.NewString()
	desired, expectedPod, err := buildSandboxControllerProbe(config.Namespace, name, profile, source, result)
	if err != nil {
		return err
	}
	resource := agentkubernetes.SandboxResource
	if desired.GetKind() == agentkubernetes.SandboxClaimKind {
		resource = agentkubernetes.SandboxClaimResource
	}
	endpoint := dynamicClient.Resource(resource).Namespace(config.Namespace)
	cleanup, err := h.recordSandboxProbeCleanup(client, config, desired)
	if err != nil {
		return err
	}
	root, err := createSandboxProbe(ctx, endpoint, desired)
	if err != nil {
		return err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sandboxProbeCleanupTimeout)
		defer cancel()
		if err := deleteSandboxProbe(cleanupCtx, endpoint, root); err != nil {
			probeErr = errors.Join(probeErr, errors.New("could not confirm Sandbox probe cleanup"))
			return
		}
		if cleanup != nil {
			h.probeCleanups.forget(root.GetName())
		}
	}()
	if cleanup != nil {
		cleanup.UID = root.GetUID()
		if err := h.probeCleanups.save(*cleanup); err != nil {
			return errors.New("could not record Sandbox probe UID for cleanup")
		}
	}
	ready, err := waitForSandboxProbe(ctx, endpoint, root)
	if err != nil {
		return err
	}
	sandbox, err := sandboxProbeBinding(ctx, dynamicClient, ready)
	if err != nil {
		return err
	}
	if expectedPod == nil {
		expectedPod = expectedPoolProbePod(sandbox, source)
	}
	pod, err := verifySandboxProbePod(ctx, client, sandbox, expectedPod, profile.MainContainer)
	if err != nil {
		return err
	}
	return confirmSandboxProbePod(ctx, client, pod)
}

func confirmSandboxProbePod(ctx context.Context, client *agentkubernetes.Client, pod *corev1.Pod) error {
	current, err := client.Clientset.CoreV1().Pods(pod.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
	if err != nil || current == nil || current.Namespace != pod.Namespace ||
		current.Name != pod.Name || current.UID != pod.UID || current.DeletionTimestamp != nil {
		return errors.New("probe Pod changed before verification")
	}
	return nil
}

func createSandboxProbe(ctx context.Context, endpoint dynamic.ResourceInterface, desired *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	root, err := endpoint.Create(ctx, desired, metav1.CreateOptions{})
	switch {
	case apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err):
		return nil, errors.New("permission to create the Sandbox probe is denied")
	case agentkubernetes.IsAmbiguousCreateError(err) || apierrors.IsAlreadyExists(err):
		return reconcileSandboxProbe(ctx, endpoint, desired)
	case err != nil:
		return nil, errors.New("could not create Sandbox probe")
	case !sameSandboxProbe(root, desired):
		return nil, errors.New("could not verify Sandbox probe ownership")
	}
	return root, nil
}

func reconcileSandboxProbe(ctx context.Context, endpoint dynamic.ResourceInterface, desired *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	reconcile, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	var root *unstructured.Unstructured
	err := wait.PollUntilContextCancel(reconcile, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		current, err := endpoint.Get(ctx, desired.GetName(), metav1.GetOptions{})
		if err != nil {
			if apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
				return false, err
			}
			return false, nil
		}
		if !sameSandboxProbe(current, desired) {
			return false, errors.New("could not verify Sandbox probe ownership")
		}
		root = current
		return true, nil
	})
	if err != nil {
		return nil, fmt.Errorf("could not reconcile Sandbox probe %q: %w", desired.GetName(), err)
	}
	return root, nil
}

func sameSandboxProbe(actual, expected *unstructured.Unstructured) bool {
	nonce := expected.GetAnnotations()[agentkubernetes.CreateNonceAnnotation]
	return actual != nil && actual.GetUID() != "" && nonce != "" &&
		(expected.GetUID() == "" || actual.GetUID() == expected.GetUID()) &&
		actual.GetNamespace() == expected.GetNamespace() && actual.GetName() == expected.GetName() &&
		actual.GetAPIVersion() == expected.GetAPIVersion() && actual.GetKind() == expected.GetKind() &&
		len(actual.GetOwnerReferences()) == 0 &&
		actual.GetAnnotations()[agentkubernetes.CreateNonceAnnotation] == nonce &&
		agentkubernetes.ValidateOwnershipLabels(actual.GetLabels(), expected.GetLabels()) == nil
}

func deleteSandboxProbe(ctx context.Context, endpoint dynamic.ResourceInterface, root *unstructured.Unstructured) error {
	uid := root.GetUID()
	foreground := metav1.DeletePropagationForeground
	err := endpoint.Delete(ctx, root.GetName(), metav1.DeleteOptions{
		Preconditions: &metav1.Preconditions{UID: &uid}, PropagationPolicy: &foreground,
	})
	err = agentkubernetes.SandboxRootLookupError(err, root.GetName())
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		current, err := endpoint.Get(ctx, root.GetName(), metav1.GetOptions{})
		err = agentkubernetes.SandboxRootLookupError(err, root.GetName())
		if apierrors.IsNotFound(err) || (err == nil && current.GetUID() != uid) {
			return nil
		}
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func waitForSandboxProbe(ctx context.Context, endpoint dynamic.ResourceInterface, root *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	current := root
	lastCondition := "none reported"
	for {
		if !sameSandboxProbe(current, root) || current.GetDeletionTimestamp() != nil || current.GetGeneration() != root.GetGeneration() {
			return nil, errors.New("reconciliation changed the Sandbox probe identity")
		}
		ready, condition := sandboxProbeReady(current)
		if ready {
			return current, nil
		}
		if condition != "" {
			lastCondition = condition
		}
		select {
		case <-ctx.Done():
			return nil, sandboxProbeTimeout(lastCondition)
		case <-ticker.C:
		}
		var err error
		current, err = endpoint.Get(ctx, root.GetName(), metav1.GetOptions{})
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
				return nil, sandboxProbeTimeout(lastCondition)
			}
			return nil, errors.New("the Sandbox controller health is unconfirmed because probe status could not be read")
		}
	}
}

func sandboxProbeTimeout(lastCondition string) error {
	return fmt.Errorf("the Sandbox controller health is unconfirmed after reconciliation timed out (last Ready condition %s)", lastCondition)
}

func sandboxProbeReady(object *unstructured.Unstructured) (bool, string) {
	conditions, _, _ := unstructured.NestedSlice(object.Object, "status", "conditions")
	for _, item := range conditions {
		condition, ok := item.(map[string]any)
		if !ok || condition["type"] != "Ready" {
			continue
		}
		generation, present, _ := unstructured.NestedInt64(condition, "observedGeneration")
		if !present || generation != object.GetGeneration() {
			continue
		}
		status, _ := condition["status"].(string)
		reason, _ := condition["reason"].(string)
		ready := status == string(corev1.ConditionTrue)
		if !ready && status != string(corev1.ConditionFalse) && status != string(corev1.ConditionUnknown) {
			return false, ""
		}
		if len(reason) > 64 || len(validation.IsValidLabelValue(reason)) != 0 {
			reason = ""
		}
		if reason != "" {
			status += " (" + reason + ")"
		}
		return ready, status
	}
	return false, ""
}

func sandboxProbeBinding(ctx context.Context, client dynamic.Interface, root *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	if root.GetKind() == agentkubernetes.SandboxKind {
		return root, nil
	}
	name, _, _ := unstructured.NestedString(root.Object, "status", "sandbox", "name")
	if name == "" {
		return nil, errors.New("the SandboxClaim probe did not bind a Sandbox")
	}
	sandbox, err := client.Resource(agentkubernetes.SandboxResource).Namespace(root.GetNamespace()).Get(ctx, name, metav1.GetOptions{})
	if err != nil || sandbox.GetName() != name || sandbox.GetNamespace() != root.GetNamespace() ||
		sandbox.GetAPIVersion() != agentkubernetes.SandboxAPIVersion || sandbox.GetKind() != agentkubernetes.SandboxKind ||
		sandbox.GetUID() == "" || sandbox.GetDeletionTimestamp() != nil || !hasExactControllerOwner(sandbox, root) {
		return nil, errors.New("could not verify the SandboxClaim probe binding")
	}
	if ready, _ := sandboxProbeReady(sandbox); !ready {
		return nil, errors.New("the SandboxClaim bound a Sandbox without current Ready status")
	}
	return sandbox, nil
}

func hasExactControllerOwner(child metav1.Object, parent *unstructured.Unstructured) bool {
	refs := child.GetOwnerReferences()
	owner := metav1.GetControllerOf(child)
	return len(refs) == 1 && owner != nil && owner.UID == parent.GetUID() &&
		owner.APIVersion == parent.GetAPIVersion() && owner.Kind == parent.GetKind() && owner.Name == parent.GetName()
}

func expectedPoolProbePod(sandbox *unstructured.Unstructured, source *agentkubernetes.ResolvedSandboxSource) *corev1.Pod {
	template := source.PodTemplate.Template.DeepCopy()
	pod := &corev1.Pod{ObjectMeta: template.ObjectMeta, Spec: template.Spec}
	pod.Name, pod.Namespace = sandbox.GetName(), sandbox.GetNamespace()
	pod.Spec.RestartPolicy = corev1.RestartPolicyAlways
	if pod.Spec.AutomountServiceAccountToken == nil {
		disallow := false
		pod.Spec.AutomountServiceAccountToken = &disallow
	}
	claimNames := []string{}
	for _, volume := range source.VolumeClaimTemplates {
		claimNames = append(claimNames, volume.Name)
	}
	if source.ClaimVolumeTemplates {
		claimNames = append(claimNames, agentkubernetes.WorkspaceVolumeName)
	}
	for _, name := range claimNames {
		appendSandboxProbePVCVolume(pod, name)
	}
	return pod
}

func appendSandboxProbePVCVolume(pod *corev1.Pod, name string) {
	pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{
		Name: name, VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: name + "-" + pod.Name},
		},
	})
}

func verifySandboxProbePod(ctx context.Context, client *agentkubernetes.Client, sandbox *unstructured.Unstructured, expected *corev1.Pod, mainContainer string) (*corev1.Pod, error) {
	pod, err := client.Clientset.CoreV1().Pods(sandbox.GetNamespace()).Get(ctx, sandbox.GetName(), metav1.GetOptions{})
	if err != nil || pod.UID == "" || pod.DeletionTimestamp != nil || !hasExactControllerOwner(pod, sandbox) {
		return nil, errors.New("probe Pod ownership could not be verified")
	}
	observed := pod.DeepCopy()
	observed.OwnerReferences = nil
	if !matchesStreamingProbePod(observed, expected, mainContainer) ||
		!reflect.DeepEqual(observed.Spec.RuntimeClassName, expected.Spec.RuntimeClassName) ||
		!sandboxProbeContainerImageMatches(observed, expected, mainContainer) {
		return nil, errors.New("probe Pod changed from the admitted worker")
	}
	ready, err := streamingProbePodReady(pod, mainContainer)
	if err != nil || !ready {
		return nil, errors.New("probe main container is not running")
	}
	return pod, nil
}

func sandboxProbeContainerImageMatches(pod, expected *corev1.Pod, name string) bool {
	matches := func(container corev1.Container) bool { return container.Name == name }
	actualIndex := slices.IndexFunc(pod.Spec.Containers, matches)
	expectedIndex := slices.IndexFunc(expected.Spec.Containers, matches)
	return actualIndex >= 0 && expectedIndex >= 0 &&
		pod.Spec.Containers[actualIndex].Image == expected.Spec.Containers[expectedIndex].Image
}
