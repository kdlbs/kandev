---
created: 2026-12-06
status: completed
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
  - REQ-COSTS-SUBSCRIPTION-USAGE-001
  - REQ-AGENTS-RUNTIME-NATIVE-CHECK-001
  - REQ-AGENTS-RUNTIME-NATIVE-CHECK-002
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/session-authentication-recovery.md
  - ../../specs/costs/system-design/subscription-usage.md
  - ../../specs/agents/system-design/runtime-native-update-checks.md
  - ../../specs/agents/system-design/runtime-native-update-check-omp-context.md
legacy_specs: []
---

# Wave 5 implementation plan for serialized credential refresh and broker usage

## Overview

Give each backend-owned rotating grant one refresh operation in flight. Two
Copilot ACP launches that share a grant get the same committed access token.
An explicit Resume replaces a process that holds a rejected token and loads
the same native conversation. Subscription quota polling and credentialed
host probes use backend credential sources. Native update checks use the
trusted updater path without provider credentials.

The analysis base is `origin/main` at
`5d3549c4741860bcd9f3788fca5a2410d3056ccd`, which contains
#5610, #5633, #5634, #5723, #5724, and #5750. The earlier work packages define
the storage, authentication mode, and proxy contracts this slice builds on.
[Durable state](../multi-agent-durable-state/plan.md),
[executor auth mode](../remote-executor-auth-mode/plan.md),
[proxy core](../agentctl-offline-llm-proxy/plan.md),
[adapter wiring](../wire-proxy-agents/plan.md).

## Scope

- Implement the serialized refresh and non-session consumer portions
  (`AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2` and `.004.3`).
- Preserve existing Copilot profiles and running sessions, including omitted
  `auth_mode`, destination login, explicit PAT or `GH_TOKEN`, and manually
  supplied GitHub App access tokens. Preserve Git credential routing,
  subscription usage, and native update status.
- Deferred under `004.1`: Bedrock STS, Vertex OIDC and Workload Identity, and
  LiteLLM, Portkey, and Azure OpenAI gateway minters. Consumer subscription
  OAuth proxying is excluded by the remote credential architecture decision.
  Windows, Docker, Kubernetes, SSH, Sprites, and plugin executors retain their
  existing storage and lifecycle contracts. Frontend changes are outside
  this slice. [Remote credential architecture](../../decisions/2026-11-30-agent-remote-credential-architecture.md).

## Current code

| Area | Behavior at the analysis base |
| --- | --- |
| LLM broker | `internal/agent/llmproxy/broker.go` authorizes exact execution owners. `backendapp/llm_proxy_wiring.go` resolves secret IDs or protected handles and the broker exposes bounded request metrics. Its `ResolveRequest` requires a task and session. The Git credential helper in `internal/githubauth` and `internal/github/credential_broker.go` serves a separate repository-bound Git transport. |
| Rotating grants | `github.PersonalAuthService` already re-reads the secret pair in a per-runtime `singleflight.Group`. `buildDeploymentAppRuntimeWithClient` creates a new group when an App runtime is rebuilt. The personal connection repository owns the encrypted pair and its generation. Jira's `RefreshOAuthToken` serializes by workspace and compares the rejected access token. Its manual, REST, and MCP call sites share that method. Jira rejects copying OAuth grants across workspaces. GitHub's installation token cache mints access tokens from an App identity. |
| Copilot ACP | `copilot_acp.go` declares native Resume, direct `COPILOT_GITHUB_TOKEN` delivery, and no `RemoteAuth()` method. Existing profile literals and secret references work through launch environment resolution. There is no Copilot App grant reference in the profile or broker. The existing `COPILOT_HOME` declaration is unqualified for a new durable delivery. |
| Recovery | Startup and restore carry typed `session_failure` across agentctl. Prompt failures have a separate owned terminal event path. The ACP adapter can retain a working process after an application error. That disposition needs special handling when the process holds a rejected frozen token. |
| Quota | The implementation is `internal/agent/usage` and `backendapp/usage_adapter.go`. Claude and Codex read and rotate credentials from the backend user's home. Office utilization and ordered-tier pace share the adapter and usage cache. The explicit local TeamClaude status client sends no provider credential. `internal/office/costs` and `internal/common/costs` contain cost accounting, pricing, and budget logic. |
| Host checks | Profile discovery in `agent/settings/controller/profile_discovery.go` already resolves Global secret references on the backend, with parallel logic in `lifecycle/utility_environment.go`. Unscoped probes launch a host CLI with its native login. `execNativeUpdateCheckRunner` runs `omp update --check` directly. Its current `filteredInstallEnv()` filters workspace npm settings and still inherits ambient provider tokens. |

## Technical approach

### Coordinate rotation in the backend

Use one process-owned `internal/credentialrefresh.Coordinator`, backed by the
existing `x/sync/singleflight` dependency. Instantiate it before constructing
GitHub App runtimes and Jira services. Use provider namespace and the canonical
stored grant identity as the key. GitHub personal refresh uses the canonical
host and the workspace and account owning the existing secret slot. Jira uses
the resolved workspace, and Copilot uses the protected grant record ID.
Registration, installation, and credential generations are checked inside the
flight and at issuance. Changing a generation must keep the same lock for
the same stored refresh grant.

Authorize each caller before it joins. Read the current grant and evaluate
freshness or the observed stale revision inside the leader operation. Keep
the exchange, validation, and conditional commit in that operation. Waiters
can cancel independently. An exchange that may already have consumed a grant
finishes within the provider's bounded operation and persistence budgets.
Waiters recheck authority and receive only the committed access credential.
Use generation checks or a guarded update to keep concurrent reconnect or
revocation authoritative. A successful upstream rotation followed by a
transient verification or commit failure must retain the candidate safely for
a bounded commit retry or require reauthorization. A retry of the old refresh
token cannot recover that outcome.

Record one leader outcome per attempted exchange in
`agent_auth_broker_requests_total`. Add closed metrics-only `provider` values
`github_app` and `jira_oauth` and a `delivery=refresh` value in
`internal/agent/llmproxy/metrics.go`. Preserve the existing proxy provider
and route validators and their inputs to the sibling
`GET /api/v1/llm-proxy/catalog` work. Reuse the fixed outcome values and the
existing exposition. Token values, raw provider
errors, URLs, and binding, secret, workspace, user, session, and execution IDs
are absent from metric labels. GitHub and Jira keep provider-specific OAuth
and encrypted storage code. SQLite and PostgreSQL use the same in-process
coordination under the supported single-backend deployment.
[Deployment limit](../../public/operations.md#postgresql).

### Deliver and recover Copilot App credentials

The proposed opt-in is a saved Copilot profile entry
`KANDEV_COPILOT_APP_GRANT` containing an opaque ID. Main has no sanctioned
Copilot binding to refresh. Enroll a separately issued GitHub App
user-to-server grant through a narrow authenticated backend import and revoke
path. Give each grant one protected encrypted secret record. Reuse GitHub
host validation and OAuth exchange code. Keep the existing personal
`My GitHub` and Git transport credentials under their original authority.
The App client secret and refresh grant stay in backend custody. GitHub
documents `ghu_` environment delivery and invalidates the previous access
token when it consumes a refresh token.
[GitHub identity decision](../../decisions/0047-github-authentication-ownership.md),
[Copilot CLI authentication](https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/authenticate-copilot-cli),
[GitHub user token rotation](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens).

Apply the current effective agent auth mode, actor, task workspace, and exact
launch attempt before resolving the grant. Explicit `executor` mode skips
grant resolution and refresh, omits Kandev's token injection, and strips
the grant selector from the child. Carry only the access value across
authenticated instance control, on the start of the selected Copilot ACP
process. Put it in the final child environment as `COPILOT_GITHUB_TOKEN`.
The existing configure environment also reaches shells, trackers, and
installers, so use a capability-gated one-shot start field. Keep the grant
value out of shared environment maps, snapshots, executor manifests, journals,
and launch diagnostics. Use an inclusive SemVer floor (`>=`) if a runtime
gate is needed. Keep `CopilotACP`'s `StateSpec.Qualified` false until the
separate real-CLI effort records live vendor evidence for durable state.
Limit executor guide edits to a dedicated **Copilot App Grant** subsection
under **Remote Credentials**.

Use the existing session authentication recovery and turn ownership paths.
At the operation boundary, normalize a proven rejection of the bound Copilot
credential to `auth_required` and fixed safe `authentication_required` evidence.
Settle the failed prompt once and retire the affected subprocess under its
execution and prompt-generation fences. Explicit Resume goes through
`STARTING`, resolves the live binding, starts a new process in the same
prepared workspace and pinned state layout, then loads the saved ACP session
ID. The card retires after native readiness. A provider outage stays
retryable and a revoked or expired refresh grant asks for auth recovery.
[Session authentication recovery](../../specs/agents/system-design/session-authentication-recovery.md).

### Resolve host credentials at the provider boundary

Make the quota clients consume a backend credential resolver that can supply
an access token and provider-required usage metadata. Keep the current
controller-home files and existing refresh-and-writeback behavior in an
adapter used only for legacy host quota reads. This reconciles the shipped
usage contract with the exclusion of consumer OAuth from the shared rotating
grant coordinator. The quota clients and callers have no sandbox file or
refresh token access. Keep the provider-and-source cache key, 429 backoff,
bounded stale reads, Office and pace consumers, and the unauthenticated
TeamClaude request intact.

Use `secrets.RevealSelected(ctx, store, id, "")` with the user-visible store
for existing Global probe references. Keep the backend principal and cache
isolation. A saved workspace profile with an explicitly selected Copilot
grant can use the same resolver after live workspace and grant authorization.
Workspace-free or draft probes retain their existing literal, Global-secret,
or native-login paths. A request cannot derive workspace permission from a
grant reference. [Host utility decision](../../decisions/0002-host-utility-agentctl-for-sessionless-flows.md).

Keep native checks separate from profile probes. Strip ambient model-provider
and Kandev credentials when constructing the environment for the built-in
native check and its paired trusted updater. Preserve release-channel and
package-manager configuration. Kandev fingerprints OMP's declared files
through metadata and leaves release-feed configuration to the native updater.
That includes private registry configuration the upstream tool may read.
[OMP configuration inputs](../../specs/agents/system-design/runtime-native-update-check-omp-context.md).

## Compatibility matrix

| Existing or new shape | Planned behavior | Evidence |
| --- | --- | --- |
| Copilot `executor` and omitted `auth_mode` | Keep destination login, existing defaults and ambient precedence, and managed Git isolation. An explicit `executor` selection takes precedence over a populated App grant entry and strips the selector. | Task 04 auth matrix, including zero grant lookups and refreshes in explicit executor mode |
| Copilot managed PAT, `GH_TOKEN` or `GITHUB_TOKEN`, or manually supplied App access token | Keep explicit profile/env precedence and the established launch, resume, and passthrough routes. A raw access token has no refresh binding. | Task 04 runs each legacy shape through launch and cold Resume |
| Copilot App user-to-server grant | Explicit managed ACP selection, owner-approved GitHub.com grant, access-only subprocess delivery. For new selections with a missing grant, wrong owner, or unsupported helper, return existing safe auth or capability guidance. | Tasks 03–05, including two distinct sandbox launches under `-race` |
| Existing GitHub App integration and Jira OAuth | Keep personal-read and Git transport rules, and Jira manual refresh and one retry on 401. Share only backend refresh scheduling and metrics. | Tasks 01–02 |
| Claude and Codex ACP host subscription usage | Keep the current host-account reading, billing detection, quota headers, refresh behavior, and cache policy. Missing credentials and provider failures retain their existing degradation. | Task 06 |
| Explicit TeamClaude, unregistered agents and native usage | Loopback TeamClaude stays credential-free. Antigravity keeps its native report, and unregistered providers keep their current no-reading result. | Task 06 adapter coverage |
| Profile probes and native CLI checks | Authorized references go through the scoped backend store or Copilot resolver. Native status and preview run exact built-in argv without accessing either credential source. | Tasks 07–08 |

## Tests

| Criteria | Planned evidence |
| --- | --- |
| Remote credentials `004.2` | `TestPersonalAuthRefreshAcrossAppRuntimeReplacement`, `TestJiraOAuthRefreshCoalescesCallers`, `TestCopilotAppGrantRotation`, and `TestCopilotAppCredentialCoalescesAcrossSandboxes` cover rotation, independent bindings, cancellation, and stale writers. The sandbox test verifies both children can use the new token and the issuer saw one exchange. |
| Remote credentials `001.2`, `001.5`, `002.1`, `002.3`, `003.6` and session auth `001.1`, `001.3`–`001.5` | `TestCopilotAppCredentialLaunchCompatibility`, `TestCopilotAppCredentialStart`, and `TestCopilotAppAuthExpiryResumesNativeConversation` cover authenticated delivery, redaction, persisted recovery, exact ownership, and positive native resume. |
| Remote credentials `004.3` and subscription usage `001.2`–`001.4`, `001.6`–`001.13` | `TestSubscriptionUsageUsesBackendCredentialResolver` and existing usage suites cover legacy quota and refresh behavior. `TestProfileProbeUsesBackendCredentialAuthority` covers admitted scope and probe cache separation. |
| Remote credentials `004.3` and native check `001.2`, `002.2` | `TestNativeCheckRunnerUsesUpdaterEnvironmentWithoutAddedArgs` plus `TestNativeCheckStatusAndPreviewDoNotResolveCredentials` prove subprocess isolation, direct argv, and update configuration fingerprinting. |

The PR's Copilot merge checks use a local fake issuer and a mock ACP
subprocess end to end through the backend and agentctl. They cover grant
rotation, exactly one refresh across two concurrent sandboxes under `-race`,
token redaction, frozen-environment auth expiry, and Resume of the original
ACP session. Task 05 covers reload and late failure delivery. This
environment has no dedicated Copilot GitHub App account. Live external CLI
qualification belongs to the separate real-CLI work.

## Work orders

- [x] [Task 01. Share the backend coordinator across GitHub App runtimes](task-01-refresh-coordinator.md)
- [x] [Task 02. Use the coordinator for Jira OAuth rotation](task-02-jira-oauth-rotation.md)
- [x] [Task 03. Resolve and rotate a protected Copilot App grant](task-03-copilot-app-grant.md)
- [x] [Task 04. Deliver the Copilot token at subprocess start](task-04-copilot-access-delivery.md)
- [x] [Task 05. Resume Copilot after frozen credential rejection](task-05-copilot-auth-recovery.md)
- [x] [Task 06. Resolve quota credentials on the backend](task-06-subscription-usage.md)
- [x] [Task 07. Resolve host probe credentials on the backend](task-07-host-utility-probes.md)
- [x] [Task 08. Keep native update checks credential-free](task-08-native-update-checks.md)

Work in dependency order. Task 01 precedes Tasks 02 and 03. Task 03 precedes
Task 04, which precedes Tasks 05 and 07. The opt-in Copilot path uses the
existing state layout and ships once the local fixture checks pass. Tasks 06
and 08 have independent verification boundaries.

## Verification results

Analysis checks passed.

- `python3 scripts/list-docs.py validate` validated 485 decisions and 2,238 specifications.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed. A separate no-index check covered all nine
  untracked Markdown files.
- The PR documentation coverage evaluator validated all eight work orders
  with a representative implementation path supplied as input. The actual
  Markdown-only working tree is exempt. All local links and dependencies
  resolved.

Implementation checks passed for Tasks 01-08:

- `go test -trimpath ./internal/credentialrefresh ./internal/github ./internal/jira ./internal/agent/llmproxy ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/process ./internal/agentctl/server/api ./internal/agentctl/server/adapter/transport/acp ./internal/agent/settings/controller ./internal/agent/hostutility ./internal/agentctl/server/utility ./internal/executors/authmode ./internal/agent/profileenv`
- `go test -trimpath ./internal/agent/usage ./internal/agent/credentials/hostusage ./internal/agent/agents ./internal/office/agents`
- `go test -trimpath ./internal/backendapp ./internal/orchestrator ./internal/orchestrator/executor`
- `go test -trimpath -race ./internal/github ./internal/jira ./internal/credentialrefresh -run 'TestCopilotApp|TestPersonalAuth|TestJiraOAuth|TestBrokerRefresh'`
- `go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/agent/settings/controller ./internal/agentctl/server/process -run 'TestCopilotApp|TestSelectCopilot|TestProfileProbe|TestLegacyCopilot'`
- `go test -trimpath -race ./internal/agent/usage ./internal/agent/credentials/hostusage ./internal/agent/agents ./internal/backendapp ./internal/office/agents` (Task 06)
- `golangci-lint run <changed packages> --new-from-rev=HEAD` reported 0 issues.

Static-review findings are addressed: grant resolution uses the captured
authenticated launch actor with post-flight attempt validation; canonical grant
records reject binding aliases; refresh success, rejection, release, and
workspace cleanup are revision-fenced; selectors are excluded from generic
launch environments; the child token overlay uses a private environment; Jira
commit outcomes distinguish replacement, deletion, and store failures;
provider diagnostics are redacted; and managed host probes use an authorized
workspace profile with revision-scoped cache identity. The plan expects zero
SQL schema changes. If a schema change proves
necessary during implementation, keep it additive and record real upgrades
from the previous stable SQLite and PostgreSQL fixtures in the owning work
order. Use `KANDEV_TEST_POSTGRES_DSN` for the PostgreSQL case and run
`(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -run '^TestPreviousStableUpgrade$' -count=1 -v)`
with both engine cases passing.

## Risks

- A refresh can invalidate an access token already held by another process.
  Recover the affected process on explicit Resume and reuse the access token
  that the backend already committed for the binding.
- GitHub consumes the old grant outside the Kandev transaction. A backend
  crash before the new grant is committed may require reauthorization.
  Exercise commit failure and revocation as separate cases.
- Local fixtures prove Kandev's behavior for the tested ACP responses.
  Actual provider acceptance, vendor failure shapes, and native credential
  write behavior remain open observations for the real-CLI work. The
  durable-state gate stays closed until that evidence is recorded.
- The cost contract depends on existing host CLI files. The compatibility
  adapter preserves their ownership and avoids replacing a concurrent CLI
  login. A workspace profile change cannot retarget those reads into a
  sandbox or to a different quota endpoint.
