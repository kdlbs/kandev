---
id: "01-origin-policy-and-inspection"
title: "Origin validation, plugin policy, inspection, and registration"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-001
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-002
acceptance_criteria:
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-001.4
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.1
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.2
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.5
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.6
system_design:
  - ../../specs/plugins/system-design/repository-provider-task-creation.md
  - ../../specs/workspaces/system-design/remote-repository-registration.md
---

# Task 01: Origin validation, plugin policy, inspection, and registration

## Summary

Add explicit opt-in HTTP origin validation (with default-port normalization) in
`internal/repoclone`, persist the admin-only `allow_insecure_http` policy on
`plugins/store.Record` with `PUT /api/plugins/:id/insecure-http`, and enforce
the policy with the dedicated `repository_selection_insecure_http` error code
across plugin inspection, bare URL discovery, plugin Host `Tasks.Create`,
remote repository registration, task creation, and clone URL repair (HTTP, WS,
and MCP).

## In scope

- Add `ErrInsecureHTTPDisallowed`, `ProviderOrigin(providerHost string, allowInsecureHTTP bool)`, and `ValidateCloneOrigin(cloneURL, providerHost string, allowInsecureHTTP bool)` in `apps/backend/internal/repoclone/origin.go` (preserving `HTTPSProviderOrigin` and `ValidateHTTPSCloneOrigin` as strict HTTPS defaults, rejecting `parsed.ForceQuery`, and normalizing explicit default ports `:80` on `http` and `:443` on `https` to bare lowercase host while keeping non-default ports such as `:3000`, `http://h:443`, and `https://h:80` distinct).
- Add `AllowInsecureHTTP bool` (`yaml:"allow_insecure_http,omitempty" json:"allow_insecure_http"`) to `plugins/store.Record`, `Registry.SetAllowInsecureHTTP`, upgrade preservation in `Service.Install` (resetting to `false` if `repository_providers` is dropped), `Service.SetPluginAllowInsecureHTTP` (rejecting plugins without `repository_providers`), `Service.AllowsInsecureHTTPForProvider`, `Service.AllowsInsecureHTTPForPlugin`, and `PUT /api/plugins/:id/insecure-http` (`authn.RequireAdmin()`, matching `PUT /api/plugins/:id/auto-update` response semantics with no WS broadcast).
- Update `repository_provider_inspect.go`, `repository_provider_discovery.go` (including `allowInsecureHTTP` in snapshot stability checks and ranking `RepositoryProviderErrorInsecureHTTP` above `Invalid`/`NotFound`), `host_write.go`, and `backendapp/services.go` (`pluginTaskRepositoryInput`).
- Add dedicated `RepositorySelectionErrorInsecureHTTP = "repository_selection_insecure_http"` in `internal/task/service/repository_selection.go` and explicitly map `plugins.RepositoryProviderErrorInsecureHTTP -> taskservice.RepositorySelectionErrorInsecureHTTP` in `internal/backendapp/repository_selection.go` (with a dedicated test so it does not fall through to `Unavailable`).
- Update `internal/task/handlers/errors.go` (`repositorySelectionHTTPStatus` -> `400`, `repositorySelectionWSCode` -> `validation` with `taskErrorDetails`), `internal/task/handlers/repository_remote_url_handlers.go` (preserve `RepositorySelectionError` code/details on both HTTP `writeRepositoryMutationError` and WS `repositoryMutationWSError`), and verify MCP `internal/backendapp/settings_domain_operations.go` propagates `repository_selection_insecure_http`.
- Wire `pluginInsecureHTTPPolicy` into `task/service` (`repository_selection.go`, `service_tasks.go`, `service_repository_remote_url.go`) so clean HTTP descriptors with opt-in disabled return `RepositorySelectionErrorInsecureHTTP` across explicit selection, bare URL discovery, and saved-HTTP clone URL repair, while opted-in exact-origin HTTP descriptors succeed (and HTTPS-to-HTTP repair downgrade stays rejected as `repository_selection_invalid`).

## Out of scope

- Scheme-scoped Git credential broker leases, HTTP-only lease revocation (`Broker.RevokeProviderScheme(providerID, "http")` wired into `SetPluginAllowInsecureHTTP`), `agentctl git-credential`, `repoclone` initial clone/refresh, and executor helper injection (owned by Task 02).
- Frontend settings UI, localized web error mapping, and Playwright E2E tests (owned by Task 03).
- Public documentation updates (owned by Task 04).

## Acceptance

- Regression tests fail before the change and pass after: clean HTTP descriptors fail with `ErrInsecureHTTPDisallowed` / `repository_selection_insecure_http` when opt-in is off, succeed when opt-in is on, normalize explicit default ports (`http://h:80` == `http://h`, `https://h:443` == `https://h`), and reject non-default port mismatches (`http://h:443`, `https://h:80`, `:3000` vs default), mismatched origin/scheme, userinfo, query, `ForceQuery`, fragment, or unsafe raw authority as generic invalid descriptors (`repository_selection_invalid`).
- `PUT /api/plugins/:id/insecure-http` enforces admin authorization (`403` for non-admin), rejects non-provider plugins (`400`), and persists `allow_insecure_http` across reload and in-place upgrade.
- `backendapp/repository_selection.go` explicitly maps `RepositoryProviderErrorInsecureHTTP` to `repository_selection_insecure_http` (not `repository_selection_unavailable`), and clone-URL repair surfaces `repository_selection_insecure_http` across HTTP, WS, and compact MCP while rejecting HTTPS-to-HTTP downgrades and keeping built-in GitHub strictly HTTPS-only.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/repoclone -run 'Test(HTTPSProviderOrigin|ProviderOrigin|ValidateHTTPSCloneOrigin|ValidateCloneOrigin)' -count=1)
(cd apps/backend && go test -trimpath ./internal/plugins -run 'Test.*(RepositoryProvider|InsecureHTTP|PluginTask)' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/service ./internal/task/handlers ./internal/backendapp -run 'Test.*(RepositorySelection|RemoteRepository|WorkspaceRemoteProvider|RepositoryRemoteURL|TrustedRemote)' -count=1)
```

## Files likely touched

- `apps/backend/internal/repoclone/origin.go`
- `apps/backend/internal/repoclone/origin_test.go`
- `apps/backend/internal/plugins/store/store.go`
- `apps/backend/internal/plugins/registry.go`
- `apps/backend/internal/plugins/dto.go`
- `apps/backend/internal/plugins/handlers.go`
- `apps/backend/internal/plugins/service.go`
- `apps/backend/internal/plugins/service_install.go`
- `apps/backend/internal/plugins/repository_provider_inspect.go`
- `apps/backend/internal/plugins/repository_provider_inspect_test.go`
- `apps/backend/internal/plugins/repository_provider_discovery.go`
- `apps/backend/internal/plugins/repository_provider_discovery_test.go`
- `apps/backend/internal/plugins/host_write.go`
- `apps/backend/internal/plugins/host_write_test.go`
- `apps/backend/internal/plugins/handlers_test.go`
- `apps/backend/internal/plugins/service_test.go`
- `apps/backend/internal/backendapp/repository_selection.go`
- `apps/backend/internal/backendapp/repository_selection_test.go`
- `apps/backend/internal/backendapp/repository_remote_url_settings_test.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/task/handlers/errors.go`
- `apps/backend/internal/task/handlers/errors_test.go`
- `apps/backend/internal/task/handlers/repository_remote_url_handlers.go`
- `apps/backend/internal/task/handlers/repository_remote_url_test.go`
- `apps/backend/internal/task/service/repository_selection.go`
- `apps/backend/internal/task/service/repository_selection_test.go`
- `apps/backend/internal/task/service/service_tasks.go`
- `apps/backend/internal/task/service/workspace_remote_provider.go`
- `apps/backend/internal/task/service/service_repository_remote_url.go`
- `apps/backend/internal/task/service/service_repository_remote_url_test.go`
- `apps/backend/internal/task/service/service_remote_repositories_test.go`
- `apps/backend/internal/task/service/remote_repository_test.go`

## Dependencies

None.

## Risks

- Error-ranking precedence during bare URL discovery must ensure `RepositoryProviderErrorInsecureHTTP` surfaces over generic `Invalid`/`NotFound` from unrelated plugins without masking genuine `Unavailable` failures.
- `RepositorySelectionError.Error()` must stay bounded and never include raw URLs, plugin response bodies, or upstream error details.

## Parallelism

`sequential`

## Inputs

- `docs/specs/plugins/requirements/repository-provider-task-creation.md` (`REQ-PLUGINS-REPOSITORY-TASK-CREATION-002`)
- `docs/specs/plugins/system-design/repository-provider-task-creation.md` (`Opt-in HTTP repository transport`)
- `docs/decisions/2026-11-30-opt-in-http-plugin-repository-transport.md`
- Existing per-plugin policy precedent: `Service.SetPluginAutoUpdate` (`apps/backend/internal/plugins/autoupdate.go`)

## Results

Implemented.

- Added `ErrInsecureHTTPDisallowed`, `ProviderOrigin`, and `ValidateCloneOrigin` with exact-origin HTTP admission, default-port normalization, and strict generic rejection for malformed, credentialed, query, fragment, and mismatched descriptors.
- Added host-managed `allow_insecure_http` on the plugin record, registry/service mutation with scheme-filtered revocation on disable, upgrade preservation/reset, live provider/plugin policy lookups, and admin-only `PUT /api/plugins/:id/insecure-http`.
- Wired the live policy through plugin inspection, bare discovery (including snapshot stability and failure ranking), plugin Host task validation, backendapp task-writer descriptor parsing, task preflight/trust validation, and same-identity clone URL repair.
- Added `repository_selection_insecure_http` across HTTP (`400`), WebSocket validation details, and MCP mapping, with explicit `RepositoryProviderErrorInsecureHTTP` translation.
- Tests cover origin policy and default ports, default-off inspection/discovery classification, admin persistence/authorization, upgrade carry-forward/reset, HTTP-only revocation, task preflight admission, repair opt-in, and transport error mapping.

### Verification commands

- `(cd apps/backend && go test -trimpath ./internal/repoclone -run 'Test(HTTPSProviderOrigin|ProviderOrigin|ValidateHTTPSCloneOrigin|ValidateCloneOrigin)' -count=1)` -> passed.
- `(cd apps/backend && go test -trimpath ./internal/plugins -run 'Test.*(RepositoryProvider|InsecureHTTP|PluginTask)' -count=1)` -> passed.
- `(cd apps/backend && go test -trimpath ./internal/task/service ./internal/task/handlers ./internal/backendapp -run 'Test.*(RepositorySelection|RemoteRepository|WorkspaceRemoteProvider|RepositoryRemoteURL|TrustedRemote)' -count=1)` -> passed.
