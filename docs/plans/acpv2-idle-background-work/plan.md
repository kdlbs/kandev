---
created: 2027-01-02
status: implemented
requirements:
  - REQ-EXECUTORS-IDLE-PARKING-001
system_design:
  - ../../specs/executors/system-design/idle-runtime-parking.md
legacy_specs: []
---

# Implementation Plan: Retire ACP v2 background work from idle-suspension accounting

## Overview

Clear the in-memory active-work guard when an ACP v2 provider reports a
terminal background-work observation, so a settled session becomes eligible for
workspace idle suspension again.

## Evidence and root cause

A standalone ACP v2 session that launched a background shell stayed excluded
from workspace idle suspension after the shell ended. Its persisted background
work row and open turns were settled, and the shell rows were terminal.

`hasKnownBackgroundWork` reads the orchestrator's in-memory `turnActivity`
background registrations. Tool updates register those entries. ACP v1 and
Codex app-server report completion through `background_complete`, which retires
the matching registration. ACP v2 reports completion only through
`background_work_updated`; its handler recorded and published the observation
without clearing the registration. The session therefore stayed in the
`known_work` skip state for the lifetime of the execution.

The same gap existed on the replayed shell-exit path, which updated persisted
rows and published observations but did not retire the matching registration.
ACP v2 subagent observations can report `unknown` liveness; unknown is not a
terminal state and must keep the guard set.

## Scope

### In scope

- Retire only the matching execution-scoped registration for a terminal
  background-work observation, matching by work identity or launch source call.
- Preserve the completion identity for the owning execution so a delayed launch
  completion cannot register finished work again.
- Clear matching registrations for replayed shell exits and publish the same
  foreground activity and active subagent count transitions as the existing
  background-complete path.

### Out of scope

- Changing idle-suspension policy, timeouts, or provider selection.
- Weakening or bypassing the known-work check.
- Repairing persisted background-work rows or historical stuck registrations.
- UI changes.

## Technical approach

Extend the orchestrator's in-memory completion path to match a terminal
`background_work_updated` observation by registered work ID or by its source
call ID against the registration key, scoped to the reporting execution. Reuse
the existing removal and publication behavior so foreground activity and active
subagent count remain identical to the `background_complete` path. A terminal
observation without a matching identity never falls back to FIFO retirement.
Recorded completion identities are deleted when their execution retires.

## Tests

- Register an ACP v2 background shell, deliver its terminal observation, and
  verify the session becomes an idle-suspension candidate.
- Cover one-of-two completion, duplicate unchanged persistence, execution
  scoping, identity-less observations, work-ID alias matching, execution
  rotation, terminal-before-launch ordering, replay exits, subagent unknown
  status, and publication parity.
- Keep existing ACP v1 and Codex completion tests passing.

## E2E tests

No new browser test. The change is in backend eligibility accounting; the
affected Go packages cover the provider observation, accounting, persistence,
and publication path.

## Work orders

- [x] [Task 01: Retire terminal background work from idle accounting](task-01-retire-terminal-background-work.md)

## Verification results

2027-01-02, all passed:

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -count=1)`
- `(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -count=1)`
- `bash scripts/lint-go-changed` on the changed Go files with golangci-lint v2.9.0
- `python3 scripts/plan.py validate docs/plans/acpv2-idle-background-work`
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `git diff --check`

## Risks

- Mistaking unknown subagent liveness for completion would suspend a session
  with a running child. The terminal-state check and unknown-status regression
  guard against that.
