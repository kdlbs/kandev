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
  - AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.5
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

- AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.5: only a complete warning with
  matching native evidence is a diagnostic. Keep output and effect guards.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/acpcompat/antigravity_errors.go",
    "apps/backend/internal/agentctl/acpcompat/antigravity_cli_errors_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_outcome_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_cli_outcome_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/agent_quota_notice.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agent/runtime/routingerr/antigravity.go",
    "apps/backend/internal/orchestrator/dynamic_evidence.go",
    "apps/backend/internal/orchestrator/dynamic_evidence_diagnostic_correlation_test.go",
    "docs/specs/agents/system-design/antigravity-acp-agent.md",
    ".changelog/pr-6137.json"
  ],
  "scenarios": [
    {
      "id": "journal",
      "owner": "01-cli-error-steps",
      "ac": [
        "AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.1",
        "AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.2",
        "AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.3",
        "AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.4"
      ],
      "setup": "Use CLI payloads and temporary CLI and standalone SQLite journals.",
      "action": "Send prompts with new, recovered or stale errors and with missing or invalid stores.",
      "expected": "Only a new terminal CLI error replaces completion. Preserve full messages, harness precedence and standalone behavior.",
      "check": "Antigravity parser and ACP outcome tests",
      "surfaces": []
    },
    {
      "id": "fallback",
      "owner": "01-cli-error-steps",
      "ac": ["AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.5"],
      "setup": "Stream a split warning and supply matching, different or absent native evidence.",
      "action": "Inspect adapter events and evaluate dynamic attempt evidence with and without output or effects.",
      "expected": "A matching warning alone permits fallback. Other output and effects block it.",
      "check": "TestAntigravityCLIQuotaWarning, TestAntigravityCLIWarningRequiresMatchingFailure and TestDynamicAttemptAntigravityNativeQuota",
      "surfaces": []
    }
  ]
}
```

## Verification

Correction checks:

```bash
cd apps/backend
go test -trimpath -race -tags fts5 ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/routingerr ./internal/orchestrator -run 'Antigravity|RelativeQuotaNotice|DynamicAttemptEvidence' -count=1
```

Original contributor checks:

```bash
cd apps/backend
gofmt -l internal/agentctl
go vet -tags fts5 ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp
go test -tags fts5 ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp ./internal/agent/runtime/routingerr -count=1
```

Teeth check: with the parser and outcome changes reverted and only the new
constant kept, `TestAntigravityNativeErrorPayloadCLIRecord`,
`TestAntigravityNativeErrorPayloadCLIStatusAfterUppercaseByte` and the
original terminal-step case of `TestAntigravityCLIEndTurnOutcome` fail.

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

The contributor checked a copied journal, not live failover. Local regressions
reproduced two ordinary chunks before the error, truncation at `gemini-2.` and
conflicting JSON quota evidence on a harness 503. The first SQL-portability
check found that conditional query assembly hid the existing exact exemption.
Literal query variants restored static analysis; the same guard and focused
race command now pass.

```json
[
  {
    "id": "journal",
    "attempt": 1,
    "revision": "64ce8096317565e77ce6fe91a818988494832001 plus SQL guard correction in working tree",
    "digest": "3f2e178513c03947805513c7232b02c7742cc793f2cc59eb52de9f0ed86c4a31",
    "verdict": "pass",
    "observed": "Terminal errors replaced completion. Recovered, stale, missing and invalid journals kept CLI completion. Punctuation and harness precedence were preserved.",
    "evidence": [
      "~/.cache/kdev-control/runs/kandev-6137.SNdAEOqf/race-final.log",
      "~/.cache/kdev-control/runs/kandev-6137.SNdAEOqf/sqlguard.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/kandev-6137.SNdAEOqf/race-final.log": "7a9916a4a5d3ee5c53f1e9f6d217dfd27b06c3d71fa662cd4f73f7a8ea439e89",
      "~/.cache/kdev-control/runs/kandev-6137.SNdAEOqf/sqlguard.log": "5836455299dd5fc082ef83a81addcddb2ad6cf98678170558e002b71b91136c4"
    }
  },
  {
    "id": "fallback",
    "attempt": 1,
    "revision": "64ce8096317565e77ce6fe91a818988494832001 plus SQL guard correction in working tree",
    "digest": "3f2e178513c03947805513c7232b02c7742cc793f2cc59eb52de9f0ed86c4a31",
    "verdict": "pass",
    "observed": "The split warning produced one diagnostic followed by one native error. Mismatched text remained output. The orchestrator accepted diagnostic-only fallback but rejected output or effects.",
    "evidence": ["~/.cache/kdev-control/runs/kandev-6137.SNdAEOqf/race-final.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/kandev-6137.SNdAEOqf/race-final.log": "7a9916a4a5d3ee5c53f1e9f6d217dfd27b06c3d71fa662cd4f73f7a8ea439e89"
    }
  }
]
```
