---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
---

# Kubernetes Agent Sandbox system design

## Requirement mapping

REQ-EXECUTORS-K8S-SANDBOX-001 covers admission (.1–.2), provisioning (.3), transitions and cleanup (.4–.5), and presentation (.6).

## Admission and API contract

Extend the Kubernetes profile config in `internal/agent/kubernetes/config.go` with a workload type and exactly one Sandbox source. Resolve an omitted workload type to Pod in both persisted profiles and launch snapshots. Reject unknown kinds. Only discover Sandbox APIs for Sandbox profiles. Target the core and extension v1beta1 schemas from [upstream v1.0.12](https://github.com/kubernetes-sigs/agent-sandbox/tree/v1.0.12). Use the existing Kubernetes credentials and client-go dynamic client.

Decode inline manifests strictly. Reserve identity, namespace, owner references, lifecycle, and operation mode for Kandev. Compose the embedded Pod template through existing workload admission, including RuntimeClass, workspace mounts, worker selection and service account restrictions. Accept only persistent workspace layouts that the existing ownership policy permits. Reject deletion timers. Inline and referenced templates supply a blueprint for a directly managed Sandbox. Reject extension-only policy fields that direct creation cannot enforce. Resolve named sources within the admitted namespace. Snapshot the resolved spec and source UID on first launch.

For a pool, create a task-owned SandboxClaim with `spec.warmPoolRef.name`. Read the pool and template and validate the bound Sandbox and actual Pod before injecting credentials or executing code. Reject incompatible pools, including those with shared writable task storage. Use template-provided private storage when available. Claim-level volume claim templates force cold provisioning in this version. Report this at configuration time. Preserve required network policies. Leave pool sizing and maintenance to the cluster operator. [Claim API](https://github.com/kubernetes-sigs/agent-sandbox/blob/v1.0.12/extensions/api/v1beta1/sandboxclaim_types.go)

## Provisioning and persistence

Extend canonical KubernetesEnvironment metadata with source type, admitted snapshot, namespace, root kind/name/UID, bound Sandbox UID, verified Pod UID and PVC inventory. Missing discriminator means legacy Pod. Persist the creation nonce and operation before creating the root. On create timeout or AlreadyExists, use the existing ownership checks to recover the same operation. For claims, verify the controller ownership chain from claim to Sandbox to Pod. Resolve readiness against live resources. A status name or label selector alone cannot authorize exec, port-forward, or deletion.

Use the existing bootstrap, prepare, workspace and authenticated per-session agentctl paths after Pod verification. For a direct Sandbox, start bootstrap once the verified main container is running and its storage is available. Verify agentctl health after bootstrap so a Pod readiness probe can depend on agentctl. Use the recorded Pod UID during active refresh. Explicit Resume verifies and bootstraps a replacement Pod under the environment operation guard. New direct Sandboxes with managed claims use the task environment's recorded storage layout. Warm pool workers use the storage geometry of the pool template. Keep secrets in existing encrypted references. Reuse cluster transport for terminal, Git and VS Code. Check transport permissions during Sandbox diagnostics and report live transport as unconfirmed when the API cannot require a verified Pod UID.

## Transitions and cleanup

Serialize start, final stop, reset and archive against the environment operation and revision. Count running and starting siblings inside the transition. Final stop closes per-session channels and patches the verified Sandbox to `spec.operatingMode: Suspended`. When a verified worker is unavailable for control, check the session roster before suspension. Report paused after the controller confirms suspension and Pod termination. Resume patches Running and validates the new Pod against the same Sandbox and workspace UID before bootstrapping it. Reset cycles compute after initial startup completes and retains the PVC. Reconcile interrupted transitions after restart using the recorded root and desired operation. Never resolve an old environment from a newly edited profile.

Treat terminal reconnects and background workspace reads as passive access. They can attach to already available compute. Keep compute suspended after final Stop or Reset until an explicit activation, such as opening a new terminal or resuming a session. Enforce the boundary under the same environment transition guard used by Stop. The plain Pod path keeps its existing behavior. The passive activation eligibility guard also recognizes durable idle-suspension provenance for Sandbox sessions, including sessions still waiting for input. Status, session-open, and session-focus requests suppress activation before resume effects. If suspension provenance cannot be read, canonical Sandbox inventory still suppresses passive activation; a read failure cannot authorize a resume. Focus preflight leaves other eligibility decisions to the existing focus admission path. Resume admission rechecks eligibility under lifecycle coordination. Explicit Resume and message/event delivery retain their existing activation paths and saved conversation token.

Archive or delete fences new launches. Run the configured cleanup script when the exact Sandbox Pod is verified and running. A paused Sandbox stays paused until deletion. If a launch failed before it recorded storage, verify the expected children against the saved configuration and record the inventory before deleting the root. Use UID-preconditioned deletion of the verified root and verify cascading cleanup. Remove any separately managed PVC only with existing ownership proof. Keep unresolved inventory for retry. Reject stale UID, ambiguous ownership and cross-task attachment. External PVCs and operator resources remain outside cleanup. Apply the existing [task ownership decision](../../../decisions/2026-09-21-kubernetes-task-pod-ownership.md).

## Diagnostics and presentation

Use discovery for required resource groups and namespace-scoped access reviews for the selected source and Pod transport. Distinguish an absent API from forbidden discovery. Check controller reconciliation via a bounded, owned probe with cleanup or readable controller conditions. Store the probe identity locally before creation. If immediate cleanup cannot confirm absence, retry after the request finishes and across backend restarts. On recovery, verify the recorded cluster and probe ownership before deleting with a UID precondition. Report a reconciliation timeout as unconfirmed controller health with the last condition. An unreadable deployment alone cannot prove absence.

Extend the authorized session projection in `internal/kubernetes/sessions.go` and reuse that classification on task cards and lists. Only a verified root lookup returning NotFound means missing. Report unknown on access or transport errors. Expose a transition while desired and observed modes differ. Show actionable errors beside the source or connection test. Log operation, stage and reason with existing executor timing instrumentation. Exclude manifests and credentials from logs.

Populate the Active sessions task title from the current task record after task authorization. Apply this to live sessions and retained environments. Keep task ID as the link target and supply the title to both visible and accessible link labels. Do not consult Kubernetes metadata for the display name.
