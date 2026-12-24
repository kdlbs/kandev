---
id: "09-run-visibility-authorization"
specification_version: 1
title: "Authorize terminal run details by workspace"
status: done
wave: 9
depends_on:
  - "08-setup-cleanup-recovery"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-003
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.5
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 09: Authorize terminal run details by workspace

## Summary

Authorize terminal setup runs against their stored workspace before returning
launch or cleanup errors, even after their ephemeral task has been deleted.
Keep repository visibility checks when the task still exists.

## In scope

- Workspace authorization for failed runs and finished runs with cleanup errors.
- Tests for denied callers, permitted callers after task deletion, and repository filtering while present.

## Out of scope

- Changing executor profile access or repository authorization rules.

## Acceptance

- A caller without workspace read scope sees no failed or cleanup-error run.
- A permitted caller sees task-independent run details after task deletion; existing repository checks still apply to present tasks.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/environmentsetup/service.go","apps/backend/internal/environmentsetup/service_terminal_run_visibility_test.go","apps/backend/internal/environmentsetup/service_test.go","docs/specs/executors/requirements/environment-setup.md","docs/specs/executors/system-design/environment-setup.md"],"scenarios":[{"id":"terminal-run-workspace-authorization","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-003.5"],"owner":"09-run-visibility-authorization","risk":"high","cadence":"early","setup":"Read a failed run and a finished run with cleanup_error under denied and permitted workspace scopes, with task present and deleted.","action":"Load the profile setup snapshot.","expected":"Denied callers receive no terminal run details; permitted callers retain task-independent run details after deletion, while present repository records remain filtered.","check":"Run environment setup snapshot authorization tests under the race detector.","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/environmentsetup -run '^TestEnvironmentSetupSnapshot(TerminalRun(RequiresWorkspaceRead|AfterTaskDeletion|KeepsRepositoryFiltering)|HidesInaccessibleCheckStepsAndActiveRun)$' -count=1)
```

## Files likely touched

- `apps/backend/internal/environmentsetup/service.go`
- `apps/backend/internal/environmentsetup/service_test.go`
- `docs/specs/executors/requirements/environment-setup.md`
- `docs/specs/executors/system-design/environment-setup.md`

## Dependencies

Task 08.

## Risks

- Workspace access does not bypass repository filtering while a task remains.

## Parallelism

`sequential`

## Inputs

- `AC-EXECUTORS-ENVIRONMENT-SETUP-003.5`.
- Existing terminal-run snapshot and inaccessible-repository tests.

## Results

Workspace authorization and repository filtering regressions passed under the race detector.

```json
[
  {
    "id": "terminal-run-workspace-authorization",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "82ab02ff62c6f80c2ae947b0d96244aa4057189ab77029dec32acedd252dcd03",
    "observed": "Workspace-read authorization tests passed for failed and cleanup-error runs. Permitted callers can still read terminal details after task deletion, and repository visibility remains enforced while the task exists.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e"
    }
  },
  {
    "id": "terminal-run-workspace-authorization",
    "attempt": 2,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "8d2fc4725539f5e2af9402219592b18299717092c6d740d12ede9d6b96721b0b",
    "observed": "Focused backend race tests passed for workspace authorization on terminal setup runs.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks."
  },
  {
    "id": "terminal-run-workspace-authorization",
    "attempt": 3,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "1a51c950da5acdeba1612c819d18adc212bbb9b1b10fc77f879322528c0cd5da",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "terminal-run-workspace-authorization",
    "attempt": 4,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "3ed29b9d4c44467fcf53663c95a981e395937e89ada9b7d2b784a14a205e15ec",
    "observed": "Full environment setup package race tests passed with cases for workspace-read denial, task-independent details after task deletion, and repository filtering while a task remains.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task04-08-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-backend-race.log": "9a1d48083768903437e3a6883c223cae7d99690ffe471bba49a344492c363c6b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task04-08-backend-race.log": "d7f7baf6e0b779f1b52ebbf03ba3b9a184c07009e51fffc417f3cf3ff786c104"
    },
    "resolution": "Rebound terminal-run authorization proof to the finalized package inputs."
  }
]
```
