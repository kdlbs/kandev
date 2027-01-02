---
id: "02-continuous-dev-output"
title: "Keep development-server output moving"
status: done
specification_version: 1
wave: 2
depends_on:
  - "01-shared-terminal-colors"
plan: "plan.md"
requirements:
  - REQ-UI-TERMINAL-RENDERING-002
acceptance_criteria:
  - AC-UI-TERMINAL-RENDERING-002.1
  - AC-UI-TERMINAL-RENDERING-002.2
  - AC-UI-TERMINAL-RENDERING-002.3
  - AC-UI-TERMINAL-RENDERING-002.4
system_design:
  - ../../specs/ui/system-design/terminal-rendering.md
---

# Task 02: Keep development-server output moving

## Summary

The output panel follows a stream position instead of a string length, so it no longer stops at 2 MiB. The unused interactive half of `ShellTerminal` is removed.

## In scope

- `outputStartByProcessId` in the session-runtime store, through append, purge, and clear.
- Position-based writes in `ShellTerminal`.
- Removal of the interactive branch after confirming that it still has no caller.

## Out of scope

- The 2 MiB cap.
- `sendShellInput` and other code that phone terminals still use.

## Acceptance

- Output past the cap appears once and in order.
- `ShellTerminal` has only read-only code and both callers still type-check.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts",
    "apps/web/lib/state/slices/session-runtime/types.ts",
    "apps/web/lib/state/slices/session-runtime/output-caps.test.ts",
    "apps/web/lib/state/slices/session-runtime/purge-session.test.ts",
    "apps/web/components/task/shell-terminal.tsx",
    "apps/web/components/task/shell-terminal.test.tsx",
    "apps/web/components/task/terminal-panel.tsx",
    "apps/web/components/task/terminal-panel.test.tsx",
    "apps/web/components/task/task-right-panel-tab-contents.tsx",
    "apps/web/components/task/terminal-output-navigation.test.tsx",
    "apps/web/components/task/browser-panel.test.tsx",
    "apps/web/components/task/dev-server-preview-button.test.tsx",
    "apps/web/hooks/domains/session/use-dev-server-preview.test.ts",
    "apps/web/hooks/domains/session/use-terminal-destroy.test.ts",
    "apps/web/hooks/domains/session/use-terminals-late-publication.test.ts",
    "apps/web/lib/state/slices/session-runtime/process-output.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/ws/handlers/terminals.ts",
    "apps/web/hooks/use-preview-panel.ts",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events_workspace_test.go"
  ],
  "scenarios": [
    {
      "id": "past-the-cap",
      "ac": [
        "AC-UI-TERMINAL-RENDERING-002.1",
        "AC-UI-TERMINAL-RENDERING-002.2"
      ],
      "setup": "A panel that has shown all output up to the cap.",
      "action": "Append numbered lines beyond 2 MiB.",
      "expected": "Every new line is written once and in order.",
      "check": "Run output-caps.test.ts and shell-terminal.test.tsx.",
      "surfaces": [],
      "owner": "02-continuous-dev-output"
    },
    {
      "id": "missed-or-new-stream",
      "ac": [
        "AC-UI-TERMINAL-RENDERING-002.3",
        "AC-UI-TERMINAL-RENDERING-002.4"
      ],
      "setup": "A panel behind the retained range, and a panel that changes process.",
      "action": "Deliver the next store update.",
      "expected": "The terminal resets once and shows exactly the retained text of the current process.",
      "check": "Run shell-terminal.test.tsx and purge-session.test.ts.",
      "surfaces": [],
      "owner": "02-continuous-dev-output"
    },
    {
      "id": "snapshot-and-live",
      "ac": [
        "AC-UI-TERMINAL-RENDERING-002.1"
      ],
      "setup": "A development server that prints while the panel loads its saved output.",
      "action": "Print 60,000 numbered lines, then start the server again.",
      "expected": "Every retained line appears once and in order. The second run shows only its own output.",
      "check": "Run output-caps.test.ts, the runner and lifecycle tests, and terminal-improvements.spec.ts.",
      "surfaces": [],
      "owner": "02-continuous-dev-output"
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run lib/state/slices/session-runtime/output-caps.test.ts lib/state/slices/session-runtime/purge-session.test.ts components/task/shell-terminal.test.tsx components/task/terminal-panel.test.tsx components/task/terminal-output-navigation.test.tsx components/task/browser-panel.test.tsx components/task/dev-server-preview-button.test.tsx hooks/domains/session/use-dev-server-preview.test.ts hooks/domains/session/use-terminal-destroy.test.ts hooks/domains/session/use-terminals-late-publication.test.ts)
(cd apps/backend && go test ./internal/agentctl/server/process -run RingBuffer && go test ./internal/agent/runtime/lifecycle -run PublishProcessOutput)
```

## Files likely touched

The files listed under `inputs`.

## Dependencies

- `01-shared-terminal-colors`

## Risks

- Other store readers show the retained text and must not change. The position counts JavaScript characters, like the existing cap.

## Parallelism

`sequential`

## Inputs

- [Terminal rendering requirements](../../specs/ui/requirements/terminal-rendering.md) and [design](../../specs/ui/system-design/terminal-rendering.md).
- `session-runtime-slice.ts`: `appendProcessOutput`, `maxProcessOutputBytes`.
- `shell-terminal.tsx`: `useTerminalOutputWrite`, `useReadOnlyOutputSync`.
- Callers: `terminal-panel.tsx` and `task-right-panel-tab-contents.tsx`.

## Results

```json
[
  {
    "id": "past-the-cap",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "de2077adf25961ae7c1c3c802d1f5cc34adf09a583e4f729b53e90e0d6333a5e",
    "observed": "The store retains the newest output while preserving its absolute start offset; desktop Chromium displayed the last numbered output after more than 2 MiB.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-terminal-jump-to-latest.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "708f9417c43dfe0e5ab548c328225f0f46233b2fea2d9539583654fe621bee05",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log": "4d39d63b8a64f2db918b7dbbfef8be2631f6703615413a7f76b1f0c7181cbaaa",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-terminal-jump-to-latest.log": "8c21d6915d52fc8423d6d3f0e6445a053fd2701fcf8b7604bd177505aac9d21e"
    },
    "verdict": "pass"
  },
  {
    "id": "missed-or-new-stream",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "de2077adf25961ae7c1c3c802d1f5cc34adf09a583e4f729b53e90e0d6333a5e",
    "observed": "Terminal output tests cover offset changes, process replacement, and navigation; the desktop shell and dev-server jump-to-latest checks passed.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-terminal-jump-to-latest.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/final-focused-vitest.log": "708f9417c43dfe0e5ab548c328225f0f46233b2fea2d9539583654fe621bee05",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-desktop-retry.log": "4d39d63b8a64f2db918b7dbbfef8be2631f6703615413a7f76b1f0c7181cbaaa",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-impl-20270102-01/e2e-terminal-jump-to-latest.log": "8c21d6915d52fc8423d6d3f0e6445a053fd2701fcf8b7604bd177505aac9d21e"
    },
    "verdict": "pass"
  },
  {
    "id": "past-the-cap",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "de2077adf25961ae7c1c3c802d1f5cc34adf09a583e4f729b53e90e0d6333a5e",
    "observed": "The retained-output cap preserves the newest numbered output and desktop Chromium confirms the latest output remains visible after output exceeds the cap.",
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
    "id": "missed-or-new-stream",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "de2077adf25961ae7c1c3c802d1f5cc34adf09a583e4f729b53e90e0d6333a5e",
    "observed": "Offset changes, process replacement and navigation remain covered; desktop Chromium passed shell output, dev-server output and jump-to-latest journeys.",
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
    "id": "past-the-cap",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "590591f306071307f1b4d0f9b20a230a6413ce4fb367e617d51738508e92b2df",
    "observed": "The newest 2 MiB stays visible, and numbered lines beyond the cap appear once and in order.",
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
  },
  {
    "id": "missed-or-new-stream",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "590591f306071307f1b4d0f9b20a230a6413ce4fb367e617d51738508e92b2df",
    "observed": "A gap, a clear, or another process resets the terminal once and shows only the retained text, with a real xterm buffer.",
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
  },
  {
    "id": "snapshot-and-live",
    "attempt": 1,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "590591f306071307f1b4d0f9b20a230a6413ce4fb367e617d51738508e92b2df",
    "observed": "A 60,000-line burst appears once and in order while its snapshot loads. Capture times strictly increase.",
    "evidence": [
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/vitest.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/e2e-desktop.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-0.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-1.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-2.log",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-3.log"
    ],
    "sha256": {
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/vitest.log": "09ad12cc36807373f60d792daf85044952e651b41e2759b2d3a0266f28453412",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/e2e-desktop.log": "d64abc4dcf318b4274a380f9e9a01d36f0acf8dbac96ef6e7bbb3cd40da2fc27",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-0.log": "8007c704ef4df10513f5845b4bee99ce702166927bfe5dc5434cc73188e3adcd",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-1.log": "b03fe5e499de4e9981e5c249373b2790d4fe0cff388000f0dea5d50b8b3276e2",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-2.log": "8685047c92573b4b8d27b6de03d6068524dc4124c59d6877b84efd8a93ab08ea",
      "~/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/go-process-shard-3.log": "5981d8e74f606579511758ccaf105141234971d38607a46b6de1ada4b95496cc"
    },
    "verdict": "pass"
  },
  {
    "id": "past-the-cap",
    "attempt": 4,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "3336342f96ddec1bb648cfb10b763f42d6d7114d2a840b46c0411971eedc7349",
    "observed": "The output-cap unit tests and desktop Chromium retention journey passed. The newest development output remained visible after the 2 MiB cap, with a consecutive numbered tail.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-desktop-full.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/desktop-dev-output.png",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log": "f3ffcd269785d401cb94e76a6aed8b5ebbc67101ce9e819b6ca8d76832e44ae1",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-desktop-full.log": "dc08c95562758a8aa874fbf7f8f47c756a8e43322eaf8ec2568db88d06ecd1a4",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/desktop-dev-output.png": "9370a21a4f90891c65f0fe9e328e0f3b8c381fc3fcb4ad9d3b6f2fc3dbfaead1",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log": "8696b0212e558e372158d6481340896ff50fda14addb53096342af5ebe9699e3",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the attempt after the 2027-01-02 specification correction; implementation code stayed at the independently rechecked 509556a668 candidate."
  },
  {
    "id": "missed-or-new-stream",
    "attempt": 4,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "3336342f96ddec1bb648cfb10b763f42d6d7114d2a840b46c0411971eedc7349",
    "observed": "Output gap, process replacement, clear and navigation unit checks passed; desktop Chromium passed the development-server preview and jump-to-latest journeys.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-desktop-full.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log": "f3ffcd269785d401cb94e76a6aed8b5ebbc67101ce9e819b6ca8d76832e44ae1",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-desktop-full.log": "dc08c95562758a8aa874fbf7f8f47c756a8e43322eaf8ec2568db88d06ecd1a4",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log": "8696b0212e558e372158d6481340896ff50fda14addb53096342af5ebe9699e3",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the attempt after the 2027-01-02 specification correction; implementation code stayed at the independently rechecked 509556a668 candidate."
  },
  {
    "id": "snapshot-and-live",
    "attempt": 2,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "3336342f96ddec1bb648cfb10b763f42d6d7114d2a840b46c0411971eedc7349",
    "observed": "The saved snapshot and live output overlap test passed; desktop Chromium verified the numbered retained tail is consecutive and not duplicated.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-desktop-full.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/desktop-dev-output.png",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/web-focused-tests.log": "f3ffcd269785d401cb94e76a6aed8b5ebbc67101ce9e819b6ca8d76832e44ae1",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/e2e-desktop-full.log": "dc08c95562758a8aa874fbf7f8f47c756a8e43322eaf8ec2568db88d06ecd1a4",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-qa-20270102-01/desktop-dev-output.png": "9370a21a4f90891c65f0fe9e328e0f3b8c381fc3fcb4ad9d3b6f2fc3dbfaead1",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/docs-catalog-validation.log": "8696b0212e558e372158d6481340896ff50fda14addb53096342af5ebe9699e3",
      "/home/worker/.kandev/tasks/https-github-com-cod_yzs30xua/.kandev-artifacts/runs/ghostty-delivery-20270102-02/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the attempt after the 2027-01-02 specification correction; implementation code stayed at the independently rechecked 509556a668 candidate."
  }
]
```
