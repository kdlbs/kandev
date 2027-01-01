---
created: 2026-12-18
status: implemented
requirements:
  - REQ-UI-CHANGES-ROOTS-001
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
legacy_specs: []
---

# Implementation plan for Changes by repository

## Overview

Deliver the [repository sections](../../specs/ui/requirements/changes-repository-sections.md)
in one pass through the shared timeline. Prove identity isolation before
connecting the grouped rows to existing actions.

## Scope

Keep single-root trees, organize local work and history by root and attach
PR links on desktop and phone. Exclude new Git operations, persisted settings,
provider requests and toolbar redesign.

## Technical approach

Follow the [design](../../specs/ui/system-design/changes-repository-sections.md).
Use changes-panel-data.tsx for matching, changes-panel-timeline-content.tsx
for composition and buildChangesTimelineRows in changes-timeline-model.ts
for the shared viewport. Reuse section actions and row renderers. A separate
panel per root would duplicate scroll, focus and selection state.

## ASCII UI preview

UI-01: Task > Changes, one root. AC-UI-CHANGES-ROOTS-001.1, local scenario.
Keep the toolbar fixed and scroll the nested file trees together. Hide empty groups.

```text
v Staged (1)                     Commit  Unstage all
  v apps/backend
      service.go                             +12 -5
v Unstaged (1)                            Stage all
  v docs
      plan.md                                 +8 -2
```

UI-02: Task > Changes, multiple roots. AC-UI-CHANGES-ROOTS-001.2 through
AC-UI-CHANGES-ROOTS-001.5, roots and recovery scenarios. Today commits
contain repository labels. Move ownership above all groups. Keep the current
root band visible within the single scroll region.

```text
Before                    Desktop
v Commits (32)            v kandev                 #5987 Merged
  v kandev (10) PR          v Staged (1)       Commit Unstage all
    ...                       v apps/backend
  v plugin (22) PR                service.go
                            v Unstaged (1)             Stage all
                              v docs
                                  plan.md
                            > Commits (10)
                          v session-cost               #22 Draft
                            v Commits (22)
                              fix: clarify usage

Phone / Changes
v kandev             #5987 Merged
  v Staged (1)       Commit [...]
    v apps/backend
        service.go
  v Unstaged (1)        Stage all
    v docs
        plan.md
  > Commits (10)
> session-cost          #22 Draft
```

Hierarchy and scope are required. Names, values and widths are illustrative.
Keep the mobile task Changes screen for deep navigation with safe-area
clearance. Overflow opens the shared bottom menu. Missing status leaves
the link alone. Without a verified match omit the link from that header.
A failed action keeps its section available for retry.

## Tests

In components/task/changes-timeline-model.test.ts add "keeps root rows
independent" for criteria 1, 3 and 4. In changes-panel-helpers.test.ts add
"retains matched PR identities" for criterion 2. Exercise criterion 5 in browser.

## E2E tests

Use chromium tests/git/changes-panel-section-order.spec.ts for local,
chromium tests/git/changes-panel-multi-repo-indent.spec.ts for roots and
recovery and mobile-chrome tests/task/mobile-changes-panel.spec.ts for
the corresponding touch paths. See the work order for exact commands.

## Work orders

- [x] [Task 01: Group Changes by repository](task-01-group-roots.md)

## Verification results

Verified repository routing, stage and commit isolation, history, and recovery on desktop and phone. All 295 initial Changes tests and 29 browser tests passed. The compact phone layout passed 297 Changes tests and 16 browser tests. The web build, type check, lint, and public documentation checks passed. Browser tests used local Git worktrees and simulated PR metadata.

PR follow-up verified 579 focused tests, the web build, type checking and lint. Browser checks passed for the six desktop and ten phone Changes journeys, primary checkout attachment, both mobile review layouts and mobile repository attachment. The chat goal test retains both reload checks and removes duplicate page navigation.

The shared PR selector assertion passed on desktop, phone and tablet with retries disabled. The assertion checks that each checkout contains its own copy of the shared file before opening Review.

A CI failure exposed a missing browser focus event during the session removal test. Both local and remote removal passed three consecutive runs with retries disabled after the test waited for chat readiness and sent focus on tab activation. No session behavior changed.

## Risks

Identical paths or missing repository IDs can misroute actions. Late history
and long labels can disrupt focus or obscure a second root.
