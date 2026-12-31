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
{"version":1,"inputs":["apps/backend/internal/agent/runtime/routingerr/opencode_storage_test.go","apps/backend/internal/agent/runtime/routingerr/policy.go","apps/backend/internal/agent/runtime/routingerr/routingerr.go","apps/backend/internal/agent/runtime/routingerr/structured.go","apps/backend/internal/agent/runtime/routingpolicy/storage_failure_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_continuation.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_continuation_permissions.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_store_failure_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go","apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go","apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait_test.go","apps/backend/internal/agentctl/types/streams/continuation.go","apps/backend/internal/agentctl/types/streams/continuation_test.go","apps/backend/internal/orchestrator/event_handlers_agent.go","apps/backend/internal/orchestrator/event_handlers_transient.go","apps/backend/internal/orchestrator/event_handlers_transient_retained_runtime.go","apps/backend/internal/orchestrator/event_handlers_transient_state.go","apps/backend/internal/orchestrator/provider_interruption_cancel.go","apps/backend/internal/orchestrator/provider_interruption_continuation.go","apps/backend/internal/orchestrator/provider_interruption_dispatch.go","apps/backend/internal/orchestrator/provider_interruption_notice.go","apps/backend/internal/orchestrator/provider_interruption_opencode_store_test.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/transient_retry_clock.go","docs/decisions/2026-12-30-continue-after-failed-tools-on-store-failure.md","docs/specs/platform/requirements/provider-interruption-continuation.md"],"scenarios":[{"id":"recognize","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1","AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8"],"owner":"01-backend-recovery","setup":"captured envelope and near matches","action":"classify","expected":"only the exact OpenCode envelope recovers, five times","check":"Go tests","surfaces":[]},{"id":"evidence","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2","AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3","AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4"],"owner":"01-backend-recovery","setup":"turns with failed, pending, permission, background, and 300 settled tools","action":"fail the prompt","expected":"only settled turns continue; empty turns replay","check":"Go tests","surfaces":[]},{"id":"supersede","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5"],"owner":"01-backend-recovery","setup":"pending recovery","action":"cancel or send a new prompt","expected":"no late dispatch","check":"Go tests","surfaces":[]},{"id":"native","ac":["AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2"],"owner":"01-backend-recovery","setup":"disposable OpenCode data dir, one completed tool","action":"hold an exclusive database lock, release it, send continue","expected":"same conversation answers","check":"manual probe with the installed OpenCode, result recorded","surfaces":[],"risk":"high","cadence":"early","prerequisites":["opencode","model credentials"]}]}
```

## Verification

- `recognize` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1, AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8): captured envelope and near matches; classify; expect only the exact OpenCode envelope recovers, five times. Check: Go tests.
- `evidence` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2, AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3, AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4): turns with failed, pending, permission, background, and 300 settled tools; fail the prompt; expect only settled turns continue; empty turns replay. Check: Go tests.
- `supersede` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5): pending recovery; cancel or send a new prompt; expect no late dispatch. Check: Go tests.
- `native` (AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2): disposable OpenCode data dir, one completed tool; hold an exclusive database lock, release it, send continue; expect same conversation answers. Check: manual probe with the installed OpenCode, result recorded.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp/ ./internal/agent/runtime/routingerr/ ./internal/orchestrator/)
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
  },
  {
    "id": "recognize",
    "attempt": 2,
    "revision": "c5ebc4ba986046999b661fcdbd8267fc886f122c",
    "digest": "a12e0bc26370a5ac847d7e82d4188e0998eed56ff29ed5bdea8409d49bed31f6",
    "resolution": "Refreshed digest after merging origin/main; post-merge Go suites and targeted orchestrator storage tests passed with the exact OpenCode envelope and continuation behavior unchanged.",
    "observed": "Post-merge full orchestrator package (483.779s) and Go suites passed for routingerr, routingpolicy, streams, ACP, and mock-agent; targeted orchestrator OpenCode storage tests passed. The exact OpenCode envelope maps to agent_storage_unavailable for opencode-acp with the five-attempt ladder, while near matches and other agents remain manual.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-storage-tests.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-full.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log": "0b1300451b23247198048b4f1b30e583448b9724bdae5d03c3bac2d344382d78",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-storage-tests.log": "031c95246a380ff36789d7b06af19391e8e218d24815df87492f53206d11d3cf",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-full.log": "6cda97c0f221964e3c60ad09f33765683d2d61876145fd3036b2fd7f07f8cf03"
    },
    "verdict": "pass"
  },
  {
    "id": "evidence",
    "attempt": 2,
    "revision": "c5ebc4ba986046999b661fcdbd8267fc886f122c",
    "digest": "a12e0bc26370a5ac847d7e82d4188e0998eed56ff29ed5bdea8409d49bed31f6",
    "resolution": "Refreshed digest after merging origin/main; post-merge Go suites and targeted orchestrator storage tests passed with the exact OpenCode envelope and continuation behavior unchanged.",
    "observed": "Post-merge full orchestrator package (483.779s) and Go suites and targeted orchestrator OpenCode storage tests passed. They cover settled completed and failed tools, 300 settled tools accepted, pending tools, unresolved permissions, background work, subagents, malformed updates, empty-output replay, and retained non-empty turns continued through agent_store_live.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-storage-tests.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-full.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log": "0b1300451b23247198048b4f1b30e583448b9724bdae5d03c3bac2d344382d78",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-storage-tests.log": "031c95246a380ff36789d7b06af19391e8e218d24815df87492f53206d11d3cf",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-full.log": "6cda97c0f221964e3c60ad09f33765683d2d61876145fd3036b2fd7f07f8cf03"
    },
    "verdict": "pass"
  },
  {
    "id": "supersede",
    "attempt": 2,
    "revision": "c5ebc4ba986046999b661fcdbd8267fc886f122c",
    "digest": "a12e0bc26370a5ac847d7e82d4188e0998eed56ff29ed5bdea8409d49bed31f6",
    "resolution": "Refreshed digest after merging origin/main; post-merge Go suites and targeted orchestrator storage tests passed with the exact OpenCode envelope and continuation behavior unchanged.",
    "observed": "Post-merge full orchestrator package (483.779s) and Go suites and targeted orchestrator OpenCode storage tests passed. Cancel, stop, a new human prompt, and a queued prompt end pending storage recovery without a late continuation dispatch, and replay supersession settles cleanly.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-storage-tests.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-full.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log": "0b1300451b23247198048b4f1b30e583448b9724bdae5d03c3bac2d344382d78",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-storage-tests.log": "031c95246a380ff36789d7b06af19391e8e218d24815df87492f53206d11d3cf",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-orchestrator-full.log": "6cda97c0f221964e3c60ad09f33765683d2d61876145fd3036b2fd7f07f8cf03"
    },
    "verdict": "pass"
  },
  {
    "id": "native",
    "attempt": 2,
    "revision": "c5ebc4ba986046999b661fcdbd8267fc886f122c",
    "digest": "a12e0bc26370a5ac847d7e82d4188e0998eed56ff29ed5bdea8409d49bed31f6",
    "resolution": "Re-recorded the digest after syncing origin/main; the probed adapter, dialect, and continuation inputs are unchanged and the installed OpenCode 2.6.7 probe log remains valid.",
    "observed": "The native probe evidence remains the installed OpenCode 2.6.7 run using an isolated XDG_DATA_HOME, a disposable SQLite lock, and a local stand-in OpenAI-compatible model provider: one completed shell tool call carried probe-tool-output, the exact storage failure produced a safe opencode_live_session_settled_tools_v1 snapshot, same-session continue carried the tool output, and a subsequent non-storage error published no snapshot. Post-merge ACP package tests including the storage failure suite also passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/native-probe.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/native-probe.log": "b3c482cd4dd198bac38de76122c3023d6040e4e73c0f73a8df40186f67620637",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/merged-go-tests.log": "0b1300451b23247198048b4f1b30e583448b9724bdae5d03c3bac2d344382d78"
    },
    "verdict": "pass"
  },
  {
    "id": "recognize",
    "attempt": 3,
    "revision": "a59438c38182086ef8e7e67c11818a5c74d5e9cf+dirty",
    "digest": "fbdc97b63c060cf96bcdf839e1d9aac49ebe527df45ee4f141bccf8e87df1b51",
    "resolution": "Addressed PR review findings and refreshed digest; reran affected Go packages and the full orchestrator package.",
    "observed": "PR review fixup Go checks passed: routingerr, routingpolicy, streams, ACP, mock-agent, and the full orchestrator package (443.560s). ACP tests cover the exact OpenCode storage envelope unchanged, the permission limit counting unresolved permissions only, duplicate-ID rejection, and standalone adapter cleanup.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-orchestrator-full.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log": "af77f9ea2a335af84bd46b1ea12cb8d3ee70014d116e020a5d6bfe3c3f5e9599",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-orchestrator-full.log": "3d23df7c36752ee7fbf7e5ee6dc03015834f1a5cf10b4982316713a91e282e5a"
    },
    "verdict": "pass"
  },
  {
    "id": "evidence",
    "attempt": 3,
    "revision": "a59438c38182086ef8e7e67c11818a5c74d5e9cf+dirty",
    "digest": "fbdc97b63c060cf96bcdf839e1d9aac49ebe527df45ee4f141bccf8e87df1b51",
    "resolution": "Addressed PR review findings and refreshed digest; reran affected Go packages and the full orchestrator package.",
    "observed": "PR review fixup Go checks passed. Updated coverage isolates unresolved-permission evidence from unfinished tools, proves 257 settled OpenCode permissions remain eligible while other support values keep the cumulative ID limit, refuses lost-runtime replays without launching a replacement, and preserves a human successor prompt across storage replay retirement. The full orchestrator package passed (443.560s).",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-orchestrator-full.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log": "af77f9ea2a335af84bd46b1ea12cb8d3ee70014d116e020a5d6bfe3c3f5e9599",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-orchestrator-full.log": "3d23df7c36752ee7fbf7e5ee6dc03015834f1a5cf10b4982316713a91e282e5a"
    },
    "verdict": "pass"
  },
  {
    "id": "supersede",
    "attempt": 3,
    "revision": "a59438c38182086ef8e7e67c11818a5c74d5e9cf+dirty",
    "digest": "fbdc97b63c060cf96bcdf839e1d9aac49ebe527df45ee4f141bccf8e87df1b51",
    "resolution": "Addressed PR review findings and refreshed digest; reran affected Go packages and the full orchestrator package.",
    "observed": "PR review fixup Go checks passed. Successor prompt preservation, cancellation cache deletion, lost-runtime replay refusal, and supersession tests passed; the full orchestrator package passed (443.560s).",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-orchestrator-full.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log": "af77f9ea2a335af84bd46b1ea12cb8d3ee70014d116e020a5d6bfe3c3f5e9599",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-orchestrator-full.log": "3d23df7c36752ee7fbf7e5ee6dc03015834f1a5cf10b4982316713a91e282e5a"
    },
    "verdict": "pass"
  },
  {
    "id": "native",
    "attempt": 3,
    "revision": "a59438c38182086ef8e7e67c11818a5c74d5e9cf+dirty",
    "digest": "fbdc97b63c060cf96bcdf839e1d9aac49ebe527df45ee4f141bccf8e87df1b51",
    "resolution": "Refreshed digest after PR review fixes; the probed adapter prompt failure and continuation path is unchanged, and post-fix ACP package tests passed.",
    "observed": "The installed OpenCode 2.6.7 probe evidence remains valid using an isolated XDG_DATA_HOME, disposable SQLite lock, and local stand-in OpenAI-compatible provider: one completed shell tool call carried probe-tool-output, the exact storage failure returned a safe opencode_live_session_settled_tools_v1 snapshot, same-session continue carried the tool output, and a subsequent non-storage error published no snapshot. The post-fix ACP package suite including the storage failure tests passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/native-probe.log",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/native-probe.log": "b3c482cd4dd198bac38de76122c3023d6040e4e73c0f73a8df40186f67620637",
      "/home/worker/.cache/kdev-control/runs/opencode-storage-qa/fixup-go-packages.log": "af77f9ea2a335af84bd46b1ea12cb8d3ee70014d116e020a5d6bfe3c3f5e9599"
    },
    "verdict": "pass"
  }
]
```
