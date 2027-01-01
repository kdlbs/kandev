---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-KUBERNETES-TASK-POD-001
---

# Kubernetes task pod system design

## Boundary and evidence

The executor system owns physical Kubernetes compute; task environments own
canonical workspace identity. This design implements
[task pod requirements](../requirements/kubernetes-task-pod.md).

Current `KubernetesExecutor.CreateInstance` locks by `req.InstanceID`, takes the
reconnect branch only with recorded pod metadata, and otherwise calls
`createFresh`. `newKubernetesFreshLaunch` derives pod/PVC names from that instance
ID. `kubernetesIdentity` includes the session ID. Consequently distinct session
executions allocate distinct pods even when their task/environment IDs match.
`StopInstance` can delete those resources on force/terminal cleanup.

`connectNewAgentctl` already uses the agentctl control server's `CreateInstance`
API. Reuse that multi-instance boundary instead of launching another agentctl
server or copying a sibling's execution identity.

## Requirement mapping

| Requirement | Implementation boundary |
| --- | --- |
| `REQ-EXECUTORS-KUBERNETES-TASK-POD-001` | Durable ownership, attach/recovery, cleanup, and projection below |
| `AC-EXECUTORS-KUBERNETES-TASK-POD-001.11` | Session cache storage |
| `AC-EXECUTORS-KUBERNETES-TASK-POD-001.12` | Durable state storage (`split-v1`) |
| `AC-EXECUTORS-KUBERNETES-TASK-POD-001.13` | Durable state storage (`split-v1`) |

## Durable ownership

Add a typed Kubernetes runtime record associated with the canonical
`TaskEnvironment`, separate from `executors_running`. The latter remains the
per-session execution inventory; it must not be the sole physical resource owner.
Use a dedicated `task_environment_kubernetes` table with environment ID as its
primary key and task ID constrained to one canonical Kubernetes runtime record.
Do not overload Docker `ContainerID` or its control-secret fields.

Record executor ID, pinned workload profile/snapshot, environment ownership
generation, immutable resource identity, namespace, Pod/PVC names and UIDs,
managed-claim ownership, admission checkpoints, create nonce continuity, container
restart observation, and encrypted control-token/bootstrap-nonce secret references.
No plaintext credential enters this record or a public DTO. Environment deletion
must not cascade this inventory before remote cleanup succeeds. The inventory
has no cascading environment foreign key: task deletion removes task/environment
rows synchronously and durable cleanup runs afterward. Direct environment
deletion is guarded while inventory exists. A separate cleanup-only claim can
use the retained owner/generation only when both original owner rows are absent;
normal launch claims still require a live matching environment.

Keep resource ownership separate from session identity. New shared resources use
an environment-derived stable resource instance identity and a versioned ownership
label contract; their authorization must not depend on the current attaching
session. Preserve exact legacy ownership labels for adopted legacy resources.
Persist the ownership version and validate its complete expected label set plus
UIDs. Never relax exact UID checks or create-nonce reconciliation.

Repository operations claim creation/recovery/deletion with conditional writes
against generation and operation identity. Creation and deletion claims are
mutually exclusive with attachment. PostgreSQL uses the repository's advisory
transaction lock convention; SQLite uses its existing write serialization.
Do not hold a database transaction during Kubernetes network calls. Persist each
checkpoint before allowing another operation to advance; after restart reconcile
the recorded claim and exact create result before retrying allocation. Startup
fences interrupted operation revisions under the backend’s existing exclusive
runtime-state ownership lock before any worker starts. Incomplete bootstrap
inventory without recoverable control credentials blocks attachment and remains
available for exact task cleanup.

## Initial launch and additional attachment

The canonical environment materializer creates and bootstraps the pod once,
persists its control credentials and resource inventory, prepares repositories,
and publishes ready only after workspace inventory is complete.

An additional launch validates task authorization, canonical environment,
executor identity, generation and complete repository inventory. Read only the
canonical runtime record; a sibling `PreviousExecutionID` is never an attachment
handle. Reject a different executor/profile selection that requires changing the
retained workload. Editing the same profile does not replace its pinned snapshot.

Verify the recorded pod, connect to its control server using environment-scoped
credentials, and create a new agentctl instance with the new execution/session
IDs and canonical workspace. Retain per-instance port-forward/client lifetime.
Resolve each agent profile's environment/auth/MCP configuration for that instance;
attachment must not rewrite pod-wide runtime/auth files or restart the control
server. Audit `buildReconnectCreateInstanceRequest` and bootstrap-file consumers
so a new instance does not accidentally inherit another session's agent identity
or credentials.

Attach-only launch skips cloning, repository setup, bootstrap, and pod-level
prepare scripts. Preserve current task workspace inheritance admission; this
change does not grant cross-task compute sharing when a parent/group environment
cannot safely satisfy the task-owned pod boundary. Return typed unsupported reuse
rather than silently provisioning a separate workspace.

A consumed bootstrap handshake retains its issued token until encrypted canonical
storage acknowledges it. If that update fails, an environment-derived encrypted
recovery secret preserves the token across backend restart; attachment retries
finish the canonical save and remove the recovery secret before proceeding.
Request cancellation does not cancel the bounded credential persistence attempt.
Task teardown also removes the recovery secret.

## Credential trust boundary

The task is one trust boundary, as recorded in the
[credential trust ADR](../../../decisions/2026-09-23-kubernetes-task-trust-boundary.md).
Different agent profiles and credential bindings are allowed within its pod.
Per-session HOME, environment and auth files separate configuration; all agents
run as the same OS user and can read sibling files and process credentials.
File permissions and hashed session paths do not provide security isolation.

Operators must attach only mutually trusted agents and credentials. After a
suspected compromise, stop the task's agents and revoke or rotate exposed
credentials with their providers; stopping one session cannot undo exposure.
Use separate tasks with appropriately isolated executor policies when agents
must not share trust. Regression coverage verifies distinct profiles and
credentials use one pod without overwriting each other's launch settings.

## Session cache storage

The `kandev-auth` volume at `/run/kandev` is a memory-backed `emptyDir`, and
each task-owned session's `HOME` lives under `/run/kandev/sessions/<hash>/home`.
Tool defaults such as npm's `~/.npm` (including the `npx` `_npx` store) and
`~/.cache` therefore consume node memory, once per session, and survive session
stop while the pod is retained.

`kubernetesSessionEnvironment` assigns task-scoped cache defaults on the
disk-backed `kandev-runtime` volume, which every task pod already mounts at
`/opt/kandev` and which Pod templates cannot shadow:

| Variable | Default |
| --- | --- |
| `NPM_CONFIG_CACHE`, `npm_config_cache` | `/opt/kandev/cache/npm` |
| `XDG_CACHE_HOME` | `/opt/kandev/cache/xdg` |

A default is skipped when the executor profile environment (`req.Env`) provides
a non-empty value for that variable. npm cache keys are matched
case-insensitively, so any spelling counts; empty values receive the disk
default. Pod template `env` is not inspected: the session environment overrides
it, so a template-level cache path is replaced by another disk-backed path,
and operators who need a specific path set it in the profile environment. The
defaults reach preparation
through the bootstrap auth file and agent subprocesses through agentctl
configuration, because both consume the same session environment.

The cache is shared by every session in the pod. That is consistent with the
task trust boundary above, and npm and XDG cache consumers tolerate concurrent
use. Because `kandev-runtime` already exists in retained pods, new sessions in
an existing task pod use the disk cache without recreating the pod. Caches that
earlier sessions wrote into their tmpfs homes are not migrated or deleted; pod
recreation or task cleanup reclaims them. HOME, auth files, CLI configuration
and conversation state stay in the memory-backed session home unless a qualified
agent opts into the durable state plane below. Legacy
session-owned pods keep their current environment.

## Auth volume recovery after Pod restart

`kandev-auth` stays a memory-backed `emptyDir` so credentials never reach
persistent storage (see
[the split-storage ADR](../../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)).
A node reboot or container restart therefore empties `/run/kandev` while the
Pod, the disk-backed `kandev-runtime` volume at `/opt/kandev`, and the managed
workspace claim survive. Recovery cannot wait for a new Pod and must not move
the credential onto disk.

- **Single auth-file source (`executor_kubernetes_bootstrap.go`):**
  `kubernetesPodAuthEnvironment` resolves the credential written to
  `/run/kandev/auth.env` for both initial bootstrapping and recovery. Task-owned
  Pods receive `AGENTCTL_BOOTSTRAP_NONCE` and task-level durable-state control
  settings, but never inherit an attaching session's agent environment. Legacy
  session-owned Pods keep their full session environment. Startup recovery
  restores referenced provider environment secrets from the existing secret
  store before it reconstructs this file.
- **Credential restoration (`executor_kubernetes_auth_recovery.go`):**
  `restoreKubernetesAuthVolume` creates the managed session home with mode
  `0700` before it publishes `/run/kandev/auth.env` with mode `0600`. It skips
  the managed home when `auth_mode=executor`, because that worker uses its own
  home. Recovery leaves an intact auth file in place, which preserves deliberate
  credential scrubbing such as selected-PR Git cleanup. Legacy session recovery
  rematerializes the existing credential/config files before it creates a fresh
  helper instance.
- **Worker wait (`internal/agent/kubernetes/worker_bootstrap.go`):**
  `WorkerBootstrapCommand` waits for `/opt/kandev/start`, then waits for
  `/run/kandev/auth.env` when it is absent before sourcing it. While it waits,
  the worker creates `/run/kandev/.auth-volume-waiting`; it removes the marker
  before it starts `agentctl`.
- **Restart-aware attachment paths:** reconnect, refresh, and backend-restart
  recovery compare the observed main-container restart count with the recorded
  count, then check the waiting marker if the count is unchanged. The marker
  handles Kubernetes restart-count resets such as `0` to `0`. Helper-only
  recreation is not restart evidence and must not rewrite the auth file. An
  already-provisioned worker with the old bootstrap command has no marker, so an
  in-place `0` to `0` recovery cannot be detected for that Pod; replacing the
  worker adds this evidence. The old command remains accepted by warm-pool
  validation for compatibility, but new Pods from a template that still uses it
  also lack the marker. Update the template command and replace its old workers
  to gain `0` to `0` recovery. Existing workers continue to work when their
  restart count changes.
- **Shared Pod ordering:** each session writes its own auth file under its
  session home when it attaches, even if a sibling already restored the shared
  Pod credential and advanced the recorded restart count. The shared credential
  contains no sibling's agent identity. The session-file uploader creates the
  session-home parents; recovery does not issue a redundant home `mkdir` for a
  healthy sibling.
- **Handshake and state recovery:** a newly issued control token is persisted
  before recovery checks whether the exact old helper instance still exists.
  This keeps a missing-instance result from losing the single-use bootstrap
  nonce. Selected legacy environment files are restored before helper creation.
- **Failure behavior:** a missing bootstrap nonce returns a recoverable
  attachment error; recovery reports `RecoveryOutcomeUnknown` and leaves the
  recorded Pod and claim intact. No path creates a fresh workspace or adopts a
  replacement Pod because the credential was lost.
- **Security:** restored files remain on tmpfs with `0600`/`0700` permissions.
  Session homes are checked for unsafe paths and symlink components before they
  are created. Recovery uses the existing encrypted credential store and does
  not persist plaintext credentials in backend storage.
- **Verification:** `TestWorkerBootstrapWaitsForRecoveredAuthVolume`;
  `TestKubernetesTaskPodContainerRestartRestoresAuthVolume`;
  `TestKubernetesTaskPodWaitingMarkerRestoresAuthWhenRestartCountIsUnchanged`;
  `TestKubernetesRefreshRemoteInstanceRestoresAuthVolumeAfterRestart`;
  `TestKubernetesRecoveryRestoresAuthVolumeAfterContainerRestart`;
  `TestKubernetesRecoveryPersistsRotatedTokenBeforeResumeAndRestoresProviderEnv`;
  and `TestKubernetesTaskPodContainerRestartSharesRotatedControlToken`.

## Durable state storage (`split-v1`)

Newly provisioned `managed_pvc` task environments record
`kubernetes_storage_layout = "split-v1"` on `task_environment_kubernetes` so
pod composition, admission, and missing-pod replacement preserve one consistent
mount geometry across the task's lifetime.

- **Managed PVC `subPath` mounts (`compose.go`, `workspace_grant.go`):** For
  `split-v1`, `kandev-workspace` mounts `subPath: workspace` at `/workspace` on
  the main container and on every companion container granted workspace access
  (such as DinD). The main container additionally mounts `subPath: state` of the
  same claim at `/var/lib/kandev`. Companion containers never mount
  `subPath: state`.
- **Template & admission guards (`template.go`, `admission.go`):** Reserve
  `/var/lib/kandev` in `isReservedMountPath`. `ValidateAdmittedPod` verifies the
  exact `subPath` values for `split-v1` (and verifies absence of `/var/lib/kandev`
  and empty `subPath` for legacy/`existing_claim` pods).
- **Durable journal relocation (`durable_journal.go`, `executor_kubernetes_bootstrap.go`):**
  For `split-v1` tasks, `agentctl` writes `delivery.bbolt` under
  `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt`, removing
  Kandev-internal state from `/workspace`. Legacy and `existing_claim` tasks
  keep their existing journal path.
- **Session durable state opt-in:** Qualified agents declaring an
  `AgentStateSpec` (see
  [agent durable state contract](../../agents/system-design/agent-durable-state-contract.md))
  receive `/var/lib/kandev/sessions/<hash>/<agent>` (where `<hash>` is
  `hex(sha256(SessionID)[:16])`) only when the task has `split-v1` and the
  active credential delivery mode is qualified not to write master credentials
  into that directory. Pre-existing PVCs, `existing_claim`, and `empty_dir`
  environments stay `ephemeral_home_only`.
- **Verification:** Unit tests cover `ComposePod`, `ValidateAdmittedPod`,
  companion grants, journal path selection, and `recreateMissingKubernetesPod`.
  Live Kind (with DinD companion) and non-root `fsGroup` tests verify Pod
  replacement preserves durable agent state and journal replay while keeping
  `/workspace` clean and credential files off the PVC. AKS Kata
  (`kata-vm-isolation`, `virtiofs`, UID/GID 1000, `fsGroup: 1000`) passed a
  fresh-PVC worker/companion/replacement test without an init container in
  [issue #5590](https://github.com/kdlbs/kandev/issues/5590#issuecomment-7304899061):
  Kubernetes auto-created `workspace` and `state` as `uid=0 gid=1000 mode=2775`,
  UID 1000 wrote to both, companion isolation held, and both markers survived
  replacement. Phase 1A therefore uses bare `subPath` mounts.

## Managed Git environment handoff

Lifecycle owns the in-memory effective execution environment. Orchestrator
credential routing issues the current session's broker contract; Kubernetes
normalizes its helper executable to `/opt/kandev/agentctl`. Bootstrap and
per-session auth-file construction must agree with the environment delivered
through agentctl configure, including on an existing workspace.

`ExecutorInstance.ToAgentExecution` captures the launch environment. Before
`configureAndStartAgent` composes a later request, it must distinguish an absent
`runtime_env` metadata entry from an explicit `SetExecutionEnv` replacement,
including an empty replacement. Absence uses the captured launch snapshot;
an explicit replacement removes obsolete managed fields and generated routing
before merging the current request. An unrelated or partial replacement must
not silently restore old leases. Ordinary profile values and user-owned indexed
Git entries retain their existing composition rules.

Apply Kubernetes helper normalization to the effective environment after
composition and before storing or delivering it. A missing managed broker
contract must not activate a helper. Container restart configuration uses this
same effective snapshot, rather than recovering credentials from a stale
pod-wide environment or a host executable path.

Agentctl's configure boundary continues to clear inherited managed credentials
before applying the delivered environment. Both configure modes must preserve
intentional removal; do not weaken this boundary to compensate for an incomplete
lifecycle request. Generated managed helper entries, their preceding reset and
adjacent generated `credential.useHttpPath=true` entry must be removed on
replacement, while unrelated user configuration remains. The unmarked legacy
`!agentctl git-credential` helper is managed only when the inherited environment
also contains a broker URL or lease; without that ownership evidence it remains
user configuration. Reset matching ignores Git section and variable name case,
but preserves URL subsection case.
Malformed indexed configuration fails before subprocess start.

The existing [GitHub credential design](../../integrations/system-design/github-authentication-02.md)
owns policy, lease scope, connection-generation revocation and broker behavior.
This repair does not change that security model or the task trust boundary.
Regression evidence crosses lifecycle configuration and agentctl composition;
acceptance must exercise actual Git subprocesses, not only preparation probes.
The [repair package](../../../plans/kubernetes-managed-git-handoff/plan.md)
records implementation and disposable live acceptance results.

## Session termination and task cleanup

Session stop/delete terminates only that agentctl instance and its local
connections. Force is not authority to delete the task's resources. Failed
attachment rolls back only resources allocated by that attachment.

Task archive/delete resource cleanup claims the environment for deletion, blocks
new attachment, settles all attached executions through the existing task cleanup
orchestrator, and verifies that no execution still needs the resource. One stopped
or failed row is insufficient when any sibling is live. Run cleanup scripts from task teardown rather than individual session stops,
then perform exact-UID/ownership-checked Pod and managed-PVC deletion.
Retain inventory and credentials for retry on partial deletion failure. External
claims are never deleted. Zero-session environments remain discoverable for
retention/status and terminal cleanup.

## Recovery and compatibility

Backend restart reconstructs environment control connections independently of
session connections. A single generation claim owns missing-pod replacement from
the pinned launch snapshot and existing managed PVC. Other resumes wait or return
a recoverable preparing result; they cannot provision replacements independently.
A pod/container restart invalidates all affected per-instance clients; refresh
projects the same physical generation while each session reconnects independently.

If remote recovery attaches an idle agent after a resume has claimed `STARTING`,
the duplicate launch must restore the previously observed `WAITING_FOR_INPUT`
state before dispatch. Restoration requires current prompt readiness and the
same startup-attempt identity and state. It must preserve a newer attempt,
cancellation, or running turn, and must not clean up the recovered runtime.
An unready agent keeps its existing startup lifecycle.
If a newer owner wins the state comparison, retain the already-running error
classification so the caller checks the current session's prompt eligibility.
It must not convert that ownership change into a failed-launch transition.

Migration is additive and non-destructive. At first use, adopt legacy inventory
only when all relevant retained rows agree on one exact pod/PVC identity, matching
canonical task/environment ownership, and available encrypted control credentials.
Preserve legacy resource labels and record the ownership version. Multiple pods,
conflicting snapshots, missing identity, or unreadable inventory block additional
attachment. Existing recorded legacy sessions retain their current resume/cleanup
path; do not rewrite their files, move claims, or delete a supposed duplicate.

An explicitly selected executor transition must use the existing task environment
transition contract and cannot attach to stale Kubernetes state. This work does
not add automatic executor migration.

## Status and diagnostics

`internal/kubernetes/sessions.go` keeps authorized session rows but resolves shared
physical identity through their canonical runtime record. Probe each exact pod
once per request and project its result to authorized rows; session counts remain
session counts. Retained environment visibility must survive removal of its last
session. Never expose control secrets. Existing desktop/mobile components consume
the same response shape, so this package introduces no layout or control changes.
Log task/environment and execution identifiers for attach/create/recover/delete
operations and bounded failure categories, without credential payloads.

## Verification

Use fake Kubernetes clients through real lifecycle entry points for two-session
attachment, concurrent launch/recovery, stop-one/sibling-live, forced session
cleanup, failed attachment rollback, task cleanup, retained zero-session state,
profile snapshot pinning, per-instance env isolation, and foreign UID rejection.
Repository tests cover claim exclusion, replay, and mixed legacy inventories.
Kind E2E starts two real sessions, observes one Pod/PVC and distinct instances,
checks an untracked file from both, stops one, restarts the backend, resumes, then
archives the task and checks cleanup. No production cluster reproduction is needed.

## Related decisions

- [Task-owned Kubernetes compute](../../../decisions/2026-09-21-kubernetes-task-pod-ownership.md).
- [Split managed PVC storage layout](../../../decisions/2026-11-30-kubernetes-split-pvc-storage.md).
