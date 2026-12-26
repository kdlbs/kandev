---
created: 2026-12-26
status: implemented
requirements:
  - REQ-DW-EVIDENCE-001
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
system_design:
  - ../../specs/disambiguate-waiting/system-design/background-evidence.md
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
legacy_specs: []
---

# Waiting activity and automatic completion

## Overview

Keep sidebar and composer consistent after an independent turn, and
distinguish normal idle settlement from a delivery failure. The two
orders can start independently. They share readiness code, so execute
serially in this workspace, activity first.

## Scope

Include provider precedence, fallback diagnostics and accessible details,
and the existing [workflow signal contract](../../specs/tasks/requirements/workflow-explicit-completion-signal.md).
Exclude new workflow authority, process termination, polling changes and
notification timing changes. Publication is deferred to the assigned PR step.

## Technical approach

Extend acpv2/updates.go and parked_projection.go with ordered evidence.
Reuse the session activity channel and BackgroundWorkChip. No migration.
In event_handlers_agent.go distinguish a proven native no-action turn before
the generic incomplete identity warning. Keep the delivery guard intact.

| Provider and transport | Evidence | Behavior and proof |
|---|---|---|
| Claude ACP v2 root | Current complete list | Empty veto or active viewer, replay fixture |
| Claude legacy or unknown coverage | Attested launch and live probe | Process details, scripted browser fixture |
| Other providers or disabled tracking | Existing capabilities only | Preserve current job UI and attestation rules, negative adapter case |

## ASCII UI preview

Waiting session, AC-DW-EVIDENCE-001.1 through .3

```text
Desktop sidebar     Fixed composer status            Open details
Before  (*) Task    [Continue working...]            -
Empty   ( ) Task    [Continue working...]            -
Active  (*) Task    [1 job] [Continue working...]    Job popover
Probe   (*) Task    [Process detected]               Process popover
                    [Continue working...]            Live process. Job details unavailable.

Phone session picker -> selected chat -> bottom drawer
Empty   ( ) Session    [Continue working...]
Active  (*) Session    [1 job]             -> Job details
Probe   (*) Session    [Process detected]  -> Process detected   [Close]
                       [Continue...]          Job details unavailable.
```

(*) means violet activity. ( ) means ordinary waiting. Before represents
the observed mismatch. Require one status entry above the input, with
no process controls. Labels and spacing are illustrative. Follow the
existing job viewer for touch targets, safe areas and scrolling within
the drawer. Keep send reachable with the keyboard open. Verify both
parked-background-work browser specs with narrow and translated labels.

## Tests

- .1 and .2 use TestBackgroundEvidence in acpv2/adapter_test.go and
  TestParkedEvidence in orchestrator/parked_projection_test.go.
- .3 uses TestProbeMatchDiagnostics in probe/probe_test.go and the
  process fallback case in background-work.test.tsx.
- Signal .6 uses TestNativeAsyncStepCompletionAdvancesOnce and a new
  TestNativeAsyncStepCompletionNoAction in native_async_step_completion_test.go.

## E2E tests

Run tests/task/parked-background-work.spec.ts (chromium) and
tests/task/mobile-parked-background-work.spec.ts (mobile-chrome) for .1-.3.
The matching session/claude-shell-identity specs cover the active and empty
provider states with a live fallback probe after terminal exit. Exercise .6 through the SQLite-backed handler and transition ledger.

## Work orders

- [x] [Activity](task-01-activity.md)
- [x] [Settlement](task-02-settlement.md)

## Decisions

The observed Analysis configuration has only an entry action. A finished
turn gives no authority to advance. Retain the existing workflow requirement.
Treat complete empty evidence as authoritative only for verified coverage.

## Verification results

Focused Go, 86 web tests, type checking, changed-file lint, locale checks and five desktop and emulated phone browser tests passed. The first adapter run lacked evidence and an unsigned automatic turn stayed running. Both regressions now pass. The process fixture initially retained a tracked job and now finishes that job before testing fallback. See both work orders for commands and private evidence. Browser tests use mock agents. Physical devices, virtual keyboard layouts and narrow translated layouts were not separately exercised.

## Risks

A partial list could hide work. A late live result could resurrect an
indicator. A misclassified terminal could consume a successor signal.
