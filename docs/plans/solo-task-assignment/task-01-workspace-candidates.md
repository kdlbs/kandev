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
    "apps/backend/internal/backendapp/adapters_user_directory.go",
    "apps/backend/internal/backendapp/adapters_user_directory_test.go",
    "apps/backend/internal/task/handlers/member_handlers.go",
    "apps/backend/internal/task/handlers/task_assignees_test.go",
    "apps/backend/internal/task/service/service_members.go",
    "apps/backend/internal/task/service/service_members_tenancy_review_test.go",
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
    "digest": "d542aa329d64f9336d42b4e36f3f7b405c7b3c5140c38ad8ca3bf6f0fad89291",
    "observed": "TestTaskAssignees/reach returned 200 with users [ana bruno carla] total 3: owner, direct member, inherited member, and authenticated caller were deduplicated; disabled, unrelated, and foreign accounts were excluded. Writes accepted ana/bruno/carla and rejected eve/dana/frank without changing the persisted assignee. One workspace read, one member read, one directory read, one bulk status lookup for members absent from the directory, and no per-user directory-entry lookups were observed. Adapter and affected package suites passed. Full make test with TMPDIR=/dev/shm failed only in the pre-existing TestPublishPostedMessageSkipsTerminalAndDuplicateStarts process test, which passed standalone and is unrelated to the assignment files.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-adapter-directory.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-affected-packages.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt5-flake.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt6-flake.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt": "b4c322a60aefe81b12f5c8dee0b0a3e373f54b194d9a5a0fc1f28ae80dc915a8",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt": "e309a59cd938edf5bdbfbbb51a4c2c2412ad453dbb88012334bbb6e2f958f3b4",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt": "bcdb83c5161241a7cfd9920178318a25725d1174d3b728bec721ffe40034c503",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt": "01863374b085e4a8f6ddb27c00e048bf8e3d4bcc6980718f91f23e411c359216",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt": "8e39765b6c4503dd737fafa29013ecf9816940837a7192b3578699787a1aff6e",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt": "d0961e440f4c701eee5682b9707ffd293e1a3ee0b288a0eaffc72fe6ab14806d",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-adapter-directory.txt": "f88259dd5857dc1a7f2dd6393ec0a5f27617343c3234a3de6dd03211c46c0fad",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-affected-packages.txt": "cb9105f0b59010a60396700835cb2a5a192340677a535e26bc2a9fcdc8453ed0",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt5-flake.txt": "bcac5ff799bd4e9b5b0d681a1309f415401afc681a07f634993519796fb21261",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt6-flake.txt": "e309a59cd938edf5bdbfbbb51a4c2c2412ad453dbb88012334bbb6e2f958f3b4"
    },
    "verdict": "pass"
  },
  {
    "id": "denied",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "d542aa329d64f9336d42b4e36f3f7b405c7b3c5140c38ad8ca3bf6f0fad89291",
    "observed": "TestTaskAssignees/denied returned 404 {\"error\":\"not found\"} for an outsider and a missing workspace with identical bodies and no users field; a failed directory read and a failed unit-reach read returned 500 {\"error\":\"failed to list task assignees\"} with no identities or internal errors. Denied requests did not enumerate the directory or members. Adapter and affected package suites passed; the full suite failed only in the unrelated process test that passed standalone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-adapter-directory.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-affected-packages.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt5-flake.txt",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt6-flake.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-task-assignees.txt": "b4c322a60aefe81b12f5c8dee0b0a3e373f54b194d9a5a0fc1f28ae80dc915a8",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test.txt": "e309a59cd938edf5bdbfbbb51a4c2c2412ad453dbb88012334bbb6e2f958f3b4",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt3.txt": "bcdb83c5161241a7cfd9920178318a25725d1174d3b728bec721ffe40034c503",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt4-flake.txt": "01863374b085e4a8f6ddb27c00e048bf8e3d4bcc6980718f91f23e411c359216",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-sqlite-tmpfs.txt": "8e39765b6c4503dd737fafa29013ecf9816940837a7192b3578699787a1aff6e",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-process-retry.txt": "d0961e440f4c701eee5682b9707ffd293e1a3ee0b288a0eaffc72fe6ab14806d",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-adapter-directory.txt": "f88259dd5857dc1a7f2dd6393ec0a5f27617343c3234a3de6dd03211c46c0fad",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-affected-packages.txt": "cb9105f0b59010a60396700835cb2a5a192340677a535e26bc2a9fcdc8453ed0",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt5-flake.txt": "bcac5ff799bd4e9b5b0d681a1309f415401afc681a07f634993519796fb21261",
      "/root/.cache/kdev-control/runs/solo-task-assignment/backend-full-test-attempt6-flake.txt": "e309a59cd938edf5bdbfbbb51a4c2c2412ad453dbb88012334bbb6e2f958f3b4"
    },
    "verdict": "pass"
  }
]
```
