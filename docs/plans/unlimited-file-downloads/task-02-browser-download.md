---
id: "02-browser-download"
specification_version: 1
title: "Download through the browser"
status: done
wave: 2
depends_on:
  - "01-stream-route"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
acceptance_criteria:
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.1
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.3
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.6
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
---

# Task 02: Download through the browser

## Summary

Point the tree menu and preview toolbar at the streaming route. The browser saves the file and shows its progress.

## In scope

- The download URL builder, `HEAD` check and error toast.
- Removal of the WebSocket download path.

## Out of scope

- Downloads of content already loaded in an editor or built-in viewer.
- New controls or a progress view.

## Acceptance

- A file above 10 MB downloads from the tree with its original bytes and name.
- A failure to start shows the existing error toast and saves nothing.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/hooks/use-file-operations.ts",
    "apps/web/hooks/use-file-operations.test.ts",
    "apps/web/lib/api/domains/workspace-file-api.ts",
    "apps/web/lib/api/domains/workspace-file-api.test.ts",
    "apps/web/e2e/tests/task/file-tree-download.spec.ts",
    "apps/backend/internal/task/handlers/workspace_file_download_handlers.go"
  ],
  "scenarios": [
    {
      "id": "tree-download",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.1",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.3"
      ],
      "setup": "A task with a binary file above 10 MB",
      "action": "Right-click the file and choose Download",
      "expected": "The saved bytes and name match and no workspace.file.get request is sent",
      "check": "Managed Playwright file-tree-download",
      "surfaces": [
        "desktop"
      ],
      "owner": "02-browser-download"
    },
    {
      "id": "download-error",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.6"
      ],
      "setup": "A listed file whose download check fails",
      "action": "Choose Download",
      "expected": "An error toast appears and no file is saved",
      "check": "Managed Playwright file-tree-download",
      "surfaces": [
        "desktop"
      ],
      "owner": "02-browser-download"
    }
  ]
}
```

## Verification

Write each regression first and confirm that it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test hooks/use-file-operations.test.ts lib/api/domains/workspace-file-api.test.ts)
(cd apps/web && pnpm typecheck && pnpm i18n:check)
(cd apps/web && pnpm e2e:run --host e2e/tests/task/file-tree-download.spec.ts -- --retries=0)
```

## Files likely touched

- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/hooks/use-file-operations.ts`
- `apps/web/hooks/use-file-operations.test.ts`
- `apps/web/lib/api/domains/workspace-file-api.ts`
- `apps/web/lib/api/domains/workspace-file-api.test.ts`
- `apps/web/e2e/tests/task/file-tree-download.spec.ts`
- `apps/backend/internal/task/handlers/workspace_file_download_handlers.go`

## Dependencies

Task 01 provides the route.

## Risks

- A session can become unavailable between the check and the download; the browser then reports the failure.

## Parallelism

`sequential`

## Inputs

- The [system design](../../specs/ui/system-design/workspace-file-transfer.md) and the existing tests listed above.

## Results

Four unit tests failed before the change because the functions did not exist. All 11 pass now. While adding captures, one browser run failed because the test closed and reopened the menu; the capture now happens in the normal menu step.

All checks ran again after the requirement and shared translation files changed.

```json
[
  {
    "id": "tree-download",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "a2322a87272100a6dd04374ef83c7d9e49d4cb53dc98d9a9969be2010b643e11",
    "observed": "An 11 MB binary file downloaded from the tree menu with its original bytes and name, and no workspace.file.get request was sent.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop-tree.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop-tree.log": "c0dbcb5a4923e7c0398c163d1a8de006057f9f34d54156c623aa1618a7abfeec",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/unit-download.log": "2c9e8945bf9582b250b5462e1609ee0c4366137f297914d352de1953196dc467",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/menu.png": "e2250042ba0d0f8c72385eebcd75a10f22c44e11b88fea75f9e234818d6267a5"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download stays where it was in the file menu.",
        "visual_verdict": "pass",
        "visual": "The item is readable and aligned with the other actions."
      }
    }
  },
  {
    "id": "download-error",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "a2322a87272100a6dd04374ef83c7d9e49d4cb53dc98d9a9969be2010b643e11",
    "observed": "When the availability check failed, an error toast appeared and no file was saved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop-tree.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/desktop-tree.log": "c0dbcb5a4923e7c0398c163d1a8de006057f9f34d54156c623aa1618a7abfeec",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/unit-download.log": "2c9e8945bf9582b250b5462e1609ee0c4366137f297914d352de1953196dc467",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/toast.png": "9bfed33f258b16af8bee7e223cdbbc0df266f08d81b3f5964de24f8e35651615"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast says what failed and suggests a cause.",
        "visual_verdict": "pass",
        "visual": "The title and message are readable and not clipped."
      }
    }
  },
  {
    "id": "tree-download",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "6a8b02cdc6d30d02a10552bb2aeb9ac79c87825ad2883346d964711162b8c9b3",
    "observed": "An 11 MB binary file downloaded from the tree menu with its original bytes and name, and no workspace.file.get request was sent.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log": "635391ed04b0c6bf994315bc0b5360b7069f0486c1d69b23680732f86253bcf6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/unit-download.log": "98b3a2e9d9541eb38a462e5e51dc700f9daf30e2e90809c35eb7141db89ced50",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/menu.png": "4aab1415ae36d72836011931199146ad94f5550d9381a097d614fdaaaa5d1aa0"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download stays where it was in the file menu.",
        "visual_verdict": "pass",
        "visual": "The item is readable and aligned with the other actions."
      }
    },
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "download-error",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "6a8b02cdc6d30d02a10552bb2aeb9ac79c87825ad2883346d964711162b8c9b3",
    "observed": "When the availability check failed, an error toast appeared and no file was saved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/desktop.log": "635391ed04b0c6bf994315bc0b5360b7069f0486c1d69b23680732f86253bcf6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/unit-download.log": "98b3a2e9d9541eb38a462e5e51dc700f9daf30e2e90809c35eb7141db89ced50",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/toast.png": "d850d0643f322f45854021e7d0c3a25fe8dc88d8b54c51a7889a1d67596dad33"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast says what failed and suggests a cause.",
        "visual_verdict": "pass",
        "visual": "The title and message are readable and not clipped."
      }
    },
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "tree-download",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "22bd28edc5110659ca4bfc447273c90d1ea1e62da6fb3f6fc6b5922293f1d0cd",
    "observed": "An 11 MB binary file downloaded from the tree menu with its original bytes and name, and no workspace.file.get request was sent.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log": "25b8018e6c590d9904d31e0ee9e5c002c74acafa98acc074b100b4c65f9bfcb6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/unit-download.log": "9dd5012e37f46a95185746a17f50938d18d424a3079048b45cc023a008eaf1e4",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/menu.png": "05850229c6e89c36779281a46cc70c5bb6a496454bfa96aabc500ea17aa0faf6"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download stays where it was in the file menu.",
        "visual_verdict": "pass",
        "visual": "The item is readable and aligned with the other actions."
      }
    },
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "download-error",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "22bd28edc5110659ca4bfc447273c90d1ea1e62da6fb3f6fc6b5922293f1d0cd",
    "observed": "When the availability check failed, an error toast appeared and no file was saved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/desktop.log": "25b8018e6c590d9904d31e0ee9e5c002c74acafa98acc074b100b4c65f9bfcb6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/unit-download.log": "9dd5012e37f46a95185746a17f50938d18d424a3079048b45cc023a008eaf1e4",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/toast.png": "377c6ebe79937b84500407369e05dcbb481025f4f2c7735b55d872aa16dec81e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast says what failed and suggests a cause.",
        "visual_verdict": "pass",
        "visual": "The title and message are readable and not clipped."
      }
    },
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "tree-download",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "3c6721eb0a719d7c8c5fc5a09f9221f4e9e5a342a71092ad91d170949734ba34",
    "observed": "An 11 MB binary file downloaded from the tree menu with its original bytes and name, and no workspace.file.get request was sent.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log": "1b8da97442852322d8db58a2e9aefe9d9caa514472bcb29b00e29502cdac8aeb",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/unit-download.log": "f791263134bd77aa1b4a679eb1312ac29b69760f800591d42e0fbb772cfa8ad5",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/menu.png": "e5827633463410b722a47aac5440bc2978400e41f922b13c5a7430f3d0ec8855"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download stays where it was in the file menu.",
        "visual_verdict": "pass",
        "visual": "The item is readable and aligned with the other actions."
      }
    },
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "download-error",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "3c6721eb0a719d7c8c5fc5a09f9221f4e9e5a342a71092ad91d170949734ba34",
    "observed": "When the availability check failed, an error toast appeared and no file was saved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/desktop.log": "1b8da97442852322d8db58a2e9aefe9d9caa514472bcb29b00e29502cdac8aeb",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/unit-download.log": "f791263134bd77aa1b4a679eb1312ac29b69760f800591d42e0fbb772cfa8ad5",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/toast.png": "02a0496136951fec5face2d43eb382792677dcd60b0302dc949f2b2e6b9fc3eb"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast says what failed and suggests a cause.",
        "visual_verdict": "pass",
        "visual": "The title and message are readable and not clipped."
      }
    },
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "tree-download",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "c081c085e1469178a18954599d20cf155907cd26f593ebab38cb2b9e422e637e",
    "observed": "An 11 MB binary file downloaded from the tree menu with its original bytes and name, and no workspace.file.get request was sent.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/unit-download.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log": "4ec1bc7ad8a65b05a380ba80a5c03f7ad1c7eb09185309d9851fe0f32ab28354",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/unit-download.log": "1368843e28bb4e9c0304f2c90d7cc1fab5a529c037566202a7484306696df2c6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/menu.png": "f2a7047976bfc794f0b4b431fce071205172ba3ba0f9590cd34944ff849395e2",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log": "313f3453d9bfd7baab7828a15db2ee3211f5895c0bef72df19d02c860fb63c63",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log": "7fd3ac3cf81e2f269da593d48f4e8ec4cf69f67366ebda7b03de68f475f4a4a5"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download stays where it was in the file menu.",
        "visual_verdict": "pass",
        "visual": "The item is readable and aligned with the other actions."
      }
    },
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again. Two earlier desktop runs each had one test time out waiting for git status at a load average above 30. All 9 passed at a lower load."
  },
  {
    "id": "download-error",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "c081c085e1469178a18954599d20cf155907cd26f593ebab38cb2b9e422e637e",
    "observed": "When the availability check failed, an error toast appeared and no file was saved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/unit-download.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop.log": "4ec1bc7ad8a65b05a380ba80a5c03f7ad1c7eb09185309d9851fe0f32ab28354",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/unit-download.log": "1368843e28bb4e9c0304f2c90d7cc1fab5a529c037566202a7484306696df2c6",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/toast.png": "6cd5e57c2af55193afa4513e88e3b955aedebd06ecd1b0960fbfd4353e1ce20a",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-first.log": "313f3453d9bfd7baab7828a15db2ee3211f5895c0bef72df19d02c860fb63c63",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/desktop-second.log": "7fd3ac3cf81e2f269da593d48f4e8ec4cf69f67366ebda7b03de68f475f4a4a5"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r5/toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast says what failed and suggests a cause.",
        "visual_verdict": "pass",
        "visual": "The title and message are readable and not clipped."
      }
    },
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again. Two earlier desktop runs each had one test time out waiting for git status at a load average above 30. All 9 passed at a lower load."
  },
  {
    "id": "tree-download",
    "attempt": 6,
    "revision": "ac47e7a835+dirty",
    "digest": "c3f5b548db39ac9c6f7ab2de158ae2537c2a7080e075228404fd7b9533e7f71a",
    "observed": "An 11 MB binary file downloaded from the tree menu with its original bytes and name, and no workspace.file.get request was sent.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log": "fb47cb833ce6459fe1bb3e0f3826b0baf50fdd8c32a556704ddd237ebd4066d2",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/unit-download.log": "9c1f7894e98c443f682e0867200a7a3b485ff938cc8fac8f6a5dd9d6bc9734d8",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/menu.png": "1fa1d64a7dd43af78e0789589436f2674ba6ceec2c66dc8ff4b8a208e00a0f4a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Download stays where it was in the file menu.",
        "visual_verdict": "pass",
        "visual": "The item is readable and aligned with the other actions."
      }
    },
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "download-error",
    "attempt": 6,
    "revision": "ac47e7a835+dirty",
    "digest": "c3f5b548db39ac9c6f7ab2de158ae2537c2a7080e075228404fd7b9533e7f71a",
    "observed": "When the availability check failed, an error toast appeared and no file was saved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/unit-download.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/desktop.log": "fb47cb833ce6459fe1bb3e0f3826b0baf50fdd8c32a556704ddd237ebd4066d2",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/unit-download.log": "9c1f7894e98c443f682e0867200a7a3b485ff938cc8fac8f6a5dd9d6bc9734d8",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/toast.png": "bc888b809e8fa7f42647099d99344c82008454e340fd6adf975f2b9c5588b244"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast says what failed and suggests a cause.",
        "visual_verdict": "pass",
        "visual": "The title and message are readable and not clipped."
      }
    },
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  }
]
```
