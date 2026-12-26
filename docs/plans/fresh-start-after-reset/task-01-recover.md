---
id: "01-recover"
specification_version: 1
title: "Isolate fresh start and settle launch errors"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.2
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.5
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
---
# Task 01 – Isolate fresh start and settle launch errors

## Summary

Exercise explicit fresh start after runtime cleanup. Keep the existing session
and propagate startup failure before recovery enters the readiness wait.

## In scope

- First add `TestApplyRunningRecordToResumeRequest_FreshStart`. Confirm the
  metadata-only case fails with the discarded ID. Gate both token assignments
  with `req.RecoveryAction != RecoveryActionFreshStart`. Keep previous execution
  and persistent metadata handling, SSH filtering and prompt rules. Delivery
  identity can clear `ReplaceNativeConversation` without a predecessor.
- Extend the replacement fixture with `TestRecoverSessionFreshStartAfterReset`.
  Seed waiting after reset, prior provider identity, no live agent or running
  row, persisted old ID and no pending submission. Use the existing synchronous
  branch for fresh starts with waiting `resumeInitialState` and no required
  native restore. Keep bounded cancellation, exact execution cleanup, credential
  restoration and attempt-guarded rollback. Preserve established failure
  callbacks for auth and dispatch ownership. Leave initial replay unchanged.

## Out of scope

No migration, settings unlock, new provider protocol or rendered changes.

## Acceptance

- Fresh start sends no discarded ID or unsolicited prompt. Ordinary resume
  keeps eligible tokens and history continuation keeps its composed prompt.
- A failed waiting launch returns the cause and restores waiting without manual
  Stop. A concurrent cancellation or successor retains ownership.
- Successful replacement advances the generation once and only its new ID
  is used on subsequent resume.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/executor/fresh_start.go",
    "apps/backend/internal/orchestrator/executor/executor_fresh_start_test.go",
    "apps/backend/internal/orchestrator/event_handlers.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_test.go",
    "apps/backend/internal/orchestrator/executor/executor_delivery_identity.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/resume_started_wait.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/fresh_start_replacement_generation_test.go",
    "apps/backend/internal/orchestrator/ceiling_auth_retry_test.go"
  ],
  "scenarios": [
    {
      "id": "tokens",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.2"
      ],
      "owner": "01-recover",
      "setup": "Waiting session with ACP metadata alone, route plus metadata, surviving running token or no identity",
      "action": "Build fresh and ordinary requests and compare continuation",
      "expected": "Fresh has empty ID and description, resume retains precedence and continuation retains prompt",
      "check": "Go executor request capture",
      "surfaces": []
    },
    {
      "id": "replacement",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.2"
      ],
      "owner": "01-recover",
      "setup": "Reload waiting reset failure without a running row with and without a predecessor",
      "action": "Recover fresh, publish replacement and reopen",
      "expected": "No native load, one new generation, only new ID reusable",
      "check": "Go recovery service and repository assertions",
      "surfaces": []
    },
    {
      "id": "failure",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.5"
      ],
      "owner": "01-recover",
      "setup": "Waiting reset failure with stale provider identity and no running record",
      "action": "Fail process startup during fresh recovery",
      "expected": "Ordinary startup fault returns the cause and restores waiting. Shutdown interruption cleans up without projecting a startup fault.",
      "check": "Go recovery service and repository assertions",
      "surfaces": []
    },
    {
      "id": "superseded",
      "ac": [
        "AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.5"
      ],
      "owner": "01-recover",
      "setup": "Hold startup while cancellation or successor takes ownership",
      "action": "Release failing startup",
      "expected": "New owner and its runtime survive stale rollback",
      "check": "Go recovery service and repository assertions",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the focused checks before and after the change. Record the failing assertion
and final output for each scenario. The highest risk is apparent success while
loading a discarded ID. Inspect the captured request before simulating readiness.
For failure, release a blocked process start with a sentinel error, assert the
caller finishes within five seconds without Stop and reload the row. Check
that shutdown interruption leaves the startup state and error history intact. Repeat
with cancellation and a newer attempt installed before release. Check cleanup
targets only the obsolete execution. Reopen persisted state after successful
replacement and assert no duplicate prompt or generation. API and UI share
the recovery service. No scheduler or queue policy changes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/orchestrator/executor -run '^Test(ApplyRunningRecordToResumeRequest_|InterruptedStartupProjection)')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/orchestrator -run '^Test(RecoverSessionFreshStart|FreshStartAfterAuthBootstrapFailure|FreshStartSessionCreated)')
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/executor/executor_fresh_start_test.go`
- `apps/backend/internal/orchestrator/executor/fresh_start.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/fresh_start_replacement_generation_test.go`

## Dependencies

None.

## Risks

Do not infer ownership from STARTING alone. Guard rollback by attempt identity.
If the injected failure already settles, isolate the stale execution or missing
projection case before changing startup behavior.

## Parallelism

sequential

## Inputs

Use the linked recovery protocol and session identity sections, existing
continuation test and replacement generation fixture.

## Results

The executor baseline forwarded old metadata and route IDs. The initial
running-token control also needed a matching profile. The service baseline
logged the injected bootstrap error and stayed in readiness polling until
interrupted after 32 seconds. Synchronous startup alone let the generic launch
handler overwrite waiting with FAILED. Returning the already handled error
preserved rollback. The fixture now uses the real resume attempt ID for
provider events and the running row for execution ownership.

Both commands in Verification passed on the working tree. The first covers
tokens and the second covers replacement, failure and supersession, including
the existing auth dispatch retry. Formatting and `git diff --check` passed.
The fake provider and SQLite exercise service behavior without a browser.

PR review identified a shutdown interruption case. The new service regression
failed on the original branch because it restored waiting during shutdown.
After routing interruption through shared cleanup, both focused Go commands
passed again. Earlier receipts apply to the original implementation.

```json
[
  {
    "id": "tokens",
    "attempt": 1,
    "revision": "d6a48f3b1afa+dirty",
    "digest": "e1631ebd6660a871a0d092439eb72d2fc99f19ffe007dc2e505e01ffbd8da03a",
    "observed": "Fresh start omitted metadata, route and running IDs. Ordinary resume and continuation preserved their respective identity and prompt rules.",
    "evidence": [
      "~/.cache/kdev-control/runs/6252-fresh-start/tokens.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6252-fresh-start/tokens.log": "92d2ad5ba4bf2e3d6e1061eb56e29b13e2a0b1668ac568ab530cab640990f741"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 1,
    "revision": "d6a48f3b1afa+dirty",
    "digest": "e1631ebd6660a871a0d092439eb72d2fc99f19ffe007dc2e505e01ffbd8da03a",
    "observed": "First and replacement launches sent no old ID or prompt. Duplicate session creation kept generation 1 or 2 respectively. After runtime deletion the ACP mirror held only the new ID.",
    "evidence": [
      "~/.cache/kdev-control/runs/6252-fresh-start/service.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6252-fresh-start/service.log": "2e1a725ddbbf02bcb7856d3588d8087005e858a665b8b3671c3b9193717eaedf"
    },
    "verdict": "pass"
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "d6a48f3b1afa+dirty",
    "digest": "e1631ebd6660a871a0d092439eb72d2fc99f19ffe007dc2e505e01ffbd8da03a",
    "observed": "A rejected process start returned the provider cause within the deadline, persisted it with WAITING_FOR_INPUT and cleaned up the candidate.",
    "evidence": [
      "~/.cache/kdev-control/runs/6252-fresh-start/service.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6252-fresh-start/service.log": "2e1a725ddbbf02bcb7856d3588d8087005e858a665b8b3671c3b9193717eaedf"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded",
    "attempt": 1,
    "revision": "d6a48f3b1afa+dirty",
    "digest": "e1631ebd6660a871a0d092439eb72d2fc99f19ffe007dc2e505e01ffbd8da03a",
    "observed": "Cancellation and a newer STARTING attempt survived a stale failure. Only the candidate was stopped.",
    "evidence": [
      "~/.cache/kdev-control/runs/6252-fresh-start/service.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6252-fresh-start/service.log": "2e1a725ddbbf02bcb7856d3588d8087005e858a665b8b3671c3b9193717eaedf"
    },
    "verdict": "pass"
  },
  {
    "id": "tokens",
    "attempt": 2,
    "resolution": "Reran on the shutdown fixup after the original receipt was superseded.",
    "revision": "e8cdda821107+dirty",
    "digest": "3c280c7b2c8ab1fea17ce0d7cdaeb38b0ecd54785a08d986e8488aa55425a512",
    "observed": "Fresh start omitted metadata, route and running IDs. Ordinary resume and continuation preserved their respective identity and prompt rules.",
    "evidence": [
      "~/.cache/kdev-control/runs/6258-fixup/executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6258-fixup/executor.log": "f36a4ea5c3f73ee834204c9124383339410159499acd939dc489c8042ccd7102"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 2,
    "resolution": "Reran on the shutdown fixup after the original receipt was superseded.",
    "revision": "e8cdda821107+dirty",
    "digest": "3c280c7b2c8ab1fea17ce0d7cdaeb38b0ecd54785a08d986e8488aa55425a512",
    "observed": "First and replacement launches sent no old ID or prompt. Duplicate session creation kept generation 1 or 2 respectively. After runtime deletion the ACP mirror held only the new ID.",
    "evidence": [
      "~/.cache/kdev-control/runs/6258-fixup/orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6258-fixup/orchestrator.log": "30b373fc5ec0778755bd07c7f24181fcbfc0c357ef57809f96989e4c41dfb038"
    },
    "verdict": "pass"
  },
  {
    "id": "failure",
    "attempt": 2,
    "resolution": "Reran on the shutdown fixup after the original receipt was superseded.",
    "revision": "e8cdda821107+dirty",
    "digest": "3c280c7b2c8ab1fea17ce0d7cdaeb38b0ecd54785a08d986e8488aa55425a512",
    "observed": "A rejected process start returned the provider cause within the deadline, persisted it with WAITING_FOR_INPUT and cleaned up the candidate. Shutdown interruption used shared cleanup and preserved the startup state and error history.",
    "evidence": [
      "~/.cache/kdev-control/runs/6258-fixup/orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6258-fixup/orchestrator.log": "30b373fc5ec0778755bd07c7f24181fcbfc0c357ef57809f96989e4c41dfb038"
    },
    "verdict": "pass"
  },
  {
    "id": "superseded",
    "attempt": 2,
    "resolution": "Reran on the shutdown fixup after the original receipt was superseded.",
    "revision": "e8cdda821107+dirty",
    "digest": "3c280c7b2c8ab1fea17ce0d7cdaeb38b0ecd54785a08d986e8488aa55425a512",
    "observed": "Cancellation and a newer STARTING attempt survived a stale failure. Only the candidate was stopped.",
    "evidence": [
      "~/.cache/kdev-control/runs/6258-fixup/orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6258-fixup/orchestrator.log": "30b373fc5ec0778755bd07c7f24181fcbfc0c357ef57809f96989e4c41dfb038"
    },
    "verdict": "pass"
  }
]
```
