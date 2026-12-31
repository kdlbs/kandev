---
id: "01-navigation-data"
specification_version: 1
title: "Stable, shared navigation data"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-001
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-002
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-001.2
  - AC-PLATFORM-IDLE-LIVE-UPDATES-001.3
  - AC-PLATFORM-IDLE-LIVE-UPDATES-001.4
  - AC-PLATFORM-IDLE-LIVE-UPDATES-002.1
  - AC-PLATFORM-IDLE-LIVE-UPDATES-002.2
  - AC-PLATFORM-IDLE-LIVE-UPDATES-002.3
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 01: Stable, shared navigation data

## Summary

Stop pinned canvases and automations from flashing on each refresh. Give each navigation surface one automation data owner, and remove the redundant canvas timer.

## In scope

- Keep rows and activity during a background refresh and after a failure.
- Pass definitions and summaries from `useSidebarLayoutNavigation` to the desktop and phone automation sections.
- Skip `useLiveRefresh` ticks in hidden documents and add `useReconnectRefresh`.
- Remove the canvas interval, except after a failed read.

## Out of scope

- Removing the idle automation timer. Task 02 does that after the event exists.
- The run list and detail page data hooks, apart from the shared hidden-document rule.

## Acceptance

- A pending refresh changes no pinned label, link, or activity state.
- One refresh sends one automation list request and one summary request for each navigation surface.
- Existing workspace isolation and request ordering tests still pass.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/specs/ui/requirements/sidebar-customization.md",
  "docs/specs/ui/system-design/sidebar-customization.md",
  "apps/web/hooks/use-reconnect-refresh.ts",
  "apps/web/hooks/use-reconnect-refresh.test.ts",
  "apps/web/hooks/domains/sidebar/use-sidebar-shortcut-catalog.ts",
  "apps/web/hooks/domains/sidebar/use-sidebar-shortcut-catalog.test.ts",
  "apps/web/hooks/domains/sidebar/use-shortcut-activity.ts",
  "apps/web/hooks/domains/sidebar/use-shortcut-activity.test.ts",
  "apps/web/hooks/domains/sidebar/use-sidebar-layout-navigation.ts",
  "apps/web/components/runs/use-live-refresh.ts",
  "apps/web/components/runs/use-live-refresh.test.ts",
  "apps/web/components/runs/use-workspace-automations.ts",
  "apps/web/components/runs/use-workspace-automations.test.ts",
  "apps/web/components/runs/use-automation-summaries.ts",
  "apps/web/components/runs/use-automation-summaries.test.ts",
  "apps/web/components/app-sidebar/sidebar-layout-navigation.tsx",
  "apps/web/components/app-sidebar/sections/automations-section.tsx",
  "apps/web/components/app-sidebar/sections/automations-section.test.tsx",
  "apps/web/components/app-sidebar/automation-definition-refresh.integration.test.tsx",
  "apps/web/components/navigation/mobile-automations-section.tsx",
  "apps/web/components/navigation/mobile-automations-section.test.tsx",
  "apps/web/components/navigation/mobile-sidebar-layout-navigation.tsx",
  "apps/web/components/app-sidebar/app-sidebar.tsx",
  "apps/web/components/app-sidebar/sidebar-layout-navigation.test.tsx",
  "apps/web/components/navigation/app-nav-sheet.tsx",
  "apps/web/components/navigation/mobile-automation-row.tsx",
  "apps/web/components/navigation/mobile-automation-row.test.tsx",
  "apps/web/hooks/domains/sidebar/use-sidebar-layout-navigation.test.ts"
 ],
 "scenarios": [
  {
   "id": "retained-refresh",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-002.1",
    "AC-PLATFORM-IDLE-LIVE-UPDATES-002.3"
   ],
   "owner": "01-navigation-data",
   "setup": "load one pinned canvas and one running automation, then hold the next responses",
   "action": "run a refresh, then switch workspace",
   "expected": "both pins keep their state while pending, and no old item shows after the switch",
   "check": "Vitest hooks with deferred responses",
   "surfaces": []
  },
  {
   "id": "failed-refresh",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-002.2"
   ],
   "owner": "01-navigation-data",
   "setup": "load the lists, then fail the next read",
   "action": "advance the timer by ten seconds and succeed",
   "expected": "lists stay, activity is unknown, and the retry restores it",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "single-owner",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-001.4"
   ],
   "owner": "01-navigation-data",
   "setup": "mount the sidebar with the automation section expanded and one pin",
   "action": "run one refresh",
   "expected": "one list request and one summary request are sent",
   "check": "Vitest integration test",
   "surfaces": []
  },
  {
   "id": "hidden-reconnect",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-001.2",
    "AC-PLATFORM-IDLE-LIVE-UPDATES-001.3"
   ],
   "owner": "01-navigation-data",
   "setup": "mount the surface and hide the document",
   "action": "advance 60 seconds, show the document, then drop and restore the connection",
   "expected": "no request while hidden and one recovery read for each return",
   "check": "Vitest with fake timers",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)
```

## Files likely touched

- `apps/web/hooks/use-reconnect-refresh.ts`
- `apps/web/hooks/use-reconnect-refresh.test.ts`
- `apps/web/hooks/domains/sidebar/use-sidebar-shortcut-catalog.ts`
- `apps/web/hooks/domains/sidebar/use-sidebar-shortcut-catalog.test.ts`
- `apps/web/hooks/domains/sidebar/use-shortcut-activity.ts`
- `apps/web/hooks/domains/sidebar/use-shortcut-activity.test.ts`
- `apps/web/hooks/domains/sidebar/use-sidebar-layout-navigation.ts`
- `apps/web/components/runs/use-live-refresh.ts`
- `apps/web/components/runs/use-live-refresh.test.ts`
- `apps/web/components/runs/use-workspace-automations.ts`
- `apps/web/components/runs/use-workspace-automations.test.ts`
- `apps/web/components/runs/use-automation-summaries.ts`
- `apps/web/components/runs/use-automation-summaries.test.ts`
- `apps/web/components/app-sidebar/sidebar-layout-navigation.tsx`
- `apps/web/components/app-sidebar/sections/automations-section.tsx`
- `apps/web/components/app-sidebar/sections/automations-section.test.tsx`
- `apps/web/components/app-sidebar/automation-definition-refresh.integration.test.tsx`
- `apps/web/components/navigation/mobile-automations-section.tsx`
- `apps/web/components/navigation/mobile-automations-section.test.tsx`
- `apps/web/components/navigation/mobile-sidebar-layout-navigation.tsx`

## Dependencies

None.

## Risks

- Other callers of `useWorkspaceAutomations` can depend on `loading` during a refresh. Check the run list page and settings editor.
- `use-sidebar-shortcut-catalog.test.ts` mocks both refresh hooks, so it cannot see this bug today. The new test must use the real ones.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md): Refresh hooks, Navigation data owner, Retained data.
- `use-foreground-refresh.ts` for the hook pattern.

## Results

Implemented in the working tree and verified with the Task 01 Vitest command
(54 files, 557 tests passed), caller suites for the runs list, automation detail,
and settings sidebar editor (5 files, 72 tests passed), `pnpm run typecheck`, and
oxlint on the changed web files. The first red run preserved 9 failing regression
tests covering retained data, hidden refresh ticks, reconnect reads, and shortcut
activity stability. Ready for review; no commit or publication performed.

Step 2 final-tree verification: exact Task 01 install and Vitest command passed
(54 files, 570 tests); the broad web unit suites for the changed areas passed
(340 files, 3,465 tests); `pnpm run typecheck`, oxlint on all 72 changed/new web
files, source format check, and `pnpm run i18n:check` passed.

```json
[
 {
  "id": "retained-refresh",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "cb9d619001c413331b262302c983dc195a8b9960c2e6dac133cd9670a0415b9b",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): deferred-response tests keep pinned canvas/automation rows and last activity while a refresh is pending, and drop prior-workspace items on switch.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log": "930727a108c37a7ffeb048dd0f9896367b534f45467ae0976df33a3b4ddb405d"
  },
  "verdict": "pass"
 },
 {
  "id": "failed-refresh",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "cb9d619001c413331b262302c983dc195a8b9960c2e6dac133cd9670a0415b9b",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): failed reads retain the loaded lists, report unknown activity, and restore data after the ten-second retry succeeds.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log": "930727a108c37a7ffeb048dd0f9896367b534f45467ae0976df33a3b4ddb405d"
  },
  "verdict": "pass"
 },
 {
  "id": "single-owner",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "cb9d619001c413331b262302c983dc195a8b9960c2e6dac133cd9670a0415b9b",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): the sidebar integration test asserts one automation list request and one summary request per refresh from the shared navigation owner.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log": "930727a108c37a7ffeb048dd0f9896367b534f45467ae0976df33a3b4ddb405d"
  },
  "verdict": "pass"
 },
 {
  "id": "hidden-reconnect",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "cb9d619001c413331b262302c983dc195a8b9960c2e6dac133cd9670a0415b9b",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): hidden-document ticks send no requests, and foreground return plus reconnect each trigger one recovery read.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest.log": "930727a108c37a7ffeb048dd0f9896367b534f45467ae0976df33a3b4ddb405d"
  },
  "verdict": "pass"
 },
 {
  "id": "retained-refresh",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "e848532e4380c39d8c4eef7f02135e0bbd6f0824cf32b85c87e02c70a5ce355e",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): deferred-response tests keep pinned canvas/automation rows and last activity while a refresh is pending, and drop prior-workspace items on switch.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log": "fc2be0b8094238c375444b07edf7fd96560d4bf4875cef0544350b75ecac1d7a"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "failed-refresh",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "e848532e4380c39d8c4eef7f02135e0bbd6f0824cf32b85c87e02c70a5ce355e",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): failed reads retain the loaded lists, report unknown activity, and restore data after the ten-second retry succeeds.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log": "fc2be0b8094238c375444b07edf7fd96560d4bf4875cef0544350b75ecac1d7a"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "single-owner",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "e848532e4380c39d8c4eef7f02135e0bbd6f0824cf32b85c87e02c70a5ce355e",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): the sidebar integration test asserts one automation list request and one summary request per refresh from the shared navigation owner.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log": "fc2be0b8094238c375444b07edf7fd96560d4bf4875cef0544350b75ecac1d7a"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "hidden-reconnect",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "e848532e4380c39d8c4eef7f02135e0bbd6f0824cf32b85c87e02c70a5ce355e",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "Vitest passed (54 files, 570 tests): hidden-document ticks send no requests, and foreground return plus reconnect each trigger one recovery read.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r2.log": "fc2be0b8094238c375444b07edf7fd96560d4bf4875cef0544350b75ecac1d7a"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "retained-refresh",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "278d10e108d6c7c60ad737475b8d89ff7323e2a453cbbc173d31d542bb7235b8",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "54 files and 570 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log": "66304ae03faa1f2a4b9645dd31863b9606c8e652c23883854d77296d2c02bb2e"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "failed-refresh",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "278d10e108d6c7c60ad737475b8d89ff7323e2a453cbbc173d31d542bb7235b8",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "54 files and 570 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log": "66304ae03faa1f2a4b9645dd31863b9606c8e652c23883854d77296d2c02bb2e"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "single-owner",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "278d10e108d6c7c60ad737475b8d89ff7323e2a453cbbc173d31d542bb7235b8",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "54 files and 570 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log": "66304ae03faa1f2a4b9645dd31863b9606c8e652c23883854d77296d2c02bb2e"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "hidden-reconnect",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "278d10e108d6c7c60ad737475b8d89ff7323e2a453cbbc173d31d542bb7235b8",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run hooks/domains/sidebar/ hooks/use-reconnect-refresh.test.ts components/runs/use-live-refresh.test.ts components/runs/use-workspace-automations.test.ts components/runs/use-automation-summaries.test.ts components/app-sidebar/ components/navigation/)",
  "observed": "54 files and 570 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task01-vitest-r3.log": "66304ae03faa1f2a4b9645dd31863b9606c8e652c23883854d77296d2c02bb2e"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 }
]
```
