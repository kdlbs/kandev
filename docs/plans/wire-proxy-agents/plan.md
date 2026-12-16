---
created: 2026-12-05
status: completed
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-AGENTS-OPENAI-COMPATIBLE-PROVIDERS-002
  - REQ-EXECUTORS-OPENCODE-AUTH-001
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/agents/system-design/openai-compatible-providers.md
  - ../../specs/executors/system-design/opencode-v2-credentials.md
legacy_specs: []
---

# Wave 4 implementation plan for agent loopback proxy adapters

## Overview

Wire managed static API-key launches for Codex ACP, Codex app-server, Claude
Code, OpenCode, and OMP to the existing agentctl loopback proxy. Add
workspace-scoped handles for admin-bound keys that must stay on the backend.
First make managed proxy launches and recovery consistent. Then deliver one
qualified adapter at a time and finish the protected-handle path over Mode A2.

The analysis uses upstream `main` at `9566cb473a24` (#5724). This checkout
matches that commit and includes #5610, #5633, #5634, and #5723. The authority
for this work is the existing [remote credential requirements](../../specs/executors/requirements/remote-agent-credentials.md),
[agent state requirements](../../specs/agents/requirements/agent-durable-state-contract.md),
and [remote credential architecture ADR](../../decisions/2026-11-30-agent-remote-credential-architecture.md).

## Scope

### In scope

- Task-backed structured launches on Kubernetes, Local Docker, Remote Docker,
  Sprites, and SSH where the selected worker and CLI qualify. Use the existing
  managed home and private state plane for each executor.
- Backend configuration and API for selecting ordinary static keys or using
  a protected workspace handle. Reuse executor profile authorization and the
  server route registry.
- Current membership checks for existing workspace-scoped Mode A2 bindings.
- Record the status of Antigravity Gemini and Vertex qualification.

### Out of scope

- Wave 5 enterprise Mode A1 token minting (Bedrock STS, Vertex OIDC, and
  LiteLLM, Portkey, or Azure virtual keys), serialized Copilot refresh, and
  broker unification for `costs/subscription-usage` or utility probes.
- Consumer subscription OAuth proxying, excluded by the ADR. Existing
  vendor logins and ephemeral copy flows continue.
- New settings UI, plugin executor contracts, passthrough adapters, and
  changes to executor storage topology.

## Technical approach

### Select credential delivery before resolving values

Propose an additive `ExecutorProfile.Config["llm_proxy_bindings"]` entry,
using the existing string-encoded JSON config. Key it by concrete agent ID.
Each agent entry carries an optional mode and a bounded list of
`{route_id, secret_id}` or `{route_id, handle_id, workspace_id}` selections.
Profile selection supports `a1_static` and `a2`.
Ordinary selections of Workspace secrets may carry `workspace_id` for
profile validation. The task workspace is authoritative at use time. Each
route ID selects an existing server registry entry and the adapter's allowed
auth kind. A handle also fixes its auth kind at creation. The first work
order that exposes this config serves ordinary secret IDs. The handle work
order adds the second reference shape.

Validate the new entry via the authorized profile service on HTTP and
WebSocket saves. Recheck at task or automation admission and launch, including
legacy or restored rows. Apply the matching entry after Dynamic resolves
its concrete profile. Accept an explicit binding only with a saved
`auth_mode=managed`. A conflicting provider auth source for the same agent
(including an OAuth method, key env binding, or an active legacy provider
gateway) makes the explicit selection invalid. Use metadata and the
canonical registry for save-time checks. Keep the existing forbidden
response for a non-admin saving `proxy_upstream_url` and reject the
reserved field at launch regardless of the account that saved it.
Preserve the saved selection on an unrelated profile update. An explicit
empty binding map clears it for future native launches.

The existing Settings save path spreads `baseConfig` and carries
`llm_proxy_bindings` forward. If an operator switches to `executor` or
adds legacy credentials for an agent with a saved binding, return a
validation error that names `llm_proxy_bindings`. Tell the operator to
set `config.llm_proxy_bindings` to the string `"{}"` through the executor
profile API, then retry the edit. The current Settings error surface can
display this guidance.

| Launch evidence | Outcome |
| --- | --- |
| No matching proxy binding | Resolve auth and inheritance as before. An omitted `auth_mode` keeps the existing implicit defaults and ambient environment. Explicit `executor` keeps destination login and home. Legacy Remote Credentials, provider env, the OpenAI-compatible profile gateway, and OAuth copy follow their current rules. |
| A matching proxy binding with absent or `executor` auth mode | Return a profile validation error. An explicit proxy binding requires an explicit managed choice. |
| An adopted or running pre-proxy process, including older agentctl | Preserve that process, auth delivery, and native state pin. Adoption uses accepted execution metadata. Any new profile selection takes effect when a new process is admitted. |
| New process with an eligible, explicit ordinary static-key binding | Require `llm_proxy.v1`, adapter support, positive instance control auth, and a qualified CLI. Use Mode A1-static by default or Mode A2 by explicit choice. Return upgrade or configuration guidance when the selected mechanism is unavailable. |
| New process with a protected handle | Use Mode A2 for the complete binding. An explicit direct mode is invalid. The helper must accept the proxy binding and open the authenticated A2 tunnel before the agent can start. |
| Replacing a recorded proxy process, even if the current profile omits the entry | Recover the accepted route and credential references from the exact execution or session record. Reauthorize the binding and retain the state pin. A missing, invalid, or unavailable required proxy produces a launch or recovery error. |
| A stopped pre-proxy session with an unchanged legacy profile | Resume with legacy delivery and its original home. An explicit proxy opt-in for a future process still has to satisfy the existing state pin and credential compatibility checks. |

`resolveLLMProxyIntent` currently binds a supplied `LaunchRequest.LLMProxy`
to the execution owner. It does not derive intent from a configured profile.
Resolve that intent before environment preparation, legacy credential
resolution, state layout resolution, and executor materialization. Check
workspace-only promotion and refresh as well as a cold launch. Skip the
legacy provider reveals, files, setup scripts, and OpenCode bootstrap for
the selected proxy launch. Keep unrelated environment values and Git auth
subject to their existing policies.

`executorOwnsAgentAuth` continues to mean `auth_mode=executor`.
`suppressDirectProviderCredentials` covers both executor auth and proxy
delivery. `ensureLLMProxyExecution` currently assigns `executor` during
startup even though the executor-create path preserves `managed`. Remove
that assignment and enforce suppression during agentctl environment
recomposition, including same-mode configure and transport recovery.
For every request with `LLMProxy != nil`, derive the child strip list
from `remoteauth.ProviderEnvKeys`, adapter-declared keys and base-URL
variables, and the request's existing keys. This keeps filtering active
when reconnect or refresh reconstructs a request without the list.
Classify proxy state eligibility from the trusted intent in `state_layout.go`
and `executor_kubernetes_agent_state.go`. Use a separate proxy delivery
identifier so qualification of one path cannot qualify the others.

### Render adapters inside agentctl

Use an optional `AgentProxyAdapterSpec` in `internal/agent/agents` for the
supported route IDs, runtime evidence, injection shape, and credential and
base-URL keys to strip. Carry a closed adapter ID in the existing non-secret
`llmproxy.Intent` and check its match to the configured concrete agent.
#5724 helpers already advertise
`llm_proxy.v1` and only export generic proxy env. Require an additive
adapter capability (proposed `llm_proxy_agent_adapters.v1`) for typed
adapter intents. Keep the existing transport capability optional for
unrelated launches.

Reuse `Server.BeginProcess` to allocate a loopback endpoint and a fresh
32-byte nonce. In `server/process/manager.go`, prepare the adapter overlay
before ACP copies its adapter config, then apply child env after inherited
and configured provider env are stripped. Keep endpoint selectors,
credentials, and generated artifacts scoped to the process generation.
Reap files and invalidate the nonce on failed starts and exits, including
replacement races. The child may receive only the loopback nonce. The
backend installs an upstream key in helper RAM only in Mode A1-static.

| Agent and accepted route | Agent-side delivery | Candidate evidence and default when ineligible |
| --- | --- | --- |
| `codex-acp`, `/openai` or registered `/gateway/<admin-id>` | ACP `authenticate(gateway)` via `acpprovider.BuildGatewayAuth`, with a local bearer nonce | Existing Phase 1A API-key/gateway state proof at ACP `>= 2.12.1` with bundled Codex `>= 0.172.0`. Qualify a proxied turn and resume. Disqualify `CODEX_PATH` or an incompatible config. |
| `codex-app-server`, `/openai` or a compatible registered gateway | Child `OPENAI_BASE_URL` and `OPENAI_API_KEY=<nonce>` | Candidate native floor `>= 0.172.0`. Baseline has a state spec with no qualification. Prove native thread/list and resume against the real process. |
| `claude-acp`, `/anthropic` | `ANTHROPIC_BASE_URL=http://127.0.0.1:<port>/anthropic` and `ANTHROPIC_AUTH_TOKEN=<nonce>`. Upstream auth kind comes from the binding. | Candidate ACP floor `>= 0.109.0`. Baseline `Qualified: false`. Qualify the bundled SDK, including requests and retained `CLAUDE_CONFIG_DIR`. |
| `opencode-acp`, `/opencode/openai` and `/opencode/anthropic` | Private `OPENCODE_CONFIG` with family-specific provider keys and the env expression `{env:KANDEV_LLM_PROXY_NONCE}` | Start qualification at the checked-in defaults, V1 `1.19.6` and V2 `2.4.2`. Establish separate inclusive floors. Keep the V2 OAuth bootstrap floor independent. |
| `omp-acp`, configured OpenAI and Anthropic routes | Private `models.yml` with the loopback URL and `apiKey: KANDEV_LLM_PROXY_NONCE` | No verified native floor on main. Prove the remote binary, provider config, and split config/conversation stores. |
| Antigravity Gemini or Vertex | Qualification deferred | Main has no qualified runtime floor or proven base-URL hook for the sanctioned API path. Personal and business OAuth retain the vendor CLI or ephemeral Mechanism C via `acp_token.json` or `acp_business_token.json`. |

Use only the supported route and transport combinations in the matrix.
Add OpenCode aliases to the closed route validator and registry, with fixed
upstreams. The builtin OpenAI requests that use a route-root base URL need
upstream `/v1` exactly once. Preserve already versioned requests and the
registry-owned base path on gateways. Claude's CLI appends its own version
path. Verify actual requests through both the direct and hairpin paths.

### Qualification evidence

Unit, integration, and mock subprocess regressions are mandatory in
ordinary `go test` and CI. They run with local fixtures and require no
vendor binaries, external network access, or qualification opt-in.

The `KANDEV_PROXY_QUALIFY=1` cases run real CLIs against a local TLS
fixture. Use test-only registry entries or dialers for the built-in
routes (`/openai`, `/anthropic`, `/opencode/openai`, and
`/opencode/anthropic`). Reuse the Core `httptest` setup with explicit
test address and TLS trust. Keep the production HTTPS origins and
loopback/private IP rejection in both Mode A1-static and Mode A2.
Read the qualification environment variable only in the test harness.

Enable a proxy route only after a real CLI turn and native replacement
resume establish that delivery's minimum version and safe state paths.
Record the package or binary, observed version, executor and protocol,
per-stage filesystem results, and native resume outcome in its work order.
Audit relocated and default directories, SQLite and WAL files, and
CLI-managed MCP OAuth stores at setup, after a turn, after exit, and after
resume. Use synthetic keys accepted by the fixture or disposable credentials
as test markers at the upstream boundary, with a separate Hop 1 nonce.
Check for raw upstream credentials and nonce persistence, including logs,
wire projections, and journals. Require this evidence before adding a
safe delivery or setting `Qualified: true`. For an agent with proxy-only
evidence, activate only that delivery in `DurableSafeDeliveries`. Keep the
Codex ACP deliveries qualified in Phase 1A.

If a binary is unavailable, including in an offline environment, record the
exact command and reason in the work order's **Results**. Leave that proxy
delivery outside `DurableSafeDeliveries` and any new `Qualified` flag false.
Keep that adapter gated and use the existing ephemeral behavior for legacy
launches of unqualified agents. An explicit Mechanism A launch still fails
closed. Continue dependent work once the shared code and required CI checks
pass. Record each adapter's qualification evidence independently.

A qualified proxy with an executor that lacks the durable plane keeps
the existing ephemeral layout. Unsafe reuse of a pinned durable layout
surfaces recovery with its native conversation ID intact.

### Authorize protected handles on the backend

Use dedicated encrypted records in `internal/secrets` with an opaque handle
ID, workspace ID, registry route and auth kind. Give a real admin with
`secret.manage` in that workspace authority to create, bind and revoke.
Workspace members with session-prompt access can list the handle metadata
and reference its ID on a profile they are authorized to use. Ordinary
Workspace and personal Global secret APIs keep their existing contracts.
Handle operations require multi-user authentication. When authentication
is disabled, return an explanatory `403` on the handle API and decline
handle selections. Ordinary `secret_id` bindings remain usable in
single-user mode.

The A2 broker must use the persisted actor's current account and workspace
decision, including for existing Workspace `SecretID` references. That
follows up the review on #5724. Resolve handles only inside the backend
for an authorized A2 stream. Recheck existence, workspace, route, auth kind,
and live actor on each stream. A revoked grant gives structured
`auth_required`. An unavailable tunnel or lookup service gives a retryable
error. After handle authorization, existing owner and generation checks
still apply before upstream egress. [Phase 3 Core review finding](https://github.com/kdlbs/kandev/pull/5724#discussion_r4795026485)

Use a new additive secrets table and the existing encryption and workspace
deletion transaction. The upgrade fixture manifest records the table's
expected absence in the released databases and its required post-upgrade
columns. Keep the historical SQL snapshots and their checksums as evidence
of the old schemas.

## Tests

| Criteria | Planned evidence |
| --- | --- |
| Credential requirements `001.2`, `001.5`, `002.1`, `002.3`, `002.4`, `002.7` | Extend `TestLLMProxyLaunchSuppressesRawCredentialsWithoutChangingAuthMode`, `TestRemoteAuthLaunchEnvironment`, and the Kubernetes state and auth-recovery suites. Trace auth suppression, home pinning, and adopted/replacement behavior in Task 01. |
| Credential requirements `003.1` through `003.6` | Extend `TestLLMProxyLaunchGate` and run the existing `TestLLMProxyOfflineRestart` and `TestLLMProxyHairpinRestart`. Cover tool-capability admission, workspace revocation, positive authenticated control, and stream/generation fences in Tasks 01, 02, 07, and 08. |
| Credential requirement `003.7` and state requirements `001.2` through `001.6` | Agent-specific process tests and real-binary `TestLLMProxy*Qualification` cases in Tasks 02–06. Include config precedence, local-only credential injection, filesystem audit, and native resume. |
| OpenAI-compatible provider requirement `002.1` and OpenCode auth requirements `001.1`, `001.4`, `001.7`, `001.9`, `001.10` | Preserve the ACP gateway handshake control and the OpenCode bootstrap destination, capability, and source-isolation tests in Tasks 02 and 05. |
| Credential requirements `002.2` and `002.6` | Exercise HTTP admin creation, member profile selection, A2 execution, existing raw reveal denial, workspace revocation, and SQLite/PostgreSQL upgrade. Publish the binding and compatibility reference in `docs/public/executors.md` during implementation. |

End-to-end evidence uses fixture TLS providers and real ACP or app-server
processes, plus an authenticated backend API-to-worker-to-A2 turn. Each
work order names the exact commands and fixture it owns.

## Work orders

- [x] [Task 01. Preserve managed proxy launch and recovery](task-01-managed-proxy-lifecycle.md)
- [x] [Task 02. Wire Codex ACP through the authenticated gateway](task-02-codex-acp-proxy.md)
- [x] [Task 03. Wire native Codex app-server](task-03-codex-app-server-proxy.md)
- [x] [Task 04. Wire Claude Code](task-04-claude-proxy.md)
- [x] [Task 05. Wire OpenCode V1 and V2](task-05-opencode-proxy.md)
- [x] [Task 06. Wire OMP](task-06-omp-proxy.md)
- [x] [Task 07. Reauthorize Mode A2 workspace credentials](task-07-a2-workspace-authorization.md)
- [x] [Task 08. Deliver admin-bound secret-use handles](task-08-admin-secret-use-handles.md)

## Verification results

- `python3 scripts/list-docs.py validate` passed (483 decisions and 2,229 specifications).
- `python3 scripts/lint-spec-files.py --all` passed.
- `node scripts/validate-public-docs.mjs` passed (57 published pages).
- `git diff --check` passed. A separate no-index whitespace check passed
  for all new plan files.
- `go build -trimpath ./...` passed for the backend.
- `go test -count=1 ./internal/agent/runtime/lifecycle` passed.
- `go test -count=1 ./internal/backendapp` passed.
- `go test -count=1 ./internal/secrets ./internal/agent/llmproxy ./internal/agent/remoteauth ./internal/agent/agents ./internal/agentctl/types/llmproxy ./internal/agentctl/server/process ./internal/task/service ./internal/task/handlers ./internal/persistence/storeconformance` passed.
- `go run ./cmd/sqlguard ./internal` passed.

Real-CLI qualification was unavailable in this environment and remains gated: only Codex ACP keeps its existing qualified gateway delivery; the new proxy deliveries stay unqualified.

## Risks

- An older helper may advertise only the Core proxy. It needs an independent
  adapter-capability check before provisioning a typed adapter intent.
- OpenCode project or inline configuration can change the effective provider.
  Qualify both schemas and verify that the generated route wins even with
  portable files, project config, and the V2 plugin enabled.
- OMP discovers `models.yml` from its config directory and uses a separate
  XDG data resolver. Prove that the launch uses the intended paths and
  keeps provider and MCP credentials off durable storage. [OMP directory source](https://github.com/can1357/oh-my-pi/blob/main/packages/utils/src/dirs.ts)
- Mode A2 depends on active backend transport. A restart can produce a
  retryable transport error while preserving the conversation. Real member
  or handle revocations must be checked again after reconnect.

## Review remediation (2026-12-06)

The static review findings were addressed in-place. Remote compatibility admission treats a selected proxy binding as the credential route and validates its metadata. Cold launches resolve and owner-bind the intent before replacement checks and environment work, propagate it through Docker and Kubernetes recovery, install or reconcile it during promotion, and restore accepted evidence from execution or task-session records. Reconcile authorizes references with the committed actor. Protected handle mutation requires a live installation administrator, profile save validates exact handle metadata and entitlement, and handle creation verifies the workspace under the deletion lock. Adapter activation now requires independent qualification and observed runtime evidence; all new adapters remain unqualified until real-CLI evidence is recorded. Codex ACP no longer adds the proxy delivery to `DurableSafeDeliveries`, and untyped Core intents keep the generic environment contract. OpenCode enforces provider allowlists and composes the V2 plugin; OMP stages `models.yml` at the actual agent-directory lookup path.

Required checks passed after remediation: `go build -trimpath ./internal/...`, full lifecycle and backendapp packages, process, secrets, llmproxy, remoteauth, agents, llmproxy types, task service/handlers, and storeconformance; `sqlguard`; spec validation/lint; public-doc validation; and `git diff --check`. Real vendor CLI qualification remains **not run**, so proxy-only adapters are gated and Codex ACP retains only its existing direct API-key and gateway qualifications.
