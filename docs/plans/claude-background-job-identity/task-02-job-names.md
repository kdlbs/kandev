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
    "apps/backend/internal/task/service/background_work_exact_identity_test.go",
    "apps/backend/internal/task/service/background_work_alias.go"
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
      "setup": "Store a described job, then store a job whose title is the Terminal placeholder before its command arrives.",
      "action": "Record a verified launch update titled with the command.",
      "expected": "The stored title remains the description; the placeholder is replaced by the command, including during pair repair.",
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
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire.*(Background|Terminal)' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/service -run 'ClaudeShell|BackgroundWork' -count=1)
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

Implemented launch raw-input description titles in ACP v2, preserved stored descriptions across verified launch/exit replays, and replaced the Terminal placeholder with command fallback on observation and pair repair. Evidence is under `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/`.

```json
[
  {
    "id": "description-title",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "ACP v2 reads a description added in a later raw input patch from the bound launch call, names the shell observation with it while preserving the full command, keeps the name through terminal exit, and falls back to the command when no description exists.",
    "digest": "1297b0c1a0fd8e32423ddb80d8cd9623192bd22bd1289930b8b0e1d2b0a3b039",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-description.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-description.log": "f48a8eee1ffc9c4ea435475f7c043f0f0b6e965d6b745ad3b386c494a152fc52"
    }
  },
  {
    "id": "title-survives-replay",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "A stored Claude description survives later verified launch replays and terminal updates that repeat the command as their title, while the command remains unchanged. The Terminal placeholder written before terminal evidence is not preserved as a description and is replaced by the command on observation and verified-pair repair.",
    "digest": "1297b0c1a0fd8e32423ddb80d8cd9623192bd22bd1289930b8b0e1d2b0a3b039",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-title-placeholder.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-background-work.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-title-placeholder.log": "2b575229411ff59316c0ed170fc00673372d050ae2bfcb0fa359968d5d9d6664",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-background-work.log": "b556f7e42f28318c09582090d7c5ff47041b29b7982d7e335f45238d8b617257"
    }
  }
]
```
