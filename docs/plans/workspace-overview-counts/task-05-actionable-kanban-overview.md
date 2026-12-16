---
id: "05-actionable-kanban-overview"
title: "Actionable Kanban overview"
status: done
wave: 5
depends_on:
  - "04-default-kanban-overview"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.7
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.8
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.9
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Actionable Kanban overview

Status: done

Depends on [Task 04](task-04-default-kanban-overview.md). Delivers
AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.7 through .9.

1. Lead with **Needs your attention**. Combine the existing bounded waiting-task
   lists for eligible boards. Show each task title, board, recorded reason and
   link to the original task. Keep the existing way to reach additional tasks
   when a board has more matches than its preview can display.
2. Follow with an expandable running-task summary. Reuse the navigation count
   snapshot for eligible boards. Load the matching task titles and links on
   expansion, using the same task visibility and running-session rules.
3. Collapse idle boards by default. Keep the existing Office-enabled activity
   feed below attention and running work. Localize the headings, plural forms,
   empty states and unavailable states in all supported locales.

## Verification

- Seed a blocked task with zero input waits, a task awaiting approval on a
  second board, and an idle board. Check that the first section shows both
  tasks with their own board and reason, and opens their original URLs.
- Give one task two running sessions and another only a running secondary
  session. The summary and expanded list must agree on two distinct tasks.
- Verify zero attention with running work, all boards idle, and one failed
  board read. Only a complete successful read can report that nothing needs
  attention. Retry must restore the missing board's results.
- Capture the busy and quiet views on desktop and phone in an isolated
  instance. Check keyboard and touch expansion, original task navigation,
  and that changing organizations clears prior results.

## Results

- Needs your attention lists each board's waiting preview with task title, board, recorded reason, and original task link, keeping the existing bounded per-board reads and more link. Idle board rows start collapsed. A single quiet-state message appears only after every eligible board read succeeds with no matching tasks; incomplete reads keep available tasks and expose Retry.
- Running follows attention using the shared running-task snapshot intersected with eligible Kanban boards. The summary reports distinct task and board counts; expansion loads matching task links with bounded concurrency, canonical task destinations, board identity, and cancellation on scope changes.
- The existing Office recent activity feed follows attention and running and its selector lists only eligible Kanban boards. All new headings, plural forms, empty states, partial states, and unavailable states are localized in every shipped locale.
- Desktop and phone browser scenarios cover blocked tasks without input waits, approval-stage tasks on a second board, idle-board collapse, two and secondary running sessions, running expansion by keyboard and touch, original task navigation, partial recovery, and quiet states with running work. Captures: `qa-evidence/kanban-overview/desktop-busy.png`, `desktop-quiet.png`, `phone-busy.png`, `phone-quiet.png`, and `phone-partial.png`.
- Verification: the same focused backend, web unit, lint, typecheck, i18n, documentation, and managed desktop/mobile browser runs recorded in Task 04 passed after the final changes. Unit coverage also verifies bounded running-detail concurrency, cancellation and clearing on scope changes, quiet/partial state distinctions, and the running snapshot summary. Desktop and phone captures were inspected for hierarchy, touch sizing, overflow, and recovery states.
- Follow-up review found that an open overview deferred off-board updates and its expanded list retained outdated task links. The shared running-count reader now observes the overview while open. The final desktop and phone scenarios archive tasks on two boards while expanded and verify the counts and task links update without refreshing. Five focused web suites passed (65 tests).
