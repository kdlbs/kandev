---
id: "01-late-replies"
specification_version: 1
title: "Discard late replies"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001
acceptance_criteria:
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.2
system_design:
  - ../../specs/platform/system-design/agent-stream-continuity.md
---

# Task 01: Discard late replies

## Summary

A reply whose request has ended must not reach the agent event handler. This removes the likely trigger of the incident and names the event type when an event is rejected.

## In scope

- Classify reply frames in `readUpdatesStream` before event decoding.
- Add the event type to the missing-identity error.

## Out of scope

- Reconnection, and request timeouts.

## Acceptance

- A late `response` or correlated `error` is discarded and the stream delivers the next event.
- An agent `error` event without an `id` still reaches the handler.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/client_stream.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_late_reply_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_stream_legacy_test.go"
  ],
  "scenarios": [
    {
      "id": "late-reply-discarded",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.2"
      ],
      "setup": "Connect a test WebSocket server and end a request by deadline.",
      "action": "Send its response, then a correlated error for a second ended request, then a normal agent event.",
      "expected": "The handler receives only the normal event and the stream stays connected.",
      "check": "TestStreamUpdatesDiscardsLateReplies fails before the change because the handler receives type response.",
      "owner": "01-late-replies",
      "surfaces": []
    },
    {
      "id": "agent-error-kept",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.2"
      ],
      "setup": "Connect a test WebSocket server.",
      "action": "Send an agent error event without an id.",
      "expected": "The handler receives the error event.",
      "check": "TestStreamUpdatesKeepsAgentErrorEvents.",
      "owner": "01-late-replies",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/agentctl -run 'StreamUpdates|PendingRequest' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'DurableAgentEventIdentity' -count=1)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

None.

## Risks

- Type `error` is shared by replies and agent events. Use the `id`, not the type alone.

## Parallelism

`sequential`

## Inputs

- [Late replies](../../specs/platform/system-design/agent-stream-continuity.md#late-replies)
- `apps/backend/internal/agent/runtime/agentctl/agent.go`: `readUpdatesStream`, the fallthrough after `resolvePendingRequest`.
- `apps/backend/internal/agent/runtime/agentctl/client_stream.go`: `sendStreamRequest`, `resolvePendingRequest`.
- `apps/backend/internal/agent/runtime/agentctl/agent_mcp_stream_test.go`: WebSocket test server pattern.
- `apps/backend/internal/agent/runtime/lifecycle/streams_events.go`: `durableAgentEventIdentity`.

## Results

```json
[
  {
    "id": "late-reply-discarded",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "ae8e359631d29b59bbc56aa3d5ffbf954fe8dd712fe5f24415e8a35aa74ae57b",
    "observed": "Before the change TestStreamUpdatesDiscardsLateReplies failed because the handler received the late response as an agent event of type response. TestDurableAgentEventIdentityNamesEventTypeWithoutContent also failed because the missing-identity error did not name the event type.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-red.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-red.log": "9f86a64016c7169d3782a152356d042763e3ac5d7cc7ebaa64b4365f8563f2c0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-red.log": "4c5b11774ef382114c602935e1f450559eb570e602c10e132b5a0d652d5a66b0"
    },
    "verdict": "fail"
  },
  {
    "id": "late-reply-discarded",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "b2b3566026b7ad464351507d8e4afc6c274cf11da808ab6401c851c1bccf8992",
    "resolution": "Reply frames are classified before event decoding: response frames and errors carrying a request ID resolve a matching pending request or are discarded as late replies with a debug log containing only type, id and action. Errors without an id still reach agent-event decoding. The missing-identity error now names the event type and not the event content.",
    "observed": "Verification passed: agentctl race tests for StreamUpdates|PendingRequest covered late response and correlated error discard, agent error events without id, MCP request dispatch with an id, and debug logs containing only type, id and action without payload; the lifecycle DurableAgentEventIdentity test passed; changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-pass.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/go-lint.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/diff-check.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass.log": "5004aa24dd6711af1c2b93b89f83f5ff6886e82afc40c64a36f7a9eb1c70eac8",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-pass.log": "1636a2dde4d159da3ae0d373326490d07ba3b69ac5e26db0580ff7747e4cf341",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/diff-check.log": "ac41b4acfeb31c5fcf10ce4f2bf40fbc5fde7b563d6d6f236ec8667b1494c463"
    },
    "verdict": "pass"
  },
  {
    "id": "agent-error-kept",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "b2b3566026b7ad464351507d8e4afc6c274cf11da808ab6401c851c1bccf8992",
    "observed": "TestStreamUpdatesKeepsAgentErrorEvents passed: an agent error event without a top-level id reached the handler and the stream stayed connected.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass.log": "5004aa24dd6711af1c2b93b89f83f5ff6886e82afc40c64a36f7a9eb1c70eac8"
    },
    "verdict": "pass"
  },
  {
    "id": "late-reply-discarded",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "866377d573ccd45ac9a192048f0c6341810eaff6b06a3d56d6b2ddcc76d04cbb",
    "resolution": "Re-ran the Task 01 fixes on the final code after Task 03 added the read-only agentctl pending-dial state helper; late reply discard and agent-error delivery behavior are unchanged.",
    "observed": "Verification passed on the final code: agentctl race tests covered late response and correlated error discard, agent error events without an id, MCP request dispatch with an id, and debug logs containing only type, id and action without payload; the lifecycle DurableAgentEventIdentity test passed; changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-final.log": "713131aa6ba358cd5aee83967262039134b764513b5d1e92828a3d881adde109",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-pass-final.log": "73e3061391c92e405fea41f709a638d03f61147c5931947081a2318b7b509ea4",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/diff-check-final.log": "ac41b4acfeb31c5fcf10ce4f2bf40fbc5fde7b563d6d6f236ec8667b1494c463"
    },
    "verdict": "pass"
  },
  {
    "id": "agent-error-kept",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "866377d573ccd45ac9a192048f0c6341810eaff6b06a3d56d6b2ddcc76d04cbb",
    "resolution": "Re-ran the Task 01 verification on the final code; the agent error event path is unchanged.",
    "observed": "TestStreamUpdatesKeepsAgentErrorEvents passed on the final code: an agent error event without a top-level id reached the handler and the stream stayed connected.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-final.log": "713131aa6ba358cd5aee83967262039134b764513b5d1e92828a3d881adde109"
    },
    "verdict": "pass"
  },
  {
    "id": "late-reply-discarded",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "fa3b5e7ae8687f93a42da2f0e8f009177733ab604abc395629fe7bc80f7e6a3a",
    "resolution": "Reran this scenario on the final code after Task 04 added event-time fields and updated shared stream lifecycle inputs; behavior is unchanged.",
    "observed": "Verification passed on the final code: the agentctl race tests covered late reply discard and agent error events without a request id; the lifecycle identity test passed; changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-task04-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-pass-task04-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-task04-final.log": "05316cd42ce40511daa04684713dd3990f56fb765423f6dd31f3314ddfee021b",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/lifecycle-pass-task04-final.log": "1636a2dde4d159da3ae0d373326490d07ba3b69ac5e26db0580ff7747e4cf341",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log": "8c83a0dcfebc4bf532bca09474cc581378ddfd5f8589b4f2abf8dcc91ec9e6e7"
    },
    "verdict": "pass"
  },
  {
    "id": "agent-error-kept",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "fa3b5e7ae8687f93a42da2f0e8f009177733ab604abc395629fe7bc80f7e6a3a",
    "resolution": "Reran this scenario on the final code after Task 04 added event-time fields and updated shared stream lifecycle inputs; behavior is unchanged.",
    "observed": "TestStreamUpdatesKeepsAgentErrorEvents passed on the final code: an agent error event without a top-level id reached the handler and the stream stayed connected.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-task04-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task01/agentctl-pass-task04-final.log": "05316cd42ce40511daa04684713dd3990f56fb765423f6dd31f3314ddfee021b"
    },
    "verdict": "pass"
  },
  {
    "id": "late-reply-discarded",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "5785ee5cd16152cf8431dae4e4d5c0bd05ff866ec3f8198ca5996ed16e50f55b",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "agent-error-kept",
    "attempt": 4,
    "revision": "b4cc3b5946+dirty",
    "digest": "5785ee5cd16152cf8431dae4e4d5c0bd05ff866ec3f8198ca5996ed16e50f55b",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  }
]
```
