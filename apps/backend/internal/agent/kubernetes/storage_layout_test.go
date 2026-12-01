package kubernetes

import (
	"os"
	"os/exec"
	"reflect"
	goruntime "runtime"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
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
	if len(pod.Spec.InitContainers) != 1 ||
		pod.Spec.InitContainers[0].Name != StorageInitContainerName ||
		pod.Spec.InitContainers[0].Image != main.Image {
		t.Fatalf("storage init container = %#v", pod.Spec.InitContainers)
	}
	assertVolumeMount(t, pod.Spec.InitContainers[0].VolumeMounts, WorkspaceVolumeName, StorageInitMountPath, "")
	initResources := pod.Spec.InitContainers[0].Resources
	if initResources.Requests.Cpu().Cmp(*initResources.Limits.Cpu()) != 0 ||
		initResources.Requests.Memory().Cmp(*initResources.Limits.Memory()) != 0 {
		t.Fatalf("storage init must use equal requests and limits for Guaranteed QoS: %#v", initResources)
	}
	if initResources.Requests.Cpu().Cmp(resource.MustParse("50m")) != 0 ||
		initResources.Requests.Memory().Cmp(resource.MustParse("64Mi")) != 0 {
		t.Fatalf("storage init resources = %#v", initResources)
	}
	if err := ValidateAdmittedPod(pod.DeepCopy(), pod, DefaultMainContainerName); err != nil {
		t.Fatalf("admission of composed split-v1 Pod: %v", err)
	}
}

func TestSplitV1StorageInitUsesResourcesWhenMainContainerSetsThem(t *testing.T) {
	t.Parallel()

	template, profile := splitV1PodFixture(t)
	template.Template.Spec.Containers[0].Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("250m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("1"),
			corev1.ResourceMemory: resource.MustParse("1Gi"),
		},
	}
	options := podOptions()
	options.StorageLayout = StorageLayoutSplitV1
	pod, _, err := ComposePod(template, profile, options)
	if err != nil {
		t.Fatal(err)
	}
	initResources := pod.Spec.InitContainers[0].Resources
	if initResources.Requests.Cpu().IsZero() || initResources.Limits.Memory().IsZero() {
		t.Fatalf("storage init resources = %#v", initResources)
	}
	if pod.Spec.Containers[0].Resources.Requests.Cpu().Cmp(resource.MustParse("250m")) != 0 {
		t.Fatalf("main resources were changed: %#v", pod.Spec.Containers[0].Resources)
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

func TestSplitV1StorageInitPreservesCompanionGroupAccess(t *testing.T) {
	t.Parallel()
	if goruntime.GOOS == "windows" {
		t.Skip("storage init script is POSIX shell")
	}
	pod := splitV1Pod(t)
	script := pod.Spec.InitContainers[0].Args[0]
	require := func(condition bool, message string) {
		t.Helper()
		if !condition {
			t.Fatal(message)
		}
	}
	require(strings.Contains(script, "chmod 0770 "+StorageInitMountPath+"/workspace"),
		"workspace must keep group access for companions")
	require(strings.Contains(script, "chmod 0700 "+StorageInitMountPath+"/state"),
		"state must stay private")

	root := t.TempDir()
	local := strings.ReplaceAll(script, StorageInitMountPath, root)
	if output, err := exec.Command("sh", "-c", local).CombinedOutput(); err != nil {
		t.Fatalf("run storage init script: %v: %s", err, output)
	}
	workspace, err := os.Stat(root + "/workspace")
	if err != nil {
		t.Fatal(err)
	}
	state, err := os.Stat(root + "/state")
	if err != nil {
		t.Fatal(err)
	}
	require(workspace.Mode().Perm() == 0o770, "workspace mode = "+workspace.Mode().Perm().String())
	require(state.Mode().Perm() == 0o700, "state mode = "+state.Mode().Perm().String())
}

func TestSplitV1AdmissionAllowsServiceAccountTokenMount(t *testing.T) {
	t.Parallel()

	desired := splitV1Pod(t)
	admitted := desired.DeepCopy()
	admitted.Spec.InitContainers[0].VolumeMounts = append(
		admitted.Spec.InitContainers[0].VolumeMounts,
		corev1.VolumeMount{
			Name:      "kube-api-access-default",
			MountPath: "/var/run/secrets/kubernetes.io/serviceaccount",
			ReadOnly:  true,
		},
	)
	if err := ValidateAdmittedPod(admitted, desired, DefaultMainContainerName); err != nil {
		t.Fatalf("ordinary service-account token mount was rejected: %v", err)
	}
}

func TestSplitV1AdmissionRejectsStorageInitShadowMount(t *testing.T) {
	t.Parallel()

	desired := splitV1Pod(t)
	admitted := desired.DeepCopy()
	admitted.Spec.InitContainers[0].VolumeMounts = append(
		admitted.Spec.InitContainers[0].VolumeMounts,
		corev1.VolumeMount{Name: "shadow", MountPath: StorageInitMountPath + "/state"},
	)
	if err := ValidateAdmittedPod(admitted, desired, DefaultMainContainerName); err == nil {
		t.Fatal("accepted a mount that shadows the state initialization target")
	}
}

func TestSplitV1AdmissionPreservesStorageInitCapabilityDrops(t *testing.T) {
	t.Parallel()

	desired := splitV1Pod(t)
	desired.Spec.InitContainers[0].SecurityContext = &corev1.SecurityContext{
		Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}
	if err := ValidateAdmittedPod(desired.DeepCopy(), desired, DefaultMainContainerName); err != nil {
		t.Fatalf("unchanged capability drop was rejected: %v", err)
	}
	admitted := desired.DeepCopy()
	admitted.Spec.InitContainers[0].SecurityContext = nil
	if err := ValidateAdmittedPod(admitted, desired, DefaultMainContainerName); err == nil {
		t.Fatal("accepted removal of the desired ALL capability drop")
	}
}

func TestSplitV1AdmissionRejectsMutatedLayout(t *testing.T) {
	t.Parallel()

	desired := splitV1Pod(t)
	restartAlways := corev1.ContainerRestartPolicyAlways
	runAsUser := int64(1000)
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
		"init removed": func(p *corev1.Pod) { p.Spec.InitContainers = nil },
		"init command": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].Args = []string{"true"}
		},
		"init mount": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].VolumeMounts[0].MountPath = "/elsewhere"
		},
		"init sidecar": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].RestartPolicy = &restartAlways
		},
		"init uid": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].SecurityContext = &corev1.SecurityContext{RunAsUser: &runAsUser}
		},
		"init reserved mount": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].VolumeMounts = append(p.Spec.InitContainers[0].VolumeMounts,
				corev1.VolumeMount{Name: "extra", MountPath: StateMountPath})
		},
		"init workspace alias": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].VolumeMounts = append(p.Spec.InitContainers[0].VolumeMounts,
				corev1.VolumeMount{Name: WorkspaceVolumeName, MountPath: "/elsewhere"})
		},
		"init reserved env": func(p *corev1.Pod) {
			p.Spec.InitContainers[0].Env = append(p.Spec.InitContainers[0].Env,
				corev1.EnvVar{Name: "HOME", Value: "/tmp"})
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

func TestPodTemplateReservesStateMountAndInitName(t *testing.T) {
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

	reservedInit := validPodTemplate(`    initContainers:
      - name: kandev-storage-init
        image: example/agent:latest
`)
	template, err = ParsePodTemplate(reservedInit)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidatePodTemplate(template, DefaultMainContainerName); err == nil {
		t.Fatal("accepted the reserved storage init container name")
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
