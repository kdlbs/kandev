package kubernetes

import (
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

func validateSandboxPool(source *ResolvedSandboxSource, blueprint sandboxBlueprint, profile ProfileConfig, field string) error {
	podSpec := &source.PodTemplate.Template.Spec
	if err := validateSandboxPodStorage(podSpec, blueprint.VolumeClaimTemplates, field); err != nil {
		return err
	}
	for _, volume := range podSpec.Volumes {
		if !safeSandboxPoolVolume(volume.VolumeSource) {
			return fieldError(field, "pool worker cannot mount shared writable storage")
		}
	}
	if err := validateTemplateMetadata(source.PodTemplate); err != nil {
		return fieldError(field, err.Error())
	}
	for _, claim := range blueprint.VolumeClaimTemplates {
		if claim.Name == RuntimeVolumeName || claim.Name == AuthVolumeName {
			return fieldError(field, "pool volume claim template name is reserved for Kandev")
		}
	}
	workspaceIndex := slices.IndexFunc(blueprint.VolumeClaimTemplates, func(claim SandboxVolumeClaimTemplate) bool {
		return claim.Name == WorkspaceVolumeName
	})
	if workspaceIndex < 0 {
		switch blueprint.VolumeClaimTemplatesPolicy {
		case "Allowed", "Overrides":
			source.ClaimVolumeTemplates = true
		default:
			return fieldError(field, "pool must provide a private workspace claim template or allow claim-level volume templates")
		}
	}
	if slices.ContainsFunc(podSpec.Volumes, func(volume corev1.Volume) bool {
		return volume.Name == WorkspaceVolumeName
	}) {
		return fieldError(field, "the workspace volume must be supplied by a volume claim template")
	}
	return validateSandboxPoolWorker(source.PodTemplate, profile, field)
}

func validateSandboxPoolWorker(template *corev1.PodTemplate, profile ProfileConfig, field string) error {
	spec := &template.Template.Spec
	if err := validateSandboxPoolPodSpec(spec, profile.Platform, field); err != nil {
		return err
	}
	main := admittedContainerByName(spec.Containers, profile.MainContainer)
	if main == nil || !slices.Equal(main.Command, []string{"sh", "-c"}) ||
		!supportedWorkerBootstrapCommand(main.Args) || main.WorkingDir != WorkspaceMountPath {
		return fieldError(field, "the pool must provide the configured Kandev worker and its bootstrap command")
	}
	pod := &corev1.Pod{ObjectMeta: *template.Template.ObjectMeta.DeepCopy(), Spec: *spec.DeepCopy()}
	expected := pod.DeepCopy()
	expectedMain := admittedContainerByName(expected.Spec.Containers, profile.MainContainer)
	expectedMain.Ports = []corev1.ContainerPort{{
		Name: AgentctlContainerPort, ContainerPort: DefaultAgentctlPort, Protocol: corev1.ProtocolTCP,
	}}
	expectedMain.VolumeMounts = managedVolumeMounts()
	expected.Spec.Volumes = managedVolumes(corev1.VolumeSource{})[:2]
	if err := ValidateAdmittedPod(pod, expected, profile.MainContainer); err != nil {
		return fieldError(field, err.Error())
	}
	return nil
}

func supportedWorkerBootstrapCommand(args []string) bool {
	return slices.Equal(args, []string{WorkerBootstrapCommand()}) ||
		slices.Equal(args, []string{legacyWorkerBootstrapCommand()})
}

func validateSandboxPoolPodSpec(spec *corev1.PodSpec, platform Platform, field string) error {
	if spec.NodeName != "" || len(spec.EphemeralContainers) != 0 {
		return fieldError(field, "the pool worker cannot select a node name or include ephemeral containers")
	}
	if spec.RestartPolicy != "" && spec.RestartPolicy != corev1.RestartPolicyAlways {
		return fieldError(field, "the pool worker must have restartPolicy Always")
	}
	if spec.OS != nil && spec.OS.Name != corev1.Linux {
		return fieldError(field, "the pool worker must select Linux")
	}
	if spec.NodeSelector[corev1.LabelOSStable] != string(corev1.Linux) ||
		spec.NodeSelector[corev1.LabelArchStable] != strings.TrimPrefix(string(platform), "linux/") {
		return fieldError(field, "the pool worker must select the configured Linux platform")
	}
	if spec.AutomountServiceAccountToken != nil && *spec.AutomountServiceAccountToken {
		return fieldError(field, "the pool worker must disable service account token automount")
	}
	return nil
}

func safeSandboxPoolVolume(source corev1.VolumeSource) bool {
	return source.EmptyDir != nil || source.ConfigMap != nil || source.Secret != nil ||
		source.DownwardAPI != nil || source.Projected != nil ||
		(source.PersistentVolumeClaim != nil && source.PersistentVolumeClaim.ReadOnly) ||
		(source.NFS != nil && source.NFS.ReadOnly)
}
