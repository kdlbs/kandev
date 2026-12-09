---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-RESUME-REMOTE-AUTH-001
---

# Remote credential resume design

## Boundaries and requirement mapping

The orchestrator executor builds resume requests. Lifecycle consumes their environment definitions when launching remote processes.

| Criteria | Design section |
| --- | --- |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.1, .2 | Request construction |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.3 | Identity and failures |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.4 | Current Kubernetes profile selection |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5, .6 | Runtime credential ownership and cleanup |

## Request construction

After restoring the recorded executor and current profile selection,
`buildResumeRequestAtCredentialBoundaryWithOptions` sends the provider
references to the lifecycle environment resolver. Fresh launch uses the
same resolver.

The optional `gh_cli_env` selection resolves before GitHub policy routing.
It supplies both GitHub token aliases under the existing Git policy.
The lifecycle resolver maps managed agent methods to their declared keys.

## Current Kubernetes profile selection

The recorded Kubernetes profile ID selects the current profile row.
Resume reloads its mode, file selections, and secret references with its
environment definitions. The current selection supersedes prior running
metadata. A missing profile or empty selection clears the prior selection.

## Identity and failures

Recorded Kubernetes metadata remains authoritative for executor, profile, and workload selection. Restoring credentials does not replace the recorded Pod or storage snapshot. [Profile environment restoration](kubernetes-failure-recovery.md#resume-environment-sources) remains a separate source of environment definitions.

Both launch and resume use the current actor and the same scope checks for a
selected agent authentication method. In `managed` agent auth mode, an
unavailable selected provider binding fails closed. In `executor` agent
auth mode, the destination owns the provider credentials.
[Agent auth mode rules](remote-agent-credentials.md#auth-mode-binding-scope-and-migration)
define the defaults and selection boundary.

An unreadable optional `gh_cli_env` selection retains its existing handling
under the separate task Git policy. Keep the current checks for profile and
repository environment secret references.

No new persistence, migration, cache, logging, or public API is required. Existing diagnostics remain unchanged; credentials must not be added to diagnostics.

## Runtime credential ownership and cleanup

### Runtime metadata boundary

`applyProfile` projects profile environment secret references into
`env_secret_id_*` metadata. `FilterPersistentMetadata` retains that prefix.
The lifecycle manager uses three keys in the same namespace for its auth token,
bootstrap nonce, and Docker control token. If lifecycle trusts a reference from
the merged metadata, internal access can read or overwrite a user secret.
The same boundary applies to deletion.

Omit `MetadataKeyAuthTokenSecret`, `MetadataKeyBootstrapNonceSecret`, and
`MetadataKeyContainerControlAuthSecret` when projecting profile environment
references or copying caller task metadata into a launch request. Keep the
existing policy for resolving profile environment variables. Populate reserved
runtime references from verified inventory on resume and from the backend's
credential result after launch. A metadata copy does not establish provenance.
Publish Docker environment references only from these lifecycle results or the
matching retained environment record.

### Credential reference checks

Before any privileged secret-store operation, select the owner and credential
kind from the admitted runtime or task environment. Use the existing
`kubernetesRuntimeSecretID(ownerID, kind)` format and compare the entire ID.
An internal prefix alone proves neither ownership nor purpose. An ID for the
standalone control server is outside this contract. For new credentials, derive
the ID from the launched instance or admitted environment. Track the exact IDs
created by an attempt so rollback deletes only those credentials. Keep shared
credentials when an attachment to a retained Docker container fails.

- **Session-owned runtime.** Use the live execution or the backend-owned
  `ExecutorRunning` row for the admitted task, session, and executor. The ID
  must equal the recorded instance ID combined with `agentctl-auth` or
  `agentctl-bootstrap`. For Kubernetes use the verified resource instance ID
  when the recorded workload has one. On a fresh SSH launch use the backend's
  launched instance ID. Do not derive a session owner from launch metadata or
  reuse credentials from a sibling session.
- **Shared Kubernetes environment.** Use the admitted or claimed
  `KubernetesEnvironment` record for the environment ID, task ID, ownership
  generation, and workload identity. The exact matches are its
  `ControlSecretID` and `BootstrapSecretID` and the expected IDs for the
  environment ID and each kind. An adopted session Pod can retain IDs for the
  verified prior resource instance recorded during adoption. Derive a
  control recovery ID with `kubernetesControlRecoverySecretID` only after
  validating that control token. Use this rule in attachment, refresh,
  recovery, and cleanup. For a launch or workspace reopen, the Kubernetes
  executor resolves the credentials after it claims the environment. A sibling
  session can still record the previous Pod UID after the Sandbox replaces its
  Pod. Compare the Pod UID for operations that act on a recorded live Pod.
- **Shared Docker environment.** Use the admitted `TaskEnvironment` record.
  Match its environment ID, ownership generation, executor, and full
  `ContainerID` to the authorized attachment. The exact reference comes from
  `ContainerControlAuthTokenSecretID` or `ContainerBootstrapNonceSecretID`.
  For new shared credentials, use the backend-verified container ID as the
  owner in the existing ID format with `agentctl-container-control` or
  `agentctl-bootstrap`. All siblings admitted to that container use the same
  slots. An older deterministic ID must equal the ID derived from the
  publisher's recorded `AgentExecutionID` and the credential kind. Its
  `ExecutorRunning` row must record the same reference, Docker executor,
  environment, and container. A retained reference whose publisher record is
  absent can use only its existing request-scoped read. Apply the same rule
  to launch and workspace-only
  recreation. The session-token fallback requires admitted workspace reuse
  (`WorkspaceReuseRequired` in launch), an absent control-token reference,
  and the matching session's runtime record for that container. An unreadable
  or invalid control reference does not trigger the fallback.
- **Legacy random ID.** Before deterministic IDs, the secret store generated
  UUIDs even for runtime rows. When a matching inventory record supplies such
  an ID, read it only with the original request's visibility and scope. A
  different user who cannot read it gets the normal unavailable-credential
  result. New persistence uses a derived runtime ID.

Reject other references before contacting the store. Keep ordinary profile
and repository reads under the request identity, including
`restoreKubernetesRecoveryEnvironment` for the allowed environment keys.
Use the synthetic identity only for the individual validated credential
operation.

### Refresh and cleanup

Keep the durable inventory write under its request or durable lifecycle context.
In `persistActiveKubernetesRefresh`, use the same validated secret reference
for forward rotation, restore after an inventory write error, and restore in
the rollback callback after a pre-publication commit failure. Both inventory
writes use their respective durable caller contexts. The callback restores
the prior token and inventory even when the caller's context was canceled.

Retain credentials while a stop leaves compute available for resume. On
existing Kubernetes session-owned teardown paths, delete that runtime's
validated token, nonce, and any derived control recovery row after remote
cleanup succeeds. Provisional inventory can derive the exact IDs from its
verified resource identity. Check current environment ownership at cleanup,
including adoption of an older Pod. Use the existing environment cleanup
claim to remove shared Kubernetes credentials after the remote resources are
gone. Keep inventory needed to retry a real cleanup error. SSH and Docker keep
their current stop and teardown behavior. The user-visible secret store
continues to hide deterministic runtime credential IDs.
