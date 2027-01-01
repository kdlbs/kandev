package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/gitfetchdiag"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/scriptengine"
	"github.com/kandev/kandev/internal/task/models"
)

var kubernetesEnvironmentKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (r *KubernetesExecutor) bootstrapPod(
	ctx context.Context,
	runtime *kubernetesRuntimeClient,
	req *ExecutorCreateRequest,
	pod *corev1.Pod,
	profile kubeexecutor.ProfileConfig,
	nonce string,
	binary []byte,
) error {
	if len(binary) == 0 {
		return fmt.Errorf("kubernetes lifecycle: resolved agentctl binary is empty")
	}
	r.logKubernetesAgentState(req)
	if err := kubernetesWriteFile(ctx, runtime.streams, pod, profile.MainContainer,
		kubernetesAgentctlPath, binary, 0o755); err != nil {
		return fmt.Errorf("kubernetes lifecycle: upload agentctl: %w", err)
	}

	runtimeEnv, err := kubernetesSerializeEnvironment(kubernetesRuntimeEnvironment(req))
	if err != nil {
		return err
	}
	prepareScript, err := kubernetesPrepareScript(req)
	if err != nil {
		return fmt.Errorf("kubernetes lifecycle: resolve prepare script: %w", err)
	}
	requiredScript, err := r.resolveRequiredPrepareScript(req)
	if err != nil {
		return fmt.Errorf("kubernetes lifecycle: resolve required steps: %w", err)
	}
	if err := kubernetesWriteBootstrapFiles(ctx, runtime.streams, pod, profile.MainContainer,
		runtimeEnv, []byte(prepareScript)); err != nil {
		return fmt.Errorf("kubernetes lifecycle: upload runtime config: %w", err)
	}
	if err := kubernetesWriteFile(ctx, runtime.streams, pod, profile.MainContainer,
		kubernetesRequiredPreparePath, []byte(requiredScript), 0o700); err != nil {
		return err
	}

	authEnv := kubernetesAuthEnvironment(req.Env, nonce, executorOwnsAgentAuth(req))
	mergeKubernetesDurableControlEnv(authEnv, req)
	if getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) && !executorOwnsAgentAuth(req) {
		authEnv["HOME"] = kubernetesSessionHome(req)
		if err := r.writeKubernetesSessionAuth(ctx, runtime, req, pod, profile.MainContainer); err != nil {
			return err
		}
	}
	authData, err := kubernetesSerializeEnvironment(authEnv)
	if err != nil {
		return err
	}
	if err := kubernetesWriteFile(ctx, runtime.streams, pod, profile.MainContainer,
		kubernetesAuthEnvPath, authData, 0o600); err != nil {
		return fmt.Errorf("kubernetes lifecycle: upload auth config: %w", err)
	}
	if err := r.materializeKubernetesRemoteFiles(ctx, runtime, req, pod, profile.MainContainer); err != nil {
		return err
	}
	prepareStep := beginStep("Running prepare script")
	prepareStep.Kind = PrepareStepKindPrepareScript
	if req.OnProgress != nil {
		req.OnProgress(prepareStep, 0, 1)
	}
	prepareResult, err := runKubernetesPrepareScript(ctx, runtime.streams, pod, profile.MainContainer, req,
		"sh "+kubernetesPreparePath, "sh "+kubernetesRequiredPreparePath)
	if err != nil {
		prepareStep.Output = boundedAgentctlOutput(securityutil.SanitizeCredentialsUnbounded(prepareResult.output))
		completeStepError(&prepareStep, err.Error())
		if req.OnProgress != nil {
			req.OnProgress(prepareStep, 0, 1)
		}
		return err
	}
	prepareStep.Output = boundedAgentctlOutput(securityutil.SanitizeCredentialsUnbounded(prepareResult.output))
	prepareStep.ExitCode = prepareResult.exitCode
	if prepareResult.failed {
		completeStepSuccess(&prepareStep)
		prepareStep.Warning = prepareFailureWarning(prepareResult)
		prepareStep.WarningDetail = prepareStep.Output
		if prepareResult.timedOut && prepareStep.WarningDetail == "" {
			prepareStep.WarningDetail = prepareScriptTimedOutWarning
		}
	} else {
		completeStepSuccess(&prepareStep)
	}
	if req.OnProgress != nil {
		req.OnProgress(prepareStep, 0, 1)
	}
	if getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) {
		controlValues := kubernetesPodAuthEnvironment(req, nonce)
		controlEnv, err := kubernetesSerializeEnvironment(controlValues)
		if err != nil {
			return err
		}
		if err := kubernetesWriteFile(ctx, runtime.streams, pod, profile.MainContainer, kubernetesAuthEnvPath, controlEnv, 0o600); err != nil {
			return err
		}
	}
	if err := kubernetesWriteFile(ctx, runtime.streams, pod, profile.MainContainer,
		kubernetesStartPath, nil, 0o600); err != nil {
		return fmt.Errorf("kubernetes lifecycle: signal bootstrap: %w", err)
	}
	return nil
}

type kubernetesPrepareOutput struct {
	mu       sync.Mutex
	data     []byte
	overflow bool
}

const kubernetesPrepareCaptureBytes = 256 * 1024

func (w *kubernetesPrepareOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.overflow {
		return len(p), nil
	}
	if len(p) > kubernetesPrepareCaptureBytes-len(w.data) {
		w.data = nil
		w.overflow = true
		return len(p), nil
	}
	w.data = append(w.data, p...)
	return len(p), nil
}

func (w *kubernetesPrepareOutput) diagnostic() string {
	w.mu.Lock()
	if w.overflow {
		w.mu.Unlock()
		return ""
	}
	raw := string(w.data)
	w.mu.Unlock()

	diagnostic := routingerr.SanitizeFullUnbounded(raw)
	if len(diagnostic) > routingerr.MaxRawExcerptBytes {
		start := len(diagnostic) - routingerr.MaxRawExcerptBytes
		for start < len(diagnostic) && !utf8.RuneStart(diagnostic[start]) {
			start++
		}
		diagnostic = diagnostic[start:]
	}
	return strings.TrimSpace(diagnostic)
}

// kubernetesPrepareStderr reads only complete, bounded managed diagnostic lines.
type kubernetesPrepareStderr struct {
	mu             sync.Mutex
	line           []byte
	discard        bool
	fetch          gitfetchdiag.Reason
	historyWarning bool
}

const kubernetesPrepareLineLimit = 128

func (w *kubernetesPrepareStderr) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	total := len(p)
	for len(p) > 0 {
		part, rest, complete := bytes.Cut(p, []byte("\n"))
		if !w.discard {
			if len(part) > kubernetesPrepareLineLimit-len(w.line) {
				w.discard = true
			} else {
				w.line = append(w.line, part...)
			}
		}
		if complete {
			if !w.discard {
				w.recordLine(strings.TrimSuffix(string(w.line), "\r"))
			}
			w.line = w.line[:0]
			w.discard = false
		}
		p = rest
	}
	return total, nil
}

func (w *kubernetesPrepareStderr) result() (gitfetchdiag.Reason, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fetch, w.historyWarning
}

func (w *kubernetesPrepareStderr) recordLine(line string) {
	if line == incompleteHistoryWarningLine {
		w.historyWarning = true
		return
	}
	if reason := gitfetchdiag.PrepareReason(line); reason != "" {
		if w.fetch != "" && w.fetch != reason {
			w.fetch = gitfetchdiag.Unknown
		} else {
			w.fetch = reason
		}
	}
}

func runKubernetesPrepareScript(
	ctx context.Context,
	streams *kubeexecutor.StreamOperations,
	pod *corev1.Pod,
	container string,
	req *ExecutorCreateRequest,
	prepareScript string,
	requiredScript string,
) (scriptRunResult, error) {
	var fetchReason gitfetchdiag.Reason
	historyWarning := false
	run := func(runCtx context.Context, command string) (string, error) {
		output := &kubernetesPrepareOutput{}
		stderr := &kubernetesPrepareStderr{}
		wrapped := `set -eu
set -a
. /opt/kandev/runtime.env
. /run/kandev/auth.env
set +a
` + command
		err := streams.Exec(runCtx, kubeexecutor.ExecRequest{
			Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
			Command: []string{"sh", "-c", wrapped}, Stdout: output, Stderr: io.MultiWriter(output, stderr),
		})
		reason, warned := stderr.result()
		if reason != "" {
			fetchReason = reason
		}
		historyWarning = historyWarning || warned
		return output.diagnostic(), err
	}
	result, err := runScriptWithRequiredSteps(
		preparationContext(ctx), prepareScript, requiredScript, "sh", constants.SetupScriptTimeout, run,
	)
	if err != nil {
		return result, kubernetesPrepareFailure(req, fetchReason, err)
	}
	if err := streams.Exec(preparationContext(ctx), kubeexecutor.ExecRequest{
		Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
		Command: []string{"sh", "-c", ": > /opt/kandev/prepared"}, Stdout: io.Discard, Stderr: io.Discard,
	}); err != nil {
		return result, err
	}
	if historyWarning {
		step := beginStep("Expand Git history")
		step.Warning = incompleteHistoryWarning
		completeStepSuccess(&step)
		reportProgress(req.OnProgress, step, 0, 1)
	}
	return result, nil
}

// kubernetesPrepareFailure names the contribution fetch failure when the
// required steps could not materialize the contribution.
func kubernetesPrepareFailure(req *ExecutorCreateRequest, fetchReason gitfetchdiag.Reason, err error) error {
	_, contribution := req.RemoteContributions[""]
	if contribution && fetchReason != "" && !errors.Is(err, errEnvironmentScriptNotStopped) {
		return &BootstrapFailure{Detail: fetchReason.Message()}
	}
	return fmt.Errorf("kubernetes lifecycle: prepare script recovery failed: %w", err)
}

func kubernetesRuntimeEnvironment(req *ExecutorCreateRequest) map[string]string {
	values := map[string]string{
		"AGENTCTL_LISTEN_HOST":        kubernetesControlHost,
		"AGENTCTL_PORT":               strconv.Itoa(int(kubeexecutor.DefaultAgentctlPort)),
		"AGENTCTL_INSTANCE_PORT_BASE": strconv.Itoa(dockerAgentctlInstancePortBase),
		"AGENTCTL_INSTANCE_PORT_MAX":  strconv.Itoa(dockerAgentctlInstancePortMax),
		kubernetesEnvInstanceID:       req.InstanceID,
		kubernetesEnvSessionID:        req.SessionID,
		kubernetesEnvTaskID:           req.TaskID,
		kubernetesEnvEnvironmentID:    req.TaskEnvironmentID,
		kubernetesEnvAgentProfile:     req.OfficeAgentProfileID,
		kubernetesEnvExecutionProfile: req.AgentProfileID,
	}
	if getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) {
		values[kubernetesEnvInstanceID] = req.TaskEnvironmentID
		// The shared control file contains only the control nonce and HOME.
		values[kubeexecutor.SharedControlEnvironmentKey] = "1"
		delete(values, kubernetesEnvSessionID)
		delete(values, kubernetesEnvAgentProfile)
		delete(values, kubernetesEnvExecutionProfile)
	}
	if selectedCheckoutIsPullRequest(req.Metadata) {
		values[selectedCheckoutMarker] = "1"
	}
	return values
}

func kubernetesAuthEnvironment(input map[string]string, nonce string, retainHome bool) map[string]string {
	values := make(map[string]string, len(input)+2)
	for key, value := range input {
		if !isKubernetesOwnedControlEnvironmentKey(key) {
			values[key] = value
		}
	}
	values["AGENTCTL_BOOTSTRAP_NONCE"] = nonce
	if !retainHome {
		values["HOME"] = kubernetesAuthHomePath
	}
	if hasManagedGitCredentialBrokerEnv(input) {
		values[githubauth.CredentialHelperPathEnv] = kubernetesAgentctlPath
	}
	return values
}

// kubernetesPodAuthEnvironment resolves the file the managed entrypoint sources
// before it starts agentctl. Task-owned Pods receive control credentials and
// durable-state settings; legacy session Pods keep their session environment.
func kubernetesPodAuthEnvironment(req *ExecutorCreateRequest, nonce string) map[string]string {
	var values map[string]string
	if getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) {
		values = kubernetesAuthEnvironment(nil, nonce, true)
	} else {
		values = kubernetesAuthEnvironment(req.Env, nonce, executorOwnsAgentAuth(req))
	}
	mergeKubernetesDurableControlEnv(values, req)
	return values
}

func kubernetesDurableStateControlEnv(req *ExecutorCreateRequest) map[string]string {
	if req == nil || req.StateLayout != string(models.TaskSessionStateLayoutDurableStateV1) ||
		executorOwnsAgentAuth(req) {
		return nil
	}
	owner := req.TaskEnvironmentID
	if owner == "" {
		owner = req.TaskID
	}
	return map[string]string{
		"AGENTCTL_DURABLE_STATE_ROOT":  kubernetesDurableStateSessionsRoot,
		"AGENTCTL_DURABLE_STATE_OWNER": owner,
	}
}

func mergeKubernetesDurableControlEnv(values map[string]string, req *ExecutorCreateRequest) {
	for key, value := range kubernetesDurableStateControlEnv(req) {
		values[key] = value
	}
}

func isKubernetesOwnedControlEnvironmentKey(key string) bool {
	if key == "HOME" || key == githubauth.CredentialHelperPathEnv || strings.HasPrefix(key, "AGENTCTL_") {
		return true
	}
	switch key {
	case kubernetesEnvInstanceID,
		kubeexecutor.SharedControlEnvironmentKey,
		"KANDEV_EXECUTION_ID",
		kubernetesEnvTaskID,
		kubernetesEnvSessionID,
		kubernetesEnvEnvironmentID,
		kubernetesEnvAgentProfile,
		kubernetesEnvExecutionProfile,
		"KANDEV_OFFICE_AGENT_PROFILE_ID":
		return true
	default:
		return false
	}
}

func kubernetesWriteFile(
	ctx context.Context,
	streams *kubeexecutor.StreamOperations,
	pod *corev1.Pod,
	container, destination string,
	data []byte,
	mode os.FileMode,
) error {
	command := kubernetesWriteFileCommand(destination, mode, len(data) > 0)
	var stdin io.Reader
	if len(data) > 0 {
		stdin = bytes.NewReader(data)
	}
	return streams.Exec(ctx, kubeexecutor.ExecRequest{
		Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
		Command: []string{"sh", "-c", command}, Stdin: stdin,
		Stdout: io.Discard, Stderr: io.Discard,
	})
}

func kubernetesWriteFileCommand(destination string, mode os.FileMode, hasData bool) string {
	directory := path.Dir(destination)
	writeCommand := ":"
	if hasData {
		writeCommand = `cat > "$temporary"`
	}
	return fmt.Sprintf(`set -efu
umask 077
directory=%s
destination=%s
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
    mkdir "$current"
  fi
done
[ ! -L "$destination" ] || exit 73
[ ! -d "$destination" ] || exit 73
temporary=$(mktemp "$directory/.kandev-upload.XXXXXX")
trap 'rm -f "$temporary"' EXIT HUP INT TERM
%s
chmod %04o "$temporary"
mv -f "$temporary" "$destination"
trap - EXIT HUP INT TERM`, shellQuote(directory), shellQuote(destination), writeCommand, mode.Perm())
}

func kubernetesWriteBootstrapFiles(
	ctx context.Context,
	streams *kubeexecutor.StreamOperations,
	pod *corev1.Pod,
	container string,
	runtimeEnv, prepare []byte,
) error {
	command := fmt.Sprintf(
		"set -eu; umask 077; mkdir -p /opt/kandev %s; chmod 0700 %s; "+
			"dd bs=1 count=%d of=%s 2>/dev/null; dd bs=1 count=%d of=%s 2>/dev/null; "+
			"chmod 0600 %s; chmod 0700 %s",
		shellQuote(kubernetesAuthHomePath), shellQuote(kubernetesAuthHomePath),
		len(runtimeEnv), shellQuote(kubernetesRuntimeEnvPath), len(prepare), shellQuote(kubernetesPreparePath),
		shellQuote(kubernetesRuntimeEnvPath), shellQuote(kubernetesPreparePath),
	)
	data := append(append(make([]byte, 0, len(runtimeEnv)+len(prepare)), runtimeEnv...), prepare...)
	return streams.Exec(ctx, kubeexecutor.ExecRequest{
		Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
		Command: []string{"sh", "-c", command}, Stdin: bytes.NewReader(data),
		Stdout: io.Discard, Stderr: io.Discard,
	})
}

func kubernetesSerializeEnvironment(values map[string]string) ([]byte, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		if !kubernetesEnvironmentKey.MatchString(key) {
			return nil, fmt.Errorf("kubernetes lifecycle: invalid environment key %q", key)
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var output strings.Builder
	for _, key := range keys {
		output.WriteString(key)
		output.WriteByte('=')
		output.WriteString(shellQuote(values[key]))
		output.WriteByte('\n')
	}
	return []byte(output.String()), nil
}

func kubernetesPrepareScript(req *ExecutorCreateRequest) (string, error) {
	script := getMetadataString(req.Metadata, MetadataKeySetupScript)
	if script == "" {
		script = DefaultPrepareScript("k8s")
	} else {
		script = upgradeLegacyKubernetesPrepareScript(script)
	}
	if script == "" {
		return ":\n", nil
	}
	script = withBranchCheckout(req, script)
	if binding, ok := req.RemoteContributions[""]; ok {
		addition, err := scriptengine.RemoteContributionSetupScript(&binding)
		if err != nil {
			return "", err
		}
		script += addition
	}
	if destination, ok := req.ContributionDestinations[""]; ok {
		addition, err := scriptengine.ContributionDestinationSetupScript(&destination)
		if err != nil {
			return "", err
		}
		script += addition
	}
	installScripts := []string(nil)
	if req.AgentConfig != nil && strings.TrimSpace(req.AgentConfig.InstallScript()) != "" {
		installScripts = append(installScripts, req.AgentConfig.InstallScript())
	}
	resolver := scriptengine.NewResolver().
		WithStatic(map[string]string{kubernetesRepositoryCloneURL: shellQuote("")}).
		WithProvider(scriptengine.WorkspaceProvider(kubernetesWorkspacePath)).
		WithProvider(scriptengine.AgentctlProviderWithOptions(
			int(kubeexecutor.DefaultAgentctlPort),
			kubernetesWorkspacePath,
			scriptengine.AgentctlProviderOptions{BinaryPath: kubernetesAgentctlPath, Start: false},
		)).
		WithProvider(scriptengine.GitIdentityProvider(req.Metadata)).
		WithProvider(scriptengine.GitHubAuthProvider(req.Env)).
		WithProvider(scriptengine.AgentInstallProvider(installScripts)).
		WithProvider(scriptengine.WorktreeProvider(
			"", kubernetesWorkspacePath,
			getMetadataString(req.Metadata, MetadataKeyWorktreeID),
			getMetadataString(req.Metadata, MetadataKeyWorktreeBranch),
			getMetadataString(req.Metadata, MetadataKeyBaseBranch),
		)).
		WithProvider(scriptengine.RepositoryProvider(
			req.Metadata, req.Env, getGitRemoteURL, injectGitHubTokenIntoCloneURL,
		))
	return resolver.Resolve(script), nil
}
