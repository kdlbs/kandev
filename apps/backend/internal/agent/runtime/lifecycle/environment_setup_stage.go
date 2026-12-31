package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/constants"
)

const (
	// EnvironmentSetupStepKindShared marks the shared setup toolchain step.
	EnvironmentSetupStepKindShared = "environment_setup_shared"
	// EnvironmentSetupStepKindRepository marks a repository setup script step.
	EnvironmentSetupStepKindRepository = "environment_setup_repository"
	// EnvironmentSetupStepKindRepositoryCheck marks a repository check command.
	EnvironmentSetupStepKindRepositoryCheck = "environment_setup_check"
)

// EnvironmentSetupRepositoryLaunch is one repository script resolved for a
// launch. The script text travels only in the launch request, never in
// session metadata.
type EnvironmentSetupRepositoryLaunch struct {
	RepositoryID string
	BaseBranch   string
	Script       string
	CheckCommand string
}

// EnvironmentSetupLaunch is the resolved saved or candidate setup that runs
// before the agent starts in a new remote environment.
type EnvironmentSetupLaunch struct {
	// Identity records which installed setup produced the scripts. Informational
	// only; execution uses the copied script values.
	RevisionID        string
	ExecutorProfileID string
	// Kind is active, candidate or verify.
	Kind          string
	SharedScript  string
	PrepareScript *string
	Repositories  []EnvironmentSetupRepositoryLaunch
	// RunChecks runs each repository's check_command during the stage. Clean
	// checks and saved-setup verification set it; ordinary task launches do
	// not.
	RunChecks bool
	// SecretBindings are the candidate revision's approved bindings. They are
	// resolved into launch environment variables by the orchestrator so a
	// clean check runs with the same credentials a later task will receive.
	SecretBindings []EnvironmentSetupSecretBindingLaunch
}

func strictEnvironmentSetupPrepareFailure(req *LaunchRequest, steps []PrepareStep) error {
	if req == nil || req.EnvironmentSetup == nil || !req.EnvironmentSetup.RunChecks || req.EnvironmentSetup.PrepareScript == nil {
		return nil
	}
	for _, step := range steps {
		if step.Kind == PrepareStepKindPrepareScript &&
			(step.Status == PrepareStepFailed || strings.TrimSpace(step.Warning) != "") {
			return errors.New("proposed prepare script failed during the clean check")
		}
	}
	return nil
}

func applyEnvironmentSetupPrepareScript(req *LaunchRequest) {
	if req != nil && req.EnvironmentSetup != nil && req.EnvironmentSetup.PrepareScript != nil {
		req.SetupScript = *req.EnvironmentSetup.PrepareScript
	}
}

// EnvironmentSetupSecretBindingLaunch identifies one secret value to add to
// the launch environment for a check task. Only the identifier travels in the
// plan; the resolved value stays in the process environment.
type EnvironmentSetupSecretBindingLaunch struct {
	Key      string
	SecretID string
}

// Empty reports whether the launch has no script to run.
func (e *EnvironmentSetupLaunch) Empty() bool {
	if e == nil {
		return true
	}
	if strings.TrimSpace(e.SharedScript) != "" {
		return false
	}
	for _, repository := range e.Repositories {
		if strings.TrimSpace(repository.Script) != "" {
			return false
		}
		if e.RunChecks && strings.TrimSpace(repository.CheckCommand) != "" {
			return false
		}
	}
	return true
}

// environmentSetupTimeoutMessage names the configuration knob that bounds the
// shared preparation budget.
const environmentSetupTimeoutMessage = "environment setup timed out; increase tasks.preparationTimeout"

type environmentSetupStageJob struct {
	name       string
	kind       string
	repository string
	script     string
	workDir    string
}

func shouldRunEnvironmentSetupStage(req *LaunchRequest, instance *ExecutorInstance) bool {
	if req == nil || instance == nil || instance.Client == nil {
		return false
	}
	if req.EnvironmentSetup.Empty() {
		return false
	}
	if req.WorkspaceReuseRequired || instance.ReusedWorkspace {
		return false
	}
	return shouldPrepareEnvironment(req)
}

// runEnvironmentSetupStage runs the shared setup script once at the workspace
// root, then each attached repository script in request order in its
// materialized directory. The scripts share the preparation timeout budget
// with bootstrap.
func (m *Manager) runEnvironmentSetupStage(
	ctx context.Context,
	req *LaunchRequest,
	instance *ExecutorInstance,
	workspacePath string,
	progressRecorder *prepareProgressRecorder,
) error {
	if !shouldRunEnvironmentSetupStage(req, instance) {
		return nil
	}
	root := strings.TrimSpace(instance.WorkspacePath)
	if root == "" {
		root = strings.TrimSpace(workspacePath)
	}
	if root == "" {
		return errors.New("environment setup requires a workspace directory")
	}
	jobs := environmentSetupStageJobs(req, root)
	if len(jobs) == 0 {
		return nil
	}
	return m.runEnvironmentSetupJobs(ctx, instance.Client, req, jobs, progressRecorder)
}

func (m *Manager) runEnvironmentSetupJobs(
	ctx context.Context,
	client agentctlCommandClient,
	req *LaunchRequest,
	jobs []environmentSetupStageJob,
	progressRecorder *prepareProgressRecorder,
) error {
	strict := req.EnvironmentSetup.RunChecks
	startedAt := progressRecorder.preparationStartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	deadline := startedAt.Add(constants.SetupScriptTimeout)
	total := len(jobs)
	offset := progressRecorder.Len()
	report := progressRecorder.Callback(offset)
	m.logger.Debug("running environment setup stage",
		zap.String("executor_profile_id", req.EnvironmentSetup.ExecutorProfileID),
		zap.String("revision_id", req.EnvironmentSetup.RevisionID),
		zap.String("kind", req.EnvironmentSetup.Kind),
		zap.String("task_id", req.TaskID),
		zap.Int("scripts", total))
	for index, job := range jobs {
		remaining := time.Until(deadline)
		if remaining <= scriptRunnerConfirmTimeout {
			step := beginEnvironmentSetupStep(job)
			if strict {
				return m.failEnvironmentSetupJob(report, index, total, &step, environmentSetupTimeoutMessage, errors.New(environmentSetupTimeoutMessage))
			}
			warnEnvironmentSetupJob(report, index, total, &step, environmentSetupTimeoutMessage)
			continue
		}
		step := beginEnvironmentSetupStep(job)
		report(step, index, total)
		result, err := runEnvironmentSetupScript(ctx, client, req, job, remaining, func(current string) {
			step.Output = boundedAgentctlOutput(current)
			report(step, index, total)
		})
		step.Output = boundedAgentctlOutput(result.output)
		step.ExitCode = result.exitCode
		if err != nil {
			message := sanitizePrepareText(err.Error(), prepareSecretEnvironmentValues(req.Env, req.ApprovedSecretEnvKeys))
			cause := &prepareResultError{message: message, cause: err}
			return m.failEnvironmentSetupJob(report, index, total, &step, message, cause)
		}
		if result.failed {
			message := scriptFailureStatus(result)
			if strict {
				return m.failEnvironmentSetupJob(report, index, total, &step, message, errors.New(message))
			}
			warnEnvironmentSetupJob(report, index, total, &step, environmentSetupWarning(job, message))
			continue
		}
		completeStepSuccess(&step)
		report(step, index, total)
	}
	return nil
}

func scriptFailureStatus(result scriptRunResult) string {
	if result.timedOut {
		return "timed out"
	}
	if result.exitCode == nil {
		return "script failed"
	}
	return fmt.Sprintf("exit status %d", *result.exitCode)
}

func runEnvironmentSetupScript(
	ctx context.Context,
	client agentctlCommandClient,
	req *LaunchRequest,
	job environmentSetupStageJob,
	remaining time.Duration,
	onOutput func(string),
) (scriptRunResult, error) {
	limit := remaining - scriptRunnerConfirmTimeout
	if limit <= 0 {
		return scriptRunResult{}, errors.New(environmentSetupTimeoutMessage)
	}
	invocation, err := newScriptRunnerInvocation([]string{"sh", "-c", job.script}, limit)
	if err != nil {
		return scriptRunResult{}, err
	}
	return runScriptWithConfirmation(ctx, invocation, func(commandCtx context.Context, command string) (string, error) {
		output, err := runAgentctlCommand(commandCtx, agentctlCommandRequest{
			Client: client, SessionID: req.SessionID, Command: command, WorkDir: job.workDir,
			Env: cloneLaunchEnv(req.Env), Timeout: invocation.runTimeout, OnOutput: onOutput,
		})
		return string(output), err
	})
}

func warnEnvironmentSetupJob(report PrepareProgressCallback, index, total int, step *PrepareStep, warning string) {
	completeStepSuccess(step)
	step.Warning = warning
	step.WarningDetail = step.Output
	report(*step, index, total)
}

func environmentSetupWarning(job environmentSetupStageJob, detail string) string {
	if job.kind == EnvironmentSetupStepKindShared {
		return fmt.Sprintf("Shared setup failed: %s", detail)
	}
	return fmt.Sprintf("Repository setup failed: %s", detail)
}

func beginEnvironmentSetupStep(job environmentSetupStageJob) PrepareStep {
	step := beginStep(job.name)
	step.Kind = "environment_setup"
	step.EnvironmentSetupKind = job.kind
	step.EnvironmentSetupRepositoryID = job.repository
	step.Command = job.script
	return step
}

func (m *Manager) failEnvironmentSetupJob(
	report PrepareProgressCallback,
	index, total int,
	step *PrepareStep,
	message string,
	cause error,
) error {
	if step == nil {
		return nil
	}
	completeStepError(step, message)
	report(*step, index, total)
	jobKind := step.EnvironmentSetupKind
	if jobKind == EnvironmentSetupStepKindShared {
		return fmt.Errorf("environment setup shared script failed: %s: %w", message, cause)
	}
	return fmt.Errorf("environment setup %s failed: %s: %w", jobKind, message, cause)
}

func environmentSetupStageJobs(req *LaunchRequest, root string) []environmentSetupStageJob {
	setup := req.EnvironmentSetup
	if setup == nil {
		return nil
	}
	jobs := make([]environmentSetupStageJob, 0, 1+len(setup.Repositories))
	if strings.TrimSpace(setup.SharedScript) != "" {
		jobs = append(jobs, environmentSetupStageJob{
			name:    "Shared tools",
			kind:    EnvironmentSetupStepKindShared,
			script:  setup.SharedScript,
			workDir: root,
		})
	}
	for _, repository := range setup.Repositories {
		jobs = appendRepositorySetupJob(jobs, req, root, repository, environmentSetupStageJob{
			name:   "Repository setup: ",
			kind:   EnvironmentSetupStepKindRepository,
			script: repository.Script,
		})
	}
	if !setup.RunChecks {
		return jobs
	}
	for _, repository := range setup.Repositories {
		jobs = appendRepositorySetupJob(jobs, req, root, repository, environmentSetupStageJob{
			name:   "Repository check: ",
			kind:   EnvironmentSetupStepKindRepositoryCheck,
			script: repository.CheckCommand,
		})
	}
	return jobs
}

// appendRepositorySetupJob completes job with the repository's label and
// directory. An empty script and a repository that is not attached to this task
// add no job.
func appendRepositorySetupJob(
	jobs []environmentSetupStageJob,
	req *LaunchRequest,
	root string,
	repository EnvironmentSetupRepositoryLaunch,
	job environmentSetupStageJob,
) []environmentSetupStageJob {
	if strings.TrimSpace(job.script) == "" {
		return jobs
	}
	index, spec, ok := matchEnvironmentSetupRepository(repository, req.RepoSpecs())
	if !ok {
		return jobs
	}
	key, err := launchRepositoryProjectionKey(req, spec, index)
	if err != nil {
		return jobs
	}
	label := spec.RepoName
	if label == "" {
		label = repository.RepositoryID
	}
	job.name += label
	job.repository = repository.RepositoryID
	job.workDir = root
	if key != "" {
		job.workDir = path.Join(root, key)
	}
	return append(jobs, job)
}

func matchEnvironmentSetupRepository(repository EnvironmentSetupRepositoryLaunch, specs []RepoLaunchSpec) (int, RepoLaunchSpec, bool) {
	matchedIndex := -1
	var matchedSpec RepoLaunchSpec
	for index, spec := range specs {
		if spec.RepositoryID != repository.RepositoryID {
			continue
		}
		if repository.BaseBranch == "" || spec.BaseBranch == repository.BaseBranch {
			return index, spec, true
		}
		if matchedIndex < 0 {
			matchedIndex = index
			matchedSpec = spec
		}
	}
	if matchedIndex >= 0 {
		return matchedIndex, matchedSpec, true
	}
	return 0, RepoLaunchSpec{}, false
}

func cloneLaunchEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(env))
	for key, value := range env {
		cloned[key] = value
	}
	return cloned
}
