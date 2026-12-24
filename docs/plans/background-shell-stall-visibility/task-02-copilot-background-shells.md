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

- One Copilot shell appears as running and settles once, retaining its reported
  exit code on the original chat card and in background-work history.
- Malformed, conflicting, and imitated status lines change nothing.
- The turn stays running until Copilot returns the prompt.

## ASCII UI preview

See Views A, B and C in the [plan](plan.md#ascii-ui-preview)
(AC-AGENTS-AGENT-STALL-RECOVERY-001.3, AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1).

```text
Still waiting on a background command.   [Cancel turn]
( Background 1 )

After shell failure:  Exit code 3
```

## Scenarios

```json
{"version":1,"inputs":["docs/public/agents-and-profiles.md","apps/backend/internal/orchestrator/session_completed_relocation_integration_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_shell.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go","apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go","apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_background_shell_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/copilot-background-shell.jsonl","apps/backend/internal/orchestrator/turn_activity.go","apps/backend/internal/orchestrator/event_handlers_stall.go","apps/backend/internal/orchestrator/event_handlers_stall_test.go","apps/backend/cmd/mock-agent/main.go","apps/backend/cmd/mock-agent/copilot_background_shell_fixture.go","apps/web/e2e/helpers/copilot-background-shell.ts","apps/web/e2e/tests/session/copilot-background-shell.spec.ts","apps/web/e2e/tests/session/mobile-copilot-background-shell.spec.ts"],"scenarios":[{"id":"shell-lifecycle","ac":["AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1","AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2"],"owner":"02-copilot-background-shells","setup":"captured Copilot frames with two shells","action":"complete one shell and stop the other","expected":"The reported exit code appears on the original shell card and in background-work history; each shell settles once.","check":"TestCopilotBackgroundShellLifecycle","surfaces":[]},{"id":"shell-invalid","ac":["AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.3"],"owner":"02-copilot-background-shells","setup":"malformed, mismatched and imitated results","action":"normalize each result","expected":"no workload is created or settled","check":"TestCopilotBackgroundShellRejectsInvalidEvidence","surfaces":[]},{"id":"notice-copy","ac":["AC-AGENTS-AGENT-STALL-RECOVERY-001.3"],"owner":"02-copilot-background-shells","setup":"silent prompt with a tracked shell","action":"handle the stall with and without an active tool","expected":"tool title wins; otherwise background-command copy","check":"TestHandleAgentStalled_NamesBackgroundCommand","surfaces":[]},{"id":"open-prompt","ac":["AC-AGENTS-AGENT-STALL-RECOVERY-001.3","AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1","AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2","AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.4"],"owner":"02-copilot-background-shells","setup":"mock Copilot posts a final message and holds the prompt for one shell","action":"wait, reload, then finish the shell","expected":"Notice and Background 1 appear; after shell failure its exit code appears on the original card and workload record, and the same turn completes.","check":"managed Playwright","surfaces":["desktop","phone"]}]}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -count=1 -trimpath -run 'Copilot|BackgroundLaunch|BackgroundShell' ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent)
(cd apps/backend && go test -count=1 -trimpath -run 'AgentStalled|StallNotice|BackgroundWork' ./internal/orchestrator)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/session/copilot-background-shell.spec.ts tests/session/stall-notice-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/session/mobile-copilot-background-shell.spec.ts tests/session/mobile-stall-notice-recovery.spec.ts)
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


PR review fix: the terminal exit code is now copied onto the original normalized shell payload, so the existing chat card displays it. The adapter regression and desktop/phone journeys verify exit code 3 in both the chat card and persisted shell record.

```json
[{"id": "shell-lifecycle", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "One launch and one settlement per shell: failed with exit 3, and interrupted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt": "027641b0c645e19f445df44ba02edcb921db3e1ed0ec1ce706ff3996ae77066f"}}, {"id": "shell-invalid", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "No launch or settlement from invalid evidence; valid evidence still settles", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/acp.txt": "027641b0c645e19f445df44ba02edcb921db3e1ed0ec1ce706ff3996ae77066f"}}, {"id": "notice-copy", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "Tool title wins; a shell of this execution selects background-command copy", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/orchestrator.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/orchestrator.txt": "c25e72551e79c5b849c9bc934d65f344171daf955490eb4805a2b579a423ef56"}}, {"id": "open-prompt", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "0644ab68185acb28bc4231bd67a598349e6a863e32169a2fab94b706c31007b9", "observed": "Notice and Background 1 survive reload, then clear; one turn completes", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium.txt": "927d4d2e217cb36ccf0a900d36693083640a096186f4bc5fd9fad081ecb20674", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome.txt": "6c8175d6ada25aade14a88418996b079120bbd2d3dc2cf6f5be3dce2dd16870f", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium/copilot-background-shell--desktop-copilot-background-shell.png": "e2885eb26fef9dee67fcba446ae94286779a3ea7d3b3c5eedf70f45b054a9d89", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png": "afb0b322ba09120aaa490510161981afc8470bf74813fc32fe4e3acc39399b28"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium/copilot-background-shell--desktop-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}}, {"id": "shell-lifecycle", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "One launch and one settlement per shell: failed with exit 3, and interrupted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt": "9f63da312e7e637e8ee8a4016abdaf7db95c7f3bd491b81c76a2bc6eace8aaa4"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "shell-invalid", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "No launch or settlement from invalid evidence; valid evidence still settles", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/acp.txt": "9f63da312e7e637e8ee8a4016abdaf7db95c7f3bd491b81c76a2bc6eace8aaa4"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "notice-copy", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "Tool title wins; a shell of this execution selects background-command copy", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/orchestrator.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/orchestrator.txt": "e5f713ce078b23cd9fc6fed9ec85f489b7cd3e54b1740f984dfeff45f107f41f"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "open-prompt", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "685b1154f055015aa364f634f273ca251f1696dfc6a94ebe75a791d217136d7d", "observed": "Notice and Background 1 survive reload, then clear; one turn completes", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/chromium.txt": "4835d7c9a211bcb1a008b83454dc2f772a4e7df9f7bb98f8cc2441abe3e1c7fc", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/mobile-chrome.txt": "0cccadb9fe1ed13bc23001e55111c0b3600f9bca7374cfc47c74635dd8afe065", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--desktop-copilot-background-shell.png": "bbd2b38cb85679383868b049ed865075f9d79cfa3f19057d1f48183df2a91154", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--phone-copilot-background-shell.png": "dd226f679bb18dc49056025d078b578d8d290d2bfb7c23f0259d47f70afca795"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--desktop-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/copilot-background-shell--phone-copilot-background-shell.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "open-prompt", "attempt": 3, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "4013b13049395d1e7e2b60687bb97b788b9d2ab836a7155dde17efa4d4147a69", "observed": "The notice and Background count survive reload; failure shows Exit code 3 on the original card, then the turn settles", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/mobile-chrome.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/chromium/copilot-background-shell--desktop-copilot-background-shell.png", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png"], "verdict": "pass", "resolution": "Reverified after the PR review fix; this scenario was rerun on the updated package.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/chromium.txt": "3d2928a70ea924b993220fbe4f390f2c4d83906399b6d70ec2fd0429bb633c42", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/mobile-chrome.txt": "491c4e38480919fa72ef0cc18249b8644294417a46159270686a6b9d709829e6", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/chromium/copilot-background-shell--desktop-copilot-background-shell.png": "dcc16eb5f2b7643985fe653a8e464bedbf860dd1b18183cbb6aff5aef261d6e9", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png": "ade2d6189edbb69b67f17a0f0d94d7ce726cd21cacba5b220c2aaf5aa83a559f", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--desktop-repeated-silence.png": "c93ba53942f5e8c8261a52899b2afc64808e4238869719f264e748ed1c6fb9fa", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--phone-repeated-silence.png": "92467a2b69c9c128994a121bc220c9228a3e2f6aedd255e87eda0e385b6238f1"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--desktop-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "The repeated notice stays in the existing inline recovery row.", "visual_verdict": "pass", "visual": "Copy and Cancel turn are visible without clipping."}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--phone-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "The repeated notice keeps Cancel turn reachable inline.", "visual_verdict": "pass", "visual": "Copy and the 44px cancellation target fit the phone chat."}}}, {"id": "shell-lifecycle", "attempt": 3, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "4013b13049395d1e7e2b60687bb97b788b9d2ab836a7155dde17efa4d4147a69", "observed": "Exit code 3 appears in the original normalized shell payload and background-work history; stopped shell remains interrupted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/acp.txt"], "verdict": "pass", "resolution": "Rerun after the review fix and documentation/plan updates.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/acp.txt": "b1dd29384efef94a2c425bea7f8babd8cd6d37d1de3ca1eb5808375acedb89a1"}}, {"id": "shell-invalid", "attempt": 3, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "4013b13049395d1e7e2b60687bb97b788b9d2ab836a7155dde17efa4d4147a69", "observed": "Invalid launch and completion evidence is rejected; valid shell completion still settles once", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/acp.txt"], "verdict": "pass", "resolution": "Rerun after the review fix and documentation/plan updates.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/acp.txt": "b1dd29384efef94a2c425bea7f8babd8cd6d37d1de3ca1eb5808375acedb89a1"}}, {"id": "notice-copy", "attempt": 3, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "4013b13049395d1e7e2b60687bb97b788b9d2ab836a7155dde17efa4d4147a69", "observed": "Background-command notice remains scoped to the current execution; tool title has precedence", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/orchestrator.txt"], "verdict": "pass", "resolution": "Rerun after the review fix and documentation/plan updates.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/orchestrator.txt": "e995fafa3a516ff2cc1739a637047b41e420f33071a683961dbb1472a6fcbbf1"}}, {"id": "shell-lifecycle", "attempt": 4, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "cd67618d920cdd20edf8616911aa9d68ae058c2b4ccdff344ad7eb524c37a846", "observed": "Exit code 3 appears in the original normalized shell payload and background history; interrupted work remains distinct", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/acp.txt"], "verdict": "pass", "resolution": "Reverified after rebasing onto main and preserving exit status on the launch payload.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/acp.txt": "3b0cfc90deba8e17629076a179939933cf919b599e41120e1cee46cafce2ece8"}}, {"id": "shell-invalid", "attempt": 4, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "cd67618d920cdd20edf8616911aa9d68ae058c2b4ccdff344ad7eb524c37a846", "observed": "Invalid status evidence neither creates nor settles work", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/acp.txt"], "verdict": "pass", "resolution": "Rerun after rebasing onto main; product inputs were retested at the rebased head.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/acp.txt": "3b0cfc90deba8e17629076a179939933cf919b599e41120e1cee46cafce2ece8"}}, {"id": "notice-copy", "attempt": 4, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "cd67618d920cdd20edf8616911aa9d68ae058c2b4ccdff344ad7eb524c37a846", "observed": "Background-command notice remains scoped to the current execution; tool title has precedence", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/orchestrator.txt"], "verdict": "pass", "resolution": "Rerun after rebasing onto main; product inputs were retested at the rebased head.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/orchestrator.txt": "8da0402870c76d83fe7d0d95b764732040852498a87bce6c4006bd1763da4f66"}}, {"id": "open-prompt", "attempt": 4, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "cd67618d920cdd20edf8616911aa9d68ae058c2b4ccdff344ad7eb524c37a846", "observed": "Notice and Background 1 survive reload; after the command fails, Exit code 3 appears on the original card and workload record", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/mobile-chrome.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/chromium/copilot-background-shell--desktop-copilot-background-shell.png", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png"], "verdict": "pass", "resolution": "Rerun after rebasing onto main; product inputs were retested at the rebased head.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/chromium.txt": "92837518b0d75201baae8f29d9ae7b869cc4c7d4355bd40516081e9727dceff1", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/mobile-chrome.txt": "6ee93d4b3ebc28c44755d4670be877e4a13f5cfb8b9764ac4953260d3e81718d", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/chromium/copilot-background-shell--desktop-copilot-background-shell.png": "b9d182ac1a62582d9be20c6b7aafa1d5bfb528410e1fc5a042d999052bbb0b32", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/mobile-chrome/copilot-background-shell--phone-copilot-background-shell.png": "5fc2fe0fec3830c934951de270b32fa2a852962e15b2d1dc1be8da6457c7ba41", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/chromium/copilot-background-shell--desktop-copilot-shell-exit.png": "f6125d41052bea4abd26f4828c5acdf973cecca6b71d0b6b155c378643936534", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/mobile-chrome/copilot-background-shell--phone-copilot-shell-exit.png": "0998a6bffbca064ed1bee041cdfca1ef8e5f5b6a337c942527544db449e8837c"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/chromium/copilot-background-shell--desktop-copilot-shell-exit.png", "simplicity_verdict": "pass", "simplicity": "The command result appears on its original transcript card.", "visual_verdict": "pass", "visual": "Exit code 3 is visible on the expanded command card."}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/mobile-chrome/copilot-background-shell--phone-copilot-shell-exit.png", "simplicity_verdict": "pass", "simplicity": "The command result appears on its original transcript card.", "visual_verdict": "pass", "visual": "Exit code 3 is visible on the phone card."}}}]
```
