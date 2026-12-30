---
id: "01-set-aside"
specification_version: 1
title: "Set a damaged journal aside in agentctl"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-UNREADABLE-JOURNAL-001
acceptance_criteria:
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.3
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.6
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.7
system_design:
  - ../../specs/platform/system-design/unreadable-journal-resume.md
---

# Task 01: Set a damaged journal aside in agentctl

## Summary

Let instance creation with a set-aside ID rename a damaged journal and open a new one.

## In scope

- Corruption classification and the set-aside ID on instance creation.
- Idempotent repeat by recovery ID and a new stream identity.

## Out of scope

- Backend admission, settlement and UI.

## Acceptance

- A damaged file is renamed intact and a new journal accepts writes.
- Lock, permission, full and newer-version failures change nothing.
- Repeating the request succeeds without a second copy.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/agentctl/journal/journal_open_error.go",
    "apps/backend/internal/agentctl/journal/set_aside.go",
    "apps/backend/internal/agentctl/journal/set_aside_test.go",
    "apps/backend/internal/agentctl/server/process/delivery_journal_start.go",
    "apps/backend/internal/agentctl/server/process/delivery_journal_set_aside_test.go"
  ],
  "scenarios": [
    {
      "id": "set-aside",
      "ac": [
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.3",
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.6"
      ],
      "owner": "01-set-aside",
      "setup": "instance with a damaged journal file",
      "action": "set aside twice",
      "expected": "one intact renamed copy and one new empty journal",
      "check": "TestJournalSetAside",
      "surfaces": []
    },
    {
      "id": "refuse",
      "ac": [
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.7"
      ],
      "owner": "01-set-aside",
      "setup": "locked and newer journals, and an existing preserved copy",
      "action": "start an instance with a set-aside ID",
      "expected": "typed refusal, files unchanged",
      "check": "TestJournalSetAsideRefusedOnInstanceStart and TestJournalSetAsideRefusals",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its test.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestJournalSetAside' ./internal/agentctl/journal ./internal/agentctl/server/process)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/`
- `apps/backend/internal/agentctl/journal/`
- `apps/backend/internal/agent/runtime/agentctl/`

## Dependencies

None.

## Risks

- Renaming while a handle is open would lose writes.

## Parallelism

`sequential`

## Inputs

- The requirement and system design.
- Existing journal open errors and ACP-first settlement.

## Results

Done. `TestJournalSetAside`, `TestJournalSetAsideRefusals` and
`TestJournalSetAsideOnInstanceStart` pass.
