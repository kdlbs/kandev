package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"runtime"
	"strings"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle/skill"
)

var kubernetesSafePathComponent = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

const (
	kubernetesRemoteFileMissingMarker = "\x00KANDEV_FILE_V1:missing\x00"
	kubernetesRemoteFilePresentMarker = "\x00KANDEV_FILE_V1:present\x00"
)

type kubernetesPodFileUploader struct {
	streams   *kubeexecutor.StreamOperations
	pod       *corev1.Pod
	container string
}

func (u kubernetesPodFileUploader) WriteFile(
	ctx context.Context,
	destination string,
	data []byte,
	mode os.FileMode,
) error {
	destination = strings.ReplaceAll(destination, "\\", "/")
	if !kubernetesSafeAbsolutePath(destination) {
		return fmt.Errorf("unsafe Kubernetes upload destination %q", destination)
	}
	return kubernetesWriteFile(ctx, u.streams, u.pod, u.container, destination, data, mode)
}

func (u kubernetesPodFileUploader) ReadFile(ctx context.Context, source string) ([]byte, error) {
	source = strings.ReplaceAll(source, "\\", "/")
	if !kubernetesSafeAbsolutePath(source) {
		return nil, fmt.Errorf("unsafe Kubernetes read source %q", source)
	}
	var output bytes.Buffer
	if err := u.streams.Exec(ctx, kubeexecutor.ExecRequest{
		Namespace: u.pod.Namespace, Pod: u.pod.Name, PodUID: u.pod.UID, Container: u.container,
		Command: []string{"sh", "-c", kubernetesReadFileCommand(source)},
		Stdout:  &output, Stderr: io.Discard,
	}); err != nil {
		return nil, fmt.Errorf("read Kubernetes remote file: %w", err)
	}
	data := output.Bytes()
	switch {
	case bytes.HasPrefix(data, []byte(kubernetesRemoteFileMissingMarker)):
		if len(data) != len(kubernetesRemoteFileMissingMarker) {
			return nil, errors.New("kubernetes file reader returned data for a missing file")
		}
		return nil, fs.ErrNotExist
	case bytes.HasPrefix(data, []byte(kubernetesRemoteFilePresentMarker)):
		return append([]byte(nil), data[len(kubernetesRemoteFilePresentMarker):]...), nil
	default:
		return nil, errors.New("kubernetes file reader returned an invalid response")
	}
}

func kubernetesReadFileCommand(source string) string {
	directory := path.Dir(source)
	return fmt.Sprintf(`set -efu
directory=%s
source=%s
current=
old_ifs=$IFS
IFS=/
set -- $directory
IFS=$old_ifs
for component in "$@"; do
  [ -n "$component" ] || continue
  current="$current/$component"
  [ ! -L "$current" ] || exit 73
  if [ -e "$current" ]; then
    [ -d "$current" ] || exit 73
  else
    printf '\000KANDEV_FILE_V1:missing\000'
    exit 0
  fi
done
[ ! -L "$source" ] || exit 73
if [ ! -e "$source" ]; then
  printf '\000KANDEV_FILE_V1:missing\000'
  exit 0
fi
[ -f "$source" ] || exit 73
printf '\000KANDEV_FILE_V1:present\000'
cat -- "$source"`, shellQuote(directory), shellQuote(source))
}

func (r *KubernetesExecutor) materializeKubernetesRemoteFiles(
	ctx context.Context,
	runtimeClient *kubernetesRuntimeClient,
	req *ExecutorCreateRequest,
	pod *corev1.Pod,
	container string,
) error {
	uploader := kubernetesPodFileUploader{streams: runtimeClient.streams, pod: pod, container: container}
	if err := r.materializeKubernetesCredentials(ctx, uploader, runtimeClient, req, pod, container); err != nil {
		return fmt.Errorf("kubernetes lifecycle: materialize agent configuration: %w", err)
	}
	home, err := r.kubernetesEffectiveBundleHome(ctx, runtimeClient, req, pod, container)
	if err != nil {
		return err
	}
	if req.AgentConfig != nil {
		warnings := UploadPortableConfigBundles(
			ctx, uploader, req.AgentConfig, selectedPortableConfigBundleIDs(req.Metadata), home, r.logger,
		)
		reportPortableConfigWarnings(req.OnProgress, warnings)
	}
	if err := r.materializeKubernetesAgentStateConfig(ctx, uploader, req, home); err != nil {
		return err
	}
	if err := materializeKubernetesSkillManifest(ctx, uploader, req.Metadata); err != nil {
		return fmt.Errorf("kubernetes lifecycle: materialize skill manifest: %w", err)
	}
	return nil
}

// kubernetesEffectiveBundleHome returns the home that receives selected
// non-auth bundles. Executor mode uses the Pod's own home; managed mode keeps
// the generated session home.
func (r *KubernetesExecutor) kubernetesEffectiveBundleHome(
	ctx context.Context,
	runtimeClient *kubernetesRuntimeClient,
	req *ExecutorCreateRequest,
	pod *corev1.Pod,
	container string,
) (string, error) {
	if !executorOwnsAgentAuth(req) {
		return kubernetesSessionHome(req), nil
	}
	var output strings.Builder
	if err := runtimeClient.streams.Exec(ctx, kubeexecutor.ExecRequest{
		Namespace: pod.Namespace, Pod: pod.Name, Container: container,
		Command: []string{"sh", "-c", `printf %s "$HOME"`},
		Stdout:  &output, Stderr: io.Discard,
	}); err != nil {
		return "", fmt.Errorf("resolve destination home for portable bundles: %w", err)
	}
	home := strings.TrimSpace(output.String())
	if home == "" {
		return "", errors.New("destination home for portable bundles is empty")
	}
	return home, nil
}

func (r *KubernetesExecutor) materializeKubernetesCredentials(
	ctx context.Context,
	uploader kubernetesPodFileUploader,
	runtimeClient *kubernetesRuntimeClient,
	req *ExecutorCreateRequest,
	pod *corev1.Pod,
	container string,
) error {
	if req.AgentConfig == nil || suppressDirectProviderCredentials(req) {
		return nil
	}
	home := kubernetesSessionHome(req)
	catalog := remoteauth.BuildCatalogForHost([]agents.Agent{req.AgentConfig}, runtime.GOOS, mustUserHome())
	selectedMethods, err := kubernetesSelectedCredentialMethods(req, catalog)
	if err != nil {
		return err
	}
	if err := UploadCredentialFiles(ctx, uploader, selectedMethods, home, r.logger); err != nil {
		return err
	}
	for _, spec := range catalog.Specs {
		for _, method := range spec.Methods {
			if method.Type != authMethodTypeEnv || method.EnvVar == "" || method.SetupScript == "" || req.Env[method.EnvVar] == "" {
				continue
			}
			command := "set -eu; export HOME=" + shellQuote(home) +
				"; set -a; . " + shellQuote(kubernetesSessionAuthPath(req)) + "; set +a; " + method.SetupScript
			if execErr := runtimeClient.streams.Exec(ctx, kubeexecutor.ExecRequest{
				Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
				Command: []string{"sh", "-c", command},
				Stdout:  io.Discard,
				Stderr:  io.Discard,
			}); execErr != nil {
				r.logger.Warn("Kubernetes agent auth setup script failed",
					zap.String("method_id", method.MethodID), zap.Error(execErr))
			}
		}
	}
	return nil
}

func kubernetesSelectedCredentialMethods(
	req *ExecutorCreateRequest,
	catalog remoteauth.Catalog,
) ([]remoteauth.Method, error) {
	ids, err := selectedCredentialFiles(req)
	if err != nil {
		return nil, err
	}
	methods := make([]remoteauth.Method, 0, len(ids))
	for _, id := range ids {
		method, ok := catalog.FindMethod(id)
		if !ok || method.Type != authMethodTypeFiles {
			continue
		}
		methods = append(methods, method)
	}
	return methods, nil
}

func mustUserHome() string {
	home, _ := os.UserHomeDir()
	return home
}

type kubernetesManifestSupportFile struct {
	Path    string
	Content string
}

type kubernetesManifestSkill struct {
	Slug    string
	Content string
	Files   []kubernetesManifestSupportFile
}

type kubernetesManifestInstruction struct {
	Filename string
	Content  string
	IsEntry  bool
}

type kubernetesSkillManifest struct {
	Skills          []kubernetesManifestSkill
	Instructions    []kubernetesManifestInstruction
	AgentTypeID     string
	WorkspaceSlug   string
	AgentID         string
	ProjectSkillDir string
}

func materializeKubernetesSkillManifest(
	ctx context.Context,
	uploader kubernetesPodFileUploader,
	metadata map[string]interface{},
) error {
	manifest, err := decodeKubernetesSkillManifest(metadata)
	if err != nil || manifest == nil {
		return err
	}
	if err := materializeKubernetesSkills(ctx, uploader, manifest); err != nil {
		return err
	}
	instructionsRoot, err := kubernetesManifestInstructionsRoot(manifest)
	if err != nil || instructionsRoot == "" {
		return err
	}
	return materializeKubernetesInstructions(ctx, uploader, instructionsRoot, manifest.Instructions)
}

func decodeKubernetesSkillManifest(metadata map[string]interface{}) (*kubernetesSkillManifest, error) {
	raw := getMetadataString(metadata, MetadataKeySkillManifestJSON)
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var manifest kubernetesSkillManifest
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	return &manifest, nil
}

func materializeKubernetesSkills(
	ctx context.Context,
	uploader kubernetesPodFileUploader,
	manifest *kubernetesSkillManifest,
) error {
	projectDir, ok := kubernetesSafeRelativePath(manifest.ProjectSkillDir)
	if !ok {
		if manifest.ProjectSkillDir != "" {
			return fmt.Errorf("manifest project skill directory is unsafe")
		}
		projectDir = skill.DefaultProjectSkillDir
	}
	for _, item := range manifest.Skills {
		if !kubernetesSafeComponent(item.Slug) {
			return fmt.Errorf("manifest skill slug contains an unsafe path component")
		}
		root := path.Join(kubernetesWorkspacePath, projectDir, "kandev-"+item.Slug)
		if !kubernetesPathWithinRoot(root, kubernetesWorkspacePath) {
			return fmt.Errorf("manifest skill root escapes the workspace")
		}
		if err := uploader.WriteFile(ctx, path.Join(root, "SKILL.md"), []byte(item.Content), 0o644); err != nil {
			return err
		}
		for _, support := range item.Files {
			relative, safe := kubernetesSafeRelativePath(support.Path)
			if !safe || relative == "SKILL.md" {
				return fmt.Errorf("manifest skill support path is unsafe")
			}
			destination := path.Join(root, relative)
			if !kubernetesPathWithinRoot(destination, root) {
				return fmt.Errorf("manifest skill support path escapes its skill root")
			}
			if err := uploader.WriteFile(ctx, destination, []byte(support.Content), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func kubernetesManifestInstructionsRoot(manifest *kubernetesSkillManifest) (string, error) {
	if !kubernetesSafeComponent(manifest.WorkspaceSlug) || !kubernetesSafeComponent(manifest.AgentID) {
		if len(manifest.Instructions) == 0 {
			return "", nil
		}
		return "", fmt.Errorf("manifest instruction identity contains an unsafe path component")
	}
	root := path.Join("/opt/kandev/runtime", manifest.WorkspaceSlug, "instructions", manifest.AgentID)
	if !kubernetesPathWithinRoot(root, "/opt/kandev/runtime") {
		return "", fmt.Errorf("manifest instruction root escapes the runtime directory")
	}
	return root, nil
}

func materializeKubernetesInstructions(
	ctx context.Context,
	uploader kubernetesPodFileUploader,
	root string,
	instructions []kubernetesManifestInstruction,
) error {
	for _, instruction := range instructions {
		if !kubernetesSafeComponent(instruction.Filename) {
			return fmt.Errorf("manifest instruction filename contains an unsafe path component")
		}
		destination := path.Join(root, instruction.Filename)
		if !kubernetesPathWithinRoot(destination, root) {
			return fmt.Errorf("manifest instruction path escapes its instruction root")
		}
		if err := uploader.WriteFile(ctx, destination, []byte(instruction.Content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func kubernetesSafeComponent(value string) bool {
	return value != "." && value != ".." && kubernetesSafePathComponent.MatchString(value)
}

func kubernetesPathWithinRoot(candidate, root string) bool {
	candidate = path.Clean(candidate)
	root = path.Clean(root)
	return candidate == root || strings.HasPrefix(candidate, root+"/")
}

func kubernetesSafeRelativePath(value string) (string, bool) {
	if value == "" || strings.Contains(value, "\\") || strings.ContainsRune(value, '\x00') || path.IsAbs(value) {
		return "", false
	}
	cleaned := path.Clean(value)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

func kubernetesSafeAbsolutePath(value string) bool {
	return path.IsAbs(value) && !strings.ContainsRune(value, '\x00') && path.Clean(value) == value
}
