---
id: "02-recover-http2-reset"
specification_version: 1
title: "Recover from the HTTP/2 reset reply"
status: done
wave: 2
depends_on: ["01-log-prompt-errors"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-001
acceptance_criteria:
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-001.10
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-001.11
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.24
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.30
system_design:
  - ../../specs/platform/system-design/provider-error-recovery-cursor.md
---

# Task 02: Recover from the HTTP/2 reset reply

## Summary

Recognize the derived, unconfirmed HTTP/2 CANCEL prompt reply as transport loss
and attach continuation evidence, so existing recovery continues eligible turns.

## In scope

- The user waived the capture on 2026-12-25; the shape remains derived and
  unconfirmed. Exact matching falls back to today's manual recovery if it is
  wrong. The prompt_error entry in the ACP debug log will confirm it on the
  next occurrence.
- Accept the second exact `details` value and project its own fixed diagnostic.

## Out of scope

- Admission rules, routing rules, retry budget, and other `details` values.

## Acceptance

- The exact reply yields one retained `cursor_acp` failure with the fixed reset
  diagnostic and the turn's continuation evidence.
- The `WritableIterable is closed` reply keeps its current diagnostic.
- Near matches, cancellation or deadline text, local errors, and other adapters
  keep manual recovery.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/cursor-prompt-http2-reset/plan.md",
    "docs/specs/platform/system-design/provider-error-recovery-cursor.md",
    "docs/decisions/2026-11-26-cursor-prompt-stream-closed-recovery.md",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error_test.go"
  ],
  "scenarios": [
    {
      "id": "http2-reset-recovery",
      "owner": "02-recover-http2-reset",
      "ac": [
        "AC-PLATFORM-INTERRUPTION-CONTINUATION-001.10",
        "AC-PLATFORM-INTERRUPTION-CONTINUATION-001.11",
        "AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.24",
        "AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.30"
      ],
      "setup": "Fake Cursor ACP agent; one run with output and a completed tool, one with neither.",
      "action": "Reject the prompt with each known reply and each near match.",
      "expected": "Known replies carry their own diagnostic and safe evidence, classified agent_transport_lost; near matches stay generic without evidence. Output is never followed by original-prompt replay.",
      "check": "TestCursorPromptHTTP2Reset* plus the existing CursorPromptStreamClosed, routing and continuation tests",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write the named tests first and see them fail.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'Test.*(CursorPrompt|Retriable|Continuation)' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/routingerr -run 'TestCursor' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'Test.*(Interruption|Continuation|CursorPromptStreamClosed)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error_test.go
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `docs/plans/cursor-prompt-http2-reset/plan.md`
- `docs/specs/platform/system-design/provider-error-recovery-cursor.md`
- `docs/decisions/2026-11-26-cursor-prompt-stream-closed-recovery.md`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error_test.go`

## Dependencies

Task 01.

## Risks

The user waived the capture on 2026-12-25; the shape remains derived and
unconfirmed. Exact matching falls back to today's manual recovery if it is
wrong, and the prompt_error entry in the ACP debug log will confirm it on the
next occurrence. Do not replace exact matching with a substring match.

## Parallelism

`sequential`

## Inputs

- "Cursor prompt HTTP/2 reset" in the Cursor system design.
- The root cause in [the plan](plan.md).

## Results

TDD red: before the matcher change, the work-order ACP command failed because
the reset reply remained generic `Internal error` without continuation
evidence, and the trace test showed raw `data`. The near-match and generic-path
cases passed. Evidence: `task-02-red-confirmed.log`, SHA-256
`2158ca7c0087231e9f02f226a44c832df9e1e25d5903e130c5d719c3e59bc120`.
After adding the exact diagnostic projection, the same work-order command and
the focused tests passed.

Review revalidation: after the requested waiver and scenario wording
corrections, the Task 02 ACP, routing, orchestrator, lint, documentation
validation, and specification lint checks all passed. No production code was
changed for this correction.

```json
[
  {
    "id": "http2-reset-recovery",
    "attempt": 1,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "d5d4416da2708507810e3f35290ddb6e7b0deeca717e53d928ee535b58bb10d2",
    "observed": "The exact reset reply produced one retained cursor_acp failure with the fixed diagnostic, output plus a completed tool safe evidence, and no raw data in the event. No-output evidence was safely empty. Near matches, local errors, and non-Cursor replies stayed generic without continuation evidence. Both known replies were redacted from traces; the reset diagnostic classified as high-confidence agent_transport_lost. Existing stream-closed diagnostic, routing and continuation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-green-acp.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-green-focused.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-routingerr.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-orchestrator.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-green-acp.log": "f407d7103252eccc6b0fa14425df45985ce3428b654ccb3ef634b0083472d0c4",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-green-focused.log": "4e95f8ed2f2e35adcac4da5d5f1fdfc590e2bd0d10ed166e891195461f71346f",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-routingerr.log": "7cf4bf4447d0eeafaa9fc432ef01137076d3aab6a95321c44b8eccdd7a891069",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-orchestrator.log": "568d55d941577df65f7e1fc7f73d11fde2685e8a3941ffee3f421a0362510132",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "http2-reset-recovery",
    "attempt": 2,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "fef54f86d1e131339f28ca7fc9b8be6b017f90e6902feb079119b6841d4b2948",
    "observed": "After the requested scope, dependency, and scenario wording corrections, the Task 02 ACP selector, Cursor routing tests, orchestration tests, changed-file lint, list-docs validation, and specification lint all passed.",
    "resolution": "The input digest was refreshed for the user-requested documentation corrections; production code remained unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-acp.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-routingerr.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-orchestrator.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-lint.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-acp.log": "9dd65692d8399d9776dc99f1cc5bba6cf06985da1b5fec6c797d2cbce2b91b3e",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-routingerr.log": "431a7af608c3e92f9be2476a9924815e357ce6c7f59d656ca34d135d0567b5ce",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-orchestrator.log": "b2f75bbe68a071d504b7ea44eb635f931b9eaa4a9b5d933df03ed59f2e5d0bba",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-review-docs.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  },
  {
    "id": "http2-reset-recovery",
    "attempt": 3,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "fef54f86d1e131339f28ca7fc9b8be6b017f90e6902feb079119b6841d4b2948",
    "observed": "After all documentation and work-order edits, the ACP selector, Cursor routing tests, orchestration tests, changed-file lint, docs validation, and spec lint passed.",
    "resolution": "This final pass revalidates the documented Task 02 checks against the finalized package records; production code was unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-acp.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-routingerr.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-orchestrator.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-lint.log",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-acp.log": "a56a5512caf023b6985337e0b43435664ed975cb005f7ab943c78489e5310ad1",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-routingerr.log": "033ab848f8e49f4c7d2ba0255f07c48fc3f5ddcb79f2f8ec12a04f17c9b0251b",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-orchestrator.log": "8af915f2e2b363b37a362acc21bbca33f5208a7e0b8b8bf41ad3247b03f55e15",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/cursor-prompt-http2-reset/task-02-final-docs.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  }
]
```
