---
status: draft
system: ui
requirements:
  - REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001
created: 2026-12-03
owners:
  - kandev
---

# Workspace Overview System Design

## Purpose and boundaries

The overview starts at the existing control landing route. The workspace picker shares the entry on desktop and mobile. Existing control subroutes remain available.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001` | Data and failure handling |

## Data and failure handling

The existing workspace list provides the account's visible workspace IDs, enforcing organization and workspace access on the server. A fresh list on the overview determines whether per-workspace reads run. The existing dashboard projection from #4628 and waiting task projection from #5636 each recheck workspace access. The overview requests only the waiting filter and reuses existing task links.

Reads are scoped to the current account and abort on scope changes or navigation. Failed reads produce Partial results and contribute no values to totals. The existing feature flag controls entry and routing.

## Follow-up: Workspace recent activity projection

The existing scoped Office activity read accepts an opt-in `view=recent`. Omission
retains the existing Office activity response, without a migration or a new writer.
The read combines existing task, transition, session, Office and automation records,
and returns only event metadata and in-workspace task/session references. The route
uses the existing Office workspace authorization. It is not a cross-workspace audit
export, and does not return transcripts, prompts, or actor secrets.

Pages contain 20 records, ordered by descending event time and then event identity.
The opaque cursor carries the page boundary and original upper timestamp. Failure
returns an error, not an empty list. A workspace selection change or explicit refresh
restarts the read. Consumers use the same scoped endpoint per visible workspace.
