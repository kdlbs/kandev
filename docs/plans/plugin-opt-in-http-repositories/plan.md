---
created: 2026-11-30
status: done
requirements:
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-001
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-002
system_design:
  - ../../specs/plugins/system-design/repository-provider-task-creation.md
  - ../../specs/workspaces/system-design/remote-repository-registration.md
legacy_specs: []
---

# Implementation Plan: Opt-In HTTP Transport for Plugin Repository Providers

## Overview

Resolves [GitHub issue #5600](https://github.com/kdlbs/kandev/issues/5600) by
adding an explicit, admin-managed, per-plugin `allow_insecure_http` opt-in
(disabled by default) for installed repository-provider plugins while keeping
HTTPS as the strict default across Kandev.

Confirmed root cause: plugin descriptor validation, trusted-descriptor
persistence, clone URL repair, initial clone/refresh, managed Git credential
identity/broker/helper, and executor Git config helper injection hardcode
`https://` (`repoclone.HTTPSProviderOrigin`, `repoclone.ValidateHTTPSCloneOrigin`,
`gitcredentials.ResolveRepositoryIdentity`, `agentctl git-credential`, and
`credential.https://...helper` keys). As a result, a self-hosted HTTP Forgejo
or Gitea plugin returns a valid `http://` descriptor that fails registration
and task creation with a generic invalid-descriptor error. Built-in
GitHub/GitLab-only contribution and comparison-target helpers
(`internal/task/models/remote_contribution.go`,
`internal/task/service/service_comparison_target.go`) also construct HTTPS URLs
and remain deliberately out of scope because plugin repository providers do not
participate in those flows.

Implementation order:

1. **Task 01 (Origin validation, plugin policy, inspection, registration, and repair):** establishes the durable `allow_insecure_http` policy on `store.Record`, admin API, canonical exact-origin HTTP validation (including default-port normalization), dedicated `repository_selection_insecure_http` error code across HTTP/WS/MCP, and server-side registration/task-create/repair enforcement.
2. **Task 02 (Scheme-scoped Git credentials, revocation, and executor wiring):** carries exact `http`/`https` scheme binding through `gitcredentials`, `githubauth`, `github` broker routes, `repoclone`, `agentctl git-credential`, `orchestrator/executor`, and `agent/runtime/lifecycle` across all executors, wires scheme-filtered `RevokeProviderScheme(providerID, "http")` into `SetPluginAllowInsecureHTTP`, and adds a real smart-HTTP (`git http-backend` / `httptest`) clone+fetch integration test and running-session revoke test.
3. **Task 03 (Plugin settings UI, localized error surfaces, i18n, and desktop/phone E2E):** adds the admin-only `Allow insecure HTTP` toggle and cleartext-credential warning on `Settings > Plugins > <plugin>`, maps `repository_selection_insecure_http` to localized i18next copy across all three rendered web surfaces (`task-create-dialog-submit.tsx`, `workspace-add-remote-repository-dialog.tsx`, `use-submit-workspace-sources.ts`), extends `cmd/plugin-fixture` with an HTTP fixture descriptor, and adds desktop/phone Playwright verification.
4. **Task 04 (Public documentation):** updates operator (`docs/public/plugins.md`) and plugin-author (`docs/public/plugins-authoring.md`, `docs/public/plugins-manifest.md`) documentation with the toggle, default HTTPS requirements, opt-in HTTP caveats, cleartext warnings, and TLS reverse-proxy guidance. Runs in wave 3 (`parallel-safe` with Task 03, disjoint `docs/public/*` files) once Task 01 settles the backend contract.

Task 01 runs first because Tasks 02, 03, and 04 depend on the policy field,
API, error code, and `repoclone` origin helpers. Task 02 completes scheme-scoped
credentials, HTTP-only lease revocation, and the real smart-HTTP transport
proof before Task 03 verifies the end-to-end UI flow.

## Scope

### In scope

- Canonical exact-origin `http://` validation opt-in (with default-port normalization `:80` on `http` and `:443` on `https`) and `ErrInsecureHTTPDisallowed` sentinel in `internal/repoclone/origin.go`.
- Host-managed `AllowInsecureHTTP` field on `plugins/store.Record`, `Registry.SetAllowInsecureHTTP`, `PUT /api/plugins/:id/insecure-http` admin route, and upgrade preservation.
- Dedicated `repository_selection_insecure_http` error code across HTTP, WS, and MCP surfaces, explicit `RepositoryProviderErrorInsecureHTTP` mapping in `backendapp/repository_selection.go`, and opt-in HTTP admission across `repositories.inspect`, bare URL discovery, plugin Host `Tasks.Create`, remote repository registration, task creation, and same-identity clone URL repair (`repository_remote_url_handlers.go` HTTP/WS + MCP).
- Explicit `Scheme`/`Protocol` scoping across `gitcredentials.RepositoryIdentity`, `gitcredentials.Broker` (issue, redeem, reissue, and `RevokeProviderScheme(providerID, "http")` wired into `SetPluginAllowInsecureHTTP`), `githubauth.CredentialBrokerRequest`, `github` broker routes, `repoclone` initial clone/refresh, `agentctl git-credential`, `orchestrator/executor`, and `agent/runtime/lifecycle` (Worktree, Local, Docker, SSH, Kubernetes, Sprites, and plugin executors), plus a real smart-HTTP (`httptest` / `git http-backend`) clone+fetch+cross-scheme test and a running-session fail-closed-after-disable test.
- Admin-only `PluginRepositoryTransportSetting` section in `Settings > Plugins > <plugin>` with cleartext-credential warning, localized `repository_selection_insecure_http` error mapping across task creation, workspace remote-repository registration, and add-workspace-sources dialogs in all supported web locales, unconditional `cmd/plugin-fixture` HTTP descriptor support, unit/component tests, and desktop + `mobile-chrome` Playwright tests.
- Public documentation updates in `docs/public/plugins.md`, `docs/public/plugins-authoring.md`, and `docs/public/plugins-manifest.md`.

### Out of scope

- Changing `pluginsdk` protobuf contracts (existing plugins such as `kandev-plugin-forgejo` v0.5.0 work unchanged).
- Allowing `http://` for built-in GitHub or weakening non-local executor HTTPS requirements for Kandev's own credential broker URL.
- Per-workspace HTTP overrides (deferred unless concrete multi-tenant demand arises; per-plugin policy matches existing instance-level plugin installation and `config_schema` ownership).
- Rewriting SSH clone URLs to HTTP or allowing HTTPS-to-HTTP downgrade during clone URL repair.
- Changing built-in GitHub/GitLab-only `RemoteContribution` (`internal/task/models/remote_contribution.go`) or comparison-target reconciliation (`internal/task/service/service_comparison_target.go`), which are not used by plugin repository providers today.

## Technical approach

### Simplicity rationale (KISS)

Storing `AllowInsecureHTTP bool` on `store.Record` (the exact pattern already
used by `AutoUpdate`) requires zero SQL migrations, zero extra lookup stores,
and zero `pluginsdk` wire changes. Extending `gitcredentials.Scope` and
`CredentialBrokerRequest` with an optional `Scheme`/`Protocol` field (defaulting
to `"https"` when omitted) keeps all existing HTTPS callers and sealed reissue
capabilities wire-compatible while preventing cross-scheme credential misuse.

### Provider and transport compatibility matrix

| Provider / transport | Identity / policy shape | Intended behavior | Verification evidence | Unsupported-shape fallback |
| --- | --- | --- | --- | --- |
| Built-in GitHub (`https`, `ssh`) | Always HTTPS-only | Unchanged; `http://` always rejected even if any plugin opts in | `internal/gitcredentials`, `internal/backendapp`, `internal/task/service` | `repository_selection_invalid` / `ErrScopeDenied` |
| Built-in GitLab (`https`, `http`, `ssh`) | Existing workspace GitLab connection | Unchanged; native GitLab helper unaffected by managed helper filtering | `internal/orchestrator/executor`, `internal/githubauth` | Existing workspace origin verification |
| Plugin provider (`https://`) | Default (`allow_insecure_http=false`) or opted in | Unchanged; exact HTTPS origin required | `internal/plugins`, `internal/repoclone`, `internal/gitcredentials`, `cmd/agentctl` | Generic invalid descriptor / scope denied |
| Plugin provider (`http://`), opt-in OFF | Active owner `allow_insecure_http=false` | Rejected with dedicated `repository_selection_insecure_http` code for clean HTTP descriptors (localized via i18next on all rendered web surfaces); generic `repository_selection_invalid` for malformed/credentialed/mismatched HTTP | `internal/repoclone`, `internal/plugins`, `internal/task/service`, `internal/task/handlers`, `internal/backendapp`, web error-mapping tests | Bounded `repository_selection_insecure_http` (400 / WS validation / MCP) |
| Plugin provider (`http://`), opt-in ON | Active owner `allow_insecure_http=true` | Accepted only on canonical exact `http://host[:port]` match (`:80` normalized to bare host, no userinfo/query/fragment); credentials scoped strictly to `http://host[:port]` + canonical path across all executors | `internal/plugins`, `internal/repoclone`, `internal/gitcredentials`, `cmd/agentctl`, `internal/orchestrator/executor`, `internal/agent/runtime/lifecycle`, smart-HTTP integration test, Playwright desktop + phone | Rejected on origin/scheme mismatch, userinfo/query/fragment, or after opt-in disabled |
| Plugin provider (`ssh://` / `git@`) with `http://` `provider_host` | Opt-in ON or OFF | Rejected; SSH is never rewritten to cleartext HTTP | `internal/gitcredentials/identity_test.go` | Repository identity error |
| Non-local executor broker URL | Docker, SSH, Kubernetes, Sprites, Plugin | Broker endpoint still requires HTTPS; only target Git remote uses opted-in HTTP | `internal/orchestrator/executor/executor_credentials_test.go` | `ErrGitHubCredentialBrokerURL` |

## ASCII UI preview

### UI-01: Plugin Repository Transport section (`Settings > Plugins > <plugin>`)

Entry point: `Settings > Plugins > <plugin>` (`PluginDetail`) for an instance
administrator when `plugin.repository_providers.length > 0`.

Scroll owner: the existing settings page scroll container (no nested scroll
region). Structural requirements: conditional visibility (admin +
`repository_providers` non-empty), `SettingsGroup` + `SettingsRow` with
`touchTarget="switch"`, explicit cleartext-credential warning visible on both
off and on states (emphasized when enabled), inline `role="alert"` error
recovery, and zero horizontal overflow on desktop and phone. Exact copy and
spacing are illustrative and must use localized i18next keys without Unicode em
dashes.

#### Desktop (default OFF state, >= 768px)

```text
+----------------------------------------------------------------------+
| Repository transport                                                 |
+----------------------------------------------------------------------+
| Allow insecure HTTP clone URLs                             [  o    ] |
| Accept http:// clone URLs from this plugin for internal networks.    |
| HTTPS remains required for other plugins.                            |
|                                                                      |
| ! Security warning: Git credentials and access tokens are sent in    |
|   cleartext over HTTP. Use a TLS reverse proxy for production.       |
+----------------------------------------------------------------------+
```

#### Desktop (enabled ON state + failed toggle error state)

```text
+----------------------------------------------------------------------+
| Repository transport                                                 |
+----------------------------------------------------------------------+
| Allow insecure HTTP clone URLs                             [    o  ] |
| Accept http:// clone URLs from this plugin for internal networks.    |
| HTTPS remains required for other plugins.                            |
|                                                                      |
| ! Insecure HTTP is enabled: Git credentials and access tokens for    |
|   this plugin's HTTP repositories will be sent in cleartext.         |
|   Use a TLS reverse proxy for production.                            |
|                                                                      |
| [role="alert"] Failed to update HTTP transport setting. (on failure) |
+----------------------------------------------------------------------+
```

#### Phone (< 768px, Pixel 5 393px viewport)

```text
+----------------------------------+
| Repository transport             |
+----------------------------------+
| Allow insecure HTTP    [  o    ] |  <- 44px touch target (SettingsRow
| clone URLs                       |     touchTarget="switch", w-auto)
| Accept http:// clone URLs from   |
| this plugin for internal         |
| networks. HTTPS remains required |
| for other plugins.               |
|                                  |
| ! Security warning: Git          |
|   credentials and access tokens  |
|   are sent in cleartext over     |
|   HTTP. Use a TLS reverse proxy  |
|   for production.                |
+----------------------------------+
```

Applicable acceptance criteria: `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3`,
`AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4`.
Targeted rendered checks:
`apps/web/components/settings/plugins/plugin-repository-transport.test.tsx`,
`apps/web/e2e/tests/plugins/plugin-insecure-http.spec.ts`, and
`apps/web/e2e/tests/plugins/mobile-plugin-insecure-http.spec.ts`.

## Tests

| Acceptance criteria | Test file and cases |
| --- | --- |
| `002.1`, `002.2`, `002.5` | `apps/backend/internal/repoclone/origin_test.go`: `TestProviderOrigin`, `TestValidateCloneOrigin` (HTTPS default, clean HTTP returns `ErrInsecureHTTPDisallowed` when off, accepted when on, default-port normalization `http://h:80` == `http://h` and `https://h:443` == `https://h`, rejects `http://h:443` / `https://h:80` / mismatched host/port/scheme, userinfo, query, `ForceQuery`, fragment, unsafe raw authority) |
| `002.1`, `002.2`, `002.3`, `002.5` | `apps/backend/internal/plugins/repository_provider_inspect_test.go`, `repository_provider_discovery_test.go`, `host_write_test.go`, `service_test.go`, `handlers_test.go`: default-off HTTP inspection & discovery returns `RepositoryProviderErrorInsecureHTTP`, opt-in acceptance, admin-only `PUT /api/plugins/:id/insecure-http`, non-provider plugin rejection, upgrade preservation |
| `002.1`, `002.2`, `002.5`, `002.6` | `apps/backend/internal/task/service/repository_selection_test.go`, `service_remote_repositories_test.go`, `workspace_remote_provider_test.go`, `service_repository_remote_url_test.go`, `apps/backend/internal/task/handlers/errors_test.go`, `repository_remote_url_test.go`, `apps/backend/internal/backendapp/repository_selection_test.go`, `repository_remote_url_settings_test.go`: explicit `RepositoryProviderErrorInsecureHTTP -> repository_selection_insecure_http` mapping, HTTP/WS/MCP clone-URL repair propagation, explicit & unhinted HTTP registration, clone URL repair opt-in without HTTPS downgrade |
| `002.1`, `002.7`, `002.9` | `apps/backend/internal/gitcredentials/identity_test.go`, `broker_test.go`, `reissue_test.go`, `apps/backend/internal/backendapp/services_github_broker_test.go`, `apps/backend/internal/repoclone/clone_auth_test.go`: scheme-scoped identity/lease/reissue, `RevokeProviderScheme(provider, "http")` preserving active HTTPS leases, cross-scheme denial, GitHub HTTP rejection, running-session `agentctl git-credential get` fail-closed after disable, real smart-HTTP (`httptest` / `git http-backend`) clone + fetch + negative cross-scheme integration test |
| `002.7`, `002.8` | `apps/backend/cmd/agentctl/github_credential_test.go`, `apps/backend/internal/github/credential_broker_http_test.go`, `apps/backend/internal/githubauth/environment_managed_test.go`, `apps/backend/internal/orchestrator/executor/executor_credentials_test.go`, `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_connection_test.go`, `env_preparer_worktree_env_test.go`, `remote_github_env_test.go`: protocol matching in `agentctl`, `credential.http://<host>.helper` emission/cleanup/SSH rewrite without disturbing GitLab helpers |
| `002.2`, `002.3`, `002.4` | `apps/web/lib/api/domains/plugins-api.test.ts`, `apps/web/components/settings/plugins/plugin-repository-transport.test.tsx`, `apps/web/components/task-create-dialog-submit.test.tsx`, `apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.test.tsx`, `apps/web/components/task/add-workspace-sources/use-submit-workspace-sources.test.ts`, `apps/web/app/settings/plugins/page.test.tsx`: admin vs member visibility, provider vs non-provider visibility, warning copy, toggle persistence and failure recovery, localized `repository_selection_insecure_http` display on all three web surfaces |

## E2E tests

| Acceptance criteria | Playwright file and project |
| --- | --- |
| `002.2`, `002.3`, `002.4`, `002.6` | `apps/web/e2e/tests/plugins/plugin-insecure-http.spec.ts` (`chromium` desktop): admin visits `Settings > Plugins > <plugin>`, sees `Allow insecure HTTP` off with warning, verifies HTTP registration fails with actionable message while off, enables toggle (persists across reload), registers HTTP plugin repository successfully, disables toggle |
| `002.3`, `002.4` | `apps/web/e2e/tests/plugins/mobile-plugin-insecure-http.spec.ts` (`mobile-chrome` Pixel 5): phone admin navigates to plugin detail, asserts switch hitbox >= 44px, warning visibility, zero horizontal overflow (`scrollWidth <= clientWidth`), toggles setting on/off and confirms persistence |

## Work orders

- [x] [Task 01: Origin validation, plugin policy, inspection, and registration](task-01-origin-policy-and-inspection.md)
- [x] [Task 02: Scheme-scoped Git credentials and executor helper wiring](task-02-git-credentials-and-executors.md)
- [x] [Task 03: Plugin transport settings UI, locales, and desktop/phone E2E](task-03-plugin-settings-ui-and-e2e.md)
- [x] [Task 04: Public plugin documentation for opt-in HTTP transport](task-04-plugin-docs-update.md)

## Verification results

- `go build ./...` (apps/backend) passes.
- Targeted backend suites pass: `internal/repoclone`, `internal/gitcredentials`, `internal/githubauth`, `internal/github`, `internal/plugins`, `internal/task/service`, `internal/task/handlers`, `internal/backendapp`, `internal/orchestrator/executor`, `internal/agent/runtime/lifecycle`, `cmd/agentctl`, and `cmd/plugin-fixture`.
- New regression coverage: exact-origin HTTP admission and default-port normalization, default-off inspection/discovery codes, admin policy persistence and upgrade reset, scheme-scoped broker leases and HTTP-only revocation, `agentctl` protocol matching, executor/worktree/SSH HTTP helper emission, localized web error mapping, plugin transport settings UI, and desktop/phone Playwright specs.
- `pnpm --filter @kandev/web run typecheck`, `pnpm --filter @kandev/web run lint`, `pnpm --filter @kandev/web run i18n:check`, and `pnpm --filter @kandev/web build` pass.
- Go lint over every changed file reports 0 issues.
- Targeted Vitest suites pass (124 tests): `plugins-api.test.ts`, `plugin-repository-transport.test.tsx`, `task-create-dialog-submit.test.tsx`, `workspace-add-remote-repository-dialog.test.tsx`, `use-submit-workspace-sources.test.ts`, `workspaces-remote-repository.test.ts`, and the plugins settings page test.
- `apps/web/e2e/tests/plugins/plugin-insecure-http.spec.ts` passed on `chromium` against rebuilt backend, fixture, and E2E web artifacts; `mobile-plugin-insecure-http.spec.ts` passed on `mobile-chrome`.
- Added the real smart-HTTP `git http-backend` clone/fetch test, running-session disable/reissue test, and targeted backendapp, GitHub broker wire, plugin Host descriptor, task handler, and githubauth helper-ownership regressions.

## Risks

- **Cleartext credential exposure:** mitigated by defaulting `allow_insecure_http` to `false`, restricting mutations to instance admins, showing an explicit cleartext warning in settings, binding leases strictly to exact `http://host[:port]` + canonical path, and immediately revoking leases and failing closed when turned off.
- **Managed helper cleanup touching GitLab HTTP helpers:** `credential.http://...helper` cleanup in `githubauth`, `orchestrator/executor`, and `lifecycle` must continue checking managed helper values so GitLab's `gitLabCredentialHelper` is never stripped or rewritten.
- **Backward compatibility of sealed reissue capabilities and broker requests:** empty `Scheme`/`Protocol` must normalize to `"https"` everywhere so active sessions started before upgrade continue redeeming and reissuing HTTPS leases without disruption.
