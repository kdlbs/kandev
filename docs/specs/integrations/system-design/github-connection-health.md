---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001
---
# GitHub connection health design

## Ownership and mapping

REQ-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001 maps to the snapshot projection, consumer gating and recovery below.
The existing [authentication design](github-authentication-01.md) owns credentials.

## Snapshot projection

`githubWorkspaceHealthAdapter` in `internal/backendapp/helpers.go` reads
`github.Service.GetWorkspaceConnectionHealth`. The store query joins live
workspaces and counts persisted active, invalid, suspended and revoked rows.
Keep that query and its orphan exclusion unchanged.

In `internal/health/checks.go`, emit `github_not_authenticated` only when
`Active == 0` and `Invalid + Suspended + Revoked > 0`. Keep the mixed-state
`github_workspace_connections_unhealthy` warning. Preserve unavailable-provider,
read-error and rate-limit issues. Do not return an informational issue for an
empty configuration: consumers can count all issues.

Add optional `github_authentication` metadata to the health response with values
`available`, `not_configured`, `unusable`, `unknown`. Compute this and the issue
list from the same provider read: active rows mean available; all zero means
not_configured; only degraded rows means unusable; unavailable/read error means
unknown. Metadata is diagnostic, never an authorization grant.

Retain the existing Checker interface for unrelated checkers. Add one narrowly
scoped optional result method for the GitHub checker that returns its issues and
GitHub authentication state together. `Service.RunChecks` consumes that result
once when supported, otherwise uses `Check`. `Check` delegates to the same
stateless evaluation. Do not store per-request metadata on the shared checker
or issue another provider query. Extend `Response` and the frontend health type.
This additive projection preserves the existing aggregate setup semantics without
introducing a new endpoint or duplicating workspace-selection policy.

The response field uses `json:"github_authentication,omitempty"`; services without
this checker omit it. Leave GitHubChecker uncached in `registerHealthRoutes`.
With no configured connections and no other GitHub issue, the GitHub check summary
has `Passing: true`, matching other optional checks.

## Consumer gating

Move the dialog's health fetch and auth-state interpretation into
`hooks/domains/system/use-improve-kandev-auth.ts`. Consume this explicit matrix:

| Metadata | Relevant issue | Dialog result |
| --- | --- | --- |
| available | Advisory or rate-limit issues | ok; backend access checks still apply |
| not_configured | Normally none | missing with localized setup fallback |
| unusable | github_not_authenticated | missing; preserve degraded-count message |
| unknown | github_unavailable | missing; preserve existing unavailable guidance |
| unknown | github_status_unavailable, or no blocking issue | ok; retain existing fail-open policy and backend errors |
| absent | github_unavailable or github_not_authenticated | missing using the matching issue |
| absent | No blocking issue | ok, preserving legacy behavior |

For every missing result, prefer the matching blocking issue's message, fix URL
(with the existing workspace placeholder substitution), and nonempty fix label.
For not_configured or unusable without a matching issue, set `fixUrl` to
`/settings/integrations/github`, `fixLabel` to `tStatic("common:configureGithub")`,
and `message` to `tStatic("common:configureGithubWorkspaceConnection")`.
Add that key with English text "Configure a GitHub connection for a workspace."
to all supported common catalogs, generating the Traditional Chinese and pseudo
catalogs through the existing scripts. Use the same localized fallback for empty
issue messages/labels. Translate at use time, never module initialization.
The existing Trans paragraph then receives a nonempty message with no extra
conditional separator or hardcoded English fallback.

Fetch on each open and workspace change with
`fetchSystemHealth({ cache: "no-store", init: { signal: controller.signal } })`.
Abort on close/context change and retain a request-generation or cancellation
guard for late completions. An aborted or superseded request cannot set ok or
missing. Reset to checking for a new lifetime before it can enable bootstrap;
never reuse a previous workspace/open lifetime's ok state during render.
Transport failures retain the existing fail-open behavior; unknown is not absence.

Add `authReady` to the bootstrap gate and require `auth.kind === "ok"` from the
current request lifetime before `useBootstrapKandev` starts any bootstrap POST.
Include it in effect dependencies and cancellation. This applies when skip-intro
is saved and the dedicated workspace already exists. Missing auth returns to the
intro and prevents submission. Test that neither pending nor missing auth starts
bootstrap, and that resolving ok starts it once. Backend credential resolution
remains authoritative; this aggregate cannot grant another workspace's access.

## Presentation and recovery

HealthIssuesCard on Settings > System > Status, the navigation sheet's conditional
Health issues row (app-nav-sections.tsx -> HealthIssuesDialog), and the sidebar
useSystemBadgeCount derive issues as today. Zero configuration contributes zero
issues on all these surfaces. Existing mobile navigation and Improve Kandev are the exemplars; no layout or navigation change
is needed. Preserve one dialog scroll owner and reachable setup/cancel controls.
A refreshed snapshot clears repaired warnings; reopening the dialog rechecks setup.

## Client rollout compatibility

Removing the setup-only issue changes behavior for older consumers that infer
readiness only from issue IDs. A browser tab that still has the older frontend
loaded can treat an issue-free health response as ready until it reloads and
uses the metadata-aware setup check. Existing backend access checks remain
authoritative, so this can produce a stale setup flow but cannot grant GitHub
access. Operators should reload open browser tabs after updating Kandev before
using Improve Kandev. This API change adds no version negotiation or compatibility
issue; independently deployed legacy consumers would need a separate migration
contract.

## Persistence and security

No schema or credential changes. Metadata contains no connection names, identities,
workspace IDs or secrets. Preserve existing route access and bootstrap authorization.
The aggregate availability value cannot establish a particular operation's access.

## Verification

Extend checker and service regressions for empty, broken, mixed, unknown and repair
states, including one-read consistency. Extend dialog tests for empty healthy
responses with explicit missing metadata and saved skip-intro. Exercise both
Health surfaces and setup recovery in managed desktop and phone browser tests.

## Implementation plan

[Optional GitHub health](../../../plans/github-optional-health/plan.md).

## Documentation alignment

During implementation, update the preflight and failure wording in
[Improve Kandev design](../../workspaces/system-design/improve-kandev.md) to link
this owner and describe explicit readiness rather than issue-list inference.
Update the system diagnostic explanation in `docs/public/operations.md`: optional
unconfigured GitHub is not unhealthy, configured failures still are, and action-time
setup remains required. These shipped-behavior documents remain unchanged during
planning; their edits belong to the same implementation work order.
