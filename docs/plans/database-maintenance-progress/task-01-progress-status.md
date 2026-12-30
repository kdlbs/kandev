---
id: "01-progress-status"
specification_version: 1
title: "Report maintenance progress"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8
system_design:
  - ../../specs/system-page/system-design/database-maintenance-progress.md
---

# Task 01: Report maintenance progress

## Summary

A reusable registry keeps the state, counts, percentage, and time left of each
maintenance operation. Delivery cleanup is the first one that reports to it. A
read endpoint returns all operations from memory.

## In scope

- `maintenance.Registry` and `Operation`, with the four states and the 30-second threshold.
- `Options.Progress` in the delivery retention worker.
- `Options.Backlog` and the repository count for SQLite and PostgreSQL.
- `GET /api/v1/system/database/maintenance` and its connection in `main.go`.

## Out of scope

- All web changes and documentation (task 02).
- Reports from other operations, and changes to `jobs.Tracker`.
- Pass timing, batch sizes, and removal rules.

## Acceptance

- A run moves through `checking`, `running`, `waiting`, and `idle` as designed, and a retry keeps its start time.
- A second operation works with only a `Register` call and does not affect the first.
- The count matches the positions that cleanup later processes, and its plan does not scan the inbox.
- The endpoint returns every registered operation to a member without a database read.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/system/maintenance/progress.go",
    "apps/backend/internal/system/maintenance/progress_test.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/system_routes_test.go",
    "apps/backend/internal/task/deliveryretention/worker.go",
    "apps/backend/internal/task/deliveryretention/worker_progress_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_backlog.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_backlog_test.go"
  ],
  "scenarios": [
    {
      "id": "progress-states",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8"
      ],
      "owner": "01-progress-status",
      "setup": "Use a fake clock and two registered operations.",
      "action": "Start and report on one before and after 30 seconds, wait, report, and finish. Then run the other one.",
      "expected": "checking before 30 seconds, then running, waiting with the same start time, running, and idle with no start time. A short run never reports running. The other operation does not change until its own calls.",
      "check": "TestProgressStates",
      "surfaces": []
    },
    {
      "id": "progress-estimate",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2"
      ],
      "owner": "01-progress-status",
      "setup": "Report remaining counts that fall, grow, and are nil, including nil on the first report.",
      "action": "Read progress after each report.",
      "expected": "The percentage never decreases and stays at or below 99. A first nil gives null values. A later nil uses the previous count.",
      "check": "TestProgressEstimate",
      "surfaces": []
    },
    {
      "id": "delivery-cleanup-reports",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6"
      ],
      "owner": "01-progress-status",
      "setup": "Use a fake repository that continues, fails once, is busy once, then finishes, and count the backlog calls.",
      "action": "Run passes until idle, then one ordinary idle pass.",
      "expected": "The operation runs, waits, resumes with the same start time, and finishes. The backlog is read once per pass of the run and never for an ordinary idle pass.",
      "check": "TestDeliveryRetentionReportsProgress",
      "surfaces": []
    },
    {
      "id": "backlog-count",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6"
      ],
      "owner": "01-progress-status",
      "setup": "Seed streams expired by age, expired by newer events, recent only, blocked at the next position, and fully retired.",
      "action": "Count, run cleanup to idle, and count again. Read the SQLite query plan.",
      "expected": "The first count equals the processed records and the second is zero. The plan has no inbox scan.",
      "check": "TestCountExpiredAgentDeliveryPositions on SQLite and PostgreSQL",
      "surfaces": []
    },
    {
      "id": "status-route",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8"
      ],
      "owner": "01-progress-status",
      "setup": "Register system routes with two operations, and again with none.",
      "action": "Read the endpoint as a member.",
      "expected": "Both operations in registration order with only the designed fields, and an empty list with none.",
      "check": "TestMaintenanceProgressRoute",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a count that disagrees with what cleanup processes, so
the bar stalls or jumps. `backlog-count` compares the two directly. PostgreSQL
cases need the repository's existing PostgreSQL test environment. Without it they
skip, and the hosted PostgreSQL job must supply the proof.

```bash
(cd apps/backend && go test -trimpath -race ./internal/system/maintenance ./internal/task/deliveryretention)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run '^(TestCountExpiredAgentDeliveryPositions|TestDeliveryRetentionWorkerRepository)$')
(cd apps/backend && go test -trimpath ./internal/system -run '^TestMaintenanceProgressRoute$')
(cd apps/backend && go build ./cmd/kandev)
```

## Files likely touched

The files in the scenario inputs.

## Dependencies

None.

## Risks

- The registry is read during passes. The race test covers it.
- The count must use the same expiry rule as cleanup, or the two drift apart.

## Parallelism

`sequential`

## Inputs

- System design: Progress registry, Delivery cleanup, Endpoint.
- `agentDeliveryReceiptFrontierQuery` and `agentDeliveryExpiryWindow` for the due rule.

## Results

PostgreSQL cases skipped, because no test database is configured. The hosted job must prove them.

A real cleanup of 600,000 synthetic records in a disposable instance matched the
reported counts, including a restart during the run. The first real run showed
that scans of kept receipts counted as a run. That is fixed and has a regression test.

```json
[
  {
    "id": "progress-states",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "c95c4fbc3861e44a3b1ca6140c2cbf8dd5af67d69a0cfda32c78b350139094ed",
    "observed": "States, retry start time and a second operation behave as designed",
    "evidence": [
      "apps/web/.pr-assets/evidence/go-progress.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/go-progress.log": "f85ae6fba74a0c347cad5cd9682bb898e219ca3418a27a3ac90deea8f14b8755"
    },
    "verdict": "pass"
  },
  {
    "id": "progress-estimate",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "c95c4fbc3861e44a3b1ca6140c2cbf8dd5af67d69a0cfda32c78b350139094ed",
    "observed": "Percentage never falls, stays at or below 99, and is null for unmeasured or empty counts",
    "evidence": [
      "apps/web/.pr-assets/evidence/go-progress.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/go-progress.log": "f85ae6fba74a0c347cad5cd9682bb898e219ca3418a27a3ac90deea8f14b8755"
    },
    "verdict": "pass"
  },
  {
    "id": "delivery-cleanup-reports",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "c95c4fbc3861e44a3b1ca6140c2cbf8dd5af67d69a0cfda32c78b350139094ed",
    "observed": "Runs, waits, resumes and finishes; scans of kept rows alone do not start a run",
    "evidence": [
      "apps/web/.pr-assets/evidence/go-progress.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/go-progress.log": "f85ae6fba74a0c347cad5cd9682bb898e219ca3418a27a3ac90deea8f14b8755"
    },
    "verdict": "pass"
  },
  {
    "id": "backlog-count",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "c95c4fbc3861e44a3b1ca6140c2cbf8dd5af67d69a0cfda32c78b350139094ed",
    "observed": "SQLite count equals processed rows and its plan does not scan the inbox. PostgreSQL skipped: no test database",
    "evidence": [
      "apps/web/.pr-assets/evidence/go-backlog.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/go-backlog.log": "d4b49f49caba69797b805f070e5e37fa7711fd5404debd86db8e753838090ec2"
    },
    "verdict": "pass"
  },
  {
    "id": "status-route",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "c95c4fbc3861e44a3b1ca6140c2cbf8dd5af67d69a0cfda32c78b350139094ed",
    "observed": "Members read all operations in registration order",
    "evidence": [
      "apps/web/.pr-assets/evidence/go-system.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/go-system.log": "4e2158b0b30c88a73f3044997a79cd79ed1d0a64f94327d8739146e2eb91c9c4"
    },
    "verdict": "pass"
  }
]
```
