---
id: "01-log-prompt-errors"
specification_version: 1
title: "Log prompt errors in ACP debug output"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-001
acceptance_criteria:
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.22
system_design:
  - ../../specs/platform/system-design/provider-error-recovery-cursor.md
---

# Task 01: Log prompt errors in ACP debug output

## Summary

Write a peer-returned `session/prompt` error to the raw ACP debug log, so the
actual reply is available when a prompt fails.

## In scope

- One `prompt_error` raw event, through `shared.LogRawEvent`, for errors accepted
  by `remotePromptRequestError`.

## Out of scope

- Normalized events, ordinary logs, recovery behavior, and other RPC methods.

## Acceptance

- With debug logging on, the raw log has one `prompt_error` with the code,
  message, and data. With it off, nothing is written.
- Raw data appears in no emitted `AgentEvent`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/cursor-prompt-http2-reset/plan.md",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_error_log_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/testmain_test.go"
  ],
  "scenarios": [
    {
      "id": "prompt-error-log",
      "owner": "01-log-prompt-errors",
      "ac": [
        "AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.22"
      ],
      "setup": "Fake ACP agent, debug logging enabled, TestMain's isolated ACP log directory.",
      "action": "Return a -32603 prompt error with a marker in data.",
      "expected": "One prompt_error raw entry contains the marker; no emitted event contains it.",
      "check": "TestPromptErrorDebugLog and TestCursorPrompt* run together with KANDEV_DEBUG_AGENT_MESSAGES=true",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write the named tests first and see them fail.

```bash
(cd apps/backend && KANDEV_DEBUG_AGENT_MESSAGES=true go test -v -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'TestPromptErrorDebugLog' -count=1)
(cd apps/backend && KANDEV_DEBUG_AGENT_MESSAGES=true go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'TestPromptErrorDebugLog|TestCursorPrompt' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'Test.*(CursorPrompt|PromptError)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_error_log_test.go apps/backend/internal/agentctl/server/adapter/transport/acp/testmain_test.go
```

## Files likely touched

- `docs/plans/cursor-prompt-http2-reset/plan.md`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_error_log_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/testmain_test.go`

## Dependencies

None.

## Risks

Debug logs can hold provider details. They are opt-in and already hold raw frames.

## Parallelism

`sequential`

## Inputs

- "Cursor prompt HTTP/2 reset" in the Cursor system design.
- The root cause in [the plan](plan.md).

## Results

TDD red: with debug enabled, `TestPromptErrorDebugLog` failed because the raw
ACP log file did not exist (`task-01-red.log`, SHA-256
`26c7710de2909f3142519c579be84a8aa9cfdfcae2d3e61c4157ddf95c082be7`). After
logging at the RPC-return
boundary, the same test ran and passed; the output confirms it was not skipped.
The debug-disabled run reported the intentional skip. The related prompt suite
and changed-file lint passed.

Review correction: both reported reproductions failed with `no such file or
directory` because the test read its new `t.TempDir` after the ACP logger had
already opened the same session file under TestMain's directory. The test now
reads TestMain's isolated directory and filters by a unique per-run marker.
The combined and repeated selectors passed, as did the full ACP package with
debug logging enabled.

```json
[
  {
    "id": "prompt-error-log",
    "attempt": 1,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "3fef7ef021124f913dcdcc7f68ebfa9b44488e89b71961c214d3c6fd5a5f9579",
    "observed": "With KANDEV_DEBUG_AGENT_MESSAGES=true, one prompt_error raw entry contained the remote code, message and marker data; no AgentEvent contained the marker. The debug-disabled run explicitly skipped. Related prompt regressions and changed-file lint passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-green-focused.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-prompt-regressions.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-lint.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-debug-disabled-skip.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-green-focused.log": "cdb19b1be46043a9cfaf2a0f0b2e380639c3650276c5509855539fe923c80d44",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-prompt-regressions.log": "7d41bf7aa8d3ac67dde5edd4bcd8ef0f488f17580d1d7204e7df484ea94f50a5",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-debug-disabled-skip.log": "c17b2ea39f03ccbdcf840582343420009336e993fbb510761b137d2b36c60f4f"
    },
    "verdict": "pass"
  },
  {
    "id": "prompt-error-log",
    "attempt": 2,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "52dc2f7db3ab1a4e3a39f8a057dc4e570915c942191ba909e5134102cd88a35a",
    "observed": "Both reproduction selectors initially failed because the test read a fresh t.TempDir while acpLogManager retained the session writer under TestMain's directory. After the test-only correction, the verbose debug-enabled test ran and passed, the combined selector and -count=2 passed, the full ACP package passed with debug logging enabled, and related prompt tests and lint passed.",
    "resolution": "acpLogManager reuses an open writer keyed by the session filename, so SetDebugLogDirForTest cannot relocate a writer already opened by other tests. The test now reads TestMain's isolated directory and counts only prompt_error entries carrying a unique per-run marker.",
    "evidence": [
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-repro-combined.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-repro-repeat.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-green-combined.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-green-repeat.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-acp-full-debug.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-debug-focused.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-combined-debug.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-prompt-regressions.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-repro-combined.log": "73db31aa7193b5d448f66869b7904c1d4992016d2a2813363965b6dbb15a75e1",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-repro-repeat.log": "abcc0e435634a6582b4120c414a0aa2b60967cbd0d1aadd52c89b789aa692bed",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-green-combined.log": "27f84d73425ce4c4bc0c3b664337729180e8101de23b72a37c15104c1a3d9a8e",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-green-repeat.log": "d12b600f900052e45c05093db1a16b6ac41e919393cdb31ef8b1cb309cb7b43e",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-acp-full-debug.log": "f92afac7e356a8245db86bbcc1b39da8609d0a91eef2cb559a35a45cd1405a01",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-debug-focused.log": "792dc6835cd0106da20ada09d2e61bbbc5e706c1fdbb2fed0cd4f549451e0297",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-combined-debug.log": "9f661fd2b465e0669257b79bb6dd13d3127f6f2bc5269c74a29a04ba5cd6cf93",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-prompt-regressions.log": "b425e472c83bb8b7a77546d7f1a30ee3f120116478acbc16421b996fa9bbcb1f",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-review-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "prompt-error-log",
    "attempt": 3,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "52dc2f7db3ab1a4e3a39f8a057dc4e570915c942191ba909e5134102cd88a35a",
    "observed": "After all documentation and work-order edits, the verbose debug-enabled test ran and passed, the combined debug selector and related prompt selector passed, and changed-file lint reported 0 issues. The repeated -count=2 test and full ACP package with debug logging enabled also passed.",
    "resolution": "The logger caches an open writer by session filename. Reading TestMain's isolated directory and filtering on a unique per-run marker makes the test independent of earlier ACP tests and repeated test executions.",
    "evidence": [
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-debug-focused.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-combined-debug.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-prompt-regressions.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-lint.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-acp-full-debug.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-green-repeat.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-debug-focused.log": "d2f9c50de57dd3f9c8ed5776dc116a16f010c792c5397067bb057bb4851738b5",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-combined-debug.log": "b315b08c3c4627eed861605991f101ab7396083bd15589e1ad8f87c0adff8811",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-prompt-regressions.log": "b91ae86bcab61001ad4c9cfa1d37c490c4a94068ea11ae1f523bfbd87d749f66",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-01-final-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-acp-full-debug.log": "f92afac7e356a8245db86bbcc1b39da8609d0a91eef2cb559a35a45cd1405a01",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/review-green-repeat.log": "d12b600f900052e45c05093db1a16b6ac41e919393cdb31ef8b1cb309cb7b43e"
    },
    "verdict": "pass"
  }
]
```
