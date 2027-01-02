---
id: "05-agent-newline-key"
title: "Send a newline for Shift+Enter in agent terminals"
status: done
specification_version: 1
wave: 2
depends_on:
  - "01-shared-terminal-colors"
plan: "plan.md"
requirements:
  - REQ-CLI-PASSTHROUGH-NEWLINE-001
acceptance_criteria:
  - AC-CLI-PASSTHROUGH-NEWLINE-001.1
  - AC-CLI-PASSTHROUGH-NEWLINE-001.2
  - AC-CLI-PASSTHROUGH-NEWLINE-001.3
  - AC-CLI-PASSTHROUGH-NEWLINE-001.4
system_design:
  - ../../specs/cli/system-design/passthrough-newline-key.md
---

# Task 05: Send a newline for Shift+Enter in agent terminals

## Summary

Shift+Enter adds a line in agent CLIs. Shell terminals keep their behavior.

## In scope

- The key rule in `createKeyEventHandler`, enabled for `mode="agent"`.

## Out of scope

- The phone key bar.
- The Kitty keyboard protocol.

## Acceptance

- Agent terminals send ESC and carriage return once. Other keys, shells, and composition do not change.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/use-passthrough-terminal.ts",
    "apps/web/components/task/use-passthrough-terminal.test.ts",
    "apps/web/components/task/passthrough-terminal.tsx"
  ],
  "scenarios": [
    {
      "id": "agent-newline",
      "ac": [
        "AC-CLI-PASSTHROUGH-NEWLINE-001.1",
        "AC-CLI-PASSTHROUGH-NEWLINE-001.2",
        "AC-CLI-PASSTHROUGH-NEWLINE-001.3",
        "AC-CLI-PASSTHROUGH-NEWLINE-001.4"
      ],
      "setup": "Key handlers for an agent and a shell terminal.",
      "action": "Press Enter alone, with Shift, with each other modifier, and with Shift during composition.",
      "expected": "Only plain Shift+Enter in the agent terminal is consumed, and it sends the two bytes once.",
      "check": "Run use-passthrough-terminal.test.ts.",
      "surfaces": [],
      "owner": "05-agent-newline-key"
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/task/use-passthrough-terminal.test.ts)
```

## Files likely touched

The files listed under `inputs`.

## Dependencies

- `01-shared-terminal-colors`

## Risks

- Codex, OpenCode, and Cursor Agent were checked. For Claude Code only its own setup binding was read. Gemini was not available.

## Parallelism

`sequential`

## Inputs

- [Passthrough newline key requirements](../../specs/cli/requirements/passthrough-newline-key.md) and [design](../../specs/cli/system-design/passthrough-newline-key.md).
- `use-passthrough-terminal.ts`: `createKeyEventHandler` and its `preventDefault` pattern.

## Results

```json
[
  {
    "id": "agent-newline",
    "attempt": 1,
    "revision": "a4b67fd3f9748b7ea909ab8f5db2b9c5680eb140",
    "digest": "58e6787cf75b270d0ed9a9b8dbe16fdc4c2647d4bce978483ba24215b90a5500",
    "observed": "The handler sends ESC plus carriage return only for agent Shift+Enter; unit checks and the desktop shell/agent browser scenario passed.",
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
    "id": "agent-newline",
    "attempt": 2,
    "revision": "e9ae7d27688a89ee3a88bc1c28153b3807f197ef",
    "digest": "58e6787cf75b270d0ed9a9b8dbe16fdc4c2647d4bce978483ba24215b90a5500",
    "observed": "Agent Shift+Enter sends ESC plus carriage return; focused unit checks and the desktop shell/agent journey passed.",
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
    "id": "agent-newline",
    "attempt": 3,
    "revision": "106a5d42bca904c144a39c009c420467d4026a10",
    "digest": "300887edf56002770fffc64735f7480dda4d9e277135e764c57b5d679ee9deec",
    "observed": "Shift+Enter sends the newline sequence to agent terminals.",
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
    "id": "agent-newline",
    "attempt": 4,
    "revision": "bae791ea4f1d402ea5e06a39b4b58283581e5352",
    "digest": "7e0540296714b0265d1718b156de259b94df1015ad079e461a144c8f02bc4b58",
    "observed": "The passthrough hook tests and desktop Chromium newline journey passed; the agent receives ESC plus carriage return and the shell receives carriage return.",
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
  }
]
```
