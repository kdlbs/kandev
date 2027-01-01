---
id: "04-dependable-saving"
specification_version: 1
title: "Save through a short database delay"
status: done
wave: 2
depends_on:
  - 03-temporary-folder-results
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-004
acceptance_criteria:
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.1
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.2
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.3
system_design:
  - ../../specs/system-page/system-design/storage-cleanup-reliability.md
---

# Task 04: Save through a short database delay

## Summary

Repeat a rejected save safely and never report a stored change as failed.

## In scope

- The exported persistence check and the bounded retry for save and adopt.
- Using the saved settings from the response before the refresh.
- Saving, busy and failed text in all locales.

## Out of scope

- Retrying other actions.
- The health policy, which is a separate change.

## Acceptance

- A short unavailable period ends in one saved change.
- A failed refresh after a stored change still says it is saved.
- Only the structured rejection is repeated.

## UI mocks

The approved mocks are kept locally in the task workspace and are not part of the change. This order covers UI-07. Names, sizes and paths are illustrative. Row order, visible notes and actions are required.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/settings-floating-save.tsx",
    "apps/web/components/settings/settings-save-provider.tsx",
    "apps/web/components/settings/system/storage/storage-actions.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
    "apps/web/components/settings/system/storage/use-storage-policy-draft.ts",
    "apps/web/hooks/domains/system/use-storage-maintenance-persistence.test.tsx",
    "apps/web/hooks/domains/system/use-storage-maintenance.test-fixtures.tsx",
    "apps/web/hooks/domains/system/use-storage-maintenance.test.tsx",
    "apps/web/hooks/domains/system/use-storage-maintenance.ts",
    "apps/web/hooks/domains/system/use-storage-persistence-retry.ts",
    "apps/web/hooks/domains/system/use-storage-sections.ts",
    "apps/web/lib/api/domains/system-api.ts",
    "apps/web/lib/api/temporary-read-error.test.ts",
    "apps/web/lib/api/temporary-read-error.ts",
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
      "id": "retry-rejected-save",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.1",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.3"
      ],
      "owner": "04-dependable-saving",
      "setup": "Fake timers and responses with `persistence_unavailable`, a plain 503, a network error, a validation error and a denial.",
      "action": "Save and adopt, then unmount during a retry.",
      "expected": "Only a structured persistence_unavailable response is repeated, after 1, 2, 4 and 8 seconds, with the submitted values. The retry state says “Kandev is busy. Still saving…”. After all attempts fail, the draft remains and the message says “Kandev is busy. Your changes are not saved yet.” Unmount stops the sequence.",
      "check": "Run the focused storage hook and settings component tests; the whole-flow browser proof lives in task 06.",
      "surfaces": []
    },
    {
      "id": "stored-but-not-refreshed",
      "ac": ["AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.2"],
      "owner": "04-dependable-saving",
      "setup": "A successful write followed by a failed policy read.",
      "action": "Save.",
      "expected": "The page applies returned settings before the policy refresh. When the refresh fails, the page still shows saved, has no unsaved change, and reports the refresh problem separately.",
      "check": "Run the storage hook and settings component tests; the whole-flow browser proof lives in task 06.",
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
(cd apps/web && pnpm exec vitest run --maxWorkers=3 hooks/domains/system/use-storage-maintenance components/settings/system/storage/storage-maintenance-settings lib/api/temporary-read-error)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

Task 03 completes first because both orders edit the shared locale files.

## Risks

- A plain 503 or network error can follow a completed write and must not be repeated.

## Parallelism

`parallel-safe with task 01 after task 03`

## Inputs

- [Requirement 004](../../specs/system-page/requirements/storage-cleanup-reliability.md) and [saving](../../specs/system-page/system-design/storage-cleanup-reliability.md#saving).
- `persistence_middleware.go` in `apps/backend/internal/backendapp` rejects before the handler runs.

## Results
```json
[
  {
    "id": "retry-rejected-save",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "3c8da084a53c68b9940f6024b2417f7edc1fb40fc3736d62e87d2a7dacef9ac8",
    "observed": "The focused hook tests pass for exact 1, 2, 4 and 8 second retries, a frozen settings payload, cache adoption, retry exhaustion, unmount cancellation, and no retry for plain 503, network, validation or permission errors.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-04/focused-tests.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-04/focused-tests.txt": "12536655e38d527317cbe7969e2a01f7af59ed7509dc4710263c415f54a82567"
    },
    "verdict": "pass"
  },
  {
    "id": "stored-but-not-refreshed",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "3c8da084a53c68b9940f6024b2417f7edc1fb40fc3736d62e87d2a7dacef9ac8",
    "observed": "A successful write applies its returned settings before the capability refresh. A failed refresh appears in the policy section error while the save succeeds and the draft remains available after exhausted retries.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-04/focused-tests.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-04/focused-tests.txt": "12536655e38d527317cbe7969e2a01f7af59ed7509dc4710263c415f54a82567"
    },
    "verdict": "pass"
  },
  {
    "id": "retry-rejected-save",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "b67a6557f90e7c9bdd7835c1fe5355a20a1e92299878c5f5d6b4653538822603",
    "observed": "Storage hook tests pass for exact 1, 2, 4 and 8 second retries, a frozen submitted payload, adoption, exhaustion, unmount cancellation, and no retry for plain 503, network, validation or permission errors.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale hook receipt against the current retry and component inputs."
  },
  {
    "id": "stored-but-not-refreshed",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "b67a6557f90e7c9bdd7835c1fe5355a20a1e92299878c5f5d6b4653538822603",
    "observed": "A successful write applies its returned settings before capability refresh. A failed refresh remains a separate policy error while the stored save succeeds and the editable draft is preserved.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale hook and settings receipt against the current storage inputs."
  },
  {
    "id": "retry-rejected-save",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "39ce218dbcda50a31eb8868ead260b37365fb637328664c646792a5a8799a4b0",
    "observed": "In the isolated storage checkout, `pnpm exec vitest run --maxWorkers=3 components/settings/system/storage hooks/domains/system/use-storage-maintenance lib/api/temporary-read-error` passes the structured rejection backoff and retry behavior.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "stored-but-not-refreshed",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "39ce218dbcda50a31eb8868ead260b37365fb637328664c646792a5a8799a4b0",
    "observed": "The isolated focused web tests pass when the write is stored but its immediate refresh is rejected; the stored values remain available and the page does not falsely report that the write was lost. Web typecheck, lint, i18n checks, and parity also pass.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-quality-checks.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "retry-rejected-save",
    "observed": "The refreshed web suite passes the 1, 2, 4, and 8 second structured-rejection backoff, frozen payload, retry exhaustion, unmount cancellation, and no retry for plain 503, network, validation, or permission errors.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "65aef4a73c02e28d25aeca520c2b08caff070c28cf7808ac84dab60a67424ddf",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "stored-but-not-refreshed",
    "observed": "The refreshed web suite passes the successful-write/failed-refresh behavior: returned values stay saved, the draft is clean, and the refresh issue remains separate from the save result.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "65aef4a73c02e28d25aeca520c2b08caff070c28cf7808ac84dab60a67424ddf",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "retry-rejected-save",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "0659e082d4ee3579b385a04d8c18f6247efce0e9fe26e95df845642586d89789",
    "observed": "Hook tests pass the 1, 2, 4 and 8 second retries, exhaustion without a toast, unmount and the unrepeated errors.",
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
    "id": "stored-but-not-refreshed",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "0659e082d4ee3579b385a04d8c18f6247efce0e9fe26e95df845642586d89789",
    "observed": "Hook tests pass: returned values stay saved when the following refresh fails.",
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
    "id": "retry-rejected-save",
    "attempt": 6,
    "revision": "890ad69de8c1b22755480b7baba8e91d4ad88ca3",
    "digest": "a810132f546426b3d564e70ec52f2c70a4f5459bede87b38e2f1659cda94b604",
    "observed": "Hook tests pass the 1, 2, 4 and 8 second retries, exhaustion without a toast, unmount and the unrepeated errors.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-unit.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-quality.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-unit.txt": "4d3f40062920289eee39108cc00d86c0d8e1ecfb37cc3471fe5f0d8485aca8f2",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-quality.txt": "4598982e242a37e5889f10ca0e097d747a5399d56a2de3c10eb3679bde94287e"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after merging main, which changed the shared save provider. Earlier attempts remain as history."
  },
  {
    "id": "stored-but-not-refreshed",
    "attempt": 6,
    "revision": "890ad69de8c1b22755480b7baba8e91d4ad88ca3",
    "digest": "a810132f546426b3d564e70ec52f2c70a4f5459bede87b38e2f1659cda94b604",
    "observed": "Hook tests pass: returned values stay saved when the following refresh fails.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-unit.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-quality.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-unit.txt": "4d3f40062920289eee39108cc00d86c0d8e1ecfb37cc3471fe5f0d8485aca8f2",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/merged/web-quality.txt": "4598982e242a37e5889f10ca0e097d747a5399d56a2de3c10eb3679bde94287e"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after merging main, which changed the shared save provider. Earlier attempts remain as history."
  },
  {
    "id": "retry-rejected-save",
    "attempt": 7,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "dadf1bd32bc5f8df8112674fab74c568bec34b25c6695467fb3d103d1955d075",
    "observed": "The focused web storage suite passes the persistence retry cases, including delayed structured rejection, exhausted attempts, draft retention and one final save.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused storage test attempt after review changed the shared save provider and E2E assertions; earlier attempts remain as history.",
    "proof_environment": "Local Vitest storage hook, API and settings component tests."
  },
  {
    "id": "stored-but-not-refreshed",
    "attempt": 7,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "dadf1bd32bc5f8df8112674fab74c568bec34b25c6695467fb3d103d1955d075",
    "observed": "The focused web storage suite passes the case where a successful save remains saved after the follow-up policy refresh fails.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused storage test attempt after review changed the shared save provider and E2E assertions; earlier attempts remain as history.",
    "proof_environment": "Local Vitest storage hook, API and settings component tests."
  },
  {
    "id": "retry-rejected-save",
    "attempt": 8,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "7fb6fccc268edde1513f34309fbc54ff34ffb6e224d2e4e4d79785b11f8dd73a",
    "observed": "Hook and settings tests pass. Desktop and phone E2E show structured 503 retry, one successful real-server PATCH and readback; exhausted retries keep the draft and preserve the old server value.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/desktop-e2e.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/phone-e2e-final.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-retrying.png",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-exhausted.png",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-retrying.png",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-exhausted.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-exhausted.png": "cb4b6cd282de561adf65ddc34979898acf062baf71b718337576dc47e14eb6f9",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-retrying.png": "479dbd29d18489b3b42cfe6ea045740aa18464fc84b4fdcb66d5643e334b93cd",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-exhausted.png": "1aed9f091b1a7389c151bcfc548dbba7fae6ce5d082c7a74c7080081cd9d4c89",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-retrying.png": "e81838da5a5933e3ccfbf562f3b9a8405dd90dd61a70b1636c2151fb6f17bb31",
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
    "id": "stored-but-not-refreshed",
    "attempt": 8,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "7fb6fccc268edde1513f34309fbc54ff34ffb6e224d2e4e4d79785b11f8dd73a",
    "observed": "Hook and settings tests pass. Desktop and phone E2E show a successful PATCH remains saved and clean when only the follow-up policy GET fails.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/desktop-e2e.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/phone-e2e-final.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log"
    ],
    "sha256": {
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
  }
]
```
