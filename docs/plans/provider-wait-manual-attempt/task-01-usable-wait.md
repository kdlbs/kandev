---
id: "01-usable-wait"
specification_version: 1
title: "Keep a waiting session usable"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.6
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.9
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
---

# Task 01: Keep a waiting session usable

## Summary

Record a provider wait as typed session metadata instead of an error. The
composer stays enabled, the chat explains the wait, and sent messages queue.

## In scope

- The typed wait record, its `null` clear, its event, and legacy normalization.
- Queueing of a suspended message from both message paths, with its metadata.
- Blocked automatic delivery and a disabled **Send now** during a wait.
- The notice for timed waits and account holds, without an action.
- Copy in every supported locale.

## Out of scope

- **Try now** and circuit release.
- Changes to the recovery card or the auto-run setting.

## Acceptance

1. A session with an open circuit has a wait record, no wait text in
   `error_message`, and an enabled composer. The notice clears without a reload.
2. A message sent during the wait, including a first message, is queued once with
   its metadata and delivered after the wait ends.
3. A legacy locked session is normalized once while its circuit is open. Another
   error, a terminal state, and a newer revision are preserved.

## ASCII UI preview

UI-02 without its action, and UI-05. See the [full preview](plan.md#ascii-ui-preview).

```text
| (clock) Claude usage limit reached                       |
|         Resets at 01:50. Messages you send               |
|         will wait until then.                            |
+----------------------------------------------------------+
| Message the agent...                          (enabled)  |
```

AC .1 and .6.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/fixed_profile_wait.go","apps/backend/internal/orchestrator/fixed_profile_wait_test.go","apps/backend/internal/agent/runtime/fixed_profile_circuit.go","apps/backend/internal/task/handlers/message_handlers_queue_suspended.go","apps/backend/internal/task/handlers/message_handlers_queue_on_suspension_test.go","apps/backend/internal/task/handlers/message_handlers_resume_readiness_test.go","apps/web/components/task/chat/chat-input-area.test.tsx","apps/backend/internal/orchestrator/fixed_profile_admission.go","apps/backend/internal/orchestrator/fixed_profile_queue.go","apps/backend/internal/orchestrator/fixed_profile_admission_test.go","apps/backend/internal/orchestrator/event_handlers_streaming.go","apps/backend/internal/orchestrator/event_handlers_workflow.go","apps/backend/internal/orchestrator/queue_send_now.go","apps/backend/internal/task/handlers/message_handlers.go","apps/backend/internal/task/handlers/message_handlers_queue_on_runtime_unavailable_test.go","apps/backend/internal/task/repository/sqlite/session.go","apps/backend/internal/task/repository/sqlite/session_test.go","apps/web/lib/provider-wait.ts","apps/web/lib/provider-wait.test.ts","apps/web/lib/ws/handlers/agent-session.ts","apps/web/lib/state/slices/session/session-merge.ts","apps/web/lib/state/slices/session/session-merge-provider-wait.test.ts","apps/web/components/task/chat/provider-wait-notice.tsx","apps/web/components/task/chat/provider-wait-notice.test.tsx","apps/web/components/task/chat/composer-status-notices.tsx","apps/web/components/task/chat/composer-status-notices.test.tsx","apps/web/components/task/chat/chat-input-area.tsx","apps/web/components/task/chat/queued-ghost-list.tsx","apps/web/hooks/domains/session/use-session-state.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json"],"scenarios":[{"id":"created-session-queue","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2"],"owner":"01-usable-wait","risk":"high","cadence":"early","setup":"Create a session that has not started, open its circuit, and send a first message with an attachment and plan mode.","action":"Read the queue, then expire the circuit and run the sweep.","expected":"One queue entry keeps the message ID and metadata, no error message exists, and the agent starts once with that prompt.","check":"go test ./internal/orchestrator ./internal/task/handlers","surfaces":[]},{"id":"wait-record","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2"],"owner":"01-usable-wait","setup":"Open a fixed profile circuit for sessions with an empty queue, one prompt, another error, and a terminal state.","action":"Drain each queue twice, then expire the circuit and run the sweep.","expected":"Usable sessions have one typed wait and one event; other errors and states remain; clearing stores null; the prompt is admitted once.","check":"go test ./internal/orchestrator -run TestFixedProfileWait","surfaces":[]},{"id":"legacy-wait","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.9"],"owner":"01-usable-wait","setup":"Store the old suspension text on one session and a newer diagnostic on another, with the circuit open.","action":"Run the sweep twice.","expected":"Only the old text is replaced, with one write and one event; the newer diagnostic remains.","check":"go test ./internal/orchestrator -run TestFixedProfileWait","surfaces":[]},{"id":"wait-clears-live","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1"],"owner":"01-usable-wait","setup":"Put a wait in the web session store.","action":"Merge a session event, and separately a snapshot, whose wait is null.","expected":"The reader reports no wait and keeps unrelated metadata.","check":"vitest session-merge-provider-wait.test.ts","surfaces":[]},{"id":"wait-notice","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.6"],"owner":"01-usable-wait","setup":"Render the composer area with quota, rate, unknown-code, missing-provider, past-reset, held, invalid, and recovery-card states, and a queued message.","action":"Read the notice, composer, and queue controls, then collapse the composer disclosure.","expected":"Each valid state shows its copy with an enabled composer and disabled Send now; the notice stays visible; an invalid record or active card shows none.","check":"vitest provider-wait-notice.test.tsx composer-status-notices.test.tsx","surfaces":[]}]}
```

## Verification

Run `created-session-queue` first; it is the least certain path. Then run
`rg "resource suspended" apps` and reconcile each reader of the old text.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test ./internal/orchestrator -run 'TestFixedProfile' -count=1)
(cd apps/backend && go test ./internal/task/handlers -run 'Queue|Suspended' -count=1)
(cd apps/backend && go test ./internal/task/repository/sqlite -run 'FixedProfileWait' -count=1)
(cd apps/web && pnpm exec vitest run lib/provider-wait.test.ts lib/state/slices/session/session-merge-provider-wait.test.ts lib/ws/handlers/agent-session.test.ts components/task/chat/provider-wait-notice.test.tsx components/task/chat/composer-status-notices.test.tsx hooks/domains/session/use-session-state.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint)
```

The PostgreSQL form of the null check runs in the existing repository CI job.

## Files likely touched

- `apps/backend/internal/orchestrator/fixed_profile_{admission,queue}.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/task/repository/sqlite/session.go`, if the null check needs it
- `apps/web/lib/provider-wait.ts`
- `apps/web/components/task/chat/{provider-wait-notice,composer-status-notices,chat-input-area,queued-ghost-list}.tsx`
- `apps/web/src/locales/*/task.json`

## Dependencies

None.

## Risks

- State and metadata must be saved together, or a client can briefly see a
  waiting session without its reason.

## Parallelism

`sequential`

## Inputs

- System design: Provider wait projection.
- Patterns: `SessionMemoryPressureNotice`, `clearFixedProfileQueueWait`.

## Results

```json
[
{"id": "created-session-queue", "attempt": 1, "observed": "TestFixedProfile* and the task handlers package pass: the never-started session returned to CREATED, launched once from its queue and received the queued prompt once; the queued entry kept its message ID, plan mode, attachments and references.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "9339d11f80733288b5b48d49c3db32933ef4e7b03278b9effbf31ba031f26726", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt", "~/.cache/kdev-control/runs/provider-wait-final/handlers.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25", "~/.cache/kdev-control/runs/provider-wait-final/handlers.txt": "d0151169df896b2a84729732b5493134b88f2a1390c5502bed7941f5a7f8ecdf"}},
{"id": "wait-record", "attempt": 1, "observed": "TestFixedProfileWait*: one typed wait and one event, other errors and terminal states unchanged, clear stored as null; the SQLite list treats null as no wait.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "9339d11f80733288b5b48d49c3db32933ef4e7b03278b9effbf31ba031f26726", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt", "~/.cache/kdev-control/runs/provider-wait-final/sqlite.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25", "~/.cache/kdev-control/runs/provider-wait-final/sqlite.txt": "5b0f31223a370ea1e6525f7d35b1af2188bce4d675eb75fd3746bf371682e93e"}},
{"id": "legacy-wait", "attempt": 1, "observed": "TestFixedProfileWaitNormalizesLegacyErrorOnce: old text removed with one event per record, newer diagnostic kept, second sweep wrote nothing.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "9339d11f80733288b5b48d49c3db32933ef4e7b03278b9effbf31ba031f26726", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25"}},
{"id": "wait-clears-live", "attempt": 1, "observed": "vitest session-merge-provider-wait: a null wait reads as no wait; the browser journey cleared a second page without reload.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "9339d11f80733288b5b48d49c3db32933ef4e7b03278b9effbf31ba031f26726", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/vitest.txt", "~/.cache/kdev-control/runs/provider-wait-final/e2e-desktop.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/vitest.txt": "c749c88ed67b203764eade00c226c6f61678f7a367a6c66f301b82e28735e2b3", "~/.cache/kdev-control/runs/provider-wait-final/e2e-desktop.txt": "77bd9352566f0d9bc5bca932f4ea0fd3e8d5fb167764535bc7532e03c87240f1"}},
{"id": "wait-notice", "attempt": 1, "observed": "vitest provider-wait-notice, composer-status-notices and chat-input-area pass; typecheck, lint and i18n check exit 0.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "9339d11f80733288b5b48d49c3db32933ef4e7b03278b9effbf31ba031f26726", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/vitest.txt", "~/.cache/kdev-control/runs/provider-wait-final/static.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/vitest.txt": "c749c88ed67b203764eade00c226c6f61678f7a367a6c66f301b82e28735e2b3", "~/.cache/kdev-control/runs/provider-wait-final/static.txt": "fa2c00757493e93310641fc84f59e4d7ebbfd338689a16fd202ae9e6c3373407"}}
]
```

Notes:

- A session refused before its first launch is marked `never_started` and returns
  to `CREATED` when its wait ends, so the existing queue startup launches it.
- The browser journey of task 02 found that the notice never rendered in the
  app: it treated the recovery context as an active recovery card. It now hides
  only for an active card, and the unit test uses the hook's real shape.
