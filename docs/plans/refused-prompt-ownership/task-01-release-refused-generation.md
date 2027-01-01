---
id: "01-release-refused-generation"
specification_version: 1
title: "Release refused prompt generations"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002
acceptance_criteria:
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.1
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.2
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.4
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5
system_design:
  - ../../specs/platform/system-design/prompt-completion-ownership.md
---

# Task 01: Release refused prompt generations

## Summary

A prompt that never reached the provider stops owning its execution. Provider idle reports
then settle the session, including a report that arrives during the refused handoff.

## In scope

- Retire the generation on each proven-unsent exit after `admitPrompt`.
- Restore READY when no agent activity followed admission.
- Keep and replay the latest idle completion fenced by an unresolved handoff.
- Accept a native idle completion when the open generation was never dispatched and no
  handoff is in progress.
- Log idle completions that are not applied.

## Out of scope

- Adapter, agentctl protocol, orchestrator, and queue changes.
- Resolution of uncertain submissions or recovery blocks.

## Acceptance

- The deferred-prompt regression fails before the change and passes after it, with
  completion payloads shaped like ACP v1 and ACP v2.
- A dispatched prompt still rejects unnumbered completions, and an uncertain prompt still
  accepts its own late numbered completion.
- Concurrent refusal and idle delivery publish exactly one ready event under the race
  detector.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/session.go","apps/backend/internal/agent/runtime/lifecycle/execution_store.go","apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/refused_prompt_ownership_test.go","apps/backend/internal/agent/runtime/lifecycle/manager.go","apps/backend/internal/agent/runtime/lifecycle/refused_prompt.go","apps/backend/internal/agentctl/types/streams/agent.go"],"scenarios":[{"id":"refused-then-idle","ac":["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.1"],"owner":"01-release-refused-generation","setup":"ready execution; agentctl refuses the prompt; repeat for ACP v1 and v2 payloads","action":"deliver a native idle completion","expected":"one ready event and the next prompt is admitted","check":"go test TestRefusedPrompt","surfaces":[]},{"id":"idle-during-refusal","ac":["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.2"],"owner":"01-release-refused-generation","setup":"prompt handoff blocked in the transport","action":"deliver idle, then refuse in one case and accept in the other","expected":"refusal applies idle once; acceptance leaves the prompt pending","check":"go test -race TestRefusedPrompt","surfaces":[],"risk":"high","cadence":"early"},{"id":"uncertain-prompt","ac":["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.4"],"owner":"01-release-refused-generation","setup":"response lost after the transport write","action":"deliver idle, then the numbered completion","expected":"idle settles the session and the numbered completion remains valid","check":"go test TestRefusedPrompt","surfaces":[]},{"id":"unapplied-idle-log","ac":["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5"],"owner":"01-release-refused-generation","setup":"dispatched prompt is pending","action":"deliver an unnumbered idle completion","expected":"completion is rejected and the log contains its generations","check":"go test TestRefusedPrompt","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'TestRefusedPrompt|TestDeferredPromptAdmission|TestAdmissionRejection|NativeAsync|DispatchCompletion|Wake|Steer' -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/refused_prompt_ownership_test.go` (new)

## Dependencies

None.

## Risks

- Preserve lock order: prompt serialization, prompt lifecycle, then store.
- Replay the saved completion only after releasing `promptLifecycleMu`.

## Parallelism

`sequential`

## Inputs

- System design sections "Refused prompt release" and "Dispatch acknowledgement".
- `undelivered_admission_rejection_test.go` and `native_async_turn_identity_test.go`.

## Results

Done on 2026-12-30.

- New `lifecycle/refused_prompt.go` retires unsent generations and holds and replays the
  idle report that arrives during a refused handoff.
- Regression tests failed before the change for the expected reasons (session stayed
  RUNNING, no ready event, no log).
- The verification command passed, including the race detector.
- The full `lifecycle` package passed, and `scripts/lint-go-changed` reported 0 issues.

```json
[{"id":"refused-then-idle","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"f2dbded28528fec89a78dccb13e52010bd616b50bce54a41476658b533959c05","observed":"ACP v1 and v2 payloads produced one ready event and the next prompt was admitted","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log":"bbfbe7c442f02826198c028e476c182fa1cb390e76f7297e174ac84d0cc0943c"},"verdict":"pass"},{"id":"idle-during-refusal","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"f2dbded28528fec89a78dccb13e52010bd616b50bce54a41476658b533959c05","observed":"refusal applied the held idle once; an accepted prompt stayed pending; no race reported","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log":"bbfbe7c442f02826198c028e476c182fa1cb390e76f7297e174ac84d0cc0943c"},"verdict":"pass"},{"id":"uncertain-prompt","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"f2dbded28528fec89a78dccb13e52010bd616b50bce54a41476658b533959c05","observed":"idle settled the session and the numbered completion was still claimed","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log":"bbfbe7c442f02826198c028e476c182fa1cb390e76f7297e174ac84d0cc0943c"},"verdict":"pass"},{"id":"unapplied-idle-log","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"f2dbded28528fec89a78dccb13e52010bd616b50bce54a41476658b533959c05","observed":"the idle was rejected and the log carried the dispatched generation","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01.log":"bbfbe7c442f02826198c028e476c182fa1cb390e76f7297e174ac84d0cc0943c"},"verdict":"pass"},{"id":"refused-then-idle","attempt":2,"revision":"2bb095dd595b","digest":"f0e82076f50ea56a4d480575bf7f0249791c22df1b349bda62d292f7aa080e61","observed":"ACP v1 and v2 payloads produced one ready event and the next prompt was admitted","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log":"9771b8506dc34f4a97f63a607d4a9a2a9050348004687a8f20aad52589e5ceb7"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."},{"id":"idle-during-refusal","attempt":2,"revision":"2bb095dd595b","digest":"f0e82076f50ea56a4d480575bf7f0249791c22df1b349bda62d292f7aa080e61","observed":"refusal applied the held idle once; an accepted prompt stayed pending; no race reported","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log":"9771b8506dc34f4a97f63a607d4a9a2a9050348004687a8f20aad52589e5ceb7"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."},{"id":"uncertain-prompt","attempt":2,"revision":"2bb095dd595b","digest":"f0e82076f50ea56a4d480575bf7f0249791c22df1b349bda62d292f7aa080e61","observed":"idle settled the session and the numbered completion was still claimed","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log":"9771b8506dc34f4a97f63a607d4a9a2a9050348004687a8f20aad52589e5ceb7"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."},{"id":"unapplied-idle-log","attempt":2,"revision":"2bb095dd595b","digest":"f0e82076f50ea56a4d480575bf7f0249791c22df1b349bda62d292f7aa080e61","observed":"the idle was rejected and the log carried the dispatched generation","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-01-attempt2.log":"9771b8506dc34f4a97f63a607d4a9a2a9050348004687a8f20aad52589e5ceb7"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."}]
```
