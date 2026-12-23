---
id: "02-job-names"
specification_version: 1
title: "Name jobs by description"
status: done
wave: 2
depends_on:
  - 01-merge-identity
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
acceptance_criteria:
  - AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
---

# Task 02: Name jobs by description

## Summary

Use the description Claude sends with a background command as the job title. Keep the command for details and copy.

## In scope

- Read `description` from the bound launch call's merged raw input.
- Fall back to the command when it is missing or blank.
- Keep a stored description when a later verified update only repeats the command.

## Out of scope

- Transcript tool titles and `ShellExecPayload` contents.
- Renaming ended jobs that were stored before this change.
- Frontend changes.

## Acceptance

1. A described job is titled by its description and keeps its full command.
2. Launch replays and exits do not revert the title.

## ASCII UI preview

UI-01 from the [full preview](plan.md#ascii-ui-preview), for 001.2:

```text
[Shell] Wait for all checks on f...  >
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/internal/task/service/background_work.go",
    "apps/backend/internal/task/service/background_work_identity_test.go",
    "apps/backend/internal/task/service/background_work_exact_identity_test.go"
  ],
  "scenarios": [
    {
      "id": "description-title",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2"
      ],
      "setup": "Announce a terminal and its launch call with streamed raw input, once with a description and once without.",
      "action": "List it as background work, then exit it.",
      "expected": "The title is the description, or the command without one. Command is unchanged.",
      "check": "Go wire test on emitted observations",
      "surfaces": [],
      "owner": "02-job-names"
    },
    {
      "id": "title-survives-replay",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2"
      ],
      "setup": "Store a described job.",
      "action": "Record a verified launch update titled with the command.",
      "expected": "The stored title remains the description.",
      "check": "Go service test with readback",
      "surfaces": [],
      "owner": "02-job-names"
    }
  ]
}
```

## Verification

Raw input arrives in several patches, so the test must add the description in a later patch than the command. Task 03 checks the rendered name.

```bash
(cd apps/backend && go test ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire.*(Background|Terminal)' -count=1)
(cd apps/backend && go test ./internal/task/service -run 'ClaudeShell|BackgroundWork' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go`
- `apps/backend/internal/task/service/background_work.go`
- `apps/backend/internal/task/service/background_work_identity_test.go`

## Dependencies

01-merge-identity

## Risks

Other ACP v2 agents that send a description also get it as the job title. Their command stays available.

## Parallelism

`sequential`

## Inputs

- The linked system design and the plan's evidence section.
- Existing tests beside each listed source file.

## Results

Implemented launch raw-input description titles in ACP v2 and preserved stored descriptions across verified launch/exit replays. Fresh wire and service tests passed; logs are in `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/`.

```json
[
  {
    "id": "description-title",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "ACP v2 reads a description added in a later raw input patch from the bound launch call, names the shell observation with it while preserving the full command, keeps the name through terminal exit, and falls back to the command when no description exists.",
    "digest": "8c2cd50386126f622887fe1a138efb4c38b9601551c3e15d02b569f7f80417e7",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-description.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-description.log": "847ac5e3fa301a941db2ef5b3c20b6957ff9f1a542e74c413dd4ae31ce0dfa1d"
    }
  },
  {
    "id": "title-survives-replay",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "A stored Claude description survives later verified launch replays and terminal updates that repeat the command as their title, while the command remains unchanged.",
    "digest": "8c2cd50386126f622887fe1a138efb4c38b9601551c3e15d02b569f7f80417e7",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-title-replay.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-title-replay.log": "1c29ca8739ebb9bc2d1b2fbbf3e9d3d5e51eafd587f909897639192f74798e7b"
    }
  }
]
```
