package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/scriptengine"
)

const sshPrepareOutputMaxLines = 20

// sshCleanupTimeout bounds the remote cleanup script a session stop issues.
// A package-level variable, not a constant, so a backstop test need not wait
// out real seconds (see executor_ssh_keepalive.go).
var sshCleanupTimeout = 60 * time.Second

func cloneSSHMetadata(metadata map[string]interface{}) map[string]interface{} {
	if len(metadata) == 0 {
		return nil
	}
	clone := make(map[string]interface{}, len(metadata))
	for key, value := range metadata {
		clone[key] = value
	}
	return clone
}

func mergeSSHMetadata(base, overlay map[string]interface{}) map[string]interface{} {
	merged := cloneSSHMetadata(base)
	if merged == nil {
		merged = make(map[string]interface{})
	}
	for key, value := range overlay {
		merged[key] = value
	}
	return merged
}

// legacyFetchRefspec matches the fetch refspec Kandev generated before its
// managed scripts braced their expansions.
var legacyFetchRefspec = regexp.MustCompile(
	`refs/heads/\$([A-Za-z_][A-Za-z0-9_]*):refs/remotes/origin/\$([A-Za-z_][A-Za-z0-9_]*)`)

// repairLegacyFetchRefspec braces the expansions in a Kandev-authored fetch
// refspec that a profile persisted before the managed scripts were fixed. The
// profile editor stores the generated default in
// executor_profiles.prepare_script and resolvePrepareScript prefers that stored
// value, so correcting the default alone would leave those profiles fetching
// `refs/heads/mainefs/remotes/origin/main` under zsh.
//
// Only that exact fragment is rewritten. A hand-written script that uses a zsh
// modifier of its own keeps whatever the author wrote.
func repairLegacyFetchRefspec(script string) string {
	return legacyFetchRefspec.ReplaceAllString(script, `refs/heads/$${$1}:refs/remotes/origin/$${$2}`)
}

func (r *SSHExecutor) resolvePrepareScript(req *ExecutorCreateRequest, workspacePath, agentctlBin string) (string, error) {
	if req == nil {
		return "", fmt.Errorf("ssh: prepare request is required")
	}
	script := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeySetupScript))
	if script == "" || isLegacySSHPrepareScript(script) {
		script = DefaultPrepareScript(executorTypeSSH)
	} else {
		script = repairLegacyFetchRefspec(script)
	}
	if script == "" {
		return "", nil
	}
	script = withBranchCheckout(req, script, req.generatedSSHBranchCandidate)
	if binding, ok := req.RemoteContributions[""]; ok {
		targetURL := getMetadataString(req.Metadata, "repository_clone_url")
		if targetURL == "" {
			return "", fmt.Errorf("ssh: remote contribution target has no clone URL")
		}
		script += "\n" + sshRemoteContributionScript(workspacePath, targetURL, &binding)
	}
	if destination, ok := req.ContributionDestinations[""]; ok {
		destinationScript, err := scriptengine.ContributionDestinationSetupScriptAt(&destination, workspacePath)
		if err != nil {
			return "", err
		}
		script += "\n" + destinationScript
	}
	return r.resolveSSHScript(req, workspacePath, agentctlBin, script)
}

func (r *SSHExecutor) resolveSSHScript(req *ExecutorCreateRequest, workspacePath, agentctlBin, script string) (string, error) {
	if req == nil {
		return "", fmt.Errorf("ssh: script request is required")
	}
	_ = agentctlBin // agentctl placeholders are intentionally disabled for SSH scripts.
	return resolveSSHScriptPlaceholders(script,
		scriptengine.WorkspaceProvider(workspacePath),
		scriptengine.GitIdentityProvider(req.Metadata),
		scriptengine.GitHubAuthProvider(req.Env),
		scriptengine.AgentInstallProvider(r.collectAgentInstallScripts(req)),
		scriptengine.WorktreeProvider(
			workspacePath,
			workspacePath,
			getMetadataString(req.Metadata, MetadataKeyWorktreeID),
			getMetadataString(req.Metadata, MetadataKeyWorktreeBranch),
			getMetadataString(req.Metadata, MetadataKeyBaseBranch),
		),
		scriptengine.RepositoryProvider(req.Metadata, nil, getGitRemoteURL, nil),
	)
}

func resolveSSHScriptPlaceholders(script string, providers ...scriptengine.PlaceholderProvider) (string, error) {
	resolver := scriptengine.NewResolver().
		WithStatic(map[string]string{
			"repository.clone_url":    "''",
			"kandev.agentctl.port":    "",
			"kandev.agentctl.install": "",
			"kandev.agentctl.start":   "",
		})
	for _, provider := range providers {
		resolver = resolver.WithProvider(provider)
	}
	resolved := resolver.Resolve(script)
	if strings.Contains(resolved, "{{") {
		return "", fmt.Errorf("ssh: unresolved prepare script placeholder")
	}
	return strings.TrimSpace(resolved), nil
}

func (r *SSHExecutor) collectAgentInstallScripts(req *ExecutorCreateRequest) []string {
	if r.agentList == nil || req == nil {
		return nil
	}
	ids := map[string]bool{}
	if req.AgentConfig != nil {
		ids[req.AgentConfig.ID()] = true
	}
	addMethodAgentIDs(ids, req.Metadata, "remote_credentials", func(raw string) []string {
		var values []string
		if json.Unmarshal([]byte(raw), &values) == nil {
			return values
		}
		return nil
	})
	addMethodAgentIDs(ids, req.Metadata, "remote_auth_secrets", func(raw string) []string {
		var values map[string]string
		if json.Unmarshal([]byte(raw), &values) == nil {
			keys := make([]string, 0, len(values))
			for key := range values {
				keys = append(keys, key)
			}
			return keys
		}
		return nil
	})
	var scripts []string
	for _, agent := range r.agentList.ListEnabled() {
		if ids[agent.ID()] && strings.TrimSpace(agent.InstallScript()) != "" {
			scripts = append(scripts, agent.InstallScript())
		}
	}
	return scripts
}

func addMethodAgentIDs(ids map[string]bool, metadata map[string]interface{}, key string, decode func(string) []string) {
	raw := getMetadataString(metadata, key)
	for _, methodID := range decode(raw) {
		if agentID := extractAgentID(methodID); agentID != "" {
			ids[agentID] = true
		}
	}
}

func (r *SSHExecutor) runPrepareScript(ctx context.Context, client *ssh.Client, taskDir string, req *ExecutorCreateRequest, platform SSHRemotePlatform, agentctlBin string) error {
	_, err := r.runPrepareScriptWithResult(ctx, client, taskDir, req, platform, agentctlBin)
	return err
}

func (r *SSHExecutor) runPrepareScriptWithResult(ctx context.Context, client *ssh.Client, taskDir string, req *ExecutorCreateRequest, platform SSHRemotePlatform, agentctlBin string) (bool, error) {
	shell := sshShellForRemote(req.Metadata, platform)
	var script string
	var err error
	if isPowerShellShell(shell) {
		script, err = r.resolveWindowsPrepareScript(req, taskDir)
	} else {
		script, err = r.resolvePrepareScript(req, taskDir, agentctlBin)
	}
	if err != nil {
		return false, err
	}
	if script == "" {
		return false, nil
	}
	if isPowerShellShell(shell) {
		return r.runWindowsPrepareScriptWithResult(ctx, client, taskDir, req, shell, script)
	}
	requiredScript, err := r.resolveRequiredPrepareScript(req, taskDir, agentctlBin, false)
	if err != nil {
		return false, err
	}
	prepareInvocation, requiredInvocation, err := newSSHScriptRunnerInvocations(
		script, requiredScript, shell, constants.SetupScriptTimeout,
	)
	if err != nil {
		return false, err
	}
	env := sshRemoteContributionEnv(req, agentctlBin)
	if _, _, err := sshScriptCommand(shell, env, ""); err != nil {
		return false, fmt.Errorf("ssh: prepare script environment: %w", err)
	}
	r.report(req.OnProgress, "Running prepare script", PrepareStepRunning, "")
	run := func(runCtx context.Context, command string) (string, error) {
		wrapped, envPayload, commandErr := sshScriptCommand(shell, env, command)
		if commandErr != nil {
			return "", fmt.Errorf("ssh: prepare script environment: %w", commandErr)
		}
		stdout, stderr, runErr := runSSHCommandStdin(runCtx, client, wrapped, strings.NewReader(envPayload))
		return stdout + "\n" + stderr, runErr
	}
	result, runErr := runSSHScriptWithTaskDirReservation(ctx, client, taskDir, []scriptRunnerInvocation{
		prepareInvocation, requiredInvocation,
	}, func() (scriptRunResult, error) {
		return runScriptWithRequiredInvocations(preparationContext(ctx), prepareInvocation, requiredInvocation, run)
	})
	combinedOutput := result.output
	branchCreated := strings.Contains(combinedOutput, generatedSSHBranchCreatedMarker)
	combinedOutput = strings.ReplaceAll(combinedOutput, generatedSSHBranchCreatedMarker, "")
	output := redactSSHScriptOutput(combinedOutput, env)
	if runErr != nil {
		r.report(req.OnProgress, "Running prepare script", PrepareStepFailed, output)
		return false, fmt.Errorf("ssh: prepare script failed: %w", runErr)
	}
	if result.failed {
		reportRecoveredPrepareScript(req.OnProgress, result, output)
		return branchCreated, nil
	}
	r.report(req.OnProgress, "Running prepare script", PrepareStepCompleted, output)
	return branchCreated, nil
}

func (r *SSHExecutor) runWindowsPrepareScriptWithResult(
	ctx context.Context,
	client *ssh.Client,
	taskDir string,
	req *ExecutorCreateRequest,
	shell string,
	script string,
) (bool, error) {
	requiredScript, err := r.resolveRequiredPrepareScript(req, taskDir, "", true)
	if err != nil {
		return false, err
	}
	prepareInvocation, requiredInvocation, err := newWindowsScriptRunnerInvocations(
		script, requiredScript, shell, constants.SetupScriptTimeout,
	)
	if err != nil {
		return false, err
	}
	env := sshRemoteContributionEnv(req, "")
	if _, _, err := sshScriptCommand(shell, env, ""); err != nil {
		return false, fmt.Errorf("ssh: prepare script environment: %w", err)
	}
	r.report(req.OnProgress, "Running prepare script", PrepareStepRunning, "")
	run := func(runCtx context.Context, command string) (string, error) {
		stdout, stderr, runErr := runPowerShellEnvelope(runCtx, client, shell, powerShellEnvelope{
			Login: true, Env: env, Script: command,
		})
		return stdout + "\n" + stderr, runErr
	}
	result, runErr := runSSHScriptWithTaskDirReservation(ctx, client, taskDir, []scriptRunnerInvocation{
		prepareInvocation, requiredInvocation,
	}, func() (scriptRunResult, error) {
		return runScriptWithRequiredInvocations(preparationContext(ctx), prepareInvocation, requiredInvocation, run)
	})
	branchCreated := strings.Contains(result.output, generatedSSHBranchCreatedMarker)
	output := redactSSHScriptOutput(strings.ReplaceAll(result.output, generatedSSHBranchCreatedMarker, ""), env)
	if runErr != nil {
		r.report(req.OnProgress, "Running prepare script", PrepareStepFailed, output)
		return false, fmt.Errorf("ssh: prepare script failed: %w", runErr)
	}
	if result.failed {
		reportRecoveredPrepareScript(req.OnProgress, result, output)
		return branchCreated, nil
	}
	r.report(req.OnProgress, "Running prepare script", PrepareStepCompleted, output)
	return branchCreated, nil
}

func runSSHScriptWithTaskDirReservation(
	ctx context.Context,
	client *ssh.Client,
	taskDir string,
	invocations []scriptRunnerInvocation,
	run func() (scriptRunResult, error),
) (scriptRunResult, error) {
	releaseActiveRoots := registerActiveScriptRunnerRoots(invocations)
	defer releaseActiveRoots()
	if err := reserveSSHTaskDir(ctx, client, taskDir, invocations...); err != nil {
		return scriptRunResult{}, err
	}
	result, runErr := run()
	if errors.Is(runErr, errEnvironmentScriptNotStopped) {
		return result, preserveUnconfirmedSSHTaskDir(ctx, client, taskDir, runErr)
	}
	if releaseErr := releaseSSHTaskDirReservation(ctx, client, taskDir); releaseErr != nil {
		return result, errors.Join(runErr, releaseErr)
	}
	return result, runErr
}

func reportRecoveredPrepareScript(callback PrepareProgressCallback, result scriptRunResult, output string) {
	if callback == nil {
		return
	}
	step := beginStep("Running prepare script")
	step.Kind = PrepareStepKindPrepareScript
	step.ExitCode = result.exitCode
	completeStepSuccess(&step)
	step.Output = output
	step.Warning = prepareFailureWarning(result)
	step.WarningDetail = output
	if result.timedOut && step.WarningDetail == "" {
		step.WarningDetail = prepareScriptTimedOutWarning
	}
	callback(step, 0, 0)
}

// sshStdinEnvImport imports the `KEY='value'` lines Kandev writes to the remote
// command's stdin. It must read stdin to EOF: bash 3.2, the /bin/bash on macOS,
// sources a FIFO by reading only the bytes buffered when it opens the file, so
// `. /dev/stdin` raced sshd's stdin forwarding and usually imported nothing.
// `eval "$(cat)"` waits for EOF in sh, bash, and zsh and keeps the values out of
// process arguments and the filesystem.
const sshStdinEnvImport = `eval "$(cat)"`

func sshScriptWithEnvironment(script string) string {
	return "set -ae\n" + sshStdinEnvImport + "\nset +a\nset -e\n" + script
}

// sshScriptCommand returns the exec command line and stdin that run script
// with env under shell: a PowerShell envelope on Windows, or a login shell that
// imports env from stdin on Linux and macOS.
func sshScriptCommand(shell string, env map[string]string, script string) (string, string, error) {
	if isPowerShellShell(shell) {
		cmd, err := newPowerShellCommand(shell, powerShellEnvelope{Login: true, Env: env, Script: script})
		return cmd.line, cmd.stdin, err
	}
	envPayload, err := buildSSHEnvInitScript(env)
	if err != nil {
		return "", "", err
	}
	return WrapLoginShell(shell, sshPOSIXCommand(sshScriptWithEnvironment(script))), envPayload, nil
}

func redactSSHScriptOutput(output string, env map[string]string) string {
	for _, value := range env {
		if value != "" {
			output = strings.ReplaceAll(output, value, "<redacted>")
		}
	}
	return lastLines(strings.TrimSpace(output), sshPrepareOutputMaxLines)
}

func sshCommandFailureDetail(stdout, stderr string, err error) string {
	detail := strings.TrimSpace(stdout + "\n" + stderr)
	if err != nil {
		if detail != "" {
			detail += "\n"
		}
		detail += err.Error()
	}
	return detail
}

func normalizeSSHRemotePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if isWindowsRemotePath(path) {
		return cleanWindowsRemotePath(path)
	}
	trimmed := strings.TrimRight(path, "/")
	if trimmed == "" {
		return "/"
	}
	return trimmed
}

func (r *SSHExecutor) verifyPrimaryCheckout(ctx context.Context, client *ssh.Client, taskDir string, req *ExecutorCreateRequest, platform SSHRemotePlatform) error {
	targetURL := getMetadataString(req.Metadata, "repository_clone_url")
	if targetURL == "" {
		return nil
	}
	probe := newSSHCheckoutProbe(ctx, client, sshShellForRemote(req.Metadata, platform), taskDir)
	canonicalTaskDir, taskDirStderr, taskDirErr := probe.run(probe.canonicalDir)
	if taskDirErr != nil {
		r.report(req.OnProgress, "Verifying primary checkout", PrepareStepFailed, sshCommandFailureDetail(canonicalTaskDir, taskDirStderr, taskDirErr))
		return fmt.Errorf("ssh: primary repository checkout is missing")
	}
	root, rootStderr, rootErr := probe.run(probe.gitRoot)
	if rootErr != nil || !sshRemotePathsEqual(root, canonicalTaskDir, platform) {
		detail := sshCommandFailureDetail(root, rootStderr, rootErr)
		if rootErr == nil {
			detail = fmt.Sprintf("checkout root %q does not match task directory %q", strings.TrimSpace(root), strings.TrimSpace(canonicalTaskDir))
		}
		r.report(req.OnProgress, "Verifying primary checkout", PrepareStepFailed, detail)
		return fmt.Errorf("ssh: primary repository checkout is missing")
	}
	origin, originStderr, originErr := probe.run(probe.gitOrigin)
	if originErr != nil || strings.TrimSpace(origin) != targetURL {
		r.report(req.OnProgress, "Verifying primary checkout", PrepareStepFailed, sshCommandFailureDetail(origin, originStderr, originErr))
		return fmt.Errorf("ssh: primary repository origin does not match configured repository")
	}
	if head, headStderr, headErr := probe.run(probe.gitHead); headErr != nil {
		r.report(req.OnProgress, "Verifying primary checkout", PrepareStepFailed, sshCommandFailureDetail(head, headStderr, headErr))
		return fmt.Errorf("ssh: primary repository has no checkout")
	}
	r.report(req.OnProgress, "Verifying primary checkout", PrepareStepCompleted, strings.TrimSpace(canonicalTaskDir))
	return nil
}

// sshCheckoutProbe holds the primary-checkout probe commands for one host
// family and the runner that executes them.
type sshCheckoutProbe struct {
	run                                                  func(command string) (string, string, error)
	canonicalDir, gitRoot, gitOrigin, gitHead, gitBranch string
}

func newSSHCheckoutProbe(ctx context.Context, client *ssh.Client, shell, taskDir string) sshCheckoutProbe {
	if isPowerShellShell(shell) {
		dir := powerShellQuote(cleanWindowsRemotePath(taskDir))
		return sshCheckoutProbe{
			run: func(command string) (string, string, error) {
				return runPowerShell(ctx, client, shell, command, true)
			},
			canonicalDir: "[Console]::Out.Write((Get-Item -LiteralPath " + dir + " -Force).FullName)",
			gitRoot:      "& git -C " + dir + " rev-parse --show-toplevel",
			gitOrigin:    "& git -C " + dir + " config --get remote.origin.url",
			gitHead:      "& git -C " + dir + " rev-parse --verify HEAD",
			gitBranch:    "& git -C " + dir + " symbolic-ref --quiet --short HEAD",
		}
	}
	dir := shellQuote(taskDir)
	return sshCheckoutProbe{
		run: func(command string) (string, string, error) {
			return runSSHCommand(ctx, client, WrapLoginShell(shell, command))
		},
		canonicalDir: "cd " + dir + " && pwd -P",
		gitRoot:      "git -C " + dir + " rev-parse --show-toplevel",
		gitOrigin:    "git -C " + dir + " config --get remote.origin.url",
		gitHead:      "git -C " + dir + " rev-parse --verify HEAD",
		gitBranch:    "git -C " + dir + " symbolic-ref --quiet --short HEAD",
	}
}

func (r *SSHExecutor) runCleanupScript(ctx context.Context, client *ssh.Client, taskDir string, metadata map[string]interface{}, env map[string]string, platform SSHRemotePlatform, instanceID, reason string) error {
	script := strings.TrimSpace(getMetadataString(metadata, MetadataKeyCleanupScript))
	if script == "" {
		return nil
	}
	if taskDir == "" {
		return fmt.Errorf("ssh: cleanup task directory is missing")
	}
	shell := sshShellForRemote(metadata, platform)
	req := &ExecutorCreateRequest{Metadata: metadata, Env: env}
	var resolved string
	var err error
	if isPowerShellShell(shell) {
		resolved, err = r.resolveWindowsSSHScript(req, taskDir, script)
	} else {
		resolved, err = r.resolveSSHScript(req, taskDir, "", script)
	}
	if err != nil {
		return err
	}
	command, envPayload, err := sshScriptCommand(shell, env, resolved)
	if err != nil {
		return err
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sshCleanupTimeout)
	defer cancel()
	stdout, stderr, runErr := runSSHCommandStdin(cleanupCtx, client, command, strings.NewReader(envPayload))
	if runErr != nil {
		r.logger.Warn("ssh cleanup script failed",
			zap.String("instance_id", instanceID), zap.String("reason", reason),
			zap.String("output", redactSSHScriptOutput(stdout+"\n"+stderr, env)), zap.Error(runErr))
		return fmt.Errorf("ssh: cleanup script failed")
	}
	r.logger.Debug("ssh cleanup script completed", zap.String("instance_id", instanceID), zap.String("reason", reason))
	return nil
}
