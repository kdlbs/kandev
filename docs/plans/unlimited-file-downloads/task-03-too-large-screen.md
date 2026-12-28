---
id: "03-too-large-screen"
specification_version: 1
title: "Offer Download for files too large to open"
status: done
wave: 3
depends_on:
  - "02-browser-download"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-006
acceptance_criteria:
  - AC-UI-WORKSPACE-FILE-TRANSFER-006.1
  - AC-UI-WORKSPACE-FILE-TRANSFER-006.2
  - AC-UI-WORKSPACE-FILE-TRANSFER-006.3
  - AC-UI-WORKSPACE-FILE-TRANSFER-006.4
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
---

# Task 03: Offer Download for files too large to open

## Summary

Replace endless loading and generic errors with one screen that explains the limit, shows the size and offers Download.

## In scope

- The typed size error from agentctl to the web app.
- One read-only file state for every open path, including restored layouts.
- The shared screen and copy in every supported locale.

## Out of scope

- Raising the editor read limit.
- Other file load failures.

## Acceptance

- Every way of opening a file above 10 MB reaches the screen, and its Download button works.
- Save, sync and content-based download ignore the new state.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-01: File above the editor read limit, all entry points (AC-UI-WORKSPACE-FILE-TRANSFER-006.1, 006.2)

```text
Desktop / tablet                          Phone
+-------------------------------------+   +----------------------+
| backups/prod.dump      [link] [dl]  |   | prod.dump [dl][Close]|
+-------------------------------------+   +----------------------+
|              (file-off)             |   |      (file-off)      |
|      This file is too large to open |   |  This file is too    |
|               30.0 GB               |   |  large to open       |
|            [ dl  Download ]         |   |       30.0 GB        |
+-------------------------------------+   | [  dl  Download    ] |
                                          +----------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/helpers/session.ts",
    "apps/backend/internal/agentctl/types/workspace_file_too_large.go",
    "apps/backend/internal/agentctl/server/api/workspace_download_test.go",
    "apps/web/lib/plugins/file-viewer-selection.ts",
    "apps/web/hooks/use-file-editors.ts",
    "apps/web/components/task/task-center-panel-file-tabs.ts",
    "apps/web/components/task/task-center-panel-restoration.test.ts",
    "apps/web/components/task/file-tab-content.test.tsx",
    "apps/web/components/task/file-editor-panel.workspace-sync.test.tsx",
    "apps/web/components/task/mobile/mobile-file-viewer-panel.test.tsx",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/api/workspace.go",
    "apps/backend/internal/agent/runtime/agentctl/client_files.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers_test.go",
    "apps/web/lib/types/workspace-files.ts",
    "apps/web/lib/state/dockview-store.ts",
    "apps/web/hooks/file-editor-state.ts",
    "apps/web/hooks/file-editors-sync.ts",
    "apps/web/hooks/use-task-center-file-open.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-actions.test.ts",
    "apps/web/components/task/task-center-panel-restoration.ts",
    "apps/web/components/task/file-too-large-viewer.tsx",
    "apps/web/components/task/file-editor-panel.tsx",
    "apps/web/components/task/file-tab-content.tsx",
    "apps/web/components/task/mobile/mobile-file-viewer-panel.tsx",
    "apps/web/e2e/tests/task/workspace-file-transfer.spec.ts",
    "apps/web/e2e/tests/task/mobile-file-viewer.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "open-too-large",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-006.1",
        "AC-UI-WORKSPACE-FILE-TRANSFER-006.2"
      ],
      "setup": "A task with a file above 10 MB",
      "action": "Open it from the tree, choose Download, then reload the page",
      "expected": "The message, size and working Download button appear both times, with no endless loading",
      "check": "Managed Playwright workspace-file-transfer and mobile-file-viewer",
      "surfaces": [
        "desktop",
        "tablet",
        "phone"
      ],
      "owner": "03-too-large-screen"
    },
    {
      "id": "unsupported-type",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-006.4"
      ],
      "setup": "A task with a .zip file",
      "action": "Open it from the tree and choose Download",
      "expected": "The preview-unavailable screen appears and Download saves the file",
      "check": "Managed Playwright workspace-file-transfer",
      "surfaces": [],
      "owner": "03-too-large-screen"
    },
    {
      "id": "limit-unchanged",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-006.3"
      ],
      "setup": "Files just below and above 10 MB, and a plugin-handled type",
      "action": "Request content through workspace.file.get and open the plugin file",
      "expected": "The smaller file loads, the larger returns file_too_large with its size, and the plugin viewer opens",
      "check": "Go handler and web unit tests",
      "surfaces": [],
      "owner": "03-too-large-screen"
    }
  ]
}
```

## Verification

Write each regression first and confirm that it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test ./internal/agent/handlers ./internal/agentctl/server/api -run 'FileContent|TooLarge|Download')
(cd apps/web && pnpm test components/task/file-browser-actions.test.ts components/task/file-editor-panel.workspace-sync.test.tsx components/task/task-center-panel-restoration.test.ts components/task/file-tab-content.test.tsx components/task/mobile/mobile-file-viewer-panel.test.tsx)
(cd apps/web && pnpm typecheck && pnpm i18n:check)
(cd apps/web && pnpm e2e:run --host e2e/tests/task/workspace-file-transfer.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/task/mobile-file-viewer.spec.ts -- --retries=0)
```

## Files likely touched

- `apps/web/e2e/helpers/session.ts`
- `apps/backend/internal/agentctl/types/workspace_file_too_large.go`
- `apps/backend/internal/agentctl/server/api/workspace_download_test.go`
- `apps/web/lib/plugins/file-viewer-selection.ts`
- `apps/web/hooks/use-file-editors.ts`
- `apps/web/components/task/task-center-panel-file-tabs.ts`
- `apps/web/components/task/task-center-panel-restoration.test.ts`
- `apps/web/components/task/file-tab-content.test.tsx`
- `apps/web/components/task/file-editor-panel.workspace-sync.test.tsx`
- `apps/web/components/task/mobile/mobile-file-viewer-panel.test.tsx`
- `apps/backend/internal/agentctl/server/process/workspace_files.go`
- `apps/backend/internal/agentctl/server/api/workspace.go`
- `apps/backend/internal/agent/runtime/agentctl/client_files.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers_test.go`
- `apps/web/lib/types/workspace-files.ts`
- `apps/web/lib/state/dockview-store.ts`
- `apps/web/hooks/file-editor-state.ts`
- `apps/web/hooks/file-editors-sync.ts`
- `apps/web/hooks/use-task-center-file-open.ts`
- `apps/web/components/task/file-browser-actions.ts`
- `apps/web/components/task/file-browser-actions.test.ts`
- `apps/web/components/task/task-center-panel-restoration.ts`
- `apps/web/components/task/file-too-large-viewer.tsx`
- `apps/web/components/task/file-editor-panel.tsx`
- `apps/web/components/task/file-tab-content.tsx`
- `apps/web/components/task/mobile/mobile-file-viewer-panel.tsx`
- `apps/web/e2e/tests/task/workspace-file-transfer.spec.ts`
- `apps/web/e2e/tests/task/mobile-file-viewer.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

## Dependencies

Task 02 provides the browser download.

## Risks

- A read-only state without content must never be saved over the real file.
- Several components open files; a missed path would keep the old behavior.

## Parallelism

`sequential`

## Inputs

- The [system design](../../specs/ui/system-design/workspace-file-transfer.md) and the existing tests listed above.

## Results

Four web tests and two Go tests failed before the change. The panel recovery test was written together with its code, so it has no failing run. The tablet view was checked at 900 px wide, which uses the desktop panel layout; the separate tablet tab component has a unit test only. File types Kandev never reads as text, such as `.zip`, keep the preview-unavailable screen by requirement.

All checks ran again after the requirement and shared translation files changed.

```json
[
  {
    "id": "open-too-large",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "4aa65e19b12e974caf7c606997ef36d274e990a79a9a07e0b77f7fe493925f02",
    "observed": "The desktop test timed out in a shared setup helper before it opened the file.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop-attempt-1.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop-attempt-1.log": "e15d81e3a45198b02906f7c62066f3e3b0757c36e96255c1dcdb34590d746860"
    },
    "verdict": "fail"
  },
  {
    "id": "open-too-large",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "74251fa84b18bd22a0cf881244d740e8999be2916e31716f31f045a9e5fe6ee4",
    "observed": "The message, size and Download button appeared after opening and after a reload. The downloaded bytes matched on desktop, and the phone button was at least 44 px tall.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop.log": "74100785a4c4313bbdf276e7befd213d3656580015553bea64e54a3c4a8e89c9",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/phone.log": "0313dec7da3a41ba29aad4efa4a532b5289205b68a07759fc8c31fde2072d04c",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop.png": "aa44b01bf7b3353bc0542c3025e5ec854162f73e4b752ac9814d1d3cf7d24b16",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/tablet.png": "0675bd184934459693fdec1d2b373d1d1d27e411ad365d9af6ca9220ed72fc29",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/phone.png": "ddad2969844c762a474df4c83d0ee397bff2f9228d797eb07808b65adfbb2734"
    },
    "verdict": "pass",
    "resolution": "Git status took up to 14 seconds to load under CPU load, but the helper waited only 5. It now waits up to 30. An existing test failed at the same place, and both tests passed 8 of 8 loaded runs with a longer wait.",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One message, one size and one action replace endless loading.",
        "visual_verdict": "pass",
        "visual": "The content is centered and the controls are aligned."
      },
      "tablet": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same action is available in the narrower layout.",
        "visual_verdict": "pass",
        "visual": "Nothing is clipped at 900 px."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download is the only main action and is easy to tap.",
        "visual_verdict": "pass",
        "visual": "The message, size and button are centered without overflow."
      }
    }
  },
  {
    "id": "limit-unchanged",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "74251fa84b18bd22a0cf881244d740e8999be2916e31716f31f045a9e5fe6ee4",
    "observed": "A 10 MB file loaded and a larger one returned file_too_large with its size. Plugin viewers kept precedence.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-limit.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/unit-limit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-limit.log": "dbf2e7f8e849c73ab3c6d52027d30df8f4ec4fac35bb6af6ee9ebf84c4a61585",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/unit-limit.log": "d8a1f92e326f55f11488387fb053d36a66bee7130f4f6eeda9d898e96966322a"
    },
    "verdict": "pass"
  },
  {
    "id": "open-too-large",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "c2c0c621acd0dea3dc6269b6260433bd0d3468b5e3142d4a3c5ec11f90301649",
    "observed": "The message, size and Download button appeared after opening and after a reload. The downloaded bytes matched on desktop, and the phone button was at least 44 px tall.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log": "635391ed04b0c6bf994315bc0b5360b7069f0486c1d69b23680732f86253bcf6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/phone.log": "1b4ea34870876db9cdc03f87806bab17f7d4e97ea2e640dd8713839fa6fa3b8c",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.png": "aa44b01bf7b3353bc0542c3025e5ec854162f73e4b752ac9814d1d3cf7d24b16",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/tablet.png": "9c93bcd1299cdb1f5067f525886eef3314c4272a3af5e040fa16bdf114a0310b",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/phone.png": "7c28263de3ab4b851c8754fd83ef02d7700bdcbd08771d236df0a5478ba4002a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One message, one size and one action replace endless loading.",
        "visual_verdict": "pass",
        "visual": "The content is centered and the controls are aligned."
      },
      "tablet": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same action is available in the narrower layout.",
        "visual_verdict": "pass",
        "visual": "Nothing is clipped at 900 px."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download is the only main action and is easy to tap.",
        "visual_verdict": "pass",
        "visual": "The message, size and button are centered without overflow."
      }
    },
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "limit-unchanged",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "c2c0c621acd0dea3dc6269b6260433bd0d3468b5e3142d4a3c5ec11f90301649",
    "observed": "A 10 MB file loaded and a larger one returned file_too_large with its size. Plugin viewers kept precedence.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-limit.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/unit-limit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-limit.log": "0591eb128bace97a1c3bc0de63c277a4c8e625ba1c91f726b08314b10683b68e",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/unit-limit.log": "16850439d583b52e5ca1ee9dd104f1fb828434db6dcca6c6b8c56bf0b7d16afd"
    },
    "verdict": "pass",
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "unsupported-type",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "c2c0c621acd0dea3dc6269b6260433bd0d3468b5e3142d4a3c5ec11f90301649",
    "observed": "A .zip file opened the preview-unavailable screen and Download saved it under its own name.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log": "635391ed04b0c6bf994315bc0b5360b7069f0486c1d69b23680732f86253bcf6"
    },
    "verdict": "pass"
  },
  {
    "id": "open-too-large",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "e64bd5457aae9f851ef02eb3bc5c521ac8af0d6eec4b0897f5d5fcc340050b37",
    "observed": "The message, size and Download button appeared after opening and after a reload. The downloaded bytes matched on desktop, and the phone button was at least 44 px tall.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log": "25b8018e6c590d9904d31e0ee9e5c002c74acafa98acc074b100b4c65f9bfcb6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/phone.log": "1ebff156ac970674763ea11c18c829fc511831535e50c608e4d1cb99e1eba93b",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.png": "aa44b01bf7b3353bc0542c3025e5ec854162f73e4b752ac9814d1d3cf7d24b16",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/tablet.png": "598668f2b13e9cb8a58d0f382978c9e0f91d0f2e49738c19562fce0f251b7306",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/phone.png": "a0fcf073f0a6ad90fc92dc1c19d0a38567ff5bb475a420f087f20adca4712241"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One message, one size and one action replace endless loading.",
        "visual_verdict": "pass",
        "visual": "The content is centered and the controls are aligned."
      },
      "tablet": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same action is available in the narrower layout.",
        "visual_verdict": "pass",
        "visual": "Nothing is clipped at 900 px."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download is the only main action and is easy to tap.",
        "visual_verdict": "pass",
        "visual": "The message, size and button are centered without overflow."
      }
    },
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "limit-unchanged",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "e64bd5457aae9f851ef02eb3bc5c521ac8af0d6eec4b0897f5d5fcc340050b37",
    "observed": "A 10 MB file loaded and a larger one returned file_too_large with its size. Plugin viewers kept precedence.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-limit.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/unit-limit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-limit.log": "712d90eae8d2dac3c934864d07b98cf446fde89e38b09d293f1050f021983f24",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/unit-limit.log": "13c33909e9ff56c4ff793f56cd040df1c47228b06a05183a6ce6f3d6922df087"
    },
    "verdict": "pass",
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "unsupported-type",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "e64bd5457aae9f851ef02eb3bc5c521ac8af0d6eec4b0897f5d5fcc340050b37",
    "observed": "A .zip file opened the preview-unavailable screen and Download saved it under its own name.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log": "25b8018e6c590d9904d31e0ee9e5c002c74acafa98acc074b100b4c65f9bfcb6"
    },
    "verdict": "pass",
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "open-too-large",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "e64bd5457aae9f851ef02eb3bc5c521ac8af0d6eec4b0897f5d5fcc340050b37",
    "observed": "The message, size and Download button appeared after opening and after a reload. The downloaded bytes matched on desktop, and the phone button was at least 44 px tall.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log": "1b8da97442852322d8db58a2e9aefe9d9caa514472bcb29b00e29502cdac8aeb",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/phone.log": "f73b06f7758a99b8540646c4e6f28daede6278da2eafc538faaf2924affcb021",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.png": "aa44b01bf7b3353bc0542c3025e5ec854162f73e4b752ac9814d1d3cf7d24b16",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/tablet.png": "3e6364b524030ccff7c016e6637d14e286315b14d194e5398e9859146cd783f3",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/phone.png": "d0c686b22c9f981b89fd252749a0fa6b51b6d339d8167f26e53e90a81b928c9b"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One message, one size and one action replace endless loading.",
        "visual_verdict": "pass",
        "visual": "The content is centered and the controls are aligned."
      },
      "tablet": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same action is available in the narrower layout.",
        "visual_verdict": "pass",
        "visual": "Nothing is clipped at 900 px."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download is the only main action and is easy to tap.",
        "visual_verdict": "pass",
        "visual": "The message, size and button are centered without overflow."
      }
    },
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "limit-unchanged",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "e64bd5457aae9f851ef02eb3bc5c521ac8af0d6eec4b0897f5d5fcc340050b37",
    "observed": "A 10 MB file loaded and a larger one returned file_too_large with its size. Plugin viewers kept precedence.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-limit.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/unit-limit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-limit.log": "b529442adf250a222a225325968d3d4abcc91785430c6ebe9758d5d7e480bf8f",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/unit-limit.log": "ccf506c3ed2ae308aa0cd081fbaf1eb567f2258f82466c4cff8faefd71a96401"
    },
    "verdict": "pass",
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "unsupported-type",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "e64bd5457aae9f851ef02eb3bc5c521ac8af0d6eec4b0897f5d5fcc340050b37",
    "observed": "A .zip file opened the preview-unavailable screen and Download saved it under its own name.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log": "1b8da97442852322d8db58a2e9aefe9d9caa514472bcb29b00e29502cdac8aeb"
    },
    "verdict": "pass",
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "open-too-large",
    "attempt": 6,
    "revision": "ac47e7a835+dirty",
    "digest": "eb10219349f0fb058c45b6bd7244dfbc96cae4c3bef3b02d0d996976b567ba9e",
    "observed": "The message, size and Download button appeared after opening and after a reload. The downloaded bytes matched on desktop, and the phone button was at least 44 px tall.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log": "4ec1bc7ad8a65b05a380ba80a5c03f7ad1c7eb09185309d9851fe0f32ab28354",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/phone.log": "e0f412e14b021f6e7f7d59a123ddaa9ae64c01a255dcb0aeffc49dc8250baff4",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.png": "aa44b01bf7b3353bc0542c3025e5ec854162f73e4b752ac9814d1d3cf7d24b16",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/tablet.png": "bec59ce28fda0a88796ebdf686f0a99b47c6bcd56d82f9d9f1545a2b22b53812",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/phone.png": "fca8b1050c7bb28087f3b3eb187ae6dbca176ef5464be383752746a9817a94de",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log": "313f3453d9bfd7baab7828a15db2ee3211f5895c0bef72df19d02c860fb63c63",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log": "7fd3ac3cf81e2f269da593d48f4e8ec4cf69f67366ebda7b03de68f475f4a4a5"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One message, one size and one action replace endless loading.",
        "visual_verdict": "pass",
        "visual": "The content is centered and the controls are aligned."
      },
      "tablet": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same action is available in the narrower layout.",
        "visual_verdict": "pass",
        "visual": "Nothing is clipped at 900 px."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download is the only main action and is easy to tap.",
        "visual_verdict": "pass",
        "visual": "The message, size and button are centered without overflow."
      }
    },
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again. Two earlier desktop runs each had one test time out waiting for git status at a load average above 30. All 9 passed at a lower load."
  },
  {
    "id": "limit-unchanged",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "eb10219349f0fb058c45b6bd7244dfbc96cae4c3bef3b02d0d996976b567ba9e",
    "observed": "A 10 MB file loaded and a larger one returned file_too_large with its size. Plugin viewers kept precedence.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/go-limit.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/unit-limit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/go-limit.log": "993ff425a2d86e090b491d9dde39ba5f770d2a5ff178a7005b5c7c78626ea350",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/unit-limit.log": "096ef97f56b27bb77726765d4754dda0b595a10b79a8dfeca76e09d8d7d35118"
    },
    "verdict": "pass",
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again."
  },
  {
    "id": "unsupported-type",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "eb10219349f0fb058c45b6bd7244dfbc96cae4c3bef3b02d0d996976b567ba9e",
    "observed": "A .zip file opened the preview-unavailable screen and Download saved it under its own name.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log": "4ec1bc7ad8a65b05a380ba80a5c03f7ad1c7eb09185309d9851fe0f32ab28354",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log": "313f3453d9bfd7baab7828a15db2ee3211f5895c0bef72df19d02c860fb63c63",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log": "7fd3ac3cf81e2f269da593d48f4e8ec4cf69f67366ebda7b03de68f475f4a4a5"
    },
    "verdict": "pass",
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again. Two earlier desktop runs each had one test time out waiting for git status at a load average above 30. All 9 passed at a lower load."
  },
  {
    "id": "open-too-large",
    "attempt": 7,
    "revision": "ac47e7a835+dirty",
    "digest": "08fbe68eae2629220f7c90430f48ce8fd36b5c0c6b20065e97754d11d83b9aff",
    "observed": "The message, size and Download button appeared after opening and after a reload. The downloaded bytes matched on desktop, and the phone button was at least 44 px tall.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log": "fb47cb833ce6459fe1bb3e0f3826b0baf50fdd8c32a556704ddd237ebd4066d2",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/phone.log": "6c69a24ae3a0897ad56c8b9279af60e2ffae9118fd83cb6b4c51316f151a3d4d",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.png": "aa44b01bf7b3353bc0542c3025e5ec854162f73e4b752ac9814d1d3cf7d24b16",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/tablet.png": "9c2534970ed2cfd32fa0ba3b3998f464b76a5e3c8600b4b52525eeb00b237625",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/phone.png": "fa8570627deb6f1500f4625d29c293ca4291f3a63281c40d1569afa6cc8f9e1a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One message, one size and one action replace endless loading.",
        "visual_verdict": "pass",
        "visual": "The content is centered and the controls are aligned."
      },
      "tablet": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same action is available in the narrower layout.",
        "visual_verdict": "pass",
        "visual": "Nothing is clipped at 900 px."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download is the only main action and is easy to tap.",
        "visual_verdict": "pass",
        "visual": "The message, size and button are centered without overflow."
      }
    },
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "limit-unchanged",
    "attempt": 6,
    "revision": "ac47e7a835+dirty",
    "digest": "08fbe68eae2629220f7c90430f48ce8fd36b5c0c6b20065e97754d11d83b9aff",
    "observed": "A 10 MB file loaded and a larger one returned file_too_large with its size. Plugin viewers kept precedence.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-limit.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/unit-limit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-limit.log": "e1fd9dddb1138d3523d103ba45fd8b9770c451089b272f7e385907944c53bdec",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/unit-limit.log": "fd659ccadf30a0296860c6cf3b7632f6625820fa916288cfd453fd9fd720f367"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "unsupported-type",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "08fbe68eae2629220f7c90430f48ce8fd36b5c0c6b20065e97754d11d83b9aff",
    "observed": "A .zip file opened the preview-unavailable screen and Download saved it under its own name.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log": "fb47cb833ce6459fe1bb3e0f3826b0baf50fdd8c32a556704ddd237ebd4066d2"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  }
]
```
