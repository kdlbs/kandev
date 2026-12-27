---
id: "01-session-logs"
specification_version: 1
title: "Log v2 session updates and events"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-003
acceptance_criteria:
  - AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.1
  - AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.2
system_design:
  - ../../specs/platform/system-design/acp-debug-log-retention.md
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Log v2 session updates and events

## Summary

Reproduce the missing files with newWireFixture and an isolated debug process.
Connect the decoded notification and ordered event paths to the shared logger.

## In scope

Use TestMain to redirect the registry before fixtures run and fail closed on
temporary directory errors. Test both startup modes in separate processes.
Document the v2 capture boundary in ACP-PROTOCOL.md.

## Out of scope

No full RPC capture, workload inference, status changes, UI or new flags.

## Acceptance

- Record each arrival once and preserve each projected session event in order.
- Prevent disabled capture and preserve delivery through storage failure.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/debug_test.go","apps/backend/internal/agentctl/server/adapter/transport/shared/debug.go","apps/backend/internal/agentctl/server/adapter/transport/shared/acplog.go","apps/backend/internal/agentctl/ACP-PROTOCOL.md"],"scenarios":[{"id":"capture","owner":"01-session-logs","ac":["AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.1"],"setup":"Enable debug in isolated v2 fixture","action":"Send replay, staged live message and state_update with background metadata, then flush","expected":"Each notification occurs once under its source and normalized session records match delivered order, with no setup records","check":"TestV2SessionDebugLogging capture compares decoded JSONL and channel events","surfaces":[]},{"id":"isolation","owner":"01-session-logs","ac":["AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.2"],"setup":"Fresh disabled process and separate enabled process with regular file blocking log directory","action":"Send the same updates, restore storage and start another session","expected":"Disabled disk and tail stay empty, delivery matches in both modes and recovered session writes logs","check":"TestV2SessionDebugLogging isolation compares events, directory and ACPRingTail","surfaces":[]}]}
```

## Verification

Record the initial capture failure and passing subtest names. For capture,
include an update with no projected event and distinct session IDs to expose
misattribution. Compare parsed records after FlushACPLogs. For isolation,
verify delivery even on open failure and check recovery with a fresh ID.
Keep evidence to synthetic IDs and assertions. No rendered surfaces.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/agentctl/server/adapter/transport/acpv2 -run '^TestV2SessionDebugLogging$')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/{acp,acpv2,shared})
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acpv2/{adapter,updates,debug_test}.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go
- apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go
- apps/backend/internal/agentctl/server/adapter/transport/acpv2/debug_test.go
- apps/backend/internal/agentctl/ACP-PROTOCOL.md

## Dependencies

None.

## Risks

The flag is read at process initialization. Changing it inside a running test
can produce a false pass. Never use real session payloads in fixtures.

## Parallelism

Sequential.

## Inputs

Use the platform design's ACP v2 diagnostics section and the existing
TestWireResumeFencesReplayAndPreservesIdentity fixture.

## Results

```json
[
  {
    "id": "capture",
    "attempt": 1,
    "revision": "42482de03194 with debug_test.go before production logging hooks",
    "digest": "Historical pre-implementation run",
    "observed": "TestV2SessionDebugLogging/capture failed because the isolated log directory contained no raw or normalized files. TestV2SessionDebugLogging/isolation/storage_failure also failed before writing recovered-session records.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/red.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/red.log": "bf47525d59843d29997cf569fd5e8808a999a351be2602e23ecf124335972fea"
    }
  },
  {
    "id": "capture",
    "attempt": 2,
    "revision": "42482de03194 with uncommitted ACP v2 debug-logging changes",
    "digest": "6ed0fa210437511c74185c38440fabf0b281b6d5a2da371069d00c434bf8de1a",
    "observed": "TestV2SessionDebugLogging/capture passed: the fresh enabled process recorded each replay, staged live, background, future and other-session notification once under its source session and wrote normalized records matching delivered channel events in order without sessionless setup records. Passing subtests were capture, isolation/disabled and isolation/storage_failure; transport, lint and documentation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/focused.log",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/transport-tests.log",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/focused.log": "f20d76ef81620caf6e7738f69a9cad933fcea16380cd7afdffdbf3a21ad1732b",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/transport-tests.log": "30f9267b9bc72cac967ee3412e22644f755ec4510372efc18c1617e9409b11c5",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Guard raw notification serialization with ACPDebugEnabled at handleUpdate entry and log ordered projected events with nonempty SessionID before emit."
  },
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "42482de03194 with debug_test.go before production logging hooks",
    "digest": "Historical pre-implementation run",
    "observed": "TestV2SessionDebugLogging/isolation/disabled passed because debug logging was off, while isolation/storage_failure failed because no recovered-session record entered the ring buffer.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/red.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/red.log": "bf47525d59843d29997cf569fd5e8808a999a351be2602e23ecf124335972fea"
    }
  },
  {
    "id": "isolation",
    "attempt": 2,
    "revision": "42482de03194 with uncommitted ACP v2 debug-logging changes",
    "digest": "6ed0fa210437511c74185c38440fabf0b281b6d5a2da371069d00c434bf8de1a",
    "observed": "TestV2SessionDebugLogging/isolation/disabled and TestV2SessionDebugLogging/isolation/storage_failure passed: the disabled process left disk and ring empty and matched the blocked-storage enabled process event delivery; after restoring the blocked directory path, a fresh recovered session wrote raw and normalized logs.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/focused.log",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/transport-tests.log",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/focused.log": "f20d76ef81620caf6e7738f69a9cad933fcea16380cd7afdffdbf3a21ad1732b",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/transport-tests.log": "30f9267b9bc72cac967ee3412e22644f755ec4510372efc18c1617e9409b11c5",
      "~/.cache/kdev-control/runs/acp-v2-debug-logging/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Keep capture disabled without touching disk or ring, and route failure recovery through the existing writer registry with fresh-session logging once storage is available."
  }
]
```
