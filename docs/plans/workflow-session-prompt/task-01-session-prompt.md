---
id: "01-session-prompt"
specification_version: 1
title: "Keep workflow chat scoped to its session"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001
system_design:
  - ../../specs/ui/system-design/task-prompt-transcript-visibility.md
acceptance_criteria:
  - AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.4
  - AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16
  - AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17
---

# Task 01: Keep workflow chat scoped to its session

## Summary

Record workflow replacement at preparation and consume it in the shared
transcript. Prove the first render and subsequent prompt transition.

## In scope

Start with the failing boot-only regression from the plan. Verify creation
metadata before connecting the chat guard. Check partial updates, reload,
failed startup, original previews and session reuse.

## Out of scope

Agent instructions, scheduling, new loading states and history repair.

## Acceptance

- Both replacement paths carry the marker before publication.
- No source description appears in a new destination, even briefly or on failure.
- The real step prompt appears once. Original previews and legacy history survive.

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

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/prepared_session_seed.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_test.go",
    "apps/backend/internal/orchestrator/executor/executor_office.go",
    "apps/backend/internal/orchestrator/executor/executor_office_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/task/repository/sqlite/session_summary.go",
    "apps/backend/internal/task/repository/sqlite/session_summary_projection_test.go",
    "apps/backend/internal/task/service/service_sessions.go",
    "apps/backend/internal/task/service/service_session_summary_projection_test.go",
    "apps/backend/internal/task/dto/task_session_summary_projection_test.go",
    "apps/web/app/office/tasks/[id]/page.tsx",
    "apps/web/components/task/chat/use-chat-panel-state.ts",
    "apps/web/components/task/chat/use-task-description-eligibility.ts",
    "apps/web/components/task/chat/use-task-description-eligibility.test.ts",
    "apps/web/hooks/domains/comments/use-run-comment-primary-recovery.test.ts",
    "apps/web/hooks/domains/comments/use-run-comment.ts",
    "apps/web/hooks/domains/session/session-shutdown-effects.ts",
    "apps/web/hooks/domains/session/session-shutdown-membership.ts",
    "apps/web/hooks/domains/session/use-session-actions.concurrency.test.ts",
    "apps/web/hooks/task-removal-session-loading.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/hooks/use-processed-messages-fallback.test.ts",
    "apps/web/hooks/use-processed-messages-initial-preview.test.ts",
    "apps/web/hooks/use-task-removal-session-loading.test.ts",
    "apps/web/hooks/use-task-sessions.foreground.test.ts",
    "apps/web/hooks/use-task-sessions.stale-reads.test.ts",
    "apps/web/hooks/use-task-sessions.test.ts",
    "apps/web/hooks/use-task-sessions.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/default-state.test.ts",
    "apps/web/lib/state/default-state.ts",
    "apps/web/lib/state/hydration/default-state-merges.ts",
    "apps/web/lib/state/hydration/hydrator-session-freshness.test.ts",
    "apps/web/lib/state/hydration/hydrator.ts",
    "apps/web/lib/state/slices/session/authoritative-sessions.ts",
    "apps/web/lib/state/slices/session/session-merge.ts",
    "apps/web/lib/state/slices/session/session-slice.ts",
    "apps/web/lib/state/slices/session/session-slice.upsert.test.ts",
    "apps/web/lib/state/slices/session/types.ts",
    "apps/web/e2e/tests/workflow/workflow-session-focus-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-focus-renderers.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-focus.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-session-focus.spec.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/pages/session-page.ts"
  ],
  "scenarios": [
    {
      "id": "creation",
      "owner": "01-session-prompt",
      "ac": [
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16"
      ],
      "setup": "Existing task and ready environment",
      "action": "Prepare replacements with and without a route, read the saved session and first API projection",
      "expected": "Both carry the hint before focus. Ordinary creation and reuse remain unchanged.",
      "check": "TestPrepareSessionWorkflowReplacement in executor_test.go. Compare saved metadata and TaskSession.ToAPI with ordinary creation.",
      "surfaces": []
    },
    {
      "id": "history",
      "owner": "01-session-prompt",
      "ac": [
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.4",
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16",
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17"
      ],
      "setup": "Exhausted boot-only history before session data",
      "action": "Resolve a replacement, merge partial updates, fail startup, then switch to an unmarked legacy session and an initial attachment preview",
      "expected": "Only legacy gets the description. Failure retains status. Stored prompt replaces its preview once.",
      "check": "Run fallback, initial-preview and session-slice.upsert Vitest files. Assert row IDs and attachment metadata after each rerender.",
      "surfaces": []
    },
    {
      "id": "switch",
      "owner": "01-session-prompt",
      "ac": [
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16",
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17"
      ],
      "setup": "Distinct original and step text, profile switch with destination prompt delivery held",
      "action": "Move to Implement, inspect the new chat, reload while held, release the prompt, then revisit the original session",
      "expected": "Progress without a task bubble, one stored step prompt, intact source history",
      "check": "Run both focus specs. Inspect the destination DOM mutation log from mount and UI-01 captures at every state.",
      "surfaces": [
        "desktop/starting",
        "phone/starting",
        "desktop/reload",
        "phone/reload",
        "desktop/submitted",
        "phone/submitted",
        "desktop/source",
        "phone/source"
      ],
      "cadence": "focused"
    },
    {
      "id": "failure",
      "owner": "01-session-prompt",
      "ac": [
        "AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16"
      ],
      "setup": "Fresh replacement with startup failure before first submission",
      "action": "Move to Implement and reopen the failed chat",
      "expected": "Failure remains visible without a task prompt",
      "check": "Run both focus specs. Inspect error captures and destination row counts through reopen for simulated withheld prompt and true pre-submission failure.",
      "surfaces": [
        "desktop/failed",
        "phone/failed",
        "desktop/failed-pre-submission",
        "phone/failed-pre-submission"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

The highest risk is painting a false user row before metadata arrives.
Use the profile variant of createWorkflowSessionFocusScenario with nonempty,
distinct text. Install a DOM observer before moving, scoped by destination
session ID, including on reload. Retain added rows even if removed later.
Gate destination user-message delivery across history and live updates while
allowing status through. Confirm exhausted history and visible preparation
before releasing. Avoid sleeps. Exercise failed-read reconciliation after a
read-cursor update, verify compact list summaries preserve the replacement
hint and Office creation does not inherit it, and resolve authority only from
fetched-row provenance or accepted hydration rows while preserving newer live
state. For failure, exercise both a withheld destination prompt and a
pre-submission launch error. Inspect desktop and phone captures against UI-01
and the shared
[UI review](../../../.agents/skills/qa/references/ui-review.md). Record the
row log, screenshots and command results by scenario.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor -run 'TestPrepareSessionWorkflowReplacement|TestEnsureSessionForAgentDoesNotInheritWorkflowReplacement|TestEnsureSessionForAgentReplacementSeedSetsWorkflowReplacement' -count=1 && \
  go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run 'TestSessionSummaryProjectionExcludesUnrelatedMetadata|TestSessionSummaryProjectionSelectsOnlySummaryFields|TestSessionSummaryModelLabelCases' -count=1 && \
  go test -trimpath -tags fts5 ./internal/task/dto -run TestTaskSessionSummaryProjection -count=1 && \
  go test -trimpath -tags fts5 ./internal/task/service -run 'TestTaskSessionSummaryObservationPreservesWorkflowReplacement|TestSessionSummaryServiceUsesNarrowReads' -count=1)
bash scripts/lint-go-changed \
  apps/backend/internal/task/models/models.go \
  apps/backend/internal/task/models/prepared_session_seed.go \
  apps/backend/internal/orchestrator/executor/executor_execute.go \
  apps/backend/internal/orchestrator/executor/executor_test.go \
  apps/backend/internal/orchestrator/executor/executor_office.go \
  apps/backend/internal/orchestrator/executor/executor_office_test.go \
  apps/backend/internal/task/repository/sqlite/session_summary.go \
  apps/backend/internal/task/repository/sqlite/session_summary_projection_test.go \
  apps/backend/internal/task/service/service_sessions.go \
  apps/backend/internal/task/service/service_session_summary_projection_test.go \
  apps/backend/internal/task/dto/task_session_summary_projection_test.go
(cd apps/web && pnpm test \
  components/task/chat/use-task-description-eligibility.test.ts \
  hooks/domains/comments/use-run-comment-primary-recovery.test.ts \
  hooks/domains/comments/use-run-comment.test.ts \
  hooks/domains/session/use-session-actions.concurrency.test.ts \
  hooks/use-processed-messages-fallback.test.ts \
  hooks/use-processed-messages-initial-preview.test.ts \
  hooks/use-task-removal-session-loading.test.ts \
  hooks/use-task-sessions.foreground.test.ts \
  hooks/use-task-sessions.stale-reads.test.ts \
  hooks/use-task-sessions.test.ts \
  lib/state/default-state.test.ts \
  lib/state/hydration/hydrator-session-freshness.test.ts \
  lib/state/slices/session/session-slice.upsert.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-session-focus.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/workflow/mobile-workflow-session-focus.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/models/prepared_session_seed.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_test.go`
- `apps/web/components/task/chat/use-chat-panel-state.ts`
- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/hooks/use-processed-messages-fallback.test.ts`
- `apps/web/lib/state/slices/session/session-slice.upsert.test.ts`
- `apps/web/e2e/tests/workflow/workflow-session-focus-helpers.ts`
- `apps/web/e2e/tests/workflow/workflow-session-focus.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-session-focus.spec.ts`

## Dependencies

None.

## Risks

Keep synthetic row eligibility separate from composer context. A partial
event must not erase the flag or establish legacy eligibility.

## Parallelism

sequential

## Inputs

[History state](../../specs/ui/system-design/task-prompt-transcript-visibility.md#history-state), the existing initial preview tests
and the desktop and phone workflow focus fixtures.

## Results

Attempt 5 passed all four scenarios on the frozen working tree after the PR-review corrections. The creation and history checks ran locally and cover Office inherited-marker cleanup, compact summary provenance, shutdown fetched-ID forwarding, and the earlier hydration/provenance rules; the switch and failure scenarios ran in fresh desktop Chromium and phone mobile-chrome builds with the simulated mock agent profiles. Both reviewer probes passed. Failure coverage exercises both a withheld destination prompt and a true pre-submission launch failure. The UI review entries below record separate simplicity and visual verdicts for every declared surface.

```json
[
  {
    "id": "creation",
    "attempt": 1,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "67af14e6a50d5eae19e83dfa2baa2e21342610a9c96006106eb8e54eecf871a2",
    "observed": "Focused Go test passed. Both existing-environment replacement constructors saved workflow_replacement=true in saved metadata and TaskSession.ToAPI; ordinary creation, ordinary reuse, and a task-level value on an ordinary session remained unmarked. Changed-Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/go-test.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/go-lint.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go test runner and changed-Go lint."
  },
  {
    "id": "history",
    "attempt": 1,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "67af14e6a50d5eae19e83dfa2baa2e21342610a9c96006106eb8e54eecf871a2",
    "observed": "Vitest passed 63 tests across fallback, initial-preview, and session-slice suites: exhausted boot-only history withholds the task description for replacement sessions while legacy fallback and hydrated previews remain, and partial session updates preserve workflow_replacement. Web typecheck and lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/vitest.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/typecheck-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/docs-list.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/spec-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final/diff-check.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Vitest, TypeScript, Oxlint, and specification checks."
  },
  {
    "id": "switch",
    "attempt": 1,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "67af14e6a50d5eae19e83dfa2baa2e21342610a9c96006106eb8e54eecf871a2",
    "observed": "Fresh-build Chromium desktop and mobile-chrome focus runs passed. Both switch scenarios rendered only startup progress during held delivery and after reload, showed exactly one stored destination step prompt after release, and restored the source conversation with its attachment preview; destination row logs contain no synthetic or source-description rows.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-source.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-source.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profiles with destination prompt delivery held by a wrapper gate."
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "67af14e6a50d5eae19e83dfa2baa2e21342610a9c96006106eb8e54eecf871a2",
    "observed": "Fresh-build Chromium and mobile-chrome failure cases passed. Reopening the failed replacement kept startup error and recovery UI visible with exactly one real stored step prompt row and no synthetic or source-description row on either surface.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-desktop/desktop-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/final-mobile/phone-failed.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profile configured to fail initialization before prompt delivery."
  },
  {
    "id": "creation",
    "attempt": 2,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "775cbfa2d26f6ad27ef855ebb170bb291b0461a0f8e07bdf638bda127c50e58e",
    "resolution": "Reran focused Go checks after gofmt on models.go.",
    "observed": "Focused Go test passed after gofmt on models.go. Both replacement constructors saved workflow_replacement=true in metadata and TaskSession.ToAPI; ordinary creation, reuse, and inherited task metadata stayed unmarked. Changed-Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/go-test.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/go-lint.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go test runner and changed-Go lint."
  },
  {
    "id": "history",
    "attempt": 2,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "775cbfa2d26f6ad27ef855ebb170bb291b0461a0f8e07bdf638bda127c50e58e",
    "resolution": "Replaced loadedByTaskId eligibility with per-session authoritative snapshot tracking, added a focused race test through the real eligibility and transcript hooks, and reran focused unit, type, and lint checks.",
    "observed": "64 Vitest tests passed across the new eligibility race test, fallback, initial-preview, and session-slice suites: live partial rows and failed-read reconciliation remain withheld until a full task-session snapshot resolves them, unmarked full snapshots keep legacy fallback, previews and metadata survive, and the race emits no task row. Web typecheck and lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/vitest.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/typecheck-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/e2e-sleeps-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/docs-list.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/spec-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/checks/diff-check.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Vitest, TypeScript, Oxlint, and specification checks."
  },
  {
    "id": "switch",
    "attempt": 2,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "775cbfa2d26f6ad27ef855ebb170bb291b0461a0f8e07bdf638bda127c50e58e",
    "resolution": "Reran fresh-build desktop and phone switch suites after authoritative-resolution tracking; refreshed captures and row logs.",
    "observed": "Fresh-build Chromium desktop and mobile-chrome runs passed. Both switch scenarios rendered only startup progress during held delivery and after reload, showed exactly one stored destination step prompt after release, restored the source conversation with its attachment preview, and destination row logs contain only that real prompt row.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-source.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-source.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profiles with destination prompt delivery held by a wrapper gate."
  },
  {
    "id": "failure",
    "attempt": 2,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "775cbfa2d26f6ad27ef855ebb170bb291b0461a0f8e07bdf638bda127c50e58e",
    "resolution": "Split failure coverage into simulated withheld-prompt and true pre-submission cases on desktop and phone, verifying error visibility and zero user or synthetic rows through reopen.",
    "observed": "Fresh-build Chromium and mobile-chrome runs passed both failure modes. With the destination prompt withheld by the E2E user-message gate through failure and reload, the server retained one stored prompt while the UI showed the error card and zero user or synthetic rows. In the true pre-submission failure (missing profile attachment secret failed workspace preparation before prompt submission), the server retained zero user messages and the UI showed the error card with zero user or synthetic rows; all four row logs are empty.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-desktop/desktop-failed-pre-submission.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-2/final-mobile/phone-failed-pre-submission.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profile fails initialization; withheld case uses the E2E user-message gate, pre-submission case removes the profile attachment secret before launch."
  },
  {
    "id": "creation",
    "attempt": 3,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "73643d1e133cec3e19aeae975df5fd3b3d1ef2efae10a8ffefb8aacc744313c9",
    "resolution": "Reran focused Go checks on the final frozen working tree.",
    "observed": "Focused Go test passed. Both replacement constructors saved workflow_replacement=true in metadata and TaskSession.ToAPI; ordinary creation, reuse, and inherited task metadata stayed unmarked. Changed-Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/go-test.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/go-lint.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go test runner and changed-Go lint."
  },
  {
    "id": "history",
    "attempt": 3,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "73643d1e133cec3e19aeae975df5fd3b3d1ef2efae10a8ffefb8aacc744313c9",
    "resolution": "Replaced object-identity authority inference with explicit fetched-session-ID provenance on setTaskSessionsForTask. Error reconciliation passes empty fetched IDs, appended live rows are excluded from provenance in task-session and conflict refresh paths, hydration ignores caller-supplied markers and promotes only hydrated task snapshots, and removal clears markers.",
    "observed": "152 Vitest tests passed across 12 focused files. The reviewer cursor probe passed (1 passed, 50 skipped) against the same harness: after a partial destination upsert and read-cursor update, failed-read reconciliation kept only the boot row and did not mark the partial session authoritative before the full snapshot. New regressions cover fetched-only provenance, hydration without partial-row or forged-marker promotion, and marker cleanup on removal; legacy resolved snapshots still show the task description while replacement and partial rows stay withheld. Web typecheck and lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/vitest.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/review-cursor-probe.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/typecheck-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/e2e-sleeps-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/docs-list.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/spec-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/checks/diff-check.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Vitest, TypeScript, Oxlint, and specification checks."
  },
  {
    "id": "switch",
    "attempt": 3,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "73643d1e133cec3e19aeae975df5fd3b3d1ef2efae10a8ffefb8aacc744313c9",
    "resolution": "Reran fresh-build desktop and phone switch suites after the explicit provenance correction; refreshed captures and row logs.",
    "observed": "Fresh-build Chromium desktop and mobile-chrome runs passed. Both switch scenarios rendered only startup progress during held delivery and after reload, showed exactly one stored destination step prompt after release, restored the source conversation with its attachment preview, and destination row logs contain only that real prompt row.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-source.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-source.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profiles with destination prompt delivery held by a wrapper gate."
  },
  {
    "id": "failure",
    "attempt": 3,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "73643d1e133cec3e19aeae975df5fd3b3d1ef2efae10a8ffefb8aacc744313c9",
    "resolution": "Reran fresh-build desktop and phone failure suites after the explicit provenance correction; refreshed captures and row logs for both withheld and pre-submission failures.",
    "observed": "Fresh-build Chromium and mobile-chrome runs passed both failure modes. With the destination prompt withheld by the E2E user-message gate through failure and reload, the server retained one stored prompt while the UI showed the error card and zero user or synthetic rows. In the true pre-submission failure (missing profile attachment secret failed workspace preparation before prompt submission), the server retained zero user messages and the UI showed the error card with zero user or synthetic rows; all four row logs are empty.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-desktop/desktop-failed-pre-submission.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-3/final-mobile/phone-failed-pre-submission.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profile fails initialization; withheld case uses the E2E user-message gate, pre-submission case removes the profile attachment secret before launch."
  },
  {
    "id": "creation",
    "attempt": 4,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "3ea7c3aac2881b47649a48eddbaf26b7dd7c94c15b8ac061c8bb8f22aacb4119",
    "resolution": "Reran focused Go checks on the final frozen working tree.",
    "observed": "Focused Go test passed. Both replacement constructors saved workflow_replacement=true in metadata and TaskSession.ToAPI; ordinary creation, reuse, and inherited task metadata stayed unmarked. Changed-Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/go-test.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/go-lint.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go test runner and changed-Go lint."
  },
  {
    "id": "history",
    "attempt": 4,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "3ea7c3aac2881b47649a48eddbaf26b7dd7c94c15b8ac061c8bb8f22aacb4119",
    "resolution": "Hydration now tracks accepted rows from actual merge admission: stale or removed task-session rows and stale by-task rows cannot establish authority, accepted by-task-only full rows merge into canonical state and establish authority, and markers are updated only from the accepted set. Earlier explicit fetched-session-ID provenance and hydration marker stripping remain.",
    "observed": "155 Vitest tests passed across 12 focused files. The reviewer stale-render probe passed (1 passed, 10 skipped): a newer RUNNING live partial row was preserved and the older workflow-replacement snapshot in both session maps was rejected without granting authority, so the hook rendered no task description. The cursor probe remained green (1 passed, 50 skipped). New regressions cover stale both-map snapshots, stale and accepted by-task-only rows, removed-row marker cleanup, and ignored input markers; web typecheck and lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/vitest.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/review-stale-probe.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/review-cursor-probe.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/typecheck-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/e2e-sleeps-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/docs-list.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/spec-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/checks/diff-check.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Vitest, TypeScript, Oxlint, and specification checks."
  },
  {
    "id": "switch",
    "attempt": 4,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "3ea7c3aac2881b47649a48eddbaf26b7dd7c94c15b8ac061c8bb8f22aacb4119",
    "resolution": "Reran fresh-build desktop and phone switch suites after the hydration acceptance correction; refreshed captures and row logs.",
    "observed": "Fresh-build Chromium desktop and mobile-chrome runs passed. Both switch scenarios rendered only startup progress during held delivery and after reload, showed exactly one stored destination step prompt after release, restored the source conversation with its attachment preview, and destination row logs contain only that real prompt row.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-source.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-source.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profiles with destination prompt delivery held by a wrapper gate."
  },
  {
    "id": "failure",
    "attempt": 4,
    "revision": "3044a5a369 with the verified working-tree changes",
    "digest": "3ea7c3aac2881b47649a48eddbaf26b7dd7c94c15b8ac061c8bb8f22aacb4119",
    "resolution": "Reran fresh-build desktop and phone failure suites after the hydration acceptance correction; refreshed captures and row logs for both withheld and pre-submission failures.",
    "observed": "Fresh-build Chromium and mobile-chrome runs passed both failure modes. With the destination prompt withheld by the E2E user-message gate through failure and reload, the server retained one stored prompt while the UI showed the error card and zero user or synthetic rows. In the true pre-submission failure (missing profile attachment secret failed workspace preparation before prompt submission), the server retained zero user messages and the UI showed the error card with zero user or synthetic rows; all four row logs are empty.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-desktop/desktop-failed-pre-submission.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-4/final-mobile/phone-failed-pre-submission.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profile fails initialization; withheld case uses the E2E user-message gate, pre-submission case removes the profile attachment secret before launch."
  },
  {
    "id": "creation",
    "attempt": 5,
    "revision": "7cbd21593b with the verified working-tree changes",
    "digest": "7d28465a96b82b72f2adb6cd4e3d762234b542073587856f5488248000473f95",
    "resolution": "Reran focused Go checks after adding Office marker cleanup and carrying the display hint through compact session summaries.",
    "observed": "Focused Go tests passed. Both replacement constructors saved workflow_replacement=true in metadata and TaskSession.ToAPI; ordinary preparation and Office session creation did not inherit task-level markers, explicit replacement seeds added the marker, and compact summary observations preserved it without exposing unrelated metadata. Changed-Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/go-test.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/go-lint.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go test runner and changed-Go lint.",
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/go-lint.log": "6f0e3023397c11bb8062fe00ed31743612574318beadb17a8cf2a9f438ae6139",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/go-test.log": "5993e806bded62389d632566b8a798413734637e57edc56c55b2b3604767bfa2"
    }
  },
  {
    "id": "history",
    "attempt": 5,
    "revision": "7cbd21593b with the verified working-tree changes",
    "digest": "7d28465a96b82b72f2adb6cd4e3d762234b542073587856f5488248000473f95",
    "resolution": "Carried workflow_replacement in compact session summaries across SQLite and Postgres projections and the service fallback so list and reconnect responses cannot mark an unmarked replacement; forwarded only fetched membership IDs in shutdown reconciliation; cleared inherited markers in Office session creation; retained hydration acceptance and explicit provenance rules.",
    "observed": "171 Vitest tests passed across 13 focused files and both reviewer probes passed (stale-render 1 passed | 10 skipped; cursor 1 passed | 50 skipped). Backend summary projection, DTO, service fallback, Office cleanup, and preparation tests passed. Shutdown reconciliation forwarded fetched IDs only, excluding a live row appended during the read; web typecheck and lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/vitest.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/review-stale-probe.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/review-cursor-probe.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/typecheck-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/e2e-sleeps-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/docs-list.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/spec-lint.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/diff-check.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Vitest, TypeScript, Oxlint, and specification checks.",
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/diff-check.log": "194ff5bca66278888f0f00be5c7ca523d15098ece958b14952533811089f6106",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/docs-list.log": "11967bb3b4d45b746e8503255c71e05df1dc4b3ddde5c7b724d7ca0ee3c9f378",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/e2e-sleeps-lint.log": "0f0232c835597babdd034e8de3878ca005c001b34589f0b30b8fcd477c8bbb26",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/review-cursor-probe.log": "23eb08e88c26479402ab6b06da526c79736409396ac89466e5528332d55bb74a",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/review-stale-probe.log": "1d1a0fad2c9ff5b1085e359cd26a94f12e282014159e4a798d888d0583d3fa6b",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/spec-lint.log": "6d122947f95a822380c044ae4a6e1454449d2a59e3f45a6e2974b721522e21c9",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/typecheck-lint.log": "948b15177e40a7a776643b6c65b8c15358c2e9627622687d20142103e561c60b",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/checks/vitest.log": "7017ef912bf10c589ddbc6f18fa19576056ce39a7e2b9d8e8db463c41c8dd150"
    }
  },
  {
    "id": "switch",
    "attempt": 5,
    "revision": "7cbd21593b with the verified working-tree changes",
    "digest": "7d28465a96b82b72f2adb6cd4e3d762234b542073587856f5488248000473f95",
    "resolution": "Reran fresh-build desktop and phone switch suites after compact summary provenance and shutdown reconciliation corrections; refreshed captures and row logs.",
    "observed": "Fresh-build Chromium desktop and mobile-chrome runs passed. Both switch scenarios rendered only startup progress during held delivery and after reload, showed exactly one stored destination step prompt after release, restored the source conversation with its attachment preview, and destination row logs contain only that real prompt row.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-source.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-switch-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-starting.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-reload.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-submitted.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-source.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profiles with destination prompt delivery held by a wrapper gate.",
    "review": {
      "desktop/starting": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-starting.png",
        "simplicity": "The destination opens directly on startup progress with no invented task row or extra action.",
        "simplicity_verdict": "pass",
        "visual": "The eye lands on Starting agent Mock and Environment prepared; a transient step-hover popover remains in header whitespace from the move gesture without covering progress or the composer, and the panes align at 1280x720.",
        "visual_verdict": "pass"
      },
      "phone/starting": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-starting.png",
        "simplicity": "The workflow move lands on the new chat with progress visible and the composer ready.",
        "simplicity_verdict": "pass",
        "visual": "The eye lands on the step header and startup progress; the single-column layout fits the phone viewport with safe areas and composer unobscured.",
        "visual_verdict": "pass"
      },
      "desktop/reload": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-reload.png",
        "simplicity": "Reload keeps the same withheld startup state without extra loading UI.",
        "simplicity_verdict": "pass",
        "visual": "The eye stays on the startup panel and elapsed time; layout and composer geometry match the pre-reload view at 1280x720.",
        "visual_verdict": "pass"
      },
      "phone/reload": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-reload.png",
        "simplicity": "Reload restores the destination chat with only startup progress and the composer.",
        "simplicity_verdict": "pass",
        "visual": "After reload the eye stays on the same startup panel with no flash of the source brief; wrapping and bottom composer remain stable.",
        "visual_verdict": "pass"
      },
      "desktop/submitted": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-submitted.png",
        "simplicity": "Only the real destination prompt and its response appear, so the sent message is unambiguous.",
        "simplicity_verdict": "pass",
        "visual": "The eye lands on the single Workflow: Destination bubble and reply; bubble, progress rows, and composer keep normal spacing with no source text.",
        "visual_verdict": "pass"
      },
      "phone/submitted": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-submitted.png",
        "simplicity": "One destination prompt bubble and reply show above the composer with no source prompt.",
        "simplicity_verdict": "pass",
        "visual": "The single bubble and response wrap cleanly within the phone viewport and the composer stays unobscured.",
        "visual_verdict": "pass"
      },
      "desktop/source": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-source.png",
        "simplicity": "Returning to the source preserves its original request, attachment, and reply without mixing destination content.",
        "simplicity_verdict": "pass",
        "visual": "The eye lands on the attachment chip and original description; the bubble, tool calls, and composer retain stable spacing at 1280x720.",
        "visual_verdict": "pass"
      },
      "phone/source": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-source.png",
        "simplicity": "The source conversation keeps its attachment preview and description together after the round trip.",
        "simplicity_verdict": "pass",
        "visual": "The original description and attachment chip lead the transcript with the reply below; phone wrapping and composer remain intact.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-e2e.log": "490b5bbb38feeef472e4e1ccf9b71005e392f9c890437f8c2dc2f726a97c742d",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-reload.png": "dbf248f47d61f9bf574f52fbffadb0174e39596c0e3bd8b4cbb9c404c06c9c20",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-source.png": "6a658dcb5a3ace50b0f87a431fc3655fefd6274c3acf4addc19c0a166e4651e3",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-starting.png": "2199dcc204fa86915e69f8f15db2d4cf3d4cb774c30782bb75047982c04ddd6c",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-submitted.png": "2d1e7241128d4e8ffbabce38e581081660fcc7b65041f5bb150f36d773774d02",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-switch-rows.json": "5e297ff17ef9509d0f1a9475e72668b9007c49a1bde16bf80e756343c589d199",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/mobile-e2e.log": "f4d3670712395d163fcd37d5222f66c1f59829422941d1aa8a727272ddda1d51",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-reload.png": "31a661e30c6f3ebf04242357fb19106d9c1a7a04a73659d307eecaf2cec52b5e",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-source.png": "8df732ee157e741105c5282c18a0b9e5d12b1c9adab3a780a2021bf3bf7e03ed",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-starting.png": "43e58e1cdccd1bda091260ba52f0b7e52de95c25bb89a1d927dfd8befc70967d",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-submitted.png": "9d01a06bab1226a3df6b0473468769db0641cb122633fd11b1ffea8f8d620f91",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-switch-rows.json": "fa0f940f7ec99805a1285c1a3369b5ed9665da032ef2614e543aa775232da5de"
    }
  },
  {
    "id": "failure",
    "attempt": 5,
    "revision": "7cbd21593b with the verified working-tree changes",
    "digest": "7d28465a96b82b72f2adb6cd4e3d762234b542073587856f5488248000473f95",
    "resolution": "Reran fresh-build desktop and phone failure suites after compact summary provenance and shutdown reconciliation corrections; refreshed captures and row logs for both withheld and pre-submission failures.",
    "observed": "Fresh-build Chromium and mobile-chrome runs passed both failure modes. With the destination prompt withheld by the E2E user-message gate through failure and reload, the server retained one stored prompt while the UI showed the error card and zero user or synthetic rows. In the true pre-submission failure (missing profile attachment secret failed workspace preparation before prompt submission), the server retained zero user messages and the UI showed the error card with zero user or synthetic rows; all four row logs are empty.",
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failed-pre-submission.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/mobile-e2e.log",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failed.png",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-pre-submission-failure-rows.json",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failed-pre-submission.png"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Chromium desktop 1280x720 and mobile-chrome phone viewport with fresh builds.",
    "simulated_provider": "Mock agent profile fails initialization; withheld case uses the E2E user-message gate, pre-submission case removes the profile attachment secret before launch.",
    "review": {
      "desktop/failed": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failed.png",
        "simplicity": "The failed destination keeps its recovery actions visible while the stored prompt is withheld; no invented task row or duplicate prompt appears.",
        "simplicity_verdict": "pass",
        "visual": "The eye lands on the error card and recovery buttons; the empty transcript above them has clean spacing and the side panel is unobstructed.",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failed.png",
        "simplicity": "The withheld-prompt failure keeps the error and recovery actions reachable without presenting a synthetic task row.",
        "simplicity_verdict": "pass",
        "visual": "The error card and recovery buttons fit the phone viewport with readable wrapping and no clipped exit.",
        "visual_verdict": "pass"
      },
      "desktop/failed-pre-submission": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failed-pre-submission.png",
        "simplicity": "A true pre-submission failure shows the startup error and recovery choices with no stored or synthetic prompt row.",
        "simplicity_verdict": "pass",
        "visual": "The error card and workspace recovery affordances remain visible and aligned; the transcript stays empty with no clipping or overlap.",
        "visual_verdict": "pass"
      },
      "phone/failed-pre-submission": {
        "capture": "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failed-pre-submission.png",
        "simplicity": "The true pre-submission failure shows the error and recovery actions without any stored or synthetic prompt row.",
        "simplicity_verdict": "pass",
        "visual": "The failure details and recovery buttons wrap inside the phone viewport, with no prompt row or hidden exit.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-e2e.log": "490b5bbb38feeef472e4e1ccf9b71005e392f9c890437f8c2dc2f726a97c742d",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failed-pre-submission.png": "00ec09e1d28ec4bd6bda0b323f30f3e9f68784da6a85f507d1e0cb230f0b4183",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failed.png": "3e5fff9448330eb091a21abc6c8e5bfb8df4c3d569bbcb531722c21818a915fe",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-failure-rows.json": "d7bcb3d16b5213be68d3c72d94dd1cb0893df0fc8d1e1a0f0e5ee9eeb067e000",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-desktop/desktop-pre-submission-failure-rows.json": "f26c3b056834cbe8726536a596bd28cbb0aece3fe5d55c9c319b7a3cef945c05",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/mobile-e2e.log": "f4d3670712395d163fcd37d5222f66c1f59829422941d1aa8a727272ddda1d51",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failed-pre-submission.png": "c16539b252a142fbd76eee91dc3600c47d883c52f63a662f0bcae440b0a498bd",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failed.png": "f429d98909a50ba07e34a1a3b1ab55c26ec5ed5c38a3997dda28196e8a56f154",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-failure-rows.json": "9adb41280c88d65b655fc2e6f3c3e62940e073c3f51181f45295e57af63d4546",
      "~/.cache/kdev-control/runs/workflow-session-prompt/attempt-5/final-mobile/phone-pre-submission-failure-rows.json": "1cd222b08c2923087b78cc087306c859f86097179c3dd4d5d2f949112cb43dfb"
    }
  }
]
```
