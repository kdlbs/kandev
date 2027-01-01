---
status: draft
system: costs
created: 2026-12-29
owners:
  - kandev
---

# Saved usage across task views

## Overview

Costs owns the saved measurements and their consistent presentation across the
Session Cost plugin, Conversation usage, Workflow usage and workspace reports.
This extends [workflow usage](workflow-step-usage.md),
[startup](usage-history-startup.md) and [collection](usage-history-import.md).
A live estimate is not a saved measurement until publication is confirmed.

## Requirements

### REQ-COSTS-USAGE-CONSISTENCY-001: Discoverable, consistent saved usage

**Intent:** Users can open the report directly and trust that newly saved usage
appears once, with honest coverage and attribution.

#### Acceptance criteria

- **AC-COSTS-USAGE-CONSISTENCY-001.1:** The task workbench plus menu shall offer Workflow usage without requiring usage data, a selected chat session or a plugin. Selecting it shall open or focus one task breakdown panel, including after closing it. Phones shall retain a visible Usage action and Full breakdown path with equivalent data, keyboard access, localized copy, 44px touch targets and no page horizontal overflow.
- **AC-COSTS-USAGE-CONSISTENCY-001.2:** New and upgraded installations in production, development, and E2E with no explicit false shall enable usage history after restart. A compatible Session Cost plugin shall enable ongoing collection when its setting is absent. Explicit configured, environment, saved installation, and plugin opt-outs shall remain effective; ambiguous stored false values shall remain off. No upgrade or hover shall initiate historical import of closed sessions.
- **AC-COSTS-USAGE-CONSISTENCY-001.3:** With both tracking settings enabled, opening or refreshing an eligible current session's cost shall persist newly discovered usage and eventually show the published amount in task usage views without page reload. Repeated unchanged requests, concurrent collection and restart shall not duplicate usage or replace newer usage with an older result. Background collection and final-session collection shall work without hovering. For a running session, background collection shall run at the configured interval (five minutes by default). A hover shall request collection when the saved result is older than the plugin freshness window (30 seconds). After either path publishes a change, open Conversation and Workflow usage views shall show it without closing, reopening or reloading them.
- **AC-COSTS-USAGE-CONSISTENCY-001.4:** For the same authorized scope, coverage and publication, saved conversation and task/workflow totals shall use the same selected usage as retained statistics. Native and plugin evidence for overlapping work shall contribute once per metric, even when the sources name the model or provider differently. A cost reported by the agent shall take precedence over a plugin estimate when the agent evidence covers the same usage; otherwise the more complete source shall supply the whole amount and shall be labelled as estimated or reported. An agent-reported zero shall not replace a positive amount from the plugin; zero shall be shown only when no source has a positive amount. The two amounts shall never be added for the same work. Step values plus Unattributed shall equal the task total. Only evidence-backed step ownership shall assign a contribution; unknown ownership shall remain Unattributed, never distributed by duration or assigned to the hovered step.
- **AC-COSTS-USAGE-CONSISTENCY-001.5:** Missing measurements shall display Unavailable, known zero shall display zero, and incomplete known totals shall be labelled partial. Saving, waiting for publication, published, tracking off and failed/retry states shall remain distinguishable. A failed refresh shall retain authorized known values; switching task/session, losing access or erasure shall remove obsolete values. Phones shall provide the same states through touch actions.
- **AC-COSTS-USAGE-CONSISTENCY-001.6:** With either tracking setting off, hover shall not save or start retained collection; an eligible live estimate shall be labelled not saved. History off shall preserve native accounting and workflow access with explicitly native-only coverage. Unsupported hosts, missing transcripts and ambiguous or revoked ownership shall fail visibly without broad source scans or writes to another task or workspace.
- **AC-COSTS-USAGE-CONSISTENCY-001.7:** Saved plugin usage whose recorded time falls inside recorded turns of one workflow step shall appear in that step, and in that visit when it is known. A session that crosses steps shall be split by this evidence, and a later step change shall not move usage already matched to an earlier step. Usage without a time, outside recorded turns, or combined across steps shall remain Unattributed. Attribution shall not change any total.
- **AC-COSTS-USAGE-CONSISTENCY-001.8:** Background and hover collection shall read usage content only for the requested session or sessions whose source changed. The size of other sessions, other agents or total history shall not increase the content read. A pass with no changed source shall parse no transcript and create no publication. Publishing shall cost work in proportion to the changed sessions, not to all saved usage. An agent without a session-scoped reader shall not be scanned in the background or on hover; it shall show that saved usage needs explicit import. Repeated background reads of one very large active transcript shall use at most 5 percent of elapsed time, and a delayed save shall remain visible as pending.
- **AC-COSTS-USAGE-CONSISTENCY-001.9:** When the agent reported both tokens and cost for every finished turn of a session, Session Cost shall show those amounts, labelled as reported by the agent, and shall not read the transcript or start Tokscale. This applies to hover, manual refresh, background and final collection, with history on or off. During a later turn it shall keep the amount through the last finished turn and update when the turn ends. A zero token count or zero cost shall not count as reported for this rule. If any finished turn lacks positive tokens or positive reported cost, transcript collection shall remain available for that session.

## Out of scope

Billing, Office budget changes, repairing native ledger evidence, automatic
historical import, new remote transcript readers, plugin installation without
user action, release and changes to real user installations.

## Implementation plans

- [Workflow usage consistency](../../../plans/workflow-usage-consistency/plan.md)
