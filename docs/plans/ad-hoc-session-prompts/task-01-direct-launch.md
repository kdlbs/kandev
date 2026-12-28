---
id: "01-direct-launch"
specification_version: 1
title: "Preserve ad hoc input through launch and replay"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-001
system_design:
  - ../../specs/tasks/system-design/ad-hoc-session-prompts.md
acceptance_criteria:
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.2
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.3
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.4
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.5
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.6
---

# Task 01 - Preserve ad hoc input through launch and replay

## Summary

Carry creation purpose from New session through acceptance and durable session preparation. Keep direct prompt composition intact across deferred first sends and fresh recovery. Document the optional field in the WebSocket API.

## In scope

- Use New session request with and without return_on_accept, both template forms and an empty template.
- Send first input through Chat and start_created, repeat with attachment only and no prompt.
- Change step, restart service, resume twice and force fresh recovery. Repeat after cancellation, supersession, marker write failure and preview-only input.

- Validate ResolveIntent and wsLaunchSession before side effects. Keep default builders compatible. Cover every NewSessionDialog context.
- Guard PrepareTaskSession, startTask, startCreatedSession and passthrough upgrade against workflow configuration, profile substitution and description fallback. Keep Chat brief rules intact.
- Extend PreparedSessionSeed and InitialPromptSubmission.DirectPrompt, including comparison, pending claim and acceptance callbacks. Exclude marked previews from legacy recovery. Follow both ceiling stages, send-now and dynamic continuation.

## Out of scope

Historical transcript repair, permission changes and new UI controls.

## Acceptance

- Captured agent input and stored user row contain the request and attachment once with no workflow markers. Ordinary task launch still applies the template.
- Required brief and plan preserved, reference expanded once for structured input, no hidden PTY text or empty turn.
- One authorized direct dispatch per live submission, zero for invalidated or unpersisted input, no workflow binding or preview replay.
- Office-owned tasks reject additional ad hoc start, prepare and helper launch before input claim or session mutation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/session_launch_accept.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/handlers/handlers.go",
    "apps/backend/internal/orchestrator/initial_recovery_prompt.go",
    "apps/backend/internal/orchestrator/ceiling_seams.go",
    "apps/backend/internal/orchestrator/event_handlers_transient.go",
    "apps/backend/internal/orchestrator/ceiling_entry.go",
    "apps/backend/internal/orchestrator/ceiling_seam2.go",
    "apps/backend/internal/orchestrator/ceiling_replay.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/task_start_workflow_prompt_test.go",
    "apps/backend/internal/orchestrator/ceiling_spawn_binding_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/mcp/handlers/spawn_session.go",
    "apps/web/components/task/new-session-form-actions.ts",
    "apps/web/lib/services/session-launch-helpers.ts",
    "apps/web/lib/services/session-launch-service.ts",
    "apps/web/lib/services/session-launch-helpers.test.ts",
    "docs/public/websocket-api.md",
    "apps/web/components/task/new-session-form-actions.test.ts",
    "apps/backend/internal/task/models/prepared_session_seed.go",
    "apps/backend/internal/task/models/initial_prompt_submission.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/orchestrator/initial_submission_recovery.go",
    "apps/backend/internal/orchestrator/agent_delivery_initial_submission.go",
    "apps/backend/internal/orchestrator/handlers/handlers_test.go",
    "apps/backend/internal/orchestrator/spawn_session_workflow_binding_test.go",
    "apps/backend/internal/task/handlers/message_handlers_initial_task_brief_test.go",
    "apps/backend/internal/task/handlers/message_handlers_ad_hoc_test.go",
    "apps/backend/internal/orchestrator/fresh_start_submission_review_test.go",
    "apps/backend/internal/orchestrator/queue_send_now_claim.go"
  ],
  "scenarios": [
    {
      "id": "launch",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1"
      ],
      "owner": "01-direct-launch",
      "setup": "Review template with a distinct marker, workflow header, step plan mode and a screenshot",
      "action": "Use New session request with and without return_on_accept, both template forms and an empty template with conflicting step settings and both values of profile_explicit",
      "expected": "Captured agent input and stored user row contain the request and attachment once with no workflow markers. Ordinary task launch still applies the template. Requested profile, model and reasoning survive without workflow switch tags or source binding",
      "check": "TestAdHocLaunch",
      "surfaces": []
    },
    {
      "id": "prepared",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.2"
      ],
      "owner": "01-direct-launch",
      "setup": "Prepared and waiting sessions with a saved reference and explicit plan mode",
      "action": "Send first input through Chat and start_created, repeat with attachment only and no prompt. Exercise attachment-only fresh start and upgraded passthrough prepare with a nonempty description",
      "expected": "Required brief and plan preserved, reference expanded once for structured input, no hidden PTY text or empty turn. No description fallback for attachment-only input, no automatic dispatch on prepare",
      "check": "TestAdHocPrepared",
      "surfaces": []
    },
    {
      "id": "replay",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.3"
      ],
      "owner": "01-direct-launch",
      "setup": "Defer before creation and after preparation with a pending submission",
      "action": "Change step, restart service, resume twice and force fresh recovery. Repeat after cancellation, supersession, marker write failure and preview-only input",
      "expected": "One authorized direct dispatch per live submission, zero for invalidated or unpersisted input, no workflow binding or preview replay",
      "check": "TestAdHocReplay",
      "surfaces": []
    },
    {
      "id": "validation",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.4",
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.6"
      ],
      "owner": "01-direct-launch",
      "setup": "New session from normal, recovery and empty states, ACP and passthrough, plus an Office-owned task with its scheduler session",
      "action": "Check form flags and ordinary builder default. Exercise explicit and inferred intents with session ID, step ID, auto-start, passive activation, invalid intent or recovery action. Attempt ad hoc start, prepare and helper launch against Office",
      "expected": "Valid starts and prepares carry ad_hoc. Invalid combinations return validation without claiming input or inserting, reusing or changing the Office session",
      "check": "TestAdHocValidation, TestAdHocOfficeLaunchRejectsBeforeReusingSession, TestAdHocLaunchErrorsUseValidationCode and new-session-form-actions.test.ts",
      "surfaces": []
    },
    {
      "id": "receipt",
      "ac": [
        "AC-TASKS-AD-HOC-SESSION-PROMPTS-001.5"
      ],
      "owner": "01-direct-launch",
      "setup": "Early return and synchronous launch with file-backed input, workspace retry and borrowed managed primary",
      "action": "Interrupt after acknowledgement before dispatch, reopen database and retry. Repeat after acceptance, uncertain dispatch, missing attachments, overlapping claim and dynamic continuation",
      "expected": "Seed includes authorized content before acknowledgement. One direct delivery, no partial or duplicate replay. Borrowed row keeps managed identity on next turn",
      "check": "TestAdHocReceipt",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the failing TestAdHocLaunch regression. Reusing a prepared primary or copying task metadata could misclassify another session. Exercise insertion retry and a legacy payload without a marker.
Keep the failing and passing traces, dispatch counts, session IDs and independent
message readback for each scenario. Check both launch payloads and compare stored content with mock input after reopening the database. Verify the request builder omits the field on task starts.
Install dependencies with pnpm --dir apps install --frozen-lockfile in a fresh checkout.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestAdHocReceipt|TestAdHocLaunch|TestAdHocPrepared|TestAdHocReplay|TestStartTask_CurrentStepPrompt.*|TestCeilingReplay_PreservesAdditionalSpawnBinding)$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/orchestrator/handlers -run '^TestAdHocValidation$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/orchestrator ./internal/orchestrator/handlers -run '^(TestAdHocOfficeLaunchRejectsBeforeReusingSession|TestAdHocLaunchErrorsUseValidationCode)$' -count=1 -v)
pnpm --dir apps/web test lib/services/session-launch-helpers.test.ts components/task/new-session-form-actions.test.ts
git diff --check
```

## Files likely touched

- apps/backend/internal/orchestrator/session_launch.go
- apps/backend/internal/orchestrator/session_launch_accept.go
- apps/backend/internal/orchestrator/task_operations.go
- apps/backend/internal/orchestrator/executor/executor_execute.go
- apps/backend/internal/orchestrator/handlers/handlers.go
- apps/backend/internal/orchestrator/initial_recovery_prompt.go
- apps/backend/internal/orchestrator/ceiling_seams.go
- apps/backend/internal/orchestrator/ceiling_seam2.go
- apps/backend/internal/orchestrator/ceiling_replay.go
- apps/backend/internal/orchestrator/queue_send_now.go
- apps/backend/internal/orchestrator/dynamic_launch.go
- apps/backend/internal/orchestrator/task_start_workflow_prompt_test.go
- apps/backend/internal/orchestrator/ceiling_spawn_binding_test.go
- apps/backend/internal/task/models/models.go
- apps/backend/internal/mcp/handlers/spawn_session.go
- apps/web/components/task/new-session-form-actions.ts
- apps/web/lib/services/session-launch-helpers.ts
- apps/web/lib/services/session-launch-service.ts
- apps/web/lib/services/session-launch-helpers.test.ts
- docs/public/websocket-api.md
- apps/web/components/task/new-session-form-actions.test.ts
- apps/backend/internal/task/models/prepared_session_seed.go
- apps/backend/internal/task/models/initial_prompt_submission.go
- apps/backend/internal/task/handlers/message_handlers.go
- apps/backend/internal/orchestrator/initial_submission_recovery.go
- apps/backend/internal/orchestrator/agent_delivery_initial_submission.go
- apps/backend/internal/orchestrator/handlers/handlers_test.go
- apps/backend/internal/orchestrator/spawn_session_workflow_binding_test.go
- apps/backend/internal/task/handlers/message_handlers_initial_task_brief_test.go
- apps/backend/internal/task/handlers/message_handlers_ad_hoc_test.go
- apps/backend/internal/orchestrator/fresh_start_submission_review_test.go
- apps/backend/internal/orchestrator/queue_send_now_claim.go

## Dependencies

None.

## Risks

Reusing a prepared primary or copying task metadata could misclassify another session. Exercise insertion retry and a legacy payload without a marker.

## Parallelism

sequential

## Inputs

Use the linked design and the existing current-step, spawn binding and queued handoff fixtures.

## Results

```json
[
  {
    "id": "launch",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "85213f42a1695c94d15e92dde754f1c9707cf96863dfc11aa8874f0bbe240022",
    "observed": "The original regression selected review-profile. TestAdHocLaunch now observes caller-profile and matching direct text in storage and launch for all three templates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/g3",
      "/root/.cache/kdev-control/runs/adhoc141/web",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/g3": "b8448f604df2e55fb36ef2fb2f385a4df494670912c0a5a3c7641ed799a76c34",
      "/root/.cache/kdev-control/runs/adhoc141/web": "6db674df8a8693b2ec0d83fce2982535c39d294410905d598611bbe89cbef268",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "prepared",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "85213f42a1695c94d15e92dde754f1c9707cf96863dfc11aa8874f0bbe240022",
    "observed": "TestAdHocPrepared creates a marked session without starting a turn and delivers the later explicit request on the requested profile.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/g3",
      "/root/.cache/kdev-control/runs/adhoc141/web",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/g3": "b8448f604df2e55fb36ef2fb2f385a4df494670912c0a5a3c7641ed799a76c34",
      "/root/.cache/kdev-control/runs/adhoc141/web": "6db674df8a8693b2ec0d83fce2982535c39d294410905d598611bbe89cbef268",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "85213f42a1695c94d15e92dde754f1c9707cf96863dfc11aa8874f0bbe240022",
    "observed": "TestAdHocReplay read back a direct submission after ceiling replay. Fresh-start cancellation, supersession, concurrent retry and attachment controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/g3",
      "/root/.cache/kdev-control/runs/adhoc141/web",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/g3": "b8448f604df2e55fb36ef2fb2f385a4df494670912c0a5a3c7641ed799a76c34",
      "/root/.cache/kdev-control/runs/adhoc141/web": "6db674df8a8693b2ec0d83fce2982535c39d294410905d598611bbe89cbef268",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "validation",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "85213f42a1695c94d15e92dde754f1c9707cf96863dfc11aa8874f0bbe240022",
    "observed": "Invalid requests returned validation errors. The two form cases that previously omitted creation purpose now pass with both transports.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/g3",
      "/root/.cache/kdev-control/runs/adhoc141/web",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/g3": "b8448f604df2e55fb36ef2fb2f385a4df494670912c0a5a3c7641ed799a76c34",
      "/root/.cache/kdev-control/runs/adhoc141/web": "6db674df8a8693b2ec0d83fce2982535c39d294410905d598611bbe89cbef268",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "receipt",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "85213f42a1695c94d15e92dde754f1c9707cf96863dfc11aa8874f0bbe240022",
    "observed": "TestAdHocReceipt read the authorized submission after early acknowledgement, rejected a preview alone and recovered without a workflow binding.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/g3",
      "/root/.cache/kdev-control/runs/adhoc141/web",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/g3": "b8448f604df2e55fb36ef2fb2f385a4df494670912c0a5a3c7641ed799a76c34",
      "/root/.cache/kdev-control/runs/adhoc141/web": "6db674df8a8693b2ec0d83fce2982535c39d294410905d598611bbe89cbef268",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "launch",
    "attempt": 2,
    "resolution": "Reran on integrated session selection, initial profile and turn-start changes.",
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "518fbc56b1330e15cca9f3f2a97a824ceb03ea572d9226a3744e50cb069cd0e9",
    "observed": "The original regression selected review-profile. TestAdHocLaunch now observes caller-profile and matching direct text in storage and launch for all three templates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/web2",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/web2": "556e98d150dd34a9062ef1d0fab719a25632cd777878df360f5340d72735c3d8",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "prepared",
    "attempt": 2,
    "resolution": "Reran on integrated session selection, initial profile and turn-start changes.",
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "518fbc56b1330e15cca9f3f2a97a824ceb03ea572d9226a3744e50cb069cd0e9",
    "observed": "TestAdHocPrepared creates a marked session without starting a turn and delivers the later explicit request on the requested profile.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/web2",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/web2": "556e98d150dd34a9062ef1d0fab719a25632cd777878df360f5340d72735c3d8",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "replay",
    "attempt": 2,
    "resolution": "Reran on integrated session selection, initial profile and turn-start changes.",
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "518fbc56b1330e15cca9f3f2a97a824ceb03ea572d9226a3744e50cb069cd0e9",
    "observed": "TestAdHocReplay read back a direct submission after ceiling replay. Fresh-start cancellation, supersession, concurrent retry and attachment controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/web2",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/web2": "556e98d150dd34a9062ef1d0fab719a25632cd777878df360f5340d72735c3d8",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "validation",
    "attempt": 2,
    "resolution": "Reran on integrated session selection, initial profile and turn-start changes.",
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "518fbc56b1330e15cca9f3f2a97a824ceb03ea572d9226a3744e50cb069cd0e9",
    "observed": "Invalid requests returned validation errors. The two form cases that previously omitted creation purpose now pass with both transports.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/web2",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/web2": "556e98d150dd34a9062ef1d0fab719a25632cd777878df360f5340d72735c3d8",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  },
  {
    "id": "receipt",
    "attempt": 2,
    "resolution": "Reran on integrated session selection, initial profile and turn-start changes.",
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956 dirty",
    "digest": "518fbc56b1330e15cca9f3f2a97a824ceb03ea572d9226a3744e50cb069cd0e9",
    "observed": "TestAdHocReceipt read the authorized submission after early acknowledgement, rejected a preview alone and recovered without a workflow binding.",
    "evidence": [
      "/root/.cache/kdev-control/runs/adhoc141/integrated",
      "/root/.cache/kdev-control/runs/adhoc141/web2",
      "/root/.cache/kdev-control/runs/adhoc141/red",
      "/root/.cache/kdev-control/runs/adhoc141/redweb"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/adhoc141/integrated": "61b7e9ae549a6ab4df0136a40a6224ab544bc989967d621ce710a1215de6c272",
      "/root/.cache/kdev-control/runs/adhoc141/web2": "556e98d150dd34a9062ef1d0fab719a25632cd777878df360f5340d72735c3d8",
      "/root/.cache/kdev-control/runs/adhoc141/red": "283db3ba3d4ed6f3f84dc0705e1e852c49f89b2ed47403e214533faf6a6d5cf3",
      "/root/.cache/kdev-control/runs/adhoc141/redweb": "4e413edd9066b4f77d63e3fccc51791ca1ff3983811f74a49006bfa13ad0d261"
    },
    "verdict": "pass"
  }
]
```
