---
id: "01-history"
specification_version: 1
title: "Read personal usage and store the sort preference"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-REPO-ORDER-001
  - REQ-TASKS-REPO-ORDER-002
acceptance_criteria:
  - AC-TASKS-REPO-ORDER-001.1
  - AC-TASKS-REPO-ORDER-001.2
  - AC-TASKS-REPO-ORDER-001.3
  - AC-TASKS-REPO-ORDER-002.1
system_design:
  - ../../specs/tasks/system-design/repository-picker-order.md
---

# Task 01. Read personal usage and store the sort preference

## Summary

Expose the authenticated user's repository usage for one workspace. Store a validated sort choice with existing portable settings.

## In scope

1. Test the task association query and authorization before adding the read in `RepositoryHandlers`.
2. Implement the [history and identity rules](../../specs/tasks/system-design/repository-picker-order.md#personal-history).
   Use parameterized SQL and the existing repository identity key. Resolve duplicate IDs before the final count.
3. Follow `kanban_sort` through the settings model, sparse update, store, controller, transport and catalog.
   Regenerate both snapshots with `(cd apps/backend && go run ./cmd/settings-catalog)`.

## Out of scope

Rendered controls, provider searches, migrations, new usage writes and any changes to task creation.

## Acceptance

- Return the correct distinct counts and dates for current associations across workflows.
- Enforce caller and workspace isolation, including legacy and synthetic identities.
- Round-trip all three values. Reject invalid writes atomically and preserve unrelated settings.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/claude_notification_fixture.go",
    "apps/backend/internal/system/storage/gocache/cleanup_hot_protection_test.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/repository_usage.go",
    "apps/backend/internal/task/repository/sqlite/repository_usage_test.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/workflow.go",
    "apps/backend/internal/task/repository/sqlite/task_repository.go",
    "apps/backend/internal/task/repository/sqlite/task_repository_replacement.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/service/service_access.go",
    "apps/backend/internal/task/service/repository_usage.go",
    "apps/backend/internal/task/handlers/repository_handlers.go",
    "apps/backend/internal/task/handlers/repository_usage.go",
    "apps/backend/internal/task/handlers/repository_usage_test.go",
    "apps/backend/internal/task/handlers/repository_handlers_test.go",
    "apps/backend/internal/task/handlers/process_handlers_test.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/handlers/handlers_test.go",
    "apps/backend/internal/user/service/user_settings_cas_test.go",
    "apps/backend/internal/user/store/repository_picker_sort_test.go",
    "apps/backend/internal/user/store/sqlite_test.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/cmd/settings-catalog/main.go",
    "apps/web/lib/settings-discovery/contract.generated.json",
    "apps/web/lib/settings-discovery/profile-contract.generated.json"
  ],
  "scenarios": [
    {
      "id": "saved-history",
      "ac": [
        "AC-TASKS-REPO-ORDER-001.1",
        "AC-TASKS-REPO-ORDER-001.2"
      ],
      "owner": "01-history",
      "setup": "Seed two dated tasks across workflows, one archived, two branches on one, an alias, an ephemeral chat and a second repository.",
      "action": "Read, attach to another saved task, roll back a failed addition, edit a title, detach and delete. Read after each transaction.",
      "expected": "Count distinct tasks, preserve dates across edits and rollback, include the new saved link and remove lost contributions.",
      "check": "TestRepositoryUsageSavedTasks in repository_usage_test.go. Compare count and UTC instants to fixed fixtures.",
      "surfaces": []
    },
    {
      "id": "isolation",
      "ac": [
        "AC-TASKS-REPO-ORDER-001.3"
      ],
      "owner": "01-history",
      "setup": "Seed two real creators sharing a workspace, an unrelated workspace and unattributed rows.",
      "action": "Read as each user and a synthetic user. Try another actor parameter, a denied workspace and missing identity.",
      "expected": "Each real caller sees only their own aggregates. Synthetic reads see only local empty actors. Denied reads return no data.",
      "check": "TestRepositoryUsageIdentity in the handler repository_usage_test.go. Inspect status and exact JSON keys and values.",
      "surfaces": []
    },
    {
      "id": "preference",
      "ac": [
        "AC-TASKS-REPO-ORDER-002.1"
      ],
      "owner": "01-history",
      "setup": "Create users A and B without a setting and seed a legacy invalid stored value.",
      "action": "Read defaults, save frequent and alphabetical via HTTP, then recent via WS. Repeat with an invalid token and a concurrent unrelated edit.",
      "expected": "Independent reads after each save reflect all three choices for A only. Defaults resolve to recent. Other fields survive.",
      "check": "TestRepositoryPickerSortRoundTrip in handlers_test.go plus RepositoryPickerSort cases in repository_picker_sort_test.go and user_settings_cas_test.go. Read persisted settings independently.",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is counting another member's tasks in a shared workspace.
Give the other member more uses of a different repository. Compare exact results for both identities.
Keep test output and sanitized readbacks for each nonvisual scenario. Record the database engines exercised.
Use the repository's PostgreSQL fixture when configured. Report any missing coverage.

From the repository root run

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/handlers ./internal/user/handlers ./internal/user/service ./internal/user/store -run 'RepositoryUsage|RepositoryPickerSort|ConcurrentKanbanSortAndPriorityFilterTokensPatchMerge' -count=1)
(cd apps/backend && go run ./cmd/settings-catalog --check)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
git diff --check
```

CI also runs the Go cache cleanup fixture. Verify that both 30-byte files fall in the hour before the 70-byte file. All three must remain within the hot window.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=3 ./internal/system/storage/gocache)
```

The Claude notification test waits for a running follow-up before releasing its mock agent. Keep the foreground tool active until release so the idle timer cannot settle the turn while the browser loads.

```bash
(cd apps/web && pnpm e2e:run --host --project chromium tests/session/claude-notification-recovery.spec.ts --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-claude-notification-recovery.spec.ts --retries=0)
```

## Files likely touched

Start with `apps/backend/internal/task/repository/sqlite/repository_usage.go` and `apps/backend/internal/user/service/service.go`. The scenario inputs list the exact source, fixture and test paths. Reconcile this list with actual edits before recording proof.

## Dependencies

None.

## Risks

Names and assignees are unreliable identity keys. A join on branch rows can inflate counts. Preserve timestamps across database drivers.

## Parallelism

`sequential`

## Inputs

Read the [requirements](../../specs/tasks/requirements/repository-picker-order.md), [design](../../specs/tasks/system-design/repository-picker-order.md) and [plan](plan.md).
Use the source and tests named in Scenarios.

## Results

The initial tests exposed a missing route and a missing default. SQLite passed the saved history tests. PostgreSQL was unavailable during the first run. The integration run used a temporary PostgreSQL 17 database and passed on both engines.

```json
[
  {
    "id": "saved-history",
    "attempt": 1,
    "revision": "a6c2b6791a with working changes",
    "digest": "86d11210bef44df5fe0dac484a2de009fdae2a45fd01ee25d9345acca57cb35b",
    "observed": "SQLite counted current task associations once across aliases and branches. Rollback and title changes preserved dates. Detach and deletion removed the expected contributions.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/history.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/history.txt": "f9cf4e75a051470b62a45249c0e7b14e7973c1503c53ff4e0dac024d8e05bea5"
    }
  },
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "a6c2b6791a with working changes",
    "digest": "86d11210bef44df5fe0dac484a2de009fdae2a45fd01ee25d9345acca57cb35b",
    "observed": "The handler returned one distinct row for each of two members and the synthetic caller. Private workspace reads returned 404 and unauthenticated reads returned 401.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/history.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/history.txt": "f9cf4e75a051470b62a45249c0e7b14e7973c1503c53ff4e0dac024d8e05bea5"
    }
  },
  {
    "id": "preference",
    "attempt": 1,
    "revision": "a6c2b6791a with working changes",
    "digest": "86d11210bef44df5fe0dac484a2de009fdae2a45fd01ee25d9345acca57cb35b",
    "observed": "The three options round-tripped. Invalid updates failed and the concurrent filter change survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/users.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/history.txt": "f9cf4e75a051470b62a45249c0e7b14e7973c1503c53ff4e0dac024d8e05bea5",
      "~/.cache/kdev-control/runs/repository-order-595ede29/users.txt": "fe3fff5ef6f64bb1ba801a268760931edd3f5276f7fcb6d31ad55ea7f2dbb780"
    }
  },
  {
    "id": "saved-history",
    "attempt": 2,
    "resolution": "Rechecked after the approved temporary order change on 2026-12-19.",
    "revision": "a6c2b6791a with temporary picker order",
    "digest": "b1ad48d0ccb7c993376cada7cbaf33145c15df86427921ea13ec5c6e0a3f7bd4",
    "observed": "SQLite counted current task associations once across aliases and branches. Rollback and title changes preserved dates. Detach and deletion removed the expected contributions.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/override/history.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/override/history.txt": "05f926c7d2c9d30a945052ca8bfd588c1fbb63975e20359c8a9a36f0e517c4bc"
    }
  },
  {
    "id": "isolation",
    "attempt": 2,
    "resolution": "Rechecked after the approved temporary order change on 2026-12-19.",
    "revision": "a6c2b6791a with temporary picker order",
    "digest": "b1ad48d0ccb7c993376cada7cbaf33145c15df86427921ea13ec5c6e0a3f7bd4",
    "observed": "The handler returned one distinct row for each of two members and the synthetic caller. Private workspace reads returned 404 and unauthenticated reads returned 401.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/override/history.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/override/history.txt": "05f926c7d2c9d30a945052ca8bfd588c1fbb63975e20359c8a9a36f0e517c4bc"
    }
  },
  {
    "id": "preference",
    "attempt": 2,
    "resolution": "Rechecked after the approved temporary order change on 2026-12-19.",
    "revision": "a6c2b6791a with temporary picker order",
    "digest": "b1ad48d0ccb7c993376cada7cbaf33145c15df86427921ea13ec5c6e0a3f7bd4",
    "observed": "The three options round-tripped. Invalid updates failed and the concurrent filter change survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/override/history.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/override/history.txt": "05f926c7d2c9d30a945052ca8bfd588c1fbb63975e20359c8a9a36f0e517c4bc"
    }
  },
  {
    "id": "saved-history",
    "attempt": 3,
    "resolution": "Rechecked after integration with the unified picker on 2026-12-19.",
    "revision": "6bdcabe338 with repository order",
    "digest": "8ca2bfb2c2ac884568fde23d5e9b0a8369f69debb8e17331b3a6753f4f5e3fae",
    "observed": "SQLite counted current task associations once across aliases and branches. Rollback and title changes preserved dates. Detach and deletion removed the expected contributions.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history-final.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history.txt": "87f54bd742c70da7fad832bda332081fa0ddc85f7f57f20206c46bf3550a4fbd",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/postgres.txt": "e2cc0c58dc010943b83051ca5c37412a6bee9c95a75e58646897159e572395ef",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/cas.txt": "702cc01fc64b586f7605b086996ff363471212fb312d17280d6756c76f060398",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history-final.txt": "09e7761df138883283c8313dc86fb67897f8e202529099414d155607b3408a6b"
    }
  },
  {
    "id": "isolation",
    "attempt": 3,
    "resolution": "Rechecked after integration with the unified picker on 2026-12-19.",
    "revision": "6bdcabe338 with repository order",
    "digest": "8ca2bfb2c2ac884568fde23d5e9b0a8369f69debb8e17331b3a6753f4f5e3fae",
    "observed": "The handler returned one distinct row for each of two members and the synthetic caller. Private workspace reads returned 404 and unauthenticated reads returned 401.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history-final.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history.txt": "87f54bd742c70da7fad832bda332081fa0ddc85f7f57f20206c46bf3550a4fbd",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/postgres.txt": "e2cc0c58dc010943b83051ca5c37412a6bee9c95a75e58646897159e572395ef",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/cas.txt": "702cc01fc64b586f7605b086996ff363471212fb312d17280d6756c76f060398",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history-final.txt": "09e7761df138883283c8313dc86fb67897f8e202529099414d155607b3408a6b"
    }
  },
  {
    "id": "preference",
    "attempt": 3,
    "resolution": "Rechecked after integration with the unified picker on 2026-12-19.",
    "revision": "6bdcabe338 with repository order",
    "digest": "8ca2bfb2c2ac884568fde23d5e9b0a8369f69debb8e17331b3a6753f4f5e3fae",
    "observed": "The three options round-tripped. Invalid updates failed and the concurrent filter change survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history-final.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history.txt": "87f54bd742c70da7fad832bda332081fa0ddc85f7f57f20206c46bf3550a4fbd",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/postgres.txt": "e2cc0c58dc010943b83051ca5c37412a6bee9c95a75e58646897159e572395ef",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/cas.txt": "702cc01fc64b586f7605b086996ff363471212fb312d17280d6756c76f060398",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/history-final.txt": "09e7761df138883283c8313dc86fb67897f8e202529099414d155607b3408a6b"
    }
  },
  {
    "id": "saved-history",
    "attempt": 4,
    "resolution": "Rechecked the review fixes and expanded verification on 2026-12-19.",
    "revision": "4efd60e670 with review fixes",
    "digest": "71f6899bfc2ba1bd8b3d44503a0551f672c95dc6ac41bbe9f30855f489e751a9",
    "observed": "SQLite counted current task associations once across aliases and branches. Rollback and title changes preserved dates. Detach and deletion removed the expected contributions.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history-final.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b"
    }
  },
  {
    "id": "isolation",
    "attempt": 4,
    "resolution": "Rechecked the review fixes and expanded verification on 2026-12-19.",
    "revision": "4efd60e670 with review fixes",
    "digest": "71f6899bfc2ba1bd8b3d44503a0551f672c95dc6ac41bbe9f30855f489e751a9",
    "observed": "The handler returned one distinct row for each of two members and the synthetic caller. Private workspace reads returned 404 and unauthenticated reads returned 401.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history-final.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b"
    }
  },
  {
    "id": "preference",
    "attempt": 4,
    "resolution": "Rechecked the review fixes and expanded verification on 2026-12-19.",
    "revision": "4efd60e670 with review fixes",
    "digest": "71f6899bfc2ba1bd8b3d44503a0551f672c95dc6ac41bbe9f30855f489e751a9",
    "observed": "The three options round-tripped. Invalid updates failed and the concurrent filter change survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history-final.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/fix1/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b"
    }
  },
  {
    "id": "saved-history",
    "attempt": 5,
    "resolution": "Verified the corrected cache fixture and the unchanged repository history inputs.",
    "revision": "9166f6fba4 with the Go cache fixture correction",
    "digest": "7fc5c8345aad99a7c8d2a4e9054a8d19e2533a8dcc02bdd526a2458d5fc1a1ba",
    "observed": "SQLite counted current task associations once across aliases and branches. Rollback and title changes preserved dates. Detach and deletion removed the expected contributions.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history-final.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cache.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cache.txt": "7e40d3a372a6382dde4673b8f7103c3db55874853e1067a10c21c43b10c56b9e"
    }
  },
  {
    "id": "isolation",
    "attempt": 5,
    "resolution": "Verified the corrected cache fixture and the unchanged repository history inputs.",
    "revision": "9166f6fba4 with the Go cache fixture correction",
    "digest": "7fc5c8345aad99a7c8d2a4e9054a8d19e2533a8dcc02bdd526a2458d5fc1a1ba",
    "observed": "The handler returned one distinct row for each of two members and the synthetic caller. Private workspace reads returned 404 and unauthenticated reads returned 401.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history-final.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cache.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cache.txt": "7e40d3a372a6382dde4673b8f7103c3db55874853e1067a10c21c43b10c56b9e"
    }
  },
  {
    "id": "preference",
    "attempt": 5,
    "resolution": "Verified the corrected cache fixture and the unchanged repository history inputs.",
    "revision": "9166f6fba4 with the Go cache fixture correction",
    "digest": "7fc5c8345aad99a7c8d2a4e9054a8d19e2533a8dcc02bdd526a2458d5fc1a1ba",
    "observed": "The three options round-tripped. Invalid updates failed and the concurrent filter change survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history-final.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cache.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/cache-review/cache.txt": "7e40d3a372a6382dde4673b8f7103c3db55874853e1067a10c21c43b10c56b9e"
    }
  },
  {
    "id": "saved-history",
    "attempt": 6,
    "resolution": "Checked the notification fixture on desktop and phone. Repository history behavior is unchanged.",
    "revision": "85009e467d with notification fixture synchronization",
    "digest": "f9669977cf604d13de61f86107a3de9fb6ac397550b8424a37e41a7521f2bd56",
    "observed": "SQLite counted current task associations once across aliases and branches. Rollback and title changes preserved dates. Detach and deletion removed the expected contributions.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history-final.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cache.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/mock.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/desktop-notifications.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/phone-notifications.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cache.txt": "7e40d3a372a6382dde4673b8f7103c3db55874853e1067a10c21c43b10c56b9e",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/mock.txt": "d16eeebf89569763ae286eff0cc158efafc87a765cd9f2f75b53823df82b3f9d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/desktop-notifications.txt": "790aff4aede77d41763a4fb07e26d3ffa2917bd4fd6757fa40512135bcb643b4",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/phone-notifications.txt": "5449a7f26f849581e34d4d481dbfbf06ae0fcf9f993f8c9477f922e1b20c57f6"
    }
  },
  {
    "id": "isolation",
    "attempt": 6,
    "resolution": "Checked the notification fixture on desktop and phone. Repository history behavior is unchanged.",
    "revision": "85009e467d with notification fixture synchronization",
    "digest": "f9669977cf604d13de61f86107a3de9fb6ac397550b8424a37e41a7521f2bd56",
    "observed": "The handler returned one distinct row for each of two members and the synthetic caller. Private workspace reads returned 404 and unauthenticated reads returned 401.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history-final.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cache.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/mock.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/desktop-notifications.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/phone-notifications.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cache.txt": "7e40d3a372a6382dde4673b8f7103c3db55874853e1067a10c21c43b10c56b9e",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/mock.txt": "d16eeebf89569763ae286eff0cc158efafc87a765cd9f2f75b53823df82b3f9d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/desktop-notifications.txt": "790aff4aede77d41763a4fb07e26d3ffa2917bd4fd6757fa40512135bcb643b4",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/phone-notifications.txt": "5449a7f26f849581e34d4d481dbfbf06ae0fcf9f993f8c9477f922e1b20c57f6"
    }
  },
  {
    "id": "preference",
    "attempt": 6,
    "resolution": "Checked the notification fixture on desktop and phone. Repository history behavior is unchanged.",
    "revision": "85009e467d with notification fixture synchronization",
    "digest": "f9669977cf604d13de61f86107a3de9fb6ac397550b8424a37e41a7521f2bd56",
    "observed": "The three options round-tripped. Invalid updates failed and the concurrent filter change survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/postgres.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cas.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history-final.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cache.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/mock.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/desktop-notifications.txt",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/phone-notifications.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history.txt": "a795dd447024294b235f96327fa691d86f7459783702071d74c3522bf819d97f",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/postgres.txt": "a0845dccee80a55707646c595a403829be85c77a58344c3cf00a1e85a1d5be3d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cas.txt": "bba5564c7d8e6b2bd2118b09520014944d1d20fcfa85c33020c7ea410b550ce1",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/history-final.txt": "1bb9c18660edb94441ecc37f753f14e2c9e99ca1ab0346976e86d523b1ecea2b",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/cache.txt": "7e40d3a372a6382dde4673b8f7103c3db55874853e1067a10c21c43b10c56b9e",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/mock.txt": "d16eeebf89569763ae286eff0cc158efafc87a765cd9f2f75b53823df82b3f9d",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/desktop-notifications.txt": "790aff4aede77d41763a4fb07e26d3ffa2917bd4fd6757fa40512135bcb643b4",
      "~/.cache/kdev-control/runs/repository-order-595ede29/pr/mock-review/phone-notifications.txt": "5449a7f26f849581e34d4d481dbfbf06ae0fcf9f993f8c9477f922e1b20c57f6"
    }
  }
]
```
