# ADR-2026-12-25-plugin-replacement-boundaries: Keep session ownership outside replaceable views

**Status:** accepted
**Date:** 2026-12-25
**Area:** frontend, backend, protocol

## Context

A user upgrades a view while an agent is working. If initialization fails, can
the user still see the old view? Can an action already sent to Go finish?
Can the agent continue? These questions have different owners.

This [R04 audit](https://github.com/kdlbs/kandev/issues/6218) covers the
[Changes candidate at 72e8a4d5b970](https://github.com/kdlbs/kandev/tree/72e8a4d5b970df89bf261b6c3e3b334d33d7b899)
for [the workbench epic](https://github.com/kdlbs/kandev/issues/6215).
The candidate includes an optional SDK method. Release and compatibility with
installed clients remain separate checks. Source links below are relative to
the checkout. Line numbers refer to the audited revision.

> **Note, 2026-12-28:** This audit was made against [PR 6217](https://github.com/kdlbs/kandev/pull/6217).
> Changes views and Settings updates that skip the unload step ship in that
> PR. Code and test references to them, and their line numbers, apply there.

## Decision

Keep presentation replaceable through the public SDK. Keep identity,
authorization, command admission, session continuity and recovery in Kandev.
Treat registry publication, package activation and durable work as separate
operations. A provider may disappear at any point. Each new surface must
specify what survives, how the host rejects stale results and how a user
returns to a working default without calling the failed provider.

This records the boundary in the [Changes design](https://github.com/kdlbs/kandev/pull/6217)
and [capability approval design](../specs/plugins/system-design/capability-approval.md).
It changes neither contract. The following limits apply even to official plugins.

### Browser replacement and cleanup

- **Direct replacement.** [The loader](../../apps/web/lib/plugins/host.ts#L221-L376)
  claims a generation per plugin before import. It stages registrations during
  initialization and checks freshness before publishing. The
  [registry mutation](../../apps/web/lib/plugins/registry.ts#L231-L257)
  snapshots registrations, restores them on a thrown mutation and defers
  cancellation of displaced work until commit. A failed candidate can leave
  the published runtime intact. [Loader tests](../../apps/web/lib/plugins/host-lifecycle.test.ts#L271-L372)
  cover invalid Changes replacement and failed initialization.
- **Settings uses the same loader.** [Install and update](../../apps/web/components/settings/plugins/use-plugin-actions.ts#L201-L206)
  and [enable](../../apps/web/components/settings/plugins/use-plugin-actions.ts#L78-L84)
  pass active UI packages to [loadIfActive](../../apps/web/components/settings/plugins/use-plugin-actions.ts#L60-L66).
  [Settings tests](../../apps/web/components/settings/plugins/use-plugin-actions.test.tsx#L110-L151)
  verify that loading starts without unloading first. A changed bundle URL
  triggers a fresh import. The previous runtime can survive a failed update
  in this tab. Explicit disable and uninstall still call
  [unloadPlugin](../../apps/web/lib/plugins/host.ts#L502-L515). Keeping the
  previous UI does not roll back the backend or synchronize other tabs.
- **Work in flight.** [Registry work](../../apps/web/lib/plugins/registry-work-lifecycle.ts)
  races cancellation and checks the signal before returning results.
  [Load resources](../../apps/web/lib/plugins/host-runtime-resources.ts)
  abort wrapped requests and dispose tracked subscriptions and UI handles.
  A timeout closes registration while the initializer promise can still run.
  Import, stylesheet insertion and arbitrary side effects precede publication.
  Neither abort nor plugin cleanup can undo an accepted command, reclaim every
  plugin-created timer or interrupt synchronous JavaScript.
- **Recovery today.** The [Changes projection](https://github.com/kdlbs/kandev/pull/6217)
  checks file membership within repository and staged or unstaged section.
  Exceptions and invalid output fall back to native files. The
  [picker](https://github.com/kdlbs/kandev/pull/6217) lets the
  user clear a missing provider choice and [returns focus](https://github.com/kdlbs/kandev/pull/6217)
  to the picker trigger or the supplied fallback. Retaining the choice allows later reuse.
  This protects navigation when control returns to React. A hung callback
  can also prevent the user from reaching that picker.

### Go replacement and work in flight

The [manager](../../apps/backend/internal/plugins/runtime/manager.go) starts a
native executable through go-plugin. The [v1 protocol](../../pluginsdk/proto/kandev/plugin/v1/plugin.proto)
separates plugin RPCs such as HandleAction and DeliverEvent from callbacks
into Host. An installation ID can survive an upgrade. It cannot identify a
particular browser load, installed revision or process restart.

| Path | Implemented behavior | Limit |
| --- | --- | --- |
| Browser action and inbound webhook | [InvokeAction](../../apps/backend/internal/plugins/invoke.go#L12-L92) and the [webhook controller](../../apps/backend/internal/plugins/handlers.go#L572-L580) take a read lease, check active status, version, path and installation time, and hold it through dispatch. [Waiting writers](../../apps/backend/internal/plugins/dispatch_lock.go) block new readers. | A waiting reader can time out. Upgrade, disable, uninstall and config restart wait for leased work. The tuple identifies an install, so it cannot distinguish every respawn. A lost response leaves the effect uncertain. |
| Remote executor | [Admission and inventory guards](../../apps/backend/internal/plugins/executor_lifecycle_guard.go) close admission, cancel tracked contexts and check retained resources before removal or incompatible replacement. The lifecycle writer drains leases. | Cancellation cannot establish what a remote worker completed. [Session launch and recovery](../../apps/backend/internal/orchestrator/session_launch.go) remain with the orchestrator. Never infer that disposing a view stops a turn or that replacing its executor is safe. |
| Subscribed events | [Delivery](../../apps/backend/internal/plugins/delivery/deliverer.go) retries and uses a [bounded in-memory buffer](../../apps/backend/internal/plugins/delivery/ringbuffer.go). [Transport](../../apps/backend/internal/plugins/transport.go) looks up the current remote by plugin ID. | A retry can reach a different process. Do not assume generation affinity, durable replay or exactly-once effects. Reconcile from authoritative state after a gap. |

[Runtime installation](../../apps/backend/internal/plugins/service_install.go#L96-L229)
stops the running predecessor before activating the replacement. Save or
approval-review failure triggers best-effort recovery of the previous record
and runtime. After persistence, [startup or provider probe failure](../../apps/backend/internal/plugins/service_lifecycle.go#L150-L185)
can leave the new record in error. [Install tests](../../apps/backend/internal/plugins/service_install_test.go)
distinguish save, review, rollback and spawn failures.
[Pruning](../../apps/backend/internal/plugins/service_prune.go) retains one
previous version after confirmed startup and preserves writable data.
[Supervision](../../apps/backend/internal/plugins/runtime/process.go) retries
with bounded backoff. Neither directory retention nor restart restores a
prior data schema. A browser-only load does not call this installer. Shipping
a UI change inside a runtime package can still restart its backend.

### Permission, trust and storage boundaries

- [Action handlers](../../apps/backend/internal/plugins/action_handlers.go)
  check declared access and derive actor and resource context on the server.
  [Exact Host operations](../../apps/backend/internal/plugins/host_exact.go)
  use operation-specific capabilities. [Authorization](../../apps/backend/internal/plugins/approval_service.go#L146-L242)
  checks installation, workspace, current approval, revision and manifest
  intersection. [Revocation](../../apps/backend/internal/plugins/approval_service.go#L83-L118)
  includes managed conversation cancellation. This is path-specific.
  Recheck actor rights, policy and current grants at each sensitive effect.
  A capability listing or browser generation alone grants no authority.
- [Archive checksums](../../apps/backend/internal/plugins/pkgtar/pkgtar.go)
  establish internal consistency. [Publisher verification](2026-12-16-remove-unwired-plugin-signing.md)
  remains separate. Treat same-origin modules and native binaries as trusted
  executable code. A manifest cannot confine ambient browser or OS access.
  The separate [web app runtime](../../apps/backend/internal/plugins/webapp/runtime.go)
  and its [content policy](../../apps/backend/internal/plugins/webapp/policy.go)
  apply to that distribution only. Keep arbitrary untrusted bundles out of
  these trusted execution paths.
- [Host state](../../apps/backend/internal/plugins/state/store.go) keys JSON
  by plugin, scope, scope ID and key. [User state handlers](../../apps/backend/internal/plugins/user_state_handlers.go)
  derive user identity and the [user store](../../apps/backend/internal/plugins/state/user_store.go)
  supports conditional writes by modification time. [Config secrets](../../apps/backend/internal/plugins/service_config.go)
  use vault references. Namespace separation and optional conflict detection
  do not provide a collaborative document protocol. Scope IDs are inputs,
  never evidence of membership. Keep credentials and session state out of
  exported preferences.

## Consequences

The [SDK](../../apps/packages/plugin-sdk/src/index.ts#L1719) can describe
working-file grouping today. That proves a projection. A full Files or
Kanban provider still needs the following public contracts before it can
replace its native counterpart.

1. **R05 and R06** should specify a versioned, scoped snapshot with stable
   entity IDs, revision, subscription disposal and resync on gaps. Define
   deterministic provider selection, ownership of focus and selection,
   accessible desktop and touch actions, and fallback for older hosts.
   Verify an independent consumer against the same exports as official code.
2. **R06 and R07** should route mutations through typed host commands.
   For example, moving a card needs a task ID, destination, expected revision
   and request identity. The host resolves workspace and actor, enforces
   workflow rules and returns a committed result, conflict or denial.
   Specify how to query an unknown outcome before retrying. Reject late UI
   results after workspace switch without discarding committed domain events.
3. **R10 and R17** should separate preview from activation, bind approval to
   the reviewed artifact and privileges, and exercise bad import, failed
   startup, retired grants and incompatible persisted state during a turn.
   Prove restoration through a host-owned recovery entry point even when
   plugin code cannot run. Keep native defaults until that proof exists.

**Open decisions.** Which surfaces need coordinated activation across clients?
Which operations drain, cancel or complete durably after revocation? What
migration policy permits downgrade? Which isolation model and operator startup
mode can safely recover from a blocking bundle? Measure queue loss, retained
resources and interaction latency under repeated reloads in R16 before
choosing budgets. These are acceptance questions for future work.

## Alternatives Considered

- **One global hot swap.** [Chord rollout](https://github.com/earendil-works/pi/blob/9f3396b9555260e55acc59a5a1486474111e4a70/packages/chord/src/node/plugins/plugins.ts#L480-L555)
  runs ordered steps that may already have committed when a step rejects.
  [Pi Roam](https://github.com/earendil-works/pi/blob/9f3396b9555260e55acc59a5a1486474111e4a70/apps/roam/src/api/v1/shared/plugin-state.ts)
  models failures per host. Borrow that reporting granularity. A single
  success bit would obscure a working backend with a failed browser import.
  [Pi Durable](https://github.com/earendil-works/pi/blob/9f3396b9555260e55acc59a5a1486474111e4a70/packages/durable/src/tasks.ts)
  separates task definition from execution by a harness. Kandev already
  has a session owner, so replacing it adds migration risk without solving
  registration cleanup.
- **Expose private stores to accelerate extraction.** This couples providers
  to internal state and bypasses a reviewable compatibility boundary.
  [bb-lite's API lock](https://github.com/get-bb/bb-lite/blob/19e1804266d476a89def44d07361e2f992cec4aa/packages/plugin/scripts/api-lock.ts#L36-L58)
  distinguishes additions from breaking changes and checks version bumps.
  Evaluate that check over existing SDK and protobuf contracts in R05,
  alongside [consumer tests](../../apps/web/lib/plugins/sdk-contract.test.ts).
  A schema comparison alone cannot establish cleanup or authorization behavior.
