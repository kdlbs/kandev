package reposync

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/common/securityutil"
)

// Supported repository providers.
const (
	ProviderGitHub = "github"
	ProviderGitLab = "gitlab"
)

// Defaults and bounds shared by repository-backed sync configurations.
const (
	DefaultBranch          = "main"
	DefaultIntervalSeconds = 300
	MinIntervalSeconds     = 60
	// MaxIntervalSeconds caps the poll interval at 30 days.
	MaxIntervalSeconds = 30 * 24 * 60 * 60
)

// Target is the user-supplied repository location of a sync source.
// GitHubHost, RepoOwner, RepoName, and ProjectPath address the built-in
// providers; GitRemote addresses a plugin-contributed provider, whose
// credential is resolved from the workspace's connection at sync time and
// never stored here.
type Target struct {
	GitHubHost      string
	Provider        string
	RepoOwner       string
	RepoName        string
	ProjectPath     string
	GitRemote       string
	Branch          string
	Path            string
	IntervalSeconds int
}

// Normalize validates the target and fills defaults. catalog supplies the
// plugin-contributed providers this deployment accepts; a nil catalog accepts
// only the built-ins. Validation failures wrap invalid, the calling feature's
// sentinel, so handlers can map them to 400.
func (t *Target) Normalize(defaultPath string, invalid error, catalog *ProviderCatalog) error {
	t.Branch = strings.TrimSpace(t.Branch)
	t.Path = strings.Trim(strings.TrimSpace(t.Path), "/")
	if err := t.normalizeProvider(invalid, catalog); err != nil {
		return err
	}
	if t.Branch == "" {
		t.Branch = DefaultBranch
	}
	if !securityutil.IsValidBranchName(t.Branch) {
		return fmt.Errorf("%w: branch is not a valid git branch name", invalid)
	}
	if t.Path == "" {
		t.Path = defaultPath
	}
	for _, segment := range strings.Split(t.Path, "/") {
		if segment == ".." {
			return fmt.Errorf("%w: path cannot contain \"..\"", invalid)
		}
	}
	if t.IntervalSeconds == 0 {
		t.IntervalSeconds = DefaultIntervalSeconds
	}
	if t.IntervalSeconds < MinIntervalSeconds {
		return fmt.Errorf("%w: interval_seconds must be at least %d", invalid, MinIntervalSeconds)
	}
	if t.IntervalSeconds > MaxIntervalSeconds {
		return fmt.Errorf("%w: interval_seconds must be at most %d", invalid, MaxIntervalSeconds)
	}
	return nil
}

// normalizeProvider validates the coordinates for the selected provider and
// clears the other provider's fields, so a switch leaves no stale values.
func (t *Target) normalizeProvider(invalid error, catalog *ProviderCatalog) error {
	t.Provider = strings.TrimSpace(t.Provider)
	if t.Provider == "" {
		t.Provider = ProviderGitHub
	}
	t.RepoOwner = strings.TrimSpace(t.RepoOwner)
	t.RepoName = strings.TrimSpace(t.RepoName)
	t.ProjectPath = strings.TrimSpace(t.ProjectPath)
	t.GitRemote = strings.TrimSpace(t.GitRemote)

	switch t.Provider {
	case ProviderGitHub:
		return t.normalizeGitHub(invalid)
	case ProviderGitLab:
		return t.normalizeGitLab(invalid)
	}
	if catalog.IsPluginProvider(t.Provider) {
		return t.normalizePluginProvider(invalid, catalog)
	}
	return fmt.Errorf(
		"%w: provider must be %q, %q, or a provider contributed by an installed plugin",
		invalid, ProviderGitHub, ProviderGitLab)
}

func (t *Target) normalizeGitHub(invalid error) error {
	if t.GitRemote != "" {
		return fmt.Errorf("%w: git_remote is only valid for plugin-contributed providers", invalid)
	}
	if t.GitHubHost == "" {
		t.GitHubHost = githubhost.Public().String()
	}
	host, err := githubhost.Parse(t.GitHubHost)
	if err != nil {
		return fmt.Errorf("%w: invalid github_host", invalid)
	}
	t.GitHubHost = host.String()
	if t.ProjectPath != "" {
		return fmt.Errorf("%w: project_path is only valid for the %q provider", invalid, ProviderGitLab)
	}
	if t.RepoOwner == "" || strings.ContainsAny(t.RepoOwner, "/ ") {
		return fmt.Errorf("%w: repo_owner is required and cannot contain slashes or spaces", invalid)
	}
	if t.RepoName == "" || strings.ContainsAny(t.RepoName, "/ ") {
		return fmt.Errorf("%w: repo_name is required and cannot contain slashes or spaces", invalid)
	}
	return nil
}

// normalizeGitLab requires a namespace path. GitLab projects live at
// arbitrarily nested paths, so the value is validated as a whole.
func (t *Target) normalizeGitLab(invalid error) error {
	t.GitHubHost = ""
	if t.GitRemote != "" {
		return fmt.Errorf("%w: git_remote is only valid for plugin-contributed providers", invalid)
	}
	if t.RepoOwner != "" || t.RepoName != "" {
		return fmt.Errorf(
			"%w: repo_owner and repo_name are only valid for the %q provider", invalid, ProviderGitHub)
	}
	if t.ProjectPath == "" {
		return fmt.Errorf("%w: project_path is required", invalid)
	}
	if strings.Contains(t.ProjectPath, " ") {
		return fmt.Errorf("%w: project_path cannot contain spaces", invalid)
	}
	segments := strings.Split(t.ProjectPath, "/")
	if len(segments) < 2 {
		return fmt.Errorf(
			"%w: project_path must include the namespace, e.g. \"group/project\"", invalid)
	}
	for _, segment := range segments {
		if segment == "" {
			return fmt.Errorf(
				"%w: project_path cannot have empty segments or leading/trailing slashes", invalid)
		}
		if segment == "." || segment == ".." {
			return fmt.Errorf("%w: project_path cannot contain \".\" or \"..\" segments", invalid)
		}
	}
	return nil
}

// normalizePluginProvider validates a plugin-contributed provider. Such a
// provider addresses its repository by Git remote alone; the built-in
// coordinate fields are rejected, and the credential is resolved from the
// workspace's connection at sync time, never stored here.
func (t *Target) normalizePluginProvider(invalid error, catalog *ProviderCatalog) error {
	provider, _ := catalog.PluginProvider(t.Provider)
	t.Provider = provider.ID
	t.GitHubHost = ""
	if t.ProjectPath != "" {
		return fmt.Errorf("%w: project_path is only valid for the %q provider", invalid, ProviderGitLab)
	}
	if t.RepoOwner != "" || t.RepoName != "" {
		return fmt.Errorf(
			"%w: repo_owner and repo_name are only valid for the %q provider", invalid, ProviderGitHub)
	}
	t.RepoOwner, t.RepoName = "", ""
	if t.GitRemote == "" {
		return fmt.Errorf("%w: git_remote is required", invalid)
	}
	if strings.ContainsAny(t.GitRemote, " \t\r\n") {
		return fmt.Errorf("%w: git_remote cannot contain whitespace", invalid)
	}
	return validateGitRemote(t.GitRemote, invalid)
}

// validateGitRemote rejects remotes that cannot carry a sync source: only
// HTTPS URLs and local file paths are fetchable, and a remote never embeds
// credentials — the credential comes from the workspace connection at sync
// time.
func validateGitRemote(remote string, invalid error) error {
	parsed, err := url.Parse(remote)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "file") {
		return fmt.Errorf("%w: git_remote must be an https URL or a local file path", invalid)
	}
	if parsed.User != nil {
		return fmt.Errorf("%w: git_remote must not contain credentials", invalid)
	}
	if parsed.Scheme == "https" && parsed.Host == "" {
		return fmt.Errorf("%w: git_remote must include a host", invalid)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("%w: git_remote must not contain a query or fragment", invalid)
	}
	return nil
}
