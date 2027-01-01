# ADR-2026-12-11-live-session-cost-without-history: Keep live Session Cost available with Usage History off

**Status:** proposed
**Date:** 2026-12-11
**Area:** backend, protocol

## Context

Session Cost 0.7 showed estimates from local agent transcripts in the composer.
The draft retained-usage plugin uses the Host's current retained binding to authorize that lookup.
Kandev 0.108 disables that binding API when Usage History is off.
The composer therefore loses live estimates alongside the retained features.

## Decision

Let a task-scoped plugin action with session usage read permission opt into Host-verified live source context.
With Usage History off, Kandev resolves the transcript for the authenticated
caller's current session and checks for forks, completed transfers, cross-scope
use, and erasure.
That check grants permission to display the live estimate in this action. It establishes no retained ownership or attribution.
The Session Cost process may calculate and cache that estimate in memory for composer requests.
Usage History remains the switch for retained reads, writes, collection, and import.

## Consequences

Users can leave the flag off and continue to view and refresh the live estimate.
Kandev and the plugin need compatible builds for this behavior.
An additive action-context field lets older Hosts continue serving the existing retained path when their flag is on.
The read-only lookup still depends on observable ownership evidence. Legacy moves without an audit record have the same limits as adoption.

## Alternatives considered

- Enable retained current-target lookups with the flag off. Those queries create bindings and grants and can start retained work.
- Restore the old plugin lookup. Its installation-scoped session read cannot establish that the transcript belongs to the caller's current scope.
- Use a separate Host RPC. The action relay already has the authenticated caller and verified session, so it can resolve the source without a new callable endpoint.

## Related specifications

- [Usage history import requirements](../specs/costs/requirements/usage-history-import.md)
- [Usage history import design](../specs/costs/system-design/usage-history-import.md#live-cost-with-usage-history-off)
