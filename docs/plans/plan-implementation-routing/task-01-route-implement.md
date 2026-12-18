---
id: "01-route-implement"
specification_version: 1
title: "Route primary Implement through the task workflow"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PLAN-IMPLEMENTATION-001
acceptance_criteria:
  - AC-TASKS-PLAN-IMPLEMENTATION-001.1
  - AC-TASKS-PLAN-IMPLEMENTATION-001.2
  - AC-TASKS-PLAN-IMPLEMENTATION-001.3
  - AC-TASKS-PLAN-IMPLEMENTATION-001.4
system_design:
  - ../../specs/tasks/system-design/plan-implementation.md
---

# Task 01. Route primary Implement through the task workflow

## Summary

Cover the panel bypass and missing board snapshot with failing tests first.
Share step resolution and primary dispatch, then prove workflow entry and
recovery in the existing desktop and mobile suites.

## In scope

Use the task's ordered steps, distinguish unavailable from ineligible and
retain guarded save, move errors, marker and direct-send semantics. Correct
the public instructions about when a workflow starts the agent.

## Out of scope

Backend lifecycle, persistence schema, templates, explicit fresh-agent menu
policy, manual Proceed policy and changes to layout or control geometry.

## Acceptance

1. Both primary actions move once with the correct destination even when
   only the task's workflow metadata is available.
2. Missing data, stale or failed saves and rejected moves never cause
   alternate dispatch. Recoverable errors allow retry.
3. Direct delivery controls, draft ownership and successful saved-plan
   marker readback pass alongside desktop and phone move checks.

## ASCII UI preview

UI-01 Desktop and UI-02 Phone, planning step, primary action (.1 to .3).
Each entry below is an alternative path for the same task.

```text
UI-01 Desktop
Plan panel header   [Implement v] [Download] [Revisions]
Chat toolbar        [Implement v]

UI-02 Phone
Plan view header    [Implement v] [Download] [Revisions]
Chat context        [Plan]        [Implement v]

Both
Before defect fix   Plan -> direct message -> still Plan
After success       Plan -> Implementation    [Implement disabled] in saved plan
Missing steps       Plan + workflow error     retry after steps load
Move refused        Plan + refusal reason     [Implement v] remains available
```

Preserve the existing controls, order and localized feedback. Labels and
spacing are illustrative. Use the existing phone Plan view and sticky
`PhonePlanRow` with More on overflow. Keep the editor as the scroll owner,
the header accessible and touch targets unobstructed. No new layout.

See the [combined preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/domains/kanban/use-plan-actions.ts",
    "apps/web/hooks/domains/kanban/use-workflow-steps-by-id.ts",
    "apps/web/hooks/domains/kanban/use-workflow-step-metadata.ts",
    "apps/web/hooks/domains/kanban/workflow-snapshot-readiness.ts",
    "apps/web/hooks/domains/kanban/use-implement-fresh.ts",
    "apps/web/components/task/task-plan-panel-header.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/implement-plan-button.tsx",
    "apps/web/components/task/chat/phone-composer-context.tsx",
    "apps/web/components/task/passthrough-toolbar.tsx",
    "apps/web/hooks/domains/kanban/use-plan-actions.test.ts",
    "apps/web/hooks/domains/kanban/use-plan-actions.runner.test.ts",
    "apps/web/hooks/domains/kanban/use-workflow-steps-by-id.test.ts",
    "apps/web/hooks/domains/kanban/use-workflow-step-metadata-demand.test.tsx",
    "apps/web/hooks/domains/kanban/use-implement-fresh.test.ts",
    "apps/web/components/task/task-plan-panel-header.test.tsx",
    "apps/web/components/task/task-plan-panel.snapshot.test.tsx",
    "apps/web/e2e/tests/task/plan-implementation-helpers.ts",
    "apps/web/e2e/tests/task/plan-toolbar-implement.spec.ts",
    "apps/web/e2e/tests/task/mobile-plan-toolbar-implement.spec.ts",
    "apps/web/e2e/tests/chat/implement-plan-fresh.spec.ts",
    "apps/web/e2e/helpers/seed-session-messages.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/backend/config/workflows/plan-and-build.yml",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "step-resolution",
      "ac": [
        "AC-TASKS-PLAN-IMPLEMENTATION-001.1",
        "AC-TASKS-PLAN-IMPLEMENTATION-001.2"
      ],
      "owner": "01-route-implement",
      "setup": "Task on Plan in B, board A selected, no B snapshot or empty placeholder. Hold B's metadata and deliver a stale A result.",
      "action": "Invoke each primary action before resolution, then resolve B and retry.",
      "expected": "Feedback with no dispatch while unresolved. One move to B's adjacent work step on retry. No board load or direct request.",
      "check": "Vitest use-plan-actions.test.ts and use-workflow-step-metadata-demand.test.tsx",
      "surfaces": []
    },
    {
      "id": "handoff",
      "ac": [
        "AC-TASKS-PLAN-IMPLEMENTATION-001.1",
        "AC-TASKS-PLAN-IMPLEMENTATION-001.3"
      ],
      "owner": "01-route-implement",
      "setup": "Idle Plan task with an auto-start Implementation step. Use a separate task per surface and edit the panel draft.",
      "action": "Click each primary button, wait for the move and destination turn, reload and reopen the saved plan.",
      "expected": "One committed Implementation placement, one workflow start, edits persisted, chat draft preserved, sent control disabled after reload.",
      "check": "Managed desktop and phone toolbar specs. Read task, plan and transcript independently and inspect UI-01 and UI-02.",
      "surfaces": [
        "desktop/panel",
        "desktop/chat",
        "desktop/reload",
        "phone/panel",
        "phone/chat",
        "phone/reload"
      ]
    },
    {
      "id": "retry",
      "ac": [
        "AC-TASKS-PLAN-IMPLEMENTATION-001.3"
      ],
      "owner": "01-route-implement",
      "setup": "Idle Plan task with a saved draft. Refuse the first move.",
      "action": "Activate Implement, inspect the refusal and retry after lifting it.",
      "expected": "Plan and draft preserved without marker or direct send. Retry moves once.",
      "check": "Managed desktop and phone toolbar specs with controlled move refusal and successful backend retry.",
      "surfaces": [
        "desktop/refusal",
        "phone/refusal"
      ]
    },
    {
      "id": "save-race",
      "ac": [
        "AC-TASKS-PLAN-IMPLEMENTATION-001.3"
      ],
      "owner": "01-route-implement",
      "setup": "Delay the panel save. Reject it, change placement or switch tasks in separate runs.",
      "action": "Settle the save after the change.",
      "expected": "No stale move, marker or direct request. The draft stays with its task.",
      "check": "Vitest task-plan-panel-header.test.tsx using deferred promises",
      "surfaces": []
    },
    {
      "id": "compatibility",
      "ac": [
        "AC-TASKS-PLAN-IMPLEMENTATION-001.4"
      ],
      "owner": "01-route-implement",
      "setup": "Resolved final, manual, planning, workflow-free and non-planning panel cases. Include an incomplete upload in chat.",
      "action": "Invoke primary Implement and separately exercise the existing fresh option.",
      "expected": "Eligible direct requests keep their target and draft rules. No workflow move for direct requests. Pending uploads block the composer.",
      "check": "Vitest action, runner and fresh suites plus existing direct delivery and fresh-agent browser cases.",
      "surfaces": [
        "desktop/direct",
        "phone/direct"
      ]
    }
  ]
}
```

## Verification

Start at the repository root. First run the new routing tests against
unchanged production code. Expect missing move calls and unexpected direct
delivery. Run the full block after the fix.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/kanban/use-plan-actions.test.ts hooks/domains/kanban/use-plan-actions.runner.test.ts hooks/domains/kanban/use-workflow-steps-by-id.test.ts hooks/domains/kanban/use-workflow-step-metadata-demand.test.tsx hooks/domains/kanban/use-implement-fresh.test.ts components/task/task-plan-panel-header.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/plan-toolbar-implement.spec.ts tests/chat/implement-plan-fresh.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-plan-toolbar-implement.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The main risk is an agent replying while the task stays on Plan. Use
`planScript` and an implementation step with a distinct mock response.
Arm `watchWs` before navigation and watch the task move POST before the
click. Check destination IDs, one destination turn and no extra direct
prompt or launch. Poll `getTask` and `getTaskPlan`, then confirm the current
step after reload and the panel's sent state. Check refusal before retry.
Inspect each listed capture using the [UI review](../../../.agents/skills/qa/references/ui-review.md),
including keyboard activation, phone taps, clipping and draft visibility.
Record simplicity and visual quality separately.

The step-resolution and save-race checks cover stale delivery and changed
ownership. Handoff covers both UI entry points and persistence across reload.
Scheduler pause, process restart and worker reassignment are outside the
client dispatch change. Existing workflow services own those transitions.

## Files likely touched

- `apps/web/hooks/domains/kanban/use-workflow-steps-by-id.ts` and `use-plan-actions.ts`
- `apps/web/components/task/task-plan-panel-header.tsx`
- The action and header tests and the two toolbar browser specs in Scenarios
- `docs/public/tasks-and-workflows.md`

## Dependencies

None.

## Risks

The stepper's display type drops signal gating. Share raw data first.
A rejected marker after a move must never retrigger a launch.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/tasks/requirements/plan-implementation.md),
[design](../../specs/tasks/system-design/plan-implementation.md),
[ADR 0033](../../decisions/0033-durable-plan-implementation-start.md)
and the files listed under Scenarios.

## Results

Verified on 2026-12-17 against the working tree at the revision below.
The [verification commands](#verification) cover all four criteria.

- Before the fix, six of 71 focused tests failed. The Plan panel sent
  directly and chat could miss a destination without board data. In both
  browser projects the panel bypassed the controlled refusal and the
  workflow move from chat lacked the saved-plan marker.
- After sharing workflow resolution and dispatch, 71 focused tests and
  98 related draft, chat and task-page tests passed. Web type checking,
  changed-file Oxlint and Prettier checks passed. The public documentation
  validator passed for 61 pages and its 63 tests passed.
- The initial root-level browser command selected the wrong pnpm version.
  Running from apps/web fixed the environment. Early probes expected an
  empty or editable composer after handoff. The final assertion checks
  the preserved text even when the editor is locked. The refusal capture
  now waits for the visible toast to slide into view and excludes the
  separate screen-reader announcement.
- Both browser commands passed with fresh builds. After tightening request
  counts and capture checks, repeated both with `--no-build` against those
  unchanged application assets. All six desktop and five phone cases passed.
  The mock agent ran through the real workflow. Only the first panel move
  was refused by the test. The next request used the real backend.
- Reviewed desktop Chromium with Enter and Pixel 5 emulation with taps.
  Simplicity and visual quality passed on both. The private evidence below
  includes prior failures and final checks. The main review risk is a
  duplicate start on a failed or delayed move. Marker delivery remains
  best effort and never retries the agent request.

On 2026-12-18, review identified a partial snapshot after a step was
created. The extended retry test initially recorded zero moves. The shared
lookup now ignores placeholder and failed snapshots. All 169 web tests,
six desktop and five phone cases passed again. The phone run was interrupted
after three cases and rerun in full with `--no-build`. Reviewed the new captures
for both viewports. No visual or interaction changes were needed.

The first frontend CI shard then exposed four Plan editor snapshot failures.
The WebSocket mock now supplies the hook the panel uses for step metadata.
The same four failures reproduced locally before that fixture change. Reran
the focused Vitest command above with
`components/task/task-plan-panel.{snapshot,save-ack,refresh}.test.tsx` added.
All 91 cases passed, as did web type checking and changed-file lint.
The browser captures remain applicable because this correction only changed
the test fixture and documentation.

```json
[
  {
    "id": "step-resolution",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b7ebcdf0468d7b3c03a755d248f49b65c30a29dae3bd42754adf5a24493d61f0",
    "observed": "Both controls waited for the task workflow and moved on retry. The metadata reader ignored late results and skipped other workspaces. Signal-gated Proceed stayed available.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/red.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/unit4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/red.txt": "bad02c8f4af2c8df17c5a25f7f64f3b340732888c92b400ef87de81f67079b66",
      "~/.cache/kdev-control/runs/implement-c3d09b78/unit4.txt": "f29648d71f617e5fb6122c11ea5815fef27cb7d23018d36c460abdec162b8ea1"
    }
  },
  {
    "id": "save-race",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b7ebcdf0468d7b3c03a755d248f49b65c30a29dae3bd42754adf5a24493d61f0",
    "observed": "A rejected save, destination change, session switch or unmount prevented dispatch. A successful save produced one move and a marker for the initiating session.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/unit4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/adjacent-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/unit4.txt": "f29648d71f617e5fb6122c11ea5815fef27cb7d23018d36c460abdec162b8ea1",
      "~/.cache/kdev-control/runs/implement-c3d09b78/adjacent-final.txt": "875ca4fcd5738975f2711b1224d5970c6ece45e8f2152e1b1bdbce93b0dd3e2c"
    }
  },
  {
    "id": "handoff",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b7ebcdf0468d7b3c03a755d248f49b65c30a29dae3bd42754adf5a24493d61f0",
    "observed": "One accepted move per task, one destination reply and one session. The stored step, saved plan edits, initiating session marker and disabled panel action survived reload. No extra instruction was sent. Chat retained its draft.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4-cases.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4-cases.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop-red.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop-red1.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile-red.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop1.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile1.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/reload.png",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/reload.png"
    ],
    "review": {
      "desktop/panel": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Enter on the header action saved the edit without a second command.",
        "visual_verdict": "pass",
        "visual": "The violet action sits beside download and history with the edited line visible below."
      },
      "desktop/chat": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The composer action advanced the task while keeping the typed draft.",
        "visual_verdict": "pass",
        "visual": "The draft and primary action fit in the composer without overlapping Send."
      },
      "desktop/reload": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The stepper confirmed Implementation and the panel prevented a repeat send.",
        "visual_verdict": "pass",
        "visual": "The active step and destination reply are visible alongside the saved plan."
      },
      "phone/panel": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "A tap in Plan initiated the same save and move.",
        "visual_verdict": "pass",
        "visual": "The split button fits on one line beside the download and history icons."
      },
      "phone/chat": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Plan row allowed approval without leaving chat or sending the draft.",
        "visual_verdict": "pass",
        "visual": "The Plan chip and Implement control fit side by side above the draft."
      },
      "phone/reload": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow badge confirmed the step before reopening the saved plan.",
        "visual_verdict": "pass",
        "visual": "The edited text remains readable below the disabled toolbar control."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4.txt": "1ed4840eab00faacd5509510765abc9544ca9595f24323315e2a54c6aaa4131d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4.txt": "5daba24754a5ea4084cf90a8f5984fab429f58087f284b03398e59ca2bfbf48d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4-cases.txt": "b5b0494e04427f63b9060a8982972b5445472bf284a66a3c048fa8bae6223e34",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4-cases.txt": "98f9f9cbe9d256ab14e8bbca7c2598861d5f22fefe4fbf4337cae2af51c7dd4d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop-red.txt": "2ac697c1cdf967369ee271c505e056dc84706f49b2ba5b0a6ae2a391cb1eaefc",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop-red1.txt": "1edafee96600773ff4d27d158c52e09058233ba2c7252145310eedf0e9c39711",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile-red.txt": "9d3db9183b3127897ebdcbf6eec341927c38d17c3f2ab838649e57722ee6004e",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop1.txt": "2873b4a7d3eddaedf2d3cb45252309ce79dac710e446fedc1e861ad0d3ce8ef6",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile1.txt": "3b4ca59b87b25c2b07ea581d4f4147131150ba77b2e86ee4ec3a3544d089cbb1",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/reload.png": "0a3ea4424e63f35203776b5d64b2482a76c05ba7dbbad4dc4f20d7a51acdcf92",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/reload.png": "d65f80d9ec8f289a15a23bcb499a07e4f2bfe1caaadc9a8f5f1b539a189ef1fd",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/panel.png": "ca8e1ed5dcae9a285f2fad3d394f9897722c965286f7e34e0f80914047ed6400",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/chat.png": "1146131b7d81d19b58a833ec32fd4100a8bd06d150c169c28e4ef36031d3f02f",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/reload.png": "406351f2066964e9fa8b4d57c453c6a11187ca77e37f0dc94b25d89c42a05def",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/panel.png": "f470038825495a4abf557486d815de198c76c0043fe24dbe131bc6f2e120e030",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/chat.png": "5b7c512b6a9418c38c08b1f8eaca29e450d4e9fecf2aafc969def0e55a2d879b",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/reload.png": "e5e78b72a1660e2e3e13fd7187cd7516ddc76f144efd79ba6263e8b4941d2af0"
    }
  },
  {
    "id": "retry",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b7ebcdf0468d7b3c03a755d248f49b65c30a29dae3bd42754adf5a24493d61f0",
    "observed": "The first POST received a controlled WIP refusal. The task stayed on Plan with its edit and no marker. One retry reached Implementation.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4-cases.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4-cases.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop3.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile3.txt"
    ],
    "review": {
      "desktop/refusal": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/refusal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error identified the WIP limit and Enter retried from the same panel.",
        "visual_verdict": "pass",
        "visual": "The lower-left toast leaves the plan and retry button visible."
      },
      "phone/refusal": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/refusal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The refusal left the existing action available for a second tap.",
        "visual_verdict": "pass",
        "visual": "The error fits at the bottom, clear of the plan text and toolbar."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4.txt": "1ed4840eab00faacd5509510765abc9544ca9595f24323315e2a54c6aaa4131d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4.txt": "5daba24754a5ea4084cf90a8f5984fab429f58087f284b03398e59ca2bfbf48d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4-cases.txt": "b5b0494e04427f63b9060a8982972b5445472bf284a66a3c048fa8bae6223e34",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4-cases.txt": "98f9f9cbe9d256ab14e8bbca7c2598861d5f22fefe4fbf4337cae2af51c7dd4d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop3.txt": "bc628d46a7cccb4c676ad22da9cc39287ab5473d7c51f47d0518313d4a67bf68",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile3.txt": "4c751732569ec846471651b37b12126862b981e312092e3f15670157b6065f3e",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/refusal.png": "c95596952e1253bd6fdf50ab7d2023a35b271da5c70b1cf9c5c10f1239bb05aa",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/refusal.png": "60209543590fdd3e5a4b5f288cd47b619ded42b066d9c5902571749003ad173e"
    }
  },
  {
    "id": "compatibility",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b7ebcdf0468d7b3c03a755d248f49b65c30a29dae3bd42754adf5a24493d61f0",
    "observed": "Direct delivery remained available with no eligible successor. Existing agent launch, upload and draft checks passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4-cases.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4-cases.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/unit4.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/adjacent-final.txt"
    ],
    "review": {
      "desktop/direct": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-5c76e-tays-disabled-after-refresh-chromium/direct.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current session received a single implementation message.",
        "visual_verdict": "pass",
        "visual": "The message and disabled toolbar action are visible in adjacent panes."
      },
      "phone/direct": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-aa2d2-ains-disabled-after-refresh-mobile-chrome/direct.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening Plan showed the sent state without an extra confirmation.",
        "visual_verdict": "pass",
        "visual": "The plan and disabled split button fit the phone width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4.txt": "1ed4840eab00faacd5509510765abc9544ca9595f24323315e2a54c6aaa4131d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4.txt": "5daba24754a5ea4084cf90a8f5984fab429f58087f284b03398e59ca2bfbf48d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4-cases.txt": "b5b0494e04427f63b9060a8982972b5445472bf284a66a3c048fa8bae6223e34",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4-cases.txt": "98f9f9cbe9d256ab14e8bbca7c2598861d5f22fefe4fbf4337cae2af51c7dd4d",
      "~/.cache/kdev-control/runs/implement-c3d09b78/unit4.txt": "f29648d71f617e5fb6122c11ea5815fef27cb7d23018d36c460abdec162b8ea1",
      "~/.cache/kdev-control/runs/implement-c3d09b78/adjacent-final.txt": "875ca4fcd5738975f2711b1224d5970c6ece45e8f2152e1b1bdbce93b0dd3e2c",
      "~/.cache/kdev-control/runs/implement-c3d09b78/desktop4/task-plan-toolbar-implemen-5c76e-tays-disabled-after-refresh-chromium/direct.png": "2e7abf97cdd961c92e46895e11d4a472ef179e6c5afbb9b4edbd51c3ee174cab",
      "~/.cache/kdev-control/runs/implement-c3d09b78/mobile4/task-mobile-plan-toolbar-i-aa2d2-ains-disabled-after-refresh-mobile-chrome/direct.png": "1b71b0ba7c30c779eb36833828e052c39ab05644971b3ea432f2c429442f9fad"
    }
  },
  {
    "id": "step-resolution",
    "attempt": 2,
    "revision": "06f4d54808c979c075877752ddec9d41b11d03b6",
    "digest": "250e54bec027882b50d8baa9689d0c871705bd1c553a69f122c3a282bbc312b5",
    "observed": "A step-created event left a nonempty placeholder. Approval used the complete metadata and moved once after retry.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/red2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/red2.txt": "c4397f53d35c044a6942d3684639c0a7b1bad6d6d8aa68f47b8ce93b610368db"
    },
    "resolution": "Rejected partial workflow snapshots and repeated the affected verification."
  },
  {
    "id": "save-race",
    "attempt": 2,
    "revision": "06f4d54808c979c075877752ddec9d41b11d03b6",
    "digest": "250e54bec027882b50d8baa9689d0c871705bd1c553a69f122c3a282bbc312b5",
    "observed": "A rejected save, destination change, session switch or unmount prevented dispatch. A successful save produced one move and a marker for the initiating session.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35"
    },
    "resolution": "Rejected partial workflow snapshots and repeated the affected verification."
  },
  {
    "id": "handoff",
    "attempt": 2,
    "revision": "06f4d54808c979c075877752ddec9d41b11d03b6",
    "digest": "250e54bec027882b50d8baa9689d0c871705bd1c553a69f122c3a282bbc312b5",
    "observed": "One accepted move per task, one destination reply and one session. The stored step, saved plan edits, initiating session marker and disabled panel action survived reload. No extra instruction was sent. Chat retained its draft.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/reload.png",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/reload.png"
    ],
    "review": {
      "desktop/panel": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Enter on the header action saved the edit without a second command.",
        "visual_verdict": "pass",
        "visual": "The violet action sits beside download and history with the edited line visible below."
      },
      "desktop/chat": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The composer action advanced the task while keeping the typed draft.",
        "visual_verdict": "pass",
        "visual": "The draft and primary action fit in the composer without overlapping Send."
      },
      "desktop/reload": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The stepper confirmed Implementation and the panel prevented a repeat send.",
        "visual_verdict": "pass",
        "visual": "The active step and destination reply are visible alongside the saved plan."
      },
      "phone/panel": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "A tap in Plan initiated the same save and move.",
        "visual_verdict": "pass",
        "visual": "The split button fits on one line beside the download and history icons."
      },
      "phone/chat": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Plan row allowed approval without leaving chat or sending the draft.",
        "visual_verdict": "pass",
        "visual": "The Plan chip and Implement control fit side by side above the draft."
      },
      "phone/reload": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow badge confirmed the step before reopening the saved plan.",
        "visual_verdict": "pass",
        "visual": "The edited text remains readable below the disabled toolbar control."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt": "7660604928c4c64b06d3fe7f8d2f947e48e4a5e21bd50f144e45b76fccb0de54",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/reload.png": "0a3ea4424e63f35203776b5d64b2482a76c05ba7dbbad4dc4f20d7a51acdcf92",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt": "3ceac825dc3f277b16769cdfc2092b97bbaf784d918cbdb59f5221ec945888b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/reload.png": "d65f80d9ec8f289a15a23bcb499a07e4f2bfe1caaadc9a8f5f1b539a189ef1fd",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/panel.png": "3a73fb1db43d5839c7dacdcf2d974b2a6740bba20f09fb32ea9a167e412973b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/chat.png": "3787b581a075429b8899ae01c5bfbd7a88de17239dce8a5914e57cb376772c60",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/reload.png": "13e84d75d5ec15ec643a0757322233cc017abe0c4e5bb20852c41577d30bb88c",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/panel.png": "f470038825495a4abf557486d815de198c76c0043fe24dbe131bc6f2e120e030",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/chat.png": "89a5990c407abfce71a30284399c9544a3aac0e3d7969e6c5c65a1b32af34c1c",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/reload.png": "e5e78b72a1660e2e3e13fd7187cd7516ddc76f144efd79ba6263e8b4941d2af0"
    },
    "resolution": "Rejected partial workflow snapshots and repeated the affected verification."
  },
  {
    "id": "retry",
    "attempt": 2,
    "revision": "06f4d54808c979c075877752ddec9d41b11d03b6",
    "digest": "250e54bec027882b50d8baa9689d0c871705bd1c553a69f122c3a282bbc312b5",
    "observed": "The first POST received a controlled WIP refusal. The task stayed on Plan with its edit and no marker. One retry reached Implementation.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt"
    ],
    "review": {
      "desktop/refusal": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/refusal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error identified the WIP limit and Enter retried from the same panel.",
        "visual_verdict": "pass",
        "visual": "The lower-left toast leaves the plan and retry button visible."
      },
      "phone/refusal": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/refusal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The refusal left the existing action available for a second tap.",
        "visual_verdict": "pass",
        "visual": "The error fits at the bottom, clear of the plan text and toolbar."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt": "7660604928c4c64b06d3fe7f8d2f947e48e4a5e21bd50f144e45b76fccb0de54",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt": "3ceac825dc3f277b16769cdfc2092b97bbaf784d918cbdb59f5221ec945888b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/refusal.png": "ee06beb47ea937fc29f25e3d58d3188edc5526ce6cb38d9d248390792c6fd008",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/refusal.png": "60209543590fdd3e5a4b5f288cd47b619ded42b066d9c5902571749003ad173e"
    },
    "resolution": "Rejected partial workflow snapshots and repeated the affected verification."
  },
  {
    "id": "compatibility",
    "attempt": 2,
    "revision": "06f4d54808c979c075877752ddec9d41b11d03b6",
    "digest": "250e54bec027882b50d8baa9689d0c871705bd1c553a69f122c3a282bbc312b5",
    "observed": "Direct delivery remained available with no eligible successor. Existing agent launch, upload and draft checks passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/adjacent.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt"
    ],
    "review": {
      "desktop/direct": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-5c76e-tays-disabled-after-refresh-chromium/direct.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current session received a single implementation message.",
        "visual_verdict": "pass",
        "visual": "The message and disabled toolbar action are visible in adjacent panes."
      },
      "phone/direct": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-aa2d2-ains-disabled-after-refresh-mobile-chrome/direct.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening Plan showed the sent state without an extra confirmation.",
        "visual_verdict": "pass",
        "visual": "The plan and disabled split button fit the phone width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/adjacent.txt": "19fcb3b10441c7442573c96838ff94a46470f584edbe5bec02180f44dc476603",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt": "7660604928c4c64b06d3fe7f8d2f947e48e4a5e21bd50f144e45b76fccb0de54",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt": "3ceac825dc3f277b16769cdfc2092b97bbaf784d918cbdb59f5221ec945888b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-5c76e-tays-disabled-after-refresh-chromium/direct.png": "29104b39bec1b3e5dbc26d1c831b6b6bfc1a9b22e4b466df725e30496fd0a90e",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-aa2d2-ains-disabled-after-refresh-mobile-chrome/direct.png": "1b71b0ba7c30c779eb36833828e052c39ab05644971b3ea432f2c429442f9fad"
    },
    "resolution": "Rejected partial workflow snapshots and repeated the affected verification."
  },
  {
    "id": "step-resolution",
    "attempt": 3,
    "revision": "aecf34e88828b9f4aba5a5b285e56ec1fb86c12e",
    "digest": "fdc018bb1579d568bee9dc52e6fff9fc2766e29c52ec2081ab867c6697195a0c",
    "observed": "A step-created event left a nonempty placeholder. Approval used the complete metadata and moved once after retry.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/red2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/red2.txt": "c4397f53d35c044a6942d3684639c0a7b1bad6d6d8aa68f47b8ce93b610368db",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt": "69a162f3f82643a216c457ffc1c474647b569e035c8fb6b598b47dc2a3d1ce67"
    },
    "resolution": "Updated only the snapshot test transport. Reran the nine focused suites and retained browser evidence for unchanged production and E2E inputs."
  },
  {
    "id": "save-race",
    "attempt": 3,
    "revision": "aecf34e88828b9f4aba5a5b285e56ec1fb86c12e",
    "digest": "fdc018bb1579d568bee9dc52e6fff9fc2766e29c52ec2081ab867c6697195a0c",
    "observed": "A rejected save, destination change, session switch or unmount prevented dispatch. A successful save produced one move and a marker for the initiating session.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapred.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt": "69a162f3f82643a216c457ffc1c474647b569e035c8fb6b598b47dc2a3d1ce67",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapred.txt": "bc4ef238dacd30807eb61a70a29db881c32056e8a3556f19b826af34c58a8e96"
    },
    "resolution": "Updated only the snapshot test transport. Reran the nine focused suites and retained browser evidence for unchanged production and E2E inputs."
  },
  {
    "id": "handoff",
    "attempt": 3,
    "revision": "aecf34e88828b9f4aba5a5b285e56ec1fb86c12e",
    "digest": "fdc018bb1579d568bee9dc52e6fff9fc2766e29c52ec2081ab867c6697195a0c",
    "observed": "One accepted move per task, one destination reply and one session. The stored step, saved plan edits, initiating session marker and disabled panel action survived reload. No extra instruction was sent. Chat retained its draft.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/reload.png",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/reload.png",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt"
    ],
    "review": {
      "desktop/panel": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Enter on the header action saved the edit without a second command.",
        "visual_verdict": "pass",
        "visual": "The violet action sits beside download and history with the edited line visible below."
      },
      "desktop/chat": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The composer action advanced the task while keeping the typed draft.",
        "visual_verdict": "pass",
        "visual": "The draft and primary action fit in the composer without overlapping Send."
      },
      "desktop/reload": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The stepper confirmed Implementation and the panel prevented a repeat send.",
        "visual_verdict": "pass",
        "visual": "The active step and destination reply are visible alongside the saved plan."
      },
      "phone/panel": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "A tap in Plan initiated the same save and move.",
        "visual_verdict": "pass",
        "visual": "The split button fits on one line beside the download and history icons."
      },
      "phone/chat": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Plan row allowed approval without leaving chat or sending the draft.",
        "visual_verdict": "pass",
        "visual": "The Plan chip and Implement control fit side by side above the draft."
      },
      "phone/reload": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow badge confirmed the step before reopening the saved plan.",
        "visual_verdict": "pass",
        "visual": "The edited text remains readable below the disabled toolbar control."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt": "7660604928c4c64b06d3fe7f8d2f947e48e4a5e21bd50f144e45b76fccb0de54",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/reload.png": "0a3ea4424e63f35203776b5d64b2482a76c05ba7dbbad4dc4f20d7a51acdcf92",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt": "3ceac825dc3f277b16769cdfc2092b97bbaf784d918cbdb59f5221ec945888b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/reload.png": "d65f80d9ec8f289a15a23bcb499a07e4f2bfe1caaadc9a8f5f1b539a189ef1fd",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/panel.png": "3a73fb1db43d5839c7dacdcf2d974b2a6740bba20f09fb32ea9a167e412973b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-a0da5--to-Implementation-via-chat-chromium/chat.png": "3787b581a075429b8899ae01c5bfbd7a88de17239dce8a5914e57cb376772c60",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/reload.png": "13e84d75d5ec15ec643a0757322233cc017abe0c4e5bb20852c41577d30bb88c",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/panel.png": "f470038825495a4abf557486d815de198c76c0043fe24dbe131bc6f2e120e030",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-f8b78--to-Implementation-via-chat-mobile-chrome/chat.png": "89a5990c407abfce71a30284399c9544a3aac0e3d7969e6c5c65a1b32af34c1c",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/reload.png": "e5e78b72a1660e2e3e13fd7187cd7516ddc76f144efd79ba6263e8b4941d2af0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt": "69a162f3f82643a216c457ffc1c474647b569e035c8fb6b598b47dc2a3d1ce67"
    },
    "resolution": "Updated only the snapshot test transport. Reran the nine focused suites and retained browser evidence for unchanged production and E2E inputs."
  },
  {
    "id": "retry",
    "attempt": 3,
    "revision": "aecf34e88828b9f4aba5a5b285e56ec1fb86c12e",
    "digest": "fdc018bb1579d568bee9dc52e6fff9fc2766e29c52ec2081ab867c6697195a0c",
    "observed": "The first POST received a controlled WIP refusal. The task stayed on Plan with its edit and no marker. One retry reached Implementation.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt"
    ],
    "review": {
      "desktop/refusal": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/refusal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error identified the WIP limit and Enter retried from the same panel.",
        "visual_verdict": "pass",
        "visual": "The lower-left toast leaves the plan and retry button visible."
      },
      "phone/refusal": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/refusal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The refusal left the existing action available for a second tap.",
        "visual_verdict": "pass",
        "visual": "The error fits at the bottom, clear of the plan text and toolbar."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt": "7660604928c4c64b06d3fe7f8d2f947e48e4a5e21bd50f144e45b76fccb0de54",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt": "3ceac825dc3f277b16769cdfc2092b97bbaf784d918cbdb59f5221ec945888b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-9d20a-to-Implementation-via-panel-chromium/refusal.png": "ee06beb47ea937fc29f25e3d58d3188edc5526ce6cb38d9d248390792c6fd008",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-b9bec-to-Implementation-via-panel-mobile-chrome/refusal.png": "60209543590fdd3e5a4b5f288cd47b619ded42b066d9c5902571749003ad173e",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt": "69a162f3f82643a216c457ffc1c474647b569e035c8fb6b598b47dc2a3d1ce67"
    },
    "resolution": "Updated only the snapshot test transport. Reran the nine focused suites and retained browser evidence for unchanged production and E2E inputs."
  },
  {
    "id": "compatibility",
    "attempt": 3,
    "revision": "aecf34e88828b9f4aba5a5b285e56ec1fb86c12e",
    "digest": "fdc018bb1579d568bee9dc52e6fff9fc2766e29c52ec2081ab867c6697195a0c",
    "observed": "Direct delivery remained available with no eligible successor. Existing agent launch, upload and draft checks passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/adjacent.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt"
    ],
    "review": {
      "desktop/direct": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-5c76e-tays-disabled-after-refresh-chromium/direct.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current session received a single implementation message.",
        "visual_verdict": "pass",
        "visual": "The message and disabled toolbar action are visible in adjacent panes."
      },
      "phone/direct": {
        "capture": "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-aa2d2-ains-disabled-after-refresh-mobile-chrome/direct.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening Plan showed the sent state without an extra confirmation.",
        "visual_verdict": "pass",
        "visual": "The plan and disabled split button fit the phone width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/unit2.txt": "2fa57e13ea9ed885581803134acf6ad3b6a5bb4b1f98efd8ea195c0b0886fa35",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/adjacent.txt": "19fcb3b10441c7442573c96838ff94a46470f584edbe5bec02180f44dc476603",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new.txt": "7660604928c4c64b06d3fe7f8d2f947e48e4a5e21bd50f144e45b76fccb0de54",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new.txt": "3ceac825dc3f277b16769cdfc2092b97bbaf784d918cbdb59f5221ec945888b0",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/chromium-new/task-plan-toolbar-implemen-5c76e-tays-disabled-after-refresh-chromium/direct.png": "29104b39bec1b3e5dbc26d1c831b6b6bfc1a9b22e4b466df725e30496fd0a90e",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/mobile-chrome-new/task-mobile-plan-toolbar-i-aa2d2-ains-disabled-after-refresh-mobile-chrome/direct.png": "1b71b0ba7c30c779eb36833828e052c39ab05644971b3ea432f2c429442f9fad",
      "~/.cache/kdev-control/runs/implement-c3d09b78/delivery/snapgreen.txt": "69a162f3f82643a216c457ffc1c474647b569e035c8fb6b598b47dc2a3d1ce67"
    },
    "resolution": "Updated only the snapshot test transport. Reran the nine focused suites and retained browser evidence for unchanged production and E2E inputs."
  }
]
```
