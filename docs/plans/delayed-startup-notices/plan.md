---
created: 2026-12-14
status: complete
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Preserve delayed startup notice origin

## Overview

The December 14 resume violated [provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
AC-AGENTS-ACP-SESSION-EVENTS-003.9. ACP recognized the warning at
12:26:08.228 UTC and reported Astra at .322. Readiness closed admission at
.347. The inbox received the warning at .507 behind 24 setup events.
The closed-window check treated a queued startup event as a new advisory.
The original test covered settlement before close and ordinary live events
after close, missing this ordering.

## Scope

Repair delayed live projection under the existing contract. Keep genuine
advisories, fallback, diagnostics, old history and prompt timing unchanged.
No changes to model selection, Codex matching, database schema or UI.

## Technical approach

Follow [startup model warnings](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings).
Bind staged evidence to the native operation and compare with its accepted
ID in the existing lifecycle window. Reuse its final decision without timers,
queue drains or reopening admission.

## ASCII UI preview

UI-01 covers desktop and phone chat on resume and reload (003.9–003.11).

```text
Confirmed restore           Unresolved or later warning
Resumed agent Codex         Resumed agent Codex
                            [!] Original warning
[Continue working...]       [Continue working...]
```

No flash or empty row while pending. Visible warnings wrap on phones.

## Tests

Extend TestStartupModelWarningSettlement with the failing case
`staged resume warning delivered after ready` (003.9). Pair it with identical
post-ready text (003.11), unresolved proof (003.10) and replaced attempts
and replay (003.12). Verify adapter binding and journal round trip.

## E2E tests

Run existing desktop and mobile resume scenarios for live and reload behavior.
Force the queue ordering deterministically in Go.

## Work orders

1. [Preserve warning origin](task-01-preserve-origin.md) owns the full path and verification.

## Verification results

- Go: targeted `SessionNotice|StartupModelWarning|ConfigSettlement` suites
  passed across the lifecycle, ACP adapter, stream types, SQLite repository,
  Codex app-server, and mock-agent packages.
- Go: full `internal/agent/runtime/lifecycle` and
  `internal/agentctl/server/adapter/transport/acp` packages passed with
  `-race`.
- E2E: desktop and mobile session-notice specs passed, including the startup
  model warning scenarios before and after reload (6 tests).
- Checks: `scripts/lint-go-changed`, `scripts/list-docs.py validate`,
  `scripts/lint-spec-files.py --all`, and `git diff --check` passed.
- Replacement regression: retired origins stay visible before successor
  settlement, after settlement before close, and before the successor accepts
  its own origin; matching-origin and untagged controls keep pending and
  suppression behavior.
- Review follow-up: notices capture their binding phase and origin at queue
  admission, so a warning queued before a restore cannot borrow that restore's
  origin; test assertions release adapter locks before failing.

## Risks

An operation ID stamped at dequeue could hide a real advisory. Stamp only
within the binding barrier and preserve normal delivery on uncertainty.

## Open questions

None.
