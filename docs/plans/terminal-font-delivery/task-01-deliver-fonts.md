---
id: "01-deliver-fonts"
specification_version: 1
title: "Deliver the two terminal fonts"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TERMINAL-FONT-DELIVERY-001
acceptance_criteria:
  - AC-UI-TERMINAL-FONT-DELIVERY-001.1
  - AC-UI-TERMINAL-FONT-DELIVERY-001.2
  - AC-UI-TERMINAL-FONT-DELIVERY-001.3
  - AC-UI-TERMINAL-FONT-DELIVERY-001.4
  - AC-UI-TERMINAL-FONT-DELIVERY-001.5
  - AC-UI-TERMINAL-FONT-DELIVERY-001.6
system_design:
  - ../../specs/ui/system-design/terminal-font-delivery.md
---

# Task 01: Deliver the two terminal fonts

## Summary

Serve Fira Code and JetBrains Mono from Kandev and use them, with the existing icons,
where the chosen terminal font is not installed.

## In scope

- The font files, their licenses and the font faces.
- The font stack and the hook that measures again.
- The help text in every supported locale and `docs/public/developer-tools.md`.

## Out of scope

- Ligatures, other fonts, more icons and new choices.
- The server and the stored value.

## Acceptance

- Without the font, a chosen Fira Code or JetBrains Mono shows its own letters and icons.
- With the font, or with another choice, no text font is downloaded. The icon file loads only
  when a terminal with one of the two choices shows an icon that the installed font lacks.
- A custom or other primary family stays unchanged.
- When the font arrives late, the rows and columns fit again and the shell knows it.

## UI mocks

See the [self-contained mock source](mocks.html). [UI-01](mocks.html?view=ui-01) shows the
desktop terminal before and after. [UI-02](mocks.html?view=ui-02) shows the phone terminal.
Both cover AC-UI-TERMINAL-FONT-DELIVERY-001.1 and AC-UI-TERMINAL-FONT-DELIVERY-001.2.
[UI-03](mocks.html?view=ui-03) shows the desktop font setting. [UI-04](mocks.html?view=ui-04)
shows the phone setting. Both cover AC-UI-TERMINAL-FONT-DELIVERY-001.6.

Rendered captures: [UI-01](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-01.png),
[UI-02](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-02.png),
[UI-03](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-03.png), and
[UI-04](../../../apps/web/.pr-assets/mocks/terminal-font-delivery/ui-04.png).

The terminal keeps its existing bounds and row order. The setting keeps the font control
above its help text. These positions are required. The sample names and terminal output are
illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/theme/src/fonts.css",
    "apps/web/app/globals-font-fallback.test.ts",
    "apps/web/app/globals.css",
    "apps/web/components/task/passthrough-terminal.tsx",
    "apps/web/components/task/shell-terminal.tsx",
    "apps/web/components/task/use-terminal-font-load.test.ts",
    "apps/web/components/task/use-terminal-font-load.ts",
    "apps/web/e2e/tests/terminal/mobile-terminal-font-delivery.spec.ts",
    "apps/web/e2e/tests/terminal/terminal-font-delivery.spec.ts",
    "apps/web/e2e/tests/terminal/terminal-font-helpers.ts",
    "apps/web/lib/terminal/terminal-font.test.ts",
    "apps/web/lib/terminal/terminal-font.ts",
    "apps/web/public/fonts/fira-code/LICENSE",
    "apps/web/public/fonts/fira-code/fira-code-408e876a.woff2",
    "apps/web/public/fonts/jetbrains-mono/LICENSE",
    "apps/web/public/fonts/jetbrains-mono/jetbrains-mono-fe7b565a.woff2",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "docs/public/developer-tools.md"
  ],
  "scenarios": [
    {
      "id": "installed-font-wins",
      "ac": [
        "AC-UI-TERMINAL-FONT-DELIVERY-001.1",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.2",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.3",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.5"
      ],
      "owner": "01-deliver-fonts",
      "setup": "The default, every kind of choice, and a custom font.",
      "action": "Build the font stack and read the font faces.",
      "expected": "The delivered faces stand directly behind exact supported primary names for Fira Code and JetBrains Mono. Custom and other primary families do not change. Each face covers only characters its file has. Each file matches the hash in its name and has a license.",
      "check": "Run the web tests of the font stack and the font faces.",
      "surfaces": []
    },
    {
      "id": "late-font",
      "ac": ["AC-UI-TERMINAL-FONT-DELIVERY-001.4"],
      "owner": "01-deliver-fonts",
      "setup": "An open terminal, a font of its stack and a font of the rest of the page.",
      "action": "Finish the download of each font, and unmount the terminal.",
      "expected": "Only its own font makes the terminal measure again, clear its glyphs and fit. Nothing happens after unmount.",
      "check": "Run the web tests of the hook and of the terminals that use it.",
      "surfaces": []
    },
    {
      "id": "device-without-font",
      "ac": [
        "AC-UI-TERMINAL-FONT-DELIVERY-001.1",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.2",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.3",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.4",
        "AC-UI-TERMINAL-FONT-DELIVERY-001.6"
      ],
      "owner": "01-deliver-fonts",
      "setup": "A desktop and an emulated phone without JetBrains Mono, a proportional fallback font, and a slow download.",
      "action": "Open a task terminal with the default font, choose JetBrains Mono, open it again, ask the shell for its size before and after the font arrives, and print icons.",
      "expected": "The default loads no font. The choice loads its text font once when it is missing, and loads the icon subset when needed. The shell reports more columns for the narrower letters. UI-01 through UI-04 are shown.",
      "check": "Run terminal-font-delivery.spec.ts and mobile-terminal-font-delivery.spec.ts, with the existing terminal, terminal settings and Changes tests as controls. Inspect the captures against UI-01 through UI-04 and the shared UI review.",
      "surfaces": ["desktop/terminal", "phone/terminal", "phone/setting"]
    }
  ]
}
```

## Verification

Run from the repository root. The browser tests need the prerequisites in the
[E2E quick start](../../../apps/web/e2e/README.md).

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run --maxWorkers=3 terminal globals-font-fallback)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/terminal/terminal-font-delivery.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/terminal/mobile-terminal-font-delivery.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/terminal/terminal-settings.spec.ts e2e/tests/terminal/terminal-theme.spec.ts e2e/tests/terminal/terminal-agent.spec.ts e2e/tests/terminal/terminal-jump-to-latest.spec.ts e2e/tests/settings/settings-manual-save.spec.ts e2e/tests/git/changes-history-regression.spec.ts e2e/tests/git/large-changes-virtualization.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/terminal/mobile-terminal-theme.spec.ts e2e/tests/terminal/mobile-terminal-keybar.spec.ts e2e/tests/terminal/mobile-passthrough-rendering.spec.ts e2e/tests/settings/mobile-general-settings.spec.ts e2e/tests/git/mobile-changes-history-regression.spec.ts e2e/tests/git/mobile-large-changes-virtualization.spec.ts -- --retries=0)
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- Restoring the font option redraws the terminal once. It happens only when a delivered
  font arrives, so at most twice for one page.

## Parallelism

`sequential`

## Inputs

- [Terminal font requirement](../../specs/ui/requirements/terminal-font-delivery.md#req-ui-terminal-font-delivery-001-the-chosen-terminal-font-works-on-every-device)
  and [design](../../specs/ui/system-design/terminal-font-delivery.md#late-fonts).
- `NerdFontBundledGlyphs` in `apps/packages/theme/src/fonts.css`: the pattern for delivered faces.

## Results

```json
[
  {
    "id": "installed-font-wins",
    "attempt": 1,
    "revision": "5f9287a2ab + working tree",
    "digest": "07b7f0095d487d57839250a104acc19470290ed950c6187e9837f42694551705",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 terminal globals-font-fallback\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "This run checked preset stack order, font file hashes and licenses, character coverage, and the font event. It did not check custom prefixes in the primary family. 355 tests in 49 files passed, with typecheck, lint and the locale checks. The hand check did not confirm icon-subset requests for missing icon glyphs with an installed text font.",
    "evidence": [
      "~/.cache/kdev-control/runs/terminal-font/a1/vitest.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/typecheck.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/lint.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/terminal-font/a1/vitest.log": "4473d0ebecea7fb3f7f315275a8d4e73b8405fe48a08d2fd156207e62fc8e84c",
      "~/.cache/kdev-control/runs/terminal-font/a1/typecheck.log": "dd7a831ae473d00b9466ac7911dc65717e5bf5238b1f961632eb3cf461b0aeb7",
      "~/.cache/kdev-control/runs/terminal-font/a1/lint.log": "f3446cb1ff12b08f18349525cec42d42c71fd4764e7086f62a5a5a1305a72f28",
      "~/.cache/kdev-control/runs/terminal-font/a1/i18n.log": "46884d310982ec54d40b882d93483f823e483cab758b88099bec7c21c7cc210e"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "late-font",
    "attempt": 1,
    "revision": "5f9287a2ab + working tree",
    "digest": "07b7f0095d487d57839250a104acc19470290ed950c6187e9837f42694551705",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 terminal globals-font-fallback",
    "observed": "Only a font of its own stack made the terminal measure again, clear its glyphs and fit. Nothing happened after unmount. With the listener switched off, the desktop browser test failed because the shell kept its old width.",
    "evidence": [
      "~/.cache/kdev-control/runs/terminal-font/a1/vitest.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/without-hook.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/terminal-font/a1/vitest.log": "4473d0ebecea7fb3f7f315275a8d4e73b8405fe48a08d2fd156207e62fc8e84c",
      "~/.cache/kdev-control/runs/terminal-font/a1/without-hook.log": "4dd9108fea6c209ed1ced99257c8bbdf47806ef55c034cf82b8088ef69e9ca3d"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "device-without-font",
    "attempt": 1,
    "revision": "5f9287a2ab + working tree",
    "digest": "07b7f0095d487d57839250a104acc19470290ed950c6187e9837f42694551705",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/terminal/terminal-font-delivery.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/terminal/mobile-terminal-font-delivery.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/terminal/terminal-settings.spec.ts e2e/tests/terminal/terminal-theme.spec.ts e2e/tests/terminal/terminal-agent.spec.ts e2e/tests/terminal/terminal-jump-to-latest.spec.ts e2e/tests/settings/settings-manual-save.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/terminal/mobile-terminal-theme.spec.ts e2e/tests/terminal/mobile-terminal-keybar.spec.ts e2e/tests/terminal/mobile-passthrough-rendering.spec.ts e2e/tests/settings/mobile-general-settings.spec.ts -- --retries=0",
    "observed": "The default font loaded nothing. The choice loaded one text font, and the icons when they were printed. The shell reported more columns after the font arrived, on desktop and phone. The control files passed: 22 tests on desktop and 29 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/terminal-font/a1/e2e-desktop.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/e2e-phone.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/control-desktop.log",
      "~/.cache/kdev-control/runs/terminal-font/a1/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/terminal-font/a1/e2e-desktop.log": "7e2867fa8b551d4573a5c926d1e0390c3a6ba16d55005fcc7f093667683dde81",
      "~/.cache/kdev-control/runs/terminal-font/a1/e2e-phone.log": "b17f61ebd56e52ac98651ec151e6f4b71293ffbe3fa7083aba45363ff65bac5d",
      "~/.cache/kdev-control/runs/terminal-font/a1/control-desktop.log": "49729fd829d804499e57a2191daa810059915584fd1f9368b186135834d1bfd8",
      "~/.cache/kdev-control/runs/terminal-font/a1/control-phone.log": "abe6f8ab11b79c67e71261c9e3515c641e57d580b2be304cfa472a03652684a8",
      "~/.cache/kdev-control/runs/terminal-font/a1/desktop-terminal.png": "69d16ad7aaa1977d4850c80d4b487dc9f146e88316e1c0f3a2eb3ec99c4416fd",
      "~/.cache/kdev-control/runs/terminal-font/a1/phone-terminal.png": "2dc8f0e6722b151c05b3bea2c0e4ac48391ee7db77b4c501ca281602eea52052",
      "~/.cache/kdev-control/runs/terminal-font/a1/phone-setting.png": "eb56e3a6169ecf9779e22c4fa5744630ceb400b4cc371d5ce5d97653d382a593"
    },
    "verdict": "pass",
    "review": {
      "desktop/terminal": {
        "capture": "~/.cache/kdev-control/runs/terminal-font/a1/desktop-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The terminal as before, with the chosen letters and no new controls.",
        "visual_verdict": "pass",
        "visual": "Text and icons share one line height, and the folder is complete on its blue background."
      },
      "phone/terminal": {
        "capture": "~/.cache/kdev-control/runs/terminal-font/a1/phone-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The terminal as before, with no message about the font.",
        "visual_verdict": "pass",
        "visual": "The letters are sharp, the icons are complete, and the last row stays above the key bar."
      },
      "phone/setting": {
        "capture": "~/.cache/kdev-control/runs/terminal-font/a1/phone-setting.png",
        "simplicity_verdict": "pass",
        "simplicity": "One more sentence in the existing help text.",
        "visual_verdict": "pass",
        "visual": "The text wraps to four lines inside the card and stays readable."
      }
    }
  },
  {
    "id": "installed-font-wins",
    "attempt": 2,
    "revision": "51fa55c0a9 + working tree",
    "digest": "39dbb6dd754529cc315fe360f5614c270859ea9d911fafb413916d90f53842dd",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 terminal globals-font-fallback\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "The delivered faces stand behind the installed names of both fonts, and all other stacks are unchanged. Every file matches its hash, has a license and covers only its own characters. 355 tests in 49 files passed, with typecheck, lint and the locale checks. By hand, a browser with the font installed downloaded nothing, also for characters that the font lacks.",
    "evidence": [
      "~/.cache/kdev-control/runs/terminal-font/a2/vitest.log",
      "~/.cache/kdev-control/runs/terminal-font/a2/typecheck.log",
      "~/.cache/kdev-control/runs/terminal-font/a2/lint.log",
      "~/.cache/kdev-control/runs/terminal-font/a2/i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/terminal-font/a2/vitest.log": "598b901e3754f464e53c5969e3876aba393fc2c0ba4bac5540192e5f56c8b8c3",
      "~/.cache/kdev-control/runs/terminal-font/a2/typecheck.log": "dd7a831ae473d00b9466ac7911dc65717e5bf5238b1f961632eb3cf461b0aeb7",
      "~/.cache/kdev-control/runs/terminal-font/a2/lint.log": "f3446cb1ff12b08f18349525cec42d42c71fd4764e7086f62a5a5a1305a72f28",
      "~/.cache/kdev-control/runs/terminal-font/a2/i18n.log": "46884d310982ec54d40b882d93483f823e483cab758b88099bec7c21c7cc210e"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "This recorded attempt predates the exact primary-name matching and separate text-font download criteria. The fixup adds custom stack cases and updates the expected behavior."
  },
  {
    "id": "late-font",
    "attempt": 2,
    "revision": "51fa55c0a9 + working tree",
    "digest": "39dbb6dd754529cc315fe360f5614c270859ea9d911fafb413916d90f53842dd",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 terminal globals-font-fallback",
    "observed": "Only a font of its own stack made the terminal measure again, clear its glyphs and fit. A font event without fonts and events after unmount did nothing.",
    "evidence": ["~/.cache/kdev-control/runs/terminal-font/a2/vitest.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/terminal-font/a2/vitest.log": "598b901e3754f464e53c5969e3876aba393fc2c0ba4bac5540192e5f56c8b8c3"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "After a review, the listener ignores a font event without fonts, which the Changes tests send. All checks ran again on the final code."
  },
  {
    "id": "device-without-font",
    "attempt": 2,
    "revision": "51fa55c0a9 + working tree",
    "digest": "39dbb6dd754529cc315fe360f5614c270859ea9d911fafb413916d90f53842dd",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/terminal/terminal-font-delivery.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/terminal/mobile-terminal-font-delivery.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/terminal/terminal-settings.spec.ts e2e/tests/terminal/terminal-theme.spec.ts e2e/tests/terminal/terminal-agent.spec.ts e2e/tests/terminal/terminal-jump-to-latest.spec.ts e2e/tests/settings/settings-manual-save.spec.ts e2e/tests/git/changes-history-regression.spec.ts e2e/tests/git/large-changes-virtualization.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/terminal/mobile-terminal-theme.spec.ts e2e/tests/terminal/mobile-terminal-keybar.spec.ts e2e/tests/terminal/mobile-passthrough-rendering.spec.ts e2e/tests/settings/mobile-general-settings.spec.ts e2e/tests/git/mobile-changes-history-regression.spec.ts e2e/tests/git/mobile-large-changes-virtualization.spec.ts -- --retries=0",
    "observed": "The default font loaded nothing. The choice loaded one text font, and the icons when they were printed. The shell reported more columns after the font arrived, on desktop and phone. The control files passed: 31 tests on desktop and 36 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/terminal-font/a2/e2e-desktop.log",
      "~/.cache/kdev-control/runs/terminal-font/a2/e2e-phone.log",
      "~/.cache/kdev-control/runs/terminal-font/a2/control-desktop.log",
      "~/.cache/kdev-control/runs/terminal-font/a2/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/terminal-font/a2/e2e-desktop.log": "6b11ac5a58ba9a5cc7d6dcdce0fa2a3f2e6af0e8aab0a431f3d0594ca8e071bf",
      "~/.cache/kdev-control/runs/terminal-font/a2/e2e-phone.log": "0281f50f9b7cf85cf2347ab3b7a43e0dcb474867334390a0920a4897cb97d6a3",
      "~/.cache/kdev-control/runs/terminal-font/a2/control-desktop.log": "c3a50c8e16122e0830647be9fe6b39362c082e9563fb1cae2de7e0021e66f55a",
      "~/.cache/kdev-control/runs/terminal-font/a2/control-phone.log": "cd7dd7d87319454f32452865fc9612a91f97bc3653e58933d31e5a83154426a6",
      "~/.cache/kdev-control/runs/terminal-font/a2/desktop-terminal.png": "69d16ad7aaa1977d4850c80d4b487dc9f146e88316e1c0f3a2eb3ec99c4416fd",
      "~/.cache/kdev-control/runs/terminal-font/a2/phone-terminal.png": "2dc8f0e6722b151c05b3bea2c0e4ac48391ee7db77b4c501ca281602eea52052",
      "~/.cache/kdev-control/runs/terminal-font/a2/phone-setting.png": "eb56e3a6169ecf9779e22c4fa5744630ceb400b4cc371d5ce5d97653d382a593"
    },
    "verdict": "pass",
    "review": {
      "desktop/terminal": {
        "capture": "~/.cache/kdev-control/runs/terminal-font/a2/desktop-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The terminal as before, with the chosen letters and no new controls.",
        "visual_verdict": "pass",
        "visual": "Text and icons share one line height, and the folder is complete on its blue background."
      },
      "phone/terminal": {
        "capture": "~/.cache/kdev-control/runs/terminal-font/a2/phone-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The terminal as before, with no message about the font.",
        "visual_verdict": "pass",
        "visual": "The letters are sharp, the icons are complete, and the last row stays above the key bar."
      },
      "phone/setting": {
        "capture": "~/.cache/kdev-control/runs/terminal-font/a2/phone-setting.png",
        "simplicity_verdict": "pass",
        "simplicity": "One more sentence in the existing help text.",
        "visual_verdict": "pass",
        "visual": "The text wraps to four lines inside the card and stays readable."
      }
    },
    "resolution": "After a review, the browser tests wait until the terminal had its turn to measure the font, the Changes tests joined the controls, and image mocks replaced the text previews. All checks ran again on the final code."
  }
]
```
