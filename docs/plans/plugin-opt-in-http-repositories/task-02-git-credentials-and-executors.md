---
id: "02-git-credentials-and-executors"
title: "Scheme-scoped Git credentials and executor helper wiring"
status: done
wave: 2
depends_on:
  - "01-origin-policy-and-inspection"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-002
acceptance_criteria:
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.1
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.7
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.8
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.9
system_design:
  - ../../specs/plugins/system-design/repository-provider-task-creation.md
---

# Task 02: Scheme-scoped Git credentials and executor helper wiring

## Summary

Bind managed Git credential identities, broker leases, reissue capabilities,
`agentctl git-credential`, `repoclone` initial clone/refresh, and executor Git
config helpers explicitly to the exact `http`/`https` scheme and origin; wire
scheme-filtered HTTP lease revocation (`Broker.RevokeProviderScheme`) into
`SetPluginAllowInsecureHTTP` with live fail-closed enforcement; and prove real
smart-HTTP Git transport (`git http-backend` / `httptest`) end to end.

## In scope

- Extend `gitcredentials.RepositoryIdentity` with `Scheme`, `RepositoryIdentityInput` with `AllowInsecureHTTP` (rejecting HTTP for GitHub and rejecting SSH canonicalization against HTTP origins), and `gitcredentials.Scope` / `Redemption` / `ReissueRequest` with `Scheme` (defaulting empty to `"https"` for backward compatibility and enforcing exact scheme match in `matchesRedemption`).
- Add `Broker.RevokeProviderScheme(providerID, scheme string)` in `internal/gitcredentials/broker.go` and wire `plugins.Service.SetPluginAllowInsecureHTTP` (via `backendapp` wiring) to invoke `revokeGitCredentialProviderScheme(providerID, "http")` on disable so active HTTP leases are revoked immediately while active HTTPS leases for the same provider remain untouched.
- Add optional `Protocol string` (`json:"protocol,omitempty"`) to `githubauth.CredentialBrokerRequest`, add `CredentialProtocolEnv` to managed broker env constants/cleanup lists, and update `githubauth.managedGitCredentialHelperScope` to recognize managed `credential.http://...helper` entries without affecting GitLab helpers.
- Thread `Protocol` through `internal/github/credential_broker.go` and `controller_auth.go` into `gitcredentials.Broker.Redeem` and `Reissue`.
- Inject the single authoritative live policy callback (`plugins.Service.AllowsInsecureHTTPForProvider`) from `backendapp` into `githubBrokerScopeAuthorizer`, `repositoryCloneCredentialProvider`, `repoclone.Cloner`, and `orchestrator/executor.Executor` so launch-time helper config, initial clone, strict refresh, lease issuance, lease redemption, and capability reissue all observe the same live state. A session already prepared while opt-in was ON fails closed at redeem/reissue once opt-in is turned OFF.
- Update `apps/backend/cmd/agentctl/github_credential.go` (`gitCredentialRequestForInput` and env constructor) to require exact protocol match against `scope.Protocol` (defaulting empty to `"https"`) and forward `Protocol` to the broker.
- Update `internal/orchestrator/executor/executor_credentials.go` and `internal/agent/runtime/lifecycle/` (`remote_github_env.go`, `executor_ssh_remote_contribution.go`, `env_preparer_worktree.go`, `repository_checkout_options.go`) to emit, forward, rewrite, and clean up `credential.<scheme>://<host>.helper` for Worktree, Local, Docker, SSH, Kubernetes, Sprites, and plugin executors while keeping non-local broker URL validation strictly HTTPS.
- Add a real smart-HTTP backend integration test (loopback `httptest.NewServer` backed by `git http-backend` or smart-HTTP git handler) exercising authenticated `http://` initial clone + `git fetch` through the managed credential helper (`protocol=http`), a negative cross-scheme (`protocol=https`) rejection, and a running-session `agentctl git-credential get` test proving fail-closed denial (on both lease redemption and reissue capability) after `allow_insecure_http` is disabled.

## Out of scope

- Plugin settings UI, localized web error mapping, and Playwright E2E tests (owned by Task 03).
- Public documentation updates (owned by Task 04).
- Any `pluginsdk` protobuf changes.
- Built-in GitHub/GitLab-only `RemoteContribution` (`internal/task/models/remote_contribution.go`) and comparison-target (`internal/task/service/service_comparison_target.go`) helpers.

## Acceptance

- Real smart-HTTP integration tests (`httptest` + `git http-backend`) prove authenticated `http://` initial clone and `git fetch` succeed through the managed helper with `protocol=http`, fail closed for mismatched scheme (`https` vs `http`) or host/port/path, and fail closed for an already-running session's `agentctl git-credential get` (including reissue) after `allow_insecure_http` is disabled.
- Disabling `allow_insecure_http` via `SetPluginAllowInsecureHTTP` invokes `Broker.RevokeProviderScheme(providerID, "http")` and leaves active HTTPS leases for the same provider valid and redeemable; built-in GitHub rejects `http` unconditionally.
- `orchestrator/executor` and `agent/runtime/lifecycle` emit `credential.http://<host>.helper` + `KANDEV_GITHUB_CREDENTIAL_SCOPES` (`"protocol":"http"`) across local/worktree/container/SSH/remote executors, preserve GitLab's native `credential.http://...helper`, keep non-local broker URLs HTTPS-only, and keep pre-upgrade HTTPS broker requests and sealed reissue capabilities without `protocol`/`scheme` working as `https`.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/gitcredentials ./internal/githubauth ./internal/github ./internal/repoclone ./cmd/agentctl -count=1)
(cd apps/backend && go test -trimpath ./internal/plugins -run 'Test.*InsecureHTTP' -count=1)
(cd apps/backend && go test -trimpath ./internal/backendapp -run 'Test.*(GitCredential|PluginClone|Broker|InsecureHTTP)' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle -run 'Test.*(Credential|ManagedGit|SSHRemoteContribution|WorktreeEnv|RemoteGitHubEnv|CheckoutCredential)' -count=1)
```

## Files likely touched

- `apps/backend/internal/gitcredentials/identity.go`
- `apps/backend/internal/gitcredentials/identity_test.go`
- `apps/backend/internal/gitcredentials/broker.go`
- `apps/backend/internal/gitcredentials/broker_test.go`
- `apps/backend/internal/gitcredentials/reissue_test.go`
- `apps/backend/internal/plugins/service.go`
- `apps/backend/internal/plugins/service_test.go`
- `apps/backend/internal/githubauth/broker_request.go`
- `apps/backend/internal/githubauth/broker_request_test.go`
- `apps/backend/internal/githubauth/environment.go`
- `apps/backend/internal/githubauth/environment_managed_test.go`
- `apps/backend/internal/github/credential_broker.go`
- `apps/backend/internal/github/controller_auth.go`
- `apps/backend/internal/github/credential_broker_http_test.go`
- `apps/backend/internal/github/credential_broker_reissue_wire_test.go`
- `apps/backend/internal/backendapp/git_credentials.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/backendapp/services_github_broker_test.go`
- `apps/backend/internal/repoclone/clone.go`
- `apps/backend/internal/repoclone/clone_auth_test.go`
- `apps/backend/cmd/agentctl/github_credential.go`
- `apps/backend/cmd/agentctl/github_credential_test.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_credentials.go`
- `apps/backend/internal/orchestrator/executor/executor_credentials_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_github_env.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_github_env_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_remote_contribution.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_connection_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/env_preparer_worktree.go`
- `apps/backend/internal/agent/runtime/lifecycle/env_preparer_worktree_env_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/repository_checkout_options.go`
- `apps/backend/internal/agent/runtime/lifecycle/checkout_credential_path_test.go`

## Dependencies

- `01-origin-policy-and-inspection`

## Risks

- `agentctl` single-scope env fallback vs multi-scope `KANDEV_GITHUB_CREDENTIAL_SCOPES`: both paths must enforce exact `protocol` matching and default omitted protocol to `"https"`.
- Managed Git helper stripping/rewriting must never strip or overwrite GitLab's `credential.http://<host>.helper` (which uses `gitLabCredentialHelper`, not `ManagedGitCredentialHelper`).

## Parallelism

`sequential`

## Inputs

- `docs/specs/plugins/system-design/repository-provider-task-creation.md` (`Scheme-scoped Git credentials and helper`, `Live enforcement and lease revocation`, `Executor and lifecycle helper wiring`)
- `docs/decisions/2026-11-30-opt-in-http-plugin-repository-transport.md`

## Results

Implemented.

- Added scheme-scoped repository identities, broker scopes/redemptions/reissue requests, exact-scheme lease matching, and `RevokeProviderScheme`.
- Threaded `protocol` through the GitHub compatibility broker request/HTTP routes and `agentctl`, defaulting omitted values to HTTPS for upgrade compatibility.
- Injected the live plugin policy into the backend clone credential provider, broker authorizer, cloner, task service, and executor so launch-time helpers, initial clone, strict refresh, lease issue/redeem, and reissue all fail closed after disable.
- Emitted and cleaned `credential.http://<host>.helper` plus HTTP protocol env across Worktree, Local, Docker, SSH, Kubernetes, Sprites, and plugin executors while keeping non-local broker URLs HTTPS-only and preserving GitLab helpers.
- Tests cover HTTP identity opt-in, GitHub/empty-provider rejection, SSH non-rewrite, scheme-scoped leases and revocation, HTTPS defaults, `agentctl` protocol matching, executor HTTP helper emission/cleanup, and worktree/SSH helper scoping.
- Added a real smart-HTTP integration test using `git http-backend` over loopback for authenticated `http://` clone, strict refresh, and fail-closed behavior after disabling opt-in.
- Added a running-session fail-closed test that combines the real plugin policy service, broker revocation wiring, lease redemption, and reissue capability, plus an `agentctl git-credential get` HTTP-disable regression test.

### Verification commands

- `(cd apps/backend && go test -trimpath ./internal/gitcredentials ./internal/githubauth ./internal/github ./internal/repoclone ./cmd/agentctl -count=1)` -> passed.
- `(cd apps/backend && go test -trimpath ./internal/plugins -run 'Test.*InsecureHTTP' -count=1)` -> passed.
- `(cd apps/backend && go test -trimpath ./internal/backendapp -run 'Test.*(GitCredential|PluginClone|Broker|InsecureHTTP)' -count=1)` -> passed.
- `(cd apps/backend && go test -trimpath ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle -run 'Test.*(Credential|ManagedGit|SSHRemoteContribution|WorktreeEnv|RemoteGitHubEnv|CheckoutCredential)' -count=1)` -> passed.
