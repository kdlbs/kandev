---
id: "01-settle-early-exit"
specification_version: 1
title: "Settle an exit that precedes listing"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-BACKGROUND-WORK-010.6
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Settle an exit that precedes listing

## Summary

Forward a Claude shell's exit when the launch is known but no background list has named the terminal. The job then leaves the running count and stays in history.

## In scope

- Add the unlisted-exit rule to `projectBackgroundEntityUpdate`.
- Add the wire and projection regressions.

## Out of scope

- Persistence, UI, ACP v1 and stored-row repair.

## Acceptance

1. Launch, exit, then `completed` with no listing yields one `ended` job with no exit code.
2. Repeated exits and later empty lists do not add, reopen or duplicate a job.
3. Foreground commands, unbound terminals and other providers create no job.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/internal/orchestrator/claude_background_terminal_projection_test.go"
  ],
  "scenarios": [
    {
      "id": "exit-before-listing",
      "owner": "01-settle-early-exit",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-002.2", "AC-AGENTS-BACKGROUND-WORK-010.6"],
      "setup": "Announce a Claude Bash call bound to its terminal, with run_in_background set.",
      "action": "Send an empty exitStatus, then completed, a repeated exit and an empty background list.",
      "expected": "Exactly one ended workload update names the launch call and has no exit code; activity is never active.",
      "check": "Go ACP v2 wire test",
      "surfaces": []
    },
    {
      "id": "unrelated-exits",
      "owner": "01-settle-early-exit",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-010.6"],
      "setup": "Prepare a foreground Bash call, an unbound terminal and a detached launch from another provider.",
      "action": "Report an exit for each terminal without listing it.",
      "expected": "No workload update is emitted.",
      "check": "Go ACP v2 wire test",
      "surfaces": []
    },
    {
      "id": "late-launch-completion",
      "owner": "01-settle-early-exit",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-002.2", "AC-AGENTS-BACKGROUND-WORK-010.6"],
      "setup": "Record a running launch through the orchestrator with a real repository.",
      "action": "Deliver the shell exit, then the completed launch tool update.",
      "expected": "One stored row stays ended with its origin and finish time.",
      "check": "Go orchestrator test with repository readback",
      "surfaces": []
    }
  ]
}
```

## Verification

Write `TestWireClaudeExitBeforeListing` first and confirm it fails because no workload update arrives. The most consequential mistake is showing foreground commands as jobs, so run the negative cases with it.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'BackgroundWork|ClaudeBackgroundTerminal|ClaudeExitBefore|FailedBackgroundLaunch' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go`
- `apps/backend/internal/orchestrator/claude_background_terminal_projection_test.go`

## Dependencies

None.

## Risks

- A record created for a foreground command would add a false history entry.

## Parallelism

`sequential`

## Inputs

- The design's exit-before-listing section and the plan's evidence section.
- `TestWireTerminalExitUpdatesBackgroundWorkAfterDelisting` and `TestClaudeBackgroundTerminalProjectionACPV2Alias`.

## Results

The unlisted exit now settles the launched job.

```json
[
  {
    "id": "exit-before-listing",
    "attempt": 1,
    "revision": "277ea4165ed3b1c059515c33d6b96b48df4747f7 + working tree",
    "observed": "One ended workload update named the launch call with no exit code; the repeated exit and empty list added none. Failed before the fix with no update.",
    "digest": "c76efc3b9fc46da342f4a2ea9af3c0574e00f96775cdd502c058b09f7e6eb1d8",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-exit-before-listing/exit-before-listing.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-exit-before-listing/exit-before-listing.log": "ac8d03f75477fc47ca68f4fb17bf0869c6ab08ce8e0b826cfe5e237370c3ff1e"
    }
  },
  {
    "id": "unrelated-exits",
    "attempt": 1,
    "revision": "277ea4165ed3b1c059515c33d6b96b48df4747f7 + working tree",
    "observed": "Foreground command, unbound terminal and another provider produced no workload update.",
    "digest": "c76efc3b9fc46da342f4a2ea9af3c0574e00f96775cdd502c058b09f7e6eb1d8",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-exit-before-listing/unrelated-exits.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-exit-before-listing/unrelated-exits.log": "31bbbdeb8689bcdab6f654f397cfc4a43ce7819c98482b583ebe8812afb760ad"
    }
  },
  {
    "id": "late-launch-completion",
    "attempt": 1,
    "revision": "277ea4165ed3b1c059515c33d6b96b48df4747f7 + working tree",
    "observed": "One stored row stayed ended with its origin and finish time after the completed launch update.",
    "digest": "c76efc3b9fc46da342f4a2ea9af3c0574e00f96775cdd502c058b09f7e6eb1d8",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-exit-before-listing/late-launch-completion.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-exit-before-listing/late-launch-completion.log": "206715bacf55999be9d53a30ef47858e7c8a49295b1398695e68c7f45e0878ed"
    }
  }
]
```
