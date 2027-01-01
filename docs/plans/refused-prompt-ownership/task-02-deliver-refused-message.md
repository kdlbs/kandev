---
id: "02-deliver-refused-message"
specification_version: 1
title: "Deliver refused queued messages"
status: done
wave: 2
depends_on: ["01-release-refused-generation"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002
acceptance_criteria:
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5
system_design:
  - ../../specs/platform/system-design/prompt-completion-ownership.md
---

# Task 02: Deliver refused queued messages

## Summary

A refused queued message is delivered when the provider becomes idle, including when the
idle report arrives before the message is back in the queue. The user sees no error.

## In scope

- Mark the existing drain-pending flag when a ready event finds a queued dispatch in flight.
- Consume it after the refused message is restored and its reservation is released.
- Log an expected deferral at info level instead of error.

## Out of scope

- Timers, polling, immediate retries, capacity, merging, and frontend changes.

## Acceptance

- With ready before and after requeue, the message is delivered once, in its original
  order, and no error, warning, or notice message is created.
- Repeated refusals cause one attempt per ready event. A paused queue or an open recovery
  block still prevents delivery.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/event_handlers_agent.go","apps/backend/internal/orchestrator/event_handlers_workflow.go","apps/backend/internal/orchestrator/queued_dispatch.go","apps/backend/internal/orchestrator/refused_prompt_queue_drain_test.go","apps/backend/internal/agent/runtime/lifecycle/session.go","apps/backend/internal/agent/runtime/lifecycle/execution_store.go","apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/refused_prompt_ownership_test.go","apps/backend/internal/agent/runtime/lifecycle/manager.go","apps/backend/internal/agent/runtime/lifecycle/refused_prompt.go","apps/backend/internal/agentctl/types/streams/agent.go","apps/backend/internal/orchestrator/queue_send_now.go"],"scenarios":[{"id":"refused-message-delivery","ac":["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3","AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5"],"owner":"02-deliver-refused-message","setup":"two queued messages; the first is refused while agent-started work runs","action":"report idle before requeue in one case and after it in the other","expected":"session leaves RUNNING, both messages arrive once in order, no notice is stored","check":"go test -race TestRefusedPromptQueue","surfaces":[],"cadence":"integrated"},{"id":"no-retry-loop","ac":["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3"],"owner":"02-deliver-refused-message","setup":"provider refuses twice; repeat with a paused queue and a recovery block","action":"report idle once per refusal","expected":"one attempt per ready event and none while blocked","check":"go test TestRefusedPromptQueue","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'TestRefusedPromptQueue|NativeAsync|QueuedDispatch|AdmissionDeferred|HandleAgentReady' -count=1)
(cd apps/backend && go build -trimpath ./...)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/queued_dispatch.go`
- `apps/backend/internal/orchestrator/refused_prompt_queue_drain_test.go` (new)

## Dependencies

Task 01.

## Risks

- The flag must be consumed after reservation release, or the drain skips again.

## Parallelism

`sequential`

## Inputs

- System design section "Refused queue delivery".
- `wake_request_settlement_test.go` and existing `drainQueuedDispatchIfPending` callers.

## Results

Done on 2026-12-30.

- `deferDrainToQueuedDispatch` marks a ready event that arrives during a queued dispatch.
  A refused admission is now logged at info level.
- The new tests failed before the change. They then passed five times with the race
  detector, and the verification commands passed.
- The full `internal/orchestrator/...` packages passed, and `scripts/lint-go-changed`
  reported 0 issues.

```json
[{"id":"refused-message-delivery","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"f73693dd6d5fba8a9463a01492496208f9edc82fe06aff970e1afd68b58cd2c6","observed":"both messages arrived once in order with ready before and after requeue; no error message or error log","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02.log":"7813dfa893f6118872a100f44fc5ab0f7940ac4382b9c6cccbd8ad33c3b4a7e6"},"verdict":"pass"},{"id":"no-retry-loop","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"f73693dd6d5fba8a9463a01492496208f9edc82fe06aff970e1afd68b58cd2c6","observed":"one attempt per ready event; none with a paused queue or a recovery block","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02.log":"7813dfa893f6118872a100f44fc5ab0f7940ac4382b9c6cccbd8ad33c3b4a7e6"},"verdict":"pass"},{"id":"refused-message-delivery","attempt":2,"revision":"2bb095dd595b","digest":"9edfb9a86e715cc8cb55255b1294a6e83bea68115bc7e1dc85fe9b9cf9879c9e","observed":"both messages arrived once in order with ready before and after requeue; no error message or error log","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02-attempt2.log":"7279ac3ed6486a2148f77c5f20b207a9daf15c188a0c6703cca2f00365ed43ff"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."},{"id":"no-retry-loop","attempt":2,"revision":"2bb095dd595b","digest":"9edfb9a86e715cc8cb55255b1294a6e83bea68115bc7e1dc85fe9b9cf9879c9e","observed":"one attempt per ready event; none with a paused queue or a recovery block","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-02-attempt2.log":"7279ac3ed6486a2148f77c5f20b207a9daf15c188a0c6703cca2f00365ed43ff"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."}]
```
