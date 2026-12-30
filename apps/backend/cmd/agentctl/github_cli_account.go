package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/githubauth"
)

// selectGitHubCLICredential keeps attached targets on their repository lease and
// uses the account lease only for a command that no repository lease admits.
func selectGitHubCLICredential(
	ctx context.Context,
	args []string,
	getenv func(string) string,
	httpClient *http.Client,
) (*githubCredentialBrokerClient, githubhost.Host, error) {
	account, attached, hasAccount := githubCLIAccountScopes(getenv)
	if hasAccount {
		scope, byURL, found := attachedGitHubCLIScope(ctx, args, getenv, attached)
		if found {
			return attachedGitHubCLICredential(args, getenv, httpClient, scope, byURL)
		}
	}
	client, err := newGitHubCLIShimCredentialBrokerClient(ctx, args, getenv, httpClient)
	var host githubhost.Host
	if err == nil && client.request.AccountScope && !githubCLIAccountRoutes(args, getenv, client.request) {
		err = errGitHubCLIAccountHost
	}
	if err == nil {
		host, err = admitGitHubCLITargets(args, getenv, client.request)
	}
	if err == nil {
		return client, host, nil
	}
	if !hasAccount {
		return nil, host, err
	}
	accountHost, accountErr := admitGitHubCLITargets(args, getenv, account)
	if accountErr != nil || !githubCLIAccountRoutes(args, getenv, account) {
		return nil, host, err
	}
	client, accountErr = newGitHubCredentialBrokerClientForRequest(getenv, httpClient, account)
	if accountErr != nil {
		return nil, host, err
	}
	return client, accountHost, nil
}

func githubCLIAccountScopes(getenv func(string) string) (githubBrokerResolveRequest, []githubBrokerResolveRequest, bool) {
	var scopes []githubBrokerResolveRequest
	if json.Unmarshal([]byte(getenv(githubauth.CredentialScopesEnv)), &scopes) != nil {
		return githubBrokerResolveRequest{}, nil, false
	}
	var account githubBrokerResolveRequest
	attached := make([]githubBrokerResolveRequest, 0, len(scopes))
	found := false
	for _, scope := range scopes {
		if scope.AccountScope {
			account, found = scope, true
			continue
		}
		attached = append(attached, scope)
	}
	return account, attached, found
}

// attachedGitHubCLIScope finds the attached repository a command targets. URL and
// API path arguments decide over the repository flag, environment, and checkout.
func attachedGitHubCLIScope(
	ctx context.Context,
	args []string,
	getenv func(string) string,
	attached []githubBrokerResolveRequest,
) (githubBrokerResolveRequest, bool, bool) {
	effective, err := githubCLIEffectiveHost(args, getenv)
	if err != nil {
		return githubBrokerResolveRequest{}, false, false
	}
	hosts := []githubhost.Host{effective}
	for _, scope := range attached {
		if host, err := githubhost.Parse(scope.Host); err == nil {
			hosts = append(hosts, host)
		}
	}
	targets := githubCLIURLRepositories(args, effective, hosts)
	if operand, found := githubCLIRepositoryOperand(args, effective); found {
		targets = append(targets, *operand)
	}
	for _, target := range targets {
		for _, scope := range attached {
			if sameGitHubCLIRepository(scope, target) {
				return scope, true, true
			}
		}
	}
	if len(targets) > 0 {
		return githubBrokerResolveRequest{}, false, false
	}
	target, err := resolveGitHubCLIRepository(ctx, args, getenv)
	if err != nil || target == nil {
		return githubBrokerResolveRequest{}, false, false
	}
	for _, scope := range attached {
		if sameGitHubCLIRepository(scope, *target) {
			return scope, false, true
		}
	}
	return githubBrokerResolveRequest{}, false, false
}

func sameGitHubCLIRepository(scope githubBrokerResolveRequest, target githubCLIRepository) bool {
	return strings.EqualFold(scope.Host, target.host) &&
		strings.EqualFold(scope.Owner, target.owner) && strings.EqualFold(scope.Repo, target.repo)
}

// githubCLIEffectiveHost is the host a relative API path addresses: the
// hostname flag, then the repository selector, then the configured default.
func githubCLIEffectiveHost(args []string, getenv func(string) string) (githubhost.Host, error) {
	for i, arg := range args {
		if value, found := strings.CutPrefix(arg, githubCLIHostnameFlag+"="); found {
			return githubhost.Parse(value)
		}
		if arg == githubCLIHostnameFlag && i+1 < len(args) {
			return githubhost.Parse(args[i+1])
		}
	}
	fallback := strings.TrimSpace(getenv("GH_HOST"))
	if fallback == "" {
		fallback = strings.TrimSpace(getenv(githubauth.CredentialHostEnv))
	}
	raw, found, err := githubCLIRepositoryArgument(args)
	if err != nil {
		return githubhost.Host{}, err
	}
	if !found {
		raw = strings.TrimSpace(getenv("GH_REPO"))
	}
	if raw == "" {
		return githubhost.Parse(fallback)
	}
	repo, err := parseGitHubCLIRepository(raw, fallback)
	if err != nil {
		return githubhost.Host{}, err
	}
	return githubhost.Parse(repo.host)
}

// githubCLIURLRepositories lists repositories named by URL or API path
// arguments on any of hosts. Relative API paths belong to the effective host.
// Placeholder paths follow the flag or checkout, so they are skipped.
func githubCLIURLRepositories(args []string, effective githubhost.Host, hosts []githubhost.Host) []githubCLIRepository {
	apiCommand := githubCLICommand(args) == "api"
	var repositories []githubCLIRepository
	for i := 0; i < len(args); i++ {
		if githubCLIValueFlag(args[i]) {
			i++
			continue
		}
		target := args[i]
		if strings.HasPrefix(target, "-") {
			continue
		}
		if apiCommand {
			target = githubCLIAPITarget(target, effective)
		}
		if repository, found := githubCLIURLRepository(target, hosts); found {
			repositories = append(repositories, repository)
		}
	}
	return repositories
}

func githubCLIURLRepository(target string, hosts []githubhost.Host) (githubCLIRepository, bool) {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != githubCLIHTTPS {
		return githubCLIRepository{}, false
	}
	for _, host := range hosts {
		api, err := url.Parse(host.RESTURL())
		if err != nil || (!strings.EqualFold(u.Host, host.String()) && !strings.EqualFold(u.Host, api.Host)) {
			continue
		}
		owner, repo, found := githubCLITargetRepository(u, api)
		if strings.ContainsAny(owner+repo, "{}") {
			// A placeholder names no repository; the flag or checkout decides instead.
			return githubCLIRepository{}, false
		}
		return githubCLIRepository{host: host.String(), owner: owner, repo: repo}, found
	}
	return githubCLIRepository{}, false
}

// attachedGitHubCLICredential never falls back: a rejected or denied attached
// repository is final. A URL target overrides the repository selector, so only
// the selector's host is checked then.
func attachedGitHubCLICredential(
	args []string,
	getenv func(string) string,
	httpClient *http.Client,
	scope githubBrokerResolveRequest,
	byURL bool,
) (*githubCredentialBrokerClient, githubhost.Host, error) {
	host, err := githubhost.Parse(scope.Host)
	if err != nil {
		return nil, host, fmt.Errorf("invalid authorized GitHub host: %w", err)
	}
	if byURL {
		err = validateGitHubCLISelectorHost(args, getenv, host)
		if err == nil {
			err = validateGitHubCLIHostArguments(args, scope, host)
		}
	} else {
		err = validateGitHubCLITargets(args, getenv, scope, host)
	}
	if err != nil {
		return nil, host, err
	}
	client, err := newGitHubCredentialBrokerClientForRequest(getenv, httpClient, scope)
	return client, host, err
}

func validateGitHubCLISelectorHost(args []string, getenv func(string) string, host githubhost.Host) error {
	raw, found, err := githubCLIRepositoryArgument(args)
	if err != nil {
		return err
	}
	if !found {
		raw = strings.TrimSpace(getenv("GH_REPO"))
	}
	if raw == "" {
		return nil
	}
	repo, err := parseGitHubCLIRepository(raw, host.String())
	if err != nil {
		return err
	}
	if !strings.EqualFold(repo.host, host.String()) {
		return fmt.Errorf("GitHub CLI repository is outside the managed credential scope")
	}
	return nil
}

func admitGitHubCLITargets(args []string, getenv func(string) string, scope githubBrokerResolveRequest) (githubhost.Host, error) {
	host, err := githubhost.Parse(scope.Host)
	if err != nil {
		return host, fmt.Errorf("invalid authorized GitHub host: %w", err)
	}
	return host, validateGitHubCLITargets(args, getenv, scope, host)
}

// githubCLIRepositorySubcommands take a repository as their first operand.
var githubCLIRepositorySubcommands = map[string]bool{
	"view": true, "clone": true, "fork": true, "sync": true,
	"edit": true, "archive": true, "delete": true, "rename": true,
}

// githubCLIRepositoryOperand returns the repository named by `gh repo <command>`.
func githubCLIRepositoryOperand(args []string, host githubhost.Host) (*githubCLIRepository, bool) {
	positional := githubCLIPositionals(args)
	if len(positional) < 3 || positional[0] != "repo" || !githubCLIRepositorySubcommands[positional[1]] {
		return nil, false
	}
	repo, err := parseGitHubCLIRepository(positional[2], host.String())
	if err != nil || strings.ContainsAny(repo.owner+repo.repo, "{}") {
		return nil, false
	}
	return repo, true
}

// githubCLIPositionals lists arguments that are neither flags nor flag values.
func githubCLIPositionals(args []string) []string {
	var positional []string
	for i := 0; i < len(args); i++ {
		if githubCLIValueFlag(args[i]) {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			positional = append(positional, args[i])
		}
	}
	return positional
}

var errGitHubCLIAccountHost = fmt.Errorf("GitHub CLI host is outside the managed account credential host")

// githubCLIAccountRoutes reports whether the account lease's host is where the command runs.
func githubCLIAccountRoutes(args []string, getenv func(string) string, account githubBrokerResolveRequest) bool {
	host, err := githubhost.Parse(account.Host)
	return err == nil && githubCLIRoutesToHost(args, getenv, host)
}

// githubCLIRoutesToHost reports whether a command without an absolute URL runs on
// host. A URL names its own host, and the scope check validates that host.
func githubCLIRoutesToHost(args []string, getenv func(string) string, host githubhost.Host) bool {
	for _, arg := range args {
		if strings.Contains(arg, "://") {
			return true
		}
	}
	effective, err := githubCLIEffectiveHost(args, getenv)
	return err == nil && strings.EqualFold(effective.String(), host.String())
}
