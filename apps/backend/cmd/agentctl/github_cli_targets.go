package main

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/kandev/kandev/internal/common/githubhost"
)

const (
	githubCLIHTTPS          = "https"
	githubCLIRepositoryFlag = "--repo"
	githubCLIHostnameFlag   = "--hostname"
)

// Explicit CLI targets cannot widen the repository scope of a managed token.
func validateGitHubCLITargets(args []string, getenv func(string) string, scope githubBrokerResolveRequest, host githubhost.Host) error {
	raw, found, err := githubCLIRepositoryArgument(args)
	if err != nil {
		return err
	}
	if !found {
		raw = strings.TrimSpace(getenv("GH_REPO"))
	}
	if raw != "" {
		repo, err := parseGitHubCLIRepository(raw, host.String())
		if err != nil {
			return err
		}
		if err := checkGitHubCLIRepositoryScope(repo, scope, host); err != nil {
			return err
		}
	}
	if operand, found := githubCLIRepositoryOperand(args, host); found {
		if err := checkGitHubCLIRepositoryScope(operand, scope, host); err != nil {
			return err
		}
	}
	return validateGitHubCLIHostArguments(args, scope, host)
}

func checkGitHubCLIRepositoryScope(repo *githubCLIRepository, scope githubBrokerResolveRequest, host githubhost.Host) error {
	if !strings.EqualFold(repo.host, host.String()) || (!scope.ScratchCLI && !scope.AccountScope && (!strings.EqualFold(repo.owner, scope.Owner) || !strings.EqualFold(repo.repo, scope.Repo))) {
		return fmt.Errorf("GitHub CLI repository is outside the managed credential scope")
	}
	return nil
}

func validateGitHubCLIHostArguments(args []string, scope githubBrokerResolveRequest, host githubhost.Host) error {
	apiCommand := githubCLICommand(args) == "api"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == githubCLIHostnameFlag || strings.HasPrefix(arg, githubCLIHostnameFlag+"=") {
			raw := strings.TrimPrefix(arg, githubCLIHostnameFlag+"=")
			if arg == githubCLIHostnameFlag {
				i++
				if i >= len(args) {
					return fmt.Errorf("GitHub CLI hostname argument is empty")
				}
				raw = args[i]
			}
			target, err := githubhost.Parse(raw)
			if err != nil || target.String() != host.String() {
				return fmt.Errorf("GitHub CLI hostname is outside the managed credential scope")
			}
			continue
		}
		if githubCLIValueFlag(arg) {
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		target := arg
		if apiCommand {
			target = strings.NewReplacer("{owner}", scope.Owner, "{repo}", scope.Repo).Replace(githubCLIAPITarget(target, host))
		}
		if strings.Contains(target, "://") {
			if err := validateGitHubCLITargetURL(target, scope, host); err != nil {
				return err
			}
		}
	}
	return nil
}

// githubCLIAPITarget expands a relative `gh api` path to its REST URL.
func githubCLIAPITarget(target string, host githubhost.Host) string {
	if strings.Contains(target, "://") {
		return target
	}
	return host.RESTURL() + "/" + strings.TrimLeft(target, "/")
}

func githubCLICommand(args []string) string {
	for i := 0; i < len(args); i++ {
		if githubCLIValueFlag(args[i]) {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return ""
}

func githubCLIValueFlag(arg string) bool {
	switch arg {
	case "--body", "-b", "--body-file", "--title", "-t", "--jq", "-q", "--template", "--header", "-H", "--field", "-F", "--raw-field", "-f", "--input":
		return true
	case githubCLIHostnameFlag, "--method", "-X", "--cache", "--preview", "-p", githubCLIRepositoryFlag, "-R":
		return true
	default:
		return false
	}
}

func validateGitHubCLITargetURL(raw string, scope githubBrokerResolveRequest, host githubhost.Host) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != githubCLIHTTPS || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("GitHub CLI target URL is invalid")
	}
	graphql, _ := url.Parse(host.GraphQLURL())
	if strings.EqualFold(u.Host, graphql.Host) && u.Path == graphql.Path {
		return nil
	}
	api, _ := url.Parse(host.RESTURL())
	if !strings.EqualFold(u.Host, host.String()) && !strings.EqualFold(u.Host, api.Host) {
		return fmt.Errorf("GitHub CLI target URL is outside the managed credential host")
	}
	if scope.ScratchCLI || scope.AccountScope {
		return nil
	}
	return validateGitHubCLITargetPath(u, api, scope)
}

func validateGitHubCLITargetPath(u, api *url.URL, scope githubBrokerResolveRequest) error {
	owner, repo, found := githubCLITargetRepository(u, api)
	if found && (!strings.EqualFold(owner, scope.Owner) || !strings.EqualFold(repo, scope.Repo)) {
		return fmt.Errorf("GitHub CLI target URL is outside the managed credential repository")
	}
	return nil
}

// githubCLITargetRepository names the repository a web or REST URL addresses.
func githubCLITargetRepository(u, api *url.URL) (string, string, bool) {
	path := strings.Trim(u.Path, "/")
	apiPath := strings.Trim(api.Path, "/")
	isAPI := strings.EqualFold(u.Host, api.Host) && (apiPath == "" || path == apiPath || strings.HasPrefix(path, apiPath+"/"))
	if isAPI {
		path = strings.TrimPrefix(strings.TrimPrefix(path, apiPath), "/")
		if !strings.HasPrefix(path, "repos/") {
			return "", "", false
		}
		path = strings.TrimPrefix(path, "repos/")
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", "", false
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git"), true
}
