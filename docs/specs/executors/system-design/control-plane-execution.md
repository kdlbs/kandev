---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-HOST-001
---

# Control-plane execution admission

## Requirement mapping

REQ-EXECUTORS-HOST-001 maps to startup activation, placement admission and capability reporting below.

## Policy sources and authorization

Register `KANDEV_DISABLED_EXECUTOR_TYPES` in `internal/common/config`. Parse comma-separated canonical production `models.ExecutorType` values, trim whitespace, deduplicate and reject unknown values before startup. An empty list disables nothing. Test examples include `local`, `worktree`, `local_docker` and `k8s`. Treat a container that runs its agent inside Docker as a distinct executor type. Host-side agent fallbacks still require Local. Normalize legacy profile values before checking.

Persist the administrator list and a monotonically increasing revision in one instance-scoped settings record. Keep the deployment list outside the database. Take their union, then add Worktree if Local is disabled. Retain independent administrator selections even when a deployment lock or dependency masks them. Show the deployment lock first, then a saved restriction, then an inherited restriction. Removing one source cannot clear another.

Provide GET and conditional PUT at proposed `/api/v1/instance/executor-policy`. PUT replaces only administrator selections and requires the revision returned by GET. A stale edit returns conflict and the UI reloads before another save. Reject unknown types and fields. Use the same server-side authorization check for management reads, writes and the availability response’s `can_manage` field. With authentication off, accept the single-user administrator that the HTTP middleware supplies. With authentication on, require a browser session and the administrator role for a single tenant or the instance operator role for multiple tenants. Preserve origin checks and reject personal access tokens. The ordinary availability API exposes only effective restrictions and permission to edit. Link the shared editor from the Executors page and its settings navigation branch. Show the executor type icon beside each switch. The operator view exposes no cross-workspace session names.

Use the host-assigned executor ID for each plugin provider selection. The ID derives from the plugin ID and provider key. The editor reads display names from the live provider catalog and keeps saved or deployment-locked IDs visible after removal. The existing `plugin_remote` selection applies to all providers. The launch gate resolves the selected profile’s parent executor. Recovery and draining use the allocated provider in runtime inventory. A legacy record without a verifiable provider ID cannot resume under a provider restriction.

## Activation and recovery

Load both sources before discovery, recovery or launch. Failure to read saved policy keeps admissions closed. Serialize live saves with launch admission: fence new starts, persist the new revision atomically, publish the effective snapshot, then drain affected execution. Roll back the provisional fence on a verified failed commit. Resolve ambiguous commits from storage before allowing starts. In-flight preparations must recheck before spawn or register as owned launches that the drain awaits. All dispatchers use the same authority. If several processes can admit work against one database, require revision fencing across them before acknowledging activation.

Report applying, active or cleanup failed for the current revision. Close affected admission throughout cleanup and retry after restart. Verify ownership before stopping local process trees, managed utilities or PTYs, including surviving runtimes with stale sessions. For disabled worker types use existing executor stop and observation contracts. Never tear down unrelated workers, checkout data or profiles. Unreachable workers or uncertain identities leave cleanup unresolved. While serving live edits, keep the admin status and unaffected types usable. At startup fail before readiness if cleanup cannot confirm the enforced policy. The next start reconciles the stored policy again. Re-enabling permits future admission only. Serialize revision changes during cleanup so an obsolete stop cannot target a newly admitted session. Record source, revision, actor and cleanup outcome without credentials.

## Placement admission

Check the resolved executor implementation and actual agent destination before materializing any repository, running setup scripts or enqueueing execution. Recheck when a deferred job is consumed or a saved session is recovered. Local and Worktree both run host processes. Permit known worker execution paths, including Kubernetes, when they keep agent and shell processes off the backend. A display name, profile field or plugin assertion alone cannot establish isolation. Reject unknown placement and any worker path that requires local agent fallback. Standard orchestration clients may still manage workers.

Enforce this in shared launch and runtime services across HTTP, WebSocket, MCP, schedules and workflows. Carry a terminal policy-denied result through retries until placement or instance policy changes. Gate direct host CLI probes, hostutility, loginpty, quickterminal and host-shell create, attach and input paths at their service boundaries. Inventory alternate direct spawn sites before enabling the setting. Task terminals routed to a worker retain their existing checks.

## Capability reporting

Return `executor_type_disabled` for a disabled worker or Worktree-only choice. Use a stable reason code `host_execution_disabled` in existing error envelopes and capability data. Make agent profile discovery independent of local CLI availability for worker launches. Preserve configured worker model choices and worker-side validation. A host-only discovery request returns the policy reason without probing. Report expected unavailability separately from worker health. Log operation and executor kind without commands or credentials.

On desktop and phone, keep stored profiles readable and show the reason beside unavailable actions. Offer eligible worker profiles in existing selectors. When none exist, explain that a worker executor is required. Translate copy in every supported locale. Existing worker failures retain their own diagnostics.

## Related decision

[Instance policy controls executor admission](../../../decisions/2026-11-24-control-plane-execution.md)
