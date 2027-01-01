---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001
---
# GitHub connection availability design

## Ownership and mapping

`internal/github` owns two process-local locks:

- The **workspace mutation lock** (`workspaceConnectionMutationLock`) is one of
  64 `RWMutex` stripes, chosen by a hash of the workspace ID. Different workspaces
  can share a stripe. Local writes and connection replacement hold it
  for writing. PAT credential resolution holds it for reading.
- The **watch lifecycle lock** (`lockPRWatchLifecycle`) is a mutex for each watch.
  It serializes result application, retirement and resumption.

AC .1 maps to re-entry, AC .2 to lock order, AC .3 to the lease and AC .4 to
shared feedback reads.

The in-memory event bus calls subscribers synchronously. A subscriber can therefore
resolve credentials or request feedback while its publisher holds these locks.

## Lock order

Always acquire the workspace mutation lock before the watch lifecycle lock.
Never wait for the workspace lock while holding only a lifecycle lock.

`applyPRWatchStatusResult`, `applyPRWatchDiscoveryResult` and
`applyEmptyPRWatchDiscoveryResult` acquire both locks in this order, through
`lockResourceMutation`. Callers that already hold the workspace lock re-enter.
Callers without it, such as `runPRStatusSync`, `detectPRForWatchOnce`,
`ApplyPRWatchDiscoveryResult` and `applyPassiveFallbackSnapshot`, get the same
order without their own locking.
The transitive call to `SyncTaskPR` through `syncInboxWatchConsumers` then
re-enters too.

`applyPRWatchStatusResult` keeps the required-review lookup after both locks, as
today it is inside the lifecycle lock. Do not move it ahead of the locks. A slow
older result could then be overtaken by a newer one and roll it back:
`inboxEvidenceRejectsStatus` accepts an older result with the same head, base and
state, and `updatePRWatchTimestampsTx` writes unconditionally. Holding the locks
makes the newer result wait and apply last, without a new freshness rule.

## Re-entry lease

`lockResourceMutation` stores a lease in the returned context. The lease holds the
acquired stripe and an atomic released flag. Unlock sets the flag before it releases
the mutex. One helper, `Service.holdsWorkspaceMutation(ctx, workspaceID)`, reports
whether the context carries a live lease for that workspace's stripe. Comparing the
stripe instead of the ID prevents a hang when two workspaces share one mutex.

Two callers use the helper:

- `lockResourceMutation` skips a nested write lock.
- The PAT read-lock callback installed by `NewService` skips `RLock`. The callback
  receives the context from `CredentialResolver.resolveAutomation`.

A write holder already excludes connection replacement, so its nested PAT read
stays consistent. A context that outlives the unlock has a released lease and
takes the locks normally.

The lease has two limits that callers must respect:

- **Synchronous use only.** The released flag protects only work that checks it after
  unlock. A goroutine that checks a live lease skips the lock and can continue after
  the holder unlocks. Concurrent work must start from a context without the lease.
- **One stripe.** A context exposes only its innermost lease. Nesting on the same
  stripe is supported. Nesting a mutation on a different stripe is not: `A -> B -> A`
  would hang on the outer stripe, and opposite nesting orders could deadlock. An
  operation that needs two workspaces must use `lockWorkspaceConnectionPair`, which
  orders the stripes, and must not nest `lockResourceMutation` inside it. The audit
  found no production cross-stripe nesting.

## Shared feedback reads

`getPRFeedback` coalesces reads for one credential scope and pull request. Its
shared closure may read the provider and the database. It must not take the
workspace lock or publish events, because a lock holder or a subscriber can join
the same read.

Two values must stay separate:

- The **raw** provider feedback is kept only by the caller whose closure ran, in a
  local variable. It is the only input to persistence.
- The **resolved** feedback has stored workflow reasons applied. The closure returns
  it, the cache retains it, and every caller receives it. It never reaches
  persistence, because its reason can come from one linked task and would be written
  to the others.

The closure keeps its `requireGitHubOperationCurrent` check before it resolves or
returns, so a stale credential still fails the read and caches nothing. After the
closure returns, the fetching caller checks again and then runs
`persistPRFeedbackState` once, with the raw feedback and the same derived `fetchCtx`.
If that second check fails, it skips persistence and logs at Debug.

Joined callers can return before that write finishes. Persistence stays best-effort
and `github.task_pr.updated` still converges other surfaces.

## Provider reads

A missing required review count is read under the workspace lock on every path. This
is already true for polling and `SyncTaskPR`, and becomes true for on-demand syncs.
PAT reads in that workspace can wait for this request. It is bounded by the client
timeout, and the one-hour protection cache makes it rare. Provider errors are not
cached, so a failing endpoint can repeat the wait on later syncs.
Subscribers can also read feedback under the lock, bounded by their own deadline.

## Compatibility

No schema, API, configuration or UI changes. GitHub App and CLI sources do not
take the PAT read lock, but share the lock order and the feedback read rules.

## Verification

Service tests must use the resolver callback installed by `NewService`. The shared
`configureTestWorkspaceAuth` helper replaces the resolver and drops that callback,
so tests built on it cannot detect this class of failure.

A started goroutine does not prove contention. Lock-order tests must use a subscriber
that runs under the lifecycle lock and probes the workspace stripe with `TryRLock`.
Success there proves the wrong order without a timing assumption.

## Implementation plan

[PAT watch deadlock repair](../../../plans/github-pat-watch-deadlock/plan.md).
