package kubernetes

import (
	"context"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

type sandboxObjectRef struct {
	Namespace, Name string
	UID             types.UID
}

func (ref sandboxObjectRef) complete() bool {
	return ref.Namespace != "" && ref.Name != "" && ref.UID != ""
}

func (ref sandboxObjectRef) matches(obj *unstructured.Unstructured) bool {
	return obj != nil && ref.complete() && obj.GetNamespace() == ref.Namespace && obj.GetName() == ref.Name && obj.GetUID() == ref.UID
}

func ReadSandboxRoot(ctx context.Context, client dynamic.Interface, metadata map[string]any, identity ResourceIdentity) (dynamic.ResourceInterface, *unstructured.Unstructured, error) {
	value := func(key string) string { s, _ := metadata[key].(string); return s }
	ref := sandboxObjectRef{value("kubernetes_namespace"), value(MetadataKeySandboxRootName), types.UID(value(MetadataKeySandboxRootUID))}
	if client == nil || !ref.complete() {
		return nil, nil, errors.New("incomplete Sandbox root inventory")
	}
	resource := SandboxResource
	switch value(MetadataKeySandboxRootKind) {
	case SandboxKind:
	case SandboxClaimKind:
		resource = SandboxClaimResource
	default:
		return nil, nil, errors.New("unknown Sandbox root kind")
	}
	endpoint := client.Resource(resource).Namespace(ref.Namespace)
	obj, err := endpoint.Get(ctx, ref.Name, metav1.GetOptions{})
	if err != nil {
		return nil, nil, SandboxRootLookupError(err, ref.Name)
	}
	labels, err := OwnershipLabels(identity)
	if err != nil {
		return nil, nil, err
	}
	if !ref.matches(obj) || obj.GetAPIVersion() != resource.GroupVersion().String() || obj.GetKind() != value(MetadataKeySandboxRootKind) ||
		!matchesSandboxRootOwnership(obj, value(MetadataKeySandboxCreateNonce), labels) {
		return nil, nil, errors.New("recorded Sandbox root ownership differs from inventory")
	}
	return endpoint, obj, nil
}

// SandboxRootLookupError distinguishes an absent object from an unavailable API.
func SandboxRootLookupError(err error, name string) error {
	if apierrors.IsNotFound(err) {
		var status apierrors.APIStatus
		if !errors.As(err, &status) || status.Status().Details == nil || status.Status().Details.Name != name {
			return errors.New("recorded root existence was not confirmed by the Sandbox API")
		}
	}
	return err
}

func matchesSandboxRootOwnership(obj *unstructured.Unstructured, nonce string, labels map[string]string) bool {
	return len(obj.GetOwnerReferences()) == 0 && nonce != "" && obj.GetAnnotations()[CreateNonceAnnotation] == nonce &&
		ValidateOwnershipLabels(obj.GetLabels(), labels) == nil
}

func ReadBoundSandbox(ctx context.Context, client dynamic.Interface, root *unstructured.Unstructured, metadata map[string]any) (*unstructured.Unstructured, error) {
	name, _ := metadata[MetadataKeySandboxName].(string)
	uid, _ := metadata[MetadataKeySandboxUID].(string)
	ref := sandboxObjectRef{root.GetNamespace(), name, types.UID(uid)}
	if root.GetKind() == SandboxKind && ref.matches(root) {
		return root, nil
	}
	boundName, _, err := unstructured.NestedString(root.Object, "status", "sandbox", "name")
	if root.GetKind() != SandboxClaimKind || !ref.complete() || err != nil || boundName != name {
		return nil, errors.New("incomplete Sandbox binding")
	}
	obj, err := client.Resource(SandboxResource).Namespace(ref.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	if !ref.matches(obj) || obj.GetAPIVersion() != SandboxAPIVersion || obj.GetKind() != SandboxKind ||
		!sandboxOwnedByClaim(obj, root) {
		return nil, errors.New("recorded Sandbox binding differs from inventory")
	}
	return obj, nil
}

func sandboxOwnedByClaim(obj, claim *unstructured.Unstructured) bool {
	owner := metav1.GetControllerOf(obj)
	return len(obj.GetOwnerReferences()) == 1 && owner != nil && owner.APIVersion == claim.GetAPIVersion() &&
		owner.UID == claim.GetUID() && owner.Kind == SandboxClaimKind && owner.Name == claim.GetName()
}
