---
id: "01-qualify-bridge-version-floor"
title: "Qualify Claude bridges by version floor"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.3
  - AC-AGENTS-BACKGROUND-WORK-010.6
  - AC-AGENTS-BACKGROUND-WORK-010.10
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/claude-background-shell-output.md
---

# Task 01. Qualify Claude bridges by version floor

## Summary

Let runtime-updated Claude bridges (for example `0.113.0`) stream background
shell output and settle detached-shell exits, by replacing the exact-version
allowlist with `0.97.0` plus a stable-release floor of `0.107.0`.

## In scope

- Red first: in `claude_background_terminal_test.go`, extend the identity table
  near line 445 so `0.113.0` and a far-future stable release (`1.4.0`) settle,
  while `0.98.0`, `0.106.9`, `0.113.1-preview.1`, `not-a-version`, and `0.81.2`
  stay open. In `claude_shell_output_test.go`, run
  `TestClaudeBackgroundShellOutputStreamsFromLaunchFile` for both `0.109.0` and
  `0.113.0` (subtests), so the runtime-updated release must advertise stream
  output. Confirm both fail at the version gate.
- Change the version check in `verifiedClaudeTerminalBridge`
  (`dialect_claude_terminal.go`) to: exact `0.97.0`, or a
  `semver.NewVersion` result with an empty `Prerelease()` that is not less than
  `verifiedClaudeTerminalBridgeFloorVersion` (`0.107.0`). Keep the agent-ID and
  bridge-name checks unchanged.
- Update the constant block comment to state the invariant (verified wire
  contract from the floor onward) without history narration.

## Out of scope

- `verifiedClaudeMonitorEvidenceBridge`, `claudeNativeVersion` gates, the
  managed pin, `qualifiedACPV2Version`, and mock-agent identities.

## Acceptance

1. A `0.113.0` initialize identity streams the launch file's output and
   settles the matching null-code terminal exit; a live sibling stays running.
2. `0.98.0` through `0.106.x`, pre-releases, unparseable versions, foreign
   bridge names, and foreign agent IDs still establish no evidence.
3. Existing `0.97.0`, `0.107.0`, `0.109.0`, managed-default, and Monitor tests
   pass unchanged.

## Verification

Run the first two commands before the fix and record the failure. Run all after.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run '^TestClaudeBackgroundShellOutputStreamsFromLaunchFile$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run '^TestClaudeBackgroundTerminal' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run 'Claude' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go apps/backend/internal/agentctl/server/adapter/transport/acp/claude_background_terminal_test.go apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go
```

`claude_background_terminal_test.go` is 725 lines; if new cases push it past
the 800-line limit, put them in a new `claude_bridge_version_test.go`.

## Likely files

- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_background_terminal_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go`

## Results

- RED: `TestClaudeBackgroundShellOutputStreamsFromLaunchFile/0.113.0` advertised
  `none` output capability, and the `0.113.0`/`1.4.0` terminal fixtures left the
  shell open. The pre-floor, prerelease, and unparseable identities passed only
  because the old allowlist rejected them.
- GREEN: the version gate accepts exact `0.97.0` and stable releases at or above
  `0.107.0`, rejects pre-releases and parse failures, and all three verification
  commands pass. The full `acp` package passes, and
  `bash scripts/lint-go-changed` reports `0 issues`.
- Spec checks: `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` pass.
