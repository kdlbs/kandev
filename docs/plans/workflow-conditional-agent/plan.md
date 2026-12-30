---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-003
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-004
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-005
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Conditional workflow step agent

## Overview

A workflow step can pick its agent from the agent that started the task, so one
workflow supports adversarial review in both directions. Routing comes first
because every other part depends on its contract. Copy support and the editor
then build on it.

## Scope

### In scope

- Family-based agent rules on a step, with the existing selector as fallback.
- Consistent routing, move preview, recovery, and visible failure.
- Profile eligibility before entry, including session reuse.
- Desktop and phone editing, export, import, sync, clone, and transfer.
- A step panel that lists customized settings and offers the rest in one menu.
- Step cards that show agents, settings, and moves.
- Continuing the conversation of any earlier step that starts its own.
- Public documentation.

### Out of scope

- Matching exact profiles, models, or the previous step's agent.
- Rule-aware previews in the task creation dialog.
- Per-rule profile pickers during import.
- Publication is deferred to the assigned PR step.

## Decisions

- **User:** Rules match the agent family.
- **User:** Without a match, the step uses its normal agent.
- **User:** The initial agent is the first agent that ran, not the first session
  that was created.
- **User (2026-12-29):** Step cards use variation A, step settings use
  variation B, and the note about other agents uses the plain variation B. This
  replaces the collapsed groups from Task 04. AC 004.2 to 004.4 changed, and
  REQ 005 was added. The `customized-settings` and `step-summary-journey`
  scenarios keep their IDs with the new expectations.
- **User (2026-12-29):** The step name is edited by selecting it, and the start
  step control sits in the header.
- **User (2026-12-29):** A later step can continue the conversation of an earlier
  step whose agent is not fixed.
- **Design assumption:** A matching rule beats a task's workflow agent replacement.
- **Design assumption:** The task's first step ignores rules.
- **Design assumption:** Tasks started before the upgrade ignore rules, because
  their first step cannot be identified reliably.
- **Design assumption:** A disabled rule profile blocks new sessions but not reuse
  of an existing session, following the profile disable contract.

## Technical approach

- **Contract:** `select_agent_profile` in `on_enter`, parsed in
  `workflow/models`. No schema migration.
- **Initial agent:** A write-once `workflow_initial_agent` metadata value,
  recorded when a workflow session first enters `RUNNING`. Transfer remaps only
  the step.
- **Eligibility:** One check for rule-selected profiles, before session changes.
- **Routing:** One orchestrator helper feeding `resolveStepAgentProfileForTask`,
  `resolveTaskAgentProfile`, and `previewStepAgentProfile`.
- **Portability:** Export version 5 and the review-profile conversion pattern.
- **Editor:** A new rule-row component under `WorkflowStepAgentProfileSelector`.

This is the simplest sufficient approach. It reuses the family matching,
snapshot, event storage, and session switching that already exist.

## ASCII UI preview

### UI-01: Step editor with rules, desktop

Entry point: Settings, workflow, select a step.

```text
Review Plan                                                   [edit]
--------------------------------------------------------------------
Start [automatically v] with [Codex - 6.3 Astra Medium v] (i)
   If the task started with [Codex  v] use [Claude - Opus v]     [x]
   If the task started with [Claude v] use [Codex - 6.3 ... v]   [x]
   + Add agent rule  (i)

Instructions
[ ... ]
When [the turn ends v] move to [Do nothing (wait for user) v]
+ Add rule
```

Without rules, only `+ Add agent rule` is added below the existing sentence.
The help text defines the initial agent and says when the normal agent applies.

### UI-02: Step editor with rules, phone

```text
Start
[automatically            v]
with
[Codex - 6.3 Astra Medium v]

If the task started with
[Codex                 v] [x]
use
[Claude - Opus            v]

[+ Add agent rule          ]
```

The settings page is the only scroll owner. The profile picker opens the
existing phone sheet. Targets are at least 44 pixels.

### UI-03: Conflict and unavailable states

```text
with [Initial agent session v]
   Agent rules are off because this step continues another session.

If the task started with [Codex v] use [! Profile unavailable v] [x]
```

### UI-04: Import warning

```text
! Review Plan: no matching profile for tasks started with Codex.
  This rule will not be imported.
```

### UI-05: Workflow overview, desktop

```text
+--------------+  turn ends  +--------------+   manual   +--------------+
| o In Progress|------------>| o Review     |- - - - - ->| o Done       |
| Start        |             | 2 agent rules|            | No agent     |
| Default agent|             | , automatic  |            | completes the|
+--------------+             +--------------+            | task         |
       ^                            |                    +--------------+
       +------- message sent -------+
```

### UI-06: Step settings, desktop and phone

```text
o Review                                   [ ] Start step   [...]
Start [automatically v] with [Claude - Opus v] (i)
+----------------------------------------------------------------+
| Agent overrides on this step                        Edit >  [x] |
|   Claude     Opus 5 / High                                     |
+----------------------------------------------------------------+
Move the task
When [the turn ends v]      move to [next step v]
When [a message is sent v]  move to [Write v]         [x]
+ Add move

Step settings
Plan mode                    [x] Turn off when the task leaves  [x]
Task limit                                               [ 3 ]  [x]
+ Add option
```

### UI-07: Agent picker

```text
[ Search steps and agents                 ]
Continue a conversation
  In Progress   (Previous step)
  First conversation
Use an agent
  Default agent
  Claude - Opus
------------------------------------------
When entering: ...   When leaving: ...    >
```

### UI-08: Workflow overview, phone

```text
| o In Progress  (Start)      :: |
| Default agent, automatic       |
  v turn ends
| o Review                    :: |
| 2 agent rules, automatic       |
| <- message sent: In Progress   |
[ + Add step                     ]
```

UI-05 to UI-08 map to AC 004.1 to 004.5, 005.1 to 005.5, and profile-session
AC 001.8 and 002.2.

Required: rules sit directly below the agent sentence, the selector stays the
fallback, and each rule reads as one sentence. Wording and spacing are
illustrative. Previews map to AC 002.1 to 002.5.
UI-04 maps to AC 003.3 and has the same composition on phones.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1 to 001.9 | `orchestrator/workflow_agent_rules_test.go` |
| 001.2, 001.3 recording | `task/repository/sqlite/workflow_initial_agent_test.go` (SQLite and PostgreSQL) |
| 001.8 across workflows | `orchestrator/workflow_agent_rules_cross_workflow_test.go` |
| 001.2 on completing steps | `orchestrator/workflow_completing_step_session_test.go` |
| 001.4 after transfer | `task_transfer_lane_policy_test.go` and `workflow_agent_rules_test.go` |
| 002.1 to 002.3, 002.5 | `workflow-step-agent-rules.test.tsx` |
| 002.4 | `workflow/models/agent_rules_test.go` and `workflow-step-agent-rules.test.tsx` |
| 001.11 | `mcp/handlers/step_complete_agent_rules_test.go` |
| 004.1 to 004.3 | `workflow-step-options-section.test.tsx` |
| 004.4, 005.1, 005.2 | `workflow-step-cards.test.tsx` and `workflow-step-flow.test.ts` |
| 005.3 to 005.5 | `workflow-pipeline-editor.test.tsx` and `workflow-step-rules.test.ts` |
| Profile sessions 002.2, 002.10 | `orchestrator/workflow_session_target_default_agent_test.go`, `workflow/controller/session_target_test.go`, `workflow/models/export_test.go` |
| 003.1 | `backendapp/workspace_clone_test.go` and `task_transfer_lane_policy_test.go` |
| 003.2 | `workflow/models/export_agent_rules_test.go` |
| 003.3, 003.4 | `workflow/service/agent_rules_portability_test.go` |

## E2E tests

| Flow | Criteria | File and project |
| --- | --- | --- |
| Save a rule, start, preview, review with the rule agent, remove the rule | 001.1, 001.2, 001.4, 001.8, 002.1, 002.5 | `workflow-conditional-agent.spec.ts`, `chromium` |
| Same journey by touch, with target sizes and overflow checks | same | `mobile-workflow-conditional-agent.spec.ts`, `mobile-chrome` |
| Open without running, then review; move to another workflow | 001.3, 001.8 | `workflow-conditional-agent-initial.spec.ts`, `chromium` |
| Read customized settings and edit overrides | 004.1, 004.2, 004.5 | both conditional-agent specs, `chromium` and `mobile-chrome` |
| Add, search, edit and remove options | 004.2, 004.3 | `workflow-settings.spec.ts`, `chromium`; `mobile-workflow-task-completion.spec.ts` and `mobile-workflow-cancel-completion.spec.ts`, `mobile-chrome` |
| Read moves on the cards, select a step, set the start step | 004.4, 005.1 to 005.4 | `workflow-settings.spec.ts` and `mobile-workflow-settings.spec.ts` |

## Work orders

- [x] [Task 01: Route steps by the initial agent](task-01-route-by-initial-agent.md)
- [x] [Task 02: Preserve rules in copied workflows](task-02-preserve-rules-in-copies.md)
- [x] [Task 03: Edit agent rules and prove adversarial review](task-03-edit-agent-rules.md)
- [x] [Task 04: Record the agent that ran and show customized settings](task-04-initial-run-and-step-summary.md)
- [x] [Task 05: Combine rules with step choices and pinned profiles](task-05-choices-and-pinned-rules.md)
- [x] [Task 06: Fix first-step completion and Dynamic recording, and widen conversation sources](task-06-completion-and-conversation-sources.md)
- [x] [Task 07: Redesign the workflow step editor](task-07-step-editor-redesign.md)

## Verification results

The first three orders passed on the working tree over `1344827998`. Each order
records the input digest, observed behavior and local evidence for the checks
in its Verification section. Logs and captures live under
`~/.cache/kdev-control/runs/conditional/`.

- Focused Go checks passed together, including workflow switch, asynchronous
  launch failure, ownership and effective profile tests. SQL guard and the
  store conformance race suite passed.
- The initial tests exposed missing validation and routing (`red`), missing
  portable descriptors and step remapping (`copy-red`), and absent import
  warnings (`web-red2`). Follow-up checks caught an incomplete transfer fixture,
  legacy snapshot handling, the step ownership count and an existing session
  rejected for a disabled profile (`reuse-red`). A partially populated snapshot
  initially matched without a launch step (`unknown-red`). Both routing and
  preview now require that step. The final runs cover the fixes.
- Web lint, 32 Vitest cases, type checking and localization checks passed.
  Public documentation validation and its test suite passed.
- Both browser projects passed the editor journey and warning scenario.
  The host runs used a private temporary directory and a stable build after
  disk and build-input checks stopped earlier attempts. The journeys use
  mock profiles, API move previews and stored session assertions. Phone
  coverage used mobile Chrome emulation. Live providers, physical devices
  and hosted CI were outside these local runs.
- Review then found that a session opened without running decided the reviewer,
  and that a move to another workflow skipped rules in its preview and checks.
  Task 04 fixes both and adds PostgreSQL coverage for the recording.
- The final run for all four orders passed. It covered the focused Go suites,
  with the repository tests also on PostgreSQL, 267 web tests, SQL guard and
  the store conformance race suite. Browser runs covered both conditional
  agent projects, the opened-but-not-run and cross-workflow moves, and the
  existing workflow settings journeys. Logs and captures live under
  `~/.cache/kdev-control/runs/conditional-review/work/final/`.
- After rebasing onto step profile pinning (#6396), Task 05 combined the two
  routing orders and every order was rechecked. The full orchestrator and task
  repository suites, the workflow packages, SQL guard, store conformance, 3,643
  web tests and the browser journeys passed. Logs live in the sibling `rebase/`
  directory.
- The full run exposed a missing exemption for `select_agent_profile` in the
  engine's compiled-action test, now added.
- Fifteen directory, repository and usage-history tests fail on this host, also on
  an unmodified `main`. `create-task-workflow-agent-overrides.spec.ts` still
  expects a model name that #6396 moved behind the details control.
- Rebased again before publication. `main` had fixed that browser spec, and the
  directory and usage-history failures traced to `TMPDIR` and feature variables on
  this host. Three git-server web tests need the Docker socket, which this host
  does not grant.
- Tasks 06 and 07 were checked together after another rebase. The orchestrator,
  workflow and MCP suites passed, the repository tests also ran on PostgreSQL,
  and 3,533 focused web tests passed. The desktop and phone browser specs for
  the editor, the picker and the conditional agent journeys passed.
- Those runs found defects that are now fixed: the add-move menu opened off
  screen, the option search kept its old text, saving rejected a default-agent
  source, and the instructions editor moved the controls below it while loading.
  That movement made a phone tap miss twice before the editor reserved its height.
- One desktop settings page exceeded its load limit on the busy host and passed
  on a rerun. Logs and captures live in the sibling `pr3/` directory.

## Risks

- A missed profile reader could start or select the wrong reviewer. Task 01
  checks all readers against one scenario.
- Task 01 changes a central resolver signature. Its focused tests include the
  existing profile, target, and preview suites.
- Existing preflight does not check profiles. A missed path could reuse a deleted
  profile's session, so Task 01 covers current, parked, and new recipients.
- Rules have no effect on tasks already in progress at upgrade. Public
  documentation must say so.
