package kubernetes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"sigs.k8s.io/yaml"
)

const (
	SandboxKind                 = "Sandbox"
	SandboxTemplateKind         = "SandboxTemplate"
	SandboxWarmPoolKind         = "SandboxWarmPool"
	SandboxClaimKind            = "SandboxClaim"
	SandboxAPIVersion           = "agents.x-k8s.io/v1beta1"
	SandboxExtensionsAPIVersion = "extensions.agents.x-k8s.io/v1beta1"
	sandboxManifestField        = "config.sandbox_manifest_yaml"
	sandboxTemplateField        = "config.sandbox_template_name"
	sandboxPoolField            = "config.sandbox_warm_pool_name"
	sandboxPolicyDisallowed     = "Disallowed"
)

var (
	SandboxResource         = schema.GroupVersionResource{Group: "agents.x-k8s.io", Version: "v1beta1", Resource: "sandboxes"}
	SandboxTemplateResource = schema.GroupVersionResource{Group: "extensions.agents.x-k8s.io", Version: "v1beta1", Resource: "sandboxtemplates"}
	SandboxClaimResource    = SandboxTemplateResource.GroupVersion().WithResource("sandboxclaims")
	SandboxWarmPoolResource = SandboxTemplateResource.GroupVersion().WithResource("sandboxwarmpools")
)

type SandboxVolumeClaimTemplate struct {
	SandboxClaimMetadata `json:"metadata"`
	Spec                 corev1.PersistentVolumeClaimSpec `json:"spec"`
}

type SandboxClaimMetadata struct {
	Name        string            `json:"name"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

type ResolvedSandboxSource struct {
	Kind                 string
	Name                 string
	UID                  types.UID
	PodTemplate          *corev1.PodTemplate
	VolumeClaimTemplates []SandboxVolumeClaimTemplate
	PoolTemplateUID      types.UID
	PoolTemplateName     string
	ClaimVolumeTemplates bool
	FailedPodPolicy      string
	BlueprintHash        string
}

type sandboxBlueprint struct {
	PodTemplate                corev1.PodTemplateSpec       `json:"podTemplate"`
	VolumeClaimTemplates       []SandboxVolumeClaimTemplate `json:"volumeClaimTemplates,omitempty"`
	Service                    bool                         `json:"service,omitempty"`
	FailedPodPolicy            string                       `json:"failedPodPolicy,omitempty"`
	NetworkPolicy              *sandboxNetworkPolicy        `json:"networkPolicy,omitempty"`
	NetworkPolicyManagement    string                       `json:"networkPolicyManagement,omitempty"`
	EnvVarsInjectionPolicy     string                       `json:"envVarsInjectionPolicy,omitempty"`
	VolumeClaimTemplatesPolicy string                       `json:"volumeClaimTemplatesPolicy,omitempty"`
}

type sandboxNetworkPolicy struct {
	Ingress []networkingv1.NetworkPolicyIngressRule `json:"ingress,omitempty"`
	Egress  []networkingv1.NetworkPolicyEgressRule  `json:"egress,omitempty"`
}

type sandboxManifest struct {
	metav1.TypeMeta `json:",inline"`
	Metadata        map[string]json.RawMessage `json:"metadata,omitempty"`
	Spec            sandboxBlueprint           `json:"spec"`
}

func (c ProfileConfig) sandboxSourceCount() int {
	count := 0
	for _, value := range []string{c.SandboxManifestYAML, c.SandboxTemplateName, c.SandboxWarmPoolName} {
		if strings.TrimSpace(value) != "" {
			count++
		}
	}
	return count
}

func (c ProfileConfig) validateSandbox() error {
	if err := c.validateSandboxSourceSelection(); err != nil {
		return err
	}
	if strings.TrimSpace(c.SandboxManifestYAML) == "" {
		return nil
	}
	_, err := parseInlineSandbox(c)
	return err
}

func (c ProfileConfig) validateSandboxSourceSelection() error {
	if c.sandboxSourceCount() != 1 {
		return fieldError("config.sandbox_source", "select exactly one Sandbox manifest, template or warm pool")
	}
	if c.Workspace.Mode == WorkspaceModeEmptyDir {
		return fieldError("config.sandbox_source", "requires a persistent workspace")
	}
	if c.SandboxWarmPoolName != "" && c.Workspace.Mode != WorkspaceModeManagedPVC {
		return fieldError(sandboxPoolField, "requires a private managed workspace")
	}
	if err := c.Workspace.validate(); err != nil {
		return err
	}
	if c.Workspace.Mode == WorkspaceModeManagedPVC && !slices.ContainsFunc(c.Workspace.AccessModes, func(mode string) bool {
		return writableSandboxAccessMode(corev1.PersistentVolumeAccessMode(mode))
	}) {
		return fieldError("config.sandbox_source", "requires a writable workspace")
	}
	for _, ref := range []struct{ field, name string }{
		{sandboxTemplateField, c.SandboxTemplateName},
		{sandboxPoolField, c.SandboxWarmPoolName},
	} {
		if ref.name != "" && len(validation.IsDNS1123Subdomain(ref.name)) != 0 {
			return fieldError(ref.field, "must be a Kubernetes resource name in the configured namespace")
		}
	}
	return nil
}

func parseInlineSandbox(profile ProfileConfig) (*ResolvedSandboxSource, error) {
	raw := profile.SandboxManifestYAML
	if len(raw) > MaxPodTemplateBytes {
		return nil, fieldError(sandboxManifestField, "must not exceed 256 KiB")
	}
	var manifest sandboxManifest
	if requireSingleYAMLDocument(raw) != nil || yaml.UnmarshalStrict([]byte(raw), &manifest) != nil {
		return nil, fieldError(sandboxManifestField, "must be one strict Sandbox or SandboxTemplate YAML document without lifecycle, status or operating mode")
	}
	switch {
	case manifest.APIVersion == SandboxAPIVersion && manifest.Kind == SandboxKind:
		if spec := manifest.Spec; spec.NetworkPolicy != nil || spec.NetworkPolicyManagement != "" ||
			spec.EnvVarsInjectionPolicy != "" || spec.VolumeClaimTemplatesPolicy != "" {
			return nil, fieldError(sandboxManifestField, "Sandbox extension policies require a SandboxTemplate")
		}
	case manifest.APIVersion == SandboxExtensionsAPIVersion && manifest.Kind == SandboxTemplateKind:
		if manifest.Spec.NetworkPolicyManagement != "Unmanaged" {
			return nil, fieldError(sandboxManifestField, "inline SandboxTemplate requires explicit Unmanaged network policy management")
		}
	default:
		return nil, fieldError(sandboxManifestField, "must be a Sandbox or SandboxTemplate using the v1beta1 API")
	}
	if len(manifest.Metadata) != 0 {
		return nil, fieldError(sandboxManifestField, "top-level metadata is reserved for Kandev")
	}
	source := &ResolvedSandboxSource{Kind: manifest.Kind}
	return source, applySandboxBlueprint(source, manifest.Spec, profile, sandboxManifestField)
}

func (c *Client) SandboxClient() (dynamic.Interface, error) {
	if c == nil || c.RESTConfig == nil {
		return nil, errors.New("missing Kubernetes Sandbox client configuration")
	}
	client, err := dynamic.NewForConfig(c.RESTConfig)
	if err != nil {
		return nil, sanitizeClientError("create Sandbox client", err)
	}
	return client, nil
}

func ResolveSandboxSource(ctx context.Context, client dynamic.Interface, namespace string, profile ProfileConfig) (*ResolvedSandboxSource, error) {
	if profile.EffectiveWorkloadType() != WorkloadTypeSandbox {
		return nil, fieldError("config.workload_type", "must select the Sandbox workload")
	}
	if err := profile.validateSandboxSourceSelection(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(profile.SandboxManifestYAML) != "" {
		return parseInlineSandbox(profile)
	}
	if client == nil {
		return nil, errors.New("missing Kubernetes Sandbox client")
	}
	source := &ResolvedSandboxSource{Kind: SandboxTemplateKind, Name: profile.SandboxTemplateName}
	field := sandboxTemplateField
	templateName := source.Name
	if profile.SandboxWarmPoolName != "" {
		field = sandboxPoolField
		pool, err := readSandboxSource(ctx, client, SandboxWarmPoolResource, namespace, profile.SandboxWarmPoolName, field)
		if err != nil {
			return nil, err
		}
		templateName, _, err = unstructured.NestedString(pool.Object, "spec", "sandboxTemplateRef", "name")
		if err != nil || len(validation.IsDNS1123Subdomain(templateName)) != 0 {
			return nil, fieldError(field, "pool must reference a valid SandboxTemplate in the configured namespace")
		}
		source.Kind, source.Name, source.UID = SandboxWarmPoolKind, pool.GetName(), pool.GetUID()
	}
	template, err := readSandboxSource(ctx, client, SandboxTemplateResource, namespace, templateName, field)
	if err != nil {
		return nil, err
	}
	blueprint, err := decodeSandboxBlueprint(template, field)
	if err != nil {
		return nil, err
	}
	if source.Kind == SandboxWarmPoolKind {
		source.PoolTemplateUID = template.GetUID()
		source.PoolTemplateName = template.GetName()
	} else {
		source.UID = template.GetUID()
	}
	return source, applySandboxBlueprint(source, blueprint, profile, field)
}

func readSandboxSource(ctx context.Context, client dynamic.Interface, resource schema.GroupVersionResource, namespace, name, field string) (*unstructured.Unstructured, error) {
	object, err := client.Resource(resource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil, fieldError(field, "source does not exist in the configured namespace")
	case apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err):
		return nil, fieldError(field, "access to the source is denied")
	case err != nil:
		return nil, fieldError(field, "source lookup failed")
	}
	if object == nil || object.GetAPIVersion() != resource.GroupVersion().String() || object.GetName() != name || object.GetNamespace() != namespace || object.GetUID() == "" || object.GetDeletionTimestamp() != nil {
		return nil, fieldError(field, "source identity could not be verified")
	}
	return object, nil
}

func decodeSandboxBlueprint(template *unstructured.Unstructured, field string) (sandboxBlueprint, error) {
	var blueprint sandboxBlueprint
	raw, err := json.Marshal(template.Object["spec"])
	if err != nil || yaml.UnmarshalStrict(raw, &blueprint) != nil {
		return blueprint, fieldError(field, "SandboxTemplate uses unsupported blueprint fields")
	}
	return blueprint, nil
}

func applySandboxBlueprint(source *ResolvedSandboxSource, blueprint sandboxBlueprint, profile ProfileConfig, field string) error {
	source.PodTemplate = &corev1.PodTemplate{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PodTemplate"},
		Template: blueprint.PodTemplate,
	}
	source.VolumeClaimTemplates = blueprint.VolumeClaimTemplates
	source.FailedPodPolicy = blueprint.FailedPodPolicy
	if blueprint.FailedPodPolicy != "" && blueprint.FailedPodPolicy != "Retain" && blueprint.FailedPodPolicy != "Recreate" {
		return fieldError(field, "unsupported failed Pod policy")
	}
	if blueprint.Service {
		return fieldError(field, "a Sandbox Service is not supported")
	}
	raw, err := json.Marshal(blueprint)
	if err != nil {
		return fieldError(field, "Sandbox blueprint could not be snapshotted")
	}
	hash := sha256.Sum256(raw)
	source.BlueprintHash = hex.EncodeToString(hash[:])
	if source.Kind == SandboxWarmPoolKind {
		return validateSandboxPool(source, blueprint, profile, field)
	}
	return validateDirectSandboxBlueprint(source, blueprint, profile, field)
}

func validateDirectSandboxBlueprint(source *ResolvedSandboxSource, blueprint sandboxBlueprint, profile ProfileConfig, field string) error {
	if blueprint.usesExtensionPolicies() {
		return fieldError(field, "direct Sandbox creation cannot enforce SandboxTemplate extension policies")
	}
	if err := ValidatePodTemplate(source.PodTemplate, profile.MainContainer); err != nil {
		var invalid *FieldError
		if errors.As(err, &invalid) {
			path := strings.TrimPrefix(invalid.Path, podTemplateFieldPrefix+".template")
			return fieldError(field+".spec.podTemplate"+path, invalid.Message)
		}
		return fieldError(field, err.Error())
	}
	spec := &source.PodTemplate.Template.Spec
	if spec.AutomountServiceAccountToken != nil && *spec.AutomountServiceAccountToken {
		return fieldError(field, "Sandbox workers must disable service account token automount")
	}
	for _, claim := range source.VolumeClaimTemplates {
		if isReservedVolumeName(claim.Name) {
			return fieldError(field, "volume claim template name is reserved for Kandev")
		}
	}
	return validateSandboxPodStorage(&source.PodTemplate.Template.Spec, source.VolumeClaimTemplates, field)
}

func (b sandboxBlueprint) usesExtensionPolicies() bool {
	return b.NetworkPolicy != nil ||
		(b.NetworkPolicyManagement != "" && b.NetworkPolicyManagement != "Unmanaged") ||
		!isNeutralSandboxPolicy(b.EnvVarsInjectionPolicy) || !isNeutralSandboxPolicy(b.VolumeClaimTemplatesPolicy)
}

func isNeutralSandboxPolicy(policy string) bool {
	return policy == "" || policy == "Disallowed"
}

func validateSandboxPodStorage(spec *corev1.PodSpec, claims []SandboxVolumeClaimTemplate, field string) error {
	for _, volume := range spec.Volumes {
		if volume.PersistentVolumeClaim != nil && !volume.PersistentVolumeClaim.ReadOnly {
			return fieldError(field, "the blueprint cannot mount a shared writable PVC")
		}
	}
	seen := make(map[string]bool, len(claims))
	for _, claim := range claims {
		if len(validation.IsDNS1123Label(claim.Name)) != 0 || seen[claim.Name] {
			return fieldError(field, "volume claim templates must have unique valid names")
		}
		seen[claim.Name] = true
		if !privateSandboxClaimTemplate(claim) {
			return fieldError(field, "volume claim templates must provision private filesystem storage")
		}
	}
	for _, volume := range spec.Volumes {
		if seen[volume.Name] {
			return fieldError(field, "Pod volumes must not override volume claim templates")
		}
	}
	return nil
}

func privateSandboxClaimTemplate(claim SandboxVolumeClaimTemplate) bool {
	spec := claim.Spec
	if spec.VolumeName != "" || spec.DataSource != nil || spec.DataSourceRef != nil || spec.Selector != nil ||
		(spec.VolumeMode != nil && *spec.VolumeMode != corev1.PersistentVolumeFilesystem) {
		return false
	}
	storage := spec.Resources.Requests[corev1.ResourceStorage]
	if storage.Sign() <= 0 || len(spec.AccessModes) == 0 {
		return false
	}
	for _, mode := range spec.AccessModes {
		if !writableSandboxAccessMode(mode) {
			return false
		}
	}
	return true
}

func writableSandboxAccessMode(mode corev1.PersistentVolumeAccessMode) bool {
	return mode == corev1.ReadWriteOnce || mode == corev1.ReadWriteOncePod || mode == corev1.ReadWriteMany
}
