# ADR-2026-12-07-background-work-running-evidence: Require live evidence for background job counts

**Status:** accepted
**Date:** 2026-12-07
**Area:** protocol

## Context

An agent can confirm a detached shell launch and then lose the ability to report
the shell's status. In the OpenCode 2.4.2 incident, three launch confirmations
became durable running rows. Two shells exited while the agent stayed connected.
The automatic turns completed without the cleanup used by prompted turns.

Workload history, current job activity, and root turn activity have separate
lifecycles. The [provider-neutral decision](2026-09-27-provider-neutral-background-work.md)
already gives the shared projection ownership of the viewer's state.

## Decision

The shared backend projection owns eligibility for the running count. A running
row requires workload-specific evidence from the owning runtime. A qualified
lifecycle feed or a fresh, scoped provider snapshot can establish that evidence.
An identified launch with explicitly unverified liveness creates an Unknown
history record. A matching provider outcome can settle that same run later.
Launch-only observations fill missing history and preserve any verified live
state or terminal outcome for the same run.

The existing verified provider paths retain their compatibility rules. A new
provider or wire shape needs a recorded lifecycle or snapshot contract before
its launch can attest active work. Verify identity, exit delivery, and recovery
when qualifying that contract.

The same committed state serves lists, updates, and both screen sizes. Recover
legacy running rows from retained, correlated launch evidence. Root turn
completion, prompt admission, and process control follow their existing contracts.

## Consequences

Users can inspect a launch even when the provider cannot verify current activity.
An exact OpenCode running count depends on a provider source that can establish
current liveness. The existing outcome plugin can settle a job after exit.

The shared projection needs coverage for a live run alongside unverified and
terminal siblings. Recovery must preserve recorded outcomes and source links.
Compatible provider paths continue to use their existing observations.

## Alternatives considered

- Sweep rows after each kind of turn. This depends on every present and future
  completion path. Disconnect and restart can bypass those boundaries.
- Expire the composer chip in the browser. Elapsed time can hide a quiet live
  job. The list API and reconnect can still report the persisted state.
- Infer liveness from shell PIDs or output. Those values lack portable ownership
  across executors. The owning provider's observations carry the required identity.

## Related designs

- [Shared background work](../specs/agents/system-design/background-work.md#lifecycle-and-reconciliation)
- [OpenCode workload lifecycle](../specs/agents/system-design/background-work-opencode.md#workload-lifecycle)
- [OpenCode integration plugin](../specs/agents/system-design/opencode-kandev-plugin.md#projection-and-visible-results)
