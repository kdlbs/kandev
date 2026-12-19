---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-PLUGIN-001
  - REQ-EXECUTORS-PLUGIN-002
  - REQ-EXECUTORS-PLUGIN-003
  - REQ-EXECUTORS-PLUGIN-004
  - REQ-EXECUTORS-PLUGIN-005
  - REQ-EXECUTORS-PLUGIN-006
  - REQ-EXECUTORS-PLUGIN-007
  - REQ-EXECUTORS-PORT-COLLISION-SAFETY-001
---

# Remote executor plugins system design

## Purpose and boundaries

The executor system owns environment identity, resource inventory, admission, and recovery.
Plugin packaging and dispatch remain in `internal/plugins` and `pkg/pluginsdk`.
The boundary is recorded in the [ADR](../../../decisions/2026-09-26-remote-executor-plugin-boundary.md).
Names marked **new** do not describe existing APIs.

Core continues to own `agentctl.Client`, agent configuration, ACP, Git materialization,
task authorization, session state, and stop-reason policy.
The plugin provisions compute, installs the selected runtime, and returns leases.
It does not implement chat, terminal, files, Git, or another agent protocol.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-EXECUTORS-PLUGIN-001 | Registration and profiles; permanent availability |
| REQ-EXECUTORS-PLUGIN-002 | Provider RPCs; bootstrap; launch flow |
| REQ-EXECUTORS-PLUGIN-003 | Connection leases; security |
| REQ-EXECUTORS-PLUGIN-004 | Inventory; recovery and cleanup |
| REQ-EXECUTORS-PLUGIN-005 | Plugin lifecycle |
| REQ-EXECUTORS-PLUGIN-006 | Effective capabilities and expiry |
| REQ-EXECUTORS-PLUGIN-007 | User interfaces |
| REQ-EXECUTORS-PORT-COLLISION-SAFETY-001 | Bootstrap and reverse connectivity (loopback probe for Windows test listeners and the task-process port allocator) |

## Registration and profiles

Add **new** `executor_providers` manifest entries and `capabilities.executor_provider`.
Each entry contains a local key, display name, description, localized message references,
contract version, supported state versions, profile schema, resource-state schema, and capabilities.
The host derives the canonical identity `plugin:<plugin-id>:<key>`.
The manifest validator bounds keys to 64 characters and schema documents to 64 KiB.
Resource-state schemas are closed objects (`additionalProperties: false`). Before any callback or
provider response can update inventory, the host validates required fields, declared scalar types,
enums, numeric bounds, and the absence of undeclared or secret fields.
Reject collisions, unsupported required contract versions, and declarations without the capability.

Reuse the current managed binary and gRPC transport. Add optional SDK interfaces, as existing
Git credential extensions do. Old plugins remain source compatible and return `Unimplemented`.
A declared executor provider must implement every required lifecycle RPC before becoming available.
Frontend registrations cannot create executor authority.

One core adapter serves executor type and runtime `plugin_remote` across vendors.
Each provider owns one stable executor across disable and compatible upgrades.
Operators create profiles. Only the host sets immutable `Executor` keys
`plugin_id`, `provider_key`, and `provider_contract_version`. Caller JSON cannot change ownership.

`ExecutorProfile.Config` stays `map[string]string` with scalars, enums and secret references,
canonical boolean and number strings, no nested objects or custom form JavaScript.
Plugin secret storage binds references to plugin and profile. Never persist values or
allow arbitrary global lookups. Reads expose presence only. Updates preserve, replace or clear.
Kandev validates these reserved keys, rejects provider declarations, removes empty values
and excludes them from provider requests:
`remote_credentials`, `remote_auth_secrets`, `agent_config_bundles`, `remote_auth_target_home`,
`git_user_name`, and `git_user_email`.

Executor/profile HTTP and WebSocket projections expose sanitized provider descriptors,
availability, schema and capabilities from one backend catalog for boot, settings,
task creation, workflows and agent compatibility.

For AC-EXECUTORS-PLUGIN-001.9, `agent-executor-compat.ts` keeps catalog and method checks.
Before `no-creds`, allow `plugin_remote` as `plugin-owned` only with zero selected methods
and no non-empty secret across all keys. Absent or cleared fields and null or empty
bindings count as empty. Malformed data cannot qualify. Runtime admission is unchanged.

Audit both `executor.ExecutorTypeToBackend` and `models.ExecutorType.Runtime`, remote/container
predicates, resumability, and embedded-editor policy. Recognized `plugin_remote` routes only through
the adapter. Unknown or unavailable providers cannot reach standalone fallback or host filesystem paths.
Keep existing built-in aliases and their behavior covered by regression tests.

## Provider RPCs

Add these **new** methods to the existing `Plugin` protobuf service and optional SDK interface.
They use typed envelopes, not generic browser actions.

| Method | Inputs | Output and semantics |
| --- | --- | --- |
| `ValidateExecutorProfile` | Provider key, canonical config, profile-scoped secret values | Field errors and effective profile capabilities; no allocation |
| `ProvisionExecutorEnvironment` | Operation identity, profile snapshot, bootstrap descriptor | Exact resource handle, schema-valid bounded non-secret state, platform, retention and expiry |
| `RecoverExecutorOperation` | Original operation identity and profile snapshot | `found`, `absent`, or `unknown`; resolves lost provision responses |
| `AttachExecutorEnvironment` | Recorded handle/state, session identity, expected runtime identity | Same environment descriptor; never provisions a replacement |
| `InspectExecutorEnvironment` | Recorded handle/state | `running`, `suspended`, `terminated`, `absent`, or `unknown`, reason and expiry |
| `ResolveExecutorConnection` | Recorded handle, purpose `agentctl`, runtime port (control or instance) | Transient connection lease |
| `DestroyExecutorEnvironment` | Recorded handle or unresolved operation identity, cleanup reason and claim | Confirmed absent or retryable failure; idempotent |

Every call carries host-derived plugin installation identity, workspace/task/session/environment IDs,
execution ID, operation ID, deadline, and environment ownership generation when applicable.
The dispatch layer derives authority from the active host operation. Browser or plugin payload IDs
do not grant access. Same operation ID with a different canonical input digest returns conflict.

Error codes are `invalid_config`, `denied`, `unsupported`, `not_found`, `expired`, `conflict`,
`unavailable`, `rate_limited`, and `cleanup_pending`. Expose localized host messages and bounded
field references. Never expose arbitrary provider response bodies or wrap secret-bearing errors.
Rate-limit responses can provide a bounded retry delay.

Control calls use 30-second deadlines; connection resolution uses 15 seconds.
Provision and attach use the admitted launch deadline, capped at ten minutes in the first contract.
Cancellation propagates over gRPC, but cancellation is not proof that provider allocation stopped.
Cleanup uses a fresh bounded context after launch cancellation.

Add **new** Host callbacks `CheckpointExecutorResource` and `ReportExecutorProgress`.
Checkpoint validates the active operation lease, execution identity, plugin owner, and generation.
It persists the provider handle before subsequent provider steps, such as tagging or bootstrap, can fail.
Progress contains a closed stage code and bounded counts, not raw logs or credentials.
Callbacks cannot query or mutate another provider's inventory.

## Bootstrap and reverse connectivity

Add **new** Host `ReadExecutorRuntimeArtifact`, a streaming RPC over the broker connection.
The host's existing `AgentctlResolver` chooses the artifact for the declared platform.
An operation-bound descriptor includes artifact ID, version, size, and SHA-256 digest.
Chunks are at most 256 KiB and total bytes must match the descriptor.
The provider cannot ask the host to read a path or fetch an arbitrary URL.

The plugin transfers this artifact with its own provider mechanism. An AWS implementation can stage it
in object storage and create a short-lived signed URL. Core does not become an object-storage service.
The plugin verifies the digest before execution. The fixture transfers it directly to its test environment.

The bootstrap descriptor carries host-selected startup configuration, a one-time nonce, and runtime
port allocation constraints. It is transient and never included in checkpoints or progress messages.
The provider starts agentctl with its control server on `runtime_port` and the nonce as its bootstrap
nonce. agentctl serves each session instance on a separate port that it assigns, so the provider must
issue leases for the control port and for any instance port the host requests.
Core owns the existing handshake and encrypted agentctl token persistence. Agent credentials and
repository credentials follow existing host-to-agentctl setup after authenticated readiness: once
the session instance is healthy, core writes the credential files and configuration bundles
selected on the profile through agentctl processes, with contents in the process environment and
never in the command line, and runs the setup scripts of selected environment-variable methods.
Upload is best-effort and does not fail the launch, as for the other remote executors.
With both Git values set, setup runs `git config --global` at launch and
reattach. It inherits the agent's `HOME` and Git config environment, not the
credential-copy home. Values stay in the environment.
Do not put session secrets into reusable image configuration.

The first version requires a Kandev runtime API URL reachable from the remote network.
It is `githubCredentialBroker.publicBaseUrl` followed by `/api/v1`, the externally reachable address
already configured for remote executors, and replaces any launch-supplied value. Use scoped task
credentials; reject loopback-only or missing addresses before provisioning. Structural validation is not a reachability guarantee.
Bootstrap performs a bounded authenticated callback probe; failure rolls back provisioning.
Use a fake non-loopback address and controlled transport in unit tests, not a production bypass.
On Windows the fixture's own unit tests advertise a loopback address
(`KANDEV_PLUGIN_FIXTURE_TEST_LOOPBACK=1`) so the ephemeral test binary binds loopback instead of
a non-loopback interface and does not request Firewall access. The fixture's default advertised
address and listener are unchanged outside tests. This mapping is scoped to the loopback probe: the
loopback-only regression policy also covers the launcher's Windows port-occupied regression test,
which holds the probed port with a loopback listener, while production port probing and backend
port ownership remain owned by the
[port collision and backend ownership safety](../requirements/port-collision-safety.md) requirement.
The task-process port allocator (`portutil.AllocatePort`) only needs a port number, so its probe
binds `127.0.0.1:0` rather than a wildcard address, the same loopback availability signal.
It closes the probe before returning. The caller must bind the port and may lose
that race; the result is neither a reservation nor a guarantee of uniqueness or
availability on wildcard or non-loopback interfaces.
No new public relay or tunnel broker is introduced.

## Connection leases

The **new** connection lease contains `base_url`, HTTP headers, WebSocket headers,
WebSocket subprotocols, `expires_at`, and a non-secret connection generation.
No function values, HTTP bodies, or Go transports cross gRPC.

Extend `agentctl.NewClient` with a separate validated endpoint constructor while preserving its
host/port signature and behavior. A host-owned lease manager provides request decoration and dialing.
Use `url.Parse` and explicit HTTP-to-WebSocket scheme conversion at every WebSocket call site.
Never mutate `websocket.DefaultDialer`; copy dialer configuration per connection.

Remote plugin endpoints require HTTPS with normal certificate verification. Reject userinfo,
fragments, credential-bearing queries, and loopback/link-local targets. Bind the validated authority
to the environment and check resolved addresses at dial time. The fixture uses a trusted test TLS server
through injected test dependencies. Do not add a shipping skip-verification setting.

Limit lease headers and subprotocols to 16 KiB combined. Reject provider changes to `Authorization`,
`X-Instance-ID`, `Host`, cookies, and hop-by-hop headers. Permit provider subprotocol additions only
through the dedicated list. Host-owned auth and execution headers are applied last.
Do not forward browser cookies or provider credentials to redirected authorities. Disable automatic
cross-origin redirects on authenticated upstream requests.

Cache leases in memory, scoped to installation, provider, environment, and connection generation.
Refresh through singleflight 30 seconds before expiry. Reject already expired or unusably short leases.
Every new HTTP request and WebSocket handshake obtains a valid lease. Do not reconnect healthy
streams merely to rotate credentials. On transport loss, existing reconnect policy obtains a new lease.
Do not replay mutating HTTP requests after an auth failure without their own idempotency contract.

Gateway `vscode_proxy.go`, `port_proxy.go`, and `port_tunnel.go` must obtain the same authenticated
upstream transport. They currently reconstruct transport from `BaseURL()` and `AuthToken()`.
Include WebSocket upgrades, preserve application subprotocols, and remove provider-only subprotocols
from browser-facing negotiation. Cache invalidation follows the connection generation, not just URL.
Agentctl remains the proxy to editor and preview ports inside the environment. No cloud token for
arbitrary application ports is sent to the browser.

## Inventory and launch flow

Reuse `executors_running` as the sole durable runtime inventory. Add one **new** typed metadata
envelope `plugin_executor`, bounded to 32 KiB. Extend the existing persistence allowlist explicitly.
It contains provider identity, installation identity, contract/state versions, operation ID and digest,
phase, resource handle, validated provider state, platform, capability snapshot, expiry, generation, and a
monotonic envelope revision used to reject stale provider observations.
State is non-secret; profile snapshots contain secret references, not their values.
The state schema cannot declare secret fields. The SDK contract forbids secrets in opaque handles.
Never project the envelope or provider state into ordinary browser DTOs.

No new inventory table or DDL migration is planned. Add narrow transactional repository methods
for provisional insert, execution-CAS checkpoint, and guarded completion. Each checkpoint compares the
caller-observed plugin-envelope revision and merges only that envelope into the latest metadata. Do not
use generic metadata replacement that can overwrite a resume token or unrelated metadata. SQLite and
PostgreSQL must exercise concurrency.

Launch phases include `allocating`, `artifact_staging`, `bootstrapping`, `provisioned`, `ready`,
`cleanup_pending`, `expired`, and `absent`.
Provider lifecycle and task-session state remain separate concepts.

1. Resolve the installed owner, profile, capabilities, cloneability, and remote API address.
2. Reject shared workspace mode. Use the canonical task-environment allocation path for an isolated
   session; never borrow another session's resource or overwrite a shared environment binding.
3. Claim the session launch and persist `allocating` with operation identity before any provider call.
4. Invoke provision. The provider checkpoints its handle immediately after allocation.
5. Transfer and bootstrap agentctl. Lease the control port, perform the handshake, and create the instance.
   Record and lease its port, then check authenticated readiness. Reattachment uses the recorded port.
6. Materialize fresh checkouts with credential-free locators, scoped Git credentials, and origin scrubbing.
   After an exact retained attach, required reuse skips repository materialization.
7. Configure and start the agent through core. Commit ready inventory before publishing success.
8. On failure, preserve the original operation and perform authorized rollback. Mark absent only
   after confirmed deletion; otherwise retain cleanup_pending and a sanitized diagnostic.

One unresolved allocation blocks a later launch for that session. No new idempotency key is generated
to escape uncertainty. Provider implementations must support recovery by the original identity.

## Repository materialization credentials

Materialization implements AC-EXECUTORS-PLUGIN-002.5 through
AC-EXECUTORS-PLUGIN-002.7. Providers retain the existing bootstrap contract;
Git broker issuance, scope checks, and reissue remain authoritative.

Instance admission removes inherited managed broker authorization and generated
credential config before merging `CreateRequest.Env`. Runtime helper tools and
unrelated Git configuration remain available. Standalone default collection keeps
its existing behavior. The request becomes `InstanceConfig.AgentEnv`. Agentctl takes
a detached snapshot of the current instance Git environment under the process
manager's existing lock. One request uses one snapshot throughout clone, fetch,
PR-base preparation, sparse checkout, and checkout. An explicit operation-scoped
Git runner carries this environment through both `materializeGitOutput` and
`materializeCheckoutGit`; no process-global environment mutation is permitted.

Build the command environment using the current instance snapshot as the source
of managed authorization. Preserve process-installed helper tooling when absent
from that snapshot, including `KANDEV_GITHUB_CREDENTIAL_HELPER_PATH`. Capture
installed tooling during manager construction, as existing managed Git activation
does; do not re-read mutable ambient credentials per command. Do not fall back to
startup broker leases when the instance lacks current authorization. Use `internal/gitconfigenv` to preserve and validate unrelated indexed config.

Both runners retain `subproc.NewGitCommand`, classified `GitLifecycle` capacity,
existing verb-specific timeouts, cancellation, stdin handling, and final
noninteractive Git environment enforcement. Preparation failures retain sanitized
errors. Repository validation, cleanup, origin scrubbing, and response shapes
remain unchanged. Secrets remain transient command environment values, never
serialized into the repository or a provider checkpoint.

No workspace credential-mode default changes: `executor` uses credentials already
available on the remote executor; `managed` permits host-issued scoped credentials.
Public documentation must explain that distinction for private plugin repositories.

## Recovery and cleanup

Reuse the inventory and ownership contracts in ADR 0003, ADR 0025, and the generation-fencing ADR.
Read all owned resource records, including stopped sessions. Never use local PID checks for plugin rows.
Runtime metadata is session-scoped and cannot be copied to sibling sessions.

For `allocating`, call operation recovery. `found` checkpoints the exact handle; `absent` permits
settlement; `unknown` retains the record and blocks replacement. After a canceled launch, even a late
successful provision result enters cleanup rather than agent startup.

For `cleanup_pending` without a resource handle, recover the original operation by its recorded ID.
Destroy a recovered handle, settle `absent` only after provider confirmation, and retain `unknown` for
retry. Never treat a missing handle or unimplemented lookup as proof that allocation did not occur.

For `artifact_staging`, `bootstrapping`, and `provisioned`, attach only when the recorded resource and
persisted transient agentctl authorization are available. If bootstrap did not persist authorization,
run idempotent cleanup for the exact recorded resource. Mark confirmed absence; retain `cleanup_pending`
when the provider cannot confirm deletion. Never attach an unauthenticated partial bootstrap.

For retained resources, inspect and attach the exact handle. A profile edit cannot redirect recovery:
use the recorded non-secret configuration snapshot and current values of its same secret references.
Invalid credentials produce unavailable, not absent. Deleted profile credentials are blocked while referenced.
An unsupported state version requires a compatible plugin; the host does not reinterpret opaque state.

Ordinary agent Stop uses core agentctl behavior and detaches transient transport as appropriate.
Backend shutdown closes local connections and stops plugin processes without destroying remote compute.
It must also preserve the remote agentctl and its active agent process. Stopping a local proxy or plugin host must not terminate its remote children.
This remote lifetime rule is independent of `features.agentSurvival`, which remains an opt-in for local/worktree processes and defaults to off.
Normal local/worktree shutdown therefore stops local agents by default; remote shutdown detaches transport and preserves ongoing work.
Startup obtains fresh connection credentials, verifies recorded ownership, and reattaches to the same remote execution.
The [durable delivery contract](../../platform/requirements/durable-agent-delivery.md) owns long-outage output retention and replay.
Archive, delete, reset, and failed-launch rollback use host-authorized resource destruction.
Acquire the existing cleanup claim for environment owner and generation before external teardown.
Late callbacks and stale claims cannot mutate inventory or destroy a successor resource.
Task reset authorizes task-write scope before it looks up the environment or invokes provider cleanup.
Reset cannot provision its replacement until prior destruction is confirmed.

Confirmed compute absence preserves conversation resume information according to `RowMustBePreserved`.
It does not make the workspace resumable. Surface separate conversation and environment outcomes.
This contract inherits current remote event delivery; durable transcript replay remains separate work.

## Retained journal storage

Add optional `journal_storage` to `ExecutorResourceDescriptor`. Version 1 needs
a private clean absolute `root` outside `/workspace`, `resource_identity` equal
to `resource_handle`, and `lifetime: "resource"`. Omission or unknown versions
keep limited recovery. Reject relative, traversal, workspace, lifetime, and
identity violations before dispatch and clean up. Derive
`<root>/<delivery-owner-id>/delivery.bbolt` without probing provider storage and
persist the owner binding. Recovery requires the same binding; a mismatch blocks
reopening. Workspace retention and process survival remain independent.

## Plugin lifecycle

Integrate with `Service.Disable`, `Service.Uninstall`, install/rollback, and runtime health changes.
Serialize admission and lifecycle changes using existing lifecycle/dispatch locks in their established order.
Do not hold an exclusive dispatch lock while calling an RPC that needs that same lock.

Disable closes admission, cancels and drains bounded in-flight calls, revokes operation callback leases,
and stops dispatch. Keep profiles, secret references, resource snapshots, and unresolved operations.
A late remote allocation remains recoverable by its operation ID after re-enable.
Existing remote compute can continue running; disable does not call destroy.

Uninstall first checks authoritative retained inventory under the admission barrier, before stopping
the process or deleting secrets. Reject if any resource or allocation is unresolved. Explain that the
operator must re-enable the provider and use normal task cleanup, then retry uninstall.
There is no force-forget API in this package. Out-of-band package deletion leaves visible unavailable records.

Before upgrading, check provider keys and supported state versions against retained records.
Drain dispatch, start the candidate, and require successful contract negotiation before activation.
On failure, restore the prior version through existing rollback. Fence callbacks from the old process.
Do not persist new state versions merely because the installed plugin changed.
Plugin health failure marks availability only; it never confirms resource deletion.

## Effective capabilities and expiry

The first contract supports isolated sessions, clone-required repositories, and managed agentctl.
Capabilities cover terminal, files, Git, embedded editor, preview, reattach, retention, and lifetime.
The host intersects manifest capabilities with profile validation and resource inspection. It persists
the result and recomputes it during recovery. Platform and policy constraints apply. Missing optional
capabilities are false. Unknown retention and built-in decisions stay unchanged.

Bounded instances must return a parseable absolute provider-derived expiry no later than their declared
maximum lifetime. Reattachment cannot move that deadline unless the provider verifies an actual lifetime
change. Show the exact timestamp in the user's locale.
At the deadline, bounded inspection determines whether the resource expired. An unavailable inspection
shows deadline passed, state unknown. It does not trigger host deletion or a synthetic successful completion.
Confirmed expiry goes through existing environment-loss and interrupted-session settlement, with reason
`environment_expired`. Preserve task history, disable workspace resume, and require explicit reset.

## User interfaces

Reuse existing settings routes and profile save state. Provider fields render from the sanitized schema
with existing form controls. Validation errors bind to fields; unsupported schemas fail visibly.
Saving cannot silently drop unknown fields or replace a secret with its redaction marker.
Plugin display strings follow the existing plugin localization contract; host states use `t()`.

Desktop: provider cards lead to a profile page. The task selector shows availability and retention.
Session environment disclosure shows provider, current state, retention, expiry, and cleanup status.
Loading and unavailable catalogs preserve the selected ID and disable invalid actions.

Phone: use the same direct settings route with one-column fields and a safe-area Save action.
Reuse `executor-profiles-card.tsx` navigation. Use the existing `useTouchDrawer` pattern in environment
disclosure for status, and the mobile picker pattern for temporary profile selection.
The curated `mobile-menu-sheet.tsx` supplies fixed header and internal scroll geometry.
Deep forms use a page because profile editing is sustained work, not a short temporary choice.
The page or drawer has one vertical scroll owner; viewport-bound surfaces use `100dvh`.
Phone and coarse-pointer touch targets are at least 44px; fine-pointer desktop profile controls remain 28px.
Share validation and mutations across presentations. Preserve focus return and desktop preferences.

The [plan previews](../../../plans/remote-executor-plugins/plan.md#ascii-ui-preview) define UI-01 through UI-03.
Do not show a working countdown as evidence that workspace backup exists.

## Security and observability

Treat provider capability as permission to allocate compute and receive scoped bootstrap material.
Managed plugins are trusted binaries; endpoint validation is not an OS sandbox claim.
Reuse current installation/capability enforcement. Do not depend on unimplemented generic Host v2 APIs.
Host callbacks require the current dispatch generation and operation lease.
Artifact streams, secret reads, and inventory updates are scoped to that operation and provider.

Emit sanitized structured logs for allocation, checkpoint, attach, cleanup, provider absence, and expiry.
IDs may appear in logs; resource state, headers, signed URLs, tokens, and config secrets may not.
Add closed-label counters for operations (`provision`, `recover`, `attach`, `inspect`, `destroy`, `connect`)
and outcomes (`success`, `failed`, `unknown`, `fenced`). Plugin or task IDs are never metric labels.

## Permanent availability

The initial release used the restart-required `features.remoteExecutorPlugins` toggle. The host retired
its profile default, typed config field, active registry registration, service state and setter, frontend
default, and flag-only branches. Its key and environment variable remain in the retired runtime flag
identities. Existing SQLite overrides remain inert.

Provider discovery remains manifest-owned. With no installed plugin declaring `executor_providers`,
the catalog has no plugin remote entries and built-in executor profiles continue normally. An installed
but disabled, incompatible, or unavailable provider remains ineligible for new launches. Saved profiles
and retained inventory remain visible, and uninstall and upgrade guards still protect unresolved remote
resources. Dispatch requires an active installed plugin, a declared compatible provider, and a running
plugin process; these admission checks do not depend on a release toggle. Background recovery and
cleanup retain the same provider and resource identity checks.

The host provider API, fixture, desktop/phone profiles, retention disclosure, and operator guidance work
with an eligible plugin. Public documentation describes the contract and fixture, not a production cloud
provider, which needs its own live validation.

## Implementation evidence

The packaged fixture verifies the provider SDK over the managed plugin gRPC boundary. Its conformance
test provisions once, requests leases over a real HTTPS endpoint, rotates and revokes credentials,
restarts the plugin, recovers and attaches the same resource, resolves a fresh lease, and destroys it.
It uses an explicit test-only trust root; production TLS verification remains enabled. Fixture state
checks confirm bootstrap and profile secrets are not persisted.

Review remediation adds authenticated WebSocket coverage after the bootstrap handshake; retains rotated
vault credentials referenced by active inventory; reopens stopped sessions by exact-resource attachment;
and recovers durable bootstrap phases from persisted authorization. Inventory checkpoints reject stale
observed revisions and invalid phase transitions while merging only the plugin envelope. A barrier test
covers inspection racing with cleanup. Legacy `local_pc` maps to standalone; unknown executor values
fail closed. See [Task 10](../../../plans/remote-executor-plugins/task-10-review-remediations.md).

Managed Chromium E2E tests cover provider availability and retention disclosure with shipped defaults,
and verify built-in selection remains available without an eligible provider. Profile and status E2Es
cover desktop and phone. Agentctl, lifecycle, and gateway tests cover authenticated request and WebSocket
transport, recovery, and cleanup. The browser test does not start a full remote agent session or exercise
every prompt, permission, terminal, file, Git, editor, and preview action.

The fixture and focused transport checks passed:

- `make -C apps/backend e2e-plugin-package`
- `(cd apps/backend && go test -race ./cmd/plugin-fixture ./pkg/pluginsdk ./internal/plugins/... -count=1)`
- `(cd apps/backend && go test -race ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/gateway/websocket -run 'TestPluginExecutor' -count=1)`
- `(cd apps/web && pnpm e2e:run --project chromium e2e/tests/plugins/remote-executor-plugin.spec.ts)` — 2 passed.
- `node --test scripts/validate-public-docs.test.mjs` — 62 passed.
- `node scripts/validate-public-docs.mjs` — 47 public documents validated.
- `python3 scripts/list-docs.py validate` — decisions and specifications validated.
- `python3 scripts/lint-spec-files.test.py` — 36 tests passed.
- `python3 scripts/lint-spec-files.py --all` — all specifications passed.
- `git diff --check`.

No AWS account or production provider was used. Provider cloud bootstrap, networking, expiry, and
deletion remain outside this implementation and need separate live checks.

## Related decisions and delivery

- [Runtime identity](../../../decisions/0003-executors-running-as-execution-id-source-of-truth.md)
- [Cleanup inventory](../../../decisions/0025-runtime-cleanup-uses-executors-running.md)
- [Ownership generations](../../../decisions/2026-09-04-generation-fenced-task-environment-ownership.md)
- [Embedded editor capabilities](../../../decisions/2026-07-30-embedded-editor-executor-capabilities.md)
- [Work package](../../../plans/remote-executor-plugins/plan.md)
