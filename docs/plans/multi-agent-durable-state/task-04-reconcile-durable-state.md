---
id: "04-reconcile-durable-state"
title: "Reconcile durable state and prove idle wakeup"
status: in_progress
wave: 4
depends_on:
  - "03-adopt-remote-state-planes"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 04. Reconcile durable state and prove idle wakeup

## Summary

Agentctl removes orphaned session directories from a verified state root.
Backend deletion uses the same removal boundary. Idle suspension preserves
the state and opens the same native conversation on wakeup.

## In scope

1. Add scoped reconciliation to the existing agentctl control server and
   its backend client. Require the current control credential and negotiate
   the capability. Fix the root at provisioning from trusted executor identity.
   Accept canonical hashes and owned storage identity on the wire. Reject
   caller-supplied filesystem paths. Use rooted filesystem operations,
   validate the root and direct hash children, and reject symlinks or mount
   crossings. Keep journal, runtime, workspace, and legacy home paths outside
   the removal boundary.
2. After compute starts and on retained/recovered compute reconcile, use
   the backend as the only source of the complete keep set. Reuse
   `ListTaskSessionsByTaskEnvironment` for shared roots and `ListTaskSessions`
   for task-owned roots. Include inherited bindings that use the same
   physical root. Count every non-deleted session in that scope regardless
   of state or whether an `executors_running` row exists. A read error,
   incomplete set, stale owner, or legacy peer skips mutation and retries
   through the existing reconcile lifecycle.
3. Scope a sweep to candidates that agentctl observed before the
   authoritative read. At removal, verify that the directory and storage
   owner are still current. Serialize creation and removal within the
   same root or use equivalent ownership fences. A delayed or repeated
   request cannot remove new or replaced state. An empty set authorizes
   collection only after a successful complete read for that root.
4. In `Service.DeleteSession`, use the current authorization and process
   quiescence. Capture the target before the session row is removed. After
   the delete commits, remove that exact `<hash>` if the same compute is
   reachable. Fence the attempt against a replacement session incarnation.
   Use retained environment inventory if the session has no runtime row.
   On unavailability, keep the removal eligible for the next sweep.
   Session deletion on shared compute preserves its siblings and their
   state. Terminal task cleanup removes the owned state volume, PVC, or
   task directory through the existing resource cleanup path. Retain the
   existing destructive Docker stop for the applicable owned resources.
   Remove a Docker volume only after the daemon confirms detachment and
   the cleanup owner confirms that no sibling still needs it.
   Keep Remote Docker's `removeLegacySessionDir` for older host binds.
   Test Docker ordinary Stop, stale cleanup, and failed-launch rollback
   separately from terminal teardown.
5. Exercise `SuspendIdle` and both focus and prompt wakeup through the
   existing resume entry points. Assert the same hash and native ID, one
   process start under concurrent wakeups, and one delivery for an admitted
   message. Keep `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt`
   intact during session sweeps. Update the executor docs with only the
   qualified storage, retention, and recovery behavior that ships.

## Out of scope

- Proxy credentials and per-process nonces.
- Journal owner-directory collection, SSH checkout pruning policy, and
  idle parking policy or UI changes.

## Acceptance

1. Start and reconcile remove only orphaned hashes from the verified root.
   Completed, failed, canceled, idle, and active siblings survive. A missing
   or stale authoritative snapshot leaves the filesystem intact.
2. A reachable delete removes one hash only after commit. Unreachable
   compute removes it on the next safe reconcile. Task cleanup releases
   the owned state. Journal bytes remain intact during per-session cleanup.
3. Stop and park keep the original directory. Focus and prompt resume the
   same native ID with no duplicate start or delivery.

## Verification

Add `TestDurableStateReconcile*` through the authenticated control API
using temporary state roots. Extend delete/terminal stop fixtures and
idle parking's existing ownership and wakeup tests with a persisted
state marker and saved native ID. Run the focused commands during red
and green. Preserve the existing journal fixture byte-for-byte.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/api ./internal/agentctl/server/instance ./internal/agent/runtime/agentctl -run 'Test(DurableStateReconcile|DeleteSessionDurableState)' -count=1 -v)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/orchestrator/executor ./internal/task/service -run 'Test(DurableStateReconcile|DeleteSessionDurableState|IdleSuspensionDurableState|DockerDurableState|.*DurableStateTaskCleanup|.*IdleSuspensionPreservesContainer)' -count=1 -v)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Record whether the tests exercised compute replacement, a stale sweep,
foreign roots, a failed delete commit, retry after transport loss, and
concurrent wakeup. Use a fake agent with native load support for lifecycle
tests so it can prove state reuse across server restart without vendor auth.

## Files likely touched

- `apps/backend/internal/agentctl/server/api/control_server.go`,
  `apps/backend/internal/agentctl/server/instance/`, and
  `apps/backend/internal/agent/runtime/agentctl/control.go`.
- `apps/backend/internal/agent/runtime/lifecycle/` launch, recovery,
  and terminal cleanup paths for the five remote runtimes.
- `apps/backend/internal/orchestrator/task_operations.go`,
  `apps/backend/internal/task/service/resource_cleanup_jobs.go`, and
  the existing idle parking tests.
- `docs/public/k8s.md` and `docs/public/executors.md`.

## Dependencies

[Task 03](task-03-adopt-remote-state-planes.md) supplies the verified roots.

## Risks

A keep set derived from active executors can erase resumable sessions.
A stale snapshot can race a new session. Test both gaps at the deletion
boundary alongside journal and shared-compute preservation.

## Parallelism

`sequential`

## Inputs

- [Persistence and garbage collection](../../specs/executors/system-design/remote-agent-credentials.md#persistence-and-garbage-collection).
- [Idle parking and recovery](../../specs/executors/system-design/idle-runtime-parking.md#message-and-focus-recovery).
- [Agentctl API guidance](../../../apps/backend/internal/agentctl/API-GUIDANCE.md).

## Results

Partially implemented.

- Added the authenticated agentctl durable-state boundary. The root and
  storage owner come only from `AGENTCTL_DURABLE_STATE_ROOT` /
  `AGENTCTL_DURABLE_STATE_OWNER`; candidates come from
  `GET /api/v1/durable-state/candidates`, and reconcile names that exact
  generation plus a required keep set. The handler refuses unprovisioned or
  unauthenticated compute, missing keep sets, stale inventories, owner
  mismatches, symlinked ancestors/children, and mount crossings. Removal uses
  `os.Root` so a delayed request cannot escape the root.
- Added inventory-first `ControlClient.ReconcileDurableState` and launch-time
  sweeps for Docker, Kubernetes, SSH, and Sprites after the private root and
  control credential exist. The keep set is resolved through a current
  scope-bound callback at sweep time; an incomplete read or changed inventory
  skips the sweep.
- Session-only quiescence now retains shared compute and native state. After
  the database delete commits, the orchestrator fences a replacement
  incarnation and removes the exact hash through the executor's authenticated
  post-commit hook (local Docker today); unreachable or unsupported runtimes
  leave removal to the next inventory-fenced sweep. Task cleanup still removes
  the owned Docker volume and managed SSH task state.

Open gaps:

- Post-commit removal is implemented for local Docker; remote Docker,
  Kubernetes, and SSH defer to their next authenticated sweep.
- The durable-state-specific delete, idle-suspension, Docker, and task-cleanup
  test names in the verification command are not all present; existing
  delete/idle and Docker suites cover the behavior, and focused follow-ups
  remain open.
- A focused concurrent-wakeup assertion is still covered by the existing idle
  parking suite rather than a new durable-state-specific test.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/agentctl/server/api -run 'TestDurableStateReconcile' -count=1 -v)` passed.
- `(cd apps/backend && go test -trimpath ./internal/agent/docker ./internal/system/storage/dockerstore -count=1)` passed.
- `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -count=1)` passed.
