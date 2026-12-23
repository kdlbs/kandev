---
id: "01-merge-identity"
specification_version: 1
title: "Keep one row per Claude shell"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
---

# Task 01: Keep one row per Claude shell

## Summary

Resolve an exact `shell:<call>` update to its launch even when the update has no origin or another turn's origin. Repair verified pairs that are already split.

## In scope

- Add the exact-match rule to `claudeShellAliasIDs`, the row match and pair evidence.
- Keep the launch origin when rows merge.
- Let `claudeShellAliasCandidates` accept exact verified pairs.

## Out of scope

- Session, turn or delivery ID assignment in the orchestrator.
- Fuzzy matching by command, time or title.

## Acceptance

1. Empty-origin and other-turn updates leave one row with the launch origin and final state.
2. Loading a session with a split verified pair returns one row and publishes no lost output.
3. Mismatched terminals, native sessions, runs and multiple providers stay separate.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/service/background_work_alias.go",
    "apps/backend/internal/task/service/background_work_alias_reconcile.go",
    "apps/backend/internal/task/service/background_work_identity_test.go",
    "apps/backend/internal/task/service/background_work_legacy_repair_test.go",
    "apps/backend/internal/task/service/background_work_alias_reconcile_test.go",
    "apps/backend/internal/task/service/background_work_exact_identity_test.go"
  ],
  "scenarios": [
    {
      "id": "late-update-origin",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1",
        "AC-AGENTS-BACKGROUND-WORK-002.2"
      ],
      "setup": "Record a launch with turn-1.",
      "action": "Record running and ended exact updates with an empty origin, then repeat with turn-2.",
      "expected": "One ended row keeps the launch ID, turn-1 and the output.",
      "check": "Go service test through RecordBackgroundWorkloadObservationWithResult",
      "surfaces": [],
      "owner": "01-merge-identity"
    },
    {
      "id": "repair-verified-pair",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1"
      ],
      "setup": "Store running launch and ended shell rows, both claude_verified, with an empty provider origin. Include a running pair.",
      "action": "List jobs twice.",
      "expected": "Each pair becomes one row; the ended state and output survive and the second read changes nothing.",
      "check": "Go service test with repository readback",
      "surfaces": [],
      "owner": "01-merge-identity"
    },
    {
      "id": "fences-hold",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-002.2"
      ],
      "setup": "Use the existing sibling, foreign-session, incompatible-run and duplicate-provider fixtures.",
      "action": "Record and list with empty origins.",
      "expected": "No unrelated rows merge or settle.",
      "check": "Existing and extended Go fence tests",
      "surfaces": [],
      "owner": "01-merge-identity"
    }
  ]
}
```

## Verification

Write `TestClaudeShellExactTerminalOwnsLaunchOrigin` first and confirm it returns two rows before the fix. The highest risk is settling a sibling, so run the fence tests in the same command.

```bash
(cd apps/backend && go test ./internal/task/service -run 'ClaudeShell|BackgroundWork' -count=1)
(cd apps/backend && go test ./internal/orchestrator -run 'BackgroundWork|ClaudeBackgroundTerminal' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/service/background_work_alias.go`
- `apps/backend/internal/task/service/background_work_alias_reconcile.go`
- `apps/backend/internal/task/service/background_work_identity_test.go`
- `apps/backend/internal/task/service/background_work_legacy_repair_test.go`
- `apps/backend/internal/task/service/background_work_alias_reconcile_test.go`

## Dependencies

None.

## Risks

The origin fence protects non-exact pairs. Do not remove it globally.

## Parallelism

`sequential`

## Inputs

- The linked system design and the plan's evidence section.
- Existing tests beside each listed source file.

## Results

Implemented exact verified Claude terminal matching for empty/other-turn origins and verified-pair read-time repair; existing fences and legacy repair stay green. Fresh focused service tests and captures are in `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/`.

```json
[
  {
    "id": "late-update-origin",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Exact Claude shell updates with an empty origin or another turn's origin merge into the launch row, keep the launch origin and final ended state with retained output, and expose no provider duplicate.",
    "digest": "5644645abb180893fcc467b589b2f113a421448c41fb3b58cbc2e2080dc28f86",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-late-update-origin.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-background-work.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-late-update-origin.log": "5d80223ecd85bb941553ce5383cf34fa2ff8bf41ce327d1a750376c287b36abc",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-background-work.log": "a4f6f4f6312db79ea73d3339c9be17e2a3068f7310379a68a3992782cb14af64"
    }
  },
  {
    "id": "repair-verified-pair",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Read-time repair merges two stored Claude-verified exact launch/terminal pairs into one row each, preserves ended state and retained output for the ended pair, keeps the running pair running, and changes no revision on a second read.",
    "digest": "5644645abb180893fcc467b589b2f113a421448c41fb3b58cbc2e2080dc28f86",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-repair-pair.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-background-work.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-repair-pair.log": "fb222470bf51b867beff50781e264bc0cc8f03302bddde36e33ba70acba94fba",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-background-work.log": "a4f6f4f6312db79ea73d3339c9be17e2a3068f7310379a68a3992782cb14af64"
    }
  },
  {
    "id": "fences-hold",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Existing and extended fence coverage keeps mismatched terminals, foreign sessions, incompatible runs, unverified/foreign rows, ambiguous identities and duplicate providers separate without settling or reopening unrelated jobs.",
    "digest": "5644645abb180893fcc467b589b2f113a421448c41fb3b58cbc2e2080dc28f86",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-fences.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-background-work.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-fences.log": "22509d8c25ac4a72f78a1cc2c746ba08e585bb4234c83507bead831c8520fc12",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-background-work.log": "a4f6f4f6312db79ea73d3339c9be17e2a3068f7310379a68a3992782cb14af64"
    }
  }
]
```
