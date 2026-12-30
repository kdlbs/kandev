---
id: "01-resolver"
specification_version: 1
title: "One Home resolver"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-001
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-001.1
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 01 · One Home resolver (1A)

## Summary

Consolidate existing destination policy without changing behavior. Register Kanban alone and keep Office compatibility within the resolver.

## In scope

1. Write characterization tests against existing public helpers and consumer behavior first. Establish a passing baseline before touching production code. Cover all three startup choices, remembered listings, encoded IDs, missing workspace, Office flag and binding combinations, explicit links and Back.
2. Centralize policy in lib/navigation/workspace-home.ts with the Kanban declaration in lib/navigation/workspace-apps.ts. Keep existing exports as thin delegates where useful. Keep route parsing, side effects and rendering outside the pure decision.
3. Convert or verify delegation for every input below. In particular preserve brand and primary Home, workspace picker cookie writes, palette's unscoped overview exception, valid footer and settings returns, phone task bar, page topbar override, Home affordance, task load errors, local and remote removal, Office deletion fallback, startup and unknown routes after plugin resolution. Keep explicit board view and graph commands separate from Home.

## Out of scope

Settings, storage, toggles, boot optimizations, new UI, new copy and Office registration.

## Acceptance

- Exact destinations, history behavior and first-run behavior match the passing baseline.
- Every Home decision reaches one policy. Wrappers and consumers contain no second app-selection branch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/lib/navigation/workspace-home.ts",
    "apps/web/lib/navigation/core-destinations.ts",
    "apps/web/lib/startup-page.ts",
    "apps/web/app/page-client.tsx",
    "apps/web/src/spa-routes.tsx",
    "apps/web/src/kanban-route.tsx",
    "apps/web/components/app-sidebar/app-sidebar-header.tsx",
    "apps/web/components/app-sidebar/app-sidebar-primary-nav.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-navigation.ts",
    "apps/web/components/app-sidebar/app-sidebar-footer.tsx",
    "apps/web/components/settings/settings-close-button.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.tsx",
    "apps/web/components/page-topbar.tsx",
    "apps/web/components/task/task-page-content.tsx",
    "apps/web/components/task/task-load-progress-state.tsx",
    "apps/web/hooks/use-home-affordance.ts",
    "apps/web/hooks/use-task-removal.ts",
    "apps/web/hooks/task-removal-coordinator.ts",
    "apps/web/lib/ws/handlers/task-lifecycle-side-effects.ts",
    "apps/web/app/office/workspace/settings/components/danger-zone-section.tsx",
    "apps/web/lib/navigation/workspace-home.test.ts",
    "apps/web/lib/navigation/core-destinations.test.ts",
    "apps/web/lib/startup-page.test.ts",
    "apps/web/src/spa-routes.plugin.test.tsx",
    "apps/web/src/spa-routes.workspace.test.tsx",
    "apps/web/app/page-client.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-navigation.test.ts",
    "apps/web/src/kanban-route-startup.test.tsx",
    "apps/web/src/kanban-route.test.ts",
    "apps/web/components/settings/settings-navigation-provider.test.tsx",
    "apps/web/lib/navigation/resolve-destinations.test.ts",
    "apps/web/lib/ws/handlers/tasks.deleted.test.ts",
    "apps/web/hooks/use-task-removal.test.ts",
    "apps/web/hooks/use-task-removal-coordinator.test.ts",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-footer.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-header.test.tsx",
    "apps/web/components/page-topbar.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-primary-nav.test.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx",
    "apps/web/components/task/task-load-progress-state.test.tsx",
    "apps/web/components/task/task-page-content.test.tsx",
    "apps/web/hooks/use-home-affordance.test.ts",
    "apps/web/app/office/workspace/settings/components/danger-zone-section.test.ts",
    "apps/web/app/tasks/tasks-workspace-error.tsx",
    "apps/web/components/settings/canvas-host-frame.tsx",
    "apps/web/components/settings/settings-layout-client.tsx",
    "apps/web/src/spa-route-chrome.tsx",
    "apps/web/e2e/tests/settings/startup-page.spec.ts",
    "apps/web/e2e/tests/settings/mobile-startup-page.spec.ts",
    "apps/web/e2e/tests/settings/startup-page-helpers.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/backend/internal/backendapp/boot_state.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/backendapp/workspace_apps_test.go",
    "apps/web/lib/plugins/plugin-context-api.ts",
    "apps/web/lib/plugins/use-plugin-task-creation-context.ts",
    "apps/web/components/app-sidebar/app-sidebar-new-task-item.tsx",
    "apps/web/components/app-sidebar/sidebar-layout-navigation.tsx",
    "apps/web/lib/sidebar/layout-types.ts",
    "apps/web/hooks/domains/sidebar/use-sidebar-layout-navigation.ts"
  ],
  "scenarios": [
    {
      "id": "defaults",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "01-resolver",
      "setup": "Unmodified ordinary, Office and unresolved workspace fixtures with all startup choices",
      "action": "Pin every consumer listed below before migration and replay after each change",
      "expected": "Identical encoded destinations, selection, return precedence and push or replace behavior",
      "check": "Vitest workspace-home.test.ts defaults plus consumer suites below. Compare baseline and final results.",
      "surfaces": []
    },
    {
      "id": "fallback",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "01-resolver",
      "setup": "Plugin, unknown path, task and session hints, remembered listing and last task",
      "action": "Resolve cold and client navigation with and without explicit hints",
      "expected": "Plugin and detail win. Unknown paths retain the existing fallback. No extra history entry or automatic resume on explicit Home.",
      "check": "Vitest startup-page.test.ts fallback and spa-routes.plugin.test.tsx",
      "surfaces": []
    },
    {
      "id": "startup",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "01-resolver",
      "setup": "Existing startup-page Playwright fixtures",
      "action": "Run unchanged desktop and phone flows before and after the migration",
      "expected": "Same Home and startup destinations and no visible changes",
      "check": "Compare existing managed startup-page suites below, including focus and phone navigation.",
      "surfaces": [
        "desktop/startup",
        "phone/startup"
      ]
    }
  ]
}
```

## Verification

A common failure is resuming a recent task on explicit Home or changing the workspace-less palette URL. Assert exact href and history operations. Run the tests on both sides of the migration. Inspect each remaining direct builder call and document why it represents an explicit destination. Include additional consumer suites in inputs when added.

```bash
set -e
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web pretest
pnpm --dir apps/web exec vitest run \
  lib/navigation/workspace-home.test.ts lib/navigation/core-destinations.test.ts \
  lib/startup-page.test.ts src/spa-routes.plugin.test.tsx src/spa-routes.workspace.test.tsx \
  app/page-client.test.tsx components/app-sidebar/app-sidebar-workspace-navigation.test.ts \
  src/kanban-route-startup.test.tsx src/kanban-route.test.ts \
  components/settings/settings-navigation-provider.test.tsx \
  lib/navigation/resolve-destinations.test.ts lib/ws/handlers/tasks.deleted.test.ts \
  hooks/use-task-removal.test.ts hooks/use-task-removal-coordinator.test.ts \
  components/app-sidebar/app-sidebar-workspace-picker.test.tsx \
  components/app-sidebar/app-sidebar-footer.test.tsx \
  components/app-sidebar/app-sidebar-header.test.tsx components/page-topbar.test.tsx \
  components/app-sidebar/app-sidebar-primary-nav.test.tsx \
  components/task/mobile/session-mobile-top-bar.test.tsx \
  components/task/task-load-progress-state.test.tsx components/task/task-page-content.test.tsx \
  hooks/use-home-affordance.test.ts \
  app/office/workspace/settings/components/danger-zone-section.test.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/startup-page.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-startup-page.spec.ts
rg -n 'linkToTaskOverview|workspaceHomeHref|homeDestinationHref|resolveHomeHref|resolveStartup|resolveKanbanRoute' apps/web -g '*.ts' -g '*.tsx' -g '!*.test.*'
git diff --check
```

## Files likely touched

- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/lib/navigation/workspace-home.ts`
- `apps/web/lib/navigation/core-destinations.ts`
- `apps/web/lib/startup-page.ts`
- `apps/web/app/page-client.tsx`
- `apps/web/src/spa-routes.tsx`
- `apps/web/src/kanban-route.tsx`
- `apps/web/components/app-sidebar/app-sidebar-header.tsx`
- `apps/web/components/app-sidebar/app-sidebar-primary-nav.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-navigation.ts`
- `apps/web/components/app-sidebar/app-sidebar-footer.tsx`
- `apps/web/components/settings/settings-close-button.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.tsx`
- `apps/web/components/page-topbar.tsx`
- `apps/web/components/task/task-page-content.tsx`
- `apps/web/components/task/task-load-progress-state.tsx`
- `apps/web/hooks/use-home-affordance.ts`
- `apps/web/hooks/use-task-removal.ts`
- `apps/web/hooks/task-removal-coordinator.ts`
- `apps/web/lib/ws/handlers/task-lifecycle-side-effects.ts`
- `apps/web/app/office/workspace/settings/components/danger-zone-section.tsx`
- `apps/web/lib/navigation/workspace-home.test.ts`
- `apps/web/lib/navigation/core-destinations.test.ts`
- `apps/web/lib/startup-page.test.ts`
- `apps/web/src/spa-routes.plugin.test.tsx`
- `apps/web/src/spa-routes.workspace.test.tsx`
- `apps/web/app/page-client.test.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-navigation.test.ts`

## Dependencies

None.

## Risks

Explicit overview, bare startup and a return URL currently have different precedence. Collapsing them into one unconditional href changes behavior.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), AC-UI-WORKSPACE-APPS-001.1 compatibility clause and existing navigation fixtures.

## Results

The characterization baseline was `624861e69bfa64eabb522489700758c21cb27591`. Production navigation
changed in `6c21bf624fc612c0c0c3e965d912376fd3947770`. The command block above reproduces the focused
Vitest and managed desktop and phone startup checks. The candidate browser
runs used checked host build reuse and saved captures outside the checkout.
Changed-file formatting, lint and `git diff --check` passed.

The remaining direct overview builders serve explicit destinations.
`homepage-commands.tsx` requests a Kanban or Pipeline view.
`view-navigation.ts` handles deliberate view switches and listing history
scope changes. `use-kanban-actions.ts` changes the board's workspace or
workflow scope. `use-open-task-graph.ts` gives the board an explicit task to
focus. Office setup completion and the Office Tasks return remain explicit
Office routes. Bare-root entry links still apply the existing startup policy.

```json
[
  {
    "id": "defaults",
    "attempt": 1,
    "revision": "6c21bf624fc612c0c0c3e965d912376fd3947770",
    "digest": "376fa72018b910d95a361bd98bf1e254577590982254b14bb6addba721162200",
    "verdict": "pass",
    "observed": "Identical exact Home defaults, palette links, settings returns and workspace selection across 327 focused cases before and after the migration. An additional 94 adjacent cases passed on the candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-vitest-complete.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-vitest.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/adjacent-vitest.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/candidate-commit.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/format-check.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/home-callsite-audit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-vitest-complete.log": "e666f75b28e8a0b88a583ce77d2fff212fa3d5070cf45b55af3bb0379a0f0e1b",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-vitest.log": "dd859be3c3e564745e2ff7ea88063e8ee0f1ef43f6b1d54ddfa55f0459598536",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/adjacent-vitest.log": "f1d319b87e3102f09e72bc881a7d8d855a77f18c4727e361911b311ef802d6aa",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/candidate-commit.log": "0a97f602e801a2afd7bc66753640a6023beb2440d47436e839278c3eccf1924e",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/format-check.log": "b01ac503a700baf16125ffc0340392653038e89859d988d21a520d908c2185b6",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/home-callsite-audit.log": "014d68c7025d3e9ea74f34ebd20493170c44af3d10f522950fc51107914b458a"
    }
  },
  {
    "id": "fallback",
    "attempt": 1,
    "revision": "6c21bf624fc612c0c0c3e965d912376fd3947770",
    "digest": "376fa72018b910d95a361bd98bf1e254577590982254b14bb6addba721162200",
    "verdict": "pass",
    "observed": "The focused replay preserved plugin precedence, explicit route hints, legacy Office startup, remembered listing, last-task startup and task-removal history.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-vitest-complete.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-vitest.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-vitest-complete.log": "e666f75b28e8a0b88a583ce77d2fff212fa3d5070cf45b55af3bb0379a0f0e1b",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-vitest.log": "dd859be3c3e564745e2ff7ea88063e8ee0f1ef43f6b1d54ddfa55f0459598536"
    }
  },
  {
    "id": "startup",
    "attempt": 1,
    "revision": "6c21bf624fc612c0c0c3e965d912376fd3947770",
    "digest": "376fa72018b910d95a361bd98bf1e254577590982254b14bb6addba721162200",
    "verdict": "pass",
    "observed": "The unchanged managed startup suites passed on both revisions with 6 desktop and 3 phone cases. Production Vite build and frontend typecheck passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-desktop-full.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-phone-full.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-desktop.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-phone.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/typecheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-desktop-full.log": "9ae3fb1a377ae436db611f3a02952f6e2779313a31b03696cbfd0199e30ab336",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/baseline-phone-full.log": "1b09ad6f810cc16854335a50a47a265921182cfc0a47130e1f606f84beb4f41b",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-desktop.log": "b485a6aab9dd4000a4ac5b3b96578c0aaaa29455f545c3a7fd8f39e349459848",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-phone.log": "69ff6bf1f4f37941f19049aa27b61da1c2c017d856acf407232d824d0e32ae4d",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/typecheck.log": "f7079e27f6241d05030c248a7b2aa2df81f4e67310265aa0e6f9e80ef70ab28a",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/desktop-startup.png": "df77130aa01aec3a5ad5b0967b82f42275a7f3d9d3c8a626888a013170c455fa",
      "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-phone-media/settings-mobile-startup-pa-e2bbd-turns-Home-after-using-List-mobile-chrome/threads-home-deck-phone.png": "71abeb8f764b6b99dc8cdc30e622f98eb3876dd3df3d9e335a90b30b19ddade6"
    },
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/desktop-startup.png",
        "simplicity": "The sidebar and listing controls expose the same actions after selecting the second workspace.",
        "simplicity_verdict": "pass",
        "visual": "The existing Threads layout retains its sidebar, header and empty-state hierarchy.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1a.LEdGriJ7/final-phone-media/settings-mobile-startup-pa-e2bbd-turns-Home-after-using-List-mobile-chrome/threads-home-deck-phone.png",
        "simplicity": "The phone menu returns to the selected workspace's Threads listing after List.",
        "simplicity_verdict": "pass",
        "visual": "The phone Threads capture is byte-identical to the baseline. Its header and menu stay visible above the empty state.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 2,
    "revision": "34e20da5f4786a7830ad6388c87e877a00c3b69a",
    "digest": "e506ee4a5e20c4098e3d278e9ec344e947c0ce0918c1de3022d177919bc9058d",
    "verdict": "pass",
    "observed": "The original 327 focused cases passed again against the Task 02 candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r6.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r6.log": "e6fbb8cd785feff0d95ec44160deb46435097105fb10b02a2dbca57304309e01"
    },
    "resolution": "Replayed the compatibility suite after Task 02 changed shared inputs."
  },
  {
    "id": "fallback",
    "attempt": 2,
    "revision": "34e20da5f4786a7830ad6388c87e877a00c3b69a",
    "digest": "e506ee4a5e20c4098e3d278e9ec344e947c0ce0918c1de3022d177919bc9058d",
    "verdict": "pass",
    "observed": "The original 327 focused cases passed again against the Task 02 candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r6.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r6.log": "e6fbb8cd785feff0d95ec44160deb46435097105fb10b02a2dbca57304309e01"
    },
    "resolution": "Replayed the compatibility suite after Task 02 changed shared inputs."
  },
  {
    "id": "startup",
    "attempt": 2,
    "revision": "34e20da5f4786a7830ad6388c87e877a00c3b69a",
    "digest": "e506ee4a5e20c4098e3d278e9ec344e947c0ce0918c1de3022d177919bc9058d",
    "verdict": "pass",
    "observed": "The original six desktop and three phone startup cases still pass with Kanban enabled. The restore journeys also confirm the saved Threads preference.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r6.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r6.log": "e6fbb8cd785feff0d95ec44160deb46435097105fb10b02a2dbca57304309e01",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log": "2a777281f93a2e79642d0d42915a8ab44c31540f086d7dd1371a856b5810cc43",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log": "62e8c5ba73237251f10e8174c8674424a3557adc70b9fe5ec7feb0d3fd5e8f92",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "resolution": "Replayed the compatibility suite after Task 02 changed shared inputs.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home reaches Threads after the existing preference is restored.",
        "simplicity_verdict": "pass",
        "visual": "The desktop Threads header, sidebar and listing controls stay in their usual positions.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home reaches the saved Threads listing from a phone workspace.",
        "simplicity_verdict": "pass",
        "visual": "The Threads header and menu remain visible at phone width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 3,
    "revision": "e2cb7efb90dd0be1ce785d67e4336c3813548b66",
    "digest": "5bcfaabac71020303cf346313f9465bf37fd771fe7c60e32ca14ab5b33bcd924",
    "verdict": "pass",
    "observed": "The original 327 focused cases passed again against the Task 02 candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r8.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r8.log": "0daf4310640bcd3424c5d1fc0240c88f3ccfd6c51ce7aef36369c968b7243f3b"
    },
    "resolution": "Replayed the compatibility suite after Task 02 changed shared inputs."
  },
  {
    "id": "fallback",
    "attempt": 3,
    "revision": "e2cb7efb90dd0be1ce785d67e4336c3813548b66",
    "digest": "5bcfaabac71020303cf346313f9465bf37fd771fe7c60e32ca14ab5b33bcd924",
    "verdict": "pass",
    "observed": "The original 327 focused cases passed again against the Task 02 candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r8.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r8.log": "0daf4310640bcd3424c5d1fc0240c88f3ccfd6c51ce7aef36369c968b7243f3b"
    },
    "resolution": "Replayed the compatibility suite after Task 02 changed shared inputs."
  },
  {
    "id": "startup",
    "attempt": 3,
    "revision": "e2cb7efb90dd0be1ce785d67e4336c3813548b66",
    "digest": "5bcfaabac71020303cf346313f9465bf37fd771fe7c60e32ca14ab5b33bcd924",
    "verdict": "pass",
    "observed": "The original six desktop and three phone startup cases still pass with Kanban enabled. The restore journeys also confirm the saved Threads preference.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r8.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-apps-1b/1a-final-r8.log": "0daf4310640bcd3424c5d1fc0240c88f3ccfd6c51ce7aef36369c968b7243f3b",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log": "aa06c067525158abb423d99269cb8c3d1a73f5452de09f5342cdaf4cf7629459",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log": "386227196597ac43e409c25f1f5f8489704e3aee4a497ee4f3dcdbe9a12ec203",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "resolution": "Replayed the compatibility suite after Task 02 changed shared inputs.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home reaches Threads after the existing preference is restored.",
        "simplicity_verdict": "pass",
        "visual": "The desktop Threads header, sidebar and listing controls stay in their usual positions.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home reaches the saved Threads listing from a phone workspace.",
        "simplicity_verdict": "pass",
        "visual": "The Threads header and menu remain visible at phone width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 4,
    "revision": "906836a64e8bca288a284e75a908cefb4eeaab04",
    "digest": "09966632e0c3936cbc6aa557f5709b5fe77905e419fcfe81fd867227f4fa0027",
    "verdict": "pass",
    "observed": "All 327 inherited focused cases and all six desktop and three phone startup cases passed on the reviewed candidate.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-01-review-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-01-review-replay.md": "26a3c0043ffbc819fe83c5ca0b17f32a90ac0fa0db88e1fd87be949c243831ad"
    },
    "resolution": "Reran the affected checks after the shared review corrections."
  },
  {
    "id": "fallback",
    "attempt": 4,
    "revision": "906836a64e8bca288a284e75a908cefb4eeaab04",
    "digest": "09966632e0c3936cbc6aa557f5709b5fe77905e419fcfe81fd867227f4fa0027",
    "verdict": "pass",
    "observed": "All 327 inherited focused cases and all six desktop and three phone startup cases passed on the reviewed candidate.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-01-review-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-01-review-replay.md": "26a3c0043ffbc819fe83c5ca0b17f32a90ac0fa0db88e1fd87be949c243831ad"
    },
    "resolution": "Reran the affected checks after the shared review corrections."
  },
  {
    "id": "startup",
    "attempt": 4,
    "revision": "906836a64e8bca288a284e75a908cefb4eeaab04",
    "digest": "09966632e0c3936cbc6aa557f5709b5fe77905e419fcfe81fd867227f4fa0027",
    "verdict": "pass",
    "observed": "All 327 inherited focused cases and all six desktop and three phone startup cases passed on the reviewed candidate.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-01-review-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-01-review-replay.md": "26a3c0043ffbc819fe83c5ca0b17f32a90ac0fa0db88e1fd87be949c243831ad",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "resolution": "Reran the affected checks after the shared review corrections.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 5,
    "revision": "5c572ea30842965bed8395c8a34a32965bcc1756",
    "digest": "a1df1b343ef1c849bb102b24385dbab3f48ea906e4af5218c7bd450475dbb4c5",
    "verdict": "pass",
    "observed": "All 327 inherited focused cases and all six desktop and three phone startup cases passed on the reviewed candidate.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-01-visual-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-01-visual-replay.md": "cdf4af3ea428d31095c6a5d40dec7033331a16a6b8b01308b25e493adfd79d5a"
    },
    "resolution": "Replayed affected checks after the coordinator visual corrections."
  },
  {
    "id": "fallback",
    "attempt": 5,
    "revision": "5c572ea30842965bed8395c8a34a32965bcc1756",
    "digest": "a1df1b343ef1c849bb102b24385dbab3f48ea906e4af5218c7bd450475dbb4c5",
    "verdict": "pass",
    "observed": "All 327 inherited focused cases and all six desktop and three phone startup cases passed on the reviewed candidate.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-01-visual-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-01-visual-replay.md": "cdf4af3ea428d31095c6a5d40dec7033331a16a6b8b01308b25e493adfd79d5a"
    },
    "resolution": "Replayed affected checks after the coordinator visual corrections."
  },
  {
    "id": "startup",
    "attempt": 5,
    "revision": "5c572ea30842965bed8395c8a34a32965bcc1756",
    "digest": "a1df1b343ef1c849bb102b24385dbab3f48ea906e4af5218c7bd450475dbb4c5",
    "verdict": "pass",
    "observed": "All 327 inherited focused cases and all six desktop and three phone startup cases passed on the reviewed candidate.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-01-visual-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-01-visual-replay.md": "cdf4af3ea428d31095c6a5d40dec7033331a16a6b8b01308b25e493adfd79d5a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/visual-corrections/desktop-detail-attempt13/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "71fcc398b04873572f2ee693681c40bca2f4035d9e6d952c2a2bee103de6090c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/visual-corrections/phone-attempt13/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "resolution": "Replayed affected checks after the coordinator visual corrections.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/visual-corrections/desktop-detail-attempt13/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/visual-corrections/phone-attempt13/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 6,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "684484e04ceab0c058cd3a4623adab46777dc10c258c8b03cfb11ab833104e06",
    "verdict": "pass",
    "observed": "The resolver kept the original startup destination for enabled workspaces.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1"
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "fallback",
    "attempt": 6,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "684484e04ceab0c058cd3a4623adab46777dc10c258c8b03cfb11ab833104e06",
    "verdict": "pass",
    "observed": "Explicit task links opened and returning Home kept the selected workspace.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1"
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "startup",
    "attempt": 6,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "684484e04ceab0c058cd3a4623adab46777dc10c258c8b03cfb11ab833104e06",
    "verdict": "pass",
    "observed": "The desktop and phone startup cases passed, including returning to saved Threads.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "defaults",
    "attempt": 7,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "0aea72d022da4ed537b46efdcda9a5ed8dce2944e72217a1e8ab1107b36cb1e2",
    "verdict": "pass",
    "observed": "The resolver kept the Kanban default and respected explicit workspace preferences.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee"
    },
    "resolution": "Rechecked on the integrated Home branch after the shared route, tests and documentation changed."
  },
  {
    "id": "fallback",
    "attempt": 7,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "0aea72d022da4ed537b46efdcda9a5ed8dce2944e72217a1e8ab1107b36cb1e2",
    "verdict": "pass",
    "observed": "Resolver and startup tests preserved the saved landing view and fallback route.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee"
    },
    "resolution": "Rechecked on the integrated Home branch after the shared route, tests and documentation changed."
  },
  {
    "id": "startup",
    "attempt": 7,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "0aea72d022da4ed537b46efdcda9a5ed8dce2944e72217a1e8ab1107b36cb1e2",
    "verdict": "pass",
    "observed": "The desktop and phone startup journeys passed. Restoring Kanban brought back the saved listing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay.log": "5df1c2bb2e5c29a7ae795d5197342725f23c74ca93a3e38b28ce72d9ca324f4e",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "e19a750c0e5bdfa05cff112a77b43b0df4fc57cc9689c3311d4a2ab60d136cc6"
    },
    "resolution": "Rechecked on the integrated Home branch after the shared route, tests and documentation changed.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 8,
    "revision": "0e6a3396753762c2fe90af5935cfd2e641915f6e",
    "digest": "9420e5b845eeaf32850ca9f0b8927841457cda6147fc05e2b0a16417707b4b9b",
    "verdict": "pass",
    "observed": "The resolver kept the Kanban default and respected explicit workspace preferences.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96"
    },
    "resolution": "Rechecked the workspace journeys after fixing Home navigation during Quick Chat creation."
  },
  {
    "id": "fallback",
    "attempt": 8,
    "revision": "0e6a3396753762c2fe90af5935cfd2e641915f6e",
    "digest": "9420e5b845eeaf32850ca9f0b8927841457cda6147fc05e2b0a16417707b4b9b",
    "verdict": "pass",
    "observed": "Resolver and startup tests preserved the saved landing view and fallback route.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96"
    },
    "resolution": "Rechecked the workspace journeys after fixing Home navigation during Quick Chat creation."
  },
  {
    "id": "startup",
    "attempt": 8,
    "revision": "0e6a3396753762c2fe90af5935cfd2e641915f6e",
    "digest": "9420e5b845eeaf32850ca9f0b8927841457cda6147fc05e2b0a16417707b4b9b",
    "verdict": "pass",
    "observed": "The desktop and phone startup journeys passed. Restoring Kanban brought back the saved listing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/blank-home/follow/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "e19a750c0e5bdfa05cff112a77b43b0df4fc57cc9689c3311d4a2ab60d136cc6"
    },
    "resolution": "Rechecked the workspace journeys after fixing Home navigation during Quick Chat creation.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 9,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "05129cd51669cb2dbba25acf63b0923e42dbb9012a64078d6df448ca8c316749",
    "verdict": "pass",
    "observed": "Home resolver checks passed. The shell still makes no plugin metadata requests with Kanban enabled.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a"
    },
    "resolution": "Focused replay and verified unchanged captures from 2866b2b03be8."
  },
  {
    "id": "fallback",
    "attempt": 9,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "05129cd51669cb2dbba25acf63b0923e42dbb9012a64078d6df448ca8c316749",
    "verdict": "pass",
    "observed": "Desktop and phone retained workspace scope on unknown and disabled listing routes.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a"
    },
    "resolution": "Focused replay and verified unchanged captures from 2866b2b03be8."
  },
  {
    "id": "startup",
    "attempt": 9,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "05129cd51669cb2dbba25acf63b0923e42dbb9012a64078d6df448ca8c316749",
    "verdict": "pass",
    "observed": "Startup unit checks passed. The existing Threads restoration captures are unchanged.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "resolution": "Focused replay and verified unchanged captures from 2866b2b03be8.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "defaults",
    "attempt": 10,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "4973a70dda918fa7bf8bf2e812f5d91692a9f3cbd0ed34c6c1043809fd1cbfd4",
    "verdict": "pass",
    "observed": "Home resolver checks passed. The shell still makes no plugin metadata requests with Kanban enabled.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4"
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  },
  {
    "id": "fallback",
    "attempt": 10,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "4973a70dda918fa7bf8bf2e812f5d91692a9f3cbd0ed34c6c1043809fd1cbfd4",
    "verdict": "pass",
    "observed": "Desktop and phone retained workspace scope on unknown and disabled listing routes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4"
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  },
  {
    "id": "startup",
    "attempt": 10,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "4973a70dda918fa7bf8bf2e812f5d91692a9f3cbd0ed34c6c1043809fd1cbfd4",
    "verdict": "pass",
    "observed": "Startup unit checks passed. The existing Threads restoration captures are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "e19a750c0e5bdfa05cff112a77b43b0df4fc57cc9689c3311d4a2ab60d136cc6",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome.log": "1c0b2334df986eac650eb62039650645eb156251467ff4aec7cfbeca5cffbfa8"
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation.",
    "review": {
      "desktop/startup": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Home restores the saved Threads destination.",
        "simplicity_verdict": "pass",
        "visual": "The existing listing and navigation remain visible at this width.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
