---
created: 2026-11-30
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/claude-background-shell-output.md
legacy_specs: []
---

# Fix plan for runtime-updated Claude bridge qualification

## Overview

Issue [#5591](https://github.com/kdlbs/kandev/issues/5591). Claude background
shells show "Output is not available for this job" and stay running after they
exit when the Claude bridge has been runtime-updated past the managed pin.
Replace the exact-version allowlist in `verifiedClaudeTerminalBridge` with a
stable-release floor so the shipped output follower (AC-AGENTS-BACKGROUND-WORK-010.10)
and terminal-exit settlement (AC-AGENTS-BACKGROUND-WORK-010.6) apply to every
qualifying release.

## Incident and reproduction

- Kandev v0.105.0 pins `@agentclientprotocol/claude-agent-acp@0.109.0`
  (`managed_npm_runtime_versions.json`). Runtime updates installed `0.113.0`
  on the reporter's machine.
- `verifiedClaudeTerminalBridge` accepts only `0.97.0`, `0.107.0`, and
  `0.109.0`. `adapter_tools.go` calls `claudeShellOutputPath` only when that
  gate passes, and `claudeBackgroundTerminalExit` and binding retention use
  the same gate. Every feature is therefore off for `0.113.0`.
- Upstream shipped `0.110.0` through `0.113.0` between November 23 and 26,
  2026, so adding one more exact version would fail again within days.
- Smallest reproduction: the existing `TestClaudeBackgroundShellOutputStreamsFromLaunchFile`
  launch fixture with the initialize identity `0.113.0` advertises no stream
  output, and the existing terminal-exit fixture leaves the shell running.

### Wire evidence

The `0.109.0` and `0.113.0` npm tarballs were diffed. All files that emit
`terminal_exit`, `terminal_output`, or the `Output is being written to:`
sentence (`tool-calls/background.js`, `v1/background-work.js`,
`tool-calls/field-tracker.js`, `async-tasks.js`, `tool-calls/renderer.js`,
`v1/tool-calls/changed-meta-filter.js`) are unchanged for these fields. The
only terminal change is CR normalization in `v2/terminal.js`, which affects
ACP v2 terminal bytes only. Kandev runs `0.113.0` over ACP v1 because
`qualifiedACPV2Version` admits only `0.109.x`.

## Requirement conformance

Classification: intended behavior changes (case 3). AC-AGENTS-BACKGROUND-WORK-010.6
previously listed exact supported versions. It now names `0.97.0` and every
stable release from `0.107.0` onward. AC-AGENTS-BACKGROUND-WORK-010.10 is
unchanged; it inherits the gate. Compatibility: releases `0.98.0` to `0.106.x`
and pre-releases stay unverified, as today.

The system designs above record the floor and why it is safe: every other
recognition condition is structural, so a future wire change yields no
evidence instead of a wrong settlement.

## Scope

### In scope

- The version check in `verifiedClaudeTerminalBridge`, shared by output
  following, terminal-exit settlement, binding retention, stale-frame
  filtering, and unconfirmed-shell retirement.
- Adapter regression tests for a runtime-updated release.

### Out of scope

- The Claude Monitor evidence gate (`verifiedClaudeMonitorEvidenceBridge`) and
  its native Claude Code version gate. They keep exact versions.
- The managed pin, the ACP v2 qualification list, and the mock-agent E2E
  identity. The browser path is unchanged and already covered at `0.109.0`.

## Technical approach

`dialect_claude_terminal.go` keeps the bridge-name and agent-ID checks. The
version check accepts `0.97.0` exactly, or parses the version with the
existing `github.com/Masterminds/semver/v3` dependency and accepts a stable
version `>= 0.107.0`. Parse failures and pre-releases are rejected. The
`verifiedClaudeTerminalBridgeManagedVersion` and `...CurrentVersion` constants
stay because the Monitor gate and its tests still use them; name the new floor
constant `verifiedClaudeTerminalBridgeFloorVersion`.

## Work orders

| Order | Work order | Depends on |
| --- | --- | --- |
| 01 | [Qualify Claude bridges by version floor](task-01-qualify-bridge-version-floor.md) | none |

## Risks

- A future bridge could reuse the `terminal_exit` name on launch results, as
  `0.81.2` did. The launch-suppression contract has held since `0.97.0`, and
  the stale-frame and identity checks still apply. If a release breaks it,
  raise the floor or exclude that release.
- Agents with version strings carrying build metadata parse normally; only
  pre-release suffixes are rejected.

## Verification

The work order lists exact commands. No UI changes; no ASCII preview needed.
