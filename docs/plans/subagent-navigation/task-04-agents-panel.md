---
id: "04-agents-panel"
specification_version: 1
title: "Agents panel"
status: done
wave: 4
depends_on:
  - "03-combined-chip"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-004
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.4
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.5
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 04: Agents panel

## Summary

Add an Agents tab to the right panel that appears while the active session has running agents. Provide the same full list on phones.

## In scope

- Panel registration, add-panel and phone Views entries.
- Automatic appearance, closure memory and removal for sessions without agents.
- Nested list reusing the summary's agent list.

## Out of scope

- A preference for automatic appearance.
- Reusable layout placement.

## Acceptance

- The tab never takes focus or reopens a hidden right panel.
- A closed tab stays closed for that session until the user reopens it.

## ASCII UI preview

```text
UI-04 desktop, right panel
+-------+---------+----------+
| Files | Changes | Agents 2 |
+-------+---------+----------+
| (o) Review auth changes    |
|     Reading auth.go  1m 12s|
|     (o) Verify expiry path |
|         Reading      0m 09s|
| (o) Map API callers        |
|     Searching        0m 40s|
| [x] Check migrations       |
|     Failed           0m 18s|
+----------------------------+
```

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
  "apps/web/lib/state/dockview-extra-panel-actions.ts",
  "apps/web/lib/state/layout-manager/constants.ts",
  "apps/web/lib/state/layout-manager/renderable-components.ts",
  "apps/web/components/task/dockview-shared.tsx",
  "apps/web/components/task/dockview-panel-content.tsx",
  "apps/web/components/task/mobile/session-mobile-layout.tsx",
  "apps/web/components/task/chat/subagents/agents-panel.tsx",
  "apps/web/components/task/chat/subagents/agents-panel.test.tsx",
  "apps/web/components/task/chat/subagents/agent-list.tsx",
  "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
  "apps/web/components/task/dockview-agents-panel-sync.ts",
  "apps/web/components/task/dockview-agents-panel-sync.test.tsx",
  "apps/web/components/task/dockview-desktop-layout.tsx",
  "apps/web/components/task/dockview-add-panel-items.tsx",
  "apps/web/components/task/dockview-add-panel-items.test.tsx",
  "apps/web/lib/local-storage.ts",
  "apps/web/src/locales/en/task.json",
  "apps/web/src/locales/fr/task.json",
  "apps/web/src/locales/ja/task.json",
  "apps/web/src/locales/ko/task.json",
  "apps/web/src/locales/pseudo/task.json",
  "apps/web/src/locales/pt-pt/task.json",
  "apps/web/src/locales/zh-cn/task.json",
  "apps/web/src/locales/zh-hk/task.json",
  "apps/web/src/locales/zh-tw/task.json",
  "apps/web/components/task/mobile/mobile-plugin-panel-lifecycle.ts",
  "apps/web/components/task/mobile/mobile-task-view-switcher.tsx",
  "apps/web/components/task/mobile/mobile-task-view-switcher.test.tsx",
  "apps/web/components/task/mobile/plugin-panel-picker.tsx",
  "apps/web/components/task/mobile/plugin-panel-picker.test.tsx",
  "apps/web/components/task/mobile/session-mobile-layout.test.tsx",
  "apps/web/lib/agents-panel-storage.ts",
  "apps/web/lib/local-storage.test.ts",
  "apps/web/lib/state/dockview-agents-panel.test.ts",
  "apps/web/lib/state/dockview-store.ts",
  "apps/web/lib/state/slices/ui/types.ts",
  "apps/web/lib/state/store-overrides.ts",
  "apps/web/scripts/vitest-reviewed-projects.json"
 ],
 "scenarios": [
  {
   "id": "panel-sync",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.4"
   ],
   "setup": "layouts with a right panel, hidden right panel, maximized panel and restore in progress",
   "action": "start agents, close the tab, start another, switch sessions, reopen",
   "expected": "tab appears inactive only when allowed, closure is kept, and only automatic tabs are removed",
   "check": "vitest dockview-agents-panel-sync tests",
   "surfaces": [
    "desktop/panel"
   ],
   "owner": "04-agents-panel"
  },
  {
   "id": "panel-list",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.2",
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.5"
   ],
   "setup": "nested, running and settled agents, then none",
   "action": "open from the panel and the phone Views menu",
   "expected": "order and nesting are correct, details open, and the empty state is shown",
   "check": "vitest agents-panel tests with rendered review",
   "surfaces": [
    "desktop/panel-list",
    "phone/list"
   ],
   "owner": "04-agents-panel"
  }
 ]
}
```

## Verification

```bash
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run components/task/dockview-agents-panel-sync.test.tsx components/task/dockview-add-panel-items.test.tsx components/task/chat/subagents)
```

## Files likely touched

- `apps/web/lib/types/subagent-run.ts`
- `apps/web/lib/api/domains/subagent-api.ts`
- `apps/web/lib/subagents/subagent-views.ts`
- `apps/web/lib/subagents/subagent-views.test.ts`
- `apps/web/hooks/domains/session/use-subagents.ts`
- `apps/web/lib/state/dockview-extra-panel-actions.ts`
- `apps/web/lib/state/layout-manager/constants.ts`
- `apps/web/lib/state/layout-manager/renderable-components.ts`
- `apps/web/components/task/dockview-shared.tsx`
- `apps/web/components/task/dockview-panel-content.tsx`
- `apps/web/components/task/mobile/session-mobile-layout.tsx`
- `apps/web/components/task/chat/subagents/agents-panel.tsx`
- `apps/web/components/task/chat/subagents/agents-panel.test.tsx`
- `apps/web/components/task/chat/subagents/agent-list.tsx`
- `apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx`
- `apps/web/components/task/dockview-agents-panel-sync.ts`
- `apps/web/components/task/dockview-agents-panel-sync.test.tsx`
- `apps/web/components/task/dockview-desktop-layout.tsx`
- `apps/web/components/task/dockview-add-panel-items.tsx`
- `apps/web/components/task/dockview-add-panel-items.test.tsx`
- `apps/web/lib/local-storage.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/components/task/mobile/mobile-plugin-panel-lifecycle.ts`
- `apps/web/components/task/mobile/mobile-task-view-switcher.tsx`
- `apps/web/components/task/mobile/mobile-task-view-switcher.test.tsx`
- `apps/web/components/task/mobile/plugin-panel-picker.tsx`
- `apps/web/components/task/mobile/plugin-panel-picker.test.tsx`
- `apps/web/components/task/mobile/session-mobile-layout.test.tsx`
- `apps/web/lib/agents-panel-storage.ts`
- `apps/web/lib/local-storage.test.ts`
- `apps/web/lib/state/dockview-agents-panel.test.ts`
- `apps/web/lib/state/dockview-store.ts`
- `apps/web/lib/state/slices/ui/types.ts`
- `apps/web/lib/state/store-overrides.ts`
- `apps/web/scripts/vitest-reviewed-projects.json`

## Dependencies

03-combined-chip

## Risks

- Most likely consequential failure: recording a programmatic close during a session switch as a user closure. The sync scenario covers it.
- The existing chat tab is titled Agent, which is close to Agents. Check legibility in the rendered review.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/subagent-navigation.md)
- [System design](../../specs/agents/system-design/subagent-navigation.md)

## Results

```json
[
  {
    "id": "panel-sync",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "33acae2505234e4f74eddf873c0e785d9c0a62890c12d41dbb4bb74caad9e632",
    "observed": "Panel sync tests passed for hidden, maximized and restoring layouts, user closure and session switches.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt",
      ".kandev/proof/subnav-e2e-desktop.txt"
    ],
    "review": {
      "desktop/panel": {
        "capture": ".kandev/proof/subnav-desktop-panel.png",
        "simplicity": "One tab in the existing right group.",
        "simplicity_verdict": "pass",
        "visual": "The tab appears beside Files and Changes. Narrow columns shorten all tab labels, as the shared tab theme already does.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-e2e-desktop.txt": "67c7cdadfe266a938b82c0f556fb4af233631f5ad20f64b04e8aa8272c7e24a2",
      ".kandev/proof/subnav-desktop-panel.png": "d0762a15577e9faacb2f81db95758e304356516c366ca16ec5811ea9ac974e85"
    },
    "verdict": "pass"
  },
  {
    "id": "panel-list",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "33acae2505234e4f74eddf873c0e785d9c0a62890c12d41dbb4bb74caad9e632",
    "observed": "Panel list tests passed for order, nesting, details and the empty state.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt",
      ".kandev/proof/subnav-e2e-desktop.txt",
      ".kandev/proof/subnav-e2e-mobile.txt"
    ],
    "review": {
      "desktop/panel-list": {
        "capture": ".kandev/proof/subnav-desktop-panel.png",
        "simplicity": "A plain list without extra chrome.",
        "simplicity_verdict": "pass",
        "visual": "State, title, status and duration stay readable in the narrow column.",
        "visual_verdict": "pass"
      },
      "phone/list": {
        "capture": ".kandev/proof/subnav-phone-list.png",
        "simplicity": "The same list opened from Views.",
        "simplicity_verdict": "pass",
        "visual": "Rows are touch sized and nested agents are indented.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-e2e-desktop.txt": "67c7cdadfe266a938b82c0f556fb4af233631f5ad20f64b04e8aa8272c7e24a2",
      ".kandev/proof/subnav-e2e-mobile.txt": "c840047b1648f493b4ed6b3127628df360741bd4ce63ef29b3582a5947a91c28",
      ".kandev/proof/subnav-desktop-panel.png": "d0762a15577e9faacb2f81db95758e304356516c366ca16ec5811ea9ac974e85",
      ".kandev/proof/subnav-phone-list.png": "7a1c6e4cb51a8d12725f7005fdfb95541e861126f033306e4744b95c0c0fc06b"
    },
    "verdict": "pass"
  }
]
```
