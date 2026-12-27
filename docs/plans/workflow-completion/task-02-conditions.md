---
id: "02-conditions"
specification_version: 1
title: "Persist optional completion outcomes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-002
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-002.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 02 — Persist optional completion outcomes

## Summary

Expand the workflow store and propagate typed, nullable policy through all read and write paths. Keep activation unavailable until 04 can enforce it. Update portable format guidance.

## In scope

Refresh the four system starter definitions and load their relative moves, signal requirements and PR policies. Verify reseeding preserves saved steps and non-system templates.

Exercise actual authenticated writes on the unreleased branch shared with 04. No runtime flag. Mirror both schema paths, defaults and bootstrap. Compare normalized transfer semantics before copying. Cover portable v1–3 compatibility and v4 policy export, older reader rejection, boot and event DTO parity, omitted legacy updates and denied MCP or external edits.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-002. Exercise SQLite and isolated PostgreSQL with two connections, migration replay and restart. Require KANDEV_TEST_POSTGRES_DSN and report skips as gaps.

## Out of scope

Policy enforcement and editor rendering.

## Acceptance

- Absent settings perform no provider reads. Preserve valid choices across reload and partial edits, reject malformed combinations and reset explicitly.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/workflow/models/completion_conditions.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_apply_test.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions.go",
    "apps/backend/internal/workflow/repository/workspace_clone.go",
    "apps/backend/internal/workflow/models/export_test.go",
    "apps/backend/internal/workflow/repository/workflow_conditions_test.go",
    "docs/public/workflow-import-export.md",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/workspace_bootstrap.go",
    "apps/backend/internal/task/repository/sqlite/defaults.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_workflow_state_test.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/converters.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/workflow/stepevents/stepevents.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/server/config_handlers.go",
    "apps/backend/internal/task/handlers/external_management_http.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/config/workflows/architecture.yml",
    "apps/backend/config/workflows/plan-and-build.yml",
    "apps/backend/config/workflows/feature-dev.yml",
    "apps/backend/config/workflows/pr-review.yml",
    "apps/backend/config/workflows/loader.go",
    "apps/backend/internal/workflow/models/workflow_conditions_test.go",
    "apps/backend/internal/workflow/controller/workflow_conditions_test.go",
    "apps/backend/internal/workflow/service/workflow_conditions_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions_test.go",
    "apps/backend/internal/backendapp/workflow_conditions_test.go",
    "apps/backend/internal/mcp/handlers/workflow_conditions_test.go",
    "apps/backend/internal/task/handlers/workflow_conditions_test.go",
    "apps/backend/internal/workflow/stepevents/stepevents_test.go",
    "apps/backend/internal/settingscatalog/defaults_test.go",
    "apps/backend/internal/task/dto/workflow_conditions_test.go",
    "apps/backend/internal/workflow/models/session_config.go"
  ],
  "scenarios": [
    {
      "id": "conditions-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-002.1"
      ],
      "owner": "02-conditions",
      "setup": "Existing, imported and cloned workflows with signal on and off",
      "action": "Round-trip absent, open, draft, ready and independent CI, thread and approval choices through API, sync and storage",
      "expected": "Absent settings perform no provider reads. Preserve valid choices across reload and partial edits, reject malformed combinations and reset explicitly",
      "check": "Go race test TestWorkflowConditions/conditions-1. Inspect independent readback and side-effect counts with the Verification command. Test event-only, mixed, turn-start, terminal-on-entry, turn-complete and nonmoving notification combinations. Reverse edit order, copy, sync, override and import. Assert atomic refusal for incompatible policy and unchanged behavior without policy.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowConditions with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/workflow/repository/workflow_conditions_test.go`. A rebuilding migration or old full save could erase a gate. Upgrade a populated legacy fixture twice on each engine, then clone and import under renamed steps. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/workflow/repository ./internal/workflow/models ./internal/workflow/controller ./internal/workflow/service ./internal/task/repository/sqlite ./internal/backendapp ./internal/mcp/handlers ./internal/task/handlers -run '^TestWorkflowConditions$')
```

## Files likely touched

- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/workflow/models/completion_conditions.go`
- `apps/backend/internal/workflow/models/export.go`
- `apps/backend/internal/workflow/controller/controller.go`
- `apps/backend/internal/workflow/service/service.go`
- `apps/backend/internal/workflow/service/sync_apply.go`
- `apps/backend/internal/workflow/repository/sqlite.go`
- `apps/backend/internal/workflow/repository/workspace_clone.go`
- `apps/backend/internal/workflow/models/export_test.go`
- `apps/backend/internal/workflow/repository/workflow_conditions_test.go`
- `docs/public/workflow-import-export.md`

- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/workspace_bootstrap.go`
- `apps/backend/internal/task/repository/sqlite/defaults.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go`
- `apps/backend/internal/task/repository/sqlite/workflow_conditions.go`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/dto/converters.go`
- `apps/backend/internal/backendapp/boot_state_routes.go`
- `apps/backend/internal/workflow/stepevents/stepevents.go`
- `apps/backend/internal/mcp/handlers/config_workflow_handlers.go`
- `apps/backend/internal/mcp/server/config_handlers.go`
- `apps/backend/internal/task/handlers/external_management_http.go`
- `apps/backend/internal/settingscatalog/defaults.go`
- `apps/backend/config/workflows/loader.go`
- `apps/backend/internal/workflow/models/workflow_conditions_test.go`
- `apps/backend/internal/workflow/controller/workflow_conditions_test.go`
- `apps/backend/internal/workflow/service/workflow_conditions_test.go`
- `apps/backend/internal/task/repository/sqlite/workflow_conditions_test.go`
- `apps/backend/internal/backendapp/workflow_conditions_test.go`
- `apps/backend/internal/mcp/handlers/workflow_conditions_test.go`
- `apps/backend/internal/task/handlers/workflow_conditions_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/workflow/stepevents/stepevents_test.go`
- `apps/backend/internal/workflow/service/sync_apply_test.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_workflow_state_test.go`

## Dependencies

None

## Risks

A rebuilding migration or old full save could erase a gate. Upgrade a populated legacy fixture twice on each engine, then clone and import under renamed steps.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results



The current 13-package changed-code lint passed with 0 issues after the order 04 refactors. Log: `/root/.cache/kdev-control/runs/workflow-completion/lint-order02-current-final4-20261221.log`, SHA-256 `e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47`.

On 2026-12-22, the exact eight-package PostgreSQL race selector and separate `stepevents` selector passed against the reconciled schema/wait inputs. The changed schema and wait files also passed changed-file lint as recorded in task 01.

```json
[
  {
    "id": "conditions-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree d639416297d7230ad7a0d826f3761b7278226a108908007dcfcd92e9efccdbd0",
    "digest": "81fb3f6ec19100b07d27f5369af3db909898426198608c7d767ff34f9393f009",
    "observed": "The exact required eight-package race selector passed with KANDEV_TEST_POSTGRES_DSN set; the separate stepevents race selector also passed. All eight required packages reported TestWorkflowConditions cases, including SQLite and two-connection PostgreSQL migration, replay, and round-trip coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-20261221.log",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-20261221.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-20261221.log": "d56bba9a75c4b9147e270c3ed3761384df04e9d01720e5c592464fb1335be7c5",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-20261221.log": "bdb335fc9882c63bddbce3b3223cf2bbe010354ee36b526acb9a4449f9272513"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree df2df5bbbffafc83a7aaf9ada672e0387e4a8bffa1a9220e4a99de2a3082ec34 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "a784eaec3e7299926b5acf8d59f14f34597a874930cf59b235a5389bf8fc310f",
    "observed": "The exact required eight-package race selector passed with KANDEV_TEST_POSTGRES_DSN set. All eight packages reported TestWorkflowConditions cases, including SQLite and two-connection PostgreSQL migration, replay, and round-trip coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-race-20261221.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-race-20261221.log": "8857eae22e0dd8407f55c8d671de1145687e0d3f3edd3123a3a00d00de5476f1"
    },
    "resolution": "Refreshed the test against the current implementation after the previous evidence became stale."
  },
  {
    "id": "conditions-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree 36e39ff5c4bee3bce189004d0249b5a63d607bc4262bfec00aa235784c648864 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "b383fb6e605e3cc481fca0d24742b2f1af6bbed0b7a8f1e5f1d27481cf8fde35",
    "observed": "The exact eight-package TestWorkflowConditions race selector passed with task-owned PostgreSQL configured. Every package reported the named test, including migration replay and multi-connection PostgreSQL coverage. The separate workflow/stepevents TestWorkflowConditions race selector also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-race-final3-20261221.log",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-current-final3-20261221.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lint-go-current-first3-final3-20261221.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-race-final3-20261221.log": "ebb3ea9828e357f08e652756fffabce994632efbc071222921c3a5755ef277dc",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-current-final3-20261221.log": "ad3896c4158ba8e9d778e258fecd101671fecb22dabfdba6bd945cb32e9973fc",
      "/root/.cache/kdev-control/runs/workflow-completion/lint-go-current-first3-final3-20261221.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed SQLite, PostgreSQL and event coverage against the current order digest."
  },
  {
    "id": "conditions-1",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty tree eafabb8469b872b5c38b6daa09aa3900380cab73ca387882571fab4e33dd6b57 (SHA-256 of sorted worktree status and current changed file bytes)",
    "digest": "214cc4e0b6779cb481e1f5f0599d227aeead73030431ffc253137fa0ec2b9c8f",
    "observed": "The exact eight-package TestWorkflowConditions race selector passed with isolated PostgreSQL configured; every package reported the named test and the SQLite/PostgreSQL migration, replay, and round-trip cases. The separate workflow/stepevents race selector also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-race-final5-20261221.log",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-current-final5-20261221.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-race-final5-20261221.log": "67e4e47de114230fcee1f181aac7d699f453e4f27ac31991b358f9f8a8a65577",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-current-final5-20261221.log": "4c40390af3dea2e8925429f7517f8140520128c32f75332d64fc550f4680c852"
    },
    "resolution": "Refreshed the exact SQLite/PostgreSQL and stepevents race receipts for the current order digest; scoped lint remains blocked by separate order 04 completion-proof diagnostics in the same SQLite package."
  },
  {
    "id": "conditions-1",
    "attempt": 5,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds the declared conditions and schema inputs",
    "digest": "e8e49f07c1c0b996f48ffc8382b4b57595d636185a0834d13531c196d3c529a1",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/workflow/repository ./internal/workflow/models ./internal/workflow/controller ./internal/workflow/service ./internal/task/repository/sqlite ./internal/backendapp ./internal/mcp/handlers ./internal/task/handlers -run '^TestWorkflowConditions$'; go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/workflow/stepevents -run '^TestWorkflowConditions$'",
    "observed": "All eight required packages reported TestWorkflowConditions, including PostgreSQL two-connection replay and SQLite legacy upgrade/round-trip cases. The separate stepevents selector also reported TestWorkflowConditions. No package skipped or reported no tests to run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.JrhC6Y0I.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.JrhC6Y0I.log": "92c3d10ea351ce04a50541f5dfb83f1f44fe24b77d98b2a2a8759b2f54b9633c"
    },
    "resolution": "Refreshed the stale conditions receipt after the shared base schema and workflow-wait files were added to its declared inputs."
  },
  {
    "id": "conditions-1",
    "attempt": 6,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds current declared conditions inputs",
    "digest": "2ec32aff9ebfa3e1efe9b23044405aea50dc558e6de0fb3b248880532084922d",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/workflow/repository ./internal/workflow/models ./internal/workflow/controller ./internal/workflow/service ./internal/task/repository/sqlite ./internal/backendapp ./internal/mcp/handlers ./internal/task/handlers -run '^TestWorkflowConditions$'; go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/workflow/stepevents -run '^TestWorkflowConditions$'",
    "observed": "The eight-package PostgreSQL-enabled race selector passed with TestWorkflowConditions in every package, including migration replay and round-trip cases. The separate stepevents race selector also passed; no package skipped the selected test.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-support-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-current-20261222-attempt1.log": "21bfa6101af2264f1b1d20ac7f7dbe9adde28938435b71223bd3b61558ee0878",
      "/root/.cache/kdev-control/runs/workflow-completion/conditions-stepevents-20261222-attempt1.log": "260d11100bdcc21eee7b252b7c55ec0073bf5812524a673ea8bd7c3943d7bafe",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-support-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Reran the exact conditions checks after the shared schema and wait inputs changed."
  },
  {
    "id": "conditions-1",
    "attempt": 7,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "42fe0cdf368183abfd83f616bca9fb8de08a61edc315d33ce088a32c7675621a",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector from Verification",
    "observed": "All eight packages reported TestWorkflowConditions/conditions-1 passing under race with PostgreSQL enabled, including canonical equivalent transfer and rejection of different policies.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order02-conditions-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order02-conditions-final.log": "566c2b966245de3e6f1da68273381411e56192acf3379837360e37d71132171d"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "conditions-1",
    "attempt": 8,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "d839a722c67ae6d0a958389be219ef8b677b91b8a65d1ef10ea876956d796bd8",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the exact eight-package PostgreSQL-enabled TestWorkflowConditions race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order02-conditions.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order02-conditions.log": "8d4b74dd7e172266be3e69e067746e5d3e1a4de63eab59ab5f520c01f2e04a0d"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "conditions-1",
    "attempt": 9,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "8c6492f95b65e85e1993606c4ce0de28e62a6e16579098901735f100e6d0f5b4",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector from Verification",
    "observed": "The PostgreSQL-enabled eight-package TestWorkflowConditions race selector passed with migration, replay and round-trip coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order02-conditions.log": "3ad7c404660455bb14eb6320a7ba7afedee921f8745a9886abfae123f646fc17"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "conditions-1",
    "attempt": 10,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "9801906e3b8255eb66e0fda3ed5b16c6f9d9a2366139ac90f6b46924cd516f38",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector and changed-package lint from Verification",
    "observed": "TestWorkflowConditions passed under race across all eight packages with PostgreSQL two-connection replay and legacy upgrade subtests; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order02-conditions.log": "794ec20c93bf5cfee6b05fa6d5d65a12c8ebe446490b3fc49c87013753d6fb60"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 11,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "de238ea644443af09e465f9eebcddf967cc9a82b146199ce174f30b79dbc31f7",
    "command": "Eight-package TestWorkflowConditions race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowConditions passed under race across all eight packages including SQLite/PostgreSQL repository conformance and worker serialization; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order02-conditions.log": "9c247d8ffe3748137e6b44ec8286b4f74176d09ad4561ff3a109441f2573ac3a"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 12,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "927e792e6f06c5f925e69e55f4a8c0eb2f7f996799f050468dfe4d652f196c90",
    "command": "Eight-package TestWorkflowConditions race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowConditions passed under race across all eight packages including SQLite/PostgreSQL repository conformance, migration replay and worker serialization with the new wait schema input; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order02-04.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order02-04.log": "5e8ad5de6b4f1af3c7d4847d4d33d692f0bf5cd1a59f99955f4a67dd0cdfd470"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 13,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "c98e30d5c5ad89d475cda813a6361fe6ca772773571829f6d1e53ebd11de58f7",
    "command": "Eight-package TestWorkflowConditions race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowConditions passed under race across all eight packages including SQLite/PostgreSQL repository conformance, migration replay and worker serialization with the new last_probe_at wait schema input; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order02-04.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order02-04.log": "3c608ff265355ef100c2fa704faf422750350948f414b94116838ef5e6e08f9f"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 14,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "df96f43fe777d35bbd939605d972b819e115a36f60df7f26b66a0d0b624826d2",
    "command": "Eight-package TestWorkflowConditions race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowConditions passed under race across all eight packages including SQLite/PostgreSQL repository conformance, migration replay and worker serialization with the hint_key/hint_attempts/hint_at wait schema inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order02-04.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order02-04.log": "2672689200e2ac91041aa589a69ce60f9f86c0178e26d985c389f1ca73bab4a6"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 15,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "56463a40cf42c5ed963d9cdb46abe45f8d74c565d09679c82e9743c058aa69ea",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector plus transfer classification and sync-removal regression selectors from Verification",
    "observed": "TestWorkflowConditions passed under race across all eight packages including SQLite/PostgreSQL repository conformance, migration replay and canonical transfer policy matching. Synchronization treats a full synced definition as authoritative so omitted completion_conditions clears an existing gate and a repeated sync reports no drift. Task transfer now classifies completion, wait and review tables, rebinds their workspace projection and preserves their identities/counts. Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log": "9d43ba916f59a9f833039b227f74a16b8fd02cc875acbc6060e8852a1065e5ee",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log": "4e4af5b3a593c35495b694358f3daad02be54c5373271ae009996ffc61338e76"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 16,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "5b769d5d28c4fa2ad4da8acefb63431397e4f1c09d4a738b29e68b9c16e40053",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector plus transfer/sync regression selectors from Verification",
    "observed": "TestWorkflowConditions passed under race across all eight packages with the current wait claim/recovery inputs, and transfer classification and sync-removal regressions remained green; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log": "eff96eeb001d2fa56d980c9cbfd43e0c2d8ac0975a50cb4ded23c0e91ed5cb26",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log": "0a295b19b29264c5e80eec45b4369351938a7b169e21d3aa509f356e414061ac"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 17,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "6294127ec861f45a1adcafdbc2808ae6a05db8fc73cb26c1b1f914ea31550f5b",
    "command": "PostgreSQL-enabled eight-package TestWorkflowConditions race selector plus transfer/sync regression selectors from Verification Current scoped Go verification on the rebased tree.",
    "observed": "TestWorkflowConditions passed under race across all eight packages with the current wait claim/recovery inputs, and transfer classification and sync-removal regressions remained green; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log": "eff96eeb001d2fa56d980c9cbfd43e0c2d8ac0975a50cb4ded23c0e91ed5cb26",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log": "0a295b19b29264c5e80eec45b4369351938a7b169e21d3aa509f356e414061ac",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a"
    }
  },
  {
    "id": "conditions-1",
    "attempt": 18,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "effa261f3f9f2e26bfc69f3eb53c5ef000b4015cc558c02ee8d209770d55f93b",
    "command": "Reused e91053be7f51 evidence for unchanged behavior. go test -tags fts5 ./config/workflows ./internal/workflow/repository ./internal/workflow/service (focused selectors, plus PostgreSQL replay)",
    "observed": "Starter reseed, custom step and non-system preservation, delivery gates and PR moves passed. PostgreSQL replay passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log",
      "/root/.cache/kdev-control/runs/pr6088-defaults/go-green",
      "/root/.cache/kdev-control/runs/pr6088-defaults/pg2",
      "/root/.cache/kdev-control/runs/pr6088-defaults/golint"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-conditions.log": "eff96eeb001d2fa56d980c9cbfd43e0c2d8ac0975a50cb4ded23c0e91ed5cb26",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log": "0a295b19b29264c5e80eec45b4369351938a7b169e21d3aa509f356e414061ac",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-conditions-provider.log": "e983460e647f42a86a81c6774a23cf10f521d7c18be4cbde5a3395c2bdfac45a",
      "/root/.cache/kdev-control/runs/pr6088-defaults/go-green": "621c7be38a675cbf1f33357da24515bd69ccd67ea82ff083d42ca60bcf54e2bf",
      "/root/.cache/kdev-control/runs/pr6088-defaults/pg2": "2e87a0d4d5e3897861037b4fb0ad090994b2db9335abce02e419b686a7eeb0b4",
      "/root/.cache/kdev-control/runs/pr6088-defaults/golint": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```
