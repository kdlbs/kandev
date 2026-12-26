---
created: 2026-12-05
status: done
requirements:
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-001
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-005
system_design:
  - ../../specs/tasks/system-design/cross-workspace-task-transfer.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-repository-bindings.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-web-recovery.md
legacy_specs: []
---

# Fix plan: Repository-safe workspace transfers

## Overview

[Issue #5729](https://github.com/kdlbs/kandev/issues/5729): the task moved,
but repository associations still named the source workspace's registrations.
The existing `applyTaskTransfer` preservation census compares stable row IDs,
not the workspace ownership of the repository IDs they reference. A temporary
SQLite probe reproduced that defect through the real repository Web transaction:
placement changed, but both task links, the session registration and the
worktree slot still resolved to source. The probe did not reproduce the
reporter's exact runtime or test a credential lease; it was removed.

## Scope

- Rebind the complete operational repository reference set atomically using
  verified destination registrations. Preserve the task, branch, checkout and
  conversation without recreating anything.
- Refuse rather than coordinate around live or unproved work. The accepted
  shapes are unmaterialized attachments and existing local storage already valid
  under destination ownership rules. A managed or source-marked root is not
  eligible. This may block the reported task shape instead of moving it; it
  prevents the inconsistent move without claiming to repair prior moves.
- Keep repository-free moves, normal task launches, queue and first-turn
  behavior, workflow/session/primary rules, and ordinary setup/Git semantics.
  No filesystem handoff, provider-dispatch settlement, new process containment,
  maintenance CLI, Office parks, reset/recovery UI or historical repair.

## Technical approach

1. Resolve a unique destination mapping with shared identity rules and a closed
   operational reference catalog. Fold the remap into the existing authorized
   Web/MCP transfer transaction. Receipts, audit, replay, and stable identities
   stay intact.
2. Prove quiescence and in-place reuse before enabling repository-backed moves.
   Fence source-snapshot writers even when they insert a new key. Use existing
   task/environment admissions and broker authorization. If a candidate cannot
   be guarded without adding a lifecycle protocol, exclude that candidate.
3. Surface the existing transfer outcomes in the desktop dialog and phone
   drawer. Keep the current result check and original operation identity.

## ASCII UI preview

**UI-01: Existing workspace-move form, repository work still active**

```text
Desktop dialog                 Phone inset drawer (task menu)
+--------------------------+   +--------------------------+
| Existing destination    |   | Existing destination    | scroll body
| Stop sessions and wait   |   | Stop sessions and wait   |
| for pending work.        |   | for pending work.        |
| Existing action footer   |   +--------------------------+
+--------------------------+   | Existing action footer   | fixed, safe area
                               +--------------------------+
```

Illustrative localized alert. The existing destination controls, dismissal,
focus and operation-specific footer actions stay in place. The existing move
drawer is the phone exemplar: visible task actions, one scrolling body, and
no desktop geometry changes. Covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.2/.3.

## Tests

- AC-001.7/.9: paired SQLite/PostgreSQL transfer fixtures compare source and
  destination placement and every live binding, including ledger and supported
  provider observations. Cover both commit and unchanged-source refusal.
- AC-001.8: deterministic two-order races with attachment, worktree registration,
  passive/launch admission, and watch/delivery writes. Test normal destination
  resume and current-owner broker validation separately from browser fixtures.
- AC-005.2/.3: human HTTP classification, MCP redaction, receipt replay, and
  exact-key recovery; existing desktop and mobile-kanban Playwright move tests.
  Use the suite names and commands in each work order.

## Work orders

- [x] [01: Resolve and atomically remap repository bindings](task-01-repository-transfer-guard.md)
- [x] [02: Prove quiescence and fence stale source writers](task-02-repository-write-fence.md), after 01
- [x] [03: Explain safe transfer refusals](task-03-repository-rejection-ui.md), after 02

Do not ship acceptance of repository-backed transfers before 01 and 02 are
integrated. The repository-side atomic remap is not, alone, proof of safety.

## Review boundary

The previous design and its [100-round review log](https://github.com/Fclem/kandev/blob/6458653694aa4212a01636024b9e7a798c20d757/docs/plans/repository-safe-workspace-transfer/plan.md#opus-design-review)
remain in Git history. That design did not achieve three consecutive clean
rounds. It is not the active implementation plan.

Review the focused design against its exact committed revision. An in-scope
finding must show which transfer invariant the draft violates, where that can
happen, and how to verify the smallest correction. Clarify or enforce the
existing contract; do not broaden or narrow supported behavior, add a new
coordination subsystem, or fix independent bugs without separate approval.
If an in-scope guarantee needs an out-of-scope change, report the blocker and
stop rather than silently relaxing the guarantee. Stop after two consecutive
reviews of the same revision without an actionable in-scope high or medium
finding. A design review does not certify implementation or runtime behavior.

Focused round 1 reviewed `87df696a3e`: three medium findings and one low.
Clarify retry on stale proof and remap non-active worktree slots; remove an
unsupported diagnostics promise and include delivery race coverage. No scope
change.

Focused round 2 reviewed `3e052db566`: one medium finding and one low.
Verify retained branch backing even for deleted slots, and prove that an
admission invalidating preflight leaves the original move retryable.

Focused round 3 reviewed `af5603e14b`: one medium finding. Verify recorded
slot backing even when there is no remaining branch ref or recovery head.

Focused round 4 reviewed `7f9b3cadd6`: one medium finding. Legacy slots
with blank backing columns still need verified source-registration backing.

## Verification results

The historical SQLite probe established the defect. All three work orders are
implemented. Store and service behavior is verified on SQLite and PostgreSQL,
and the form in desktop and phone browsers. Each work order records its commands,
results and limits. The reviewed scope of 01 is unchanged, but 02 and 03 have not
had an independent review.
