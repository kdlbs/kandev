---
id: "01-completion"
specification_version: 1
title: "Align completion guidance with turn gates"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.7
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.8
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.9
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
---

# Task 01: Align completion guidance with turn gates

## Summary

Generate one current step name and effective policy for Task and Office.
Use the [Feature workflow examples](plan.md#agent-prompt-examples) as fixtures
and repeat with renamed steps to rule out name-based logic.
Reflect eligibility in settings and leave routing and explicit-call receipts intact.
Cover every locale and check public workflow guidance for outdated instructions.

## In scope

Follow the linked design for the cases below. Start by reproducing the first
failure with a focused regression. Extend existing fixtures where possible.

Inject only a short outbound section at SessionManager.callAgentctlPrompt.
Do not depend on first-turn or context-reset checks. Preserve passthrough,
user history, and conditional tool registration wording. Settings keep
hasCompletionMove for structural checks and use separate draft eligibility.
No move and no policy keeps the trigger disabled, with the destination editable.
Signal-gated `disable_plan_mode` cleanup still needs an owner signal when no
move target is reachable, and guidance must say that the signal does not move
the task. Exercise approval, self and boundary moves. Update workflow-tips
and all locales.

## Out of scope

No workflow migration, automatic task movement or ownership relaxation.

## Acceptance

- Manual Analysis names its policy, tells the agent to wait and causes no completion warning or movement. Discovery stays conditional.
- The current policy and recipient authority refresh on every managed dispatch. A verified owner gets a signal instruction for a reachable gated move or a gated `disable_plan_mode` action, even when no move target is reachable; cleanup-only guidance does not imply task movement. A valid move signal moves once. Existing owner, question and duplicate guards hold.
- Inactive choice remains visible, manual action works and the signal choice returns on restoration.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-01 Workflow settings, Analysis

```text
Desktop   [Agent signal (inactive)]   [Stay here v]
Phone     [Agent signal (inactive)]
          [Stay here v]
Restored  [Agent signal v]            [Next step v]
```

For .7 and .8, keep destination editable, indicate inactivity in text and
restore the saved trigger when eligible. Keep the manual action in the task
composer. On phone stack controls in the existing scrolling settings sheet.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/models_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/completion_guidance_test.go",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-completion-condition-control.tsx",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/web/components/settings/workflow-step-rules.test.ts",
    "apps/web/components/settings/workflow-step-editor.test.tsx",
    "apps/web/e2e/tests/workflow/completion-guidance.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-completion-guidance.spec.ts",
    "apps/backend/config/prompts/kandev-context.md",
    "apps/backend/config/prompts/office-context.md",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/sysprompt/builtin_packages.go",
    "apps/backend/internal/sysprompt/completion_policy_test.go",
    "apps/backend/internal/workflow/models/terminal.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/orchestrator/steer.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "docs/public/workflow-tips.md",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "apps/backend/internal/agent/runtime/lifecycle/completion_guidance_test.go",
    "apps/backend/internal/mcp/handlers/completion_guidance.go",
    "apps/backend/internal/mcp/handlers/completion_guidance_test.go",
    "apps/backend/internal/sysprompt/completion_policy.go",
    "apps/backend/internal/workflow/models/completion_guidance.go",
    "apps/web/e2e/tests/workflow/completion-guidance-helpers.ts",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_test.go",
    "apps/backend/internal/orchestrator/fresh_start_submission_test.go",
    "apps/backend/internal/orchestrator/service_step_signal_test.go",
    "apps/backend/internal/orchestrator/task_operations_test.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go"
  ],
  "scenarios": [
    {
      "id": "manual",
      "ac": ["AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.7"],
      "owner": "01-completion",
      "setup": "Analysis with initial session, signal flag true and only auto start",
      "action": "Ask a question, resume, and re-enter from a gated step in Task and Office",
      "expected": "No completion imperative, pending warning, ownership error or automated move. Discovery stays conditional.",
      "check": "completion_guidance_test.go TestCompletionGuidance captures bound prompts and transition history",
      "surfaces": []
    },
    {
      "id": "gated",
      "ac": ["AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.7"],
      "owner": "01-completion",
      "setup": "First previous, last next, final return, missing target, blocking self, guarded fallthrough, signal-gated disable_plan_mode without a move target, PR/CI/approval conditions with and without gating, PR/approval/child events alone",
      "action": "End a turn, then signal from eligible, stale and waiting sessions",
      "expected": "Reachable gated moves and gated cleanup actions request signals only from verified owners; cleanup-only signals do not imply movement. Event guidance names the trigger. Conditions remain effective. No phantom edge waits or moves. Explicit call advances stays configuration-only.",
      "check": "models_test.go TestWorkflowStepAdvancesOnTurnComplete and TestCompletionGuidance",
      "surfaces": []
    },
    {
      "id": "policy-context",
      "ac": ["AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.9"],
      "owner": "01-completion",
      "setup": "Task and Office with the seven Feature steps, renamed steps, ambiguous targets and failed lookups",
      "action": "Capture Task and Office launch, direct and queued dispatch, resume, auto-start, peer, mid-turn steer and reconnect retry, including Backlog moving to Analysis on turn start and Review returning to Analysis",
      "expected": "Exactly one current outbound policy, escaped names, no stale imperative or visible history change. Unknown authority withholds guidance to signal. Passthrough is unchanged.",
      "check": "TestCompletionPolicyContext checks both templates, escaped names and size budgets. TestCompletionGuidance checks dispatch, routing and conditional discovery.",
      "surfaces": []
    },
    {
      "id": "settings",
      "ac": [
        "AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.7",
        "AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.8"
      ],
      "owner": "01-completion",
      "setup": "Saved signal with automatic destination",
      "action": "Remove the destination, save, reload, answer in chat and restore destination and compare inactive states for approval, self, first previous and last next",
      "expected": "Inactive choice remains visible, manual action works and the signal choice returns on restoration.",
      "check": "workflow-step-rules.test.ts and workflow-step-editor.test.tsx plus both completion-guidance specs with draft and model parity fixtures",
      "surfaces": [
        "desktop/inactive",
        "desktop/manual-chat",
        "desktop/restored",
        "phone/inactive",
        "phone/manual-chat",
        "phone/restored"
      ]
    },
    {
      "id": "repair-owner",
      "ac": [
        "AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.7",
        "AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.9"
      ],
      "owner": "01-completion",
      "setup": "Review & QA belongs to initial session, implementer handles repairs",
      "action": "Resolve a stored Review owner and repair recipient, then return the reviewer to Analysis. Exercise ordinary and steered command frames and a settled retry with changed guidance.",
      "expected": "Only verified reviewer receives the signal instruction. Implementer sees another owner and no signal request. Stale or unverified entry cannot signal.",
      "check": "TestCompletionGuidanceStoredRoute, TestCompletionGuidanceCommandFrames and TestCompletionGuidanceSettledReplay exercise route storage, outbound frames and admission.",
      "surfaces": []
    }
  ]
}
```

## Verification

Retain sanitized prompt excerpts for each policy alongside transition history.
Compare explicit signal then manual in the same session. Check both direct
messages and automatic step entry. No extra rendered view is needed for .9.

A stale instruction can survive a step change. Capture the effective prompt after resume and prove a genuine gated move still waits for a signal.
Record command output and the observed invariant for each scenario. Include
new and changed inputs before collecting receipts. Capture and inspect each named viewport state privately. Run managed browser checks after installing dependencies once per workspace.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/workflow/models ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/sysprompt ./internal/mcp/handlers ./internal/mcp/server ./internal/agentctl/server/api -run 'TestWorkflowStepAdvancesOnTurnComplete|TestCompletionGuidance|TestCompletionPolicyContext|TestCompletionPolicyDispatch|Test.*StepComplete' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/workflow-step-rules.test.ts components/settings/workflow-step-editor.test.tsx)
(cd apps/web && pnpm e2e:run --project=chromium e2e/tests/workflow/completion-guidance.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome e2e/tests/workflow/mobile-completion-guidance.spec.ts)
```

## Files likely touched

- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/workflow/models/models_test.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/completion_guidance_test.go`
- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/web/components/settings/workflow-step-rules-editor.tsx`
- `apps/web/components/settings/workflow-completion-condition-control.tsx`
- `apps/web/components/settings/workflow-step-rules.ts`
- `apps/web/components/settings/workflow-step-rules.test.ts`
- `apps/web/e2e/tests/workflow/completion-guidance.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-completion-guidance.spec.ts`
- `apps/backend/config/prompts/kandev-context.md`
- `apps/backend/config/prompts/office-context.md`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/sysprompt/builtin_packages.go`
- `apps/backend/internal/sysprompt/completion_policy_test.go`
- `apps/backend/internal/workflow/models/terminal.go`
- `apps/backend/internal/mcp/handlers/step_completion_entry.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/orchestrator/steer.go`
- `apps/backend/internal/orchestrator/completion_verification.go`
- `docs/public/workflow-tips.md`
- `apps/web/src/locales/en/workflows.json`
- `apps/web/src/locales/fr/workflows.json`
- `apps/web/src/locales/ja/workflows.json`
- `apps/web/src/locales/ko/workflows.json`
- `apps/web/src/locales/pseudo/workflows.json`
- `apps/web/src/locales/pt-pt/workflows.json`
- `apps/web/src/locales/zh-cn/workflows.json`
- `apps/web/src/locales/zh-hk/workflows.json`
- `apps/web/src/locales/zh-tw/workflows.json`
- `apps/backend/internal/agent/runtime/lifecycle/completion_guidance_test.go`
- `apps/backend/internal/mcp/handlers/completion_guidance.go`
- `apps/backend/internal/mcp/handlers/completion_guidance_test.go`
- `apps/backend/internal/sysprompt/completion_policy.go`
- `apps/backend/internal/workflow/models/completion_guidance.go`
- `apps/web/e2e/tests/workflow/completion-guidance-helpers.ts`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_profile_test.go`
- `apps/backend/internal/orchestrator/fresh_start_submission_test.go`
- `apps/backend/internal/orchestrator/service_step_signal_test.go`
- `apps/backend/internal/orchestrator/task_operations_test.go`
- `apps/backend/internal/agent/runtime/agentctl/agent.go`
- `apps/backend/internal/agentctl/server/api/agent.go`
- `apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go`

## Dependencies

None

## Risks

A stale instruction can survive a step change. Capture the effective prompt after resume and prove a genuine gated move still waits for a signal.

## Parallelism

parallel-safe

## Inputs

[Requirement](../../specs/tasks/requirements/workflow-explicit-completion-signal.md) and [design](../../specs/tasks/system-design/workflow-explicit-completion-signal.md). See scenario inputs for the code and tests.

## Results

```json
[
  {
    "id": "manual",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "18c0d2228d55469e96a50e9e5adb9b56166c1c98d1ad7d18e347458db1dc71df",
    "observed": "Manual Analysis with a saved flag had requested completion. The corrected eligibility and stored-prompt checks pass. The manual composer action remains visible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "gated",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "18c0d2228d55469e96a50e9e5adb9b56166c1c98d1ad7d18e347458db1dc71df",
    "observed": "Reachable next, boundary, approval and self-target tests passed. Existing engine and handler tests covered consumed and duplicate signals. The original async wording check failed and passed after restoring explicit transition proof.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "policy-context",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "18c0d2228d55469e96a50e9e5adb9b56166c1c98d1ad7d18e347458db1dc71df",
    "observed": "The dispatch resolver refreshed a reused session and left passthrough input alone. Named policy checks passed for owner, non-owner, unknown, manual, automatic, event and final states. The older discovery assertion was moved to the outbound owner test and the rerun passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "settings",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "18c0d2228d55469e96a50e9e5adb9b56166c1c98d1ad7d18e347458db1dc71df",
    "observed": "Desktop and mobile Chromium showed Agent signal (inactive) and the manual action. Selecting next step restored the original trigger and the API returned move_to_next.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "repair-owner",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "18c0d2228d55469e96a50e9e5adb9b56166c1c98d1ad7d18e347458db1dc71df",
    "observed": "The committed Review route denied the implementer an imperative during a repair. Owner-only discovery and stale entry checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "manual",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "f96c61c2d23e83bd18ba43524f3a733ce8e1491a109fffe8d266a3017dd583ac",
    "observed": "Manual eligibility, stored Review to Analysis dispatch and the existing desktop and phone Analysis views agree. Manual steps suppress the signal request.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass",
    "resolution": "The first continuation test lacked a committed owner. The routed fixture now checks both matching and changed owner epochs. The handler and process reruns supersede the earlier run. Retained earlier browser evidence for unchanged visible states."
  },
  {
    "id": "gated",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "f96c61c2d23e83bd18ba43524f3a733ce8e1491a109fffe8d266a3017dd583ac",
    "observed": "The engine kept its signal gate on plan mode cleanup. Both directions of guarded neighbor fallthrough passed in Go and Settings. Existing signal and handler suites passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass",
    "resolution": "The first continuation test lacked a committed owner. The routed fixture now checks both matching and changed owner epochs. The handler and process reruns supersede the earlier run. Retained earlier browser evidence for unchanged visible states."
  },
  {
    "id": "policy-context",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "f96c61c2d23e83bd18ba43524f3a733ce8e1491a109fffe8d266a3017dd583ac",
    "observed": "The wire probe preserved /model and steered /compact. ACP confirmed the model command. Replaying a settled submission with changed workflow text succeeded and a changed user message still conflicted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass",
    "resolution": "The first continuation test lacked a committed owner. The routed fixture now checks both matching and changed owner epochs. The handler and process reruns supersede the earlier run. Retained earlier browser evidence for unchanged visible states."
  },
  {
    "id": "settings",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "f96c61c2d23e83bd18ba43524f3a733ce8e1491a109fffe8d266a3017dd583ac",
    "observed": "The Settings and renderer rerun passed, including guarded boundary moves. Prior desktop and phone captures cover the unchanged inactive and restored controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass",
    "resolution": "The first continuation test lacked a committed owner. The routed fixture now checks both matching and changed owner epochs. The handler and process reruns supersede the earlier run. Retained earlier browser evidence for unchanged visible states."
  },
  {
    "id": "repair-owner",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "f96c61c2d23e83bd18ba43524f3a733ce8e1491a109fffe8d266a3017dd583ac",
    "observed": "The stored Review route, two sessions and stamped turns produced an owner instruction and a repair warning. Moving the same task to Analysis refreshed the reviewer to manual guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/workflow.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt"
    ],
    "verdict": "pass",
    "resolution": "The first continuation test lacked a committed owner. The routed fixture now checks both matching and changed owner epochs. The handler and process reruns supersede the earlier run. Retained earlier browser evidence for unchanged visible states."
  },
  {
    "id": "manual",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "82c5ca68355a560a41433fd0ccf73971455a095e75d970cf5f7d6f3f5160869b",
    "observed": "Current focused Go and browser runs passed; desktop and phone E2E each passed all four workflow, Task and Office journeys.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "gated",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "82c5ca68355a560a41433fd0ccf73971455a095e75d970cf5f7d6f3f5160869b",
    "observed": "Reachable, guarded and event-driven completion policy tests passed; the desktop and phone workflow cases also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "policy-context",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "82c5ca68355a560a41433fd0ccf73971455a095e75d970cf5f7d6f3f5160869b",
    "observed": "Focused Go checks passed for current dispatch and command frames; both browser projects passed after the capture instrumentation change.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "settings",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "82c5ca68355a560a41433fd0ccf73971455a095e75d970cf5f7d6f3f5160869b",
    "observed": "Settings and rich-output renderer tests passed (32 tests); desktop and phone E2E each passed all four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "repair-owner",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "82c5ca68355a560a41433fd0ccf73971455a095e75d970cf5f7d6f3f5160869b",
    "observed": "Stored route, owner and command-frame tests passed in the focused Go run; desktop and phone suites each passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "manual",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "a5663767644662eb65b47541b81f666bf8be881ca4fec020920cdf42a93b7170",
    "observed": "The final focused Go run and formatted desktop and phone E2E runs passed; both browser projects passed all four journeys.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "gated",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "a5663767644662eb65b47541b81f666bf8be881ca4fec020920cdf42a93b7170",
    "observed": "Reachable, guarded and event-driven completion tests passed in Go; final desktop and phone E2E runs each passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "policy-context",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "a5663767644662eb65b47541b81f666bf8be881ca4fec020920cdf42a93b7170",
    "observed": "The final focused Go run passed dispatch and command-frame checks. Formatted desktop and phone E2E runs each passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "settings",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "a5663767644662eb65b47541b81f666bf8be881ca4fec020920cdf42a93b7170",
    "observed": "Settings and rich-output renderer tests passed (32 tests); the final desktop and phone E2E runs each passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "repair-owner",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "a5663767644662eb65b47541b81f666bf8be881ca4fec020920cdf42a93b7170",
    "observed": "Stored route, owner and command-frame tests passed in the final Go run; both browser projects passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "manual",
    "attempt": 5,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "c678d79c8183cb6a19582ad11213dc368eebed1d43541ad5f97205ce733fe680",
    "observed": "The focused Go run and final formatted desktop and phone E2E runs passed; both browser projects passed all four journeys.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "gated",
    "attempt": 5,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "c678d79c8183cb6a19582ad11213dc368eebed1d43541ad5f97205ce733fe680",
    "observed": "Reachable, guarded and event-driven completion tests passed in Go; final desktop and phone E2E runs each passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "policy-context",
    "attempt": 5,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "c678d79c8183cb6a19582ad11213dc368eebed1d43541ad5f97205ce733fe680",
    "observed": "The final focused Go run passed dispatch and command-frame checks. Desktop and phone E2E helper refactors passed all four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "settings",
    "attempt": 5,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "c678d79c8183cb6a19582ad11213dc368eebed1d43541ad5f97205ce733fe680",
    "observed": "Settings and rich-output renderer tests passed (78 tests); final desktop and phone E2E runs each passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt": "df5feadd1157231dc03e34618859d7755670970bac48ac4671cb1339ffa4f2ac",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png": "2d4fe42dcd718a7d6eed74ea7753a8eaffb74b533f1faa604d1a1657efd6e42e",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png": "e163002c98726ea2e01305d0918c678435c3441894fa8de4fa72ecca15d38e04",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png": "df1dc2d57438235b7ecce7aa327050ef625f4a35e419e50ff042e65d2cceeadb",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png": "459cf5b0ca542e1a8b1b6a087b60ff8d4e290c3ab7b6b84b3144a7d336130bfa",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png": "4d017d66a618612549589a7dc48d11772c60ac3383cce373d34b6ec38ef8e78d",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png": "b446cf871c61c76d5bcc36a3dca2cbcc85aba269321aa785400e7cd7291e7e7d"
    },
    "review": {
      "desktop/inactive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved trigger is described as inactive and the destination remains editable.",
        "visual_verdict": "pass",
        "visual": "The inactive label fits beside the workflow controls."
      },
      "desktop/manual-chat": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual implementation remains available from Analysis without a completion signal.",
        "visual_verdict": "pass",
        "visual": "The manual action is visible above the composer."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choosing a destination reactivates the saved condition.",
        "visual_verdict": "pass",
        "visual": "The condition and destination stay legible in the editor."
      },
      "phone/inactive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved trigger is described as inactive and the destination remains editable.",
        "visual_verdict": "pass",
        "visual": "The inactive label fits beside the workflow controls."
      },
      "phone/manual-chat": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual implementation remains available from Analysis without a completion signal.",
        "visual_verdict": "pass",
        "visual": "The manual action is visible above the composer."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choosing a destination reactivates the saved condition.",
        "visual_verdict": "pass",
        "visual": "The condition and destination stay legible in the editor."
      }
    }
  },
  {
    "id": "repair-owner",
    "attempt": 5,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "c678d79c8183cb6a19582ad11213dc368eebed1d43541ad5f97205ce733fe680",
    "observed": "Stored route, owner and command-frame tests passed in the focused Go run; both final browser projects passed four cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "manual",
    "attempt": 6,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "aff3e39aa4d64e96b7e9ebab1b9a21447299f45f94952f544e60615a4b21bfff",
    "observed": "The current Analysis journey remained manual. Fresh workflow, lifecycle, orchestrator and prompt-policy tests passed; desktop and phone workflow guidance E2E cases passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/settings-vitest.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/settings-vitest.log": "6d7550fca3b3f27d867ac61c2b8100a45ea4f2a68b18efd556535929041fb864",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log": "8d3ad923dcc31e1a40f72f830b0f2c290a741eaf1523ceb83df934683a2bfcc9"
    },
    "verdict": "pass"
  },
  {
    "id": "gated",
    "attempt": 6,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "aff3e39aa4d64e96b7e9ebab1b9a21447299f45f94952f544e60615a4b21bfff",
    "observed": "Workflow completion tests preserved the explicit-signal gate and conditional movement; desktop and phone workflow guidance journeys passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log": "8d3ad923dcc31e1a40f72f830b0f2c290a741eaf1523ceb83df934683a2bfcc9"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-context",
    "attempt": 6,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "aff3e39aa4d64e96b7e9ebab1b9a21447299f45f94952f544e60615a4b21bfff",
    "observed": "Fresh lifecycle, orchestrator and MCP policy-context/dispatch tests passed, with desktop and phone workflow guidance E2E passing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log": "8d3ad923dcc31e1a40f72f830b0f2c290a741eaf1523ceb83df934683a2bfcc9"
    },
    "verdict": "pass"
  },
  {
    "id": "settings",
    "attempt": 6,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "aff3e39aa4d64e96b7e9ebab1b9a21447299f45f94952f544e60615a4b21bfff",
    "observed": "Both settings Vitest files passed all 20 tests. Desktop and phone workflow E2E passed; retained captures show the inactive setting, manual action and restored signal condition.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/settings-vitest.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log"
    ],
    "review": {
      "desktop/inactive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved trigger is described as inactive and the destination remains editable.",
        "visual_verdict": "pass",
        "visual": "The inactive label fits beside the workflow controls."
      },
      "desktop/manual-chat": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual implementation remains available from Analysis without a completion signal.",
        "visual_verdict": "pass",
        "visual": "The manual action is visible above the composer."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choosing a destination reactivates the saved condition.",
        "visual_verdict": "pass",
        "visual": "The condition and destination stay legible in the editor."
      },
      "phone/inactive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved trigger is described as inactive and the destination remains editable.",
        "visual_verdict": "pass",
        "visual": "The inactive label fits beside the workflow controls."
      },
      "phone/manual-chat": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual implementation remains available from Analysis without a completion signal.",
        "visual_verdict": "pass",
        "visual": "The manual action is visible above the composer."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choosing a destination reactivates the saved condition.",
        "visual_verdict": "pass",
        "visual": "The condition and destination stay legible in the editor."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/settings-vitest.log": "6d7550fca3b3f27d867ac61c2b8100a45ea4f2a68b18efd556535929041fb864",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log": "8d3ad923dcc31e1a40f72f830b0f2c290a741eaf1523ceb83df934683a2bfcc9",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png": "2d4fe42dcd718a7d6eed74ea7753a8eaffb74b533f1faa604d1a1657efd6e42e",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png": "e163002c98726ea2e01305d0918c678435c3441894fa8de4fa72ecca15d38e04",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png": "df1dc2d57438235b7ecce7aa327050ef625f4a35e419e50ff042e65d2cceeadb",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png": "459cf5b0ca542e1a8b1b6a087b60ff8d4e290c3ab7b6b84b3144a7d336130bfa",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png": "4d017d66a618612549589a7dc48d11772c60ac3383cce373d34b6ec38ef8e78d",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png": "b446cf871c61c76d5bcc36a3dca2cbcc85aba269321aa785400e7cd7291e7e7d"
    },
    "verdict": "pass"
  },
  {
    "id": "repair-owner",
    "attempt": 6,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "aff3e39aa4d64e96b7e9ebab1b9a21447299f45f94952f544e60615a4b21bfff",
    "observed": "Stored route/owner guidance and command-frame regressions passed in backend tests; desktop and phone workflow guidance journeys passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-go.log": "8d3ad923dcc31e1a40f72f830b0f2c290a741eaf1523ceb83df934683a2bfcc9"
    },
    "verdict": "pass"
  },
  {
    "id": "manual",
    "attempt": 7,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "ad89e37d144f4fab49a9e59f3c738c0d852a37cde22315d81fd6ff89434932d6",
    "observed": "Manual Analysis remains manual; focused workflow tests and desktop/mobile completion-guidance E2E pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log": "f405f655fae93b75d962ddbe7d086adbbe4e8375ddb0087ea4d81edff3498482",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log": "0a1d091e5327a0f15472f4bb4e6bdde9aba8b36b38e65b7b580dd093b89a2a7d",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log": "0dab2beaff1ec3ed816b05e6320ce2fbed3439aa61aeec382cebc8e173c022d3"
    },
    "verdict": "pass"
  },
  {
    "id": "gated",
    "attempt": 7,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "ad89e37d144f4fab49a9e59f3c738c0d852a37cde22315d81fd6ff89434932d6",
    "observed": "Signal-gated completion, guarded eligibility and desktop/mobile completion-guidance tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log": "f405f655fae93b75d962ddbe7d086adbbe4e8375ddb0087ea4d81edff3498482",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log": "0a1d091e5327a0f15472f4bb4e6bdde9aba8b36b38e65b7b580dd093b89a2a7d",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log": "0dab2beaff1ec3ed816b05e6320ce2fbed3439aa61aeec382cebc8e173c022d3"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-context",
    "attempt": 7,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "ad89e37d144f4fab49a9e59f3c738c0d852a37cde22315d81fd6ff89434932d6",
    "observed": "Slash commands remain unprefixed, guidance stays outside the durable prompt identity, and owner/policy dispatch tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log": "f405f655fae93b75d962ddbe7d086adbbe4e8375ddb0087ea4d81edff3498482",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log": "0a1d091e5327a0f15472f4bb4e6bdde9aba8b36b38e65b7b580dd093b89a2a7d",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log": "0dab2beaff1ec3ed816b05e6320ce2fbed3439aa61aeec382cebc8e173c022d3"
    },
    "verdict": "pass"
  },
  {
    "id": "settings",
    "attempt": 7,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "ad89e37d144f4fab49a9e59f3c738c0d852a37cde22315d81fd6ff89434932d6",
    "observed": "Quorum fallback and empty-target eligibility now match backend rules; 22 Settings tests, typecheck and desktop/mobile E2E pass. Existing UI captures were reused because the rendered views are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/settings-vitest.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/typecheck.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log"
    ],
    "review": {
      "desktop/inactive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved trigger is described as inactive and the destination remains editable.",
        "visual_verdict": "pass",
        "visual": "The inactive label fits beside the workflow controls."
      },
      "desktop/manual-chat": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual implementation remains available from Analysis without a completion signal.",
        "visual_verdict": "pass",
        "visual": "The manual action is visible above the composer."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choosing a destination reactivates the saved condition.",
        "visual_verdict": "pass",
        "visual": "The condition and destination stay legible in the editor."
      },
      "phone/inactive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved trigger is described as inactive and the destination remains editable.",
        "visual_verdict": "pass",
        "visual": "The inactive label fits beside the workflow controls."
      },
      "phone/manual-chat": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual implementation remains available from Analysis without a completion signal.",
        "visual_verdict": "pass",
        "visual": "The manual action is visible above the composer."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Choosing a destination reactivates the saved condition.",
        "visual_verdict": "pass",
        "visual": "The condition and destination stay legible in the editor."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log": "f405f655fae93b75d962ddbe7d086adbbe4e8375ddb0087ea4d81edff3498482",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/settings-vitest.log": "1c54a60022b8b88d7e077bddfb841533861d317b32f81bc13496d2bb31e28de4",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/typecheck.log": "33932751c4440a5c32de2a9655b7712a3a98c36a8dd3adb0cda77a24b2e99688",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log": "0a1d091e5327a0f15472f4bb4e6bdde9aba8b36b38e65b7b580dd093b89a2a7d",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log": "0dab2beaff1ec3ed816b05e6320ce2fbed3439aa61aeec382cebc8e173c022d3",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/inactive.png": "2d4fe42dcd718a7d6eed74ea7753a8eaffb74b533f1faa604d1a1657efd6e42e",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/manual-chat.png": "e163002c98726ea2e01305d0918c678435c3441894fa8de4fa72ecca15d38e04",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop/workflow-completion-guidan-7af0c-nalysis-gains-a-destination-chromium/restored.png": "df1dc2d57438235b7ecce7aa327050ef625f4a35e419e50ff042e65d2cceeadb",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/inactive.png": "459cf5b0ca542e1a8b1b6a087b60ff8d4e290c3ab7b6b84b3144a7d336130bfa",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/manual-chat.png": "4d017d66a618612549589a7dc48d11772c60ac3383cce373d34b6ec38ef8e78d",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/phone/workflow-mobile-completion-bf7c6-nalysis-gains-a-destination-mobile-chrome/restored.png": "b446cf871c61c76d5bcc36a3dca2cbcc85aba269321aa785400e7cd7291e7e7d"
    },
    "verdict": "pass"
  },
  {
    "id": "repair-owner",
    "attempt": 7,
    "resolution": "Reran verification after the review fixes in 0e216a0.",
    "revision": "0e216a060c4e1b45b7abc8214519783ffa14a32b",
    "digest": "ad89e37d144f4fab49a9e59f3c738c0d852a37cde22315d81fd6ff89434932d6",
    "observed": "Owner-only signal guidance and stored-route dispatch checks pass, along with desktop/mobile workflow E2E.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task01-workflow-go.log": "f405f655fae93b75d962ddbe7d086adbbe4e8375ddb0087ea4d81edff3498482",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/commands.txt": "ee295b197b85e4a1322bd9492e7c1654acea64efa51662a8ddf97dc52cc5637c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/desktop-e2e.log": "0a1d091e5327a0f15472f4bb4e6bdde9aba8b36b38e65b7b580dd093b89a2a7d",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-28/mobile-e2e.log": "0dab2beaff1ec3ed816b05e6320ce2fbed3439aa61aeec382cebc8e173c022d3"
    },
    "verdict": "pass"
  }
]
```
