---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-001
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-002
system_design:
  - ../../specs/tasks/system-design/workflow-step-profile-pinning.md
legacy_specs: []
---

# Implementation Plan: Pin workflow profiles and choose a step's agent

## Overview

Tasks keep the workflow agents they started with. When moving a task, a user can
choose a different agent for the destination step on that task. Later steps that
continue the step's session follow the choice.

## Intent and decisions

The user changed the Implement agent in Settings while a task was in progress. A
later step then created a session instead of reusing Implement's. The user
settled these points:

| Question | Decision |
| --- | --- |
| What to pin | Step profiles and the workflow default profile only |
| When to pin | At the first agent start; backlog tasks stay live |
| Tasks started before the upgrade | Stay live |
| Where to offer the picker | Steps with their own agent or the workflow default |
| How long a choice lasts | It stays with the task |

The remaining technical choices are in the
[design](../../specs/tasks/system-design/workflow-step-profile-pinning.md) and
[ADR](../../decisions/2026-12-28-task-workflow-profile-pinning.md).

## Scope

In scope: the pinned task record, one routing order, the move and preview field,
the picker in every move options form on desktop and touch, all shipped locales, and public docs.

Out of scope: every exclusion in the
[requirements](../../specs/tasks/requirements/workflow-step-profile-pinning.md#out-of-scope).
No feature flag is planned.

## Technical approach

1. Add the pinned record and durable eligibility, classify existing tasks once,
   and capture the record at admitted starts. Route all profile
   resolution through it. This alone fixes the reported failure.
2. Add the optional move field, save it with the move, and project it in preview.
3. Add the picker to the shared move fields, simplify those fields and the
   outcome line, then verify both outcomes
   in the browser.

## ASCII UI preview

The user approved this simplified layout from rendered mockups. Field order, the
Workflow default item, the outcome line, collapsed More options, and hidden
details are required. Spacing is illustrative.

### UI-01: Desktop step disclosure, expanded

Entry: hover, focus, or activate a step in the task stepper, then open options.
State: the workflow uses 6 Luna for Implement and the user picked Haiku.

Current:

```text
o Implement                    [Move here] [^]
  New session - 6 Luna (planned)
  (session, profile, model, and dispatch details)
  [ ] Clear the agent context before entering
  [ ] Skip the step prompt
  One-time instructions
  +------------------------------------------+
  |                                          |
  +------------------------------------------+
```

Proposed:

```text
o Implement                    [Move here] [^]
  Starts a new session (i)
  Agent
  +------------------------------------------+
  | Haiku                                  v |
  +------------------------------------------+
  Only for this task
  Instructions (optional)
  +------------------------------------------+
  |                                          |
  +------------------------------------------+
  > More options

Agent list:                 Collapsed step:
  Workflow default (6 Luna)   o Implement  [Move here] [v]
  Haiku                  *      Starts a new session - 6 Luna
  Opus
```

AC-TASKS-WORKFLOW-PROFILE-PINNING-002.1, .6, .8, .10, .12, .13, .14.

### UI-02: Desktop step that continues another session

```text
o Open PR                      [Move here] [^]
  Continues Implement's session - 6 Luna (i)
  Instructions (optional)
  +------------------------------------------+
  |                                          |
  +------------------------------------------+
  > More options
```

AC-TASKS-WORKFLOW-PROFILE-PINNING-002.2, .4, and .13.

### UI-03: Phone move options drawer

Entry: long-press the next-step control, or choose Move with options from a
task's actions. Phones have no step disclosure. The drawer body is the only
vertical scroll owner. Controls have at least 44px targets.

```text
                    ----
              Move to Implement
   Agent
   +--------------------------------------+
   | Haiku                              v |
   +--------------------------------------+
   Only for this task
   Instructions (optional)
   +--------------------------------------+
   |                                      |
   +--------------------------------------+
   > More options
          Starts a new session (i)
   [                Move                  ]
```

AC-TASKS-WORKFLOW-PROFILE-PINNING-002.10, .12, .13, and .15.

### UI-04: More options and unavailable agent

```text
  Agent
  +------------------------------------------+
  | Haiku                                  v |
  +------------------------------------------+
  ! Haiku can't run on this task. Pick another agent.
  ...
  v More options
    [ ] Clear the agent context before entering
    [ ] Skip the step prompt                (i)
```

The surface stays open, the task stays on its step, and the selection remains.
AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7, .12, and .14.

## Tests

- Repository tests cover the capture guard, concurrent capture, recapture,
  protected columns, and migration replay on SQLite and PostgreSQL.
- Orchestrator tests cover the routing order through real start and move paths.
- Service and handler tests cover choice validation, atomic saving, clearing,
  concurrent settings changes, and older-reader compatibility.
- Web unit tests cover the omitted, selected, and cleared request states.
- Browser tests cover the reported failure and the picker on desktop and phone.

Work order 03 owns the shared browser journeys. CI owns broad lint, race, type,
and compatibility suites.

## Work orders

- [x] [Task 01: Pin workflow profiles and route from the pin](task-01-pin-profiles.md) (done)
- [x] [Task 02: Save a step choice with a move](task-02-step-choice.md) (done)
- [x] [Task 03: Choose the agent in move options](task-03-stepper-picker.md) (done)

Execution is sequential: 01, 02, 03. No delegation is authorized.

## Verification results

Implemented and verified locally on HEAD `1cb520908f23b6ec63493dcc0136c6d24c5adae9` plus uncommitted changes. Targeted Go checks passed on SQLite and a local PostgreSQL test server, including `sqlguard` and race-enabled store conformance; frontend Vitest, localization, typecheck, lint, formatting, docs/spec validation, and desktop/mobile Playwright journeys passed. Evidence and UI review captures are retained under `~/.cache/kdev-control/runs/wsp-pinning-20261228/`; broad CI, review and publication remain deferred to their owning phases.

## Risks

- A missed start path would leave a task unpinned. Task 01 inventories every
  caller that can perform a first launch.
- A direct read of `step.AgentProfileID` would bypass pinning. Task 01 audits
  the orchestrator and the task DTO projections.
- Full-row task writes can erase durable routing data. Pin and choice writes use
  dedicated statements and the locked row.
- Some deleted history cannot prove whether an existing task started. The
  upgrade keeps ambiguous tasks live; the design names one undetectable case.
- A settings edit can race a move with a choice. Task 02 compares the validated
  inputs under lock.
- The simplified outcome line and fields change shipped text and layout. Existing
  move-option and preview browser tests need matching updates, and warnings must
  stay visible.
- The portaled picker can close the hover disclosure. Task 03 tests real pointer
  movement into the list.
- A pinned task no longer picks up a settings repair for a broken profile. The
  user must re-enter the step with a choice. Public docs must explain this.

## Documentation impact

Task 03 updates `docs/public/tasks-and-workflows.md`: when profiles are pinned,
which edits still apply, the step choice, and recovery from a broken profile.
