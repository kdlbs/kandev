package lifecycle

import (
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/task/models"
)

const dockerCloneLine = "git clone --depth=1 --branch {{repository.branch}} {{repository.clone_url}} {{workspace.path}}"
const globalCredentialUseHTTPPathKey = "credential.useHttpPath"

func checkoutOptionsPrepareScript(script string, options *models.RepositoryCheckoutOptions) (string, error) {
	return checkoutOptionsPrepareScriptWithReuse(script, options, false)
}

func checkoutOptionsPrepareScriptWithReuse(
	script string,
	options *models.RepositoryCheckoutOptions,
	reuseCheckout bool,
) (string, error) {
	options, err := models.NormalizeRepositoryCheckoutOptions(options)
	if err != nil {
		return "", err
	}
	if options == nil || (options.DownloadMode == models.DownloadStandard && len(options.SparseDirectories) == 0) {
		if reuseCheckout {
			return strings.Replace(script, dockerCloneLine, dockerReuseCheckoutClone(dockerCloneLine), 1), nil
		}
		return script, nil
	}
	defaultScript := DefaultPrepareScript("local_docker")
	if script != defaultScript && script != strings.ReplaceAll(defaultScript, "{{repository.setup_script}}", "") {
		return "", fmt.Errorf("checkout options require the built-in preparation script")
	}
	clone := "git clone --no-checkout --branch {{repository.branch}}"
	if options.DownloadMode == models.DownloadOnDemand {
		clone += " --filter=blob:none"
	}
	clone += " -- {{repository.clone_url}} {{workspace.path}}"
	cloneLines := []string{
		`checkout_log=$(mktemp)`,
		`trap 'rm -f "$checkout_log"' EXIT`,
		"if ! " + clone + ` 2>"$checkout_log"; then echo 'Repository clone failed. Check remote access and retry.' >&2; exit 1; fi`,
		`if grep -qi 'filtering not recognized' "$checkout_log"; then echo 'Server does not support on-demand downloads' >&2; exit 1; fi`,
	}
	lines := cloneLines
	if reuseCheckout {
		lines = append([]string{
			"if git -C {{workspace.path}} rev-parse --verify HEAD >/dev/null 2>&1; then",
			"  :",
			"elif [ -e {{workspace.path}}/.git ]; then",
			"  echo 'Existing repository checkout is incomplete.' >&2",
			"  exit 1",
			"else",
		}, lines...)
		lines = append(lines, "fi")
	}
	lines = append(lines, "cd {{workspace.path}}")
	if len(options.SparseDirectories) > 0 {
		quoted := make([]string, 0, len(options.SparseDirectories))
		for _, directory := range options.SparseDirectories {
			quoted = append(quoted, shellQuote(`"`+strings.ReplaceAll(directory, `"`, `\"`)+`"`))
		}
		lines = append(lines, `printf '%s\n' `+strings.Join(quoted, " ")+` | git sparse-checkout set --cone --stdin`)
	}
	lines = append(lines, "git read-tree -mu HEAD")
	return strings.Replace(script, dockerCloneLine, strings.Join(lines, "\n"), 1), nil
}

func dockerReuseCheckoutClone(clone string) string {
	return "if git -C {{workspace.path}} rev-parse --verify HEAD >/dev/null 2>&1; then\n" +
		"  :\n" +
		"elif [ -e {{workspace.path}}/.git ]; then\n" +
		"  echo 'Existing repository checkout is incomplete.' >&2\n" +
		"  exit 1\n" +
		"else\n" +
		"  " + clone + "\n" +
		"fi"
}

func primaryCheckoutOptions(metadata map[string]interface{}) (*models.RepositoryCheckoutOptions, error) {
	return models.GetRepositoryCheckoutOptions(metadata)
}

func (m *Manager) validateLaunchCheckoutOptions(req *LaunchRequest) error {
	for _, spec := range req.RepoSpecs() {
		options, err := models.NormalizeRepositoryCheckoutOptions(spec.CheckoutOptions)
		if err != nil {
			return err
		}
		if options == nil || (options.DownloadMode == models.DownloadStandard && len(options.SparseDirectories) == 0) {
			continue
		}
		demand, sparse := m.SupportsRepositoryCheckoutOptions(req.ExecutorType, req.SetupScript)
		if options.DownloadMode == models.DownloadOnDemand && !demand || len(options.SparseDirectories) > 0 && !sparse {
			return fmt.Errorf("repository checkout options are unavailable for this preparation path")
		}
	}
	return nil
}

func putPrimaryCheckoutOptions(metadata map[string]interface{}, req *LaunchRequest) {
	delete(metadata, models.RepositoryCheckoutOptionsKey)
	specs := req.RepoSpecs()
	if len(specs) > 0 && specs[0].CheckoutOptions != nil {
		metadata[models.RepositoryCheckoutOptionsKey] = specs[0].CheckoutOptions
	}
}

func checkoutOptionsValidationScript(options *models.RepositoryCheckoutOptions) string {
	if options == nil || len(options.SparseDirectories) == 0 {
		return ""
	}
	lines := []string{"\ncd {{workspace.path}}"}
	for _, directory := range options.SparseDirectories {
		lines = append(lines, `case "$(git --literal-pathspecs ls-tree -d HEAD -- `+shellQuote(directory)+` | cut -d ' ' -f 1)" in 040000|160000) ;; *) echo 'Selected folder is unavailable at this revision' >&2; exit 1 ;; esac`)
	}
	return strings.Join(lines, "\n") + "\n"
}

func isCredentialUseHTTPPathKey(key string) bool {
	normalized := strings.ToLower(key)
	return (strings.HasPrefix(normalized, "credential.https://") ||
		strings.HasPrefix(normalized, "credential.http://")) && strings.HasSuffix(normalized, ".usehttppath")
}

// checkoutCredentialEnvironment excludes profile controls from host Git commands.
func checkoutCredentialEnvironment(env map[string]string) map[string]string {
	result := make(map[string]string)
	for _, key := range append([]string{githubauth.CredentialHelperPathEnv, githubauth.CredentialCLIShimDirEnv}, managedGitCredentialBrokerEnvKeys...) {
		if value, ok := env[key]; ok {
			result[key] = value
		}
	}
	filtered, err := gitconfigenv.Filter(env, func(index int, entries []gitconfigenv.Entry) bool {
		entry := entries[index]
		if isManagedSetupScriptGitHelper(index, entries) {
			return true
		}
		return (entry.Key == globalCredentialUseHTTPPathKey ||
			isCredentialUseHTTPPathKey(entry.Key)) &&
			entry.Value == boolStringTrue
	})
	if err == nil {
		gitconfigenv.CopyIndexed(result, filtered)
	}
	return result
}
