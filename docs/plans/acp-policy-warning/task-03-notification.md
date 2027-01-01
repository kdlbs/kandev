---
id: "03-notification"
specification_version: 1
title: "Recover Claude notification turns"
status: done
wave: 2
depends_on: ["02-shell"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.1
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.2
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.3
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.4
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.5
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Recover Claude notification turns

## Summary

Release the original follow-up when Claude has finished. Prove a safe recovery path if normal completion is missed.

## In scope

Trace maybeScheduleAsyncTurnComplete, noteAsyncTurnProviderBoundary,
emitCurrentAsyncTurnComplete and claimPromptCompletion with a sanitized replay. Record the first lost boundary before fixing it. Exercise both split and canonical job streams. Use the existing idle eligibility, bounded recheck and delivery replay described in the design. Apply the same generation-zero notification settlement to the ACP v2 preview adapter and its mock without treating shell exit or replay as completion. Keep the queue and workflow gates intact.

## Out of scope

No live session edits, permission changes, transcript parsing, provider upgrades or new UI. Do not infer success from the badge, final text or shell exit.

## Acceptance

- One durable completion. Without queue the composer accepts input after reload. With queue exactly one dispatch follows. No phantom job or review approval.
- Same owned turn settles once. Restart without terminal proof cannot manufacture success. No early completion, no queue drain and no mutation of successor.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/async_complete_status_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_notification_error_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/web/e2e/tests/session/claude-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-claude-notification-recovery.spec.ts",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_activity_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/cmd/mock-agent/claude_notification_fixture.go",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/web/e2e/helpers/claude-notification-recovery.ts",
    "apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "notification",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.1",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.2",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.3",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.5",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.8"
      ],
      "owner": "03-notification",
      "setup": "Finish a detached shell after its parent prompt. Deny Bash and Read, cancel ScheduleWakeup, stream final text and trailing metadata.",
      "action": "Deliver task-notification boundary and wait through idle. Repeat without boundary with no active tool. Repeat with one auto-run prompt queued.",
      "expected": "One durable completion. Without queue the composer accepts input after reload. With queue exactly one dispatch follows. No phantom job or review approval.",
      "check": "Go race command for ACP v1 and v2 adapters plus all four Playwright notification recovery commands below, inspect live and reloaded captures",
      "surfaces": [
        "desktop/live",
        "phone/live",
        "desktop/reloaded",
        "phone/reloaded"
      ]
    },
    {
      "id": "recheck",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.1",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.3",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.8"
      ],
      "owner": "03-notification",
      "setup": "Suppress first eligible finalizer callback, then separately interrupt projection after durable completion.",
      "action": "Advance clock through one recheck. Restart projection and replay twice.",
      "expected": "Same owned turn settles once. Restart without terminal proof cannot manufacture success.",
      "check": "Targeted Go race command below with deterministic replay and persisted readback",
      "surfaces": []
    },
    {
      "id": "takeover",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.2",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.4",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.8"
      ],
      "owner": "03-notification",
      "setup": "Keep a real foreground tool active without provider boundary.",
      "action": "Advance past deadlines, cancel and replace execution, then deliver old callbacks during a numbered prompt.",
      "expected": "No early completion, no queue drain and no mutation of successor.",
      "check": "Targeted Go race command below with deterministic replay and persisted readback",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root. Extend the mock fixture to replay the sequence through normal delivery and add any changed fixture paths to inputs. Retain failing then passing traces, committed state after fresh reads and desktop and phone captures. Review the existing controls for simplicity and visual quality. The highest risk is settling a live successor. Assert its turn ID, pending claim and queued count before and after the late callback. Exercise pause and resume by suspending delivery before terminal projection. Record lifecycle results per scenario.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/orchestrator ./internal/agent/runtime/lifecycle -run 'AsyncTurn|NativeAsync|PromptCompletion|Unsolicited|BackgroundShellExit')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/session/claude-notification-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-claude-notification-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/session/acp-v2-notification-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-acp-v2-notification-recovery.spec.ts)
git diff --check
```

## Files likely touched

- apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go
- apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go
- apps/backend/internal/agentctl/server/adapter/transport/acp/async_complete_status_test.go
- apps/backend/internal/agent/runtime/lifecycle/manager_events.go
- apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go
- apps/backend/internal/orchestrator/event_handlers_streaming.go
- apps/backend/internal/orchestrator/native_async_step_completion_test.go
- apps/web/e2e/tests/session/claude-notification-recovery.spec.ts
- apps/web/e2e/tests/session/mobile-claude-notification-recovery.spec.ts

## Dependencies

02-shell provides the canonical launch and completion fixture.

## Risks

The incident lacks raw ACP frames. Verify the failure mechanism independently and retain uncertainty if it cannot be reproduced.

## Parallelism

sequential

## Inputs

[Owning design](../../specs/tasks/system-design/session-turn-settlement.md) and scenario files above. Use synthetic data only.

## Results

```json
[
  {
    "id": "notification",
    "attempt": 1,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "The targeted Go race command passed in the acp, orchestrator, and lifecycle packages, including TestAsyncTurnComplete_ClaudeNotification and TestNativeAsyncNotificationRecovery; cmd/mock-agent tests passed. Desktop chromium passed 1 test (49.0s) and mobile-chrome passed 1 test (57.4s), covering the task-notification boundary, no-boundary idle fallback, reload composer acceptance, and a queued auto-run follow-up dispatching exactly once. Captures show the detached shell notice, final background follow-up reply, 3 tool calls summary, and usable composer live and reloaded on desktop and phone without a phantom job or review approval. Typecheck and Go lint exited 0.",
    "digest": "fa86d321381979f14c1819d5266895602f534e17843e4e2ae4d8ab852a1da2f6",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/lint-go-changed.log"
    ],
    "review": {
      "desktop/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/claude-notification-recovery--desktop-live.png",
        "simplicity": "Completed notification turn settles once and returns to idle using existing composer controls without adding recovery UI.",
        "visual": "Desktop live capture shows the detached shell notice, final background follow-up reply, 3 tool calls summary, and usable composer without layout defects.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/mobile-claude-notification-recovery--phone-live.png",
        "simplicity": "Phone live view reflects the settled turn with existing composer controls only.",
        "visual": "Conversation text, background follow-up, and composer fit the phone viewport without horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/claude-notification-recovery--desktop-reloaded.png",
        "simplicity": "Reloaded desktop conversation retains the final reply and composer acceptance without duplicate completion or phantom background job.",
        "visual": "Desktop reloaded capture shows the same conversation, tool call summary, and composer with no visual regression or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/mobile-claude-notification-recovery--phone-reloaded.png",
        "simplicity": "Reloaded phone conversation retains the final reply and idle composer with no duplicate state.",
        "visual": "Phone reloaded capture shows readable conversation and composer with no overflow or clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/claude-notification-recovery--desktop-live.png": "adf2365c9af2a82667d985a2624aa83f9047456321c8479cf015b25262afff74",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/claude-notification-recovery--desktop-reloaded.png": "83acd06f117e4562b574b439cd9eea305d9dccc820281aa7dc7d48972e03b3d3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/mobile-claude-notification-recovery--phone-live.png": "42102ab16c21ef31e83f5c16e2cde7bedecfef9dbb1367635cdbad0fe22dc861",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/mobile-claude-notification-recovery--phone-reloaded.png": "46d6f593b5ed1c06be791cb5a693c0173bddf7ac0077c61082aabd0f6ec0e0ad",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-desktop.log": "d9fa953743c6ba286c2017f2c9723766a0eae4892b2353f66efdb286556d693b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-mobile.log": "67fa1c0729cead042c119cb8c682595f70d37e0bcbce4e96f39adafefa466332",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-mock-agent.log": "fe432b89e4b84391566b84fbb8fd2e083da86792c3518d3642d74572f36926cf",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-race.log": "f4d7cd4e03ecfd7f781f3e62604ee0ce35c8f2d5790e274857108ac9634d2491",
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/typecheck.log": "419d4fcf7bbcf16ed6c7bf34a2b7c094f044c78cb506eb650b6f339cde354c70"
    }
  },
  {
    "id": "recheck",
    "attempt": 1,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "The targeted Go race command passed deterministic adapter and lifecycle tests for the bounded single idle recheck, durable completion identity, idempotent terminal replay, and restart replay without terminal proof (logged terminal_proof_missing). The same owned turn settles once; suppressed first finalizer callbacks are recovered by the single recheck, and restart without terminal proof cannot manufacture success. Go lint and typecheck exited 0.",
    "digest": "fa86d321381979f14c1819d5266895602f534e17843e4e2ae4d8ab852a1da2f6",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-race.log": "f4d7cd4e03ecfd7f781f3e62604ee0ce35c8f2d5790e274857108ac9634d2491"
    }
  },
  {
    "id": "takeover",
    "attempt": 1,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "The targeted Go race command passed tests proving pending numbered prompts, successor ownership, active foreground tools, queue/workflow gates, teardown cancellation, and replacement execution remain untouched by late callbacks. The live successor keeps its turn ID, pending claim, and queued count; no early completion or queue drain occurs. Go lint and typecheck exited 0.",
    "digest": "fa86d321381979f14c1819d5266895602f534e17843e4e2ae4d8ab852a1da2f6",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-20261218/order03-race.log": "f4d7cd4e03ecfd7f781f3e62604ee0ce35c8f2d5790e274857108ac9634d2491"
    }
  },
  {
    "id": "notification",
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh targeted race command passed ACP v1 and v2 adapter, orchestrator and lifecycle cases: TestWireUnsolicitedNotificationSettlesOnce, RequiresLiveActivity, CannotClosePendingSuccessor, ReconnectReplayIsStale and BackgroundShellExitDoesNotCompleteNotificationTurn all passed alongside v1 notification tests. cmd/mock-agent tests passed. Fresh v1 and ACP v2 desktop/mobile Playwright specs passed (v1 desktop 46.5s, v1 mobile 39.4s, v2 desktop 23.6s, v2 mobile 19.3s); four refreshed v2 captures show one settled follow-up with denied tool activity, one final reply and usable composer after reload. Queue dispatch exactly once and real composer input passed. Web typecheck and changed-Go lint exited 0.",
    "digest": "15a6002c81c8dc4374d1c0902bb37129300c8af6fe4689ba00feabe41521cbfa",
    "verdict": "pass",
    "resolution": "Review correction adds safe ACP v2 unsolicited notification settlement gated by live foreground activity and an explicit idle terminal boundary, reset on prompt takeover and reconnect, ignoring shell-only exit frames. The first v2 mock run failed waiting for RUNNING because the fixture emitted no foreground tool activity; adding the denied Bash tool update reproduced the real notification turn and both desktop/mobile v2 specs passed. Refreshed v1 specs and captures also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v1-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v1-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v2-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v2-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v2-desktop-attempt1-fail.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/lint-go-changed.log"
    ],
    "review": {
      "desktop/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/acp-v2-notification-recovery--desktop-live.png",
        "simplicity": "One settled conversation reuses existing tool cards and composer without extra recovery controls; the v2 mock emits normal follow-up activity and one completion.",
        "visual": "Desktop capture shows the detached shell notice, Background follow-up started and Background follow-up final reply, denied tool row and usable composer with no duplicate reply or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/acp-v2-notification-recovery--desktop-reloaded.png",
        "simplicity": "Reloaded desktop conversation retains the single settled follow-up and available composer without duplicate rows or controls.",
        "visual": "Reloaded desktop capture matches the live conversation and tool activity with the composer ready and no layout regression.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/mobile-acp-v2-notification-recovery--phone-live.png",
        "simplicity": "Phone layout preserves existing single-column message flow, tool row and composer without extra recovery UI.",
        "visual": "Phone live capture shows the follow-up messages, denied tool row and full-width composer with readable wrapping and no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png",
        "simplicity": "Reloaded phone conversation restores the settled follow-up and composer under existing mobile controls without duplicate state.",
        "visual": "Phone reloaded capture matches live content with readable wrapping, visible composer and no clipping or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "attempt": 2,
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/acp-v2-notification-recovery--desktop-live.png": "fd66f8747fa89d09004cb03d721b3f3f14c9b46d917f9bb7c1660123cadb8f08",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/acp-v2-notification-recovery--desktop-reloaded.png": "d0dd53faee0f08eb1e552d1f512b8a0fe31d49a5ce4f24964a880b9bc84c4ab8",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/mobile-acp-v2-notification-recovery--phone-live.png": "a1fd028dc022ab0f6b7ae78a06153a621dccbbe72ccf944bdf109ef2c6f57b2c",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png": "419c2b8be712f03f344ea9d92b6f29dca20e796fa428bbe15c47891fbe39c4b7",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-mock-agent.log": "da4868a0334cb0a7b9304384ebe1dbbd683adb7bab4473bfc215040110f13717",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-race.log": "b8b63a5d43af79135bf04c5b90a93d5b67efcf94e3f57e46e1706cfd0df0c90b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v1-desktop.log": "232f2bdfbb2fa3c8b4cf26726a957bc3e3500622730224abf8b9527288477e50",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v1-mobile.log": "7c5aa6aa44706c8cf182b84dc31e9f7dca3de450ec59852670f098502fa0add9",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v2-desktop-attempt1-fail.log": "b00ec482fde9f67bdd4674867c69c4304fc99b70f294f7ed69fe870b21b97644",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v2-desktop.log": "900bfb5ce5474661418dda1c545f6bad2bc5bef72e80f04f5f0d4c174546432d",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-v2-mobile.log": "4aa355fd41dc7bde895f94333cd99574585815544c0879f6884d38d4a89e2dcc",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/typecheck.log": "419d4fcf7bbcf16ed6c7bf34a2b7c094f044c78cb506eb650b6f339cde354c70"
    }
  },
  {
    "id": "recheck",
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh targeted race command passed v1 bounded single recheck, superseded recheck discard, durable completion replay and restart terminal-proof tests plus ACP v2 stale idle, duplicate idle and reconnect replay tests in acp, acpv2, orchestrator and lifecycle packages. Missing terminal proof logs terminal_proof_missing and keeps the recovered turn open. Go lint and typecheck exited 0.",
    "digest": "15a6002c81c8dc4374d1c0902bb37129300c8af6fe4689ba00feabe41521cbfa",
    "verdict": "pass",
    "resolution": "Revalidated existing v1 recheck/replay ownership after adding the ACP v2 activity-gated idle settlement and reconnect reset; fresh race suites passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/lint-go-changed.log"
    ],
    "attempt": 2,
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-race.log": "b8b63a5d43af79135bf04c5b90a93d5b67efcf94e3f57e46e1706cfd0df0c90b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/typecheck.log": "419d4fcf7bbcf16ed6c7bf34a2b7c094f044c78cb506eb650b6f339cde354c70"
    }
  },
  {
    "id": "takeover",
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh targeted race command passed pending numbered prompt, successor ownership, admitted blocking prompt, initial prompt admission, active foreground tool, teardown cancellation and replacement execution cases plus v2 pending-successor coverage. Late callbacks do not close the successor, drain queue or mutate ownership; Go lint and typecheck exited 0.",
    "digest": "15a6002c81c8dc4374d1c0902bb37129300c8af6fe4689ba00feabe41521cbfa",
    "verdict": "pass",
    "resolution": "Revalidated takeover fences on the corrected tree together with the new ACP v2 pending-successor regression; fresh race suites passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/lint-go-changed.log"
    ],
    "attempt": 2,
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/order03-race.log": "b8b63a5d43af79135bf04c5b90a93d5b67efcf94e3f57e46e1706cfd0df0c90b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/typecheck.log": "419d4fcf7bbcf16ed6c7bf34a2b7c094f044c78cb506eb650b6f339cde354c70"
    }
  },
  {
    "id": "notification",
    "attempt": 3,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh targeted race command passed ACP v1 and v2 adapter, orchestrator and lifecycle cases including unsolicited notification idle/error failure settlement once, duplicate and cancelled idle suppression, pending-successor protection, native-session and sequence guards, terminal-state stale-success rejection, shell-exit exclusion, reconnect stale-replay suppression, fresh post-marker running-to-idle settlement, post-marker error settlement and pending post-reconnect activity ownership. Verbose blocker logs and cmd/mock-agent tests passed. Fresh v1 desktop/mobile (45.6s/43.8s) and ACP v2 mock desktop/mobile (24.0s/22.7s) Playwright specs passed with refreshed captures showing the settled follow-up, denied tool activity, queued dispatch and usable composer after reload. First v2 attempts failed because the mock follow-up has no explicit running frame; scoping the running boundary requirement to reconnect commit-time cycles preserved live settlement and both desktop/mobile reruns passed. Web typecheck and changed-Go lint exited 0.",
    "digest": "4c9c4f94b41cd623be838be5108b4f79303f6628d8e0b9d8e4c969164ff80917",
    "verdict": "pass",
    "resolution": "Review correction settles explicit unsolicited idle/error as one failure with lifecycle safeguards and clears activity so stale end_turn cannot synthesize success, while distinguishing stale replay from a fresh complete post-marker cycle during reconnect. Added duplicate, cancelled, successor, reconnect error/pending-ownership and lifecycle tests; refreshed Go race, mock-agent, v1/v2 Playwright and capture evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop-attempt1-fail.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile-attempt1-fail.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log"
    ],
    "review": {
      "desktop/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-live.png",
        "simplicity": "One settled conversation reuses existing tool cards and composer without extra recovery controls; the v2 mock emits normal follow-up activity and one completion.",
        "visual": "Desktop capture shows the detached shell notice, Background follow-up started and final reply, denied tool row and usable composer with no duplicate reply or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-reloaded.png",
        "simplicity": "Reloaded desktop conversation retains the single settled follow-up and available composer without duplicate rows or controls.",
        "visual": "Reloaded desktop capture matches the live conversation and tool activity with the composer ready and no layout regression.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-live.png",
        "simplicity": "Phone layout preserves existing single-column message flow, tool row and composer without extra recovery UI.",
        "visual": "Phone live capture shows the follow-up messages, denied tool row and full-width composer with readable wrapping and no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png",
        "simplicity": "Reloaded phone conversation restores the settled follow-up and composer under existing mobile controls without duplicate state.",
        "visual": "Phone reloaded capture matches live content with readable wrapping, visible composer and no clipping or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-race.log": "fbd8d857631e6098b459ff29d3eb04cf3fb4bdc3d6b37c05994d351319bf6f29",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-mock-agent.log": "e3e50ffd475b34538fdc3e076875329b57aae6c4ad01f67fdf1d2163e32c2b03",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log": "4c89ada24b47c5e59258251e2847ce3756bf88503a7010f3da6db5c081acba80",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop-attempt1-fail.log": "e8a6e88b80df9c36ea830d88fd4eb5fcfbe574f18a7d959b530492bc6a261e9a",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile-attempt1-fail.log": "30595ea0beaaa7a1b8ef2c77d07bca970db322e5035fca9634f1a81e557e8cdf",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop.log": "59077ce25ade88806cd5949834f43317f66cdc41b02fb5750590b1df35090a95",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile.log": "8231726de3c32d93a61a10dc2af1c2191c82ec2cfd33881494c61776c3dbea32",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-desktop.log": "e1c4f7bece2803c9c03fb9165166f2c1cc334f991d3bc2c5918d7e2b399df314",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-mobile.log": "9def17cd15fa5ce26966ebbe6cfb57714b7f201535aca08e6d7025989ac68232",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-live.png": "6cb6597fdebe0927665b9c7cd089f916ccf80e9e051bf0a0b258319f47e687b2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-reloaded.png": "6cb6597fdebe0927665b9c7cd089f916ccf80e9e051bf0a0b258319f47e687b2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-live.png": "6e82aa6dcbeba49642ae132e8f193a0136095e26b4a1f65d7fdc91771b50bf0c",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png": "db81d87ee5f04bb335ad4916589584115bbc8e0e98582173c8e7ffe87d720371"
    }
  },
  {
    "id": "recheck",
    "attempt": 3,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh targeted race and verbose logs passed v1 bounded single recheck, superseded recheck, durable replay and missing-terminal-proof recovery plus ACP v2 stale idle, duplicate idle, reconnect replay suppression, fresh post-marker cycle settlement once, post-marker error settlement and pending reconnect ownership. Missing terminal proof keeps recovery open; duplicate and stale idle frames emit nothing; shell-exit-only frames never prove foreground completion. Go lint and web typecheck exited 0.",
    "digest": "4c9c4f94b41cd623be838be5108b4f79303f6628d8e0b9d8e4c969164ff80917",
    "verdict": "pass",
    "resolution": "Revalidated the existing v1 recheck/replay ownership together with the corrected ACP v2 error, stale-success and reconnect-commit settlement rules; fresh race suites and verbose regression logs passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-race.log": "fbd8d857631e6098b459ff29d3eb04cf3fb4bdc3d6b37c05994d351319bf6f29",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-mock-agent.log": "e3e50ffd475b34538fdc3e076875329b57aae6c4ad01f67fdf1d2163e32c2b03",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log": "4c89ada24b47c5e59258251e2847ce3756bf88503a7010f3da6db5c081acba80",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2"
    }
  },
  {
    "id": "takeover",
    "attempt": 3,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh targeted race and verbose lifecycle/v2 logs passed pending numbered prompt, successor ownership, active foreground tool, teardown cancellation and replacement execution cases plus v2 pending-successor and post-reconnect pending-activity ownership. Generation-zero notification errors cannot release a pending successor or replace a failed terminal state with a stale success; queued count, turn ID and ownership stay intact. Go lint and web typecheck exited 0.",
    "digest": "4c9c4f94b41cd623be838be5108b4f79303f6628d8e0b9d8e4c969164ff80917",
    "verdict": "pass",
    "resolution": "Revalidated takeover fences on the corrected tree together with new v2 notification error and reconnect pending-ownership regressions; fresh race suites passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-race.log": "fbd8d857631e6098b459ff29d3eb04cf3fb4bdc3d6b37c05994d351319bf6f29",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log": "4c89ada24b47c5e59258251e2847ce3756bf88503a7010f3da6db5c081acba80",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2"
    }
  },
  {
    "id": "notification",
    "attempt": 4,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "After merging origin/main workflow updates, notification inputs and behavior are unchanged; merged-tree race and mock-agent tests passed. Reused valid v1/v2 desktop/mobile notification evidence and captures from round 3, including blocker logs and retained first-attempt failure traces.",
    "digest": "731b5ddf37af1cfa7685b6a928c69731ba9e247200f6163e693e885207af3164",
    "verdict": "pass",
    "resolution": "Merge base advancement and workflow-document hashing changed only the digest; fresh merged-tree Go race/mock tests pass and valid unchanged notification evidence is reused.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop-attempt1-fail.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile-attempt1-fail.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log"
    ],
    "review": {
      "desktop/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-live.png",
        "simplicity": "One settled conversation reuses existing tool cards and composer without extra recovery controls; the v2 mock emits normal follow-up activity and one completion.",
        "visual": "Desktop capture shows the detached shell notice, Background follow-up started and final reply, denied tool row and usable composer with no duplicate reply or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-reloaded.png",
        "simplicity": "Reloaded desktop conversation retains the single settled follow-up and available composer without duplicate rows or controls.",
        "visual": "Reloaded desktop capture matches the live conversation and tool activity with the composer ready and no layout regression.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-live.png",
        "simplicity": "Phone layout preserves existing single-column message flow, tool row and composer without extra recovery UI.",
        "visual": "Phone live capture shows the follow-up messages, denied tool row and full-width composer with readable wrapping and no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png",
        "simplicity": "Reloaded phone conversation restores the settled follow-up and composer under existing mobile controls without duplicate state.",
        "visual": "Phone reloaded capture matches live content with readable wrapping, visible composer and no clipping or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-race.log": "3fdf1a3577ef3815a7a611d072de9d34d6fabc026a3206a629d2388ca7300a1d",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log": "0f9eda40bcbf51fdec2f34191ae10ba59be0553f6209fd751b875132b9712bf2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log": "4c89ada24b47c5e59258251e2847ce3756bf88503a7010f3da6db5c081acba80",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop-attempt1-fail.log": "e8a6e88b80df9c36ea830d88fd4eb5fcfbe574f18a7d959b530492bc6a261e9a",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile-attempt1-fail.log": "30595ea0beaaa7a1b8ef2c77d07bca970db322e5035fca9634f1a81e557e8cdf",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-desktop.log": "59077ce25ade88806cd5949834f43317f66cdc41b02fb5750590b1df35090a95",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v2-mobile.log": "8231726de3c32d93a61a10dc2af1c2191c82ec2cfd33881494c61776c3dbea32",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-desktop.log": "e1c4f7bece2803c9c03fb9165166f2c1cc334f991d3bc2c5918d7e2b399df314",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/order03-v1-mobile.log": "9def17cd15fa5ce26966ebbe6cfb57714b7f201535aca08e6d7025989ac68232",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-live.png": "6cb6597fdebe0927665b9c7cd089f916ccf80e9e051bf0a0b258319f47e687b2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/acp-v2-notification-recovery--desktop-reloaded.png": "6cb6597fdebe0927665b9c7cd089f916ccf80e9e051bf0a0b258319f47e687b2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-live.png": "6e82aa6dcbeba49642ae132e8f193a0136095e26b4a1f65d7fdc91771b50bf0c",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png": "db81d87ee5f04bb335ad4916589584115bbc8e0e98582173c8e7ffe87d720371"
    }
  },
  {
    "id": "recheck",
    "attempt": 4,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh merged-tree race and mock-agent tests passed; round-3 recheck/replay evidence remains valid because notification inputs are unchanged by origin/main.",
    "digest": "731b5ddf37af1cfa7685b6a928c69731ba9e247200f6163e693e885207af3164",
    "verdict": "pass",
    "resolution": "Workflow-document digest updated after merge; fresh merged-tree Go checks pass and unchanged recheck proof is reused.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-race.log": "3fdf1a3577ef3815a7a611d072de9d34d6fabc026a3206a629d2388ca7300a1d",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log": "0f9eda40bcbf51fdec2f34191ae10ba59be0553f6209fd751b875132b9712bf2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log": "4c89ada24b47c5e59258251e2847ce3756bf88503a7010f3da6db5c081acba80",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2"
    }
  },
  {
    "id": "takeover",
    "attempt": 4,
    "revision": "5c7be37b66178ccabd1a47f7455308feb98ef9f6",
    "observed": "Fresh merged-tree race tests passed; round-3 takeover and lifecycle evidence remains valid for unchanged notification inputs.",
    "digest": "731b5ddf37af1cfa7685b6a928c69731ba9e247200f6163e693e885207af3164",
    "verdict": "pass",
    "resolution": "Workflow-document digest updated after merge; fresh merged-tree Go checks pass and unchanged takeover proof is reused.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-race.log": "3fdf1a3577ef3815a7a611d072de9d34d6fabc026a3206a629d2388ca7300a1d",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log": "0f9eda40bcbf51fdec2f34191ae10ba59be0553f6209fd751b875132b9712bf2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-v2-tests.log": "4c89ada24b47c5e59258251e2847ce3756bf88503a7010f3da6db5c081acba80",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/lint-go-changed.log": "8fd4230d5ff8d7e3a2052e203d8474c39b6daf42f8e15b64696d82941b79f2f2"
    }
  },
  {
    "id": "notification",
    "attempt": 5,
    "observed": "Fresh targeted race tests passed for ACP v1/v2 notification settlement, including new regressions that statusless tool metadata/content and terminal-bound tool updates do not arm unsolicited completion. Fresh v1 desktop/mobile (55.9s/46.5s) and ACP v2 mock desktop/mobile (38.6s/31.0s) Playwright specs passed with refreshed captures showing settled follow-up, denied tool activity, queued dispatch and usable composer after reload. Mock-agent and unchanged lifecycle verbose proof are reused; web typecheck, oxlint, i18n and changed-Go lint exited 0.",
    "verdict": "pass",
    "resolution": "Addressed the P1 old-metadata completion finding: unsolicited activity now requires turn content or a tool update with a reported active status and ignores statusless or terminal-bound tool updates. Fresh race, verbose v2, four browser specs and static checks pass with refreshed captures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/acp-v2-notification-recovery--desktop-live.png",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/acp-v2-notification-recovery--desktop-reloaded.png",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/mobile-acp-v2-notification-recovery--phone-live.png",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v2-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v2-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v1-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v1-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/web-lint.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/i18n-guard.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/lint-go-changed.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log"
    ],
    "review": {
      "desktop/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/acp-v2-notification-recovery--desktop-live.png",
        "simplicity": "One settled conversation reuses existing tool cards and composer without extra recovery controls.",
        "visual": "Desktop capture shows the detached shell notice, follow-up reply, denied tool activity and usable composer without duplicate replies or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/acp-v2-notification-recovery--desktop-reloaded.png",
        "simplicity": "Reloaded desktop conversation retains the single settled follow-up and available composer without duplicate rows or controls.",
        "visual": "Reloaded desktop capture matches the live conversation and tool activity with the composer ready and no layout regression.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/mobile-acp-v2-notification-recovery--phone-live.png",
        "simplicity": "Phone layout preserves existing single-column message flow, tool row and composer without extra recovery UI.",
        "visual": "Phone live capture shows the follow-up messages, denied tool row and full-width composer with readable wrapping and no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png",
        "simplicity": "Reloaded phone conversation restores the settled follow-up and composer under existing mobile controls without duplicate state.",
        "visual": "Phone reloaded capture matches live content with readable wrapping, visible composer and no clipping or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/acp-v2-notification-recovery--desktop-live.png": "575ba30e04677cd3ad450bd89fd61b56f50e98a670765f09c9c6fd74bf096eee",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/acp-v2-notification-recovery--desktop-reloaded.png": "36e179a0d4273c9da6d13fa2ef820b72d7addf18a6df6850ecfc27c59b0460fb",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/mobile-acp-v2-notification-recovery--phone-live.png": "d667faf97143fe5c8a9902a515ae7b9b5346782ce5675d29d1d498934db1495e",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/mobile-acp-v2-notification-recovery--phone-reloaded.png": "d667faf97143fe5c8a9902a515ae7b9b5346782ce5675d29d1d498934db1495e",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-race.log": "c20b822d613fb3e84bb5be3122c61173b8fba56007a37fa458e4d7990bc2b54b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v2-desktop.log": "797dc101918b6bb1aca879e6b69ff4bdea8ffdfbb56a6a9b183d2a2f1fd35014",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v2-mobile.log": "f2807649001a83cdf3b3981a687d34facca12024a4052924e1a5a8b681399b91",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v1-desktop.log": "04dfab73685076a2c5fcf876cd8ebf04352f0b3b61af3c406dc518e1957592ca",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-v1-mobile.log": "769ae0763307568488dc7888dd42432b8d5657501f342f321ba6445b27eeedac",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/blocker-notification-v2-tests.log": "2b0e118c6e94badaf49d923a787b49faa6306ac549bd5fc4b5b636bade49c6e4",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/web-lint.log": "aee59d20aed6754e5b649a4d92362896f9245538d2f1530d8e8a4b9095a30b0b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/i18n-guard.log": "75acb5bf93fd82eba4225a2ed500532571363907dc9fefc1e3848bf364726277",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/lint-go-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/order03-mock-agent.log": "0f9eda40bcbf51fdec2f34191ae10ba59be0553f6209fd751b875132b9712bf2",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3"
    },
    "revision": "fixup-r8",
    "digest": "44cbc8ecdb84763007e6b8904ba6ce23cad85f88c557b77ffcae57de8181f3cd"
  },
  {
    "id": "recheck",
    "attempt": 5,
    "observed": "Fresh targeted race and verbose v2 tests passed for stale replay suppression, duplicate idle suppression, fresh post-marker cycle settlement once, error settlement and pending reconnect ownership, including the new activity-classification regressions. Missing terminal proof still keeps recovery open and shell-exit traffic alone never proves foreground completion.",
    "verdict": "pass",
    "resolution": "Revalidated bounded recheck and replay settlement after tightening unsolicited activity classification; fresh race, verbose v2 and static checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/lint-go-changed.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-race.log": "c20b822d613fb3e84bb5be3122c61173b8fba56007a37fa458e4d7990bc2b54b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/blocker-notification-v2-tests.log": "2b0e118c6e94badaf49d923a787b49faa6306ac549bd5fc4b5b636bade49c6e4",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/lint-go-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3"
    },
    "revision": "fixup-r8",
    "digest": "44cbc8ecdb84763007e6b8904ba6ce23cad85f88c557b77ffcae57de8181f3cd"
  },
  {
    "id": "takeover",
    "attempt": 5,
    "observed": "Fresh targeted race and verbose v2 tests passed pending numbered prompt, successor ownership, active foreground tool, teardown cancellation and replacement execution cases. Generation-zero notification errors cannot release a pending successor or replace a failed terminal state with stale success; queued count, turn ID and ownership stay intact.",
    "verdict": "pass",
    "resolution": "Revalidated takeover fences after tightening unsolicited activity classification; fresh race, verbose v2 and static checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-race.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/blocker-notification-v2-tests.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/lint-go-changed.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/order03-race.log": "c20b822d613fb3e84bb5be3122c61173b8fba56007a37fa458e4d7990bc2b54b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/blocker-notification-v2-tests.log": "2b0e118c6e94badaf49d923a787b49faa6306ac549bd5fc4b5b636bade49c6e4",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/lint-go-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/blocker-notification-lifecycle-tests.log": "5485797ac377f4edff937c44cd00410e237522ab31b5744390c1ba2d21cf6fd3"
    },
    "revision": "fixup-r8",
    "digest": "44cbc8ecdb84763007e6b8904ba6ce23cad85f88c557b77ffcae57de8181f3cd"
  },
  {
    "id": "notification",
    "attempt": 6,
    "revision": "fixup-r9",
    "observed": "Fresh merged-tree targeted race and all four v1/v2 desktop/mobile notification recovery E2E specs passed with refreshed v2 captures after resolving the origin/main acpv2/updates.go conflict. Web Vitest (6 files, 89 tests), typecheck, oxlint, i18n and Prettier passed; merged Go lint and hooks passed.",
    "digest": "007bb9c1ce2e218549eb2a8b6178565527d980d34f8f9ccd5718774b0312f843",
    "verdict": "pass",
    "resolution": "Merged origin/main while retaining both projection field sets and revalidated notification settlement with fresh race, browser and static checks; refreshed captures reviewed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-race-merge.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v2-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v2-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v1-desktop.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v1-mobile.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/typecheck.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/web-lint.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/i18n-guard.log"
    ],
    "review": {
      "desktop/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/acp-v2-notification-recovery--desktop-live.png",
        "simplicity": "One settled conversation reuses existing tool cards and composer without extra recovery controls.",
        "visual": "Desktop capture shows the detached shell notice, follow-up reply, denied tool activity and usable composer without duplicate replies or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/acp-v2-notification-recovery--desktop-reloaded.png",
        "simplicity": "Reloaded desktop conversation retains the single settled follow-up and available composer without duplicate rows or controls.",
        "visual": "Reloaded desktop capture matches the live conversation and tool activity with the composer ready and no layout regression.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/mobile-acp-v2-notification-recovery--phone-live.png",
        "simplicity": "Phone layout preserves existing single-column message flow, tool row and composer without extra recovery UI.",
        "visual": "Phone live capture shows the follow-up messages, denied tool row and full-width composer with readable wrapping and no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/mobile-acp-v2-notification-recovery--phone-reloaded.png",
        "simplicity": "Reloaded phone conversation restores the settled follow-up and composer under existing mobile controls without duplicate state.",
        "visual": "Phone reloaded capture matches live content with readable wrapping, visible composer and no clipping or overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-race-merge.log": "619620bba201fd6519cd8c0022d7593ac729cd329aa1f71dd73324f48a00a2e4",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v2-desktop.log": "df42f0a27caaba476c3ad93f267f219213b19bf938f2b7efe37eda7281f55771",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v2-mobile.log": "4c73d2b8029405405384fb7db72b4409e2e80ff50694f18d4e8d7c43ed57248d",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v1-desktop.log": "c1be2cf0de1e343ebc4a8cee0caa5dcf9d7b10a67cbfe317e6770c6813570f45",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-v1-mobile.log": "2b24a0eb10b1670ac88d534f69c0c2a1cf4dae28bc3af5a23b2cddcf834c0eb9",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/web-lint.log": "aee59d20aed6754e5b649a4d92362896f9245538d2f1530d8e8a4b9095a30b0b",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/i18n-guard.log": "a88d801ccc7e2228838c0aa8fc1a7336ba0a634361b441e05c14bc57d9f7d579",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/acp-v2-notification-recovery--desktop-live.png": "ba396e030da2a80f5a730d131f20ea81dc0f60fc8d7c7c6161033ec0b1cb61fa",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/acp-v2-notification-recovery--desktop-reloaded.png": "c537de62e0b18a296e6df74843095475e062c2135b52dba6734cde77092e7851",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/mobile-acp-v2-notification-recovery--phone-live.png": "65f17b4e78551d2a11e93badb232d5d675b71b20eb137117830ed30f03a8e0d9",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/mobile-acp-v2-notification-recovery--phone-reloaded.png": "82745af9849260460b0f8c79a6d4180c86cf88541adc6ffa64e39cb1fab17e62"
    }
  },
  {
    "id": "recheck",
    "attempt": 6,
    "revision": "fixup-r9",
    "observed": "Fresh merged-tree race and static checks passed stale replay suppression, duplicate idle suppression, fresh post-marker settlement once, error settlement and pending reconnect ownership; unchanged verbose lifecycle proof remains valid.",
    "digest": "007bb9c1ce2e218549eb2a8b6178565527d980d34f8f9ccd5718774b0312f843",
    "verdict": "pass",
    "resolution": "Revalidated bounded recheck and replay settlement after merging origin/main and the shell alias regression fixes; fresh merged checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-race-merge.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/typecheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-race-merge.log": "619620bba201fd6519cd8c0022d7593ac729cd329aa1f71dd73324f48a00a2e4",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5"
    }
  },
  {
    "id": "takeover",
    "attempt": 6,
    "revision": "fixup-r9",
    "observed": "Fresh merged-tree race and static checks passed pending numbered prompt, successor ownership, active foreground tool, teardown cancellation and replacement execution cases; explicit idle error/stale-success safeguards remain intact.",
    "digest": "007bb9c1ce2e218549eb2a8b6178565527d980d34f8f9ccd5718774b0312f843",
    "verdict": "pass",
    "resolution": "Revalidated takeover fences after merging origin/main and the shell alias regression fixes; fresh merged checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-race-merge.log",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/typecheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/order03-race-merge.log": "619620bba201fd6519cd8c0022d7593ac729cd329aa1f71dd73324f48a00a2e4",
      "/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/typecheck.log": "7d59651b1a0195894cf38cae74749d3c27d129c8089c491905ccb59df70587a5"
    }
  }
]
```
