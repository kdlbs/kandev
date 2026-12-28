---
created: 2026-12-28
status: complete
requirements:
  - REQ-AGENTS-LOGIN-STATUS-001
  - REQ-AGENTS-GROK-001
system_design:
  - ../../specs/agents/system-design/login-status-refresh.md
  - ../../specs/agents/system-design/unified-grok.md
legacy_specs: []
---

# Implementation Plan: Sign-in status refresh and neutral agent labels

## Overview

After a login terminal ends, the backend rechecks the agent and broadcasts the
result. A second, independent work order removes the Grok "Recommended" label,
because Kandev does not favour a specific agent.

## Root cause

The sign-in indicator reads the agent-level host capability result, which only
an explicit host refresh updates. The login exit callback
(`apps/backend/internal/backendapp/loginpty.go`) only invalidates discovery.
The web refresh runs only from the agent card's Done button: dismissing the
dialog calls nothing, and the profile page refreshes only the profile result.

Observed on a running instance: Grok stayed `auth_required` from startup and
Antigravity from its first check, while later profile probes returned `ok`.
`POST /api/v1/agent-capabilities/<agent>/probe` cleared both.

## Scope

### In scope

- Server-side refresh and broadcast when an agent login session ends.

### Out of scope

- Sign-in performed outside Kandev, and the no-login-command shell fallback.
- Removal of the existing Done-button refresh.
- The Cursor "Legacy" label and agent display order.

## Technical approach

Add a controller method that ignores non-inference agent IDs, then in a bounded
goroutine calls `hostUtility.Refresh` and `BroadcastAvailableAgents`. Call it
from the login exit callback. This reuses the pattern of the Antigravity
runtime-change refresh in `agent_config.go`.

Task 02 removes the Grok branch of `AgentLifecycleBadge`, the `grokRecommended`
key from every locale, and the recommendation sentence in
`docs/public/agents-and-profiles.md`.

## ASCII UI preview

UI-01: agent card header, Settings > Agents and onboarding. Phone keeps the
same order and wraps as it does today.

```text
Before: [logo] Grok [Recommended] [MCP] [Configured]
After:  [logo] Grok [MCP] [Configured]
```

## Tests

| AC | Evidence |
| --- | --- |
| 001.1, 001.3, 001.4 | Controller tests in `login_status_refresh_test.go` |
| 001.1 (wiring) | `TestBuildLoginPTYServicesRefreshesStatusOnExit` in `httpserver_test.go` |
| 001.2 | Broadcast assertion in the controller test; existing `agents.test.ts` covers client projection |
| AC-AGENTS-GROK-001.1 | Badge absence in `unified-grok-helpers.ts` |

## E2E tests

Extend `apps/web/e2e/tests/settings/agent-login-pty.spec.ts` (AC 001.1): after
stopping a mock-agent session, `last_checked_at` for `mock-agent` advances.
The mock cannot change from signed out to signed in, so the indicator itself is
covered by the client projection tests.

For AC-AGENTS-GROK-001.1, the unified Grok journey on desktop and phone asserts
that the Grok card has no recommended badge.

## Work orders

- [x] [Task 01: Refresh status when login ends](task-01-refresh-on-login-exit.md)
- [x] [Task 02: Remove the recommended label](task-02-remove-recommended-label.md)

## Verification results

- Controller tests failed against a stub, then passed. Browser assertions were
  not observed failing before the change.
- Login PTY and unified Grok Playwright specs: 7 desktop and 1 phone passed.
- Web typecheck, lint, `i18n:check` and 2773 Vitest tests passed.
- Two `TestUsageHistoryToggle*` tests in `backendapp` fail with and without this
  change. Go lint was not run locally (`golangci-lint` is absent); CI covers it.

## Risks

- A Done click probes the same agent twice.
- Closing the dialog before finishing sign-in triggers one extra probe.
