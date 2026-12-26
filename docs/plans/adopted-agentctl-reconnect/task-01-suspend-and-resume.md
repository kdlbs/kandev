---
id: "01-suspend-and-resume"
title: "Suspend and resume an adopted runtime binding"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002
acceptance_criteria:
  - AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.3
  - AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.4
  - AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.8
system_design:
  - ../../specs/platform/system-design/agent-runtime-availability.md
---

# Task 01: Suspend and resume an adopted runtime binding

## In scope

- The adopted monitor keeps checking after non-terminal evidence and stops only on terminal evidence.
- The runtime owner suspends and resumes a binding without changing its epoch or cancelling leases.
- Backend wiring keeps ownership renewal running while suspended.
- Lifecycle does not treat a suspended binding as a lost or retired runtime.
- The monitor and renewal prove ownership before sending the credential, and the monitor confirms the
  recorded process is alive before it reports the server healthy.

## Out of scope

Launched-server exit handling, probe timeouts, UI copy, and prompt retry behavior.

## Acceptance

AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.8, with regression tests for recovery after the retry window,
renewal during the outage, each terminal refusal, and shutdown while suspended.

## Verification

```bash
(cd apps/backend && go test -trimpath -p 2 -race ./internal/agent/runtime/agentctl ./internal/backendapp ./internal/agent/runtime/lifecycle -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Results

Red before the change: the monitor stopped probing after its retry budget, a
changed process identity reported `ownership_unverified`, ownership claims
stopped after one attempt, and a suspended execution was retired.

Green after the change, with `-race`: the whole
`internal/agent/runtime/agentctl` package, the adopted-runtime, launcher and
renewal tests in `internal/backendapp`, and the `Runtime` tests in
`internal/agent/runtime/lifecycle`.

The full `lifecycle` and `backendapp` packages fail on the development host.
The same 67 test and subtest names fail on the unchanged base commit
`f576f2dd257`.
