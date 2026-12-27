---
created: 2026-12-13
status: implemented
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-EXECUTORS-K8S-FAILURE-RECOVERY-002
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
  - ../../specs/executors/system-design/kubernetes-failure-recovery.md
legacy_specs: []
---

# Fix plan for [#5864](https://github.com/kdlbs/kandev/issues/5864)

## Overview

Two independent defects can prolong an interruption. Address the installation-wide
PostgreSQL stall first, then the single-session Kubernetes failure. Each repair
can ship and be verified independently. Neither reproduction establishes what
first exhausted the live pool or broke the original tunnel.

## Evidence and scope

Temporary Go test overlays exercised the unchanged backend at `9e6a848cfb49`.
The lock and probe sites also match `v0.108.0`.

1. On PostgreSQL 18.6, use `orgAtomicPostgres`, seed an org secret, then call
   `GetOrgSecret` with an identity resolver that calls the real user store's
   `GetUser` and returns a fixed admin on success. With two connections both
   lookups succeeded. With one, preflight succeeded, the locked lookup waited
   for another connection and the 750 ms caller deadline expired. Pool
   `WaitCount` rose by one and the service denied access. Production
   `internal/persistence/provider.go` shares one pool between readers and
   writers. Under load, transactions waiting for the same advisory lock can
   occupy all remaining connections. The [earlier atomicity work](../org-owned-secrets/task-10-atomic-review-boundaries.md)
   recorded a similar fixture limitation.
2. Launch via `newTaskPodFixture`. Point only the cached client at a loopback
   HTTP server that accepts `/health` and waits for cancellation. Leave the
   independent control and instance routes healthy. Under the manager's
   five-second timeout, `RefreshRemoteInstance` returned a deadline error with
   no candidate. The same context flows from `current.client.Health` to
   `prepareSharedKubernetesReconnect`. The fixture proves budget exhaustion.
   The reported live API-server rate-limiter message was not reproduced.

Exclude database sizing, role timeouts, schema changes, readiness policy,
cluster operations, new retries, UI, and changes to permissions or ownership.

## Technical approach

- [Org-secret requirements](../../specs/workspaces/requirements/org-owned-secrets.md)
  and [design](../../specs/workspaces/system-design/org-owned-secrets.md#authority-reads-under-the-secret-lock).
  In `apps/backend/internal/secrets/org_store.go`, pass the guarded transaction's
  reader through each callback context. Keep the existing account and workspace
  resolvers and opt their six underlying reads into the scoped reader. This
  preserves post-lock authority without a spare connection or duplicate policy.
- [Kubernetes recovery requirements](../../specs/executors/requirements/kubernetes-failure-recovery.md)
  and [design](../../specs/executors/system-design/kubernetes-failure-recovery.md#active-tunnel-refresh).
  In `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_refresh.go`,
  bound just the cached probe inside `inspectKubernetesRefresh`. Keep the parent
  for verified reattachment and reuse the staged handoff.

| Path | Expected behavior | Evidence and fallback |
| --- | --- | --- |
| PostgreSQL shared pool | One connection for guarded operations | Real stores, one slot. Deny on failed lookup or revocation. |
| SQLite WAL and ordinary callers | Existing writer and reader paths | Existing secrets suite. No cross-pool read substitution. |
| Task-owned Kubernetes, loopback port-forward | Reattach the same verified instance | Stalled HTTP fixture. Reject foreign identity. |
| Legacy sessions and configured exec transport | Same cached probe, original ownership and transport | Legacy reattach and exec transport tests. No transport fallback. Live cluster behavior remains unmeasured. |

## Tests

Paths below are relative to `apps/backend/internal/`. These backend integration
tests exercise the failing boundaries directly. Browser requests cannot control
pool occupancy or which local forward stalls.

- `backendapp/org_secret_postgres_test.go` · `TestOrgSecretPostgresSingleConnection`
  covers AC-WORKSPACES-ORG-SECRETS-001.1 through 001.5 and 003.1 through 003.3.
  Keep `secrets/org_atomic_postgres_test.go` lock-wait and mixed-policy cases.
- `agent/runtime/lifecycle/executor_kubernetes_refresh_deadline_test.go` ·
  `TestKubernetesRefreshCachedProbe` covers AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.1
  through 002.3. In the same directory, `manager_kubernetes_refresh_failure_test.go`
  · `TestKubernetesRefreshRejectedCommit` proves rollback for 002.3.

## Work orders

- [x] [01 · Reuse the locked PostgreSQL connection](task-01-secret-authority.md)
- [x] [02 · Reserve time for Kubernetes reattachment](task-02-kubernetes-refresh.md)

## Verification results

Both work orders are implemented and verified against an isolated PostgreSQL 18.6
instance and the existing backend suites.

- `TestOrgSecretPostgresSingleConnection` failed before the correction with
  `organization secret is not available to this account` after the caller
  deadline; it now passes with create, metadata, reference, reveal, selection
  edit, delivery, task admission and delete each adding no pool wait.
- The lock-wait update and reveal denial companions, both run with the waiting
  session defaulting to REPEATABLE READ, pass; cancellation releases the
  transaction for the next call.
- `TestKubernetesRefreshCachedProbe` failed before the correction with a
  deadline error for the stalled probe and opened a forward after cancellation;
  all four scenarios now pass, including a two-second parent.
  `TestKubernetesRefreshStaleCandidateCleanup` proves a stale candidate cannot
  replace a committed one and abort closes only the loser's resources.
  `TestKubernetesRefreshRejectedCommit` passes.
- Race suites for `secrets`, `db`, `org`, `orgunit`, `user/store`, the selected
  `backendapp`/`task` cases, `storeconformance` and the selected lifecycle
  cases pass. `go build ./...` succeeds, `sqlguard`, changed-file lint and
  `git diff --check` are clean.

## Risks

A missed nested lookup can still exhaust the pool. Reusing an earlier identity
can admit a revoked account. A slow healthy tunnel can exceed the proposed probe
window, and a slow cluster can exhaust the remaining budget. Require independent
failure and recovery tests before shipping. Full incident prevention remains
unproven.
