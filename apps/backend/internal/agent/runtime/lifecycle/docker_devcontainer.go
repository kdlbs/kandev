package lifecycle

import (
	"context"
	"strings"

	"github.com/kandev/kandev/internal/agent/devcontainer"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/models"
)

const devcontainerStepName = "Prepare development container"

// applyDevcontainer replaces the profile's image with the one the repository
// describes, when the profile asks for it. It fails the launch rather than
// falling back: an agent in the wrong image produces misleading results.
func applyDevcontainer(
	ctx context.Context, builder devcontainer.Builder, req *ExecutorCreateRequest, cfg *ContainerConfig,
) error {
	if getMetadataString(req.Metadata, MetadataKeyDevcontainer) != boolStringTrue {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, constants.SetupScriptTimeout)
	defer cancel()

	step := beginStep(devcontainerStepName)
	reportProgress(req.OnProgress, step, 0, 1)
	image, err := prepareDevcontainer(ctx, builder, req, cfg, &step)
	if err != nil {
		completeStepError(&step, err.Error())
		reportProgress(req.OnProgress, step, 0, 1)
		return err
	}
	cfg.ImageTagOverride = image
	completeStepSuccess(&step)
	reportProgress(req.OnProgress, step, 0, 1)
	return nil
}

func prepareDevcontainer(
	ctx context.Context, builder devcontainer.Builder, req *ExecutorCreateRequest, cfg *ContainerConfig, step *PrepareStep,
) (string, error) {
	source, warnings, err := openDevcontainerSource(ctx, req)
	if err != nil {
		return "", err
	}
	config, err := source.Config(ctx)
	if err != nil {
		return "", err
	}
	if len(config.Ignored) > 0 {
		warnings = append(warnings, config.Path+": ignored "+strings.Join(config.Ignored, ", "))
	}
	step.Warning = strings.Join(warnings, "; ")
	image, err := devcontainer.EnsureImage(ctx, builder, source, config, getMetadataString(req.Metadata, MetadataKeyDevcontainerRebuild), func(line string) {
		step.Output = line
		reportProgress(req.OnProgress, *step, 0, 1)
	})
	if err != nil {
		return "", err
	}
	step.Output = image
	// The setup commands may run code of a pull request.
	cfg.PrepareScript = config.WithSetup(cfg.PrepareScript, selectedCheckoutCredentialScrubScript(req.Metadata))
	return image, nil
}

// openDevcontainerSource picks the commit whose configuration counts: the
// target of the task's pull request if the clone comes from another repository,
// or else the base branch of the clone's own one.
func openDevcontainerSource(ctx context.Context, req *ExecutorCreateRequest) (*devcontainer.Source, []string, error) {
	repositoryPath := getMetadataString(req.Metadata, MetadataKeyRepositoryPath)
	if target := req.PrimaryComparisonTarget; target != nil &&
		!models.ComparisonTargetRepositoriesEqual(target.HeadRepository, target.TargetRepository) &&
		!devcontainer.OriginIs(ctx, repositoryPath, target.TargetRepository) {
		source, err := devcontainer.OpenPullRequestTarget(ctx, repositoryPath, *target)
		return source, nil, err
	}
	baseBranch := getMetadataString(req.Metadata, MetadataKeyBaseBranch)
	warnings, err := refreshDevcontainerSource(ctx, req, repositoryPath, baseBranch)
	if err != nil {
		return nil, nil, err
	}
	source, err := devcontainer.OpenSource(ctx, repositoryPath, baseBranch, req.RefreshManagedClone != nil)
	return source, warnings, err
}

// refreshDevcontainerSource updates the backend's clone, because the container
// clones the remote and must not get the image of an older commit. Kandev's own
// clones have to be current. For a user's repository the backend may have no
// credentials, so there the state of the clone counts, with a warning.
func refreshDevcontainerSource(
	ctx context.Context, req *ExecutorCreateRequest, repositoryPath, baseBranch string,
) ([]string, error) {
	if req.RefreshManagedClone != nil {
		return nil, req.RefreshManagedClone(ctx)
	}
	if repositoryPath == "" || baseBranch == "" {
		return nil, nil
	}
	if err := devcontainer.Fetch(ctx, repositoryPath, baseBranch); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return []string{"the base branch was not updated, using the state of the local clone: " + err.Error()}, nil
	}
	return nil, nil
}
