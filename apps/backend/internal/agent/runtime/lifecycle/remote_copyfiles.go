package lifecycle

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	client "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree/copyfiles"
)

// shipRemoteCopyfilesForLaunch fires runRemoteCopyfiles once for the
// single-repo top-level spec, or once per RepoLaunchSpec for multi-repo
// launches. Each invocation gets its own progressRecorder.Callback so
// the step ends up at the recorder's current tail; passing StepIndex=0
// and TotalSteps=1 then resolves to absolute positions correctly,
// regardless of where the prior steps left the recorder.
func shipRemoteCopyfilesForLaunch(
	ctx context.Context,
	log *logger.Logger,
	req *LaunchRequest,
	cli *client.Client,
	runtimeProgress PrepareProgressCallback,
	progressRecorder *prepareProgressRecorder,
) {
	type repoCopy struct {
		sourceRepoPath string
		copyFilesSpec  string
		repoSubpath    string
	}
	var jobs []repoCopy
	if specs := req.Repositories; len(specs) > 0 {
		for index, spec := range specs {
			repoSubpath := spec.RepoName
			if usesRemoteWorkspaceMaterialization(req) {
				var err error
				repoSubpath, err = launchRepositoryProjectionKey(req, spec, index)
				if err != nil {
					log.Warn("remote-copyfiles: resolve workspace repository path failed",
						zap.String("repository", spec.RepoName), zap.Error(err))
					continue
				}
			}
			jobs = append(jobs, repoCopy{
				sourceRepoPath: spec.RepositoryPath,
				copyFilesSpec:  spec.CopyFiles,
				repoSubpath:    repoSubpath,
			})
		}
	} else if req.RepositoryPath != "" {
		repoSubpath := "" // most single-repo remote runtimes keep the checkout at the workspace root
		if usesRemoteWorkspaceMaterialization(req) && req.ExecutorType == string(models.ExecutorTypePluginRemote) {
			specs := req.RepoSpecs()
			if len(specs) > 0 {
				var err error
				repoSubpath, err = launchRepositoryProjectionKey(req, specs[0], 0)
				if err != nil {
					log.Warn("remote-copyfiles: resolve workspace repository path failed", zap.Error(err))
					return
				}
			}
		}
		jobs = append(jobs, repoCopy{
			sourceRepoPath: req.RepositoryPath,
			copyFilesSpec:  req.CopyFiles,
			repoSubpath:    repoSubpath,
		})
	}
	for _, j := range jobs {
		if strings.TrimSpace(j.copyFilesSpec) == "" {
			continue
		}
		// Create a fresh recorder callback at the current tail per job so
		// passing StepIndex=0 / TotalSteps=1 lands at the right absolute
		// index regardless of how many steps the previous job appended.
		var jobProgress PrepareProgressCallback
		if runtimeProgress != nil {
			jobProgress = progressRecorder.Callback(progressRecorder.Len())
		}
		runRemoteCopyfiles(ctx, log, remoteCopyfilesRequest{
			SourceRepoPath: j.sourceRepoPath,
			CopyFilesSpec:  j.copyFilesSpec,
			RepoSubpath:    j.repoSubpath,
			Client:         cli,
			OnProgress:     jobProgress,
			StepIndex:      0,
			TotalSteps:     1,
		})
	}
}

// remoteCopyfilesRequest carries the inputs runRemoteCopyfiles needs.
// Bundled so the call site in manager_launch.go stays readable —
// remote-copy is a side action after CreateInstance, not part of the
// executor's prepare pipeline.
type remoteCopyfilesRequest struct {
	SourceRepoPath string
	CopyFilesSpec  string
	RepoSubpath    string // optional: per-repo subdir under workspace (multi-repo)
	Client         *client.Client
	OnProgress     PrepareProgressCallback
	StepIndex      int
	TotalSteps     int
}

// runRemoteCopyfiles plans copy_files entries from the host source repo,
// ships them via agentctl, and emits a single "Copy N ignored files"
// prepare step matching the worktree path's naming. Best-effort: a
// failure logs + emits a warning on the step but never aborts the
// launch (parallels worktree.Manager.copyConfiguredFiles).
//
// Used by remote executors that clone their workspace through agentctl and
// therefore cannot receive copy_files seeding through the host-side worktree.
func runRemoteCopyfiles(ctx context.Context, log *logger.Logger, req remoteCopyfilesRequest) {
	if req.Client == nil || strings.TrimSpace(req.CopyFilesSpec) == "" || req.SourceRepoPath == "" {
		return
	}
	patterns := copyfiles.Parse(req.CopyFilesSpec)
	if len(patterns) == 0 {
		return
	}

	entries, planWarnings, err := copyfiles.Plan(ctx, req.SourceRepoPath, patterns, zapOrNil(log))
	if err != nil {
		log.Warn("remote-copyfiles: plan failed",
			zap.String("source", req.SourceRepoPath),
			zap.Error(err))
		if req.OnProgress != nil {
			req.OnProgress(buildCopyFilesStep(nil,
				append(planWarnings, "plan failed: "+err.Error()), req.RepoSubpath),
				req.StepIndex, req.TotalSteps)
		}
		return
	}

	var copied []string
	var shipWarnings []string
	if len(entries) > 0 {
		resp, err := req.Client.CopyFiles(ctx, req.RepoSubpath, entries)
		if err != nil {
			log.Warn("remote-copyfiles: ship failed",
				zap.String("repo_subpath", req.RepoSubpath),
				zap.Error(err))
			shipWarnings = append(shipWarnings, "ship failed: "+err.Error())
		}
		if resp != nil {
			copied = resp.Copied
			shipWarnings = append(shipWarnings, resp.Warnings...)
		}
	}

	allWarnings := append(planWarnings, shipWarnings...) //nolint:gocritic // intentional new slice
	if len(copied) == 0 && len(allWarnings) == 0 {
		return
	}
	if req.OnProgress == nil {
		return
	}
	req.OnProgress(buildCopyFilesStep(copied, allWarnings, req.RepoSubpath), req.StepIndex, req.TotalSteps)
}

// buildCopyFilesStep returns the "Copy N ignored files" prepare step
// shared by the worktree (host-side) and remote (Docker/Sprites) paths.
// Centralised so the user-facing wording stays in lockstep — the only
// difference between the two callers is when in the launch pipeline the
// step gets emitted.
func buildCopyFilesStep(copied []string, warnings []string, repoLabel string) PrepareStep {
	const (
		nameZero = "Copy ignored files"
		nameOne  = "Copy 1 ignored file"
	)
	var name string
	switch len(copied) {
	case 0:
		name = nameZero
	case 1:
		name = nameOne
	default:
		name = fmt.Sprintf("Copy %d ignored files", len(copied))
	}
	if repoLabel != "" {
		name = fmt.Sprintf("%s (%s)", name, repoLabel)
	}
	step := beginStep(name)
	if len(copied) > 0 {
		step.Output = strings.Join(copied, "\n")
	}
	if len(warnings) > 0 {
		step.Warning = warnings[0]
		if len(warnings) > 1 {
			step.WarningDetail = strings.Join(warnings, "\n")
		}
	}
	completeStepSuccess(&step)
	return step
}

// zapOrNil returns the underlying *zap.Logger or nil when log is nil.
// Plan/WriteEntries accept a nil logger.
func zapOrNil(log *logger.Logger) *zap.Logger {
	if log == nil {
		return nil
	}
	return log.Zap()
}
