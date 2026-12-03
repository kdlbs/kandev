---
status: draft
system: ui
created: 2026-12-03
owners:
  - kandev
---

# Integrated Control Overview Requirements

## Overview

The integrated control screen (`REQ-UI-INTEGRATED-CONTROL-001` to `-004`) shows
counts per workspace but does not say, across workspaces, which task needs a
person, what every unarchived task is doing, or what happened in the last 24
hours. This adds those three answers from recorded state only, behind the
existing `features.integratedControl` flag and only while Office is enabled.

## Requirements

### REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001: Recorded summary, task board and 24-hour history

**Intent:** An operator sees, in one screen, what needs attention, what each task is doing, and what happened recently.

**User story:** As an operator running several workspaces, I want one ranked list of tasks and recent events, so that I can find stuck work without opening each workspace.

#### Acceptance criteria

- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.1:** The overview view shall show one state sentence and six figures summed over the readable workspaces from `dashboard?view=control` (running sessions, tasks in progress, tasks waiting for input, unconsumed queued messages, completed in 24 hours, step moves in 24 hours). A workspace whose read failed shall be left out of the sums and the sentence shall say the figures are partial.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.2:** The overview view shall list the items that need a person: a task whose primary session failed while the task is unfinished, a task that moved between steps at least 10 times within one hour, and a coordinator setup row when coordinators are on and no workspace has one. Each task appears once, under its most urgent kind.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.3:** The activity view shall list every unarchived task returned by `tasks?view=control` with its signal, step, recorded `wait_reason`, primary session and last change, ranked failed and repeating first, with filters by signal and by workflow stage. A workspace read that returned only its first page shall be stated.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.4:** `GET /api/v1/office/workspaces/:wsId/activity?view=control&window_hours=24` shall return the workspace's recorded task creations, step moves and completions, session starts and finishes, Office activity rows, and automation runs of the trailing 24 hours, newest first, at most 50 rows per source and 250 in total, with per-source coverage. A source that cannot be read shall be reported `unavailable`, not empty. Any other `window_hours` shall answer HTTP 400; without `view=control` the existing activity response shall be unchanged.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.5:** The history view shall merge the workspace histories newest first, fold a task's consecutive step moves into one row, hide routine idle Office runs until asked, and show per-source coverage.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.6:** Every read shall follow the page's existing refresh revision with no timer of its own, and a failed read shall keep the last values with their read time rather than show zeros.

## Out of scope

- Capacity, model, provider usage and limit panels; the Needs-you inbox view; per-workspace task lists.
- Any action that retries, releases or moves work.
