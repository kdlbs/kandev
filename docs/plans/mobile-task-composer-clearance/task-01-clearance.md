---
id: "01-clearance"
specification_version: 1
title: "Apply the phone keyboard inset to managed task Chat"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PHONE-COMPOSER-001
acceptance_criteria:
  - AC-UI-PHONE-COMPOSER-001.8
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
---

# Task 01: Apply the phone keyboard inset to managed task Chat

## Summary

Move the task Chat composer into the visible area when an overlay keyboard
opens. Reuse the viewport measurement and preserve the draft and focus.

## In scope

- Managed phone task Chat with an open, panned, or dismissed keyboard.
- A browser regression that measures containment and taps Send.

## Out of scope

- Quick Chat, other task view layout changes, and composer redesign.

## Acceptance

- When the visible area can fit the composer, the editor and Send fit inside
  it. Send receives a tap at its center.
- The editor stays mounted with its draft and focus while clearance updates.
  Dismissing an overlay keyboard restores the normal bottom inset.

## ASCII UI preview

UI-01 shows task Chat while the on-screen keyboard is open. The transcript
scrolls inside Chat. See [the plan](plan.md) for UI-02 and scope.

```text
Phone task Chat
[Task title                       Views]
[           Transcript scrolls          ]
[                Draft                  ]
[Attach  Model             More    Send]
[          On-screen keyboard           ]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/hooks/use-visual-viewport-offset.ts",
    "apps/web/e2e/tests/chat/mobile-prompt-mention-composer.spec.ts",
    "apps/web/e2e/helpers/composer-visual-viewport.ts",
    "apps/web/e2e/tests/cli-mode/mobile-passthrough-composer.spec.ts",
    "apps/web/e2e/tests/canvas/mobile-plugin-canvas.spec.ts",
    "apps/web/e2e/tests/chat/chat-input-font-size.spec.ts"
  ],
  "scenarios": [
    {
      "id": "task-chat-composer-viewport",
      "ac": ["AC-UI-PHONE-COMPOSER-001.8"],
      "owner": "01-clearance",
      "setup": "Open a managed task at the configured phone viewport and enter a short unsent draft.",
      "action": "Reduce and pan the visual viewport with the layout viewport unchanged. Dismiss and reopen the simulated keyboard, then tap Send.",
      "expected": "The editor and Send fit above the keyboard. The same input retains its draft and focus during geometry updates. Dismissal restores the normal inset. A single tap records one message.",
      "check": "Run the new geometry case in mobile-prompt-mention-composer.spec.ts. Record bounds and phone captures with the keyboard open and dismissed. Check the message through the seeded task session.",
      "surfaces": ["phone/overlay-keyboard", "phone/panned-keyboard", "phone/keyboard-dismissed"]
    }
  ]
}
```

## Verification

The main risk is a test that resizes the page itself and passes without
exercising keyboard overlap. Keep the layout height constant during the new
test. Measure the visual viewport and the visible composer bounds after each
change. Assert Send's center hit before the tap. Retain the existing resized
layout test for browsers that shrink the layout viewport.

Run from the repository root. In a fresh worktree, install the locked workspace
dependencies first. Capture the phone states from the new case and the desktop
dock panel in the existing composer test.

```bash
systemd-run --user --wait --pipe --collect -p MemoryMax=8G --working-directory="$PWD/apps" --setenv=PATH="$PATH" pnpm install --frozen-lockfile
systemd-run --user --wait --pipe --collect -p MemoryMax=8G --working-directory="$PWD" --setenv=PATH="$PATH" --setenv=GOMAXPROCS=1 --setenv=GOFLAGS=-p=1 pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-prompt-mention-composer.spec.ts tests/cli-mode/mobile-passthrough-composer.spec.ts tests/canvas/mobile-plugin-canvas.spec.ts
systemd-run --user --wait --pipe --collect -p MemoryMax=8G --working-directory="$PWD" --setenv=PATH="$PATH" --setenv=GOMAXPROCS=1 --setenv=GOFLAGS=-p=1 pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/chat-input-font-size.spec.ts
```

## Files likely touched

- `apps/web/components/task/mobile/session-mobile-layout.tsx`
- `apps/web/e2e/tests/chat/mobile-prompt-mention-composer.spec.ts`
- `apps/web/e2e/helpers/composer-visual-viewport.ts`

## Dependencies

None.

## Risks

Avoid double clearance when a browser resizes both viewports. Preserve the
passthrough path and the safe-area inset when the keyboard is closed.

## Parallelism

Sequential.

## Inputs

Use the linked phone composer requirements and system design. Reuse the
existing viewport helper and Playwright task fixture.

## Results

The new Pixel 5 Chromium case failed before the repair and passed after it.
Across the focused runs, all 15 phone cases and the desktop composer case
passed. The desktop captures show the draft and controls inside the dock at
1440px and 900px. The two targeted Vitest files passed all 42 tests. Type
checking, focused Oxlint, and Prettier passed.

The local Go compiler failed while building an auxiliary delivery fixture.
The focused runs used a fresh web build and the isolated real backend, with
a temporary Playwright config that omitted the global fixture setup. Keyboard
geometry was simulated through Chromium's visual viewport.

```json
[
  {
    "id": "task-chat-composer-viewport",
    "attempt": 1,
    "revision": "b6c93146a with the new regression and pre-fix app",
    "digest": "b362ee0c3ce4213f9e66c08471f4d9287acce5100dd067ea48d115a0e4ac2909",
    "observed": "At 393px wide, opening the overlay left the composer 283px below the visible bottom. Send was outside the visible viewport.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/red.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/red-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/red.log": "3287aad6d5c442b23e4d70678d4e1b250de311a93bb7191b3fca669ecfa6c347",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/red-phone.png": "d5bb2f2c6b204dccd4a4173a7227acd24eb4d34f6b513960a27a4d9dc3733f5d"
    },
    "verdict": "fail"
  },
  {
    "id": "task-chat-composer-viewport",
    "attempt": 2,
    "revision": "b6c93146a with the verified working-tree changes",
    "digest": "941baca401d7d7c21b0190577e7baa31c4ab4831f6ee8f0442e83ceefad81213",
    "observed": "All four viewport states passed. The composer retained its 17px inset, draft, and focus. One tap persisted one user message.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/web-build.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/canvas-retry.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/desktop.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/unit.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/oxlint.log",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/desktop-assets/chat-input-font-size--composer-1440px.png",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/desktop-assets/chat-input-font-size--composer-900px.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/web-build.log": "d76d30747de0e476c3a73f80577f2e22bb59897ac8dc6e4a419695994a55cf3a",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone.log": "f72e6cff6103b91fe500c510278e05e7d91bfade869eda7c0a36cd244d898df0",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final.log": "dc18a99d0a0a4ecf8592e6a6cf9437f0211993064fd4afb45dd0716ae7c6c615",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/canvas-retry.log": "8927e82303bed18930a16c7a4b72958cfb65331b8518bb3a42fd4b2accc06c39",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/desktop.log": "76568ccebee985273b0be4d58d64a8fa95f347e1ff598de37cd8a0b7a7bed098",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/unit.log": "b736bbb2a6390ceb31ee47d116dfa9048cc5795e416c51ebf976ceb92bee0aa3",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/oxlint.log": "c59df43ee9028bbcfd73badfe02f688c47807d209ab95c3209ceac0ddcbf4330",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/desktop-assets/chat-input-font-size--composer-1440px.png": "cbd4f7e8495944eef5f6cf60005aec3b217b466456fa99cb214eed263ce4b662",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/desktop-assets/chat-input-font-size--composer-900px.png": "76105ee01a779f99a77727aad584326eb16a1e8bf96112e009ff376036117899",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final-assets/mobile-prompt-mention-composer--overlay-keyboard.png": "e346e37d9db536ddcedebc6ff0e559a66cbe8d5c1402b8dba21bffcb8a81aa9e",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final-assets/mobile-prompt-mention-composer--panned-keyboard.png": "bfd9e489de78759e2ddb5c5e63cef709d8131f770608213df3ee93f3ec569a2b",
      "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final-assets/mobile-prompt-mention-composer--keyboard-dismissed.png": "bd314b82845bf4004a7733aed9dbe316906aedb1834445ba00c7bd855f858335"
    },
    "verdict": "pass",
    "resolution": "Applied the existing bottom occlusion measurement to managed task Chat. Retried two adjacent cases after a renderer crash and a test-server connection failure. Both passed in fresh workers.",
    "review": {
      "phone/overlay-keyboard": {
        "capture": "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final-assets/mobile-prompt-mention-composer--overlay-keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "Send stays next to the draft while typing.",
        "visual_verdict": "pass",
        "visual": "The draft and full action row fit above the simulated keyboard."
      },
      "phone/panned-keyboard": {
        "capture": "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final-assets/mobile-prompt-mention-composer--panned-keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same draft and Send stay reachable as the visible area moves.",
        "visual_verdict": "pass",
        "visual": "The action row follows the visible bottom edge with its normal inset."
      },
      "phone/keyboard-dismissed": {
        "capture": "~/.cache/kdev-control/runs/mobile-task-composer-clearance.RokAxL/phone-composer-final-assets/mobile-prompt-mention-composer--keyboard-dismissed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The draft stays ready to edit or send after dismissal.",
        "visual_verdict": "pass",
        "visual": "The composer returns to the bottom of Chat and the transcript has more room."
      }
    }
  }
]
```
