---
id: "03-coverage"
specification_version: 1
title: "Show incomplete coverage"
status: in_progress
wave: 3
depends_on: ["02-restored-balance"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-007
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-007.4
system_design:
  - ../../specs/costs/system-design/interrupted-turn-usage.md
---

# Task 03: Show incomplete coverage

## Summary

Expose `coverage_complete` in task and session totals. Show one localized note in the Usage disclosure when usage is missing.

## In scope

- Totals query, DTO and web type.
- Note under the session total on desktop and phone.
- All supported locales and the public session guide.

## Out of scope

- Changes to Stats, Office, plugins or the data in the "Last recorded turn"
  section (formerly "This turn").

## Acceptance

- A session with one measured and one failed unmeasured turn returns false and shows the note after reload.
- A gap-only session with no ledger rows shows the unavailable state and coverage note without a zero token or cost total.
- Sessions without usage evidence and fully measured sessions return true and look the same as before.
- An absent field reads as complete.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

```text
UI-01: Usage disclosure, session total, coverage incomplete

Desktop popover                    Phone drawer
+------------------------------+   +--------------------------------+
| Usage                    [x] |   | Usage                      [x] |
| Last recorded turn           |   | Last recorded turn             |
|  Total tokens           12   |   |  Total tokens             12   |
|  ...                         |   |  ...                           |
|------------------------------|   |--------------------------------|
| Session total                |   | Session total                  |
|  Total tokens           24   |   |  Total tokens             24   |
|  Recorded cost       $0.60   |   |  Recorded cost         $0.60   |
|  Some usage was not          |   |  Some usage was not recorded.  |
|  recorded. Actual use may    |   |  Actual use may be higher.     |
|  be higher.             NEW  |   |                           NEW  |
|  [Close]                     |   |  [Close]                       |
+------------------------------+   +--------------------------------+
```

The note is required under the session total in both layouts (AC-COSTS-CONVERSATION-USAGE-007.4).
It uses the existing muted note style. Spacing and amounts are illustrative.
The existing single scroll body and 44px touch targets do not change.
Without a gap the disclosure is identical to today.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/usage_totals.go",
    "apps/backend/internal/task/repository/sqlite/usage_totals.go",
    "apps/backend/internal/task/repository/sqlite/usage_coverage_test.go",
    "apps/backend/internal/task/dto/usage_totals.go",
    "apps/backend/internal/task/dto/usage_totals_test.go",
    "apps/web/lib/types/conversation-usage.ts",
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/components/task/chat/conversation-usage-display.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/tests/chat/interrupted-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-interrupted-usage.spec.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "coverage-read",
      "ac": ["AC-COSTS-CONVERSATION-USAGE-007.4"],
      "owner": "03-coverage",
      "setup": "sessions with full, missing, gap-only and no usage evidence",
      "action": "read session and task totals",
      "expected": "false only for missing and gap-only scopes",
      "check": "TestUsageCoverage",
      "surfaces": []
    },
    {
      "id": "coverage-visible",
      "ac": ["AC-COSTS-CONVERSATION-USAGE-007.4"],
      "owner": "03-coverage",
      "setup": "real host with mock agent, first turn /with-usage, second turn /crash",
      "action": "open Usage before and after the crash, reload and open it again",
      "expected": "no note before the crash, then the note under the session total with an unchanged recorded total",
      "check": "managed Playwright, chromium and mobile-chrome, with UI review",
      "surfaces": ["desktop/coverage-gap", "phone/coverage-gap"]
    }
  ]
}
```

## Verification

The most likely failure is a note on every session of an agent that never reports usage. `coverage-read` exposes it.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/task/repository/sqlite ./internal/task/dto -run 'TestUsageCoverage|UsageTotals')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/conversation-usage-display.test.tsx)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project chromium tests/chat/interrupted-usage.spec.ts tests/chat/live-usage-recovery-real.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-interrupted-usage.spec.ts tests/chat/mobile-live-usage-recovery-real.spec.ts'
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/models/usage_totals.go`
- `apps/backend/internal/task/repository/sqlite/usage_totals.go`
- `apps/backend/internal/task/repository/sqlite/usage_coverage_test.go`
- `apps/backend/internal/task/dto/usage_totals.go`
- `apps/backend/internal/task/dto/usage_totals_test.go`
- `apps/web/lib/types/conversation-usage.ts`
- `apps/web/components/task/chat/conversation-usage-display.tsx`
- `apps/web/components/task/chat/conversation-usage-display.test.tsx`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/e2e/tests/chat/interrupted-usage.spec.ts`
- `apps/web/e2e/tests/chat/mobile-interrupted-usage.spec.ts`
- `apps/web/e2e/tests/chat/live-usage-recovery-real.spec.ts`
- `apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts`
- `docs/public/sessions-and-review.md`

## Dependencies

02-restored-balance

## Risks

- The mock `/error` command ends a successful turn. Use `/crash` for a real interruption.
- Both existing live-usage journeys now use `/with-usage` on the first turn so
  their complete-coverage expectation does not inherit an unmeasured turn.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/costs/system-design/interrupted-turn-usage.md)
- [Plan root cause and reproduction](plan.md#root-cause)

## Results

Task and session totals now expose `coverage_complete`; the Usage control also
stays available for gap-only scopes with no ledger rows. SQLite coverage and
DTO tests passed, as did the focused component test (10 tests). All locale JSON
files parse and the changed web files pass Prettier. Desktop and phone managed
E2E were not run because their builds are resource-heavy in this VM. Keep this
work order in progress until those scenarios pass.

Review follow-up: the gap-only unit case now also rejects `$0.00` and a zero
token total, and the session summary renders usage as unavailable beside the
coverage note. The focused component suite passes all 10 tests. The pseudo
locale string was corrected to the generator output. Desktop and phone E2E
remain pending because their builds are resource-heavy in this VM.

PR review follow-up: every `gap` receipt now makes coverage incomplete, even
when measured tokens were kept in an unpriced event row. `TestUsageCoverage`
now covers token-bearing `missing_baseline`, `missing_counter_endpoint`, and
`unknown_counter_interval` receipts for both task and session totals. Opening
Usage refreshes totals on desktop and phone, and the phone scenario no longer
reopens the navigation drawer before sending the crash prompt. The focused
SQLite test and the 10-test conversation usage component suite pass. Managed
desktop and phone E2E remain pending.

Further review follow-up: task and session aggregate values and coverage are
now read in one repeatable-read snapshot. Restored intervals without a session
or turn owner produce an explicit gap receipt, and malformed turn metadata
cannot assign a model to recovered cost. Focused regression cases cover both
behaviors; managed E2E and PostgreSQL checks remain pending.
