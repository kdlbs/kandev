---
id: "01-toggle"
specification_version: 1
title: "Bind and toggle Quick Terminal"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-QUICK-TERMINAL-004
acceptance_criteria:
  - AC-UI-QUICK-TERMINAL-004.1
  - AC-UI-QUICK-TERMINAL-004.2
  - AC-UI-QUICK-TERMINAL-004.3
system_design:
  - ../../specs/ui/system-design/quick-terminal-shortcut.md
---

# Task 01: Bind and toggle Quick Terminal

## Summary

Expose the existing workspace terminal through an optional keyboard binding.
Keep the visible launchers and host shell lifecycle intact.

## In scope

Extend the registry tests first, including the fixed count of 17. Add the
localized settings key in every locale and regenerate pseudo. Exercise global
capture and launcher behavior before wiring the action. Document opt-in use
in developer tools with the docs-maintainer skill.

## Out of scope

Shell selection changes, new settings storage, additional dialogs and palette entries.

## Acceptance

- Record, replace and reset independently with persisted readback.
- Open or switch to the correct terminal and dismiss without losing the session.
- Preserve host shell routing, other shortcuts, agent settings and touch access.

## ASCII UI preview

[UI-01](plan.md#ascii-ui-preview), 004.1, desktop and phone settings row.

```text
Quick Chat         [existing keys]
Quick Terminal     [Unbound]
Bottom Terminal    [existing keys]

Quick Terminal     [Press a key combo...]
Quick Terminal     [Ctrl+Shift+Y] [Reset]
                   [Save changes]
```

Keep one localized row in the scrolling list and the floating save action.
The last lines illustrate recording and bound states. Key choice is illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/keyboard/shortcut-overrides.ts",
    "apps/web/lib/keyboard/shortcut-overrides.test.ts",
    "apps/web/hooks/use-quick-terminal-launcher.ts",
    "apps/web/hooks/use-quick-terminal-launcher.test.ts",
    "apps/web/components/global-commands.tsx",
    "apps/web/components/global-commands.test.tsx",
    "apps/web/hooks/use-keyboard-shortcut.test.ts",
    "apps/web/components/config-chat/use-config-chat.ts",
    "apps/web/components/config-chat/use-config-chat.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-modal.ts",
    "apps/web/components/quick-chat/use-quick-chat-modal.test.ts",
    "apps/web/components/quick-chat/quick-chat-focus.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-agent-selection.ts",
    "apps/web/components/quick-chat/quick-chat-modal.tsx",
    "apps/web/e2e/tests/settings/integration-shortcuts-helpers.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/hooks/use-keyboard-shortcut.ts",
    "apps/web/components/settings/keyboard-shortcuts-card.tsx",
    "apps/web/components/quick-chat/quick-chat-focus.ts",
    "apps/web/components/quick-chat/quick-terminal-tab-view.tsx",
    "apps/web/lib/state/slices/ui/quick-terminal-actions.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/settings/keyboard-shortcuts.spec.ts",
    "apps/web/e2e/tests/settings/mobile-keyboard-shortcuts-filter.spec.ts",
    "apps/web/e2e/tests/terminal/quick-terminal.spec.ts",
    "apps/web/e2e/tests/terminal/mobile-quick-terminal.spec.ts",
    "apps/web/e2e/tests/terminal/terminal-test-helpers.ts",
    "apps/backend/internal/agent/loginpty/handlers.go",
    "docs/public/developer-tools.md",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "dispatch",
      "owner": "01-toggle",
      "ac": [
        "AC-UI-QUICK-TERMINAL-004.1",
        "AC-UI-QUICK-TERMINAL-004.2"
      ],
      "setup": "Empty overrides, saved chord and two workspaces",
      "action": "Resolve overrides, dispatch repeat and normal presses, switch workspace during delayed list, resolve pending agent and configuration starts after a terminal switch",
      "expected": "No default, repeat, missing workspace or stale activation. Only a selected local terminal dismisses. Pointer still launches. Late starts preserve terminal selection and the original focus target.",
      "check": "Vitest registry, global commands and launcher assertions",
      "surfaces": []
    },
    {
      "id": "record",
      "owner": "01-toggle",
      "ac": [
        "AC-UI-QUICK-TERMINAL-004.1"
      ],
      "setup": "Clean shortcut settings",
      "action": "Record, save, reload, replace, record the same chord, launch the replacement, reset, save and reload again",
      "expected": "Recording the saved chord and using stale chords generate no terminal requests. Only the saved chord works outside recording. Reset restores Unbound and other rows retain their values.",
      "check": "Chromium keyboard-shortcuts with UI-01 captures and reload assertions",
      "surfaces": [
        "desktop/unbound",
        "desktop/recording",
        "desktop/bound",
        "desktop/reset"
      ]
    },
    {
      "id": "shell",
      "owner": "01-toggle",
      "ac": [
        "AC-UI-QUICK-TERMINAL-004.2",
        "AC-UI-QUICK-TERMINAL-004.3"
      ],
      "setup": "Host and Kandev shells differ, workspace has no terminal",
      "action": "Open by chord, set a shell variable, toggle with xterm focused, reopen, switch from chat, exit and reopen",
      "expected": "One host shell retains the variable until exit. Chat switches to terminal. Exit shows explicit recovery. Agent and bottom terminal configuration unchanged.",
      "check": "Chromium quick-terminal and shell comparison below",
      "surfaces": [
        "desktop/terminal",
        "desktop/dismissed",
        "desktop/reopened",
        "desktop/exited"
      ]
    },
    {
      "id": "phone",
      "owner": "01-toggle",
      "ac": [
        "AC-UI-QUICK-TERMINAL-004.1",
        "AC-UI-QUICK-TERMINAL-004.3"
      ],
      "setup": "Phone settings and workspace",
      "action": "Filter for Quick Terminal, inspect row, launch and dismiss via touch",
      "expected": "Recorder fits viewport and existing touch launcher and dismissal work",
      "check": "Mobile Chrome filtered row and mobile terminal captures",
      "surfaces": [
        "phone/settings",
        "phone/terminal",
        "phone/dismissed"
      ]
    }
  ]
}
```

## Verification

Run the named scenarios above. Compare each capture with UI-01 or the existing
terminal layout using the shared UI review. Retain screenshots, command output
and assertions in the private run directory. For record, try the old chord
after replacement and reset on the workspace page. Restore settings in cleanup.

Highest risk is silent shell replacement. On a Unix host with two installed
shells, set the backend SHELL to one and Kandev's terminal preference to the
other. Compare process names with `ps -p $$ -o comm=` in launcher and shortcut
sessions and the bottom terminal. Check the agent configuration before and
after. Set a unique non-exported variable and read it by name after reopen,
checking computed output and PID, never command echo. Assert no duplicate tab
or extra shell input. Keep this comparison as a local manual check if the
managed fixture cannot configure distinct shells.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/keyboard/shortcut-overrides.test.ts components/global-commands.test.tsx hooks/use-quick-terminal-launcher.test.ts hooks/use-keyboard-shortcut.test.ts components/quick-chat/{quick-chat-focus,use-quick-chat-modal}.test.ts components/config-chat/use-config-chat.test.ts)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm exec oxlint lib/keyboard/shortcut-overrides*.ts components/global-commands*.tsx hooks/use-quick-terminal-launcher*.ts e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/settings/mobile-keyboard-shortcuts-filter.spec.ts e2e/tests/terminal/{quick-terminal,mobile-quick-terminal}.spec.ts hooks/use-keyboard-shortcut*.ts components/quick-chat/{quick-chat-focus,use-quick-chat-modal}{,.test}.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/terminal/quick-terminal.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/settings/mobile-keyboard-shortcuts-filter.spec.ts e2e/tests/terminal/mobile-quick-terminal.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

Under `apps/web`, edit `lib/keyboard/shortcut-overrides.ts`,
`components/global-commands.tsx`, `hooks/use-quick-terminal-launcher.ts`,
their adjacent tests, `src/locales/*/settings.json` and the Playwright specs
above. Update `docs/public/developer-tools.md`.

## Dependencies

None. Shell comparison requires two installed shells and permitted host execution.

## Risks

Avoid capturing the dialog itself as the focus return target on chat switches.
Do not let delayed listing select a previous workspace.

## Parallelism

sequential

## Inputs

Use the linked design and requirement, Quick Chat capture handler, sidebar
unbound shortcut and existing terminal buffer helpers.

## Results

```json
[
  {
    "id": "dispatch",
    "attempt": 1,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted changes",
    "digest": "17f8627d6db8c3dd3f6907b1d23177f1c12b379fb5a1ce0ce907a04ef77bc503",
    "observed": "24 Vitest checks passed across registry, launcher and global commands. Held keys, delayed workspace changes and pointer routing covered.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/unit2",
      "/home/worker/.cache/kdev-control/runs/qt6407/lint3",
      "/home/worker/.cache/kdev-control/runs/qt6407/i18n",
      "/home/worker/.cache/kdev-control/runs/qt6407/types2"
    ],
    "verdict": "pass",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/unit2": "96782e67d025f635da92889a0c8626745d65a5b8f9607b4c08fea68896611ff4",
      "/home/worker/.cache/kdev-control/runs/qt6407/lint3": "5af7946810590d8cb99309aec805b0d92ed728fec504d7146ec4259f51ce5320",
      "/home/worker/.cache/kdev-control/runs/qt6407/i18n": "a290eb7a8bfada44efc470910da74fa5da143d7a9eaa922f95e3991472c36204",
      "/home/worker/.cache/kdev-control/runs/qt6407/types2": "6dcee8cb980c56d1dea8b2ca0d229df8ab6c2556622d843a6ff18444ed1ec276"
    }
  },
  {
    "id": "record",
    "attempt": 1,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted changes",
    "digest": "17f8627d6db8c3dd3f6907b1d23177f1c12b379fb5a1ce0ce907a04ef77bc503",
    "observed": "Chromium recorded and replaced a chord, reloaded both changes, reset to unbound and checked former chords.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop2"
    ],
    "verdict": "pass",
    "review": {
      "desktop/unbound": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-unbound.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filtering gives one record button.",
        "visual_verdict": "pass",
        "visual": "The unbound state is legible beside Quick Terminal."
      },
      "desktop/recording": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-recording.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clicking the binding starts recording in place.",
        "visual_verdict": "pass",
        "visual": "The outlined prompt fits the row."
      },
      "desktop/bound": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-bound.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved chord has an adjacent reset control.",
        "visual_verdict": "pass",
        "visual": "The row aligns between Quick Chat and Toggle Bottom Terminal."
      },
      "desktop/reset": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset restores the original action.",
        "visual_verdict": "pass",
        "visual": "Unbound is visible and the reset icon is gone."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop2": "f056fa631b4fb8e067b0ce0a9948740fc4d0384e6de9487a77697987636b4d0f",
      "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-unbound.png": "d9ccfb7187229e9658e13ffc4ea0f095a1a7e4dd3fad6de3e0dab50bbffe2f78",
      "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-recording.png": "2fcc3defc7053041b90c81d50719486b4a2b549b233a1d81d3e213ea96ed1a75",
      "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-bound.png": "430f408e93bcdfe09e9075364fdff23d97890f2967f626a3036aa49562b149a9",
      "/home/worker/.cache/kdev-control/runs/qt6407/keyboard-shortcuts--desktop-reset.png": "9c66bf38f15dd9cd8bd9e12961ad9e048125b8f09b53159a78c26759fa967c50"
    }
  },
  {
    "id": "phone",
    "attempt": 1,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted changes",
    "digest": "17f8627d6db8c3dd3f6907b1d23177f1c12b379fb5a1ce0ce907a04ef77bc503",
    "observed": "All three Mobile Chrome cases passed for filtered settings and touch terminal controls.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile2"
    ],
    "verdict": "pass",
    "review": {
      "phone/settings": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/mobile-keyboard-shortcuts-filter--phone-settings-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search exposes the single binding.",
        "visual_verdict": "pass",
        "visual": "Recorder clears the floating save bar and fits the width."
      },
      "phone/terminal": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/mobile-quick-terminal--phone-controls.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch keys remain available below the shell.",
        "visual_verdict": "pass",
        "visual": "Two tabs fit and the terminal sits above the keybar."
      },
      "phone/dismissed": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/mobile-quick-terminal--phone-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Close returns to the board.",
        "visual_verdict": "pass",
        "visual": "Board controls are clear of the overlay."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile2": "cad6dad7b52d9b335dcbefb5962f4fe77f1ee20da35433610edf2bfa0d324117",
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-keyboard-shortcuts-filter--phone-settings-terminal.png": "c05c5ce94293e9b91d464109d83e973a5a1fd033bd1db14f34395cd5c08d145e",
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-quick-terminal--phone-controls.png": "55779029114e8bcbdd66401becc83bba2dc7a4da935460183c43a84e9b52b4fd",
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-quick-terminal--phone-dismissed.png": "a66c2767d3796217c3779d8a4acbc9b8d0352de61eb38b9149710f598c1a05ca"
    }
  },
  {
    "id": "shell",
    "attempt": 1,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted changes",
    "digest": "17f8627d6db8c3dd3f6907b1d23177f1c12b379fb5a1ce0ce907a04ef77bc503",
    "observed": "The toggle passed. The existing last-row check measured a 37px overflow with Nimbus Mono PS fallback.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop",
      "/home/worker/.cache/kdev-control/runs/qt6407/failed-desktop.png"
    ],
    "verdict": "fail",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop": "68dc0fe940d901ffa2f6c0aa7b61029032cf82dc8efe409adc295a3ad63f7980",
      "/home/worker/.cache/kdev-control/runs/qt6407/failed-desktop.png": "1fe427baf3faec3253c6ecc9aadbf3c83845a76f7e19ae00247d538d50ad7c49"
    }
  },
  {
    "id": "shell",
    "attempt": 2,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted changes",
    "digest": "17f8627d6db8c3dd3f6907b1d23177f1c12b379fb5a1ce0ce907a04ef77bc503",
    "observed": "Isolated comparison measured Dash and Bash but Escape dismissal left the first character missing in the next command. The first font retest was interrupted. The next run passed the layout assertions with Liberation Mono and reproduced the Escape issue.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/shell",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell2",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell3"
    ],
    "verdict": "fail",
    "resolution": "Repeated the fit check using a process-local monospace fallback and tested real shells with different settings.",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/shell": "043a94232722bfb92abb05ec1f2c8b5e1d024ffa6f222b3ec58facdae60f34de",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell2": "1bb49eab4a4bc993a85509b1bde919e7a4f51c3d45774fa116d1418ade42fc03",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell3": "ca41238a01cd4d7931ff27d4aefe6196ec4723fd77d3215f4f6c7ef680f59c07"
    }
  },
  {
    "id": "shell",
    "attempt": 3,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted changes",
    "digest": "17f8627d6db8c3dd3f6907b1d23177f1c12b379fb5a1ce0ce907a04ef77bc503",
    "observed": "The saved chord dismissed and reopened the same Bash PID as pointer launch. Bottom terminal ran Dash, preferred shell and utility agent settings were unchanged. The non-exported PID comparison passed and exited tabs required explicit recovery.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop2",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell4",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell-check.spec.ts",
      "/home/worker/.cache/kdev-control/runs/qt6407/fonts.conf"
    ],
    "verdict": "pass",
    "resolution": "Used the configured toggle to dismiss as requested. Ran the existing desktop fit regression with Liberation Mono as the fallback. No product font or Escape handling changed.",
    "review": {
      "desktop/terminal": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "One chord opens the host terminal directly.",
        "visual_verdict": "pass",
        "visual": "A single selected tab sits above the readable prompt."
      },
      "desktop/dismissed": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same chord returns to the workspace.",
        "visual_verdict": "pass",
        "visual": "The board is unobscured."
      },
      "desktop/reopened": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening needs no tab selection.",
        "visual_verdict": "pass",
        "visual": "The same tab shows both computed markers."
      },
      "desktop/exited": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-exited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery requires an explicit action.",
        "visual_verdict": "pass",
        "visual": "Start new shell sits below the exit status."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop2": "f056fa631b4fb8e067b0ce0a9948740fc4d0384e6de9487a77697987636b4d0f",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell4": "eb6620294fc6f87d5c5855e5e6d225bd951eed384fe7a5500ae0464f31f2d8e3",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell-check.spec.ts": "68549afae4dbd5b2f397e993519393105e5dde02caf4b6d05adcb374b0524772",
      "/home/worker/.cache/kdev-control/runs/qt6407/fonts.conf": "d4205aadfdacb1b2be50de03782b0528cce41a233049fd994f4b86a0002178c9",
      "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-terminal.png": "af10a02e1d7123072337302bba2cbc3e9452c0ce976536d60bca179934b2378f",
      "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-dismissed.png": "9406c596bd4f9ab264172e7d3ebdd217200c627cb77b142d538c6da69beee96d",
      "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-reopened.png": "ce2015b9d2ef7235e6e386f539ed181913de56c3ea7bb0c8e6c38f146980dcef",
      "/home/worker/.cache/kdev-control/runs/qt6407/quick-terminal--desktop-exited.png": "36c89ae19f828453de59af0dd2016766f83f852bd4154db4df895fca17368f84"
    }
  },
  {
    "id": "dispatch",
    "attempt": 2,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "20ec25cf597b923a5533a4398138207b075674e77abaf97d83b9b4096940a057",
    "observed": "91 cases passed in seven Vitest files. Late agent and config responses cannot activate a conversation. Focus returns to the original launcher and a different workspace terminal is not dismissed. Recording owns matching key events.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/red-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/vit-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/types-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/i18n-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/lint-review"
    ],
    "verdict": "pass",
    "resolution": "Three failing regressions passed after routing the switch through resetPendingStarts and checking recorder ownership before capture consumes the chord.",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/red-review": "cc40856a55f083817e31ef884f917b3b5a67eb8f044f14d8558f3e72466301b4",
      "/home/worker/.cache/kdev-control/runs/qt6407/vit-review": "c9bd0bd4ee7b6d346ae6a01caab59c17173d21de1324f896200409c42d053c62",
      "/home/worker/.cache/kdev-control/runs/qt6407/types-review": "6dcee8cb980c56d1dea8b2ca0d229df8ab6c2556622d843a6ff18444ed1ec276",
      "/home/worker/.cache/kdev-control/runs/qt6407/i18n-review": "a290eb7a8bfada44efc470910da74fa5da143d7a9eaa922f95e3991472c36204",
      "/home/worker/.cache/kdev-control/runs/qt6407/lint-review": "f496974662eb0321f89f873eef425a6b663f751735ac8ef16d3d3d095ef15ad6"
    }
  },
  {
    "id": "record",
    "attempt": 2,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "20ec25cf597b923a5533a4398138207b075674e77abaf97d83b9b4096940a057",
    "observed": "The saved chord was recorded again without requests or a dialog. The replacement opened one terminal and dismissed it. Neither the old chord nor the reset chord triggered a lookup, creation or launch.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-interrupted",
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review"
    ],
    "verdict": "pass",
    "resolution": "After an interrupted run, monitored terminal requests during each negative check and exercised the active binding before clearing it.",
    "review": {
      "desktop/unbound": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-unbound.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filtering gives one record button.",
        "visual_verdict": "pass",
        "visual": "The unbound state is legible beside Quick Terminal."
      },
      "desktop/recording": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-recording.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clicking the binding starts recording in place.",
        "visual_verdict": "pass",
        "visual": "The outlined prompt fits the row."
      },
      "desktop/bound": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-bound.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved chord has an adjacent reset control.",
        "visual_verdict": "pass",
        "visual": "The row aligns between Quick Chat and Toggle Bottom Terminal."
      },
      "desktop/reset": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset restores the original action.",
        "visual_verdict": "pass",
        "visual": "Unbound is visible and the reset icon is gone."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-interrupted": "8d5ef95587287e41a596ffdad1538507af84e85edc1c5cd8a8a61b4bc42bd0c5",
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review": "071806054123e9bf74412fb14879423a925e8a4f5bac8566ee418329f0985a20",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-unbound.png": "873184634b151a550bc9a735985b34e71007f26c384f08f74f19fcf91ee77a08",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-recording.png": "f48255e20f3cca252806d86645de25899d0ff152c79feab7ae1c9d7f0e8a0055",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-bound.png": "430f408e93bcdfe09e9075364fdff23d97890f2967f626a3036aa49562b149a9",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-reset.png": "9c66bf38f15dd9cd8bd9e12961ad9e048125b8f09b53159a78c26759fa967c50"
    }
  },
  {
    "id": "phone",
    "attempt": 2,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "20ec25cf597b923a5533a4398138207b075674e77abaf97d83b9b4096940a057",
    "observed": "All three emulated phone cases passed with the updated modal and shortcut listener.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-review"
    ],
    "verdict": "pass",
    "resolution": "Repeated filtering, touch opening and dismissal after the launcher changes.",
    "review": {
      "phone/settings": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-keyboard-shortcuts-filter--phone-settings-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search exposes the single binding.",
        "visual_verdict": "pass",
        "visual": "Recorder clears the floating save bar and fits the width."
      },
      "phone/terminal": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-controls.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch keys remain available below the shell.",
        "visual_verdict": "pass",
        "visual": "Two tabs fit and the terminal sits above the keybar."
      },
      "phone/dismissed": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Close returns to the board.",
        "visual_verdict": "pass",
        "visual": "Board controls are clear of the overlay."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-review": "7ca7e7b70b141c41985b547b3f0200d28bf571cf1b9a4476f7680133a29f7472",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-keyboard-shortcuts-filter--phone-settings-terminal.png": "c05c5ce94293e9b91d464109d83e973a5a1fd033bd1db14f34395cd5c08d145e",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-controls.png": "55779029114e8bcbdd66401becc83bba2dc7a4da935460183c43a84e9b52b4fd",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-dismissed.png": "a66c2767d3796217c3779d8a4acbc9b8d0352de61eb38b9149710f598c1a05ca"
    }
  },
  {
    "id": "shell",
    "attempt": 4,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "20ec25cf597b923a5533a4398138207b075674e77abaf97d83b9b4096940a057",
    "observed": "The updated modal retained the shell PID and explicit exit recovery. Isolated comparison verified a shared Bash PID for pointer and shortcut while the bottom terminal used Dash.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/terminal-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell-check.spec.ts",
      "/home/worker/.cache/kdev-control/runs/qt6407/fonts.conf"
    ],
    "verdict": "pass",
    "resolution": "Rechecked the focused toggle and chat switch against the rebuilt app with Liberation Mono fallback.",
    "review": {
      "desktop/terminal": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "One chord opens the host terminal directly.",
        "visual_verdict": "pass",
        "visual": "A single selected tab sits above the readable prompt."
      },
      "desktop/dismissed": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same chord returns to the workspace.",
        "visual_verdict": "pass",
        "visual": "The board is unobscured."
      },
      "desktop/reopened": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening needs no tab selection.",
        "visual_verdict": "pass",
        "visual": "The same tab shows both computed markers."
      },
      "desktop/exited": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-exited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery requires an explicit action.",
        "visual_verdict": "pass",
        "visual": "Start new shell sits below the exit status."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review": "071806054123e9bf74412fb14879423a925e8a4f5bac8566ee418329f0985a20",
      "/home/worker/.cache/kdev-control/runs/qt6407/terminal-review": "2d057887aab4550e3113fc258077ce90d47b251dcc6d1ee4d75132f1bce938d0",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell-check.spec.ts": "68549afae4dbd5b2f397e993519393105e5dde02caf4b6d05adcb374b0524772",
      "/home/worker/.cache/kdev-control/runs/qt6407/fonts.conf": "d4205aadfdacb1b2be50de03782b0528cce41a233049fd994f4b86a0002178c9",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-terminal.png": "af10a02e1d7123072337302bba2cbc3e9452c0ce976536d60bca179934b2378f",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-dismissed.png": "9406c596bd4f9ab264172e7d3ebdd217200c627cb77b142d538c6da69beee96d",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-reopened.png": "ce2015b9d2ef7235e6e386f539ed181913de56c3ea7bb0c8e6c38f146980dcef",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-exited.png": "36c89ae19f828453de59af0dd2016766f83f852bd4154db4df895fca17368f84"
    }
  },
  {
    "id": "dispatch",
    "attempt": 3,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "6dada12c0a4e2d5713aabaf0bd458a6681a5631eea7ecc4c48346623ed2601e0",
    "observed": "91 cases passed in seven Vitest files. Late agent and config responses cannot activate a conversation. Focus returns to the original launcher and a different workspace terminal is not dismissed. Recording owns matching key events.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/red-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/vit-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/types-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/i18n-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/lint-review"
    ],
    "verdict": "pass",
    "resolution": "Three failing regressions passed after routing the switch through resetPendingStarts and checking recorder ownership before capture consumes the chord.",
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/red-review": "cc40856a55f083817e31ef884f917b3b5a67eb8f044f14d8558f3e72466301b4",
      "/home/worker/.cache/kdev-control/runs/qt6407/vit-review": "772251e7617832ad3ffcc543befefc3c4465838881f17dde77271bf8edbf4240",
      "/home/worker/.cache/kdev-control/runs/qt6407/types-review": "6dcee8cb980c56d1dea8b2ca0d229df8ab6c2556622d843a6ff18444ed1ec276",
      "/home/worker/.cache/kdev-control/runs/qt6407/i18n-review": "a290eb7a8bfada44efc470910da74fa5da143d7a9eaa922f95e3991472c36204",
      "/home/worker/.cache/kdev-control/runs/qt6407/lint-review": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  },
  {
    "id": "record",
    "attempt": 3,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "6dada12c0a4e2d5713aabaf0bd458a6681a5631eea7ecc4c48346623ed2601e0",
    "observed": "The saved chord was recorded again without requests or a dialog. The replacement opened one terminal and dismissed it. Neither the old chord nor the reset chord triggered a lookup, creation or launch.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-interrupted",
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review"
    ],
    "verdict": "pass",
    "resolution": "After an interrupted run, monitored terminal requests during each negative check and exercised the active binding before clearing it.",
    "review": {
      "desktop/unbound": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-unbound.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filtering gives one record button.",
        "visual_verdict": "pass",
        "visual": "The unbound state is legible beside Quick Terminal."
      },
      "desktop/recording": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-recording.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clicking the binding starts recording in place.",
        "visual_verdict": "pass",
        "visual": "The outlined prompt fits the row."
      },
      "desktop/bound": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-bound.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved chord has an adjacent reset control.",
        "visual_verdict": "pass",
        "visual": "The row aligns between Quick Chat and Toggle Bottom Terminal."
      },
      "desktop/reset": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset restores the original action.",
        "visual_verdict": "pass",
        "visual": "Unbound is visible and the reset icon is gone."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-interrupted": "8d5ef95587287e41a596ffdad1538507af84e85edc1c5cd8a8a61b4bc42bd0c5",
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review": "071806054123e9bf74412fb14879423a925e8a4f5bac8566ee418329f0985a20",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-unbound.png": "873184634b151a550bc9a735985b34e71007f26c384f08f74f19fcf91ee77a08",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-recording.png": "f48255e20f3cca252806d86645de25899d0ff152c79feab7ae1c9d7f0e8a0055",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-bound.png": "430f408e93bcdfe09e9075364fdff23d97890f2967f626a3036aa49562b149a9",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/keyboard-shortcuts--desktop-reset.png": "9c66bf38f15dd9cd8bd9e12961ad9e048125b8f09b53159a78c26759fa967c50"
    }
  },
  {
    "id": "phone",
    "attempt": 3,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "6dada12c0a4e2d5713aabaf0bd458a6681a5631eea7ecc4c48346623ed2601e0",
    "observed": "All three emulated phone cases passed with the updated modal and shortcut listener.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-review"
    ],
    "verdict": "pass",
    "resolution": "Repeated filtering, touch opening and dismissal after the launcher changes.",
    "review": {
      "phone/settings": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-keyboard-shortcuts-filter--phone-settings-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search exposes the single binding.",
        "visual_verdict": "pass",
        "visual": "Recorder clears the floating save bar and fits the width."
      },
      "phone/terminal": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-controls.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch keys remain available below the shell.",
        "visual_verdict": "pass",
        "visual": "Two tabs fit and the terminal sits above the keybar."
      },
      "phone/dismissed": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Close returns to the board.",
        "visual_verdict": "pass",
        "visual": "Board controls are clear of the overlay."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/mobile-review": "7ca7e7b70b141c41985b547b3f0200d28bf571cf1b9a4476f7680133a29f7472",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-keyboard-shortcuts-filter--phone-settings-terminal.png": "c05c5ce94293e9b91d464109d83e973a5a1fd033bd1db14f34395cd5c08d145e",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-controls.png": "55779029114e8bcbdd66401becc83bba2dc7a4da935460183c43a84e9b52b4fd",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/mobile-quick-terminal--phone-dismissed.png": "a66c2767d3796217c3779d8a4acbc9b8d0352de61eb38b9149710f598c1a05ca"
    }
  },
  {
    "id": "shell",
    "attempt": 5,
    "revision": "ff0fa7db6728088a4bea0df6bd8cc77219d12ffc + uncommitted review corrections",
    "digest": "6dada12c0a4e2d5713aabaf0bd458a6681a5631eea7ecc4c48346623ed2601e0",
    "observed": "The updated modal retained the shell PID and explicit exit recovery. Isolated comparison verified a shared Bash PID for pointer and shortcut while the bottom terminal used Dash.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/terminal-review",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell-check.spec.ts",
      "/home/worker/.cache/kdev-control/runs/qt6407/fonts.conf"
    ],
    "verdict": "pass",
    "resolution": "Rechecked the focused toggle and chat switch against the rebuilt app with Liberation Mono fallback.",
    "review": {
      "desktop/terminal": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-terminal.png",
        "simplicity_verdict": "pass",
        "simplicity": "One chord opens the host terminal directly.",
        "visual_verdict": "pass",
        "visual": "A single selected tab sits above the readable prompt."
      },
      "desktop/dismissed": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same chord returns to the workspace.",
        "visual_verdict": "pass",
        "visual": "The board is unobscured."
      },
      "desktop/reopened": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening needs no tab selection.",
        "visual_verdict": "pass",
        "visual": "The same tab shows both computed markers."
      },
      "desktop/exited": {
        "capture": "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-exited.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery requires an explicit action.",
        "visual_verdict": "pass",
        "visual": "Start new shell sits below the exit status."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/qt6407/desktop-review": "071806054123e9bf74412fb14879423a925e8a4f5bac8566ee418329f0985a20",
      "/home/worker/.cache/kdev-control/runs/qt6407/terminal-review": "2d057887aab4550e3113fc258077ce90d47b251dcc6d1ee4d75132f1bce938d0",
      "/home/worker/.cache/kdev-control/runs/qt6407/shell-check.spec.ts": "68549afae4dbd5b2f397e993519393105e5dde02caf4b6d05adcb374b0524772",
      "/home/worker/.cache/kdev-control/runs/qt6407/fonts.conf": "d4205aadfdacb1b2be50de03782b0528cce41a233049fd994f4b86a0002178c9",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-terminal.png": "af10a02e1d7123072337302bba2cbc3e9452c0ce976536d60bca179934b2378f",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-dismissed.png": "9406c596bd4f9ab264172e7d3ebdd217200c627cb77b142d538c6da69beee96d",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-reopened.png": "ce2015b9d2ef7235e6e386f539ed181913de56c3ea7bb0c8e6c38f146980dcef",
      "/home/worker/.cache/kdev-control/runs/qt6407/review/quick-terminal--desktop-exited.png": "36c89ae19f828453de59af0dd2016766f83f852bd4154db4df895fca17368f84"
    }
  }
]
```
