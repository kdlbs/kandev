---
status: implemented
created: 2026-12-14
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# One-Off Step Setting Overrides on Advance

## Overview

This plan extends the existing move `entry_options` with an agent profile,
model, agent options, session mode, plan mode, and auto-start. The fields are
applied through the existing `OverlayStep` copy and the existing
session-configuration seams. They are accepted from human surfaces only.
The architecture decision is recorded in
[2026-12-14-workflow-move-session-overrides](../../decisions/2026-12-14-workflow-move-session-overrides.md).

Delivery is layered. Each wave leaves a working product:

1. The backend contract and overlay: profile, mode, plan mode, and auto-start.
   HTTP and WebSocket accept the fields, and MCP rejects them.
2. The backend model and agent-option application, plus the preview
   prediction.
3. The frontend Step settings section in the shared move options form.
4. Desktop and mobile E2E tests, public docs, and spec promotion.

No schema, migration, endpoint, or event change is needed.

## Work orders

- [x] [Task 01: Entry options contract, overlay, and profile precedence](task-01-entry-options-contract-and-overlay.md)
- [x] [Task 02: Model and agent option application, and preview prediction](task-02-model-config-application-and-preview.md)
- [x] [Task 03: Step settings section in the shared move options form](task-03-step-settings-form.md)
- [x] [Task 04: E2E coverage, public docs, and spec promotion](task-04-e2e-docs-and-promotion.md)
- [x] [Task 05: Predicted defaults, set as original, deferred starts, and sessionless preflight](task-05-defaults-original-and-deferred.md)
- [x] [Task 06: Drop set as original and keep On/Off defaults current](task-06-drop-set-as-original.md)
- [x] [Task 07: Mark changed step settings and offer resets](task-07-changed-markers-and-resets.md)
- [x] [Task 08: Fix the review findings in moves, deferred starts, and the form](task-08-review-remediation.md)
- [x] [Task 09: Step settings in Move menus, and no predicted turn for an empty entry](task-09-move-menus-and-empty-entry.md)
- [x] [Task 10: Fix the PR review findings in validation, deferred starts, the preview, and the form](task-10-pr-review-findings.md)
- [x] [Task 11: Build move session settings on per-conversation starting and user settings](task-11-per-conversation-settings-integration.md)

Each work order runs in its own wave and depends on the one before it. Work orders 02 and 03 could overlap only
after 01's contract lands. The frontend needs 02's preview source value, so
running them in sequence is simpler.

## ASCII UI preview

### UI-01: Stepper target options, desktop, Step settings expanded

Entry point: hover or focus a reachable step in the workflow stepper. The
existing anchored options surface opens. The **Step settings** section is
collapsed by default. The drawing below shows it expanded.

```text
+------------------------------------------------------+
| Move to: Implement                       [Move here] |
|------------------------------------------------------|
| [ ] Reset agent context                              |
| [ ] Skip step prompt                                 |
| Instructions                                         |
| +--------------------------------------------------+ |
| | Use the smaller model; scope is tiny.            | |
| +--------------------------------------------------+ |
|                                                      |
| v Step settings                       2 overridden   |
|   Agent profile   [ Step default (Codex Sol)   v ]   |
|   Model           [ gpt-5.6-luna * effort: low v ]   |
|   Mode            [ Step default               v ]   |
|   Plan mode       ( Default | On | Off )             |
|   Start agent     ( Default | On | Off )             |
|   Model changes stay on the session after this step. |
|                                                      |
| Preview: Same session * Model gpt-5.6-luna (override)|
|          Starts a turn                               |
|------------------------------------------------------|
|                         [Cancel]  [Move with options]|
+------------------------------------------------------+
```

- Required: the section is collapsed by default, controls appear in this
  order, every control starts at **Step default**, the persistence hint is
  present, and the preview updates as values change.
- Illustrative: exact spacing, the badge wording ("2 overridden"), and the
  hint wording, which comes from localized copy.
- Model, Mode, and the hint are hidden for passthrough recipients and Office
  tasks (AC-006.6).
- Maps to AC-006.1 through AC-006.4.

### UI-02: Phone, touch Drawer

Entry point: tap the step's options affordance. The existing Drawer opens. The
footer is fixed. The body is the only vertical scroll region.

```text
+------------------------------+
| Move to: Implement       [x] |
|------------------------------|
| [ ] Reset agent context      |
| [ ] Skip step prompt         |
| Instructions                 |
| [__________________________] |
|                              |
| v Step settings              |
| Agent profile                |
| [ Step default           v ] |
| Model                        |
| [ gpt-5.6-luna         v ]   |
| Mode                         |
| [ Step default           v ] |
| Plan mode                    |
| ( Default | On | Off )       |
| Start agent                  |
| ( Default | On | Off )       |
| Model changes stay on the    |
| session after this step.     |
| Preview: Same session ...    |
|------------------------------|  <- fixed footer, safe-area padded
| [   Move with options      ] |
+------------------------------+
```

- Required: one column with a label above each control, 44-pixel targets, no
  horizontal overflow, and the same draft state and payload as desktop
  (AC-006.5).

### UI-03: Changed controls, desktop

Work order 07 replaces the **Use step default** text links. A changed control
has an amber label and border and a reset icon. The header counts changed
controls and offers **Reset all**.

```text
| v Step settings              2 changed  [Reset all] |
|   Agent profile                                    |
|   [ Step default (mock-fast)                  v ]  |
|   Model  (amber)                            [<-]   |
|   [ Mock Smart * effort: high                v ]   |  <- amber border
|   Start agent  (amber)                      [<-]   |
|   ( On | Off )                                     |
|   On because this move switches to another agent   |
|   session.                                         |
```

- Required: amber marks every changed control and only those; each changed
  control has a reset icon named **Use step default**; **Reset all** appears
  only while something is changed; on touch devices the icons and **Reset
  all** are 44-pixel targets (AC-006.5, AC-006.9).
- The Start agent hint appears only while its default is On because of a
  session switch (AC-006.10).
- Illustrative: the icon glyph and the exact amber shade.

## Decisions

### 2026-12-17: Move menus and empty entry prompts

- Source and authority: the user's test-phase findings on the branch, which
  returned the task to Improve.
- Affected criteria: AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1 and 006.3,
  and the **Human move surface** term. Scenarios: `menu-desktop`,
  `menu-phone`, and `empty-entry` in work order 09.
- Previous expectation: Step settings and the preview appeared only in the
  stepper, chat, and passthrough next-step forms. The preview predicted a turn
  for every auto-start entry.
- Current expectation: the single-task **Move to** step menus and their **Move
  with options** forms show Step settings and the preview. The preview
  predicts no turn when the entry reuses an already-prompted started session
  and composes no prompt text, as the runtime does.
- Reason: the user could not set step overrides from the sidebar menu, and a
  move into a step without a prompt promised a turn that never came.
- Checks to repeat: the scenarios of work orders 02, 04, 05, 07, and 08 whose
  declared inputs changed, plus work order 09.

### 2026-12-17: Option-only model changes and the Start agent default

- Source and authority: automated review findings on PR #5980.
- Affected criteria: AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4 and 006.7.
  Scenarios: `form`, `markers`, `rebase`, `defaults`, and `empty-entry`.
- Previous expectation: the form sent only option values that differed from
  the predicted model, and Start agent's default kept only the chosen profile.
- Current expectation: a change to options alone also sends the predicted
  model and its other options, because a model or option override replaces
  the step's whole `configure_session` rule. Start agent's default keeps every
  other chosen setting, so turning Plan mode on predicts a turn.
- Reason: an effort-only change ran the turn on the session's old model while
  the form showed the step's model, and Start agent showed Off for an entry
  that plan mode would start.
- Checks to repeat: every scenario, because the system design changed.

### 2026-12-18: PR review findings

- Source and authority: an independent review of PR #5980 and CodeRabbit's
  review; the user asked to fix all of them.
- Affected criteria: AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4, 003.4,
  003.5, 004.6, 006.4, and 006.7. Scenarios: all of work order 10.
- Previous expectation: any enabled profile was accepted as an override, with
  no executor check. An idle move resumed through queue promotion kept the
  start-when-unblocked start. A deferred start could still move the task back
  after a later move. Defaults dropped Start agent, the preview read prompt
  history for every session, a failed pre-launch lookup dropped a move's model
  silently, and only some surfaces waited for step settings to settle.
- Current expectation: an override profile must be global or in the task's
  workspace and run on its executor, in the move and the preview. Promotion
  cancels an idle move's start-when-unblocked start. A deferred start runs
  only while its claimed entry is the latest and never moves the task. Defaults
  keep Start agent, prompt history is read once for the recipient, a failed
  lookup warns, and every surface reconciles and waits in the draft's owner.
- Reason: a foreign profile could run on a task, a turned-off start could
  launch later, a stale start could undo a move, and a collapsed form could
  hold a move forever.
- Checks to repeat: every scenario, because the requirements and system
  design changed.

### 2026-12-22: Per-conversation session settings

- Source and authority: PR #6037 merged into `main` and gave each
  conversation a starting snapshot and separate manual settings, with one
  session-configuration resolver for runtime and preview.
- Affected criteria: AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1 and the new
  007.2. Scenarios: all of work order 11.
- Previous expectation: this branch's own helper kept the profile or provider
  model as the task's original, and **Restore original** applied only to the
  task's original session.
- Current expectation: the merged starting snapshot records each
  conversation's pre-rule model. A move's model and options resolve as a `set`
  operation through one shared function, are workflow writes, and never become
  the user's manual settings.
- Reason: two helpers recording the same snapshot would drift, and a one-off
  model must not come back through **Restore user settings**.
- Checks to repeat: every scenario, because the requirements and system
  design changed.

## Risks

- Profile precedence over task replacements touches shared routing
  (`resolveStepAgentProfileForTask`). The transient `EntryOverride` marker keeps
  durable fixed profiles behaving as they do today. Work order 01 adds a
  regression test for the replacement-without-override case.
- `EntryOptions` stops being comparable once it has a map field. Every
  `== (EntryOptions{})` comparison must change. Work order 01 runs a grep
  check.
- Model capability data for a profile that is not yet running may be
  incomplete. The selector falls back to the profile's cached capability data.
  Kandev reports unsupported values at entry as a session-configuration
  warning instead of blocking the move.
- The browser E2E for the previous move-overrides plan was environment-gated
  (agentctl listener `EPERM`). Work order 04 may hit the same gate. It records
  that rather than marking itself done.

## Exclusions

These are listed under Out of scope in the requirements: agent surfaces,
prompt text replacement, session target and lifecycle policies, executor and
permission overrides, revert on exit, and saved preferences.

## Verification

Each work order lists exact commands. After all work orders, run the spec
checks:

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```
