---
id: "01-cli-error-steps"
specification_version: 1
title: "Read CLI error steps behind end_turn"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001
acceptance_criteria:
  - AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.1
  - AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.2
  - AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.3
  - AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.4
system_design:
  - ../../specs/agents/system-design/antigravity-cli-end-turn-errors.md
---

# Task 01: Read CLI error steps behind end_turn

## Summary

Fail a local CLI turn that ends with `end_turn` when the CLI journal records a
terminal provider error, so routing receives the normalized quota diagnostic.

## In scope

- Resolve the journal root by runtime: `.gemini/antigravity-acp` for standalone,
  `.gemini/antigravity-cli` for the CLI.
- Capture the boundary for both runtimes. For the CLI, accept only a terminal
  error step and drop unverified reasons.
- Parse the CLI record's status line, JSON `reason` and JSON `quotaResetDelay`.

## Out of scope

- Classifying assistant prose.
- Changing the standalone outcome rules or the 1.4.5 refusal mapping.
- Routing policy, circuit and candidate order.

## Acceptance

- AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.1: a CLI `end_turn` with a new terminal
  quota step emits an error event with native provenance and no completion.
- AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.2: a later step or a stale step leaves
  the CLI completion unchanged.
- AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.3: a missing store or an unverifiable
  journal leaves the CLI completion unchanged.
- AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.4: both CLI record shapes parse to
  status, HTTP code, reason and message; the harness line keeps priority.

## Verification

```bash
cd apps/backend
gofmt -l internal/agentctl
go vet -tags fts5 ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp
go test -tags fts5 ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/routingerr -count=1
```

Teeth check: with the parser and outcome changes reverted and only the new
constant kept, `TestAntigravityNativeErrorPayloadCLIRecord`,
`TestAntigravityNativeErrorPayloadCLIStatusAfterUppercaseByte` and the
terminal-step case of `TestAntigravityCLIEndTurnOutcome` fail.

Host check: a disposable test, not committed, ran `inspectAntigravityJournal`
and `antigravityFailureFromErrorStep` on a copy of a real agy 1.6.3 journal
with one quota error step. It returned `quota_limited` with the message
`Antigravity quota reached: Your usage limit has been reached. Contact your
administrator to enable overages`. The copy needs a writable directory: the
journal uses WAL, so a read-only open still creates its shared-memory file.

## Files likely touched

- `apps/backend/internal/agentctl/acpcompat/antigravity_errors.go`
- `apps/backend/internal/agentctl/acpcompat/antigravity_cli_errors_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_cli_outcome_test.go`

## Results

All three packages pass with the change. The host check passed on the real
journal. On the unpatched host, the same native session completed its next
prompt normally once the quota window reset.
