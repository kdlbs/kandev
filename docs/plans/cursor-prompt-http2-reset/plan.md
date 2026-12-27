---
created: 2026-12-25
status: done
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-001
system_design:
  - ../../specs/platform/system-design/provider-error-recovery-cursor.md
legacy_specs: []
---

# Implementation Plan: Recover after a Cursor prompt HTTP/2 reset

## Overview

Cursor can reject `session/prompt` with `-32603 Internal error` when its
upstream HTTP/2 stream resets. Record that reply in ACP debug logs first, then
route the derived reply shape to existing recovery under the user-approved
capture waiver.

## Root cause

On 2026-12-25 at 12:52:20Z, Cursor logged
`ConnectError: [canceled] http/2 stream closed with error code CANCEL (0x8)`
while handling a completed background task. It logged `retries_disabled` and
rejected the open prompt. The same reset at 12:29:46Z, during the user-message
request, arrived as a `RetriableError` message chunk instead.

`cursorPromptStreamClosedData` accepts only `WritableIterable is closed`, so
the reply fell through to `retainedACPApplicationError`. That path classifies on
`Internal error` alone and attaches no continuation evidence. The orchestrator
then refused automatic recovery. Raw ACP logs record only session
notifications, so the reply was not captured.

## Scope

### In scope

- Debug logging of peer-returned prompt errors.
- Exact recognition of the HTTP/2 CANCEL reply for `cursor-acp`.

### Out of scope

- Other `details` values, generic `RequestError.Data` classification, admission
  rules, retry budget, UI, and Cursor's own retry setting.

## Technical approach

Follow "Cursor prompt HTTP/2 reset" in the Cursor design. Reuse
`sendCursorTransportFailure`, the existing reset constant, and its routing rule.

| Turn state at the reset | Expected recovery |
| --- | --- |
| Output or eligible foreground tools | Automatic hidden `continue` in the same conversation |
| Proven no output and no tools | Original prompt replay within the existing budget |
| Observed background work, subagent, failed tool, or unresolved permission | Manual |

## E2E tests

None added. Existing `provider-interruption-continuation.spec.ts` and its mobile
counterpart cover the unchanged recovery UI. Adapter tests own the new envelope.

## Work orders

- [x] [Task 01: Log prompt errors in ACP debug output](task-01-log-prompt-errors.md)
- [x] [Task 02: Recover from the HTTP/2 reset reply](task-02-recover-http2-reset.md)

## Verification results

- Task 01 review correction: both reproduction selectors initially failed
  because the test read a fresh `t.TempDir` after the ACP logger had opened the
  session writer under TestMain's isolated directory. The test now reads that
  directory and filters by a unique per-run marker. The verbose debug-enabled
  test ran (not skipped). The combined debug selector
  `TestPromptErrorDebugLog|TestCursorPrompt`, the repeated `-count=2` run,
  related prompt tests, and changed-file lint passed; the full ACP package
  passed with `KANDEV_DEBUG_AGENT_MESSAGES=true`.
- Task 02 revalidation after the waiver and scenario corrections: ACP
  `Test.*(CursorPrompt|Retriable|Continuation)`, Cursor routing, orchestration,
  and changed-file lint passed. Documentation validation and spec lint passed.
- `make -C apps/backend build-agentctl` passed.
- `gofmt -l` on all changed Go files reported no paths.
- `python3 scripts/list-docs.py validate` passed: 522 decisions and 2443
  specifications validated.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed with no output.

## Risks

- The user waived the capture on 2026-12-25; the shape remains derived and
  unconfirmed. Exact matching falls back to today's manual recovery if it is
  wrong. The prompt_error entry in the ACP debug log will confirm it on the
  next occurrence.
- Cursor can change the text. Exact matching then falls back to manual recovery.
- Continuation can cost one extra model request if Cursor had already finished.
