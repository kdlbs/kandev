---
id: "01-medium-icon"
specification_version: 1
title: "Add the optional medium icon"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-MEDIUM-PRIORITY-ICON-001
acceptance_criteria:
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.1
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.2
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.3
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.4
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.5
  - AC-TASKS-MEDIUM-PRIORITY-ICON-001.6
system_design:
  - ../../specs/tasks/system-design/task-priority-visibility.md
---

# Task 01: Add the optional medium icon

## Summary

Add the setting **Show icon for medium priority**, off by default. While it is on,
medium tasks show their own icon wherever the other priorities show theirs.

## In scope

- The user setting from storage to the web store, including the live event and the boot payload.
- The icon in the shared priority indicator and one settings row.
- Texts in every supported locale, and paragraphs in `docs/public/configuration.md` and
  `docs/public/tasks-and-workflows.md`.

## Out of scope

- A different default, the other icons, priority menus and sorting.
- Schema and migration changes.

## Acceptance

- With the setting off, every surface looks as before.
- With it on, the board, the task switcher and the task list show the medium icon on desktop and phone.
- A missing or unknown priority shows no icon in either state.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers
AC-TASKS-MEDIUM-PRIORITY-ICON-001.2 and AC-TASKS-MEDIUM-PRIORITY-ICON-001.3. UI-02 covers
AC-TASKS-MEDIUM-PRIORITY-ICON-001.1.

```text
UI-01, desktop and phone
Off (default)                On
  Fix the payment outage ^^    Fix the payment outage ^^
  Speed up the search    ^     Speed up the search    ^
  Update the guide             Update the guide       =
  Rename a label         v     Rename a label         v

UI-02
  Show icon for medium priority                         [ off ]
  Medium is the default priority, so it has no icon unless you turn this on.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/backendapp/boot_state_routes_test.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/service/medium_priority_icon_test.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/store/medium_priority_icon_preference_test.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/web/app/tasks/rich-task-list-row.test.tsx",
    "apps/web/components/kanban-card-content.test.tsx",
    "apps/web/components/kanban-card-priority-indicator.tsx",
    "apps/web/components/settings/medium-priority-icon-settings.test.tsx",
    "apps/web/components/settings/medium-priority-icon-settings.tsx",
    "apps/web/components/settings/task-behavior-settings.tsx",
    "apps/web/components/settings/task-behavior-tabs.test.ts",
    "apps/web/components/settings/task-behavior-tabs.ts",
    "apps/web/components/task/task-item-priority.test.tsx",
    "apps/web/components/task/task-priority-indicator.test.tsx",
    "apps/web/components/task/task-priority-indicator.tsx",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/kanban/medium-priority-icon.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-medium-priority-icon.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-task-priority.spec.ts",
    "apps/web/e2e/tests/kanban/task-priority.spec.ts",
    "apps/web/hooks/use-ensure-user-settings.test.ts",
    "apps/web/lib/settings-discovery/catalog/index.ts",
    "apps/web/lib/settings-discovery/catalog/preferences.ts",
    "apps/web/lib/settings-discovery/catalog/task-behavior.ts",
    "apps/web/lib/settings-discovery/contract.generated.json",
    "apps/web/lib/settings-discovery/profile-contract.generated.json",
    "apps/web/lib/ssr/medium-priority-icon-user-settings.test.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/lib/ws/handlers/users.test.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "docs/public/configuration.md",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "stored-setting",
      "ac": [
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.1",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.6"
      ],
      "owner": "01-medium-icon",
      "setup": "User settings without the value, with null, with false and with true.",
      "action": "Load the settings, change the value, and receive the change in an open client.",
      "expected": "A missing value is off. A saved value survives storage, the event and the boot payload. An open client applies it.",
      "check": "Run the Go tests of the user, settings catalog and backendapp packages, and the web tests for the settings row, the mapping and the event handler.",
      "surfaces": []
    },
    {
      "id": "icon-by-setting",
      "ac": [
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.2",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.3",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.4",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.5"
      ],
      "owner": "01-medium-icon",
      "setup": "Each priority, a missing one and an unknown one, on a card, a sidebar row and a list row, with the setting off and on.",
      "action": "Render the title line.",
      "expected": "Medium shows its own shape and the name Priority Medium only while the setting is on. The others never change.",
      "check": "Run the web tests of the indicator, the card, the sidebar row and the list row.",
      "surfaces": []
    },
    {
      "id": "turn-it-on",
      "ac": [
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.1",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.2",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.3",
        "AC-TASKS-MEDIUM-PRIORITY-ICON-001.4"
      ],
      "owner": "01-medium-icon",
      "setup": "One task of each priority on desktop, and a medium task on the emulated phone, with the default setting.",
      "action": "Turn the setting on in Task Behavior, save, and open the board, the task switcher and, on desktop, the task list.",
      "expected": "UI-01 and UI-02 are shown. The medium task has no icon before the change and shows it on every surface after it.",
      "check": "Run medium-priority-icon.spec.ts and mobile-medium-priority-icon.spec.ts, with the existing priority tests as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/setting",
        "desktop/board",
        "phone/task-switcher"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && for part in 1 2 3 4; do pnpm exec vitest run --shard=$part/4 || exit $?; done)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/backend && go test -trimpath ./internal/user/... ./internal/settingscatalog/... ./internal/backendapp/... && go run ./cmd/settings-catalog --check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/medium-priority-icon.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-medium-priority-icon.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/kanban/task-priority.spec.ts e2e/tests/task/task-list.spec.ts e2e/tests/settings/task-behavior-concise-help.spec.ts e2e/tests/task/sidebar-layout.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/kanban/mobile-task-priority.spec.ts e2e/tests/task/mobile-sidebar-task-actions.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The indicator is drawn on every row. It reads the store only for medium tasks and
  selects one boolean, so rows do not render again for other changes.

## Parallelism

`sequential`

## Inputs

- [Medium indicator requirement](../../specs/tasks/requirements/medium-priority-icon.md#req-tasks-medium-priority-icon-001-a-person-can-turn-on-an-indicator-for-medium)
  and [design](../../specs/tasks/system-design/task-priority-visibility.md#components-and-responsibilities).
- `apps/web/components/settings/unread-task-dot-settings.tsx`: the pattern for the settings row.

## Results

```json
[
  {
    "id": "stored-setting",
    "attempt": 1,
    "revision": "814f8d7170 + working tree",
    "digest": "c496394cb5d57d38d502bd03c4caa79cdb95435e30b628bb0f54a3e0f46ff940",
    "command": "cd apps/backend && go test ./internal/user/... ./internal/settingscatalog/... ./internal/backendapp/... && go run ./cmd/settings-catalog --check\ncd apps/web && for part in 1 2 3 4; do pnpm exec vitest run --shard=$part/4; done",
    "observed": "The setting is off without a stored value, survives a reload and reaches the page through the boot state and the live update. The settings catalog check passed. The PostgreSQL variants did not run here. 37,730 web tests passed. 28 more failed on this machine and do not touch this change: 4 expect the UTC time zone and pass with TZ=UTC, the other 24 fail the same way on the base commit.",
    "evidence": [
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/go.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web1.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web2.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web3.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web4.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/go.log": "9ab40bd876dcdfc85ff4960af39f244735520a8dead94852aeb3eac59540e2da",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web1.log": "d2e49e92f654d8ff65fe26e508a0affadd3e11dcba5e5b44bc9d9dfd400d6990",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web2.log": "109dce70fbadc6dd557f9c73e8f8c25b64ecece04992ae5d376cce91e845f4a1",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web3.log": "398a68e354a391bf8548bbdf2cbfcc5cb72930495c91e2c6c6b46c6ceac48ed9",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web4.log": "dd9dbacc33e35ae3f080d054656734bd8acc39f08f62e0e8fc086650cb412c33"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "icon-by-setting",
    "attempt": 1,
    "revision": "814f8d7170 + working tree",
    "digest": "c496394cb5d57d38d502bd03c4caa79cdb95435e30b628bb0f54a3e0f46ff940",
    "command": "cd apps/web && for part in 1 2 3 4; do pnpm exec vitest run --shard=$part/4; done\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "Medium showed its icon with the setting on and nothing with it off. Critical, high and low kept theirs, and a missing or unknown priority showed nothing. All locales have the new texts. 37,730 web tests passed. 28 more failed on this machine and do not touch this change: 4 expect the UTC time zone and pass with TZ=UTC, the other 24 fail the same way on the base commit.",
    "evidence": [
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web1.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web2.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web3.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web4.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/typecheck.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/lint.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web1.log": "d2e49e92f654d8ff65fe26e508a0affadd3e11dcba5e5b44bc9d9dfd400d6990",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web2.log": "109dce70fbadc6dd557f9c73e8f8c25b64ecece04992ae5d376cce91e845f4a1",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web3.log": "398a68e354a391bf8548bbdf2cbfcc5cb72930495c91e2c6c6b46c6ceac48ed9",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/web4.log": "dd9dbacc33e35ae3f080d054656734bd8acc39f08f62e0e8fc086650cb412c33",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/typecheck.log": "ba97ab47bc9bc40bb7109c180f2f7d3534ba184acbc9e5935534bae3e6a7eb91",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/lint.log": "dcbb0fd410b9e18cef7455c99d5fe68998430e77629e867cd4d5d1fccfed9fc2",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/i18n.log": "5b6c1406f4d60ebd91901be982cf3b5e83b9e139166b9baa949552ccc5ba24bc"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "turn-it-on",
    "attempt": 1,
    "revision": "814f8d7170 + working tree",
    "digest": "c496394cb5d57d38d502bd03c4caa79cdb95435e30b628bb0f54a3e0f46ff940",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/medium-priority-icon.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-medium-priority-icon.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/kanban/task-priority.spec.ts e2e/tests/task/task-list.spec.ts e2e/tests/settings/task-behavior-concise-help.spec.ts e2e/tests/task/sidebar-layout.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/kanban/mobile-task-priority.spec.ts e2e/tests/task/mobile-sidebar-task-actions.spec.ts -- --retries=0",
    "observed": "Turning the setting on showed the icon on the board, in the sidebar, in the task list and in the phone task switcher, also after a reload. The control files passed: 33 tests on desktop and 19 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/e2e-desktop.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/e2e-phone.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/control-desktop.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/e2e-desktop.log": "97fe50cc7ee7e69e588304fc22618b3f0dc032ee6e4845ffbcd0612da7fd7e39",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/e2e-phone.log": "c4339e1333cf1646506c5b7ba363d1d9f5732ae14b074d553b857b33bf79bae2",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/control-desktop.log": "7ac4cdfbbb50a715413f8461b9cfedf0014083b3d0b7b8f85f34d0270ca3926d",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/control-phone.log": "6890d117973cdd6646c2f40c83179344a38edc2b0e148b1885e96fdf6058eeeb",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/desktop-setting.png": "6aabd83f881c5ca950efa5756992ae6e8f3a11b3da07778dfb5f455ef4a9966c",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/desktop-board.png": "2d64bc261ebc33eb7ce99bb00c256d97b1789860281b103c0a3eaa483a403e89",
      "~/.cache/kdev-control/runs/medium-priority-icon/a1/phone-switcher.png": "5f90b8ffb105e2b931cb016c76a09ae9b4dbe72cea742d04159b57eb74537d7c"
    },
    "verdict": "pass",
    "review": {
      "desktop/setting": {
        "capture": "~/.cache/kdev-control/runs/medium-priority-icon/a1/desktop-setting.png",
        "simplicity_verdict": "pass",
        "simplicity": "One switch in the existing list, with one line of help.",
        "visual_verdict": "pass",
        "visual": "The row lines up with the rows around it and the text stays on one line."
      },
      "desktop/board": {
        "capture": "~/.cache/kdev-control/runs/medium-priority-icon/a1/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The icon takes the place the other priorities use. No new text.",
        "visual_verdict": "pass",
        "visual": "The muted equals sign is readable and stays behind the red, orange and blue icons."
      },
      "phone/task-switcher": {
        "capture": "~/.cache/kdev-control/runs/medium-priority-icon/a1/phone-switcher.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row as before with one small icon.",
        "visual_verdict": "pass",
        "visual": "The icon sits beside the title and the row keeps its height and actions."
      }
    }
  },
  {
    "id": "stored-setting",
    "attempt": 2,
    "revision": "cc59532788 + working tree",
    "digest": "10532bba9c339cab56e2800319de38de485e0dd674c857c695c89281070fc2d5",
    "command": "cd apps/backend && go test -trimpath ./internal/user/... ./internal/settingscatalog/... ./internal/backendapp/... ; go run -trimpath ./cmd/settings-catalog --check && golangci-lint run ./internal/user/... ./internal/settingscatalog/...\ncd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 --shard=1/4 # and 2/4, 3/4, 4/4",
    "observed": "The setting is off without a stored value, survives a reload and reaches the page through the boot state and the live update. A late answer to an own save no longer replaces a newer value, and an edit made during a save stays. The settings catalog check and the Go lint passed. The Go tests passed except two usage history tests in backendapp, TestUsageHistoryToggleOffStopsWritesAndKeepsErasure and TestUsageHistoryToggleReenableCatchesUpOffPeriodWork, which fail the same way on the base commit. They also failed in attempt 1, and its entry does not say so. The PostgreSQL variants did not run here. 37,737 web tests passed. 24 more failed on this machine the same way as on the base commit. After that run, two repeated texts in the test file of the setting became constants, and that file ran again: 5 passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/go.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/go-base.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/go-check.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web-setting.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web1.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web2.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web3.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web4.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/go.log": "b85bf076e00293cd1aaa33f3ed0ad22f5f18d7c1b8488a1e102c71e6e9a8338c",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/go-base.log": "2b0f2b9f527160dabe6e17259e29bcfd40ae00afe5efdeaa813980af8d436b9d",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/go-check.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web-setting.log": "b17b463763406e45d20fdc7239878aa4bff05af111af51af60d588c4fb793ad6",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web1.log": "e015f92e2c51a9afc1e4826c3f7a226091f990156ddb20397aa703172481a532",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web2.log": "046fb47ddae83863742a95e883dee723f4c39155ab559caea895d5e04e41383d",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web3.log": "7ddb7dc6d7e1dfe0b3c71fdb6a4474b46b79675cffb1b9226cd69cb98899b3d7",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web4.log": "4c73576181f8d44a5e1a2cc2f09cfa3b3553a6d7075fec9605b3bfb0ba826ac5"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "After a review, the switch keeps a newer value and an edit made during a save, the setting has a direct link in the settings catalog, and the browser tests wait for the save. All checks ran again on the final code."
  },
  {
    "id": "icon-by-setting",
    "attempt": 2,
    "revision": "cc59532788 + working tree",
    "digest": "10532bba9c339cab56e2800319de38de485e0dd674c857c695c89281070fc2d5",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 --shard=1/4 # and 2/4, 3/4, 4/4\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "Medium showed its icon with the setting on and nothing with it off. Critical, high and low kept theirs, and a missing or unknown priority showed nothing. Typecheck, lint and locale checks passed. 37,737 web tests passed. 24 more failed on this machine the same way as on the base commit.",
    "evidence": [
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web1.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web2.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web3.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web4.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web1.log": "e015f92e2c51a9afc1e4826c3f7a226091f990156ddb20397aa703172481a532",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web2.log": "046fb47ddae83863742a95e883dee723f4c39155ab559caea895d5e04e41383d",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web3.log": "7ddb7dc6d7e1dfe0b3c71fdb6a4474b46b79675cffb1b9226cd69cb98899b3d7",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/web4.log": "4c73576181f8d44a5e1a2cc2f09cfa3b3553a6d7075fec9605b3bfb0ba826ac5",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/static.log": "e0ee87898c98d4ad2017425d018268cbd2df0a0f7a7f0caac1186bb89b89b914"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "After a review, the switch keeps a newer value and an edit made during a save, the setting has a direct link in the settings catalog, and the browser tests wait for the save. All checks ran again on the final code."
  },
  {
    "id": "turn-it-on",
    "attempt": 2,
    "revision": "cc59532788 + working tree",
    "digest": "10532bba9c339cab56e2800319de38de485e0dd674c857c695c89281070fc2d5",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/medium-priority-icon.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-medium-priority-icon.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/kanban/task-priority.spec.ts e2e/tests/task/task-list.spec.ts e2e/tests/settings/task-behavior-concise-help.spec.ts e2e/tests/task/sidebar-layout.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/kanban/mobile-task-priority.spec.ts e2e/tests/task/mobile-sidebar-task-actions.spec.ts -- --retries=0",
    "observed": "Turning the setting on showed the icon on the board, in the sidebar, in the task list and in the phone task switcher, also after a reload. The control files passed: 33 tests on desktop and 19 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/e2e-desktop.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/e2e-phone.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/control-desktop.log",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/e2e-desktop.log": "ef96f963874b61b30fc69cc6cbba38a9422dd8e3f22173b2bd34b72bbb51a168",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/e2e-phone.log": "2e5cf0ce5f08b3f47047a6e57787f94a10e3f84ce71a99a676a95bf86f478b43",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/control-desktop.log": "7ac4cdfbbb50a715413f8461b9cfedf0014083b3d0b7b8f85f34d0270ca3926d",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/control-phone.log": "6890d117973cdd6646c2f40c83179344a38edc2b0e148b1885e96fdf6058eeeb",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/desktop-setting.png": "6aabd83f881c5ca950efa5756992ae6e8f3a11b3da07778dfb5f455ef4a9966c",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/desktop-board.png": "2d64bc261ebc33eb7ce99bb00c256d97b1789860281b103c0a3eaa483a403e89",
      "~/.cache/kdev-control/runs/medium-priority-icon/a2/phone-switcher.png": "5f90b8ffb105e2b931cb016c76a09ae9b4dbe72cea742d04159b57eb74537d7c"
    },
    "verdict": "pass",
    "review": {
      "desktop/setting": {
        "capture": "~/.cache/kdev-control/runs/medium-priority-icon/a2/desktop-setting.png",
        "simplicity_verdict": "pass",
        "simplicity": "One switch in the existing list, with one line of help.",
        "visual_verdict": "pass",
        "visual": "The row lines up with the rows around it and the text stays on one line."
      },
      "desktop/board": {
        "capture": "~/.cache/kdev-control/runs/medium-priority-icon/a2/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The icon takes the place the other priorities use. No new text.",
        "visual_verdict": "pass",
        "visual": "The muted equals sign is readable and stays behind the red, orange and blue icons."
      },
      "phone/task-switcher": {
        "capture": "~/.cache/kdev-control/runs/medium-priority-icon/a2/phone-switcher.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row as before with one small icon.",
        "visual_verdict": "pass",
        "visual": "The icon sits beside the title and the row keeps its height and actions."
      }
    },
    "resolution": "After a review, the switch keeps a newer value and an edit made during a save, the setting has a direct link in the settings catalog, and the browser tests wait for the save. All checks ran again on the final code."
  }
]
```
