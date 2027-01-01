---
id: "05-plain-results"
specification_version: 1
title: "Show results and the next step"
status: done
wave: 4
depends_on:
  - "02-detected-go-cache"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.1
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.2
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.3
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.4
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.5
system_design:
  - ../../specs/system-page/system-design/storage-cleanup-reliability.md
---

# Task 05: Show results and the next step

## Summary

Say what cleanup did, offer Continue when it helps, and keep the review in step with History.

## In scope

- One outcome for completed jobs and stored runs, including old rows.
- The result view, Continue and the History entry.
- Typed estimates and moved diagnostics, in all locales.

## Out of scope

- New cleanup scopes or permissions.
- Automatic repetition of a manual cleanup.

## Acceptance

- The recorded run that freed 30.5 GB is not called failed.
- Continue starts one Go cleanup after the current checks.
- Internal text is only in Technical details.

## UI mocks

The approved mocks are kept locally in the task workspace and are not part of the change. This order covers UI-03, UI-04, UI-08. Names, sizes and paths are illustrative. Row order, visible notes and actions are required.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/system/storage/storage-cleanup-review-result.test.tsx",
    "apps/web/components/settings/system/storage/storage-cleanup-review-result.tsx",
    "apps/web/components/settings/system/storage/storage-cleanup-review-surface.tsx",
    "apps/web/components/settings/system/storage/storage-cleanup-review.tsx",
    "apps/web/components/settings/system/storage/storage-go-cache-result.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-results.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card-go-cache-result.test.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.tsx",
    "apps/web/components/settings/system/storage/storage-review-evidence.ts",
    "apps/web/components/settings/system/storage/storage-review-options.test.ts",
    "apps/web/components/settings/system/storage/storage-review-options.ts",
    "apps/web/components/settings/system/storage/storage-review-state.ts",
    "apps/web/components/settings/system/storage/storage-review-submit.ts",
    "apps/web/components/settings/system/storage/storage-run-history.test.tsx",
    "apps/web/components/settings/system/storage/storage-run-history.tsx",
    "apps/web/components/settings/system/storage/storage-run-result-details.tsx",
    "apps/web/components/settings/system/storage/storage-run-summary.test.ts",
    "apps/web/components/settings/system/storage/storage-run-summary.ts",
    "apps/web/components/settings/system/storage/storage-units.test.ts",
    "apps/web/components/settings/system/storage/storage-units.ts",
    "apps/web/components/settings/system/storage/use-storage-review.ts",
    "apps/web/hooks/domains/system/use-storage-maintenance.ts",
    "apps/web/hooks/domains/system/use-storage-run-actions.ts",
    "apps/web/lib/types/system.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json"
  ],
  "scenarios": [
    {
      "id": "outcome-evidence",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.1",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.4"
      ],
      "owner": "05-plain-results",
      "setup": "Stored results for success, changed files, recent files, limits, real errors, unknown codes and both recorded runs from December 31.",
      "action": "Derive the outcome from the job and from the row.",
      "expected": "Both agree. Failed needs a real error and no useful work. Known codes have plain text and unknown ones the general explanation.",
      "check": "Run the run summary and history tests.",
      "surfaces": []
    },
    {
      "id": "review-transition",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.2",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.3"
      ],
      "owner": "05-plain-results",
      "setup": "A finished job, a history refresh without that run, a later refresh with it, and a policy change before Continue.",
      "action": "Finish a cleanup and choose Continue twice quickly.",
      "expected": "The result replaces choices and warning. The missing row does not cause Failed. One request with `go_cache` is sent. A changed policy asks for a new review.",
      "check": "Run the storage settings component tests.",
      "surfaces": []
    },
    {
      "id": "typed-estimates",
      "ac": ["AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.5"],
      "owner": "05-plain-results",
      "setup": "Fresh, stale and missing analysis, and scopes without estimates.",
      "action": "Open the review.",
      "expected": "Each scope says its size, Not measured or No estimate. The Analyze hint appears once. Selection rules are unchanged.",
      "check": "Run the review option and settings component tests.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Browser tests need the prerequisites in the
[E2E quick start](../../../apps/web/e2e/README.md).

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run --maxWorkers=3 components/settings/system/storage)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

Task 02, which follows task 01. Task 01 defines the result fields. Task 02 shares the hook and locale files.

## Risks

- An old row without `can_continue` must not offer the action.
- Focus must not stay on a removed checkbox when the result appears.

## Parallelism

`sequential`

## Inputs

- [Requirement 003](../../specs/system-page/requirements/storage-cleanup-reliability.md) and [results](../../specs/system-page/system-design/storage-cleanup-reliability.md#results-and-review).
- `settleFailedReview` in `use-storage-review.ts` and `ISSUE_CATEGORY_BY_CODE` in `storage-run-summary.ts`.

## Results
```json
[
  {
    "id": "outcome-evidence",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8dafacb3cc5943f17ec38536ec1137dcc887df3cd0bc5e7fd1775245c2fe3cbd",
    "observed": "The storage component suite passes job and persisted-run outcome cases for useful work, changed/recent files, limits, real errors, unknown codes and legacy recorded runs. Both surfaces derive the same plain-language result.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027"
    },
    "verdict": "pass"
  },
  {
    "id": "review-transition",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8dafacb3cc5943f17ec38536ec1137dcc887df3cd0bc5e7fd1775245c2fe3cbd",
    "observed": "Component tests pass for a result replacing review choices, a missing history row remaining non-failed, one scoped Go continuation, policy-change invalidation and rapid repeated Continue prevention.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027"
    },
    "verdict": "pass"
  },
  {
    "id": "typed-estimates",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8dafacb3cc5943f17ec38536ec1137dcc887df3cd0bc5e7fd1775245c2fe3cbd",
    "observed": "Review option and settings tests pass for fresh, stale and missing analysis, estimated, not-measured and no-estimate labels, and one Analyze hint. Typecheck, lint and locale checks pass.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-quality-checks.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-quality-checks.txt": "b235b701d2a4ef27a4ac23fb9d0efb9fea406b72ba54c395a6ed93dce30361b1"
    },
    "verdict": "pass"
  },
  {
    "id": "outcome-evidence",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "516d0e804d0cb0534fd88db69b71770634246b72648510a5b86d6ca3f16589e3",
    "observed": "The isolated focused web suite passes the run summary and History cases for zero removal, remaining estimates, and cleanup outcomes; `pnpm exec vitest run --maxWorkers=3 components/settings/system/storage hooks/domains/system/use-storage-maintenance lib/api/temporary-read-error` reports 26 files and 248 tests passing.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated web implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and storage-only worktree."
  },
  {
    "id": "review-transition",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "516d0e804d0cb0534fd88db69b71770634246b72648510a5b86d6ca3f16589e3",
    "observed": "The isolated focused web suite passes the review transition cases: selection and scope are retained as expected, blocked work is excluded, and the next cleanup action is available without changing saved settings.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated web implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and storage-only worktree."
  },
  {
    "id": "typed-estimates",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "516d0e804d0cb0534fd88db69b71770634246b72648510a5b86d6ca3f16589e3",
    "observed": "The isolated focused web suite passes typed estimate and unavailable-state cases across review options and storage settings. Web typecheck, lint, i18n checks, and parity also pass.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated web implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and storage-only worktree."
  },
  {
    "id": "outcome-evidence",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "95e34b2b9dfe59921005b6b9cf9d98ce71bba5119fc169130a44179086651c53",
    "observed": "The final focused storage suite passes 26 files and 248 tests, including run summary, persisted History and result states for useful work, partial work, limits, and real failures.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-final.txt": "441321fdde082a823e559d654350ec6b6db176f13bbf3d151fe04ad199b81a37"
    },
    "verdict": "pass",
    "resolution": "Refreshed against the final result component and storage work-order inputs; earlier attempts remain as history."
  },
  {
    "id": "review-transition",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "95e34b2b9dfe59921005b6b9cf9d98ce71bba5119fc169130a44179086651c53",
    "observed": "The final focused storage suite passes. The footer-order regression first observed Continue, Close, History where the approved incomplete result requires History, Close, Continue; the corrected suite passes and covers succeeded, incomplete and failed outcomes.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-05-footer-order-red.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-05-footer-order-green.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-05-footer-order-red.txt": "2ce35a98682651f7a0c6ccadc790f99ebf77c3a657fc27d9e1dee4db9b2a94bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-05-footer-order-green.txt": "43c6ab91117c9f0c104d03dc01b433d3e4f897fee6c8a9398c2d548c3665c10e",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-final.txt": "441321fdde082a823e559d654350ec6b6db176f13bbf3d151fe04ad199b81a37"
    },
    "verdict": "pass",
    "resolution": "Red/green proof for the action-order correction; the same final suite also verifies a single scoped Continue and the other review transitions."
  },
  {
    "id": "typed-estimates",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "95e34b2b9dfe59921005b6b9cf9d98ce71bba5119fc169130a44179086651c53",
    "observed": "The final focused storage suite passes the review option and settings cases for fresh, stale and missing estimates. Typecheck, Oxlint and the i18n checks and locale parity all passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-final.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-final-summary.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-final.txt": "441321fdde082a823e559d654350ec6b6db176f13bbf3d151fe04ad199b81a37",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-final-summary.txt": "5c926f9aa1e1d4246104ff89e8ee60264efdee38fc2529566d2da1cb6be488de"
    },
    "verdict": "pass",
    "resolution": "Refreshed against the final storage inputs with full focused tests and current web quality checks."
  },
  {
    "id": "outcome-evidence",
    "observed": "Fresh storage component tests pass the run summary and History cases for removed/remaining sizes, bounded progress, skipped work, and real failures.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "9a13060ceb0477fc09560044e0812d012adf56264e16caef0519c0c5972abd34",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "review-transition",
    "observed": "Fresh component tests pass result replacement, continuation and invalidation cases, and the incomplete footer order History, Close, Continue.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "9a13060ceb0477fc09560044e0812d012adf56264e16caef0519c0c5972abd34",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "typed-estimates",
    "observed": "Fresh component tests pass estimated, not-measured, and no-estimate states and readable sizes; typecheck, lint, and locale checks pass.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "9a13060ceb0477fc09560044e0812d012adf56264e16caef0519c0c5972abd34",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "outcome-evidence",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "656aa29ce9cfc31eb12a04da6add8517e8512224e112d7edfdacd05aefb2aec9",
    "observed": "Summary and component tests pass, including kept files with can_continue false and the three stop reasons.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt": "e4e2710344b80a0d25d908a332efe6bddf944e556339087a5cb9290cd287f27a",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt": "862ab214af4811c0a43813a8c5c0302b32540ac0795125c5f136edfb79f06239"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "review-transition",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "656aa29ce9cfc31eb12a04da6add8517e8512224e112d7edfdacd05aefb2aec9",
    "observed": "Component tests pass the result heading, focus, action order and invalidation.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt": "e4e2710344b80a0d25d908a332efe6bddf944e556339087a5cb9290cd287f27a",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt": "862ab214af4811c0a43813a8c5c0302b32540ac0795125c5f136edfb79f06239"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "typed-estimates",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "656aa29ce9cfc31eb12a04da6add8517e8512224e112d7edfdacd05aefb2aec9",
    "observed": "Component tests pass measured, not measured and no estimate.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt": "e4e2710344b80a0d25d908a332efe6bddf944e556339087a5cb9290cd287f27a",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt": "862ab214af4811c0a43813a8c5c0302b32540ac0795125c5f136edfb79f06239"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "outcome-evidence",
    "attempt": 6,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "4b2bda60ec6e047e5fa9c08bd2fa79fa7356ca9752bc15c088a99ee4fa4ffbcb",
    "observed": "Storage component tests pass result summaries for finished, failed and incomplete runs, including can_continue false and the stop reasons.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused storage test attempt after review updated outcome and journey evidence; earlier attempts remain as history.",
    "proof_environment": "Local Vitest storage result, history and formatting component tests."
  },
  {
    "id": "review-transition",
    "attempt": 6,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "4b2bda60ec6e047e5fa9c08bd2fa79fa7356ca9752bc15c088a99ee4fa4ffbcb",
    "observed": "Storage component tests pass result heading, focus, action order, invalidation and transitions from review to the result surface.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused storage test attempt after review updated outcome and journey evidence; earlier attempts remain as history.",
    "proof_environment": "Local Vitest storage component and hook tests."
  },
  {
    "id": "typed-estimates",
    "attempt": 6,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "4b2bda60ec6e047e5fa9c08bd2fa79fa7356ca9752bc15c088a99ee4fa4ffbcb",
    "observed": "Storage component tests pass measured, not measured and unavailable estimate labels and formatted sizes.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused storage test attempt after review updated outcome and journey evidence; earlier attempts remain as history.",
    "proof_environment": "Local Vitest storage component and byte-formatting tests."
  },
  {
    "id": "outcome-evidence",
    "attempt": 7,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "a6d6801fd4b2b3c0ce0cc8507235e44ffc09753733fa50727f0b0d7c406b682c",
    "observed": "All 270 focused storage and maintenance web tests pass, including succeeded, incomplete, failed, persisted-run and legacy outcome rendering.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log": "15c0e6664036b29da247a198590091a456ddd5bd152dc9a0b8c68ccd797390cd",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log": "ba76f998f3c48a259a0b24d3bf66b348a82bc2018867f26ee3238684a235cff0",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log": "a111d84fae2fe8788092f285df793d443547828c119928f2e508b008af0d02c2",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log": "7e7aab1f6e13dab84950db1f05318708175155fec94b95f3ebf839299f6c42a1"
    },
    "verdict": "pass",
    "resolution": "Fresh final-source evidence recorded; prior attempts remain in history.",
    "proof_environment": "Focused local Go and Vitest checks; web typecheck, lint and locale checks."
  },
  {
    "id": "review-transition",
    "attempt": 7,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "a6d6801fd4b2b3c0ce0cc8507235e44ffc09753733fa50727f0b0d7c406b682c",
    "observed": "All 270 focused storage and maintenance web tests pass. The desktop and phone journeys show the incomplete post-cleanup result and its intended action order.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/desktop-e2e.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/phone-e2e-final.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-incomplete.png",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-incomplete.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-incomplete.png": "b1db7384e4958dbb708d82498ad31a89236930fa7351700a7d22bdbabc740fbc",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-incomplete.png": "18216f3169969580c0232d5d807eb057ea011b78179a2c38fc0821458fffceb8",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/desktop-e2e.log": "51ca37f43382bcd7303fb8ab1e0a6ad026244e7d2c2bf1032facb68f7f1a5430",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/phone-e2e-final.log": "5015fca25eef8e931ce9da7cd674b92bc20d3fbc9c465239ed47a2d323402c2f",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log": "15c0e6664036b29da247a198590091a456ddd5bd152dc9a0b8c68ccd797390cd",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log": "ba76f998f3c48a259a0b24d3bf66b348a82bc2018867f26ee3238684a235cff0",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log": "a111d84fae2fe8788092f285df793d443547828c119928f2e508b008af0d02c2",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log": "7e7aab1f6e13dab84950db1f05318708175155fec94b95f3ebf839299f6c42a1"
    },
    "verdict": "pass",
    "resolution": "Fresh final-source evidence recorded; prior attempts remain in history.",
    "proof_environment": "Focused local Go and Vitest checks; web typecheck, lint and locale checks."
  },
  {
    "id": "typed-estimates",
    "attempt": 7,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "a6d6801fd4b2b3c0ce0cc8507235e44ffc09753733fa50727f0b0d7c406b682c",
    "observed": "All 270 focused storage and maintenance web tests pass, including the 5 GB sum from deleting providers and exclusion of quarantined workspace bytes from Freed.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log": "15c0e6664036b29da247a198590091a456ddd5bd152dc9a0b8c68ccd797390cd",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log": "ba76f998f3c48a259a0b24d3bf66b348a82bc2018867f26ee3238684a235cff0",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log": "a111d84fae2fe8788092f285df793d443547828c119928f2e508b008af0d02c2",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log": "7e7aab1f6e13dab84950db1f05318708175155fec94b95f3ebf839299f6c42a1"
    },
    "verdict": "pass",
    "resolution": "Fresh final-source evidence recorded; prior attempts remain in history.",
    "proof_environment": "Focused local Go and Vitest checks; web typecheck, lint and locale checks."
  }
]
```
