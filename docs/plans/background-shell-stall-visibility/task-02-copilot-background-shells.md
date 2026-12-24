---
id: "02-copilot-background-shells"
specification_version: 1
title: "Show Copilot background shells"
status: done
wave: 1
depends_on: []
finishes_after: ["01-rearm-stall-notice"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-STALL-RECOVERY-001
  - REQ-AGENTS-COPILOT-BACKGROUND-SHELLS-001
acceptance_criteria:
  - AC-AGENTS-AGENT-STALL-RECOVERY-001.3
  - AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1
  - AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2
  - AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.3
  - AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.4
system_design:
  - ../../specs/agents/system-design/copilot-background-shells.md
  - ../../specs/agents/system-design/agent-stall-recovery.md
---

# Task 02: Show Copilot background shells

## Summary

Track shells that Copilot leaves running, settle them from later Copilot results,
and name a background command in the stall notice.

## In scope

- Copilot launch and settlement recognition with a sanitized captured fixture.
- Notice copy when a tracked shell runs and no top-level tool is active.
- A mock Copilot fixture and one desktop and phone journey.
- The public description of a quiet agent turn.

## Out of scope

- Per-shell Stop, streamed output, and `detach: true` shells.
- Other provider recognizers.

## Acceptance

- One Copilot shell appears as running and settles once, with the correct outcome.
- Malformed, conflicting, and imitated status lines change nothing.
- The turn stays running until Copilot returns the prompt.

## ASCII UI preview

See Views A and B in the [plan](plan.md#ascii-ui-preview)
(AC-AGENTS-AGENT-STALL-RECOVERY-001.3, AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1).

```text
Still waiting on a background command.   [Cancel turn]
( Background 1 )
```

## Scenarios

```json
{"version": 1, "inputs": ["docs/public/agents-and-profiles.md", "apps/backend/internal/orchestrator/session_completed_relocation_integration_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_shell.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_background_shell_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/copilot-background-shell.jsonl", "apps/backend/internal/orchestrator/turn_activity.go", "apps/backend/internal/orchestrator/event_handlers_stall.go", "apps/backend/internal/orchestrator/event_handlers_stall_test.go", "apps/backend/cmd/mock-agent/main.go", "apps/backend/cmd/mock-agent/copilot_background_shell_fixture.go", "apps/web/e2e/helpers/copilot-background-shell.ts", "apps/web/e2e/tests/session/copilot-background-shell.spec.ts", "apps/web/e2e/tests/session/mobile-copilot-background-shell.spec.ts"], "scenarios": [{"id": "shell-lifecycle", "ac": ["AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1", "AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2"], "owner": "02-copilot-background-shells", "setup": "captured Copilot frames with two shells", "action": "complete one shell and stop the other", "expected": "each launch settles once with its own outcome", "check": "TestCopilotBackgroundShellLifecycle", "surfaces": []}, {"id": "shell-invalid", "ac": ["AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.3"], "owner": "02-copilot-background-shells", "setup": "malformed, mismatched and imitated results", "action": "normalize each result", "expected": "no workload is created or settled", "check": "TestCopilotBackgroundShellRejectsInvalidEvidence", "surfaces": []}, {"id": "notice-copy", "ac": ["AC-AGENTS-AGENT-STALL-RECOVERY-001.3"], "owner": "02-copilot-background-shells", "setup": "silent prompt with a tracked shell", "action": "handle the stall with and without an active tool", "expected": "tool title wins; otherwise background-command copy", "check": "TestHandleAgentStalled_NamesBackgroundCommand", "surfaces": []}, {"id": "open-prompt", "ac": ["AC-AGENTS-AGENT-STALL-RECOVERY-001.3", "AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1", "AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2", "AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.4"], "owner": "02-copilot-background-shells", "setup": "mock Copilot posts a final message and holds the prompt for one shell", "action": "wait, reload, then finish the shell", "expected": "notice and Background 1 appear, then both clear and the same turn completes", "check": "managed Playwright", "surfaces": ["desktop", "phone"]}]}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -run 'Copilot|BackgroundLaunch|BackgroundShell' ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent)
(cd apps/backend && go test -trimpath -run 'AgentStalled|StallNotice|BackgroundWork' ./internal/orchestrator)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium tests/session/copilot-background-shell.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-copilot-background-shell.spec.ts)
```

## Files likely touched

- The adapter, orchestrator, mock-agent, and E2E files listed in Scenarios.

## Dependencies

Finishes after Task 01, so the integrated journey shows the notice after earlier
activity in the same prompt. Coding can start independently.

## Risks

- Verified shells also affect idle suspension and the parked projection. Run the
  existing background-work tests with the new recognizer.
- Remove commands, paths, account names, and output from the captured fixture.

## Parallelism

`sequential`

## Inputs

- [Copilot background shells](../../specs/agents/system-design/copilot-background-shells.md).
- `dialect_claude_terminal.go` and existing mock Copilot fixtures.

## Results

Before the change the adapter found no launch and the notice used generic copy.
After it, the full ACP adapter package and the mock-agent Copilot tests passed.
Changed-file Go lint and the web type check passed.

A temporary replay of local Copilot captures left only shell `394` open for the
incident session. The replay test was removed.

Eleven relocation, recovery-preflight and session-open tests failed on macOS, also
on the base commit, because their temp directory sat behind the `/var` symlink.
The fixture now resolves it, and the full orchestrator package passes.

```json
[{"id": "shell-lifecycle", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "One launch and one settlement per shell: failed with exit 3, and interrupted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt": "027641b0c645e19f445df44ba02edcb921db3e1ed0ec1ce706ff3996ae77066f"}}, {"id": "shell-invalid", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "No launch or settlement from invalid evidence; valid evidence still settles", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt": "027641b0c645e19f445df44ba02edcb921db3e1ed0ec1ce706ff3996ae77066f"}}, {"id": "notice-copy", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "Tool title wins; a shell of this execution selects background-command copy", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/orchestrator.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/orchestrator.txt": "c25e72551e79c5b849c9bc934d65f344171daf955490eb4805a2b579a423ef56"}}, {"id": "open-prompt", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "Notice and Background 1 survive reload, then clear; one turn completes", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium.txt": "927d4d2e217cb36ccf0a900d36693083640a096186f4bc5fd9fad081ecb20674", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome.txt": "6c8175d6ada25aade14a88418996b079120bbd2d3dc2cf6f5be3dce2dd16870f", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium/copilot-background-shell--desktop-copilot-background-shell.png": "e2885eb26fef9dee67fcba446ae94286779a3ea7d3b3c5eedf70f45b054a9d89", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png": "afb0b322ba09120aaa490510161981afc8470bf74813fc32fe4e3acc39399b28"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium/copilot-background-shell--desktop-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}}, {"id": "shell-lifecycle", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "One launch and one settlement per shell: failed with exit 3, and interrupted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt": "9f63da312e7e637e8ee8a4016abdaf7db95c7f3bd491b81c76a2bc6eace8aaa4"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "shell-invalid", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "No launch or settlement from invalid evidence; valid evidence still settles", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt": "9f63da312e7e637e8ee8a4016abdaf7db95c7f3bd491b81c76a2bc6eace8aaa4"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "notice-copy", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "Tool title wins; a shell of this execution selects background-command copy", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/orchestrator.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/orchestrator.txt": "e5f713ce078b23cd9fc6fed9ec85f489b7cd3e54b1740f984dfeff45f107f41f"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "open-prompt", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "Notice and Background 1 survive reload, then clear; one turn completes", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/chromium.txt": "4835d7c9a211bcb1a008b83454dc2f772a4e7df9f7bb98f8cc2441abe3e1c7fc", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/mobile-chrome.txt": "0cccadb9fe1ed13bc23001e55111c0b3600f9bca7374cfc47c74635dd8afe065", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--desktop-copilot-background-shell.png": "bbd2b38cb85679383868b049ed865075f9d79cfa3f19057d1f48183df2a91154", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--phone-copilot-background-shell.png": "dd226f679bb18dc49056025d078b578d8d290d2bfb7c23f0259d47f70afca795"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--desktop-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--phone-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}]
```
