---
id: "01-backend-recovery"
specification_version: 1
title: "Recover from storage failures"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-OPENCODE-STORE-RECOVERY-001
acceptance_criteria:
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5
  - AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
system_design:
  - ../../specs/platform/system-design/opencode-storage-failure-recovery.md
---

# Task 01: Recover from storage failures

## Summary

Recognize the OpenCode storage envelope and recover through the existing retry owner, continuing after settled tools.

## In scope

- Dialect recognition, failure code, continuation evidence and admission.

## Out of scope

- Web presentation.

## Acceptance

- The exact envelope schedules recovery; near matches do not.
- A turn with failed and more than 256 settled tools continues; unsettled work does not.
- Office and dynamic decisions are unchanged.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_continuation.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_store_failure_test.go","apps/backend/internal/agentctl/types/streams/continuation.go","apps/backend/internal/agent/runtime/routingerr/routingerr.go","apps/backend/internal/agent/runtime/routingerr/structured.go","apps/backend/internal/agent/runtime/routingerr/policy.go","apps/backend/internal/orchestrator/provider_interruption_continuation.go","apps/backend/internal/orchestrator/provider_interruption_dispatch.go","apps/backend/internal/orchestrator/provider_interruption_opencode_store_test.go","apps/backend/internal/agent/runtime/routingerr/opencode_storage_test.go","apps/backend/internal/agent/runtime/routingpolicy/storage_failure_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_continuation_permissions.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go","apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go","apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait_test.go","apps/backend/internal/agentctl/types/streams/continuation_test.go","apps/backend/internal/orchestrator/event_handlers_agent.go","apps/backend/internal/orchestrator/event_handlers_transient.go","apps/backend/internal/orchestrator/event_handlers_transient_retained_runtime.go","apps/backend/internal/orchestrator/provider_interruption_cancel.go","apps/backend/internal/orchestrator/provider_interruption_notice.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/transient_retry_clock.go","docs/decisions/2026-12-30-continue-after-failed-tools-on-store-failure.md","docs/specs/platform/requirements/provider-interruption-continuation.md"],"scenarios":[{"id":"recognize","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1","AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8"],"owner":"01-backend-recovery","setup":"captured envelope and near matches","action":"classify","expected":"only the exact OpenCode envelope recovers, five times","check":"Go tests","surfaces":[]},{"id":"evidence","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2","AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3","AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4"],"owner":"01-backend-recovery","setup":"turns with failed, pending, permission, background, and 300 settled tools","action":"fail the prompt","expected":"only settled turns continue; empty turns replay","check":"Go tests","surfaces":[]},{"id":"supersede","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5"],"owner":"01-backend-recovery","setup":"pending recovery","action":"cancel or send a new prompt","expected":"no late dispatch","check":"Go tests","surfaces":[]},{"id":"native","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2"],"owner":"01-backend-recovery","setup":"disposable OpenCode data dir, one completed tool","action":"hold an exclusive database lock, release it, send continue","expected":"same conversation answers","check":"manual probe with the installed OpenCode, result recorded","surfaces":[],"risk":"high","cadence":"early","prerequisites":["opencode","model credentials"]}]}
```

## Verification

- `recognize` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1, AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8): captured envelope and near matches; classify; expect only the exact OpenCode envelope recovers, five times. Check: Go tests.
- `evidence` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2, AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3, AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4): turns with failed, pending, permission, background, and 300 settled tools; fail the prompt; expect only settled turns continue; empty turns replay. Check: Go tests.
- `supersede` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5): pending recovery; cancel or send a new prompt; expect no late dispatch. Check: Go tests.
- `native` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2): disposable OpenCode data dir, one completed tool; hold an exclusive database lock, release it, send continue; expect same conversation answers. Check: manual probe with the installed OpenCode, result recorded.

```bash
(cd apps/backend && go test ./internal/agentctl/server/adapter/transport/acp/ ./internal/agent/runtime/routingerr/ ./internal/orchestrator/)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_continuation.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_store_failure_test.go`
- `apps/backend/internal/agentctl/types/streams/continuation.go`
- `apps/backend/internal/agent/runtime/routingerr/routingerr.go`
- `apps/backend/internal/agent/runtime/routingerr/structured.go`
- `apps/backend/internal/agent/runtime/routingerr/policy.go`
- `apps/backend/internal/orchestrator/provider_interruption_continuation.go`
- `apps/backend/internal/orchestrator/provider_interruption_dispatch.go`
- `apps/backend/internal/orchestrator/provider_interruption_opencode_store_test.go`

## Dependencies

None.

## Risks

- The native probe needs model access. If unavailable, the order stays open.

## Parallelism

`sequential`

## Inputs

- The linked requirement, design, and decision.
- `adapter_continuation.go`, `provider_interruption_*.go`, and their tests.

## Results

```json
[
  {
    "id": "recognize",
    "attempt": 1,
    "revision": "f6b4348926e3b1d6eb6b46e4d2e721a31de5916c+dirty",
    "digest": "0f91a240eafc2c7eccbf2a0ea1b170ed6ed569051f71da92dd7d1e679d690a7c",
    "observed": "Task 01 Go tests passed for routingerr, routingpolicy, streams, ACP, mock-agent, and orchestrator. The passing suites cover the exact OpenCode storage envelope mapping only for opencode-acp to agent_storage_unavailable with the five-attempt 5/10/20/40/60 ladder, near matches and other agents staying manual, and Office/dynamic behavior unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-storage-qa/go-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-storage-qa/go-tests.log": "1989b338bfce5fe17c2978357cf64bea66c3380f811933933d266e2628f99172"
    },
    "verdict": "pass"
  },
  {
    "id": "evidence",
    "attempt": 1,
    "revision": "f6b4348926e3b1d6eb6b46e4d2e721a31de5916c+dirty",
    "digest": "0f91a240eafc2c7eccbf2a0ea1b170ed6ed569051f71da92dd7d1e679d690a7c",
    "observed": "Task 01 Go tests passed. The passing suites cover OpenCode continuation evidence with completed and failed tools settled, 300 settled tools accepted, pending tools, unresolved permissions, background work, subagents and malformed updates refused, empty-output failures replayed with the original prompt, and retained non-empty turns continued through the agent_store_live policy.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-storage-qa/go-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-storage-qa/go-tests.log": "1989b338bfce5fe17c2978357cf64bea66c3380f811933933d266e2628f99172"
    },
    "verdict": "pass"
  },
  {
    "id": "supersede",
    "attempt": 1,
    "revision": "f6b4348926e3b1d6eb6b46e4d2e721a31de5916c+dirty",
    "digest": "0f91a240eafc2c7eccbf2a0ea1b170ed6ed569051f71da92dd7d1e679d690a7c",
    "observed": "Task 01 Go tests passed. Cancel, stop, a new human prompt, and a queued prompt end pending storage recovery without a late continuation dispatch, and replay supersession settles cleanly.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-storage-qa/go-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-storage-qa/go-tests.log": "1989b338bfce5fe17c2978357cf64bea66c3380f811933933d266e2628f99172"
    },
    "verdict": "pass"
  },
  {
    "id": "native",
    "attempt": 1,
    "revision": "f6b4348926e3b1d6eb6b46e4d2e721a31de5916c+dirty",
    "digest": "0f91a240eafc2c7eccbf2a0ea1b170ed6ed569051f71da92dd7d1e679d690a7c",
    "observed": "Installed OpenCode 2.6.7 probe passed using isolated XDG_DATA_HOME under a disposable temp directory and a loopback OpenAI-compatible provider. One shell tool call completed (status complete) with provider output probe-tool-output; an exclusive SQLite lock was held on the disposable database and released; the prompt ended with internal error disposition retain_runtime, source acp_prompt, kind opencode.session_store_failure, message Internal error: Failed to execute statement, rpc code -32603, and a safe opencode_live_session_settled_tools_v1 continuation snapshot; continue carried the prior tool output and completed on the same native session. A subsequent non-storage prompt error published nil ContinuationSafety.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-storage-qa/native-probe.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-storage-qa/native-probe.log": "b3c482cd4dd198bac38de76122c3023d6040e4e73c0f73a8df40186f67620637"
    },
    "verdict": "pass"
  }
]
```
