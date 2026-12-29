# ADR-2026-12-29-workflow-selected-usage: Use selected usage for task display totals

**Status:** accepted
**Date:** 2026-12-29
**Area:** backend, frontend, protocol

## Context

Workflow reports read native events while Session Cost can publish retained
transcript measurements. A visible saved estimate can therefore disagree with
workflow totals. Copying that estimate into task metadata would create another
accounting authority and could count overlapping native usage twice.

## Decision

Use existing retained per-metric selection for enabled task display totals and
workflow reports. Preserve raw native accounting and Office contracts. Attribute
only selected evidence with reliable step identity; show the rest as Unattributed.
A hover may enqueue bounded current-target collection when both tracking choices
permit it. Live display permission alone never grants retained ownership.

Match plugin usage to steps by carrying message times in ownership claims and
comparing them with recorded turns. Collect and publish only changed sessions.

Occurrence times in claims and the delta generation are not implemented yet. A
saved daily amount is matched to turns by its day. A client without a
session-scoped reader still scans its whole history.

## Consequences

Task display readers need a shared selected contribution adapter and publication
invalidation. Without history, native-only coverage remains available. Publication
and preparation remain distinct. Session-wide costs can be known while their
step split is unknown. The Host ownership contract gains optional occurrence times
and a delta generation, both negotiated because older Hosts reject unknown fields.
Agents without a session-scoped reader lose background collection. Default promotion follows compatible core/plugin proof.

## Alternatives Considered

- Copy plugin costs into task metadata: introduces a second mutable total.
- Add plugin estimates to native events: duplicates overlapping evidence.
- Assign costs to the hovered step or split by elapsed time: invents ownership.
- Assign a whole session to its only step: the amount moves when a second step starts.
- Keep whole-history inventory with a longer interval: cost still grows with history.
- Keep native-only reports permanently: leaves the reported user mismatch.

See [design](../specs/costs/system-design/workflow-usage-consistency.md).
