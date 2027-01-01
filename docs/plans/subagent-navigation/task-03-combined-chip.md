---
id: "03-combined-chip"
specification_version: 1
title: "Combined activity chip and summary"
status: done
wave: 3
depends_on:
  - "02-agent-details"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-001
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.4
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.5
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 03: Combined activity chip and summary

## Summary

Turn the background chip into one chip for agents, background jobs and recent failures. Its popover or drawer has one section for each kind.

## In scope

- Agent and failure segments, and the two-section summary.
- Removing subagents from background counts, rows and overview.
- Redirecting saved subagent background tabs to agent details.

## Out of scope

- Command-wait wording and background job controls.
- The Agents side panel.

## Acceptance

- No agent is counted or listed as a background job.
- Command-wait text and counts match current tests.

## ASCII UI preview

```text
UI-01 desktop, chip open above the composer
+----------------------------------------------------+
| Agents                                    View all |
| (o) Review auth changes   Reading auth.go   1m 12s >|
| (o) Map API callers       Searching         0m 40s >|
| [x] Check migrations      Failed: no access 0m 18s >|
|----------------------------------------------------|
| Background jobs                           View all |
| (o) pnpm test --watch                       3m 05s >|
| (o) make dev                                9m 41s >|
+----------------------------------------------------+
 [ 2 agents · 2 background · ! 1 failed ]
+----------------------------------------------------+
| Message the agent...                               |
+----------------------------------------------------+
```

UI-05 in the plan shows the phone drawer.

Control order, grouping and actions are requirements. Spacing and icons are
illustrative. See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/lib/types/subagent-run.ts",
  "apps/web/lib/api/domains/subagent-api.ts",
  "apps/web/lib/subagents/subagent-views.ts",
  "apps/web/lib/subagents/subagent-views.test.ts",
  "apps/web/hooks/domains/session/use-subagents.ts",
  "apps/web/components/task/chat/background-work/background-work-chip.tsx",
  "apps/web/components/task/chat/background-work/background-work-summary.tsx",
  "apps/web/components/task/chat/background-work/background-work-overview.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel.tsx",
  "apps/web/components/task/chat/background-work/command-wait-summary.ts",
  "apps/web/components/task/chat/background-work/command-wait-summary.test.ts",
  "apps/web/components/task/chat/background-work/background-work.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx",
  "apps/web/components/task/chat/subagents/agent-list.tsx",
  "apps/web/components/task/chat/subagents/agent-list.test.tsx",
  "apps/web/components/task/chat/chat-status-bar.tsx",
  "apps/web/components/task/chat/chat-status-bar.test.tsx",
  "apps/web/src/locales/en/task.json",
  "apps/web/src/locales/fr/task.json",
  "apps/web/src/locales/ja/task.json",
  "apps/web/src/locales/ko/task.json",
  "apps/web/src/locales/pseudo/task.json",
  "apps/web/src/locales/pt-pt/task.json",
  "apps/web/src/locales/zh-cn/task.json",
  "apps/web/src/locales/zh-hk/task.json",
  "apps/web/src/locales/zh-tw/task.json",
  "apps/web/components/task/chat/background-work/activity-summary.ts",
  "apps/web/components/task/chat/background-work/activity-summary.test.ts",
  "apps/web/components/task/chat/background-work/background-work-agent-list-drawer.tsx",
  "apps/web/components/task/chat/background-work/background-work-combined.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel-touch-targets.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-subagent.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-summary-surface.tsx"
 ],
 "scenarios": [
  {
   "id": "chip-counts",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-001.1"
   ],
   "setup": "foreground and detached agents, jobs, failures and an active command wait",
   "action": "finish, fail and send a new user message",
   "expected": "segments match the running work, failure is readable without color, and the chip clears after the new message",
   "check": "vitest background-work, command-wait-summary and chat-status-bar tests",
   "surfaces": [
    "desktop/chip",
    "phone/chip"
   ],
   "owner": "03-combined-chip"
  },
  {
   "id": "chip-summary",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-001.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-001.4",
    "AC-AGENTS-SUBAGENT-NAVIGATION-001.5"
   ],
   "setup": "two running agents, one failed agent and one job",
   "action": "open, choose an agent, open each list, and dismiss as the last item ends",
   "expected": "correct details open, each list opens, one area scrolls, and focus returns",
   "check": "vitest agent-list and background-work tests with rendered review",
   "surfaces": [
    "desktop/popover",
    "phone/drawer"
   ],
   "owner": "03-combined-chip"
  }
 ]
}
```

## Verification

```bash
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run components/task/chat/background-work components/task/chat/subagents components/task/chat/chat-status-bar.test.tsx)
```

## Files likely touched

- `apps/web/lib/types/subagent-run.ts`
- `apps/web/lib/api/domains/subagent-api.ts`
- `apps/web/lib/subagents/subagent-views.ts`
- `apps/web/lib/subagents/subagent-views.test.ts`
- `apps/web/hooks/domains/session/use-subagents.ts`
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`
- `apps/web/components/task/chat/background-work/background-work-summary.tsx`
- `apps/web/components/task/chat/background-work/background-work-overview.tsx`
- `apps/web/components/task/chat/background-work/background-work-panel.tsx`
- `apps/web/components/task/chat/background-work/command-wait-summary.ts`
- `apps/web/components/task/chat/background-work/command-wait-summary.test.ts`
- `apps/web/components/task/chat/background-work/background-work.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-panel.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx`
- `apps/web/components/task/chat/subagents/agent-list.tsx`
- `apps/web/components/task/chat/subagents/agent-list.test.tsx`
- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/components/task/chat/chat-status-bar.test.tsx`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/components/task/chat/background-work/activity-summary.ts`
- `apps/web/components/task/chat/background-work/activity-summary.test.ts`
- `apps/web/components/task/chat/background-work/background-work-agent-list-drawer.tsx`
- `apps/web/components/task/chat/background-work/background-work-combined.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-panel-touch-targets.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-subagent.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-summary-surface.tsx`

## Retired criterion

This order also delivered the failed count,
`AC-AGENTS-SUBAGENT-NAVIGATION-001.2`. That criterion is retired by
[quiet background failures](../quiet-background-failures/plan.md).

## Dependencies

02-agent-details

## Risks

- Most likely consequential failure: counting one unit twice when a command wait also names it. The counts scenario covers it.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/subagent-navigation.md)
- [System design](../../specs/agents/system-design/subagent-navigation.md)

## Results

```json
[
  {
    "id": "chip-counts",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "47b656797db3101315d64cf8baf557ddfc2544ea7b32c552db90bdf6c6da7e86",
    "observed": "Counting, command-wait and status bar tests passed. Failure has an icon and text.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt"
    ],
    "review": {
      "desktop/chip": {
        "capture": ".kandev/proof/subnav-desktop-rows.png",
        "simplicity": "One chip replaces separate indicators.",
        "simplicity_verdict": "pass",
        "visual": "Segments are readable above the composer and failure does not depend on color.",
        "visual_verdict": "pass"
      },
      "phone/chip": {
        "capture": ".kandev/proof/subnav-phone-rows.png",
        "simplicity": "The same chip, one touch target.",
        "simplicity_verdict": "pass",
        "visual": "The chip fits on one line at 390 px.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-desktop-rows.png": "63802ed9a14fb25a8ae1096f34415899638961f48df69a677fc137a4dadbd90b",
      ".kandev/proof/subnav-phone-rows.png": "f8e3629a36940be944dbc352ee1d6d207f8c80edae0aa56418c108f1dda56577"
    },
    "verdict": "pass"
  },
  {
    "id": "chip-summary",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "47b656797db3101315d64cf8baf557ddfc2544ea7b32c552db90bdf6c6da7e86",
    "observed": "Agent list and summary tests passed. Opening an agent, opening each list and focus return were covered. No drawer control was shorter than 44 px.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt",
      ".kandev/proof/subnav-e2e-desktop.txt",
      ".kandev/proof/subnav-e2e-mobile.txt"
    ],
    "review": {
      "desktop/popover": {
        "capture": ".kandev/proof/subnav-desktop-popover.png",
        "simplicity": "Two labelled sections, each with one View all action.",
        "simplicity_verdict": "pass",
        "visual": "Nested indentation is clear and the waiting status is shown in full.",
        "visual_verdict": "pass"
      },
      "phone/drawer": {
        "capture": ".kandev/proof/subnav-phone-drawer.png",
        "simplicity": "One bottom drawer with the same two sections.",
        "simplicity_verdict": "pass",
        "visual": "Rows are touch sized, content fits and the waiting status is shown in full.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-e2e-desktop.txt": "67c7cdadfe266a938b82c0f556fb4af233631f5ad20f64b04e8aa8272c7e24a2",
      ".kandev/proof/subnav-e2e-mobile.txt": "c840047b1648f493b4ed6b3127628df360741bd4ce63ef29b3582a5947a91c28",
      ".kandev/proof/subnav-desktop-popover.png": "e502ec37524d05b67ebdbf116d496a80a973e64ef906f9eb715e25657301d082",
      ".kandev/proof/subnav-phone-drawer.png": "96d0c744d4d322bc2bbab7456dd7e7e12a1814316f4981ee2601a0a229c854f9"
    },
    "verdict": "pass"
  }
]
```
