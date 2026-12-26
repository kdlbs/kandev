---
id: "01-failed-launch"
specification_version: 1
title: "Fail denied background launches"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
acceptance_criteria:
  - AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
---

# Fail denied background launches

## Summary

[#6253](https://github.com/kdlbs/kandev/issues/6253) · [AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4](../../specs/agents/requirements/claude-background-jobs.md)

The input recognizer stamps detached work before permission is known. A failed patch maps to error but leaves Ended false. The detached branch in buildObservationFromNormalized therefore keeps the job running.

## In scope

In acpv2/tools.go, handle the explicit failed launch in setToolEvent after shell normalization and before recordToolPayload. Require the recognized detached Claude shell and preserve its identity and capabilities. Keep numeric exit handling intact. Use the existing normalized observation path.

## Out of scope

Other transports, UI changes, historical repair and changes to session admission.

## Acceptance

- Read back one failed row with finish time and no invented exit code, and one running sibling. Check the published failure retains the call ID. Foreground shells, subagents and text-only denials acquire no terminal background evidence.
- Demonstrate the original failure with `TestWireFailedBackgroundLaunch` before the correction and retain passing control cases.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_launch_failed_test.go",
    "apps/backend/internal/orchestrator/claude_background_terminal_projection_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/background_launch_recognizer.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/shell_output.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/agentctl/types/streams/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go"
  ],
  "scenarios": [
    {
      "id": "failed-launch",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4"
      ],
      "owner": "01-failed-launch",
      "setup": "Use newWireFixture with two distinct Claude Bash calls and run_in_background=true.",
      "action": "Send pending then failed for one ID and completed for the other. Replay the denial and a late pending patch. Exercise the corresponding normalized events through the real task service.",
      "expected": "Read back one failed row with finish time and no invented exit code, and one running sibling. Check the published failure retains the call ID. Foreground shells, subagents and text-only denials acquire no terminal background evidence.",
      "check": "(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestWireFailedBackgroundLaunch|TestFailedBackgroundLaunchProjection|TestWireTerminalExitUpdatesBackgroundWorkAfterDelisting)$' ./internal/agentctl/server/adapter/transport/acpv2 ./internal/orchestrator)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the repository root. Save the failing and passing verbose test output
and verify the named cases actually ran. Record the scenario assertions in Results.
This check covers the backend boundary without layout changes.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestWireFailedBackgroundLaunch|TestFailedBackgroundLaunchProjection|TestWireTerminalExitUpdatesBackgroundWorkAfterDelisting)$' ./internal/agentctl/server/adapter/transport/acpv2 ./internal/orchestrator)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_launch_failed_test.go`
- `apps/backend/internal/orchestrator/claude_background_terminal_projection_test.go`

## Dependencies

None. Use local Go fixtures without provider credentials.

## Risks

Inferring failure from output text or generic tool completion could retire a live sibling.

## Results

```json
[
  {
    "id": "failed-launch",
    "attempt": 1,
    "revision": "7a331d2f9594 + local changes",
    "digest": "2f8256d98ba94691a772c0c66c034141eb7edc2ea2de48ea032a0421e4a7e434",
    "observed": "The adapter initially left Ended false. The corrected wire test passes for failure, duplicate failure, successful and foreground controls. SQLite readback retains failed history without an exit code after a late start. The sibling stays running and the published failure names its original call. Verification command above and git diff --check passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/eab79eba/red",
      "~/.cache/kdev-control/runs/eab79eba/01"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/eab79eba/red": "ea7b5dae588f87e5b16005c93f993bf95f00100410e4a73ae236d8d1b340fed1",
      "~/.cache/kdev-control/runs/eab79eba/01": "aa653e5554ae62dde447feb1b0ed4174299606d1e11f1523fc001bb8e632ba65"
    },
    "verdict": "pass"
  },
  {
    "id": "failed-launch",
    "attempt": 2,
    "revision": "581a3e177add + fixup changes",
    "digest": "6bf84d1a36d4bc20978bfd543b20b1b3abd1e0e0b04740097564b4573df3153c",
    "observed": "All launch and projection checks passed on the updated base. The terminal wire control retained exit code 17.",
    "evidence": [
      "~/.cache/kdev-control/runs/eab79eba/fixup-01"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/eab79eba/fixup-01": "079b72dba8b66c51273b08d1feb470ec1af728740d792a4b5fe85e8fa232216b"
    },
    "verdict": "pass",
    "resolution": "Rechecked against current main with the idle settlement retry."
  }
]
```
