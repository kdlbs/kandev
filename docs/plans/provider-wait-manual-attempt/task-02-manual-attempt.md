---
id: "02-manual-attempt"
specification_version: 1
title: "Add the manual attempt"
status: done
wave: 2
depends_on:
  - "01-usable-wait"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.3
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.4
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.5
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.6
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.7
  - AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.8
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
---

# Task 02: Add the manual attempt

## Summary

Add **Try now** to a timed wait and give the user's recovery actions the same
permission. One turn tests the provider. If it is clean, every waiting session is
released.

## In scope

- The fixed-profile branch of `session.route_action` `retry`.
- Prompt authorization and the specified error mapping for that branch.
- The circuit observation number, one-turn grant, and guarded circuit close.
- The button, progress, error state, locales, and integrated browser flow.
- Public documentation of the wait and the action.

## Out of scope

- Early automatic attempts and account-hold release.
- Dynamic-profile and Office behavior, including dynamic retry authorization.

## Acceptance

1. **Try now** or a user's recovery action permits one turn in that session;
   automatic, plugin, and system recovery do not.
2. Only a clean permitted turn closes the observed circuit and releases other
   sessions. A limit, cancellation, or unrelated failure keeps them waiting.
3. Desktop and phone complete the flow, and no queued message is sent twice.

## ASCII UI preview

UI-02, UI-03, and UI-06. See the [full preview](plan.md#ascii-ui-preview).

```text
Desktop
| (clock) Claude usage limit reached           [ Try now ] |
|         Resets at 01:50. Messages you send will wait.    |

Phone
| (clock) Claude usage limit   |
|         reached              |
| Resets at 01:50. Messages    |
| you send will wait.          |
| [         Try now          ] |
```

AC .3, .7, .8.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6303.json","apps/backend/internal/orchestrator/fixed_profile_attempt_recovery_test.go","apps/web/src/locales/pseudo/task.json","apps/backend/internal/orchestrator/fixed_profile_attempt_delivery_test.go","apps/backend/internal/agent/runtime/dynamic/circuit_observation_test.go","apps/web/e2e/helpers/provider-wait.ts","docs/public/agents-and-profiles.md","apps/backend/internal/orchestrator/fixed_profile_wait.go","apps/backend/internal/orchestrator/fixed_profile_wait_test.go","apps/backend/internal/task/handlers/message_handlers_queue_on_suspension_test.go","apps/backend/internal/task/handlers/message_handlers_queue_suspended.go","apps/backend/internal/task/handlers/message_handlers_resume_readiness_test.go","apps/web/components/task/chat/chat-input-area.test.tsx","apps/backend/internal/orchestrator/fixed_profile_admission.go","apps/backend/internal/orchestrator/fixed_profile_queue.go","apps/backend/internal/orchestrator/fixed_profile_admission_test.go","apps/backend/internal/orchestrator/event_handlers_streaming.go","apps/backend/internal/orchestrator/event_handlers_workflow.go","apps/backend/internal/orchestrator/queue_send_now.go","apps/backend/internal/task/handlers/message_handlers.go","apps/backend/internal/task/handlers/message_handlers_queue_on_runtime_unavailable_test.go","apps/backend/internal/task/repository/sqlite/session.go","apps/backend/internal/task/repository/sqlite/session_test.go","apps/web/lib/provider-wait.ts","apps/web/lib/provider-wait.test.ts","apps/web/lib/ws/handlers/agent-session.ts","apps/web/lib/state/slices/session/session-merge.ts","apps/web/lib/state/slices/session/session-merge-provider-wait.test.ts","apps/web/components/task/chat/provider-wait-notice.tsx","apps/web/components/task/chat/provider-wait-notice.test.tsx","apps/web/components/task/chat/composer-status-notices.tsx","apps/web/components/task/chat/composer-status-notices.test.tsx","apps/web/components/task/chat/chat-input-area.tsx","apps/web/components/task/chat/queued-ghost-list.tsx","apps/web/hooks/domains/session/use-session-state.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/backend/internal/agent/runtime/dynamic/circuit.go","apps/backend/internal/agent/runtime/dynamic/circuit_backoff.go","apps/backend/internal/agent/runtime/dynamic/circuit_test.go","apps/backend/internal/agent/runtime/dynamic/fixed_profile.go","apps/backend/internal/agent/runtime/fixed_profile_circuit.go","apps/backend/internal/orchestrator/fixed_profile_attempt.go","apps/backend/internal/orchestrator/fixed_profile_attempt_test.go","apps/backend/internal/orchestrator/fixed_profile_completion.go","apps/backend/internal/orchestrator/event_handlers_agent.go","apps/backend/internal/orchestrator/dynamic_launch.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/service.go","apps/backend/internal/orchestrator/session_launch.go","apps/backend/internal/orchestrator/handlers/handlers.go","apps/backend/internal/orchestrator/handlers/handlers_route_action_test.go","apps/web/e2e/tests/session/provider-wait.spec.ts","apps/web/e2e/tests/session/mobile-provider-wait.spec.ts"],"scenarios":[{"id":"attempt-isolation","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.3","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.5","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.7"],"owner":"02-manual-attempt","risk":"high","cadence":"early","setup":"Two sessions share an open circuit, each with two queued prompts; add auto-run-off, view-only, automatic, and plugin recovery controls.","action":"Request retry twice for the first session, then exercise each control.","expected":"Only the first session sends one prompt; auto-run off sends none; the controls gain no permission.","check":"go test ./internal/orchestrator -run TestFixedProfileAttempt","surfaces":[]},{"id":"attempt-outcomes","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.4"],"owner":"02-manual-attempt","risk":"high","cadence":"early","setup":"Bind a grant to a turn while another session waits; include a circuit restored without a timestamp and two openings at one clock value.","action":"Settle clean, limited, cancelled, unrelated-failure, ungranted, and pre-dispatch-failure outcomes.","expected":"Only a clean bound turn on the same observation releases the other session; cancel and unrelated failure show the wait again; pre-dispatch failure keeps the grant.","check":"go test ./internal/orchestrator ./internal/agent/runtime/dynamic","surfaces":[]},{"id":"attempt-errors","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.6","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.7"],"owner":"02-manual-attempt","setup":"Prepare view-only, missing, active-turn, held, feature-off, and already-ended cases, with no dynamic route handler.","action":"Send session.route_action retry for each.","expected":"Each case returns the result in the system design table; an ended wait succeeds.","check":"go test ./internal/orchestrator/handlers -run RouteAction","surfaces":[]},{"id":"recovery-grants","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.5"],"owner":"02-manual-attempt","setup":"Open a circuit on a failed session.","action":"Run each user recovery action, then repeat with a launch failure and from an automatic caller.","expected":"User actions can start one turn; a failed launch removes the grant; the automatic caller gains none.","check":"go test ./internal/orchestrator -run TestFixedProfileAttempt","surfaces":[]},{"id":"attempt-controls","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.7"],"owner":"02-manual-attempt","setup":"Render a timed wait without a route generation and make the first request fail.","action":"Activate Try now by keyboard, read the error, and activate it again.","expected":"The request sends generation zero; the button is disabled in progress, the error is announced, and the second request succeeds.","check":"vitest provider-wait-notice.test.tsx","surfaces":[]},{"id":"provider-wait-journey","ac":["AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.3","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.4","AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.8"],"owner":"02-manual-attempt","cadence":"integrated","setup":"Enable dynamic agent routing, limit the mock provider, and open two sessions on one profile.","action":"Reload, send a message, see it queued, lift the mock limit, activate Try now, and open the second session. Repeat the layout check in a narrow fine-pointer viewport.","expected":"The message is answered once and both notices clear without a reload; desktop action is 28 px high; phone action is at least 44 px, unclipped, with no page overflow.","check":"managed Playwright provider-wait specs","surfaces":["desktop/waiting","desktop/released","phone/waiting","phone/released"]}]}
```

## Verification

The most serious failure is releasing every session before the provider has
accepted one. `attempt-isolation` and `attempt-outcomes` must pass before UI
work starts.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test ./internal/agent/runtime/... -run 'Circuit|FixedProfile' -count=1)
(cd apps/backend && go test -race ./internal/orchestrator ./internal/orchestrator/handlers -run 'TestFixedProfile|RouteAction' -count=1)
(cd apps/web && pnpm exec vitest run components/task/chat/provider-wait-notice.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
make build-backend build-web
(cd apps/web && pnpm exec playwright test --config e2e/playwright.config.ts tests/session/provider-wait.spec.ts --project=chromium)
(cd apps/web && pnpm exec playwright test --config e2e/playwright.config.ts tests/session/mobile-provider-wait.spec.ts --project=mobile-chrome)
```

## Files likely touched

- `apps/backend/internal/orchestrator/fixed_profile_attempt.go`
- `apps/backend/internal/orchestrator/{service,session_launch,task_operations,dynamic_launch,fixed_profile_admission,fixed_profile_completion}.go`
- `apps/backend/internal/orchestrator/handlers/handlers.go`
- `apps/backend/internal/agent/runtime/dynamic/{circuit,fixed_profile}.go`
- `apps/web/components/task/chat/provider-wait-notice.tsx`
- `apps/web/e2e/tests/session/{provider-wait,mobile-provider-wait}.spec.ts`
- `docs/public/**`, through `/docs-maintainer`

## Dependencies

Task 01 supplies the wait record and notice.

## Risks

- All three clean-completion sites must use the guarded close, and every
  settlement path must end the grant.
- Admission runs before a turn ID exists. The claim must survive until binding
  and be returned on each pre-dispatch failure path.
- The launch admission path checks a profile, not a session, today. It must
  receive the session's grant or Resume can be refused.

## Parallelism

`sequential`

## Inputs

- System design: Manual attempt.
- Patterns: `ReleaseHold`, `DynamicRouteRecovery`, `ApplyRouteAction`.

## Results

```json
[
{"id": "attempt-isolation", "attempt": 1, "observed": "TestFixedProfileAttempt*: only the first session sent one prompt, auto-run off sent none, view-only and automatic recovery gained no permission.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "941cb9ebc827398f425658dcabc6efd88de686eb6da5148837c82eaf53a52925", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25"}},
{"id": "attempt-outcomes", "attempt": 1, "observed": "Only a clean turn bound to the permit on the same observation released the other session; other outcomes kept it waiting.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "941cb9ebc827398f425658dcabc6efd88de686eb6da5148837c82eaf53a52925", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25"}},
{"id": "attempt-errors", "attempt": 1, "observed": "RouteAction and turn-state tests return the design table results; a queued message's open turn does not refuse the attempt.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "941cb9ebc827398f425658dcabc6efd88de686eb6da5148837c82eaf53a52925", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25"}},
{"id": "recovery-grants", "attempt": 1, "observed": "User recovery granted one turn, a failed launch removed it, automatic recovery gained none.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "941cb9ebc827398f425658dcabc6efd88de686eb6da5148837c82eaf53a52925", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/orchestrator.txt": "83545e1ccd237a0f9b002e702a203d70529ae6578c45177ce7f38e08d6be9f25"}},
{"id": "attempt-controls", "attempt": 1, "observed": "The request sends generation zero, the button is disabled in progress, the error is announced and the second request succeeds.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "941cb9ebc827398f425658dcabc6efd88de686eb6da5148837c82eaf53a52925", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/vitest.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/vitest.txt": "c749c88ed67b203764eade00c226c6f61678f7a367a6c66f301b82e28735e2b3"}},
{"id": "provider-wait-journey", "attempt": 1, "observed": "Desktop and phone Playwright pass: queued message answered once, both notices cleared without reload, 28 px desktop and at least 44 px phone and narrow actions, no page overflow.", "revision": "1ce682e8e61b plus uncommitted working tree", "digest": "941cb9ebc827398f425658dcabc6efd88de686eb6da5148837c82eaf53a52925", "verdict": "pass", "evidence": ["~/.cache/kdev-control/runs/provider-wait-final/e2e-desktop.txt", "~/.cache/kdev-control/runs/provider-wait-final/e2e-phone.txt"], "sha256": {"~/.cache/kdev-control/runs/provider-wait-final/e2e-desktop.txt": "77bd9352566f0d9bc5bca932f4ea0fd3e8d5fb167764535bc7532e03c87240f1", "~/.cache/kdev-control/runs/provider-wait-final/e2e-phone.txt": "630ceba0e72bd5bb16a4fdebf185aaa3f1c51ab9460178906b4f0711b385a485", "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-desktop-waiting.png": "66f5442eae937ddc2d5f8b668950e622435170be99dfe7f7bf18dcf81eb2c0db", "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-desktop-released.png": "4dc1f41d7cbed4227151688a18da49857706e2e81965f41278ec85b7c0ac5d43", "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-phone-waiting.png": "a8a47693bb58ca895d9b38b8e29b8ef03beb4848c937d9a00233807df5683553", "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-phone-released.png": "2d1e55ab144dd856effe4d55488ea26978e713eb57279970702da972425e9511"}, "review": {"desktop/waiting": {"capture": "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-desktop-waiting.png", "simplicity": "One notice above the composer with one action.", "visual": "Matches UI-02; warning tone, 28 px button, no overlap.", "simplicity_verdict": "pass", "visual_verdict": "pass"}, "desktop/released": {"capture": "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-desktop-released.png", "simplicity": "Notice and queue chip gone; nothing to dismiss.", "visual": "Composer returns to its normal layout.", "simplicity_verdict": "pass", "visual_verdict": "pass"}, "phone/waiting": {"capture": "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-phone-waiting.png", "simplicity": "Same content and single action, stacked.", "visual": "Matches UI-06; full-width button of at least 44 px, no clipping or page overflow.", "simplicity_verdict": "pass", "visual_verdict": "pass"}, "phone/released": {"capture": "~/.cache/kdev-control/runs/provider-wait-final/provider-wait-phone-released.png", "simplicity": "Notice gone; the reply is in the transcript.", "visual": "No layout residue.", "simplicity_verdict": "pass", "visual_verdict": "pass"}}}
]
```

Notes:

- The browser journey found two defects that unit tests missed: the hidden
  notice (see task 01) and a `CONFLICT` for any session that had sent a message
  during the wait. Both are fixed with regression tests.
- The E2E setup writes the open circuit to the database. The mock agent's prompt
  errors keep the runtime alive, and that retained-failure path does not record a
  resource circuit. This predates this plan and is not changed here.
- The browser runs needed longer fixture startup limits on a loaded host. The
  limits were changed locally only. The desktop captures predate the review
  fixes, which changed only the accessible name of that button.
- PR review added fixes for passthrough writes, unlaunched sessions after a
  workflow transition, restart recovery and probe reopening, each in
  `fixed_profile_attempt_recovery_test.go` or `circuit_observation_test.go`.
- Changed-file Go lint reports no issues. The full `./internal/orchestrator`
  package hit a 20 minute local timeout; CI owns that run.
