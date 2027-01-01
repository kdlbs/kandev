---
status: active
system: costs
created: 2026-09-24
owners:
  - kandev
---

# Built-in conversation usage requirements

## Overview

Users can inspect recorded tokens and cost in chat without a session-cost plugin or Office.
This capability extends the existing [task usage ledger](../../task-cost-ledger/spec.md).
The costs system owns accounting, provenance, aggregation, and its conversation display.
The [native Codex integration](../../agents/requirements/codex-app-server.md) supplies observations.

## Terms

- **Last response:** The latest attributable upstream model completion in a turn.
- **Turn usage:** Recorded work for that user turn, with direct and child work separated.
- **Session usage:** New work recorded for the Kandev session, excluding inherited fork history.
- **Calculated cost:** Tokens priced by a versioned rate catalogue, not an invoice amount.
- **Provider estimate:** A provider's explicitly estimated amount, with its own scope and currency.

## Requirements

### REQ-COSTS-CONVERSATION-USAGE-001: Attributed token measurements

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-001.1:** The system shall distinguish response, turn, session, and context-window usage. It shall never label last-response usage as whole-turn usage.
- **AC-COSTS-CONVERSATION-USAGE-001.2:** Repeated observations, resume replay, and inherited fork history shall not increase recorded usage twice.
- **AC-COSTS-CONVERSATION-USAGE-001.3:** Cached input and reasoning output shall appear as breakdowns when the provider includes them in input/output totals. Totals shall not count those tokens twice.
- **AC-COSTS-CONVERSATION-USAGE-001.4:** Missing, partial, estimated, pending, and measured-zero usage shall remain distinguishable after reload.
- **AC-COSTS-CONVERSATION-USAGE-001.5:** Child usage shall retain its own thread and turn identity. Late child usage shall update the originating work, never the currently active unrelated turn.

### REQ-COSTS-CONVERSATION-USAGE-002: Honest cost provenance

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-002.1:** Cost displays shall distinguish provider-reported monetary values, provider estimates, calculated list-price estimates, and unavailable prices.
- **AC-COSTS-CONVERSATION-USAGE-002.2:** A provider amount without established monetary units shall not appear as USD. Missing prices shall not appear as free usage.
- **AC-COSTS-CONVERSATION-USAGE-002.3:** A thread-level provider estimate shall not be divided into invented response or turn costs, or added to calculated usage totals.
- **AC-COSTS-CONVERSATION-USAGE-002.4:** Calculated costs shall retain the model and pricing snapshot used. Subscription usage estimates shall not claim to be extra invoice charges.

### REQ-COSTS-CONVERSATION-USAGE-003: Built-in chat display

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-003.1:** A turn's usage control shall show its tokens and cost, with separate last-response detail when available.
- **AC-COSTS-CONVERSATION-USAGE-003.2:** A session usage control shall show recorded totals without installing a plugin or enabling Office.
- **AC-COSTS-CONVERSATION-USAGE-003.3:** Desktop and phone users shall reach the same detail and provenance. Phone disclosure shall use a touch-accessible drawer with one scroll owner.
- **AC-COSTS-CONVERSATION-USAGE-003.4:** Delayed accounting and fetch errors shall appear as pending or unavailable states. They shall not block the agent or erase known values.
- **AC-COSTS-CONVERSATION-USAGE-003.5:** Available, pending or failed usage shall have one Usage control.
  In [standard phone task chat](../../ui/requirements/phone-composer-actions.md),
  the header menu shall show a labelled entry. Other active layouts shall
  keep the icon beside transcript navigation above the composer.
  An archived transcript shall retain the control in its read-only banner.
  Give the control a localized accessible name. The transcript footer
  shall not show a second Usage control.

### REQ-COSTS-CONVERSATION-USAGE-004: Compatible durable accounting

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-004.1:** Existing ledger rows, ACP totals, task totals, Office budgets, and plugin readers shall retain their established meaning.
- **AC-COSTS-CONVERSATION-USAGE-004.2:** Turn and response reads shall enforce task/session ownership. Unknown ownership shall never attach usage to another session.
- **AC-COSTS-CONVERSATION-USAGE-004.3:** Accounting shall preserve recorded work through restart, including interrupted turns. Incomplete recovery shall remain visible rather than invent missing measurements.

### REQ-COSTS-CONVERSATION-USAGE-005: Recoverable live usage

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-005.1:** For one verified provider counter, spend shall equal growth between truncated cumulative USD readings at 10,000 units per dollar, once across concurrent sessions, resume, replay and restart. An unchanged reading shall record measured zero. Missing readings, unsupported currency and context occupancy shall never imply measured spend or billed tokens. Incremental providers shall retain their existing interpretation.
- **AC-COSTS-CONVERSATION-USAGE-005.2:** Only proved fresh counters may start at zero. Unknown prior balances, ambiguous boundaries and unverified decreases shall leave explicit coverage gaps without assigning inherited work or charging a rebound twice. A verified replacement shall account independently.
- **AC-COSTS-CONVERSATION-USAGE-005.3:** Each native turn shall retain validated responses or one estimated delta with verified complete boundaries. Invalid observations shall not preclude recovery. Partial responses shall remain partial without padding. A late observation shall retain the original task, session, workflow step and run, turn, model and child attribution or leave a bounded, diagnosable gap.
- **AC-COSTS-CONVERSATION-USAGE-005.4:** Failure and retry shall preserve one accepted contribution across session, task, workflow and applicable Office budget totals. Accounting gaps shall be diagnosable without private payloads. An interrupted or duplicated delivery shall neither lose committed spend nor repeat a budget effect.
- **AC-COSTS-CONVERSATION-USAGE-005.5:** After reload on desktop and phone, live usage shall remain available independently of optional Session Cost and history. Enabling collection, importing and reconciling overlapping history shall preserve single-source Stats totals, partial pricing and existing retention choices.

### REQ-COSTS-CONVERSATION-USAGE-006: Historical reconciliation

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-006.1:** An authorized operator shall be able to compare bounded scopes of provider evidence, recorded work, dependent totals and available history without writes. Reports shall separate proved discrepancies from ambiguous, inaccessible or incomplete coverage and support continuation without a startup scan.
- **AC-COSTS-CONVERSATION-USAGE-006.2:** Only explicit application of reviewed, still verifiable corrections may change amounts or ownership. Repeating a repair shall have no additional effect. Recovery and reversal shall preserve original evidence, reconcile affected totals and respect erasure. Unprovable cases shall remain unchanged and reported.

### REQ-COSTS-CONVERSATION-USAGE-007: Interrupted turn accounting

**Intent:** A turn that fails, is interrupted or loses its final report keeps its measured usage or shows that usage is missing.

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-007.1:** When a turn ends without success and the provider reported usage before it ended, Kandev shall record that usage once for that turn. Duplicate and late reports shall not increase totals twice.
- **AC-COSTS-CONVERSATION-USAGE-007.2:** When a restored provider balance exceeds the recorded balance and exactly one ended turn in between has no recorded usage, Kandev shall record the difference as partial, provider-reported cost for that turn. It shall not charge the difference to the resumed turn or infer tokens.
- **AC-COSTS-CONVERSATION-USAGE-007.3:** When unrecorded spend cannot be assigned to one turn, Kandev shall leave amounts unassigned and record an explicit coverage gap.
- **AC-COSTS-CONVERSATION-USAGE-007.4:** Session and task totals with a coverage gap shall state that usage is missing, after reload and on desktop and phone. A gap shall never appear as measured zero.

### REQ-COSTS-CONVERSATION-USAGE-008: Account for ACP v2 spend once

#### Acceptance criteria

- **AC-COSTS-CONVERSATION-USAGE-008.1:** Normal, unsolicited, failed and cancelled turns shall publish available usage once. Context occupancy alone shall never produce billable tokens or spend.
- **AC-COSTS-CONVERSATION-USAGE-008.2:** Use the verified durable counter across resume even without replay cost. Replayed or inherited cost shall never be charged as new work. Duplicate terminal delivery, session replacement, resets and descendant reports shall never inflate the parent charge.
- **AC-COSTS-CONVERSATION-USAGE-008.3:** For overlapping work reported USD shall replace estimated spend, including reported zero. Retain measured tokens. Separate historical recovery shall not add overlapping live costs.
- **AC-COSTS-CONVERSATION-USAGE-008.4:** Desktop and phone shall distinguish reported, list-price estimate, partial and unavailable amounts after live delivery and reload. Unknown amounts shall never appear as free work.

## Out of scope

- Invoices, billing reconciliation, subscription purchase, and pricing claims for undocumented amounts.
- Inference of missing historical responses from aggregates or incomplete evidence.
- Replacement of third-party cost plugins or their independent features.
- Changes to permission approval actions or their desktop sizing.

## Implementation plans

- [Native Codex support](../../../plans/codex-app-server/plan.md)
- [Chat Usage control placement](../../../plans/conversation-usage-toolbar/plan.md)
- [Live usage recovery](../../../plans/live-usage-recovery/plan.md)
- [Interrupted turn usage](../../../plans/interrupted-turn-usage/plan.md)
