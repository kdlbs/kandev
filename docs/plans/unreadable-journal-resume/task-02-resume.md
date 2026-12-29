---
id: "02-resume"
specification_version: 1
title: "Restore the conversation on explicit Resume"
status: done
wave: 2
depends_on: ["01-set-aside"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-UNREADABLE-JOURNAL-001
acceptance_criteria:
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.1
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.2
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.4
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.5
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.6
  - AC-PLATFORM-UNREADABLE-JOURNAL-001.7
system_design:
  - ../../specs/platform/system-design/unreadable-journal-resume.md
---

# Task 02: Restore the conversation on explicit Resume

## Summary

Route an explicit Resume on an unreadable journal through set-aside, settlement and native load, and show one notice.

## In scope

- Admission, saved damage marker, settlement, held queue, notice and localized copy.
- Desktop and phone journey with a really damaged file.

## Out of scope

- Automatic recovery and new buttons.

## Acceptance

- Resume restores the same native session and accepts one new message.
- Open, retry and restart never set a file aside.
- A repeat after each step yields one notice and resends nothing.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/session_journal_damage.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/backend/internal/orchestrator/executor/damaged_journal_retry.go",
    "apps/backend/internal/orchestrator/session_journal_damage_test.go",
    "apps/web/e2e/helpers/unreadable-journal-resume.ts",
    "apps/web/e2e/tests/session/unreadable-journal-resume.spec.ts",
    "apps/web/e2e/tests/session/mobile-unreadable-journal-resume.spec.ts"
  ],
  "scenarios": [
    {
      "id": "resume",
      "ac": [
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.1",
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.4",
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.5"
      ],
      "owner": "02-resume",
      "setup": "settled and unsettled prompts, then damage the journal",
      "action": "select Resume and send a message",
      "expected": "same conversation, unknown outcome shown, one notice, one new send",
      "check": "new Playwright journey unreadable-journal-resume",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "no-auto",
      "ac": [
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.2",
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.7"
      ],
      "owner": "02-resume",
      "setup": "damaged journal",
      "action": "recover without a manual attempt",
      "expected": "no rename, block and cause stay",
      "check": "TestUnreadableJournalNeverAutomatic",
      "surfaces": []
    },
    {
      "id": "interrupted",
      "ac": [
        "AC-PLATFORM-UNREADABLE-JOURNAL-001.6"
      ],
      "owner": "02-resume",
      "setup": "recorded damage with a committed successor",
      "action": "finish recovery twice",
      "expected": "one copy, one notice, no resend",
      "check": "TestUnreadableJournalResumeIdempotent",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its test.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestUnreadableJournal' ./internal/orchestrator)
(cd apps/web && pnpm e2e:run --project chromium tests/session/unreadable-journal-resume.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-unreadable-journal-resume.spec.ts)
```

## Files likely touched

- `apps/backend/internal/orchestrator/`
- `apps/web/components/task/chat/`
- `apps/web/src/locales/`

## Dependencies

Task 01.

## Risks

- A live owner treated as dead would create two writers.

## Parallelism

`sequential`

## Inputs

- The requirement and system design.
- Existing journal open errors and ACP-first settlement.

## Results

Done. The orchestrator tests and both Playwright journeys (settled and in-flight,
desktop and phone) pass.
