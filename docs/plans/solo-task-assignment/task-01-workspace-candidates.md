---
id: "01-workspace-candidates"
specification_version: 1
title: "List eligible task owners"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-HUMAN-ASSIGNEE-001
system_design:
  - ../../specs/tasks/system-design/human-assignee.md
acceptance_criteria:
  - AC-TASKS-HUMAN-ASSIGNEE-001.10
---

# Task 01: List eligible task owners

## Summary

Provide the workspace candidate read described in the design. Keep the general directory unchanged.

## In scope

Register the route, reuse reach checks, distinguish lookup errors, and exercise tenant isolation.

## Out of scope

No new preferences, permissions, automatic assignment, agent changes or database changes.

## Acceptance

- Only eligible visible people appear once and writes independently enforce access.
- Denied and failed requests return no identities and no successful empty roster.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/member_handlers.go",
    "apps/backend/internal/task/handlers/task_assignees_test.go",
    "apps/backend/internal/task/service/service_members.go",
    "apps/backend/internal/task/service/service_task_field_updates_test.go"
  ],
  "scenarios": [
    {
      "id": "reach",
      "ac": [
        "AC-TASKS-HUMAN-ASSIGNEE-001.10"
      ],
      "owner": "01-workspace-candidates",
      "setup": "Owner, direct and inherited peers, disabled, unrelated and foreign accounts",
      "action": "Read candidates and submit assignments for eligible and excluded peers",
      "expected": "Only eligible visible people appear once and writes independently enforce access.",
      "check": "TestTaskAssignees/reach compares IDs and write results.",
      "surfaces": []
    },
    {
      "id": "denied",
      "ac": [
        "AC-TASKS-HUMAN-ASSIGNEE-001.10"
      ],
      "owner": "01-workspace-candidates",
      "setup": "Caller outside workspace, then authorized caller with failed directory",
      "action": "Request the list as each caller",
      "expected": "Denied and failed requests return no identities and no successful empty roster.",
      "check": "TestTaskAssignees/denied asserts HTTP status and body.",
      "surfaces": []
    }
  ]
}
```

## Verification

A global directory can expose unrelated people or miss inherited access. Compare results with actual assignment writes in private and inherited workspaces.

Run TestTaskAssignees in handlers/task_assignees_test.go as part of the backend suite. Save test output and sanitized response assertions. This boundary is nonvisual.

```bash
make -C apps/backend test
```

## Files likely touched

- `apps/backend/internal/task/handlers/member_handlers.go`
- `apps/backend/internal/task/handlers/task_assignees_test.go`
- `apps/backend/internal/task/service/service_members.go`
- `apps/backend/internal/task/service/service_task_field_updates_test.go`

## Dependencies

None

## Risks

A global directory can expose unrelated people or miss inherited access. Compare results with actual assignment writes in private and inherited workspaces.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/human-assignee.md) and
[design](../../specs/tasks/system-design/human-assignee.md). See scenario inputs above.

## Results

```json
[
  {
    "id": "reach",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "3ed14288370aac2f7c0e0ec1d4a24f56f3d1235045ba0307a007baf474a01b16",
    "observed": "TestTaskAssignees/reach returned 200 with users [ana bruno carla] total 3: owner, direct member, inherited member, and authenticated caller were deduplicated; disabled, unrelated, and foreign accounts were excluded. Writes accepted ana/bruno/carla and rejected eve/dana/frank without changing the persisted assignee. One workspace read, one member read, one directory read, and no directory-entry lookup calls were observed. Full make test passed with TMPDIR=/dev/shm after default /tmp attempts timed out in the pre-existing sqlite test package; the sqlite package then passed in 442s and one unrelated process flake passed standalone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt": "31298a67b5999e0acd7b4611f42b47cea647c540595b1b907c1a28b2e7ae8303",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt": "24f167e86b5b663f932095fee877a7ad63550576c2d130d06264037b7251608b",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt": "bcdb83c5161241a7cfd9920178318a25725d1174d3b728bec721ffe40034c503",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt": "01863374b085e4a8f6ddb27c00e048bf8e3d4bcc6980718f91f23e411c359216",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt": "8e39765b6c4503dd737fafa29013ecf9816940837a7192b3578699787a1aff6e",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt": "71e1fd066d77b3c209a97b6398bb53b39089ccfc0a1ab5d2d3003de1efef6c2d"
    },
    "verdict": "pass"
  },
  {
    "id": "denied",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "3ed14288370aac2f7c0e0ec1d4a24f56f3d1235045ba0307a007baf474a01b16",
    "observed": "TestTaskAssignees/denied returned 404 {\"error\":\"not found\"} for an outsider and a missing workspace with identical bodies and no users field; a failed directory read and a failed unit-reach read returned 500 {\"error\":\"failed to list task assignees\"} with no identities or internal errors. Denied requests did not enumerate the directory or members. Backend suite passed with TMPDIR=/dev/shm after default /tmp sqlite timeout retries.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt": "31298a67b5999e0acd7b4611f42b47cea647c540595b1b907c1a28b2e7ae8303",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt": "24f167e86b5b663f932095fee877a7ad63550576c2d130d06264037b7251608b",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt": "bcdb83c5161241a7cfd9920178318a25725d1174d3b728bec721ffe40034c503",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt": "01863374b085e4a8f6ddb27c00e048bf8e3d4bcc6980718f91f23e411c359216",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt": "8e39765b6c4503dd737fafa29013ecf9816940837a7192b3578699787a1aff6e",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt": "71e1fd066d77b3c209a97b6398bb53b39089ccfc0a1ab5d2d3003de1efef6c2d"
    },
    "verdict": "pass"
  }
]
```
