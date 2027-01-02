---
id: "03-live-font-changes"
title: "Apply font changes to open terminals"
status: done
specification_version: 1
wave: 3
depends_on:
  - "01-shared-terminal-colors"
  - "02-continuous-dev-output"
plan: "plan.md"
requirements:
  - REQ-UI-TERMINAL-FONT-DELIVERY-002
acceptance_criteria:
  - AC-UI-TERMINAL-FONT-DELIVERY-002.1
  - AC-UI-TERMINAL-FONT-DELIVERY-002.2
  - AC-UI-TERMINAL-FONT-DELIVERY-002.3
system_design:
  - ../../specs/ui/system-design/terminal-font-delivery.md
---

# Task 03: Apply font changes to open terminals

## Summary

Open terminals take a new font or size as an option change and keep their instance.

## In scope

- `use-terminal-font-options.ts`, used by `PassthroughTerminal` and `ShellTerminal`.
- Constructor effects without font dependencies.

## Out of scope

- Quick and login terminals, which use the application font.
- The settings page.

## Acceptance

- A change keeps instance, buffer, socket, search, and key handler.
- A visible terminal reports its new size. A hidden one does so when shown.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/use-terminal-font-options.ts",
    "apps/web/components/task/use-terminal-font-options.test.ts",
    "apps/web/components/task/use-terminal-font-load.ts",
    "apps/web/components/task/use-fit-and-resize.ts",
    "apps/web/components/task/use-passthrough-terminal.ts",
    "apps/web/components/task/passthrough-terminal.tsx",
    "apps/web/components/task/shell-terminal.tsx",
    "apps/web/components/task/shell-terminal.test.tsx",
    "apps/web/components/task/terminal-websocket-lifecycle.test.tsx"
  ],
  "scenarios": [
    {
      "id": "live-font",
      "ac": [
        "AC-UI-TERMINAL-FONT-DELIVERY-002.1",
        "AC-UI-TERMINAL-FONT-DELIVERY-002.2",
        "AC-UI-TERMINAL-FONT-DELIVERY-002.3"
      ],
      "setup": "Open task and output terminals with content, one of them hidden.",
      "action": "Change font family and size, then show the hidden terminal.",
      "expected": "Options change on the same instances, no socket or terminal is created, and each terminal fits when it is visible.",
      "check": "Run use-terminal-font-options.test.ts, shell-terminal.test.tsx, and terminal-websocket-lifecycle.test.tsx.",
      "surfaces": [],
      "owner": "03-live-font-changes"
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/task/use-terminal-font-options.test.ts components/task/use-terminal-font-load.test.ts components/task/shell-terminal.test.tsx components/task/terminal-websocket-lifecycle.test.tsx)
```

## Files likely touched

The files listed under `inputs`.

## Dependencies

- `01-shared-terminal-colors`
- `02-continuous-dev-output`

## Risks

- Open WebGL terminals share a glyph atlas. Follow the clearing order in `use-terminal-font-load.ts`.

## Parallelism

`sequential`

## Inputs

- [Terminal font delivery requirements](../../specs/ui/requirements/terminal-font-delivery.md) and [design](../../specs/ui/system-design/terminal-font-delivery.md).
- `use-terminal-font-load.ts`: measuring again, clearing glyphs, and fitting.
- `use-passthrough-terminal.ts`: `useTerminalInit` dependencies.

## Results

```json
[
  {
    "id": "live-font",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "55e257ecfa82b83913e1a214ce3923f5b625bcda53ec1c4566682e631ebffdd2",
    "observed": "Font option updates preserve the open terminal connection; the focused hook/component tests and desktop Chromium saved-font journey passed.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "708f9417c43dfe0e5ab548c328225f0f46233b2fea2d9539583654fe621bee05",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log": "4d39d63b8a64f2db918b7dbbfef8be2631f6703615413a7f76b1f0c7181cbaaa"
    },
    "verdict": "pass"
  },
  {
    "id": "live-font",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "55e257ecfa82b83913e1a214ce3923f5b625bcda53ec1c4566682e631ebffdd2",
    "observed": "Live font-option changes preserve the open connection and refit the terminal; focused tests and desktop Chromium font journey passed.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "d33095cd0827e0ac9a03ff472e29630773b9ad8d6608428b7ff36bcaa9ec83a0",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log": "0c8c279cb63561ff00311dd77e7b223fd12d870e35b6523ae236be8d0ff43e80"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current origin/main and reran the applicable focused tests and browser or Go checks."
  },
  {
    "id": "live-font",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "a3b77df066d0672a9c28a7bbaaf9d2f088c5e4fc85b75e06b019978435827a47",
    "observed": "A saved font applies to an open terminal without a new connection.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/e2e-desktop.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/vitest.log": "09ad12cc36807373f60d792daf85044952e651b41e2759b2d3a0266f28453412",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/e2e-desktop.log": "d64abc4dcf318b4274a380f9e9a01d36f0acf8dbac96ef6e7bbb3cd40da2fc27"
    },
    "verdict": "pass",
    "resolution": "Quality review fixed the faults it found and repeated the affected checks."
  }
]
```
