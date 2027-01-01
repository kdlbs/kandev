---
id: "03-antigravity-refusal"
specification_version: 1
title: "Classify Antigravity refusals from evidence"
status: done
wave: 3
depends_on:
  - ../managed-runtime-pin-qualification/task-01-codex-evidence-gate.md
  - ../managed-runtime-pin-qualification/task-02-claude-pin-tests.md
  - ../managed-runtime-pin-qualification/task-03-windows-tests.md
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ANTIGRAVITY-ACP-013
acceptance_criteria:
  - AC-AGENTS-ANTIGRAVITY-ACP-013.1
  - AC-AGENTS-ANTIGRAVITY-ACP-013.2
  - AC-AGENTS-ANTIGRAVITY-ACP-013.3
system_design:
  - ../../specs/agents/system-design/antigravity-acp-agent.md
---

# Task 03: Classify Antigravity refusals from evidence

## Summary

Standalone 1.4.5 maps every refusal to quota before reading the turn's structured error. Read that error first and stop inferring quota from a refusal.

## In scope

- Remove `AntigravityQuotaRefusalVersion`, `antigravityQuotaRefusal`, and the `QuotaRefusal` routing input. Change `antigravityRefusalFailure` to report the unknown cause.
- Use the journal for every standalone stop reason except cancelled. A current-turn structured error decides the cause.
- When a readable journal has no current-turn error, fail the turn with the existing unknown code and the message `Antigravity refused and gave no reason`. Use the existing outcome-verification failure when the journal cannot be verified.
- Replace the two version-based refusal tests with quota error, conflicting non-quota error, unexplained refusal and unverifiable journal cases. Drop the version setup from the other outcome tests.

## Out of scope

- The CLI runtime path.
- The 1.4.5 bundle digest, which verifies a download.

## Acceptance

- Quota is reported only from structured provider evidence.
- A refusal with a conflicting structured error reports that error.
- An unexplained standalone refusal never completes the turn as successful.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agentctl/acpcompat/antigravity_errors.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome_test.go",
  "apps/backend/internal/agent/runtime/routingerr/antigravity.go",
  "apps/backend/internal/agent/runtime/routingerr/antigravity_test.go",
  "docs/specs/agents/requirements/antigravity-cli-end-turn-errors.md",
  "docs/specs/agents/system-design/antigravity-cli-end-turn-errors.md"
 ],
 "scenarios": [
  {
   "id": "antigravity-refusal-evidence",
   "ac": [
    "AC-AGENTS-ANTIGRAVITY-ACP-013.1",
    "AC-AGENTS-ANTIGRAVITY-ACP-013.2",
    "AC-AGENTS-ANTIGRAVITY-ACP-013.3"
   ],
   "setup": "Standalone refusals with quota, conflicting, absent and unverifiable journal evidence",
   "action": "Finish the turn",
   "expected": "Quota, the structured cause, an unknown-cause failure and verification failure respectively",
   "check": "TestAntigravity outcome tests and routingerr tests",
   "owner": "03-antigravity-refusal",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/routingerr)
```

## Files likely touched

- `apps/backend/internal/agentctl/acpcompat/antigravity_errors.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome_test.go`
- `apps/backend/internal/agent/runtime/routingerr/antigravity.go`
- `apps/backend/internal/agent/runtime/routingerr/antigravity_test.go`

## Dependencies

All work orders in the [first package](../managed-runtime-pin-qualification/plan.md), so this work starts from a repaired main.

## Risks

- Standalone 1.4.5 may refuse on quota without recording an error. Such a turn still fails, but without the quota label, so quota-specific recovery may not apply. The user accepted this on 2026-12-28.

## Parallelism

`sequential`

## Results

```json
[
 {
  "id": "antigravity-refusal-evidence",
  "attempt": 1,
  "revision": "a0c6f95d78",
  "digest": "b58a1d82f78d964e6dbbba164b1f623b7a84350ad89f66bcfbdae9d7d5a40297",
  "observed": "Antigravity outcome and routing tests pass, including refusal with no journal",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/antigravity.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/antigravity.log": "a8c8863b0412f5da57ed2caf53fc78cd926b70a628fd6c5872fd90015bbc1b40"
  },
  "verdict": "pass"
 }
]
```

The unexplained-refusal message keeps the `Antigravity unknown provider failure:` prefix so existing routing rules still classify it.
