---
id: "01-inline-background-activity"
specification_version: 1
title: "Inline background activity"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
system_design:
  - ../../specs/agents/system-design/background-work.md
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-005.1
  - AC-AGENTS-BACKGROUND-WORK-005.2
  - AC-AGENTS-BACKGROUND-WORK-005.3
  - AC-AGENTS-BACKGROUND-WORK-005.4
  - AC-AGENTS-BACKGROUND-WORK-005.5
  - AC-AGENTS-BACKGROUND-WORK-005.7
  - AC-AGENTS-BACKGROUND-WORK-005.8
---

# Task 01: Inline background activity

## Summary

Implement the approved pill and panel together. Use the existing session and inspection routes.

## Scope

### In scope

Replace the running jobs chip and its popover or inset drawer with a quiet pill and inline summary in the existing composer. Keep job inspection and overview available on desktop and phone. Localize the summary and preserve Monitor identity.

### Out of scope

Workload admission, provider data, output storage, stop semantics, job tabs, history filtering and foreground chat activity stay unchanged.

## Technical approach

Keep one subscription to running work. Coordinate the trigger and full-width panel through ChatStatusBar. Retain the current desktop dock entry and phone inspection surface. Separate inspection lifetime from panel visibility. Derive time only from the current run. See the [composer design](../../specs/agents/system-design/background-work.md#composer-and-independent-entry).

## ASCII UI preview

### UI-01: Desktop and phone composer

```text
Before     ( * 2 Background Jobs )   [popover or drawer]
Collapsed  ( Background  2 )                     [actions]
           [ Continue working on the task...             ]

Expanded                                         [actions]
           +---------------------------------------------+
           | Background activity             View all  x |
           | :: Build all Go targets              2m 14s |
           | :: Run the integration tests            48s |
           +---------------------------------------------+
           [ Continue working on the task...             ]
```

On phone, use the same order with 44px targets and truncate long titles before time. Keep Close, View all and the input reachable with the keyboard open. The pill replaces the panel on dismissal. Both disappear at zero. Inspecting a finished job keeps its detail available. Check both themes and reduced motion.

## Acceptance

- The neutral pill counts running jobs only. The inline list shows readable titles, a recognizable Monitor and only evidenced elapsed times. Neither updates nor replacement open a closed panel.
- The panel leaves the composer usable. The correct tab or phone detail survives completion. Focus returns to a valid control, drafts survive and panel state stays local.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/claude-background-terminal-exit.helpers.ts",
    "apps/web/e2e/tests/task/background-work-snapshot.helpers.ts",
    "apps/web/e2e/tests/task/background-work-process-end.helpers.ts",
    "apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work-summary.tsx",
    "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/presentation.ts",
    "apps/web/components/task/chat/background-work/presentation.test.ts",
    "apps/web/e2e/tests/task/background-work-viewer.spec.ts",
    "apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts",
    "apps/web/e2e/tests/task/background-work-narrow-toolbar.spec.ts",
    "apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/pseudo/task.json"
  ],
  "scenarios": [
    {
      "id": "summary",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-005.1",
        "AC-AGENTS-BACKGROUND-WORK-005.5",
        "AC-AGENTS-BACKGROUND-WORK-005.7"
      ],
      "owner": "01-inline-background-activity",
      "setup": "Seed a shell, Monitor, waiting job and completed job. Include long names and missing start times.",
      "action": "Open with Enter or tap, replace the shell run, add another job, then close.",
      "expected": "The neutral pill counts running jobs only. The inline list shows readable titles, a recognizable Monitor and only evidenced elapsed times. Neither updates nor replacement open a closed panel.",
      "check": "Compare UI-01 with the rendered composer before and after activation. Assert no dialog for the summary, no horizontal overflow at 320px, accessible localized counts, static reduced motion and a single scrollable list.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "inspection",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-005.2",
        "AC-AGENTS-BACKGROUND-WORK-005.3",
        "AC-AGENTS-BACKGROUND-WORK-005.4",
        "AC-AGENTS-BACKGROUND-WORK-005.8"
      ],
      "owner": "01-inline-background-activity",
      "setup": "Type a draft and keep a running job in each of two sessions.",
      "action": "Toggle with keyboard or touch, type while expanded, use View all and job detail, finish the last job during inspection, navigate Back and switch sessions. Repeat with focus on Close at completion.",
      "expected": "The panel leaves the composer usable. The correct tab or phone detail survives completion. Focus returns to a valid control, drafts survive and panel state stays local.",
      "check": "Exercise both viewer suites and the narrow toolbar. Assert 44px touch targets, desktop Escape, mobile Back, correct history selection, no stop request, draft identity and visibility of adjacent controls. Capture last-job recovery.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

First reproduce the old summary overlay and the lost focus risk in focused tests. Reuse existing assertions on monitor labels and running counts. Check desktop at 1280px, phone at 390px and overflow at 320px. Save captures for each scenario and review legibility, keyboard clearance and focus.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/background-work/background-work.test.tsx components/task/chat/background-work/presentation.test.ts components/task/chat/background-work/background-work-clear-window.test.tsx)
(cd apps/web && pnpm run i18n:zh-hant)
(cd apps/web && pnpm run i18n:pseudo)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/chat-status-bar.tsx components/task/chat/chat-input-area.tsx components/task/chat/background-work/background-work-chip.tsx components/task/chat/background-work/background-work-summary.tsx components/task/chat/background-work/background-work-mobile-surface.tsx components/task/chat/background-work/background-work.test.tsx components/task/chat/background-work/presentation.ts components/task/chat/background-work/presentation.test.ts e2e/tests/task/background-work-viewer.spec.ts e2e/tests/task/mobile-background-work-viewer.spec.ts e2e/tests/task/background-work-narrow-toolbar.spec.ts e2e/tests/task/claude-monitor-lifecycle.helpers.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/background-work-viewer.spec.ts tests/task/background-work-narrow-toolbar.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/task/mobile-background-work-viewer.spec.ts)
(cd apps/web && pnpm e2e:raw --project=chromium --project=mobile-chrome tests/task/opencode-background-work.spec.ts tests/task/mobile-opencode-background-work.spec.ts tests/task/claude-monitor-lifecycle.spec.ts tests/task/claude-background-terminal-exit.spec.ts)
(cd apps/web && pnpm e2e:raw --project=chromium --project=mobile-chrome tests/task/background-work-process-end.spec.ts tests/task/mobile-background-work-process-end.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/components/task/chat/chat-input-area.tsx`
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`
- `apps/web/components/task/chat/background-work/background-work-summary.tsx`
- `apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx`
- `apps/web/components/task/chat/background-work/background-work.test.tsx`
- `apps/web/components/task/chat/background-work/presentation.ts`
- `apps/web/components/task/chat/background-work/presentation.test.ts`
- `apps/web/e2e/tests/task/background-work-viewer.spec.ts`
- `apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts`
- `apps/web/e2e/tests/task/background-work-narrow-toolbar.spec.ts`
- `apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts`

- Task locale catalogs listed in scenario inputs.

## Dependencies

None.

## Risks

The final job can finish with focus in an inspected detail. Complete it while reading output, then navigate Back. Keep the output accessible and the draft unchanged. A replacement run with missing start time must lose the old timer.

## Parallelism

One work order owns the shared composer and inspection state.

## Inputs

Use the linked design and the existing viewer fixtures. Refresh inputs for any new helpers before recording evidence.

## Results

Chromium and emulated mobile Chrome exercised the composer and inspection surfaces.

```json
[
  {
    "id": "summary",
    "attempt": 1,
    "revision": "08ed597638 + timestamp and inspection fixes",
    "digest": "fcc00403a365b62fd079901a91dee42eec28fb35b2c7b93d42e5fac500742e75",
    "observed": "The pill exposed the running count. Opening kept the draft visible. Both widths identified the monitor. Unit tests checked replacement and rejected invalid timestamps. A returning job stayed in the overview until selected again.",
    "evidence": [
      "/root/.cache/kdev-control/runs/background-58920/589unit6.txt",
      "/root/.cache/kdev-control/runs/background-58920/589desk.txt",
      "/root/.cache/kdev-control/runs/background-58920/589phone3.txt",
      "/root/.cache/kdev-control/runs/background-58920/589type4.txt",
      "/root/.cache/kdev-control/runs/background-58920/589i18n.txt",
      "/root/.cache/kdev-control/runs/background-58920/589red.txt",
      "/root/.cache/kdev-control/runs/background-58920/589red4.txt",
      "/root/.cache/kdev-control/runs/background-58920/589extra.txt",
      "/root/.cache/kdev-control/runs/background-58920/589proc.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/background-58920/589unit6.txt": "805f1439e5208cf7553c872d1e9cebff882c59b170cd952550a37d50915feead",
      "/root/.cache/kdev-control/runs/background-58920/589desk.txt": "6b42613e936d8e700fd9aae7e335ff451e5573fbabb99b6e81d821a7d97faeea",
      "/root/.cache/kdev-control/runs/background-58920/589phone3.txt": "24491742afed6718e1c23309b5cd28a9689d54bb911f080896268df6fa087266",
      "/root/.cache/kdev-control/runs/background-58920/589type4.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/background-58920/589i18n.txt": "f9e83b9e9e5dc48ffdf108b349a179d6c7acae9e1929ca61085fcea671a365b1",
      "/root/.cache/kdev-control/runs/background-58920/589red.txt": "4b171a1d944e62787cf4b78a35f1f97b25945d19d56293afa2640f1c1725a412",
      "/root/.cache/kdev-control/runs/background-58920/589red4.txt": "ac383c76289c048d238c56718de4cb5a84f156fc435807f22ea909a1bb1d6b5e",
      "/root/.cache/kdev-control/runs/background-58920/589extra.txt": "9b5bb2a62cf33f4b639dd2c2c492efb2d19d97c9f87facbb19623af86088c11f",
      "/root/.cache/kdev-control/runs/background-58920/589proc.txt": "ecbfee993b3a88dfc8c15efceace871e03f756a37528638cb789c7b69452b481",
      "/root/.cache/kdev-control/runs/background-58920/desktop-summary.png": "3479f58760a61daa5e32c03f6a458358119ca42f39b17580b1b68ea1c83a2f6f",
      "/root/.cache/kdev-control/runs/background-58920/phone-summary.png": "239cedd50bd8289c90467d289ef05c538b9f14df032393bb75ce007dcf9b306d"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/background-58920/desktop-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selection opens the relevant surface.",
        "visual_verdict": "pass",
        "visual": "The panel spans the composer and leaves clear space for row titles and actions."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/background-58920/phone-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone shows separate touch targets for each action.",
        "visual_verdict": "pass",
        "visual": "The panel spans the composer and leaves clear space for row titles and actions."
      }
    }
  },
  {
    "id": "inspection",
    "attempt": 1,
    "revision": "08ed597638 + timestamp and inspection fixes",
    "digest": "fcc00403a365b62fd079901a91dee42eec28fb35b2c7b93d42e5fac500742e75",
    "observed": "The desktop dock and phone overview both opened. Finishing the last job removed its trigger. Landscape kept the editor reachable, Back returned focus to the overview row, and successor command checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/background-58920/589unit6.txt",
      "/root/.cache/kdev-control/runs/background-58920/589desk.txt",
      "/root/.cache/kdev-control/runs/background-58920/589phone3.txt",
      "/root/.cache/kdev-control/runs/background-58920/589type4.txt",
      "/root/.cache/kdev-control/runs/background-58920/589i18n.txt",
      "/root/.cache/kdev-control/runs/background-58920/589red.txt",
      "/root/.cache/kdev-control/runs/background-58920/589red4.txt",
      "/root/.cache/kdev-control/runs/background-58920/589extra.txt",
      "/root/.cache/kdev-control/runs/background-58920/589proc.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/background-58920/589unit6.txt": "805f1439e5208cf7553c872d1e9cebff882c59b170cd952550a37d50915feead",
      "/root/.cache/kdev-control/runs/background-58920/589desk.txt": "6b42613e936d8e700fd9aae7e335ff451e5573fbabb99b6e81d821a7d97faeea",
      "/root/.cache/kdev-control/runs/background-58920/589phone3.txt": "24491742afed6718e1c23309b5cd28a9689d54bb911f080896268df6fa087266",
      "/root/.cache/kdev-control/runs/background-58920/589type4.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/background-58920/589i18n.txt": "f9e83b9e9e5dc48ffdf108b349a179d6c7acae9e1929ca61085fcea671a365b1",
      "/root/.cache/kdev-control/runs/background-58920/589red.txt": "4b171a1d944e62787cf4b78a35f1f97b25945d19d56293afa2640f1c1725a412",
      "/root/.cache/kdev-control/runs/background-58920/589red4.txt": "ac383c76289c048d238c56718de4cb5a84f156fc435807f22ea909a1bb1d6b5e",
      "/root/.cache/kdev-control/runs/background-58920/589extra.txt": "9b5bb2a62cf33f4b639dd2c2c492efb2d19d97c9f87facbb19623af86088c11f",
      "/root/.cache/kdev-control/runs/background-58920/589proc.txt": "ecbfee993b3a88dfc8c15efceace871e03f756a37528638cb789c7b69452b481",
      "/root/.cache/kdev-control/runs/background-58920/desktop-inspection.png": "8f18aed42489cbdab24459fc946469bd282c2983c62d3993a0cdd1a0c57b3f5b",
      "/root/.cache/kdev-control/runs/background-58920/phone-inspection.png": "e99eb98fb265cbf30bc121ab1a6680c216b8057833c93b2721818e15bb05883b"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/background-58920/desktop-inspection.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selection opens the relevant surface.",
        "visual_verdict": "pass",
        "visual": "The separate inspection surface keeps long commands contained and actions reachable."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/background-58920/phone-inspection.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone shows separate touch targets for each action.",
        "visual_verdict": "pass",
        "visual": "The separate inspection surface keeps long commands contained and actions reachable."
      }
    }
  },
  {
    "id": "summary",
    "resolution": "Rechecked the affected desktop and phone flows after rebasing and correcting disclosure alignment.",
    "attempt": 2,
    "revision": "155af6d93c + alignment and preparation fixes",
    "digest": "661e919ad3e8bd0d95aeb38905c4a98ac5c05bcc3e575a7df0ea876ac2d5b995",
    "observed": "The background activity summary identified the running monitor at both widths.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/mixed.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/desk.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/remainder.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/mixed.txt": "91535273a487b3eb5d409f4d831049277123087a71cc046b4a5c46253ab76412",
      "/root/.cache/kdev-control/runs/pr6127-alignment/desk.txt": "ba7e7cd07ee71bcb34f1c472e57cd4413b7185992bdb0cd9f482e7ccd0519e77",
      "/root/.cache/kdev-control/runs/pr6127-alignment/remainder.txt": "2d809bc7935b8a5eeace56f8b7a4bb8ca5de8bdcc513098f376360f2381ede86",
      "/root/.cache/kdev-control/runs/pr6127-alignment/background-work-viewer--background-work-running-summary-with-monitor.png": "c2e2b97b05defbbb7acdf3924523a5f5459b62d03a6b3f2ede4a01da5fc12845",
      "/root/.cache/kdev-control/runs/pr6127-alignment/mobile-background-work-viewer--mobile-background-work-summary-with-monitor.png": "722f632f370ea8088ea2f1836d35397fa80c33c2323c384ccf1b97cb8ed8f0c3"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/background-work-viewer--background-work-running-summary-with-monitor.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "The background activity summary identified the running monitor at both widths."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/mobile-background-work-viewer--mobile-background-work-summary-with-monitor.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "The background activity summary identified the running monitor at both widths."
      }
    }
  },
  {
    "id": "inspection",
    "resolution": "Rechecked the affected desktop and phone flows after rebasing and correcting disclosure alignment.",
    "attempt": 2,
    "revision": "155af6d93c + alignment and preparation fixes",
    "digest": "661e919ad3e8bd0d95aeb38905c4a98ac5c05bcc3e575a7df0ea876ac2d5b995",
    "observed": "The shell identity flow reached job detail, exit and reconnect on both widths.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/mixed.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/desk.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/remainder.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/mixed.txt": "91535273a487b3eb5d409f4d831049277123087a71cc046b4a5c46253ab76412",
      "/root/.cache/kdev-control/runs/pr6127-alignment/desk.txt": "ba7e7cd07ee71bcb34f1c472e57cd4413b7185992bdb0cd9f482e7ccd0519e77",
      "/root/.cache/kdev-control/runs/pr6127-alignment/remainder.txt": "2d809bc7935b8a5eeace56f8b7a4bb8ca5de8bdcc513098f376360f2381ede86",
      "/root/.cache/kdev-control/runs/pr6127-alignment/claude-shell-identity--desktop-detail.png": "e80114bb77827c9278d0eff56cb1fbee9cc806b02970c3071b2c577c2f71ab2a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/mobile-claude-shell-identity--phone-detail.png": "a9621417e38e80e52cf2baa4313abe5105cb489dec42498be6cb9d80e8e11c53"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/claude-shell-identity--desktop-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "The shell identity flow reached job detail, exit and reconnect on both widths."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/mobile-claude-shell-identity--phone-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "The shell identity flow reached job detail, exit and reconnect on both widths."
      }
    }
  }
]
```
