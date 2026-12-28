---
id: "01-refresh-on-login-exit"
specification_version: 1
title: "Refresh status when login ends"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-LOGIN-STATUS-001
acceptance_criteria:
  - AC-AGENTS-LOGIN-STATUS-001.1
  - AC-AGENTS-LOGIN-STATUS-001.2
  - AC-AGENTS-LOGIN-STATUS-001.3
  - AC-AGENTS-LOGIN-STATUS-001.4
system_design:
  - ../../specs/agents/system-design/login-status-refresh.md
---

# Task 01: Refresh status when login ends

## Summary

Ending an agent login session rechecks that agent and broadcasts the result.
Write the regression tests first and see them fail.

## In scope

- Controller method, exit-callback wiring and tests.

## Out of scope

- Web production code and login PTY lifetime rules.

## Acceptance

- Every ended inference-agent login session causes one server refresh and then a broadcast.
- Host shell sessions cause neither.
- Session cleanup does not wait for the probe.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/loginpty.go","apps/backend/internal/backendapp/httpserver_test.go","apps/backend/internal/agent/settings/controller/login_status_refresh.go","apps/backend/internal/agent/settings/controller/login_status_refresh_test.go","apps/web/e2e/tests/settings/agent-login-pty.spec.ts","apps/backend/internal/agent/settings/controller/agent_discovery.go"],"scenarios":[{"id":"login-end-refresh","ac":["AC-AGENTS-LOGIN-STATUS-001.1","AC-AGENTS-LOGIN-STATUS-001.2","AC-AGENTS-LOGIN-STATUS-001.3","AC-AGENTS-LOGIN-STATUS-001.4"],"owner":"01-refresh-on-login-exit","setup":"agent reported auth_required with a fake host utility","action":"end its login session","expected":"agent refreshed and snapshot broadcast; host shell ignored; failed refresh not reported ready","check":"targeted Go tests and managed Playwright","surfaces":[]}]}
```

## Verification

Run the scenario above with the Go tests, then the E2E spec. The highest risk is
the callback not firing for a dismissed dialog; the wiring test stops a real
session to cover it.

```bash
(cd apps/backend && go test ./internal/agent/settings/controller ./internal/backendapp -run 'LoginStatus|LoginPTY' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run -- tests/settings/agent-login-pty.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/backendapp/loginpty.go`
- `apps/backend/internal/agent/settings/controller/login_status_refresh.go`
- The test files listed in Scenarios.

## Dependencies

None.

## Risks

- Backend shutdown stops sessions; the refresh must tolerate a stopped host utility.

## Parallelism

`sequential`

## Inputs

- The requirement and system design above.
- `kickAntigravityRuntimeRefresh` in `agent_config.go`.

## Results

```json
[
 {
  "id": "login-end-refresh",
  "attempt": 1,
  "revision": "4fad267631+dirty",
  "digest": "57f929163ef8eaa30b19b7d7683d312808047f19a7c5a8fb5ca95e5483c7cd46",
  "observed": "Controller and wiring tests pass; ending a mock-agent session advances last_checked_at in Playwright",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/go.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/go.log": "6e6a5cf5b7020c766c4b0b9b60d7084b323fa5ed4cfe362f12c37467ab117457",
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/e2e.log": "568055cc3c5c4bdfbef8dfa0ca05546e085ddd20dbd293a11ad32c6d72bbadca"
  },
  "verdict": "pass"
 },
 {
  "id": "login-end-refresh",
  "attempt": 2,
  "revision": "012f70f00b+dirty",
  "digest": "86f042addcc5e35561d7dd0cbd4003c2bbc0d893dba9c3f1fdc22801f502e04f",
  "resolution": "Made the exit callback methods safe on a nil controller and added a regression test",
  "observed": "After the review fix a nil controller no longer panics on login exit; Go tests and the login PTY spec pass",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/go-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/go-attempt2.log": "c0f631f4fe6634319511a2a3106c0c45518358e8ba83bcb89df02da1725843e5",
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/e2e-attempt2.log": "9320e1a7d14851754cda0afbbb90fdcc6e7b8228eafdf8fc98cdf2c4b799bc25"
  },
  "verdict": "pass"
 }
]
```
