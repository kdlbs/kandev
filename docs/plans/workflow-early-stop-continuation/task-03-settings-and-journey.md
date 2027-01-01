---
id: "03-settings-and-journey"
specification_version: 1
title: "Settings and journey"
status: done
wave: 3
depends_on:
  - "01-step-policy"
  - "02-continue-and-ask"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-EARLY-STOP-001
  - REQ-TASKS-WORKFLOW-EARLY-STOP-003
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.1
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.2
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.4
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.5
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.2
  - AC-TASKS-WORKFLOW-EARLY-STOP-003.3
system_design:
  - ../../specs/tasks/system-design/workflow-early-stop.md
---

# Task 03: Settings and journey

## Summary

Add the option to step settings on desktop and phone, document it, and prove the complete
journey in the browser.

## In scope

- The option row, its controls, dirty state, duplication, and all locales.
- Public documentation for the option and the portable field.
- The PR release highlight for the capability.
- The integrated journey.

## Out of scope

- New chat components and template defaults.

## Acceptance

- A user can add, change and remove the option, and it survives a reload.
- The browser shows one numbered continuation, then the limit message.

## UI mocks

Match the approved task-local UI-01, UI-02 and UI-03 mocks reviewed during
implementation. The mock source and rendered mock images are excluded from this
repository change. The option is one row, the number comes before the recipient,
and phone controls wrap and have 44px touch targets. `AC-TASKS-WORKFLOW-EARLY-STOP-001.2`,
`001.5`, `003.2`, `003.3`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/go.mod",
    "apps/backend/internal/externalagent/apiv1/early_stop_nullable_test.go",
    "apps/backend/internal/externalagent/apiv1/oapi-codegen.yaml",
    "apps/backend/internal/mcp/handlers/settings_handlers_test.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers_test.go",
    "apps/backend/internal/orchestrator/initial_submission_recovery.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_auto_merge_test.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite_test.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/types.go",
    "apps/backend/internal/orchestrator/task_create_prompt.go",
    "apps/backend/internal/orchestrator/task_create_prompt_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_operations_test.go",
    "apps/backend/internal/task/handlers/message_handlers_queue_on_runtime_unavailable_test.go",
    "apps/backend/internal/task/handlers/message_handlers_queue_suspended.go",
    "apps/web/components/settings/workflow-card-actions.test.ts",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/backend/internal/orchestrator/early_stop_recipients_test.go",
    "apps/backend/internal/orchestrator/messagequeue/auto_merge.go",
    "apps/backend/internal/orchestrator/messagequeue/compaction_accumulator.go",
    "apps/backend/internal/orchestrator/messagequeue/compaction_scaling_test.go",
    "apps/backend/internal/orchestrator/messagequeue/merge.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_memory.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers_snapshot_test.go",
    ".changelog/pr-6573.json",
    "apps/backend/config/prompts/config-context.md",
    "apps/backend/config/workflows/loader.go",
    "apps/backend/config/workflows/loader_test.go",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/backendapp/plugins_workspace_admin.go",
    "apps/backend/internal/backendapp/plugins_workspace_admin_test.go",
    "apps/backend/internal/externalagent/apiv1/contract.gen.go",
    "apps/backend/internal/externalagent/apiv1/openapi.yaml",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_step_parity_test.go",
    "apps/backend/internal/mcp/server/config_handlers.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_events.go",
    "apps/backend/internal/orchestrator/early_stop.go",
    "apps/backend/internal/orchestrator/early_stop_prompt.go",
    "apps/backend/internal/orchestrator/early_stop_test.go",
    "apps/backend/internal/orchestrator/early_stop_worker.go",
    "apps/backend/internal/orchestrator/event_handlers_lifecycle_dispatch.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/message_meta.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/internal/settingscatalog/defaults_test.go",
    "apps/backend/internal/task/dto/converters.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/workflow_conditions_test.go",
    "apps/backend/internal/task/handlers/external_management_http.go",
    "apps/backend/internal/task/handlers/external_management_resources.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/handlers/workflow_conditions_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/workflow_early_stop.go",
    "apps/backend/internal/task/models/workflow_early_stop_test.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/defaults.go",
    "apps/backend/internal/task/repository/sqlite/session_early_stop.go",
    "apps/backend/internal/task/repository/sqlite/session_early_stop_test.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_template_early_stop_test.go",
    "apps/backend/internal/task/repository/sqlite/workspace_bootstrap.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/controller/workflow_conditions_test.go",
    "apps/backend/internal/workflow/models/early_stop.go",
    "apps/backend/internal/workflow/models/early_stop_test.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/workflow/repository/sqlite_test.go",
    "apps/backend/internal/workflow/repository/workflow_early_stop_test.go",
    "apps/backend/internal/workflow/repository/workspace_clone.go",
    "apps/backend/internal/workflow/repository/workspace_clone_test.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_apply_test.go",
    "apps/backend/internal/workflow/stepevents/stepevents.go",
    "apps/backend/internal/workflow/stepevents/stepevents_test.go",
    "apps/web/app/actions/workspaces.test.ts",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.ts",
    "apps/web/app/settings/workspace/workflow-duplication.test.ts",
    "apps/web/app/settings/workspace/workflow-duplication.ts",
    "apps/web/components/settings/workflow-card-actions.ts",
    "apps/web/components/settings/workflow-step-card-details.ts",
    "apps/web/components/settings/workflow-step-draft-equality.ts",
    "apps/web/components/settings/workflow-step-equality.test.ts",
    "apps/web/components/settings/workflow-step-equality.ts",
    "apps/web/components/settings/workflow-step-option-controls.tsx",
    "apps/web/components/settings/workflow-step-options-section.test.tsx",
    "apps/web/components/settings/workflow-step-options.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/pages/workflow-settings-page.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-early-stop.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-early-stop-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-early-stop.spec.ts",
    "apps/web/lib/api/domains/workflow-api.test.ts",
    "apps/web/lib/api/domains/workflow-api.ts",
    "apps/web/lib/settings-discovery/contract.generated.json",
    "apps/web/lib/ssr/mapper.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/ws/handlers/kanban.ts",
    "apps/web/lib/ws/handlers/workflows.ts",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/decisions/2026-12-31-continue-steps-that-stop-early.md",
    "docs/public/workflow-import-export.md",
    "docs/public/workflow-tips.md"
  ],
  "scenarios": [
    {
      "id": "option-controls",
      "ac": [
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.1",
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.2",
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.4",
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.5"
      ],
      "owner": "03-settings-and-journey",
      "setup": "A signal-gated step, a step without a signal, and a duplicated workflow",
      "action": "Add, edit, clear the number, change the recipient, duplicate and remove",
      "expected": "Defaults are 5 and the user; the option is offered only where it applies; duplicates keep it",
      "check": "Vitest component and duplication tests",
      "surfaces": []
    },
    {
      "id": "early-stop-journey",
      "ac": [
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.5",
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.2",
        "AC-TASKS-WORKFLOW-EARLY-STOP-003.3"
      ],
      "owner": "03-settings-and-journey",
      "setup": "A step with a limit of 1 set through the settings UI, and a mock agent that never signals",
      "action": "Start a task, let it stop twice, then reload",
      "expected": "One continuation labelled 1 of 1, then one limit message; the task stays on its step",
      "check": "Managed Playwright specs plus UI review",
      "surfaces": [
        "desktop/settings",
        "phone/settings",
        "desktop/conversation",
        "phone/conversation"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings app/settings/workspace && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/workflow/workflow-early-stop.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/workflow/mobile-workflow-early-stop.spec.ts)
git diff --check
```

## Files likely touched

- The web, locale and documentation inputs.

## Dependencies

- Tasks 01 and 02.

## Risks

- A browser run moves rendered mocks to `.pr-assets-history/`. Render them again to compare.

## Parallelism

`sequential`

## Inputs

- `workflow-step-options.ts`: `STEP_OPTIONS`, `AGENT_OPTIONS`; `continue-after-cancel` shows
  the `hasCompletionMove` condition.
- `workflow-step-option-controls.tsx`: `StepOptionControl`, `CountInput`, `FeederControl`.
  `CountInput` has no maximum yet.
- To find every mapper: `grep -rl completion_conditions apps/web --include=*.ts --exclude-dir=node_modules`.
- `workflow-cancel-completion.spec.ts` and its mobile pair: the journey pattern.
- `apps/web/LOCALIZATION.md`, before adding copy.

## Results

```json
[
  {
    "id": "option-controls",
    "attempt": 1,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "7927ffefbfeebb5d9d8685825b2fd03bbd7a5371a987adbe6f1aba8ff4414f87",
    "observed": "The focused settings and workspace test group passed: 412 files and 3,165 tests, including option editing, removal and workflow duplication.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/03-option-controls.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/03-option-controls.txt": "b76f7db603f9bc17c95b65260933bdf2e02cd198d7764537862e773f16678f81"
    },
    "verdict": "pass"
  },
  {
    "id": "early-stop-journey",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty worktree)",
    "digest": "not recorded for this historical attempt",
    "observed": "The first step turn completed, but the continuation did not start. The session stayed WAITING_FOR_INPUT and the durable workflow continuation remained in the queue with auto_run=true. Six desktop attempts reproduced the same state.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/03-early-stop-journey-failure.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/03-early-stop-journey-failure.txt": "8a429c4ce5cb268c38ae873d1d47205e3c06bc4620d61819488f01446061b345"
    },
    "verdict": "fail"
  },
  {
    "id": "early-stop-journey",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "7927ffefbfeebb5d9d8685825b2fd03bbd7a5371a987adbe6f1aba8ff4414f87",
    "observed": "The desktop and phone browser journeys both passed. Each showed one continuation followed by the limit message after reload, and the task stayed on its working step. Fresh captures were produced for desktop and phone settings and conversation states.",
    "resolution": "The early-stop queue drain now dispatches after the session-event completion guard releases, so the durable continuation starts and the configured limit flow completes.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/03-early-stop-journey-pass.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/03-early-stop-journey-pass.txt": "ce4932f2511e65924a953f5bcd32a5966ff0686536204471463797b1024f0986",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png": "5eb5185c26725f615447369c2331a1fc48d367aa91ffdb7e12c31aaf5100a3ed",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png": "b30e4f725e441c7de1da65fc7a931e2e9e16f3eeb3d410b49ea167d3892a4b42",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png": "dc7935c29b70c8f40ecbf7ed9fd2a2e00fe4f401e0fced299a5d0de5b1ee108a",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png": "8f7743f76340adc025917fb1b650f372263cd35584d190c45182c7e09a7b5134",
      "docs/plans/workflow-early-stop-continuation/evidence/03-review-fix-validation.txt": "b281d91aed2b70fa64729f4b955c81a8beacc24ebd9fb1a7dfee5cc906e2200a"
    },
    "review": {
      "desktop/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One row shows the setting, count, recipient and remove action.",
        "visual": "The row is legible in the desktop workflow step panel.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png"
      },
      "phone/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The setting description, count, recipient and remove action remain one clear control group.",
        "visual": "The count and recipient wrap below the description with phone-sized controls.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png"
      },
      "desktop/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The continuation and limit message appear in the existing conversation flow.",
        "visual": "Both messages remain readable in the desktop chat view.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png"
      },
      "phone/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The continuation and limit message appear in the existing conversation flow.",
        "visual": "Messages fit the phone conversation view without horizontal overflow.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png"
      }
    },
    "verdict": "pass"
  },
  {
    "id": "option-controls",
    "attempt": 2,
    "revision": "c5c6f05be2d9610a5195d51f65ae0770fe7bc278 (dirty worktree)",
    "digest": "cb4d5b9a726b650f86a837f336d29f7d6926371738a3c097408483203de474af",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/03-review-fix-validation.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/03-review-fix-validation.txt": "b281d91aed2b70fa64729f4b955c81a8beacc24ebd9fb1a7dfee5cc906e2200a"
    },
    "verdict": "pass",
    "observed": "The focused settings and workspace Vitest suite passed: 412 files and 3,165 tests.",
    "resolution": "Re-ran the focused settings and workspace suite against the current tree after the post-limit E2E assertion change."
  },
  {
    "id": "early-stop-journey",
    "attempt": 3,
    "revision": "c5c6f05be2d9610a5195d51f65ae0770fe7bc278 (dirty worktree)",
    "digest": "cb4d5b9a726b650f86a837f336d29f7d6926371738a3c097408483203de474af",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/03-review-fix-validation.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/03-review-fix-validation.txt": "b281d91aed2b70fa64729f4b955c81a8beacc24ebd9fb1a7dfee5cc906e2200a",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png": "5eb5185c26725f615447369c2331a1fc48d367aa91ffdb7e12c31aaf5100a3ed",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png": "b30e4f725e441c7de1da65fc7a931e2e9e16f3eeb3d410b49ea167d3892a4b42",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png": "dc7935c29b70c8f40ecbf7ed9fd2a2e00fe4f401e0fced299a5d0de5b1ee108a",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png": "8f7743f76340adc025917fb1b650f372263cd35584d190c45182c7e09a7b5134"
    },
    "verdict": "pass",
    "observed": "The desktop and phone managed journeys both passed with the post-limit continuation check. Each showed one agent marker, one continuation user-message bubble and one singular limit message, and remained on Working after reload.",
    "resolution": "The detached drain and positive direct-user marker checks prevent the ready-path deadlock and automated continuation reset. The browser check now reasserts the single continuation after the limit message appears.",
    "review": {
      "desktop/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One row shows the setting, count, recipient and remove action.",
        "visual": "The row is legible in the desktop workflow step panel.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png"
      },
      "phone/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The setting description, count, recipient and remove action remain one clear control group.",
        "visual": "The count and recipient wrap below the description with phone-sized controls.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png"
      },
      "desktop/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The continuation and limit message appear in the existing conversation flow.",
        "visual": "Both messages remain readable in the desktop chat view.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png"
      },
      "phone/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The continuation and limit message appear in the existing conversation flow.",
        "visual": "Messages fit the phone conversation view without horizontal overflow.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png"
      }
    }
  },
  {
    "id": "option-controls",
    "attempt": 3,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "f81dd0261835f495e0a0b282056a762744bb9066692f10e7afa24536b56be7ed",
    "observed": "Add, edit, bounds, recipient, removal, eligibility and duplication passed with the approved copy.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2"
    },
    "verdict": "pass"
  },
  {
    "id": "early-stop-journey",
    "attempt": 4,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "f81dd0261835f495e0a0b282056a762744bb9066692f10e7afa24536b56be7ed",
    "observed": "Desktop and phone showed one continuation with the step badge, then one limit message, and the task stayed on its step.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png": "429a0190d2787babdde8de69fa526639fff76ac5fe059f6ea1e27d139284d4ae",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png": "2837165b4d61955c459dafd64124c565ec975194ee7a22b532d149b258f67de7",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png": "5ed795a146511cbbc66fdb5135e2bb60e49a214755da5ddd80b334fa353bbc67",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png": "8df9c4d03c9295c63d8a875af55a637d2800b00a6e2a9139e3d049d73dc38d9a"
    },
    "verdict": "pass",
    "review": {
      "desktop/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The row reads as one sentence: up to N times, then ask whom.",
        "visual": "Matches UI-01 in layout, order and copy.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png"
      },
      "phone/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same sentence wraps without hiding a control.",
        "visual": "Matches UI-02; controls are at least 44px and nothing overflows.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png"
      },
      "desktop/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The badge names the step and the limit line says who acts next.",
        "visual": "Matches UI-03 with the existing workflow badge above the bubble.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png"
      },
      "phone/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same badge, prompt and limit line are visible without horizontal scrolling.",
        "visual": "Readable at phone width; the limit line wraps to two lines.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png"
      }
    }
  },
  {
    "id": "option-controls",
    "attempt": 4,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "6feb56b5ef83e296703cc2ae5c4f60f15d579804d8caea59fab3752600252254",
    "observed": "Settings/workspace Vitest passed: 412 files and 3,169 tests. Desktop and phone journey checks passed.",
    "resolution": "Reran option controls and journeys after the generated settings contract snapshot and API omission test changed scenario inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-03.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-03.txt": "b603ce6e6b2026f19ded9d9c0d30361de9a91a643c913ec0a01a8afee495502e"
    }
  },
  {
    "id": "early-stop-journey",
    "attempt": 5,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "6feb56b5ef83e296703cc2ae5c4f60f15d579804d8caea59fab3752600252254",
    "observed": "Desktop and phone journeys passed, showing one numbered continuation then the limit message and remaining on the working step after reload.",
    "resolution": "Reran the desktop and phone journeys after the generated settings contract snapshot and API omission test changed scenario inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-03.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-03.txt": "b603ce6e6b2026f19ded9d9c0d30361de9a91a643c913ec0a01a8afee495502e",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png": "429a0190d2787babdde8de69fa526639fff76ac5fe059f6ea1e27d139284d4ae",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png": "5ed795a146511cbbc66fdb5135e2bb60e49a214755da5ddd80b334fa353bbc67",
      "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png": "2837165b4d61955c459dafd64124c565ec975194ee7a22b532d149b258f67de7",
      "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png": "8df9c4d03c9295c63d8a875af55a637d2800b00a6e2a9139e3d049d73dc38d9a"
    },
    "review": {
      "desktop/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One row shows the setting, count, recipient and remove action.",
        "visual": "The row is legible in the desktop workflow step panel.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-settings.png"
      },
      "phone/settings": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The setting description, count, recipient and remove action remain one control group.",
        "visual": "The count and recipient wrap below the description with phone-sized controls and no clipping.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-settings.png"
      },
      "desktop/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The continuation and limit message appear in the existing conversation flow.",
        "visual": "The step badge, continuation, agent reply and limit message are readable in the desktop chat view.",
        "capture": "apps/web/.pr-assets/workflow-early-stop-configures-one-continuation-and-asks-the-user-after-the-limit--desktop-conversation.png"
      },
      "phone/conversation": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The continuation and limit message appear in the existing conversation flow.",
        "visual": "The badge, continuation, agent reply and limit message fit at phone width without horizontal overflow.",
        "capture": "apps/web/.pr-assets/mobile-workflow-early-stop-saves-the-policy-by-touch-and-continues-once-before-asking-the-user--phone-conversation.png"
      }
    }
  }
]
```

## Resume checkpoint

Tasks 01, 02 and 03 are complete. The original queue dispatch issue is fixed and covered
by the orchestrator and browser journey checks. The latest desktop and phone journeys pass;
see the attempt 2 evidence above.
