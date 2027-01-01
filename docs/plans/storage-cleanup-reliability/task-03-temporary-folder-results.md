---
id: "03-temporary-folder-results"
specification_version: 1
title: "Make temporary folder results readable"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-005
acceptance_criteria:
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.1
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.2
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.3
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.4
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.5
system_design:
  - ../../specs/system-page/system-design/storage-cleanup-reliability.md
---

# Task 03: Make temporary folder results readable

## Summary

Ignore files that vanish, group real problems with counts, and show readable sizes.

## In scope

- The tolerant scan option, separate counts and structured issues.
- Grouped text, Technical details and sizes in the storage overview.
- One sentence for an unreachable Docker service.

## Out of scope

- Cleaning unowned temporary files.
- Totals, sorting and the scan deadline.

## Acceptance

- A busy temporary folder without unreadable entries is shown as measured.
- Permission problems appear as one sentence with a count.
- Older responses remain readable.

## UI mocks

The approved mocks are kept locally in the task workspace and are not part of the change. This order covers UI-05, UI-06. Names, sizes and paths are illustrative. Row order, visible notes and actions are required.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/storage/filescan/measure.go",
    "apps/backend/internal/system/storage/filescan/measure_test.go",
    "apps/backend/internal/system/storage/handler.go",
    "apps/backend/internal/system/storage/handler_test.go",
    "apps/backend/internal/system/storage/tempstore/provider.go",
    "apps/backend/internal/system/storage/tempstore/provider_test.go",
    "apps/backend/internal/system/storage/types.go",
    "apps/web/components/settings/system/storage/storage-overview-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.tsx",
    "apps/web/components/settings/system/storage/storage-overview-resources.test.ts",
    "apps/web/components/settings/system/storage/storage-overview-resources.ts",
    "apps/web/components/settings/system/storage/storage-overview-temporary-diagnostics.test.tsx",
    "apps/web/components/settings/system/storage/storage-overview-temporary-diagnostics.ts",
    "apps/web/components/settings/system/storage/storage-overview-temporary-format.ts",
    "apps/web/components/settings/system/storage/storage-temporary-entries.tsx",
    "apps/web/components/settings/system/storage/storage-units.test.ts",
    "apps/web/components/settings/system/storage/storage-units.ts",
    "apps/web/lib/api/domains/system-api.test.ts",
    "apps/web/lib/browser-demo/system-runtime.ts",
    "apps/web/lib/types/system-storage.ts",
    "apps/web/lib/types/system.ts",
    "apps/web/lib/utils/format-bytes.test.ts",
    "apps/web/lib/utils/format-bytes.ts",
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
      "id": "vanished-and-excluded",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.1",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.2"
      ],
      "owner": "03-temporary-folder-results",
      "setup": "A temporary root whose files disappear during the scan, plus links, sockets and an injected other mount.",
      "action": "Measure it with the tolerant and the strict option.",
      "expected": "The tolerant result is measured with an excluded count and no warning. The strict caller and a missing root behave as before.",
      "check": "Run the filescan and tempstore tests.",
      "surfaces": []
    },
    {
      "id": "grouped-problems",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.3",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.5"
      ],
      "owner": "03-temporary-folder-results",
      "setup": "More than ten unreadable folders, a deadline, an unavailable Docker service, and an older response with raw warnings.",
      "action": "Measure and render the overview.",
      "expected": "The count is complete and the samples are limited to ten. The row has one sentence per problem. Raw text is only in closed details.",
      "check": "Run the tempstore tests and the overview component tests.",
      "surfaces": []
    },
    {
      "id": "readable-entry-sizes",
      "ac": ["AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.4"],
      "owner": "03-temporary-folder-results",
      "setup": "Entries from bytes to gigabytes.",
      "action": "Render the entry list.",
      "expected": "Each size has a readable unit and the order is unchanged.",
      "check": "Run the overview component tests.",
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
(cd apps/backend && go test -trimpath -race ./internal/system/storage/filescan ./internal/system/storage/tempstore)
(cd apps/web && pnpm exec vitest run --maxWorkers=3 components/settings/system/storage/storage-overview)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- Other `filescan` callers must opt in. A missing root must remain unavailable.
- Permission tests must not run as root, or they need an injected error.

## Parallelism

`parallel-safe with task 01; task 04 follows this order because both edit locale files`

## Inputs

- [Requirement 005](../../specs/system-page/requirements/storage-cleanup-reliability.md) and [measurement](../../specs/system-page/system-design/storage-cleanup-reliability.md#temporary-folder-measurement).
- `tolerateWalkError`, `tolerateInfoError`, `markSkipped` and `normalizeTemporaryWarnings`.

## Results

```json
[
  {
    "id": "vanished-and-excluded",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "f8ccc347d1d7d7dc39ec7e89b3ca1ab4a3508d452f9432528a7d9f2c977e7ed7",
    "observed": "The race tests pass: missing entries below the root are tolerated only in the selected mode, a missing root stays unavailable, and excluded links, sockets and mounts stay separate from read failures.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/backend-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/backend-focused.txt": "baff9ce5e741c6f749d6f95aa1130dfd5126b7e68d47d53779e1f7d84e36d3bf"
    },
    "verdict": "pass"
  },
  {
    "id": "grouped-problems",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "f8ccc347d1d7d7dc39ec7e89b3ca1ab4a3508d452f9432528a7d9f2c977e7ed7",
    "observed": "The race tests cover grouped issue counts and the ten-path sample cap. Overview tests pass for one permission and read sentence, the deadline fallback, one Docker-unavailable sentence, and paths and raw warnings under closed Technical details.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/backend-focused.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/ui-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/backend-focused.txt": "baff9ce5e741c6f749d6f95aa1130dfd5126b7e68d47d53779e1f7d84e36d3bf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/ui-focused.txt": "6f8fd7ab96a4e2004d96c522ceb4f2c05aa36d96788fbe4126823ff6fccb56fb"
    },
    "verdict": "pass"
  },
  {
    "id": "readable-entry-sizes",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "f8ccc347d1d7d7dc39ec7e89b3ca1ab4a3508d452f9432528a7d9f2c977e7ed7",
    "observed": "Overview tests pass for readable byte and mebibyte entry sizes, partial completeness and ownership details.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/ui-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-03/ui-focused.txt": "6f8fd7ab96a4e2004d96c522ceb4f2c05aa36d96788fbe4126823ff6fccb56fb"
    },
    "verdict": "pass"
  },
  {
    "id": "vanished-and-excluded",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "3a24288f086e47ef33b9ea2d094196704c05f967fa4a44eaef87d81dafc62eb9",
    "observed": "The filescan and tempstore race tests pass: vanished children are tolerated only in tolerant mode, missing roots stay unavailable, and links, sockets and mounts remain separately excluded.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-03-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-03-race.txt": "5fb3a84d1172cd42fbff559c66d5c41802a0b0ab08c24c32f39ff63cb91853ae"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt against the current temp-folder and API inputs."
  },
  {
    "id": "grouped-problems",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "3a24288f086e47ef33b9ea2d094196704c05f967fa4a44eaef87d81dafc62eb9",
    "observed": "Race tests cover grouped issue counts and the ten-path sample cap. The storage component suite passes the grouped permission/read summary, deadline fallback, one Docker-unavailable sentence, and closed Technical details behavior.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-03-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-03-race.txt": "5fb3a84d1172cd42fbff559c66d5c41802a0b0ab08c24c32f39ff63cb91853ae",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027"
    },
    "verdict": "pass",
    "resolution": "Refreshed both backend and UI evidence after the shared storage inputs changed."
  },
  {
    "id": "readable-entry-sizes",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "3a24288f086e47ef33b9ea2d094196704c05f967fa4a44eaef87d81dafc62eb9",
    "observed": "The storage component suite passes byte and mebibyte formatting, partial completeness and ownership detail cases.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/web-storage-focused.txt": "314c5961d5611c7a71298ef5a18fda7751d826145967d870c6adabccc3424027"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale UI receipt against the current storage component inputs."
  },
  {
    "id": "vanished-and-excluded",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "d3c10edfc0eaf47698915acf330f3671f083a2aa567c18ac4aa9f02d60da305b",
    "observed": "In the isolated storage checkout, `(cd apps/backend && go test -trimpath -race ./internal/system/storage/filescan ./internal/system/storage/tempstore)` passes the vanished-entry and excluded-path cases.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-03-filescan-tempstore-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-03-filescan-tempstore-race.txt": "baff9ce5e741c6f749d6f95aa1130dfd5126b7e68d47d53779e1f7d84e36d3bf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "grouped-problems",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "d3c10edfc0eaf47698915acf330f3671f083a2aa567c18ac4aa9f02d60da305b",
    "observed": "The isolated filescan/tempstore race tests and focused web tests pass. Partial results group problem counts and messages without folding omitted sizes into the measured total.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-03-filescan-tempstore-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-03-filescan-tempstore-race.txt": "baff9ce5e741c6f749d6f95aa1130dfd5126b7e68d47d53779e1f7d84e36d3bf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "readable-entry-sizes",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "d3c10edfc0eaf47698915acf330f3671f083a2aa567c18ac4aa9f02d60da305b",
    "observed": "The isolated focused web tests pass the largest-entry formatting cases, including byte, MB, and unavailable measurements.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-03-filescan-tempstore-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-03-filescan-tempstore-race.txt": "baff9ce5e741c6f749d6f95aa1130dfd5126b7e68d47d53779e1f7d84e36d3bf",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/web-storage-focused.txt": "e96f73cb4fc65f2e837bea869fb7563ab716a37aa9a4847055594e9dd74d4cdf"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "vanished-and-excluded",
    "observed": "The uncached race run passes filescan and tempstore coverage for vanished children, unavailable roots, and separately excluded links, sockets, and mounts.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/backend-focused-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8e3fdb1fe028ce070469005927a049e1fe9dbb6eef538f5476f8982e2b4c4a84",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/backend-focused-refresh.txt": "cc1d367e20cd0883bef98f2c44bd4ac0e564a8c55465a9cf98de6897886a179f"
    }
  },
  {
    "id": "grouped-problems",
    "observed": "Fresh backend race and web component checks pass grouped permission/read issues, the bounded path sample, deadline fallback, and Docker-unavailable messaging.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/backend-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8e3fdb1fe028ce070469005927a049e1fe9dbb6eef538f5476f8982e2b4c4a84",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/backend-focused-refresh.txt": "cc1d367e20cd0883bef98f2c44bd4ac0e564a8c55465a9cf98de6897886a179f",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "readable-entry-sizes",
    "observed": "Fresh component tests pass byte/MB size formatting, partial-state labels, and ownership details; web typecheck, lint, and locale checks pass.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt"
    ],
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8e3fdb1fe028ce070469005927a049e1fe9dbb6eef538f5476f8982e2b4c4a84",
    "verdict": "pass",
    "resolution": "Fresh focused checks and evidence were recorded against the current order inputs; earlier attempts remain as history.",
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-focused-refresh.txt": "7da82005added04daccfde50c9e4ab16a692173a24d614b3186956191cccc7ed",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-refresh/web-quality-refresh.txt": "6d0c90f12bb35c41b9adb2f28e706e430ef9171e5dd6c93c47530e9c43c9b3b3"
    }
  },
  {
    "id": "vanished-and-excluded",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "ef5b6d9b6b8119104a8535cbc326f93c3b4bb7037e89e6f06e2165905705a35d",
    "observed": "Storage race tests pass tolerated missing entries, the strict missing root and separate excluded counts.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt": "f519bed38f9e3d2a91652f512ebf3c234e7541725b701edf9d13f1d93a30d3f0"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "grouped-problems",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "ef5b6d9b6b8119104a8535cbc326f93c3b4bb7037e89e6f06e2165905705a35d",
    "observed": "Race and component tests pass. The general partial sentence is not repeated when structured issues exist.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt": "f519bed38f9e3d2a91652f512ebf3c234e7541725b701edf9d13f1d93a30d3f0",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-unit.txt": "e4e2710344b80a0d25d908a332efe6bddf944e556339087a5cb9290cd287f27a",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/web-quality.txt": "862ab214af4811c0a43813a8c5c0302b32540ac0795125c5f136edfb79f06239"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "readable-entry-sizes",
    "attempt": 5,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "ef5b6d9b6b8119104a8535cbc326f93c3b4bb7037e89e6f06e2165905705a35d",
    "observed": "Component tests pass sizes, partial labels and ownership.",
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
    "id": "vanished-and-excluded",
    "attempt": 6,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "a17f613c15d2b45dbabe2ae767c060b85729bdc8f5727bd76fcc840f705fe786",
    "observed": "Filescan and temporary-store tests pass under the race detector for vanished entries, incomplete measurements and exclusion from totals.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt": "1fa751aa6c675acc8ba8f0053b3f96e42bef62d119fbc47a730752ada112621b"
    },
    "verdict": "pass",
    "resolution": "Fresh focused test attempt against the amended inputs; earlier attempts remain as history.",
    "proof_environment": "Local Go race tests and web Vitest."
  },
  {
    "id": "grouped-problems",
    "attempt": 6,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "a17f613c15d2b45dbabe2ae767c060b85729bdc8f5727bd76fcc840f705fe786",
    "observed": "Temporary-store and overview tests pass; grouped reasons and partial results stay available when individual entries cannot be measured.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt": "1fa751aa6c675acc8ba8f0053b3f96e42bef62d119fbc47a730752ada112621b",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused test attempt against the amended inputs; earlier attempts remain as history.",
    "proof_environment": "Local Go race tests and web Vitest."
  },
  {
    "id": "readable-entry-sizes",
    "attempt": 6,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "a17f613c15d2b45dbabe2ae767c060b85729bdc8f5727bd76fcc840f705fe786",
    "observed": "The web storage suite passes component tests for formatted sizes, grouped warnings and responsive overview rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/web-storage-focused.txt": "dcd9eddf72fed3dc717890dc5ac4970a3a23e9d57974802e0255f3d75fae15e4"
    },
    "verdict": "pass",
    "resolution": "Fresh focused test attempt against the amended inputs; earlier attempts remain as history.",
    "proof_environment": "Local Go race tests and web Vitest."
  },
  {
    "id": "vanished-and-excluded",
    "attempt": 7,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "857c8b1b4a490ae61244ed9036486e641cdb4d50016ff011f769659ee10a4efc",
    "observed": "Race tests pass for filescan and tempstore; the web storage component suite also passes.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/task03-backend-race.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/task03-backend-race.log": "baff9ce5e741c6f749d6f95aa1130dfd5126b7e68d47d53779e1f7d84e36d3bf",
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
    "id": "grouped-problems",
    "attempt": 7,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "857c8b1b4a490ae61244ed9036486e641cdb4d50016ff011f769659ee10a4efc",
    "observed": "Storage component tests pass. Fresh desktop and phone journeys show the grouped permission sentence; the mocked response supplies the denied paths.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/desktop-e2e.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/phone-e2e-final.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-temporary.png",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-temporary.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-temporary.png": "60e514e4abb49927e6456f778725341329deb47f9162c0d71e0b151c4a926f17",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-temporary.png": "7874fa31a051c9db9960b97881c69f1b279e2b6f8411fc4e19e0f5dadea80a54",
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
    "id": "readable-entry-sizes",
    "attempt": 7,
    "revision": "56448144f800da9319eaa3412888792a527b36c0",
    "digest": "857c8b1b4a490ae61244ed9036486e641cdb4d50016ff011f769659ee10a4efc",
    "observed": "Storage component tests pass. Fresh desktop and phone captures show the measured 858.3 MB entry and readable ownership; the phone page does not scroll sideways.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-focused-vitest.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/desktop-e2e.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/phone-e2e-final.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-typecheck.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-lint.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/web-i18n-check-parity.log",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-temporary.png",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-temporary.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/desktop-temporary.png": "60e514e4abb49927e6456f778725341329deb47f9162c0d71e0b151c4a926f17",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-fix-20270101/cap/phone-temporary.png": "7874fa31a051c9db9960b97881c69f1b279e2b6f8411fc4e19e0f5dadea80a54",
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
