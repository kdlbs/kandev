package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

const (
	MetadataKeyKubernetesSandboxRootKind    = kubeexecutor.MetadataKeySandboxRootKind
	MetadataKeyKubernetesSandboxRootName    = kubeexecutor.MetadataKeySandboxRootName
	MetadataKeyKubernetesSandboxRootUID     = kubeexecutor.MetadataKeySandboxRootUID
	MetadataKeyKubernetesSandboxName        = kubeexecutor.MetadataKeySandboxName
	MetadataKeyKubernetesSandboxUID         = kubeexecutor.MetadataKeySandboxUID
	MetadataKeyKubernetesSandboxCreateNonce = kubeexecutor.MetadataKeySandboxCreateNonce
	MetadataKeyKubernetesSandboxSnapshot    = kubeexecutor.MetadataKeySandboxSnapshot
	MetadataKeyKubernetesSandboxSourceUID   = kubeexecutor.MetadataKeySandboxSourceUID

	kubernetesSandboxKind      = "Sandbox"
	kubernetesSandboxClaimKind = "SandboxClaim"
)

func createKubernetesSandboxRoot(ctx context.Context, roots dynamic.ResourceInterface, desired *unstructured.Unstructured, identity kubeexecutor.ResourceIdentity) (*unstructured.Unstructured, error) {
	root, err := roots.Create(ctx, desired, metav1.CreateOptions{})
	if apierrors.IsAlreadyExists(err) || kubeexecutor.IsAmbiguousCreateError(err) {
		reconcileCtx, cancel := kubernetesAmbiguousCreateContext(ctx)
		defer cancel()
		var lookupErr error
		root, lookupErr = roots.Get(reconcileCtx, desired.GetName(), metav1.GetOptions{})
		if lookupErr != nil {
			return nil, fmt.Errorf("reconcile Sandbox root creation: %w", errors.Join(err, lookupErr))
		}
	} else if err != nil {
		return nil, fmt.Errorf("create Sandbox root: %w", err)
	}
	if err := verifyKubernetesSandboxRootIdentity(root, desired, "", identity); err != nil {
		return nil, err
	}
	return root, verifyKubernetesSandboxRootSpec(root, desired)
}

func verifyKubernetesSandboxRoot(root, desired *unstructured.Unstructured, uid types.UID, identity kubeexecutor.ResourceIdentity) error {
	if err := verifyKubernetesSandboxRootIdentity(root, desired, uid, identity); err != nil {
		return err
	}
	return verifyKubernetesSandboxRootSpec(root, desired)
}

func verifyKubernetesSandboxRootIdentity(root, desired *unstructured.Unstructured, uid types.UID, identity kubeexecutor.ResourceIdentity) error {
	if root == nil || desired == nil || root.GetUID() == "" || (uid != "" && root.GetUID() != uid) ||
		root.GetName() != desired.GetName() || root.GetNamespace() != desired.GetNamespace() ||
		root.GroupVersionKind() != desired.GroupVersionKind() || len(root.GetOwnerReferences()) != 0 {
		return errors.New("kubernetes lifecycle: Sandbox root identity differs from recorded inventory")
	}
	want := desired.GetAnnotations()[kubeexecutor.CreateNonceAnnotation]
	if want == "" || root.GetAnnotations()[kubeexecutor.CreateNonceAnnotation] != want {
		return errors.New("kubernetes lifecycle: Sandbox root creation nonce differs from recorded inventory")
	}
	labels, err := kubeexecutor.OwnershipLabels(identity)
	if err != nil {
		return err
	}
	if err := kubeexecutor.ValidateOwnershipLabels(root.GetLabels(), labels); err != nil {
		return err
	}
	return nil
}

func verifyKubernetesSandboxRootSpec(root, desired *unstructured.Unstructured) error {
	actual, _, err := unstructured.NestedMap(root.Object, "spec")
	if err != nil {
		return err
	}
	want, _, err := unstructured.NestedMap(desired.Object, "spec")
	if err != nil {
		return err
	}
	// Compute transitions may update operatingMode. The admitted blueprint is fixed.
	delete(actual, "operatingMode")
	delete(want, "operatingMode")
	for _, field := range []string{"failedPodPolicy", "shutdownPolicy"} {
		if want[field] == nil && actual[field] == "Retain" {
			delete(actual, field)
		}
	}
	if desired.GetKind() == kubernetesSandboxClaimKind && want["additionalPodMetadata"] == nil {
		if additional, ok := actual["additionalPodMetadata"].(map[string]interface{}); ok && len(additional) == 0 {
			delete(actual, "additionalPodMetadata")
		}
	}
	if lifecycle, ok := actual["lifecycle"].(map[string]interface{}); ok && (len(lifecycle) == 0 || (len(lifecycle) == 1 && lifecycle["shutdownPolicy"] == "Retain")) {
		delete(actual, "lifecycle")
	}
	if !reflect.DeepEqual(actual, want) {
		return errors.New("kubernetes lifecycle: Sandbox root spec differs from the admitted snapshot")
	}
	return nil
}

func verifyKubernetesSandboxController(child, parent metav1.Object, kind schema.GroupVersionKind) error {
	if child.GetUID() == "" || parent.GetUID() == "" || child.GetNamespace() != parent.GetNamespace() {
		return errors.New("kubernetes lifecycle: Sandbox child identity is incomplete")
	}
	owners := child.GetOwnerReferences()
	if len(owners) != 1 {
		return errors.New("kubernetes lifecycle: Sandbox child has ambiguous ownership")
	}
	ref := owners[0]
	if ref.Controller == nil || !*ref.Controller || ref.APIVersion != kind.GroupVersion().String() || ref.Kind != kind.Kind ||
		ref.Name != parent.GetName() || ref.UID != parent.GetUID() {
		return errors.New("kubernetes lifecycle: Sandbox child controller identity differs from inventory")
	}
	return nil
}
