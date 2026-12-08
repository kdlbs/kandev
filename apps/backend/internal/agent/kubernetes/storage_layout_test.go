package kubernetes

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func splitV1PodFixture(t *testing.T) (*corev1.PodTemplate, ProfileConfig) {
	t.Helper()
	template := workspaceGrantTemplate(t, false)
	profile := validProfile("")
	profile.Workspace = WorkspaceConfig{
		Mode: WorkspaceModeManagedPVC, Size: "10Gi", AccessModes: []string{"ReadWriteOnce"},
	}
	return template, profile
}

func splitV1Pod(t *testing.T) *corev1.Pod {
	t.Helper()
	template, profile := splitV1PodFixture(t)
	options := podOptions()
	options.StorageLayout = StorageLayoutSplitV1
	pod, _, err := ComposePod(template, profile, options)
	if err != nil {
		t.Fatal(err)
	}
	return pod
}

func TestSplitV1CompositionMountsWorkspaceAndState(t *testing.T) {
	t.Parallel()

	pod := splitV1Pod(t)
	main := pod.Spec.Containers[0]
	assertVolumeMount(t, main.VolumeMounts, WorkspaceVolumeName, WorkspaceMountPath, WorkspaceContentSubPath)
	assertVolumeMount(t, main.VolumeMounts, WorkspaceVolumeName, StateMountPath, StateContentSubPath)
	if len(main.VolumeMounts) != 4 {
		t.Fatalf("main mounts = %#v", main.VolumeMounts)
	}
	companion := pod.Spec.Containers[1]
	assertVolumeMount(t, companion.VolumeMounts, WorkspaceVolumeName, WorkspaceMountPath, WorkspaceContentSubPath)
	for _, mount := range companion.VolumeMounts {
		if mount.MountPath == StateMountPath {
			t.Fatal("companion container received the state mount")
		}
	}
	if len(pod.Spec.InitContainers) != 0 {
		t.Fatalf("split-v1 Pod has storage init containers: %#v", pod.Spec.InitContainers)
	}
	if err := ValidateAdmittedPod(pod.DeepCopy(), pod, DefaultMainContainerName); err != nil {
		t.Fatalf("admission of composed split-v1 Pod: %v", err)
	}
}

func TestLegacyCompositionKeepsRootWorkspaceMount(t *testing.T) {
	t.Parallel()

	template, profile := splitV1PodFixture(t)
	pod, _, err := ComposePod(template, profile, podOptions())
	if err != nil {
		t.Fatal(err)
	}
	main := pod.Spec.Containers[0]
	assertVolumeMount(t, main.VolumeMounts, WorkspaceVolumeName, WorkspaceMountPath, "")
	if len(main.VolumeMounts) != 3 {
		t.Fatalf("legacy main mounts = %#v", main.VolumeMounts)
	}
	for _, container := range pod.Spec.Containers {
		for _, mount := range container.VolumeMounts {
			if mount.MountPath == StateMountPath || mount.SubPath != "" {
				t.Fatalf("legacy container %q has split mount %#v", container.Name, mount)
			}
		}
	}
	if len(pod.Spec.InitContainers) != 0 {
		t.Fatalf("legacy Pod has storage init containers: %#v", pod.Spec.InitContainers)
	}
}

func TestSplitV1RequiresManagedPVC(t *testing.T) {
	t.Parallel()

	for _, mode := range []WorkspaceMode{WorkspaceModeEmptyDir, WorkspaceModeExistingClaim} {
		profile := validProfile("")
		profile.Workspace.Mode = mode
		if mode == WorkspaceModeExistingClaim {
			profile.Workspace.ClaimName = "existing"
		}
		options := podOptions()
		options.StorageLayout = StorageLayoutSplitV1
		template, err := ParsePodTemplate(validPodTemplate(""))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := ComposePod(template, profile, options); err == nil {
			t.Fatalf("accepted split-v1 with %s", mode)
		}
	}
}

func TestSplitV1AdmissionRejectsMutatedLayout(t *testing.T) {
	t.Parallel()

	desired := splitV1Pod(t)
	mutations := map[string]func(*corev1.Pod){
		"workspace subpath": func(p *corev1.Pod) {
			for i := range p.Spec.Containers[0].VolumeMounts {
				mount := &p.Spec.Containers[0].VolumeMounts[i]
				if mount.MountPath == WorkspaceMountPath {
					mount.SubPath = ""
				}
			}
		},
		"state subpath": func(p *corev1.Pod) {
			for i := range p.Spec.Containers[0].VolumeMounts {
				mount := &p.Spec.Containers[0].VolumeMounts[i]
				if mount.MountPath == StateMountPath {
					mount.SubPath = WorkspaceContentSubPath
				}
			}
		},
		"state removed": func(p *corev1.Pod) {
			mounts := p.Spec.Containers[0].VolumeMounts[:0]
			for _, mount := range p.Spec.Containers[0].VolumeMounts {
				if mount.MountPath != StateMountPath {
					mounts = append(mounts, mount)
				}
			}
			p.Spec.Containers[0].VolumeMounts = mounts
		},
		"companion subpath": func(p *corev1.Pod) {
			p.Spec.Containers[1].VolumeMounts[0].SubPath = ""
		},
		"companion state mount": func(p *corev1.Pod) {
			p.Spec.Containers[1].VolumeMounts = append(p.Spec.Containers[1].VolumeMounts, corev1.VolumeMount{
				Name: WorkspaceVolumeName, MountPath: StateMountPath, SubPath: StateContentSubPath,
			})
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			admitted := desired.DeepCopy()
			mutate(admitted)
			if err := ValidateAdmittedPod(admitted, desired, DefaultMainContainerName); err == nil {
				t.Fatal("accepted mutated split-v1 layout")
			}
		})
	}
}

func TestSplitV1AdmissionHandlesOperatorInitContainers(t *testing.T) {
	t.Parallel()

	desired := splitV1Pod(t)
	admitted := desired.DeepCopy()
	admitted.Spec.Volumes = append(admitted.Spec.Volumes, corev1.Volume{
		Name: "operator-token", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
	})
	admitted.Spec.InitContainers = append(admitted.Spec.InitContainers, corev1.Container{
		Name: "operator-init", Image: "example/init",
		VolumeMounts: []corev1.VolumeMount{{Name: "operator-token", MountPath: "/var/run/operator-token"}},
	})
	if err := ValidateAdmittedPod(admitted, desired, DefaultMainContainerName); err != nil {
		t.Fatalf("rejected an operator init container with a non-reserved mount: %v", err)
	}

	mutated := desired.DeepCopy()
	mutated.Spec.InitContainers = append(mutated.Spec.InitContainers, corev1.Container{
		Name: "operator-init", Image: "example/init",
		VolumeMounts: []corev1.VolumeMount{{
			Name: WorkspaceVolumeName, MountPath: StateMountPath, SubPath: StateContentSubPath,
		}},
	})
	if err := ValidateAdmittedPod(mutated, desired, DefaultMainContainerName); err == nil {
		t.Fatal("accepted an operator init container with the reserved state mount")
	}
}

func TestLegacyAdmissionRejectsStateMount(t *testing.T) {
	t.Parallel()

	template, profile := splitV1PodFixture(t)
	desired, _, err := ComposePod(template, profile, podOptions())
	if err != nil {
		t.Fatal(err)
	}
	admitted := desired.DeepCopy()
	admitted.Spec.Containers[0].VolumeMounts = append(admitted.Spec.Containers[0].VolumeMounts, corev1.VolumeMount{
		Name: WorkspaceVolumeName, MountPath: StateMountPath, SubPath: StateContentSubPath,
	})
	if err := ValidateAdmittedPod(admitted, desired, DefaultMainContainerName); err == nil {
		t.Fatal("accepted /var/lib/kandev on a legacy Pod")
	}
}

func TestPodTemplateReservesStateMount(t *testing.T) {
	t.Parallel()

	stateMount := validMainContainerTemplate(`        volumeMounts:
          - name: extra
            mountPath: /var/lib/kandev
`)
	template, err := ParsePodTemplate(stateMount)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidatePodTemplate(template, DefaultMainContainerName); err == nil {
		t.Fatal("accepted a template mount at /var/lib/kandev")
	}
}

func assertVolumeMount(t *testing.T, mounts []corev1.VolumeMount, name, mountPath, subPath string) {
	t.Helper()
	want := corev1.VolumeMount{Name: name, MountPath: mountPath, SubPath: subPath}
	for _, mount := range mounts {
		if reflect.DeepEqual(mount, want) {
			return
		}
	}
	t.Fatalf("mount %#v not found in %#v", want, mounts)
}
