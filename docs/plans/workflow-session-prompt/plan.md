---
created: 2026-12-18
status: done
requirements:
  - REQ-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001
system_design:
  - ../../specs/ui/system-design/task-prompt-transcript-visibility.md
legacy_specs: []
---

# Implementation Plan: Workflow session prompt visibility

## Overview

The reported Implement tab shows the source request above Environment prepared.
With initialized, exhausted history and only startup activity,
`shouldShowTaskDescriptionFallback` returns true. The replacement has no
initial preview, so the chat inserts the task description until the first stored
user message displaces it. A single work order covers creation through rendering.

## Scope

### In scope

Suppress the synthetic description on newly created workflow replacements
through startup, failure, reload and first submission. Preserve original
previews, reused history and legacy fallback.

### Out of scope

Prompt construction or delivery, session selection, retries, new UI copy,
historical backfill and provider-specific logic.

## Technical approach

1. In `executor_execute.go`, pass a replacement flag in `PreparedSessionSeed`
   from both existing-environment workflow constructors. Include it in
   `Empty` and `ApplyToMetadata` in `prepared_session_seed.go`. Check the
   first projection before relying on it in chat. No schema migration.
2. In `use-chat-panel-state.ts`, pass session eligibility to
   `useProcessedMessages`. Gate only the raw description in
   `use-processed-messages.ts`, including memo dependencies. Preserve
   preview validation and history guards. Use the existing metadata merge.
3. Exercise delayed and failed startup with mock profiles. A task route
   can be overwritten or point to a reused chat. A timer would leave slow
   launches exposed.

## ASCII UI preview

### UI-01: Implement chat after a workflow switch

Desktop task tab and phone full-height Chat share this scrolling region.
Keep existing fixed navigation and composer, phone safe areas and keyboard focus.
Labels and spacing illustrate existing content. The required change is the
absence of an invented user row, including its actions and accessible text.

```text
Before startup fix          During startup
  [Original task]           Environment prepared
Environment prepared

After submission            Failed before submission
  [Implement step prompt]   Environment prepared
                            Startup error
```

Stored rows retain their current ordering. The original session keeps its
own preview. Check AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16 and AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17 in both focus suites.

## Tests

- AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16 uses `executor_test.go` / `TestPrepareSessionWorkflowReplacement`
  and `session-slice.upsert.test.ts` / `retains workflow replacement metadata`.
- AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.4 and AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16 use `use-processed-messages-fallback.test.ts` /
  `withholds the task description before a workflow prompt` and the existing
  legacy boot case.
- AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17 uses `use-processed-messages-initial-preview.test.ts` /
  `hydrates an attachment-only preview and replaces it with stored history`.

## E2E tests

Run switch and failure in `workflow-session-focus.spec.ts` (chromium) and
`mobile-workflow-session-focus.spec.ts` (mobile-chrome) for AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16.
Revisit the original conversation for AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17. Use the existing mobile
task picker and Move action. See the [verification commands](task-01-session-prompt.md#verification).

## Work orders

- [x] [Task 01: Keep workflow chat scoped to its session](task-01-session-prompt.md)

## Verification results

Attempt 5 passed all required checks on the frozen working tree at
`3044a5a369` with the implementation changes, after the PR-review corrections
for compact summary provenance, Office inherited-marker cleanup, and shutdown
membership provenance. The focused Go tests passed across executor, summary
repository projection, DTO, and service fallback checks; changed-Go lint
reported 0 issues. The thirteen Vitest files passed 171 tests and both reviewer
probes passed. Fresh-build desktop and mobile focus suites passed all 11 cases
(7 Chromium, 4 mobile-chrome), with screenshots, row logs and hashes recorded
in the work order Results. Specification validation, specification lint and
`git diff --check` passed.

## Risks

A partial session update can arrive before full metadata. A final screenshot
alone misses transient rows. Previously created sessions without a marker keep
legacy behavior.

## Decisions

2026-12-18. The user accepted suppression during fresh workflow startup.
Narrow AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.4 to legacy history and add .16 and .17. Verify creation,
history, switch and failure to distinguish empty startup from legacy history.
