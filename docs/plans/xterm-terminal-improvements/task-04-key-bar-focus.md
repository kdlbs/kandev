---
id: "04-key-bar-focus"
title: "Focus the visible phone terminal"
status: done
specification_version: 1
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-CLI-MOBILE-PASSTHROUGH-NAV-001
acceptance_criteria:
  - AC-CLI-MOBILE-PASSTHROUGH-NAV-001.12
system_design:
  - ../../specs/cli/system-design/mobile-passthrough-navigation.md
---

# Task 04: Focus the visible phone terminal

## Summary

Key-bar taps focus the terminal on screen, not the first one in the document.

## In scope

- A focus registration in `mobile-active-terminal.ts`, set by the visible `TerminalSlot`.
- Removal of the document-wide lookup in `refocus-xterm.ts`.

## Out of scope

- Key order, layout, and key bytes.

## Acceptance

- With several terminals, only the visible one gets focus, also during a reconnect.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/terminal/mobile-active-terminal.ts",
    "apps/web/lib/terminal/mobile-active-terminal.test.ts",
    "apps/web/lib/terminal/refocus-xterm.ts",
    "apps/web/lib/terminal/refocus-xterm.test.ts",
    "apps/web/components/task/mobile/mobile-terminal-pane.tsx",
    "apps/web/components/task/mobile/mobile-terminal-pane.test.tsx",
    "apps/web/components/task/mobile/mobile-terminal-keybar.tsx",
    "apps/web/components/task/mobile/mobile-terminal-keybar.test.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx"
  ],
  "scenarios": [
    {
      "id": "visible-terminal-focus",
      "ac": ["AC-CLI-MOBILE-PASSTHROUGH-NAV-001.12"],
      "setup": "Two mounted terminals. The hidden one comes first in the document.",
      "action": "Tap a key with an open socket and while the visible terminal's sender is unavailable during reconnect, then switch terminals and tap again.",
      "expected": "Focus is in the visible terminal each time. A late cleanup does not remove the new registration.",
      "check": "Run mobile-active-terminal.test.ts, mobile-terminal-keybar.test.tsx, and mobile-terminal-pane.test.tsx.",
      "surfaces": [],
      "owner": "04-key-bar-focus"
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run lib/terminal/mobile-active-terminal.test.ts components/task/mobile/mobile-terminal-keybar.test.tsx components/task/mobile/mobile-terminal-pane.test.tsx components/task/mobile/session-mobile-layout.test.tsx)
```

## Files likely touched

The files listed under `inputs`.

## Dependencies

None.

## Risks

- iOS opens its keyboard only when focus moves inside the tap. Keep the call synchronous.

## Parallelism

`sequential`

## Inputs

- [Mobile passthrough navigation requirements](../../specs/cli/requirements/mobile-passthrough-navigation.md) and [design](../../specs/cli/system-design/mobile-passthrough-navigation.md).
- `mobile-terminal-pane.tsx`: `TerminalSlot`, which registers the sender only while the socket is open.
- `session-mobile-layout.tsx`: the only key bar that uses the default focus.

## Results

```json
[
  {
    "id": "visible-terminal-focus",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "3a7daf6f0d2bac050d2dde282e281a0d7a587b816c548617abfe875bac0d1406",
    "observed": "Unit checks cover hidden-first and late cleanup cases; the emulated Pixel 5 run passed the mobile visible-terminal focus journey.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-mobile.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "708f9417c43dfe0e5ab548c328225f0f46233b2fea2d9539583654fe621bee05",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-mobile.log": "82664f4f9e65c3860c3a382ac0db5312fa170ebf3c5285827495417bca81e1dc"
    },
    "verdict": "pass"
  },
  {
    "id": "visible-terminal-focus",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "3a7daf6f0d2bac050d2dde282e281a0d7a587b816c548617abfe875bac0d1406",
    "observed": "Hidden-first and late cleanup cases pass; emulated Pixel 5 Chromium confirms input remains on the visible selected terminal.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-mobile.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "d33095cd0827e0ac9a03ff472e29630773b9ad8d6608428b7ff36bcaa9ec83a0",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-mobile.log": "5b3b9414582acfb62b1286f49e35e63f10964932c7bb2d07714466c6ca9b852d"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current origin/main and reran the applicable focused tests and browser or Go checks."
  },
  {
    "id": "visible-terminal-focus",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "53ecc44102065466473229497c005469c61089a0772c659c9db0976012a30572",
    "observed": "The phone key bar focuses the visible terminal.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/e2e-mobile.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/vitest.log": "09ad12cc36807373f60d792daf85044952e651b41e2759b2d3a0266f28453412",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/e2e-mobile.log": "8a802dbac0d01ea21d5c643b425b7206478cc73d529ab3ea7813a14488e67e21"
    },
    "verdict": "pass",
    "resolution": "Quality review fixed the faults it found and repeated the affected checks."
  },
  {
    "id": "visible-terminal-focus",
    "attempt": 4,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "55ca4bf54965816065fbdf0338282ce3b3c08ff25f8f4543e81c4ac554fd81f8",
    "observed": "The focused key-bar tests passed and the mobile Chromium journey confirmed input focuses the visible selected terminal after a hidden terminal was mounted first.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-mobile-full.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/phone-terminal.png",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log": "f3ffcd269785d401cb94e76a6aed8b5ebbc67101ce9e819b6ca8d76832e44ae1",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-mobile-full.log": "cc7a32aa4097f6b5c9cb2bb2218f52beb376dd84f62e50e4d6abf5e085f6684b",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/phone-terminal.png": "c0ec23fd3d490e133b6d65314f244e2e61de6fbad55e45bccec0f89e61f614c2",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log": "8696b0212e558e372158d6481340896ff50fda14addb53096342af5ebe9699e3",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the attempt after the 2027-01-02 specification correction; implementation code stayed at the independently rechecked 509556a668 candidate."
  },
  {
    "id": "visible-terminal-focus",
    "attempt": 5,
    "revision": "6218f515da3aaa75f479971280428e10b272123c",
    "digest": "a018a4deccd54b0b021e8dc922a89a447f369c6fe935446bd8c10ef2d63778a0",
    "observed": "The focused mobile terminal suite passed 4 files and 66 tests. It opened the dedicated socket, closed it, verified the active sender cleared and keybar input used shell fallback while focus stayed in xterm, then reopened on a replacement socket and verified direct routing. Web typecheck passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-review-fix-20270102-03/mobile-terminal-focused.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-review-fix-20270102-03/web-typecheck.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-review-fix-20270102-03/commit-hook.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-mobile-full.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-review-fix-20270102-03/mobile-terminal-focused.log": "6c59204321a51f8a9e7c39d509ecb3f623a7e166b83624e9f687162d2535b4af",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-review-fix-20270102-03/web-typecheck.log": "477ae77ff9d691c13d0f9bb78fa31a7cde235dd87defdaca3882096aa48d5557",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-review-fix-20270102-03/commit-hook.log": "6d8dc23609362e6e066a2f8e36184e3d52a5d2765747bd3a29600b6b7f1d7f4e",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-mobile-full.log": "cc7a32aa4097f6b5c9cb2bb2218f52beb376dd84f62e50e4d6abf5e085f6684b"
    },
    "verdict": "pass",
    "resolution": "Added a pane-level regression after the prior keybar case was shown not to exercise the TerminalSlot close transition; reused unchanged mobile Chromium evidence."
  }
]
```
