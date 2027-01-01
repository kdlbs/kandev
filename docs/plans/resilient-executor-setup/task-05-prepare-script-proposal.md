---
id: "05-prepare-script-proposal"
specification_version: 1
title: "Let a proposal update the prepare script"
status: in_progress
wave: 5
depends_on:
  - "04-propose-from-task"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.6
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.8
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.9
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.10
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
---

# Task 05: Let a proposal update the prepare script

## Summary

A proposal can replace the prepare script. The user reviews the difference and accepts it. A passing clean check then updates the profile.

## In scope

- Tool field, digest, and ownership of the script column migrations on SQLite and PostgreSQL.
- Candidate launch with the proposed script and a strict result.
- Profile update in the activation transaction with conflict detection.
- Difference in the existing review, and partial profile saves.

## Out of scope

- Cleanup script changes and automatic approval.

## Acceptance

- Accepting a proposal updates the profile after the check passes, with no manual editing.
- A failed check, a rejected proposal or a concurrent edit leaves the profile unchanged.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview). Order and grouping are required; spacing is illustrative.

```text
UI-07: Review of a proposal, in the task
| Update spritesv2?                                    |
| Reason written by the agent                          |
| [Prepare script | Shared script | kdlbs/kandev]      |
| |   unchanged line                                 | |
| | + added line                                     | |
| Runs in a clean sandbox first. Saved if it passes.   |
| [Approve and check]  [Request changes]               |
Only changed scripts have a tab.
Phone: same order in the setup panel, buttons stacked.
```

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/environmentsetup/proposals.go",
  "apps/backend/internal/environmentsetup/task_proposals.go",
  "apps/backend/internal/environmentsetup/prepare_script_proposals_test.go",
  "apps/backend/internal/environmentsetup/checks.go",
  "apps/backend/internal/environmentsetup/check_preparation.go",
  "apps/backend/internal/environmentsetup/service.go",
  "apps/backend/internal/orchestrator/executor/environment_setup.go",
  "apps/backend/internal/orchestrator/executor/executor_environment_setup_test.go",
  "apps/backend/internal/mcp/server/environment_setup.go",
  "apps/backend/internal/mcp/handlers/environment_setup.go",
  "apps/backend/internal/mcp/handlers/environment_setup_test.go",
  "apps/backend/internal/task/repository/sqlite/environment_setup.go",
  "apps/backend/internal/task/repository/sqlite/environment_setup_test.go",
  "apps/backend/internal/task/repository/sqlite/environment_setup_postgres_test.go",
  "apps/backend/internal/task/repository/sqlite/environment_setup_runs.go",
  "apps/backend/internal/task/repository/sqlite/environment_setup_checks.go",
  "apps/web/components/task/environment-setup/proposal-review.tsx",
  "apps/web/components/task/environment-setup/setup-script-tabs.tsx",
  "apps/web/components/task/environment-setup/setup-panel.test.tsx",
  "apps/web/lib/api/domains/environment-setup-api.ts",
  "apps/web/app/settings/executors/[profileId]/page.tsx",
  "apps/web/src/locales/en/executors.json",
  "apps/backend/internal/environmentsetup/launch_prepare_script_test.go",
  "apps/web/components/task/environment-setup/proposal-review.test.tsx",
  "apps/web/components/task/environment-setup/use-environment-setup-task.test.ts"
 ],
 "scenarios": [
  {
   "id": "accept",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.8",
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.9"
   ],
   "owner": "05-prepare-script-proposal",
   "setup": "proposal with only a prepare script, and one with other scripts",
   "action": "approve, then pass the check",
   "expected": "check launch uses the proposed text; profile and revision change in one transaction",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "check-fails",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.6",
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.9"
   ],
   "owner": "05-prepare-script-proposal",
   "setup": "proposed script that exits 1 while required steps pass",
   "action": "approve",
   "expected": "check fails, profile unchanged, output returns to the session",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "concurrent-edit",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.10"
   ],
   "owner": "05-prepare-script-proposal",
   "setup": "profile script edited after the proposal and during the check",
   "action": "activate",
   "expected": "prepare_script_changed, nothing activated, user edit kept",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "postgres",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.9",
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.10"
   ],
   "owner": "05-prepare-script-proposal",
   "setup": "PostgreSQL with two connections; previous schema with rows",
   "action": "migrate, edit the script before and during activation, then force an error after the profile write",
   "expected": "a committed edit gives prepare_script_changed; a waiting edit applies after activation; the error leaves profile and revision unchanged",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  },
  {
   "id": "stale-page",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.9"
   ],
   "owner": "05-prepare-script-proposal",
   "setup": "profile page open before activation",
   "action": "save another field",
   "expected": "approved script is kept",
   "check": "Go or Vitest tests listed in Verification",
   "surfaces": []
  }
 ]
}
```

## Verification

Run the block from the repository root.

```bash
(cd apps/backend && go test ./internal/environmentsetup ./internal/mcp/server ./internal/mcp/handlers)
(cd apps/backend && go test ./internal/orchestrator/executor -run EnvironmentSetup)
(cd apps/backend && go test ./internal/task/repository/sqlite -run 'EnvironmentSetup|ExecutorProfile')
# PostgreSQL: set KANDEV_TEST_POSTGRES_DSN to a disposable server. Without it the test skips and proves nothing.
(cd apps/backend && go test -v ./internal/task/repository/sqlite -run PostgresEnvironmentSetup)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment-setup app/settings/executors)
```

## Files likely touched

- `apps/backend/internal/environmentsetup/proposals.go`
- `apps/backend/internal/environmentsetup/task_proposals.go`
- `apps/backend/internal/environmentsetup/task_proposals.go`
- `apps/backend/internal/environmentsetup/prepare_script_proposals_test.go`
- `apps/backend/internal/environmentsetup/checks.go`
- `apps/backend/internal/environmentsetup/check_preparation.go`
- `apps/backend/internal/environmentsetup/service.go`
- `apps/backend/internal/orchestrator/executor/environment_setup.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_setup_test.go`
- `apps/backend/internal/mcp/server/environment_setup.go`
- `apps/backend/internal/mcp/handlers/environment_setup.go`
- `apps/backend/internal/mcp/handlers/environment_setup_test.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup_test.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup_runs.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup_checks.go`
- `apps/web/components/task/environment-setup/proposal-review.tsx`
- `apps/web/components/task/environment-setup/setup-script-tabs.tsx`
- `apps/web/components/task/environment-setup/setup-panel.test.tsx`
- `apps/web/lib/api/domains/environment-setup-api.ts`
- `apps/web/app/settings/executors/[profileId]/page.tsx`
- `apps/web/src/locales/en/executors.json`

## Dependencies

Task 04.

## Risks

- The local PostgreSQL test skips without a server. In CI the cohorts 1, 2 and 3 of the job Backend Postgres (postgres-boot in backend-tests.yml) run this package. Results must cite a pass that did not skip, locally or from that job.
- The prepare script contains checkout and controller start. A strict candidate check is the guard against saving a script that breaks them.
- The rendered review is proved on desktop and phone in Task 10.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "accept",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "35489a177a9a3719f43007da2eae794e79a949f74139a79878ab42a0be8842c4",
    "observed": "The candidate uses the proposed prepare text, and activation updates the profile with revision checks in one transaction; the rollback test keeps the prior profile on failure.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-sqlite-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-environmentsetup.log": "7a7f7da8ad94a650064a64b2cf0003631c0ab15ee107f9d056570a838c5ddee4",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-sqlite-environmentsetup.log": "95579c714da1485dd4ce550aa81a1c11051cfabdf655394f5853255d915bb700",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/task/repository/sqlite -run EnvironmentSetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "check-fails",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "35489a177a9a3719f43007da2eae794e79a949f74139a79878ab42a0be8842c4",
    "observed": "A failed candidate check cleans up, preserves the saved profile and returns warning output to the source session.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-2.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shard-2.log": "82aabb0d5f1a97fd9784ac8dfecc05d9e7164699463e0c0f7ab7e99344c5371b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-environmentsetup.log": "7a7f7da8ad94a650064a64b2cf0003631c0ab15ee107f9d056570a838c5ddee4",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -c -o \"$run_dir/lifecycle-final.test\" ./internal/agent/runtime/lifecycle; then run the exact six disjoint test-binary argv entries in /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
  },
  {
    "id": "concurrent-edit",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "35489a177a9a3719f43007da2eae794e79a949f74139a79878ab42a0be8842c4",
    "observed": "A stale base is rejected before the clean check and the newer saved prepare script is retained.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-sqlite-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-environmentsetup.log": "7a7f7da8ad94a650064a64b2cf0003631c0ab15ee107f9d056570a838c5ddee4",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-sqlite-environmentsetup.log": "95579c714da1485dd4ce550aa81a1c11051cfabdf655394f5853255d915bb700",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/task/repository/sqlite -run EnvironmentSetup"
  },
  {
    "id": "postgres",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "35489a177a9a3719f43007da2eae794e79a949f74139a79878ab42a0be8842c4",
    "observed": "Requires PostgreSQL. KANDEV_TEST_POSTGRES_DSN was unset; the PostgreSQL activation/concurrency test was skipped, so these transaction races are not proven in this run. Evidence is intentionally incomplete and remains open.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/postgres-not-run.txt",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-sqlite-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/postgres-not-run.txt": "22ffddf92d71bd5319920c5dcf4dd2cf22fd03535a693a99970adb7dec3648ab",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-sqlite-environmentsetup.log": "95579c714da1485dd4ce550aa81a1c11051cfabdf655394f5853255d915bb700",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "blocked",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/task/repository/sqlite -run EnvironmentSetup"
  },
  {
    "id": "postgres",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "35489a177a9a3719f43007da2eae794e79a949f74139a79878ab42a0be8842c4",
    "observed": "PostgreSQL 17 on Linux: the prepare script activation and concurrency test passed 30 of 30 runs; all 14 EnvironmentSetup tests passed with no skip.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/postgres-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/postgres-race-30.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/postgres-environmentsetup.log": "38d6d14fd2d81f282007e020989bd07e83c69b48a2f795ee5af49b5131733808",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/postgres-race-30.log": "76da0c863d513e4bc2e32270e0a49c1c1bc25e2662aa2be7ae9bb2362316afbb"
    },
    "verdict": "pass",
    "command": "KANDEV_TEST_POSTGRES_DSN=<disposable server> go test -trimpath -count=1 -v ./internal/task/repository/sqlite -run EnvironmentSetup; repeated with -count=30 -run TestPostgresEnvironmentSetupConflictsAndActivation",
    "resolution": "Ran the skipped tests against a disposable PostgreSQL 17 server on Linux. No code change was needed."
  },
  {
    "id": "stale-page",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "35489a177a9a3719f43007da2eae794e79a949f74139a79878ab42a0be8842c4",
    "observed": "The profile save helper omits an unchanged prepare_script field and includes an edited value, preserving the approved script when another field is saved.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/vitest-environment-setup-profiles.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/vitest-environment-setup-profiles.log": "41c533344a4545f7250574e0a4f6d6da72f0c5e6ffa08bd51fec7fc32718ea3c",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/go-final-lifecycle-shards-summary.txt": "f23ffc1c7d9933f19ca09fa4143c50cc991065570eeb7d32a708c96629d11160"
    },
    "verdict": "pass",
    "command": "pnpm exec vitest run components/settings/environment-setup components/settings/profile-edit components/settings/plugin-executor-profile-dialog.test.tsx components/task/environment-setup app/settings/executors"
  },
  {
    "id": "accept",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "15749a43ee17690764127ec060e759cc60e4ba25554aaa8312f119b90e734974",
    "observed": "Candidate check used the proposed prepare text; activation updated the profile only after passing and rollback retained the old profile on revision-write failure.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log": "360526aa63c622e521c1648018909cef67a6cf9fc3b539ddfa36380d492ee53e",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; active-revision selection",
    "resolution": "Refreshed after candidate-only prepare-script selection and active-revision fencing; activation and stale-field tests were rerun."
  },
  {
    "id": "check-fails",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "15749a43ee17690764127ec060e759cc60e4ba25554aaa8312f119b90e734974",
    "observed": "Candidate prepare failure failed its check and returned bounded warning output; ordinary saved prepare warning remained non-fatal.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "Refreshed after candidate-only prepare-script selection and active-revision fencing; activation and stale-field tests were rerun."
  },
  {
    "id": "concurrent-edit",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "15749a43ee17690764127ec060e759cc60e4ba25554aaa8312f119b90e734974",
    "observed": "Stale prepare base was rejected before check admission and the source session received the changed-script outcome.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log": "360526aa63c622e521c1648018909cef67a6cf9fc3b539ddfa36380d492ee53e",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; active-revision selection",
    "resolution": "Refreshed after candidate-only prepare-script selection and active-revision fencing; activation and stale-field tests were rerun."
  },
  {
    "id": "stale-page",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "15749a43ee17690764127ec060e759cc60e4ba25554aaa8312f119b90e734974",
    "observed": "The profile save helper omitted unchanged prepare_script and included a changed value.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-profile-save-field-vitest.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-profile-save-field-vitest.log": "f24504580ed8c2016cbae9ffac3a50a1163538730aa22213f5e17d66c399018b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker pnpm exec vitest run components/settings/profile-edit/profile-edit-form-helpers.test.ts",
    "resolution": "Refreshed after candidate-only prepare-script selection and active-revision fencing; activation and stale-field tests were rerun."
  },
  {
    "id": "postgres",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "81a76e18f2db491840728cf7fd6693aa4db071e5f46632b61a5d0c9fe4a7335f",
    "observed": "PostgreSQL 17 on Linux: 15 EnvironmentSetup tests passed with no skip, including the changed active revision case; the concurrency test passed 30 of 30 runs.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-t-linux/postgres-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-t-linux/postgres-race-30.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-t-linux/postgres-environmentsetup.log": "6b44bdcc2b41ced529976f08787e623f7b6961fed05443a4d30ffa2b74846ce3",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-t-linux/postgres-race-30.log": "66e5d56ce69477c26b86ae76569e8a84a2d0e1304626557af05f44a96348acf6"
    },
    "verdict": "pass",
    "command": "KANDEV_TEST_POSTGRES_DSN=<disposable server> go test -trimpath -count=1 -v ./internal/task/repository/sqlite -run EnvironmentSetup; repeated with -count=30 -run TestPostgresEnvironmentSetupConflictsAndActivation",
    "resolution": "Reran on PostgreSQL after proposals began to compare the active revision inside the transaction."
  },
  {
    "id": "accept",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "81a76e18f2db491840728cf7fd6693aa4db071e5f46632b61a5d0c9fe4a7335f",
    "observed": "Candidate check used the proposed prepare text; activation updated the profile only after passing and rollback retained the old profile on revision-write failure.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log": "360526aa63c622e521c1648018909cef67a6cf9fc3b539ddfa36380d492ee53e",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; active-revision selection",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "check-fails",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "81a76e18f2db491840728cf7fd6693aa4db071e5f46632b61a5d0c9fe4a7335f",
    "observed": "Candidate prepare failure failed its check and returned bounded warning output; ordinary saved prepare warning remained non-fatal.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-lifecycle-scenario-selection.log": "74dc327932cab5f25280780c96e295c41b7d510a2426a5da1803d7eb0f68e3cc",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; see batch-T-command-manifest.txt, Exact focused lifecycle command",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "concurrent-edit",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "81a76e18f2db491840728cf7fd6693aa4db071e5f46632b61a5d0c9fe4a7335f",
    "observed": "Stale prepare base was rejected before check admission and the source session received the changed-script outcome.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-environmentsetup.log": "a951afeae28145211c28bd25277ec6cd431a0dc16fbe3a5f92edc95e2434e053",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-active-revision-selection.log": "360526aa63c622e521c1648018909cef67a6cf9fc3b539ddfa36380d492ee53e",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath -count=1 -v ./internal/environmentsetup; active-revision selection",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  },
  {
    "id": "stale-page",
    "attempt": 3,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "81a76e18f2db491840728cf7fd6693aa4db071e5f46632b61a5d0c9fe4a7335f",
    "observed": "The profile save helper omitted unchanged prepare_script and included a changed value.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-profile-save-field-vitest.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-final-profile-save-field-vitest.log": "f24504580ed8c2016cbae9ffac3a50a1163538730aa22213f5e17d66c399018b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-scenario-test-index.md": "61d070ac3e5b9c35cb069dbb426f1712081852c67e6bb501de66f27165a2400d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-T-command-manifest.txt": "ec731a75cbcd64cf0e090601378d423a07bd6f40ab766233ea205a96b35f20be"
    },
    "verdict": "pass",
    "command": "TMPDIR=/private/tmp/kdv-507d/worker pnpm exec vitest run components/settings/profile-edit/profile-edit-form-helpers.test.ts",
    "resolution": "The design gained one sentence about the step list header after this run. The Go code and the tests of this scenario did not change, so the recorded run still applies."
  }
]
```
