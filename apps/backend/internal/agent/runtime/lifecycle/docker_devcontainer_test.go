package lifecycle

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/devcontainer"
	"github.com/kandev/kandev/internal/task/models"
)

type devcontainerBuilder struct{ builds int }

func (b *devcontainerBuilder) ImageExists(context.Context, string) (bool, error) { return false, nil }

func (b *devcontainerBuilder) PullImage(context.Context, string) error { return nil }

func (b *devcontainerBuilder) BuildImage(context.Context, string, string, map[string]*string) (io.ReadCloser, error) {
	b.builds++
	return io.NopCloser(strings.NewReader(`{"stream":"built"}`)), nil
}

func (b *devcontainerBuilder) BuildImageFromContext(context.Context, devcontainer.BuildRequest) (io.ReadCloser, error) {
	return nil, io.ErrUnexpectedEOF
}

func devcontainerRepository(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".devcontainer.json"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"}, {"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "x"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

func TestApplyDevcontainer(t *testing.T) {
	launch := func(config, enabled string) (*devcontainerBuilder, ContainerConfig, []PrepareStep, error) {
		builder := &devcontainerBuilder{}
		cfg := ContainerConfig{ImageTagOverride: "profile:image", PrepareScript: "clone\n"}
		var steps []PrepareStep
		err := applyDevcontainer(t.Context(), builder, &ExecutorCreateRequest{
			Metadata: map[string]interface{}{
				MetadataKeyDevcontainer:   enabled,
				MetadataKeyRepositoryPath: devcontainerRepository(t, config),
				MetadataKeyBaseBranch:     "main",
			},
			OnProgress: func(step PrepareStep, _, _ int) { steps = append(steps, step) },
		}, &cfg)
		return builder, cfg, steps, err
	}

	const config = `{"image": "debian", "postCreateCommand": "make setup", "forwardPorts": [1]}`
	builder, cfg, steps, err := launch(config, "")
	if err != nil || builder.builds != 0 || cfg.ImageTagOverride != "profile:image" || len(steps) != 0 {
		t.Fatalf("a profile without the switch changed the launch: %+v, %v", cfg, err)
	}

	_, cfg, steps, err = launch(config, "true")
	if err != nil {
		t.Fatal(err)
	}
	last := steps[len(steps)-1]
	if !strings.HasPrefix(cfg.ImageTagOverride, "kandev/devcontainer:") || last.Status != PrepareStepCompleted ||
		!strings.Contains(last.Warning, "forwardPorts") {
		t.Fatalf("image %q, last step %+v", cfg.ImageTagOverride, last)
	}
	if _, setup, found := strings.Cut(cfg.PrepareScript, "\nclone\n"); !found || !strings.Contains(setup, "make setup") {
		t.Fatalf("setup must follow the clone:\n%s", cfg.PrepareScript)
	}

	_, _, steps, err = launch(`{"image": "debian", "privileged": true}`, "true")
	if err == nil || steps[len(steps)-1].Status != PrepareStepFailed {
		t.Fatalf("a refused configuration started anyway: %v", err)
	}
}

// The setup commands may run code of the pull request, so they must not see the
// credentials that only the clone needs.
func TestDevcontainerSetupOfAPullRequestHasNoCredentials(t *testing.T) {
	for ref, want := range map[string]string{
		"refs/heads/feature": "clone:secret setup:secret",
		"refs/pull/42/head":  "clone:secret setup:",
	} {
		cfg := ContainerConfig{PrepareScript: `printf 'clone:%s ' "$GITHUB_TOKEN"; exit 0`}
		if err := applyDevcontainer(t.Context(), &devcontainerBuilder{}, &ExecutorCreateRequest{
			Metadata: map[string]interface{}{
				MetadataKeyDevcontainer: "true",
				MetadataKeyRepositoryPath: devcontainerRepository(t,
					`{"image": "debian", "postCreateCommand": "printf 'setup:%s' \"$GITHUB_TOKEN\""}`),
				MetadataKeyBaseBranch: "main",
				metadataCheckoutRef:   ref,
			},
		}, &cfg); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-euc", strings.ReplaceAll(cfg.PrepareScript, devcontainer.WorkspaceFolder, t.TempDir()))
		cmd.Env = append(os.Environ(), "GITHUB_TOKEN=secret")
		if out, err := cmd.Output(); err != nil || string(out) != want {
			t.Errorf("%s: got %q, %v; want %q", ref, out, err, want)
		}
	}
}

func TestApplyDevcontainerRefreshesTheClone(t *testing.T) {
	repository := devcontainerRepository(t, `{"image": "debian"}`)
	launch := func(branch string, refresh func(context.Context) error) (PrepareStep, error) {
		var last PrepareStep
		err := applyDevcontainer(t.Context(), &devcontainerBuilder{}, &ExecutorCreateRequest{
			Metadata: map[string]interface{}{
				MetadataKeyDevcontainer: "true", MetadataKeyRepositoryPath: repository, MetadataKeyBaseBranch: branch,
			},
			RefreshManagedClone: refresh,
			OnProgress:          func(step PrepareStep, _, _ int) { last = step },
		}, &ContainerConfig{})
		return last, err
	}
	git := func(args ...string) error {
		return exec.Command("git", append([]string{"-C", repository}, args...)...).Run()
	}

	if _, err := launch("new", func(context.Context) error {
		return git("update-ref", "refs/remotes/origin/new", "main")
	}); err != nil {
		t.Fatalf("a branch that the refresh brings was not used: %v", err)
	}
	if _, err := launch("main", func(context.Context) error { return io.ErrUnexpectedEOF }); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("started from a clone that could not be refreshed: %v", err)
	}

	if err := git("remote", "add", "origin", filepath.Join(t.TempDir(), "gone")); err != nil {
		t.Fatal(err)
	}
	if step, err := launch("main", nil); err != nil || !strings.Contains(step.Warning, "state of the local clone") {
		t.Fatalf("a user's repository without access must start with a warning: %+v, %v", step, err)
	}
}

// A task can have the fork itself as its repository. The author of the pull
// request controls every branch there, so the target repository decides.
func TestApplyDevcontainerUsesTheTargetOfAForkPullRequest(t *testing.T) {
	upstream := devcontainerRepository(t, `{"image": "debian", "postCreateCommand": "echo upstream"}`)
	fork := devcontainerRepository(t, `{"image": "debian", "postCreateCommand": "echo fork"}`)
	const upstreamURL = "https://github.com/upstream/project.git"
	if out, err := exec.Command("git", "-C", fork, "config", "url."+upstream+".insteadOf", upstreamURL).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	repository := func(owner, id string) models.ComparisonTargetRepository {
		return models.ComparisonTargetRepository{
			Host: "github.com", Path: owner + "/project", ProviderID: id,
			RemoteURL: "https://github.com/" + owner + "/project.git",
		}
	}
	refreshed := 0
	launch := func(target *models.ComparisonTarget) (string, error) {
		var cfg ContainerConfig
		err := applyDevcontainer(t.Context(), &devcontainerBuilder{}, &ExecutorCreateRequest{
			Metadata: map[string]interface{}{
				MetadataKeyDevcontainer: "true", MetadataKeyRepositoryPath: fork, MetadataKeyBaseBranch: "main",
			},
			PrimaryComparisonTarget: target,
			RefreshManagedClone: func(ctx context.Context) error {
				refreshed++
				return exec.CommandContext(ctx, "git", "-C", fork, "update-ref", "refs/remotes/origin/main", "main").Run()
			},
		}, &cfg)
		return cfg.PrepareScript, err
	}
	target := &models.ComparisonTarget{
		Version: models.ComparisonTargetVersion, Provider: models.ComparisonTargetProviderGitHub,
		Kind: models.ComparisonTargetKindPullRequest, Number: 1, HeadBranch: "feature", TargetBranch: "main",
		HeadRepository: repository("fork", "2"), TargetRepository: repository("upstream", "1"),
	}

	if script, err := launch(target); err != nil || !strings.Contains(script, "echo upstream") {
		t.Fatalf("the fork chose its own configuration: %v\n%s", err, script)
	}
	target.TargetBranch = "missing"
	if _, err := launch(target); err == nil {
		t.Fatal("started without the target branch")
	}
	target.TargetBranch = "main"

	// Where the task has the target repository itself, its clone is refreshed
	// with the provider's credentials instead of a fetch that has none.
	origin := func(url string) {
		if out, err := exec.Command("git", "-C", fork, "config", "remote.origin.url", url).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	origin(target.HeadRepository.RemoteURL)
	if script, err := launch(target); err != nil || !strings.Contains(script, "echo upstream") {
		t.Fatalf("a clone of the fork must not choose the configuration: %v\n%s", err, script)
	}
	for _, url := range []string{target.TargetRepository.RemoteURL, "git@github.com:upstream/project.git"} {
		origin(url)
		refreshed = 0
		if _, err := launch(target); err != nil || refreshed != 1 {
			t.Fatalf("%s: refreshed %d times: %v", url, refreshed, err)
		}
	}

	target.HeadRepository = target.TargetRepository
	if script, err := launch(target); err != nil || !strings.Contains(script, "echo fork") {
		t.Fatalf("a pull request inside the repository must use that repository: %v\n%s", err, script)
	}
}
