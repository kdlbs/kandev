---
id: "04-journey-and-docs"
specification_version: 1
title: "Prove the journey and update docs"
status: done
wave: 4
depends_on:
  - "01-ignored-read-contract"
  - "02-files-panel"
  - "03-changes-panel"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-IGNORED-FILES-VISIBILITY-001
  - REQ-UI-IGNORED-FILES-VISIBILITY-002
  - REQ-UI-IGNORED-FILES-VISIBILITY-003
  - REQ-UI-IGNORED-FILES-VISIBILITY-004
acceptance_criteria:
  - AC-UI-IGNORED-FILES-VISIBILITY-001.1
  - AC-UI-IGNORED-FILES-VISIBILITY-001.3
  - AC-UI-IGNORED-FILES-VISIBILITY-001.5
  - AC-UI-IGNORED-FILES-VISIBILITY-001.6
  - AC-UI-IGNORED-FILES-VISIBILITY-002.1
  - AC-UI-IGNORED-FILES-VISIBILITY-002.2
  - AC-UI-IGNORED-FILES-VISIBILITY-002.4
  - AC-UI-IGNORED-FILES-VISIBILITY-002.5
  - AC-UI-IGNORED-FILES-VISIBILITY-003.2
  - AC-UI-IGNORED-FILES-VISIBILITY-003.3
  - AC-UI-IGNORED-FILES-VISIBILITY-004.1
system_design:
  - ../../specs/ui/system-design/ignored-files-visibility.md
---

# Task 04: Prove the journey and update docs

## Summary

Run the integrated desktop and phone journeys against a real repository and
update public documentation for the new option and moved action.

## In scope

- Desktop and phone Playwright specs with an ignored image fixture.
- Existing specs that open the three-dot workspace actions menu.
- `developer-tools.md` (moved **Open workspace folder**) and `git-operations.md` (new option).

## Out of scope

- New product behavior. Defects return to the owning order.

## Acceptance

- Both projects pass with an image written to an ignored folder during a turn.
- Public docs name the settings menu and contain no reference to the removed button.

## ASCII UI preview

Compare the rendered result with [every view in the plan](plan.md#ascii-ui-preview).
This order changes no UI.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/git/ignored-files-visibility.spec.ts",
    "apps/web/e2e/tests/git/mobile-ignored-files-visibility.spec.ts",
    "apps/web/e2e/tests/git/ignored-files-visibility-helpers.ts",
    "apps/web/e2e/tests/task/mobile-open-task-folder.spec.ts",
    "apps/web/e2e/tests/task/add-workspace-sources.spec.ts",
    "apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts",
    "docs/public/developer-tools.md",
    "docs/public/git-operations.md",
    "apps/backend/internal/agentctl/server/process/workspace_ignored_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_ignored_files_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_files_test.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/api/workspace.go",
    "apps/backend/internal/agentctl/server/api/workspace_ignored_files_test.go",
    "apps/backend/internal/agentctl/types/types.go",
    "apps/backend/internal/agentctl/types/streams/file.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/client_files.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers_test.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/service/service_test.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/store/sqlite_test.go",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/ssr/user-settings.test.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/types/workspace-files.ts",
    "apps/web/lib/ws/workspace-files.ts",
    "apps/web/lib/ws/workspace-files.test.ts",
    "apps/web/components/task/panel-settings-menu.tsx",
    "apps/web/components/task/panel-settings-menu.test.tsx",
    "apps/web/components/task/file-browser-toolbar.tsx",
    "apps/web/components/task/file-browser-toolbar.test.tsx",
    "apps/web/components/task/file-browser.tsx",
    "apps/web/components/task/file-browser-hooks.ts",
    "apps/web/components/task/file-browser-parts.tsx",
    "apps/web/components/task/file-browser-search.ts",
    "apps/web/components/task/file-browser-refresh.ts",
    "apps/web/components/task/file-browser-restore.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-tree-reader.ts",
    "apps/web/components/task/file-browser-tree-loader.ts",
    "apps/web/components/task/file-browser-ignored.test.tsx",
    "apps/web/components/task/file-browser-refresh-freshness.test.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/slices/session-runtime/types.ts",
    "apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts",
    "apps/web/lib/browser-demo/socket-runtime.ts",
    "apps/web/lib/browser-demo/socket-workspace-runtime.ts",
    "apps/web/hooks/domains/session/use-workspace-ignored-files.ts",
    "apps/web/hooks/domains/session/use-workspace-ignored-files.test.ts",
    "apps/web/components/task/changes-panel-header.tsx",
    "apps/web/components/task/changes-panel-header.test.tsx",
    "apps/web/components/task/changes-panel-header-actions.tsx",
    "apps/web/components/task/changes-panel-body.tsx",
    "apps/web/components/task/changes-panel-body-props.ts",
    "apps/web/components/task/changes-panel-body-context.test.tsx",
    "apps/web/components/task/changes-panel-data.tsx",
    "apps/web/components/task/changes-panel-timeline-content.tsx",
    "apps/web/components/task/changes-panel-timeline-types.ts",
    "apps/web/components/task/changes-panel-file-filter.ts",
    "apps/web/components/task/changes-panel-file-filter.test.ts",
    "apps/web/components/task/changes-file-tree-model.ts",
    "apps/web/components/task/changes-file-tree-model.test.ts",
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-model.test.ts",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/components/task/changes-timeline-working-tree.test.tsx",
    "apps/web/components/task/changes-panel-ignored-row.tsx",
    "apps/web/components/task/mobile/mobile-changes-panel.tsx",
    "apps/web/components/task/mobile/mobile-changes-panel.test.tsx",
    "apps/backend/internal/agentctl/server/process/workspace_ignored_search_budget_test.go",
    "apps/web/lib/settings-discovery/contract.generated.json",
    "apps/web/lib/settings-discovery/profile-contract.generated.json",
    "apps/web/components/task/changes-panel-body-ignored-filter.test.tsx",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go"
  ],
  "scenarios": [
    {
      "id": "ignored-files-journey",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-001.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.3",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.5",
        "AC-UI-IGNORED-FILES-VISIBILITY-001.6",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.1",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.2",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.4",
        "AC-UI-IGNORED-FILES-VISIBILITY-002.5",
        "AC-UI-IGNORED-FILES-VISIBILITY-003.2",
        "AC-UI-IGNORED-FILES-VISIBILITY-003.3",
        "AC-UI-IGNORED-FILES-VISIBILITY-004.1"
      ],
      "owner": "04-journey-and-docs",
      "setup": "A task repository with one unstaged file and an ignore rule",
      "action": "Turn the Changes choice on, have the agent write an ignored image during a turn, expand its folder and open it, stage all, and reload. In Files with the choice on, find the image by search and leave the query active; turn the choice off, then on again; clear the search and check the tree in both states",
      "expected": "The image appears in both panels by turn end without a reload and opens; only the real change is staged; counts never include it; the choice survives reload; the image is found with Files on, leaves the active results when off, and returns when on; the tree follows the same choice",
      "check": "Managed Playwright, both projects, with rendered comparison to UI-01 through UI-04",
      "surfaces": [
        "desktop/changes-menu",
        "desktop/changes-on",
        "desktop/files-menu",
        "desktop/files-off",
        "phone/changes-sheet",
        "phone/changes-on",
        "phone/files-sheet"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

The highest-risk journey is the original report: an image written to an ignored
folder never appears because nothing announces the write. The journey creates it
during a turn and forbids a reload before it is visible.

```bash
(cd apps/web && pnpm e2e:run --project chromium tests/git/ignored-files-visibility.spec.ts tests/task/add-workspace-sources.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/git/mobile-ignored-files-visibility.spec.ts tests/task/mobile-open-task-folder.spec.ts tests/task/mobile-add-workspace-sources.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/e2e/tests/git/ignored-files-visibility.spec.ts`
- `apps/web/e2e/tests/git/mobile-ignored-files-visibility.spec.ts`
- `apps/web/e2e/tests/git/ignored-files-visibility-helpers.ts`
- `apps/web/e2e/tests/task/mobile-open-task-folder.spec.ts`
- `apps/web/e2e/tests/task/add-workspace-sources.spec.ts`
- `apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts`
- `docs/public/developer-tools.md`
- `docs/public/git-operations.md`

## Dependencies

Tasks 01, 02, and 03.

## Risks

- The fixture must write the image during the turn, not before it, or the refresh path is not proven.

## Parallelism

`sequential`

## Inputs

- Requirement and all system-design sections.
- Patterns: `workspace-root-files.spec.ts` and its mobile counterpart.

## Results

```json
[
 {
  "id": "ignored-files-journey",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "9f4cdcd4669326cf884590da05f6addd28924db69033f6eb33ac3a2ba046cec7",
  "observed": "chromium 5 passed, mobile-chrome 4 passed. Captures match UI-01 to UI-04 structure. Deviation: the Files search header replaces the toolbar, so the choice is changed between searches, not during one.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium.log": "fa4443c06637265274c29301802bfbe2b3a82ad78938b89294a4a9eeafad9a61",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile.log": "7503eae0d727e0082acdc066127b82a24d791d63b0791bb3eeae010a8a4153fa",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop.png": "a9fe1f4f2c30d918d8f742dbeccc8a8a850db8f87c9d5fce8a41061331f75ddc",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone.png": "68c108a3af4be03e9c9db598b084268c566a865708db936c56ee4ded1d6eb2e6"
  },
  "verdict": "pass",
  "review": {
   "desktop": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Muted ignored rows stay readable with no clipping or overlap"
   },
   "mobile": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Muted ignored rows stay readable with no clipping or overlap"
   }
  }
 },
 {
  "id": "ignored-files-journey",
  "attempt": 2,
  "revision": "9b4f51cd9b+dirty",
  "digest": "5a209e9a1d776cf4bcb0826034f6f63032fd764e70df38c776e586cca10b9c84",
  "observed": "chromium 5 passed, mobile-chrome 4 passed. Captures match UI-01 to UI-04 structure. Deviation: the Files search header replaces the toolbar, so the choice is changed between searches, not during one.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium.log": "f1141baa788eb56e0c68ba58373af3f6922ceecd873cae641c3d2f0e7cd6f5bb",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile.log": "c85ae0b40a06786b65671f481da898ce0d4b819a0b6f56198d48d2d6645d02cb",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes-menu.png": "8955fcfb72f7c01636f1711fa365d878c0f2a4844ea99315fa1e8b55074ccf91",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes.png": "9f563d77b2d6dbf11df607070b994210b092cf773e4f8914f0fb0bf0ddf8c587",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-menu.png": "64959e318e4bd489112ecd42ce58e7f824e2d485dbbdd52f6aca5f1a333c64e3",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-off.png": "66e540e7738bed954de27f2364e1653c02c972020b970269923557a35830a388",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-sheet.png": "ec7b33bd75f5fe5eea6298aaa531499fe361720f99b4ff573812662411af98a9",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-changes.png": "68c108a3af4be03e9c9db598b084268c566a865708db936c56ee4ded1d6eb2e6",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-files-sheet.png": "938126b4f9267ddf73d7ac6b7c808bd8e0fbdb0eadeec883a781fc7ce3c6c19b"
  },
  "verdict": "pass",
  "review": {
   "desktop/changes-menu": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes-menu.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/changes-on": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/files-menu": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-menu.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/files-off": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-off.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/changes-sheet": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-sheet.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/changes-on": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-changes.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/files-sheet": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-files-sheet.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   }
  },
  "resolution": "Attempt 1 lacked captures for five of the seven named surfaces. The specs now capture all seven."
 },
 {
  "id": "ignored-files-journey",
  "attempt": 3,
  "revision": "aa4e7ac771+dirty",
  "digest": "933c8872c40912b9cb5ac61a4615964fcdcfa655dbeb5e9520b6977b03a2aee1",
  "observed": "chromium 5 passed, mobile-chrome 4 passed. Captures match UI-01 to UI-04 structure. Deviation: the Files search header replaces the toolbar, so the choice is changed between searches, not during one.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium-3.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium-3.log": "874ad0f985aab7905d5a4dce3d527d93081955802c32ab456b90ee41a68007e9",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile-3.log": "3ea31e60d6d5af0df67cd2e14411b78c93a954cc483c957f74b9369dbd723bf4",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes-menu.png": "9dbeb4bb49fda8cbe36c4dfe126eed0583816727027f8551eb05ed236391b6ab",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes.png": "df62f334d6dd8f663788a76dec52830b234aff4818c85fbe73627390d32b4788",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-menu.png": "64959e318e4bd489112ecd42ce58e7f824e2d485dbbdd52f6aca5f1a333c64e3",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-off.png": "66e540e7738bed954de27f2364e1653c02c972020b970269923557a35830a388",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-sheet.png": "ec7b33bd75f5fe5eea6298aaa531499fe361720f99b4ff573812662411af98a9",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-changes.png": "68c108a3af4be03e9c9db598b084268c566a865708db936c56ee4ded1d6eb2e6",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-files-sheet.png": "c526266989d0d6bfce11a24cf8c9aaee1e551bada6c86eaadba46863734c7fbe"
  },
  "verdict": "pass",
  "review": {
   "desktop/changes-menu": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes-menu.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/changes-on": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/files-menu": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-menu.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/files-off": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-off.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/changes-sheet": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-sheet.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/changes-on": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-changes.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/files-sheet": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-files-sheet.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   }
  },
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "ignored-files-journey",
  "attempt": 4,
  "revision": "e0e09d574c+dirty",
  "digest": "f8a43e6db750e651db94ab838e5683e8fab3ae2f2c163f497673179004a83e55",
  "observed": "chromium 5 passed, mobile-chrome 4 passed. Captures match UI-01 to UI-04 structure. Deviation: the Files search header replaces the toolbar, so the choice is changed between searches, not during one.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium-4.log",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-chromium-4.log": "9efc91ee111eea9d7ebb1b6742c762baab73b5f48d1e3d2ca054b8d033d02aed",
   "/home/worker/.cache/kdev-control/runs/ignored-files/04-mobile-4.log": "f1585eabb96bbe8f74bc828e7235b65cf9878758333c860f66b46f9b103d2269",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes-menu.png": "12b1e858debf251008793caf1643617ee803f52df7822660b6ef84da72748176",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes.png": "16d6132bdd0a3afefcf8a121ea4d1f07e76c23225034dc556f05741ad3d72ed5",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-menu.png": "64959e318e4bd489112ecd42ce58e7f824e2d485dbbdd52f6aca5f1a333c64e3",
   "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-off.png": "66e540e7738bed954de27f2364e1653c02c972020b970269923557a35830a388",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-sheet.png": "ec7b33bd75f5fe5eea6298aaa531499fe361720f99b4ff573812662411af98a9",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-changes.png": "68c108a3af4be03e9c9db598b084268c566a865708db936c56ee4ded1d6eb2e6",
   "/home/worker/.cache/kdev-control/runs/ignored-files/phone-files-sheet.png": "46c29ca332383f371890feb279fd0fe881e994b874030be4415db9478b270f73"
  },
  "verdict": "pass",
  "review": {
   "desktop/changes-menu": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes-menu.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/changes-on": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-changes.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/files-menu": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-menu.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "desktop/files-off": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/desktop-files-off.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/changes-sheet": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-sheet.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/changes-on": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-changes.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   },
   "phone/files-sheet": {
    "capture": "/home/worker/.cache/kdev-control/runs/ignored-files/phone-files-sheet.png",
    "simplicity_verdict": "pass",
    "simplicity": "One settings button holds the choice and ignored rows sit inline in the tree",
    "visual_verdict": "pass",
    "visual": "Controls and muted rows stay readable with no clipping or overlap"
   }
  },
  "resolution": "Rerun after review corrections changed the inputs."
 }
]
```
