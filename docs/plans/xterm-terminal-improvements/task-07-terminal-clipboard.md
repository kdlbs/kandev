---
id: "07-terminal-clipboard"
title: "Let terminal programs copy"
status: done
specification_version: 1
wave: 2
depends_on:
  - "01-shared-terminal-colors"
  - "06-remote-output-delivery"
plan: "plan.md"
requirements:
  - REQ-UI-TERMINAL-CLIPBOARD-001
acceptance_criteria:
  - AC-UI-TERMINAL-CLIPBOARD-001.1
  - AC-UI-TERMINAL-CLIPBOARD-001.2
  - AC-UI-TERMINAL-CLIPBOARD-001.3
  - AC-UI-TERMINAL-CLIPBOARD-001.4
  - AC-UI-TERMINAL-CLIPBOARD-001.5
  - AC-UI-TERMINAL-CLIPBOARD-001.6
system_design:
  - ../../specs/ui/system-design/terminal-clipboard.md
---

# Task 07: Let terminal programs copy

## Summary

OSC 52 copies reach the browser clipboard from a focused terminal. Queries get no content, and replayed output cannot copy.

## In scope

- `@xterm/addon-clipboard` 0.2 with a write-only provider on interactive terminals.
- `ptyoutput.StripReplay` at each replay source, replacing `stripTerminalResponses`.

## Out of scope

- Development-server output.
- A clipboard setting.

## Acceptance

- Live text from a focused terminal is copied. Queries, unfocused terminals, and empty requests have no effect.
- No replay path sends a complete OSC 52 sequence.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/pnpm-lock.yaml",
    "apps/web/package.json",
    "apps/web/lib/terminal/terminal-clipboard.ts",
    "apps/web/lib/terminal/terminal-clipboard.test.ts",
    "apps/web/lib/utils/copy-to-clipboard.ts",
    "apps/web/components/task/use-passthrough-terminal.ts",
    "apps/web/components/settings/pty-terminal-view.tsx",
    "apps/backend/internal/common/ptyoutput/replay.go",
    "apps/backend/internal/common/ptyoutput/replay_test.go",
    "apps/backend/internal/gateway/websocket/terminal_messages.go",
    "apps/backend/internal/gateway/websocket/terminal_handler_test.go",
    "apps/backend/internal/gateway/websocket/terminal_pumps.go",
    "apps/backend/internal/gateway/websocket/terminal_pumps_pty_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_subscriptions.go",
    "apps/backend/internal/agentctl/server/process/passthrough_terminal.go",
    "apps/backend/internal/agentctl/server/shell/session.go",
    "apps/backend/internal/agentctl/server/api/shell_terminal_test.go",
    "apps/backend/internal/agentctl/server/api/shell_terminal.go",
    "apps/backend/internal/agentctl/server/api/passthrough_test.go",
    "apps/backend/internal/agent/loginpty/manager.go",
    "apps/backend/internal/agent/loginpty/handlers.go",
    "apps/backend/internal/agent/loginpty/handlers_test.go"
  ],
  "scenarios": [
    {
      "id": "write-only-provider",
      "ac": [
        "AC-UI-TERMINAL-CLIPBOARD-001.1",
        "AC-UI-TERMINAL-CLIPBOARD-001.2",
        "AC-UI-TERMINAL-CLIPBOARD-001.3",
        "AC-UI-TERMINAL-CLIPBOARD-001.5",
        "AC-UI-TERMINAL-CLIPBOARD-001.6"
      ],
      "setup": "A focused and an unfocused xterm with the provider and a clipboard stub that can refuse.",
      "action": "Write copy requests, an empty request, and a query, then plain text.",
      "expected": "Only focused, nonempty text is copied. The query reply is empty. Later text still appears after a refusal.",
      "check": "Run terminal-clipboard.test.ts.",
      "surfaces": [],
      "owner": "07-terminal-clipboard"
    },
    {
      "id": "inert-replay",
      "ac": ["AC-UI-TERMINAL-CLIPBOARD-001.4"],
      "setup": "Retained output with OSC 52 in both terminator forms, an incomplete one at the end, and the known query responses.",
      "action": "Connect to a local, remote agent, remote shell, and login terminal.",
      "expected": "Complete sequences and query responses are absent. Other bytes and the incomplete end are unchanged.",
      "check": "Run the ptyoutput, gateway, api, and loginpty tests.",
      "surfaces": [],
      "owner": "07-terminal-clipboard"
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run lib/terminal/terminal-clipboard.test.ts components/task/use-passthrough-terminal.test.ts)
(cd apps/backend && go test ./internal/common/ptyoutput/... ./internal/gateway/websocket ./internal/agentctl/server/process ./internal/agentctl/server/shell ./internal/agentctl/server/api ./internal/agent/loginpty)
```

## Files likely touched

The files listed under `inputs`.

## Dependencies

- `01-shared-terminal-colors`
- `06-remote-output-delivery`

## Risks

- Any printed file can set the clipboard of a focused terminal, as in desktop terminals. Safari and Firefox can refuse a copy without a recent gesture.

## Parallelism

`sequential`

## Inputs

- [Terminal clipboard requirements](../../specs/ui/requirements/terminal-clipboard.md) and [design](../../specs/ui/system-design/terminal-clipboard.md).
- `copy-to-clipboard.ts`: `copyToClipboard` and its DOM fallback.
- `terminal_messages.go`: `terminalResponsePattern`. `terminal_pumps.go`: `replayBufferedOutput`.

## Results

```json
[
  {
    "id": "write-only-provider",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "9a68be582df230d20f5faee5ec434f3a0a4cb7b64624fe9754e79d0524d35d43",
    "observed": "The provider copies only focused, nonempty OSC 52 writes, returns no query content, and preserves later terminal output after refusal; unit and desktop Chromium clipboard journeys passed.",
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
    "id": "inert-replay",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "9a68be582df230d20f5faee5ec434f3a0a4cb7b64624fe9754e79d0524d35d43",
    "observed": "Replay filtering tests passed for the retained terminal stream paths; the browser reload scenario confirmed clipboard data was not copied a second time.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log": "95ab7e7c35f27b55b53c1902ba44dfdb46ae016e81efcae5f23f175893b16140",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log": "4d39d63b8a64f2db918b7dbbfef8be2631f6703615413a7f76b1f0c7181cbaaa"
    },
    "verdict": "pass"
  },
  {
    "id": "write-only-provider",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "9a68be582df230d20f5faee5ec434f3a0a4cb7b64624fe9754e79d0524d35d43",
    "observed": "The provider copies only focused, nonempty OSC 52 writes, returns no query content, and preserves later terminal output after refusal; unit and desktop Chromium clipboard journeys passed.",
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
    "id": "inert-replay",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "9a68be582df230d20f5faee5ec434f3a0a4cb7b64624fe9754e79d0524d35d43",
    "observed": "Replay filtering tests passed for retained terminal stream paths; desktop Chromium reload confirms replayed clipboard data is not copied a second time.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "d33095cd0827e0ac9a03ff472e29630773b9ad8d6608428b7ff36bcaa9ec83a0",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/go-workorder-checks.log": "f4f513907e188a335a51c2423decd7e5c39bd150c3210c4799c22dd3a4ac3eee",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log": "0c8c279cb63561ff00311dd77e7b223fd12d870e35b6523ae236be8d0ff43e80"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current origin/main and reran the applicable focused tests and browser or Go checks."
  }
]
```
