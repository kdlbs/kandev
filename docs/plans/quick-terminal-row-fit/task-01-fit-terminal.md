---
id: "01-fit-terminal"
specification_version: 1
title: "Fit the last Quick Terminal row"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-QUICK-TERMINAL-001
acceptance_criteria:
  - AC-UI-QUICK-TERMINAL-001.13
  - AC-UI-QUICK-TERMINAL-001.19
  - AC-UI-QUICK-TERMINAL-001.23
system_design:
  - ../../specs/ui/system-design/quick-terminal-render-lifecycle.md
  - ../../specs/ui/system-design/quick-terminal-recovery.md
---

# Fit the last Quick Terminal row

## Summary

Make the selected terminal report its usable dimensions to xterm, including
when the phone keyboard changes the dialog height. Prove the final row is
readable in the running shell.

## In scope

1. Extend the existing browser flows below. Reproduce the clipped row after
   desktop resize and the duplicate phone keyboard gap before editing the tab.
2. In `QuickTerminalTabView`, replace the padded host's `h-full` with
   `box-content`, keeping its flexible height, inset and overflow clipping.
   Apply `bottomOffset` only when `isMobile && !keyboardOpen`. Use the same
   visual viewport hook as the modal. Keep existing session identity and
   resize observation.

## Out of scope

No changes to shared PTY mounting, transport, scroll position, keyboard
shortcuts, global styles, dialog positioning, other terminals or user copy.

## Acceptance

- The rendered last row fits inside the padded host before and after a
  desktop resize and across the existing 767 and 768 pixel width checks.
- On the phone, output ends above the shortcut bar. The bar meets the
  dialog's safe bottom with the keyboard open and after dismissal.
- Input, focus, tab reuse and recovery still work in the existing flows.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview). UI-01 and UI-02 cover
AC-UI-QUICK-TERMINAL-001.23. The keyboard state also exercises .13.

```text
UI-01 Desktop             UI-02 Phone
| > input           |     | > input           |
| LAST_ROW          |     | LAST_ROW          |
+-------------------+     | Esc Up Down Tab   |
                          +---- keyboard -----+
```

Only the output scrolls vertically. Shortcut positions are illustrative.
The complete row and clearance above the keyboard are required.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/pnpm-lock.yaml",
    "apps/web/components/quick-chat/quick-terminal-tab-view.tsx",
    "apps/web/components/quick-chat/quick-chat-modal.tsx",
    "apps/web/components/settings/pty-terminal-view.tsx",
    "apps/web/components/task/mobile/mobile-terminal-keybar.tsx",
    "apps/web/hooks/use-visual-viewport-offset.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/animations.ts",
    "apps/web/e2e/tests/terminal/terminal-test-helpers.ts",
    "apps/web/e2e/tests/terminal/quick-terminal.spec.ts",
    "apps/web/e2e/tests/terminal/mobile-quick-terminal.spec.ts",
    "apps/web/e2e/tests/terminal/mobile-quick-terminal-recovery.spec.ts",
    "apps/web/e2e/tests/terminal/quick-terminal-recovery-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "last-row",
      "owner": "01-fit-terminal",
      "ac": ["AC-UI-QUICK-TERMINAL-001.23"],
      "setup": "Launch Quick Terminal from the desktop sidebar and wait for the real prompt and fonts.",
      "action": "Fill the screen, resize to 1280 by 900, cross 767 and 768 pixels and return to desktop.",
      "expected": "The last row stays inside the content area and the original shell still accepts input.",
      "check": "Extend the Chromium independent terminals test with the row bounds check and inspect UI-01 captures.",
      "surfaces": ["desktop/open", "desktop/resized", "phone/fine-pointer", "desktop/restored"]
    },
    {
      "id": "keyboard-fit",
      "owner": "01-fit-terminal",
      "ac": ["AC-UI-QUICK-TERMINAL-001.13", "AC-UI-QUICK-TERMINAL-001.23"],
      "setup": "Open a running terminal through the phone app menu in mobile-chrome.",
      "action": "Reduce visualViewport.height by 300 pixels, tap Tab and restore the viewport.",
      "expected": "The grid clears the inline bar, the bar tracks the visible dialog bottom and terminal focus survives.",
      "check": "Extend the phone shortcut test with row and bar geometry, then inspect UI-02 captures.",
      "surfaces": ["phone/open", "phone/keyboard", "phone/restored"]
    },
    {
      "id": "keyboard-recovery",
      "owner": "01-fit-terminal",
      "ac": ["AC-UI-QUICK-TERMINAL-001.19"],
      "setup": "Exit the active phone shell.",
      "action": "Simulate the keyboard, activate Start new shell, dismiss the keyboard and execute a command.",
      "expected": "The recovery action stays inside the visible dialog and restores a usable shell.",
      "check": "Run the existing mobile-chrome shell recovery test and inspect the action during simulated occlusion.",
      "surfaces": ["phone/recovery"]
    }
  ]
}
```

## Verification

Extend `creates, detaches, reuses, switches, and closes independent terminals`
and `shortcuts interrupt the selected shell and retain keyboard focus`.
Scope a shared assertion to the active `quick-terminal-terminal`. Wait for
fonts, finite animations and the resized grid. Compare the last rendered
row's bottom with the host bottom minus its computed bottom padding, allowing
one CSS pixel for rounding. A buffer match alone misses the primary failure.
Use the [shell marker](plan.md#evidence-and-scope) or equivalent output,
release the waiting command with Enter, and keep the original shell usable.
On the phone, check the bar against the visible dialog's inner bottom in
both directions and preserve the document overflow and focus assertions.

Run the two affected specs on unchanged production first. Retain the failing
measurements, then rebuild and run the complete block from the repository root.
Use Bash for the isolated fixture to avoid interactive shell setup prompts.
Collect private screenshots for the declared states, including the keyboard
while recovery is visible, through Playwright test output. Inspect each for
readability, unnecessary gaps and reachable actions using the
[UI review guide](../../../.agents/skills/qa/references/ui-review.md).
Record simplicity and visual quality separately. The phone keyboard is simulated.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/quick-chat/quick-terminal-tab-view.tsx e2e/tests/terminal/terminal-test-helpers.ts e2e/tests/terminal/quick-terminal.spec.ts e2e/tests/terminal/mobile-quick-terminal.spec.ts)
(cd apps/web && pnpm run typecheck)
SHELL=/bin/bash scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/terminal/quick-terminal.spec.ts -- --retries=0
SHELL=/bin/bash scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome e2e/tests/terminal/mobile-quick-terminal.spec.ts e2e/tests/terminal/mobile-quick-terminal-recovery.spec.ts -- --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

Keep desktop evidence before the phone run. After recording current results
and synchronizing the manifest, run
`python3 scripts/plan.py handoff docs/plans/quick-terminal-row-fit --phase implement --base origin/main --check-format --summary`.

## Files likely touched

- `apps/web/components/quick-chat/quick-terminal-tab-view.tsx`
- `apps/web/e2e/tests/terminal/terminal-test-helpers.ts`
- `apps/web/e2e/tests/terminal/quick-terminal.spec.ts`
- `apps/web/e2e/tests/terminal/mobile-quick-terminal.spec.ts`

## Dependencies

None.

## Risks

The initial font can leave extra space until the next fit. Require a real
height change after fonts load. Check both edges of the phone bar because
the current one-row collapse still leaves it above the keyboard.

## Parallelism

`sequential`

## Inputs

Use the [Quick Terminal requirements](../../specs/ui/requirements/quick-terminal.md),
[rendering design](../../specs/ui/system-design/quick-terminal-render-lifecycle.md)
and [recovery design](../../specs/ui/system-design/quick-terminal-recovery.md).
The shared PTY view already fits on mount and resize.

## Results

Before the fix, the last row exceeded the usable space by 14 px on desktop
and 3.59 px on the phone. Testing the phone bar separately exposed a 299 px
gap. After the correction both desktop tests and all three phone tests passed
without retries. The captures use a local Bash shell and a simulated keyboard.
The focused lint and type checks passed.

```json
[
  {
    "id": "last-row",
    "attempt": 1,
    "revision": "0eb7561064 with working changes",
    "digest": "4eb30bec3bf8e9dfff009bb5cce2b95672466b7161dbd9413efefac97a9a8c9d",
    "observed": "LAST_ROW stayed inside the grid across resize. The original shell variable survived both breakpoint changes.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.cFpjhoG3.log",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.ffrizABb.log",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.AaXnnD4Q.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.cFpjhoG3.log": "8ad79b97a0bf4a8e89cb7a4803ad6dadec5145295b9f42d04037cacac9cb4dfa",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.ffrizABb.log": "292e24f9d33ec4eee6596e75f24d92e988dcadf160959d8fb1d4e33638ae85b5",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.AaXnnD4Q.log": "f75ff3a2f062745a5537f890c7302397978d9c8055dfddf3caf65c1aa958ed72",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/desktop-open.png": "95b0c904ed1b92a2e3656fd8ecd91357debbc5de54bf967b34dfc3e98dae9c0e",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/desktop-resized.png": "311e6e230958e4abfae9c797eda8dd4a1d1ef22964b05275446aaa8cae4b18b0",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-fine-pointer.png": "304bb1d539b3ca3a43d2fee53188f1f0c32964b313de30202a33f912c7ec05eb",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/desktop-restored.png": "5a9166158a64972120430aedacf727e9f1103636b8f3e4ff280e19261017086e"
    },
    "verdict": "pass",
    "review": {
      "desktop/open": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/desktop-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sidebar launches directly into the shell.",
        "visual_verdict": "pass",
        "visual": "At 1280 × 720 the final line and cursor are fully legible."
      },
      "desktop/resized": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/desktop-resized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The shell refits without scrolling or reopening.",
        "visual_verdict": "pass",
        "visual": "At 1280 × 900 the final line clears the panel by 20 px."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-fine-pointer.png",
        "simplicity_verdict": "pass",
        "simplicity": "Narrowing the window reveals shortcuts in the same tab.",
        "visual_verdict": "pass",
        "visual": "At 767 × 720 the final line clears the bar by 10 px."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Widening removes the bar without resetting the shell.",
        "visual_verdict": "pass",
        "visual": "The cursor stays in view at the original 1280 × 720."
      }
    }
  },
  {
    "id": "keyboard-fit",
    "attempt": 1,
    "revision": "0eb7561064 with working changes",
    "digest": "4eb30bec3bf8e9dfff009bb5cce2b95672466b7161dbd9413efefac97a9a8c9d",
    "observed": "The simulated keyboard left 22 rows and a 1 px border below the shortcuts. Tab retained focus and dismissal restored the full panel.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.SXs30SSe.log",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.gp9Nw5Vs.log",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.XoLgwXCU.log",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.82OD5yQ4.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.SXs30SSe.log": "153be8639fcba96e27b8702c02d9dc107c8094757fa0955620a7f5a0d73fe160",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.gp9Nw5Vs.log": "b882c6eb0f46c94f3ddcc77a3a1aa687d4fc5c31131de25ed5a5842dc2d8e0ec",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.XoLgwXCU.log": "a51f2716047a3e20a6feedd45373be69f619c25485257cdd8ef05b4688d340ab",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.82OD5yQ4.log": "23ad0c74915034a15fd332ccda0b475e98869a2b77a0007bb4b7cc1f8370f184",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-open.png": "cad56f2d8ac55bcfeb621e82d61e6a3796dab37ff10f0308cdb2fa3c6c2c0875",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-keyboard.png": "e3dd9334d32448a5508c0fc17038654801ebffa4351450b6816c6c7269880ca9",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-restored.png": "97e71bfabcd6e1b5a48fe19bbec8a4e87941820e0a716e2edc4e24d72b0e1085"
    },
    "verdict": "pass",
    "review": {
      "phone/open": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The app menu opens the shell with shortcuts ready.",
        "visual_verdict": "pass",
        "visual": "The full status line appears above the bar at 393 × 727."
      },
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tab keeps focus in the terminal.",
        "visual_verdict": "pass",
        "visual": "At 393 × 427 the status stays readable and shortcuts end at y=426."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Dismissing the keyboard returns the space to output.",
        "visual_verdict": "pass",
        "visual": "The bar follows the lower border at 393 × 727 with no extra gap."
      }
    }
  },
  {
    "id": "keyboard-recovery",
    "attempt": 1,
    "revision": "0eb7561064 with working changes",
    "digest": "4eb30bec3bf8e9dfff009bb5cce2b95672466b7161dbd9413efefac97a9a8c9d",
    "observed": "The visible restart button recovered the exited tab. A new shell executed a command after keyboard dismissal.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.XoLgwXCU.log",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.82OD5yQ4.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.XoLgwXCU.log": "a51f2716047a3e20a6feedd45373be69f619c25485257cdd8ef05b4688d340ab",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/kandev-run.e2e.82OD5yQ4.log": "23ad0c74915034a15fd332ccda0b475e98869a2b77a0007bb4b7cc1f8370f184",
      "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-recovery.png": "f6961ca29bece3f66d673a1c375a423428b9b2162f9990a019d9655b222f6f25"
    },
    "verdict": "pass",
    "review": {
      "phone/recovery": {
        "capture": "~/.cache/kdev-control/runs/quick-terminal-6d7e/screens/phone-recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap starts a working shell.",
        "visual_verdict": "pass",
        "visual": "The full restart button ends at y=118 within the visible 393 × 427 area."
      }
    }
  }
]
```
