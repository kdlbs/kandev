---
id: "02-pickers"
specification_version: 1
title: "Rank task repository choices"
status: done
wave: 2
depends_on: ["01-history"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-REPO-ORDER-001
  - REQ-TASKS-REPO-ORDER-002
acceptance_criteria:
  - AC-TASKS-REPO-ORDER-001.1
  - AC-TASKS-REPO-ORDER-001.2
  - AC-TASKS-REPO-ORDER-002.1
  - AC-TASKS-REPO-ORDER-002.2
  - AC-TASKS-REPO-ORDER-002.3
  - AC-TASKS-REPO-ORDER-002.4
  - AC-TASKS-REPO-ORDER-002.5
system_design:
  - ../../specs/tasks/system-design/repository-picker-order.md
---

# Task 02. Rank task repository choices

## Summary

Configure Repository order in Settings and apply it to task repository lists and search results.
Use one ranking function for Add and editable chips on both layouts.

## In scope

1. Extend the settings mapper and types. Use a scoped API client and hook for the usage read.
2. Implement the [ordering rules](../../specs/tasks/system-design/repository-picker-order.md#ordering). Check fallback identity, ties, stale replies and failed saves.
3. Render ranked options in the combined picker for creation and attachment. Reuse row components, actions and source filters.
4. Pass the ranking to task chips. Verify cmdk keeps the active order while searching.
5. Add a searchable SettingsRow after generated titles in Task Behavior. Register the target and save contributor for Tasks.
   Follow `AgentTabCloseBehaviorSettings` for the draft, Save changes, Reset and revision checks.
6. Localize settings copy and search aliases. Document usage and order in the creation and attachment sections of `docs/public/tasks-and-workflows.md`.

## Out of scope

Other callers of shared controls, global command menu changes, new provider fetches, selection defaults and changes to saved task order.

## Acceptance

- Browse, search and clear queries with a different leader for each of the three saved modes. Keep the saved default in Settings and allow temporary changes in each picker. Verify the same preference after reload and across both task forms.
- Preserve eligibility, active filters, keyboard focus, touch selection and draft branches, including while editing a repository choice.
- Recover from failed reads and writes without losing input or exposing stale history.

## ASCII UI preview

### UI-01. New Task, Add, Repositories

A search for api matches a recent remote, a frequent local and an unused local.
Each column shows the result after saving the corresponding preference in Settings.

```text
Most recently used       Most used             Alphabetical
[api] [All sources v] [Sort]    [api] [All sources v] [Sort] [api] [All sources v] [Sort]
  team/api-web             api-core              api-admin
  api-core                 team/api-web          api-core
  api-admin                api-admin             team/api-web
```

### UI-02. Files, Add repositories or folders, Add repository

```text
[Search repositories      ] [All sources] [Sort] [Refresh]
  api-core
  api-tools
```

### UI-03. Change a repository in a task draft

```text
Local chip                         Remote chip
[Search repositories ] [Sort] [Refresh]   [api                  ] [Sort] [Refresh]
  api-tools   (current)              team/api-web
  api-core                           team/api-docs
```

### UI-04. Preferences, Task Behavior, Tasks

```text
Desktop
Creating and opening tasks
Repository order                      [Most recently used v]
Sort repository lists and search
results when adding repositories
to tasks.
                                    [Reset] [Save changes]

Phone
Creating and opening tasks
Repository order
Sort repository lists and search
results when adding repositories
to tasks.
[Most recently used           v]
  Most recently used
  Most used
  Alphabetical

[Reset]          [Save changes]
```

UI-04 shows the existing save bar for a changed draft and the three choices in the expanded phone control.
On failure, retain the draft, show the existing save error and mark Tasks for attention. Reset returns to the saved value.
Use the existing SettingsRow layout. Keep the label beside the control on desktop and above it on phones.
The page owns scrolling. Keep the control and save bar clear of the safe area.

UI-01 through UI-03 share the existing desktop popover and phone picker sheet behavior.
The column headings explain the saved modes. Settings saves the default. The sort icon before Refresh opens a radio menu for this picker only.
On phones the shared menu opens at the bottom. Keep the default label visible and highlight the icon for a temporary order.
Retain the choice through search, filters and refresh. Reopening restores the saved order.
Keep source and search controls outside the scrolling options. Preserve refresh, creation actions, paths and source badges.
Keep 28px desktop controls and at least 44px phone and coarse-pointer targets.
The examples abbreviate labels and omit unrelated controls. The grouping, order and interaction apply to AC-TASKS-REPO-ORDER-002.1 through 002.5.

See the [complete preview and verification map](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/task/create-subtask-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-subtask-mixed-repositories.spec.ts",
    "apps/web/components/task-repository-order-context.tsx",
    "apps/web/components/task-repository-order-menu.tsx",
    "apps/web/components/picker-controls.tsx",
    "apps/web/e2e/helpers/repository-order.ts",
    "apps/web/components/task-create-dialog-pill.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chips.test.tsx",
    "apps/web/components/task/add-workspace-sources/workspace-source-form.test.tsx",
    "apps/web/components/task-create-dialog-repo-chips.tsx",
    "apps/web/components/task/add-workspace-sources/add-workspace-sources-dialog.tsx",
    "apps/web/hooks/use-ensure-user-settings.test.ts",
    "apps/web/lib/api/domains/repository-usage-api.ts",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/ssr/user-settings.test.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/hooks/domains/repositories/use-repository-order.ts",
    "apps/web/hooks/domains/repositories/use-repository-clone-source.ts",
    "apps/web/hooks/domains/repositories/use-repository-clone-source.test.tsx",
    "apps/web/hooks/domains/repositories/use-repository-order.test.ts",
    "apps/web/hooks/domains/integrations/remote-repository-sources.ts",
    "apps/web/components/task/add-workspace-sources/workspace-repository-picker.tsx",
    "apps/web/components/task/add-workspace-sources/workspace-source-form.tsx",
    "apps/web/components/task/add-workspace-sources/saved-repository-source-row.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/components/remote-repository-picker.tsx",
    "apps/web/components/remote-repository-picker.test.tsx",
    "apps/web/components/task/sidebar-filter/automatic-color-repository-picker.tsx",
    "apps/web/e2e/helpers/task-repository-picker.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/components/task-create-dialog-repository-order.ts",
    "apps/web/components/task-create-dialog-repository-order.test.ts",
    "apps/web/components/task-create-dialog-repository-picker.tsx",
    "apps/web/components/task-create-dialog-repository-picker-ranking.ts",
    "apps/web/components/task-create-dialog-repository-picker-ranking.test.ts",
    "apps/web/components/task-create-dialog-repository-picker-source.tsx",
    "apps/web/components/task-create-dialog-repository-picker-results.tsx",
    "apps/web/components/task-create-dialog-repository-picker.test.tsx",
    "apps/web/components/task-create-dialog-workspace-source-menu.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-workspace-repo-chips.tsx",
    "apps/web/components/task-create-dialog-workspace-repo-chips.test.tsx",
    "apps/web/components/task-create-dialog-repo-chip-parts.tsx",
    "apps/web/components/task-create-dialog-repo-chip-utils.tsx",
    "apps/web/components/task-create-dialog-pill.tsx",
    "apps/web/components/task-create-dialog-pill-surfaces.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-picker.tsx",
    "apps/web/components/task-create-dialog-remote-repo-identity.ts",
    "apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/add-workspace-sources.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-new-local-repository.spec.ts",
    "apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "docs/public/tasks-and-workflows.md",
    "apps/web/components/settings/task-behavior-settings.tsx",
    "apps/web/components/settings/task-behavior-settings.test.tsx",
    "apps/web/components/settings/task-behavior-tabs.ts",
    "apps/web/components/settings/task-behavior-tabs.test.ts",
    "apps/web/components/settings/repository-order-settings.tsx",
    "apps/web/components/settings/settings-group.tsx",
    "apps/web/components/settings/settings-save-provider.tsx",
    "apps/web/components/settings/use-settings-draft.ts",
    "apps/web/lib/settings-discovery/catalog/preferences.ts",
    "apps/web/lib/settings-discovery/coverage-inventory.ts",
    "apps/web/lib/settings-discovery/coverage-inventory.test.ts",
    "apps/web/lib/settings-discovery/catalog.test.ts",
    "apps/web/lib/settings-discovery/search.test.ts",
    "apps/web/lib/api/domains/settings-api.ts",
    "apps/web/e2e/tests/settings/task-behavior-concise-help.spec.ts",
    "apps/web/e2e/tests/settings/mobile-task-behavior-concise-help.spec.ts"
  ],
  "scenarios": [
    {
      "id": "rank",
      "ac": [
        "AC-TASKS-REPO-ORDER-002.2",
        "AC-TASKS-REPO-ORDER-002.3"
      ],
      "owner": "02-pickers",
      "setup": "Use local and remote choices with ties, equal names, duplicate paths, conflicting hosts, plugin scopes and missing IDs.",
      "action": "Rank a frozen list and its matches in all three modes. Include API-2, api-10, identical names and unused entries.",
      "expected": "Stable ties and exact identities in usage modes. Alphabetical compares full visible names, including unused rows, with API-2 before api-10. Preserve inputs.",
      "check": "Vitest task-create-dialog-repository-order.test.ts, ranks mixed matches with stable ties. Compare ordered identity arrays.",
      "surfaces": []
    },
    {
      "id": "scope",
      "ac": [
        "AC-TASKS-REPO-ORDER-002.1",
        "AC-TASKS-REPO-ORDER-002.5"
      ],
      "owner": "02-pickers",
      "setup": "Start an account A read. Switch workspace and account before it resolves. Load B's saved choice.",
      "action": "Complete A last. Open with Alphabetical and refresh. Switch back to a usage mode.",
      "expected": "Only B supplies history. Alphabetical issues no history request. Usage resumes after the confirmed switch.",
      "check": "Vitest use-repository-order.test.ts and user-settings.test.ts. Inspect hook state and sparse update payload.",
      "surfaces": []
    },
    {
      "id": "browse",
      "ac": [
        "AC-TASKS-REPO-ORDER-001.1",
        "AC-TASKS-REPO-ORDER-001.2",
        "AC-TASKS-REPO-ORDER-002.1",
        "AC-TASKS-REPO-ORDER-002.2",
        "AC-TASKS-REPO-ORDER-002.3",
        "AC-TASKS-REPO-ORDER-002.4"
      ],
      "owner": "02-pickers",
      "setup": "Seed api-core on three older tasks and team/api-web on one newer task. Add unused api-admin, a nonmatch and a long list.",
      "action": "For each saved mode, open Add, search api, narrow the source, clear, select by keyboard or tap, cancel and reopen. Save a mixed task and reopen again.",
      "expected": "Verify the full UI-01 sequences for matching rows. Switch order in the menu without saving. Verify the default marker, search and refresh, then reopen with the saved order. Cancel adds no use. Only the saved task changes history. Confirm the selected ID and branch after save.",
      "check": "Both create-task-mixed-repositories specs. Assert ordered DOM identities, saved task readback and UI-01 captures.",
      "surfaces": [
        "desktop/browse",
        "desktop/search",
        "desktop/menu",
        "phone/menu",
        "phone/browse",
        "phone/search",
        "phone/long-list"
      ]
    },
    {
      "id": "attach",
      "ac": [
        "AC-TASKS-REPO-ORDER-001.2",
        "AC-TASKS-REPO-ORDER-002.1",
        "AC-TASKS-REPO-ORDER-002.2",
        "AC-TASKS-REPO-ORDER-002.3",
        "AC-TASKS-REPO-ORDER-002.4"
      ],
      "owner": "02-pickers",
      "setup": "Use two local matches with opposite leaders. Save Most used and reload into an idle task with a prepared workspace.",
      "action": "Open Files and Add repository. Temporarily change order, restore the default and attach the older repository. Save Most recently used in Settings. Reopen New Task.",
      "expected": "Most used survives reload. The newly attached repository leads by recency. Verify the saved task and preference independently.",
      "check": "Both add-workspace-sources specs. Inspect UI-02 and API readbacks.",
      "surfaces": [
        "desktop/attach",
        "phone/attach"
      ]
    },
    {
      "id": "replace",
      "ac": [
        "AC-TASKS-REPO-ORDER-002.2",
        "AC-TASKS-REPO-ORDER-002.3",
        "AC-TASKS-REPO-ORDER-002.4"
      ],
      "owner": "02-pickers",
      "setup": "Draft local and remote entries with branches and two alternatives per source.",
      "action": "For each saved mode, open each chip, search, change the temporary order, select a match and inspect adjacent rows. Check a non-task picker without opt-in.",
      "expected": "Only the unfiltered single-choice current row stays pinned. Search excludes a nonmatching current row. Other branches and unrelated pickers remain unchanged.",
      "check": "Both create-task-mixed-repositories specs for UI-03 plus workspace-repo-chips, remote-repo-chip and remote-repository-picker Vitest suites. Compare keyboard and tap selection.",
      "surfaces": [
        "desktop/local-chip",
        "desktop/remote-chip",
        "phone/local-chip",
        "phone/remote-chip"
      ]
    },
    {
      "id": "recover",
      "ac": [
        "AC-TASKS-REPO-ORDER-002.3",
        "AC-TASKS-REPO-ORDER-002.4",
        "AC-TASKS-REPO-ORDER-002.5"
      ],
      "owner": "02-pickers",
      "setup": "Delay and fail usage once with a focused result. Keep an existing draft branch and a query.",
      "action": "Refresh, allow history to resolve, search for no matches and restore a matching query. Repeat with Alphabetical while history is offline.",
      "expected": "History failure preserves original order. Refresh ranks without changing focus identity. Empty search recovers and Alphabetical works without history.",
      "check": "Both create-task-mixed-repositories specs. Inspect UI-01, focus and subsequent readback. Verify disabled choices and provider retry in task-create-dialog-repository-picker.test.tsx.",
      "surfaces": [
        "desktop/loading",
        "desktop/fallback",
        "desktop/empty",
        "desktop/retry",
        "phone/loading",
        "phone/fallback",
        "phone/empty",
        "phone/retry"
      ]
    },
    {
      "id": "settings-save",
      "ac": [
        "AC-TASKS-REPO-ORDER-002.1",
        "AC-TASKS-REPO-ORDER-002.4",
        "AC-TASKS-REPO-ORDER-002.5"
      ],
      "owner": "02-pickers",
      "setup": "Start with default recent. Open Conversation. Keep a second authenticated browser on the same account.",
      "action": "Search Settings for repo sort. Choose Most used and reset. Choose Alphabetical, fail Save changes, retry and reload. Open New Task in the second browser. Save Most used and repeat.",
      "expected": "Search opens Tasks at Repository order. Reset and rejection preserve the confirmed value. A failed draft remains editable. Each success updates both browsers and picker order. The picker menu changes only the open picker.",
      "check": "Both task-behavior-concise-help specs. Check the sparse PATCH, fresh GET, UI-04 captures, keyboard and touch, tab attention and ordered picker rows.",
      "surfaces": [
        "desktop/settings",
        "desktop/choices",
        "desktop/save-error",
        "desktop/saved",
        "phone/settings",
        "phone/choices",
        "phone/save-error",
        "phone/saved"
      ]
    }
  ]
}
```

## Verification

The highest risk is selecting the wrong repository after a late response moves a focused row.
Focus a local row before the newer remote match arrives. Press Enter after the move.
Check the draft and persisted identity. Record ordered IDs, request outcomes and sanitized captures for each surface.

Use the [UI review](../../../.agents/skills/qa/references/ui-review.md) for all visible scenarios.
Inspect desktop, Pixel 5, narrow fine-pointer and coarse tablet controls.
Measure the selector, focus return, final row, safe area and scroll owner with long translated labels.
Test keyboard obstruction on the phone and verify zero horizontal overflow.
Record separate simplicity and visual quality verdicts for each view. Label simulations.

From the repository root run

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/repositories/use-repository-clone-source.test.tsx components/task-create-dialog-repository-picker-ranking.test.ts components/task-create-dialog-remote-repo-chips.test.tsx components/task/add-workspace-sources/workspace-source-form.test.tsx components/task-create-dialog-pill.test.tsx hooks/use-ensure-user-settings.test.ts components/task-create-dialog-repo-chips.test.tsx components/task/add-workspace-sources/add-workspace-sources-dialog.test.tsx components/task-create-dialog-repository-order.test.ts components/task-create-dialog-repository-picker.test.tsx components/task-create-dialog-workspace-repo-chips.test.tsx components/task-create-dialog-remote-repo-chip.test.tsx components/remote-repository-picker.test.tsx hooks/domains/repositories/use-repository-order.test.ts lib/ssr/user-settings.test.ts components/settings/task-behavior-settings.test.tsx components/settings/task-behavior-tabs.test.ts lib/settings-discovery/coverage-inventory.test.ts lib/settings-discovery/catalog.test.ts lib/settings-discovery/search.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/task-behavior-concise-help.spec.ts tests/task/create-task-mixed-repositories.spec.ts tests/task/add-workspace-sources.spec.ts tests/task/create-subtask-mixed-repositories.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/task/mobile-create-task-new-local-repository.spec.ts tests/settings/mobile-task-behavior-concise-help.spec.ts tests/task/mobile-create-task-mixed-repositories.spec.ts tests/task/mobile-add-workspace-sources.spec.ts tests/task/mobile-create-subtask-mixed-repositories.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use the managed chromium and mobile-chrome projects. After recording both orders, run
`python3 scripts/plan.py handoff docs/plans/repository-picker-order --phase implement --base origin/main --json`.

## Files likely touched

Start with `apps/web/components/task-create-dialog-repository-picker.tsx` and `apps/web/hooks/domains/repositories/use-repository-order.ts`. The scenario inputs list the exact source, fixture and test paths. Reconcile this list with actual edits before recording proof.

## Dependencies

[01-history](task-01-history.md) must pass first.

## Risks

The picker also serves sidebar filters. Keep opt-in explicit. Avoid duplicate reads per closed chip. Never use a display label as a repository key.

## Parallelism

`sequential`

## Inputs

Read the [requirements](../../specs/tasks/requirements/repository-picker-order.md), [design](../../specs/tasks/system-design/repository-picker-order.md) and [plan](plan.md).
Use the source and tests named in Scenarios.

## Verification notes

### 2026-12-19. Integration with the unified picker

The updated attachment flow uses All sources. The failed history check now starts with Most used.
A recent remote leads the fallback results. Refresh promotes the more frequent local checkout.

### 2026-12-19. Temporary order

The first desktop browser test failed because the sort button was missing.
On the first phone run the chip menu closed during the opening tap.
The trigger now waits for a click on touch devices, like the repository sets control.
The mobile tests then selected both local and provider orders by tapping.
A separate worker failed to restart during the earlier run. The managed rebuild and subsequent runs used a fresh worker.

The isolated test instance retained the saved Most used preference. In dark mode the local picker kept Atlas Web pinned before search.
With the Atlas query, Alphabetical placed Atlas API first. Refresh kept the query and order.
Escape returned focus to the sort trigger, then closed the picker. Reopening restored the saved order.
The test instance also passed at 1280 and 800 CSS pixels with fine pointers and 860 and 393 with emulated touch.
The icon measured 28 pixels on desktop and 44 pixels on touch. English, French and European Portuguese menus fit the viewport.
The private override directory contains the browser captures and checks. The final suites ran without capture instrumentation.

### 2026-12-18. Saved order

The first tests failed on the missing default, discovery target, order and history hook.
The pill test exposed cmdk's need for explicit filtering when the source owns the order.
The implementation keeps cmdk matching and renders matches in the supplied order.

The first host run inherited a nonlocal server binding. The next launch lacked Chromium libraries.
The isolated runner now uses loopback and the host's Nix libraries. Test fixtures use the seeded workflow,
unique checkout paths and the Retry save action. The original attachment popover showed only 35% of the first row.
Removing clipping from the desktop dialog keeps the form scrollable and lets the popover extend past the footer.
The recheck requires at least 95% of the first row to be visible.

The phone check uses Chromium touch emulation with a short viewport to simulate keyboard obstruction.
The second client is another browser page with the same account. The private evidence includes captures
from the focused checks and logs from the final suite. The fixture labels differ from the illustrative preview.
The shared order and pill tests cover changes to an open menu. The browser checks cover both chip types
and verify the submitted branch and repository identities. No physical phone was used.


## Results

```json
[
{"id":"rank","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"A frozen list retained stable ties. Numeric comparison put API-2 before api-10. Conflicting metadata and ambiguous paths did not inherit counts.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"scope","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"Switching users aborted the first read. A late reply did not change results. Alphabetical skipped reads and reopening recovered from failure.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"browse","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"The leaders for the rank query were mock-user/rank-web, Core Rank and Admin Rank for recent, frequent and alphabetical. Source filtering and clearing restored the expected sequences. Both mixed tasks preserved insertion order.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"attach","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"The older, more frequent local checkout led the list. The saved association raised its count from two to three. Both layouts persisted the attached files.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"replace","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"Local and provider searches preserved the draft. The pill test checked order changes with active search, clearing and the current selection. Desktop and phone submissions kept the selected IDs and branches.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"recover","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"A pending read and HTTP 503 kept all original matches. Empty search recovered, Refresh restored the remote leader with the query intact, and delayed usage preserved keyboard focus.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"settings-save","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"Searching repo sort opened Tasks. Reset restored recent. A failed sparse PATCH kept Alphabetical as a draft. Retry, reload and a second open page reflected the saved choice. Most used then persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-1.json":"1a068dccb0500abf5096b0c7ddc454646ac8d79ccb5ca0d22a5ffb360a68a926"}},
{"id":"rank","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The comparator kept stable ties and sorted API-2 before api-10. No ambiguous path or conflicting host inherited another count.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"scope","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"browse","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The first desktop check failed because the sort button was missing. With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"attach","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"replace","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. Touch initially closed the chip menu during the opening tap. Opening on click fixed that failure. In the seeded desktop picker, Atlas Web stayed pinned until search. Alphabetical put Atlas API first and survived Refresh. Escape returned focus and reopening restored Most used.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"recover","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing restored the remote leader with the query intact. The browser selected the correct first match after retry.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"settings-save","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-2.json":"b0545831b6466e2642a2fb447a206a9c0c0738994bb23817cabc5a77f440deca"}},
{"id":"rank","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"The comparator kept stable ties and sorted API-2 before api-10. No ambiguous path or conflicting host inherited another count.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"scope","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"browse","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"attach","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"replace","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"recover","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The browser selected the correct first match after retry.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"settings-save","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-3.json":"a3a313bfb7b959817f8c83b07161f0455731620af84df9eb837226dbb551f298"}},
{"id":"rank","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"scope","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"browse","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"attach","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"replace","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"recover","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"settings-save","attempt":4,"resolution":"Rechecked the review fixes and expanded verification on 2026-12-19.","revision":"4efd60e670 with review fixes","digest":"5cbfb8df7f5b5227be1255a118b07c68c9397dd9736ccad0e1291524fb6c8312","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-4.json":"44f8c083c1cb150d5980a3144f3a897640eac9d3829dc22090b02eb6ea087730"}},
{"id":"rank","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"scope","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"browse","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"attach","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"replace","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. The mobile sort button sat between search and refresh with a touch target of at least 44 by 44 CSS pixels. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"recover","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"settings-save","attempt":5,"resolution":"Checked mobile toolbar spacing and retained the evidence for unchanged behavior.","revision":"0ea8f9a688 with toolbar test","digest":"33befda2d747ab9217c0553e03673d5fc73c83c5ae773739171fa88ac60b9797","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-5.json":"45916b373b3233ed1c57ed1f0a50143eeb8101f535c12999823e2dc9a73745ee"}},
{"id":"rank","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"scope","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"browse","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"attach","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"replace","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. A desktop pointer click opened the chip after the source picker closed. The mobile sort button sat between search and refresh with a touch target of at least 44 by 44 CSS pixels. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"recover","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"settings-save","attempt":6,"resolution":"Checked desktop picker dismissal and retained the evidence for unchanged behavior.","revision":"236d63d54d with desktop interaction test","digest":"d10beda6ec7974dfa762bfd86cf6dc6f4c3e8609f7c2a464e90955eeab20e47c","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-6.json":"b4ee96326fe5d7211ba73032fe700e4f62fc12267379de420cfda4c61a0af031"}},
{"id":"rank","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"scope","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"browse","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"attach","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"replace","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. A desktop pointer click opened the chip after the source picker closed. The mobile sort button sat between search and refresh with a touch target of at least 44 by 44 CSS pixels. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"recover","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"settings-save","attempt":7,"resolution":"Checked delayed cancellation and retained the evidence for unchanged behavior.","revision":"45d77128eb with cancellation test update","digest":"d70fda6ba6e52897a3e15cacb3545d625e41828b0a6d764cc55599bbc8be9490","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-7.json":"3e1585bbb463bf4641718519739f69a46c951bcf9681253e871fa4c1a95da662"}},
{"id":"rank","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"scope","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"browse","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"attach","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"replace","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. A desktop pointer click opened the chip after the source picker closed. The mobile sort button sat between search and refresh with a touch target of at least 44 by 44 CSS pixels. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"recover","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"settings-save","attempt":8,"resolution":"Checked sorting with the shared scroll viewport and arrow key handling.","revision":"c2eb7f9127 merged with 1e7ccc199f","digest":"c95d8b33e2e05d33de7cd29a740e6e79eb24cb4f946907c599fc1f90bedd254f","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-8.json":"9c8bed7dc088419fefe7dca81944fcbf4587af14a5ee1c4c8f949fc65c19669f"}},
{"id":"rank","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"scope","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"browse","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"attach","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"replace","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. A desktop pointer click opened the chip after the source picker closed. The mobile sort button sat between search and refresh with a touch target of at least 44 by 44 CSS pixels. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"recover","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"settings-save","attempt":9,"resolution":"Rechecked the merged translations, saved settings and task pickers.","revision":"ea0eac427d merged with 0eb7561064","digest":"52b77f26956196611eddbb40e6d044f3ab73643bfe6d802fb2f144204fe8b476","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/picker-attempt-9.json":"7fae04aedbd7a1b517ed0fb2499e68a061c35c160fd81e16d90c4268baedf239"}},
{"id":"rank","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"The comparator kept stable ties and sorted API-2 before api-10. GitHub names matched across case without an ID. Different plugin IDs, ambiguous paths and conflicting hosts stayed separate.","evidence":["~/.cache/kdev-control/runs/595ede29-q/vit-current.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/595ede29-q/vit-current.txt":"ec0499daa2d2bbee6d69b62ac216b94fde23f76301345db6f053066799de250c"}},
{"id":"scope","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/595ede29-q/vit-current.txt","~/.cache/kdev-control/runs/595ede29-q/quality.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/595ede29-q/vit-current.txt":"ec0499daa2d2bbee6d69b62ac216b94fde23f76301345db6f053066799de250c","~/.cache/kdev-control/runs/595ede29-q/quality.txt":"10e113903043ce6334e2fe72a4f87ad8ae123329b1df0358baac76c80411152c"}},
{"id":"browse","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/595ede29-q/desktop.txt","~/.cache/kdev-control/runs/595ede29-q/phone.txt"],"verdict":"pass","review":{"desktop/browse":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"desktop/search":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/search.png","simplicity_verdict":"pass","simplicity":"The query remains visible while Core Rank moves to the top.","visual_verdict":"pass","visual":"A tinted icon separates the override from Refresh without adding a label to the row."},"desktop/menu":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/menu.png","simplicity_verdict":"pass","simplicity":"Default marks the saved recent order while the check shows Most used.","visual_verdict":"pass","visual":"The menu aligns with the sort icon. The check and Default label have separate space."},"phone/menu":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/menu.png","simplicity_verdict":"pass","simplicity":"Default marks the saved recent order while the check shows Most used.","visual_verdict":"pass","visual":"The three radio choices fit in the inset phone menu with distinct touch rows."},"phone/browse":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"phone/search":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/search.png","simplicity_verdict":"pass","simplicity":"The query remains visible while Core Rank moves to the top.","visual_verdict":"pass","visual":"A tinted icon separates the override from Refresh without adding a label to the row."},"phone/long-list":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/long-list.png","simplicity_verdict":"pass","simplicity":"Scrolling reaches the final row while retaining the search controls.","visual_verdict":"pass","visual":"The last provider entry clears the fixed creation action."}},"sha256":{"~/.cache/kdev-control/runs/595ede29-q/desktop.txt":"1a3727ee13abcad4474dfa64647297468f1240350ba1cd186b83b52eb740c6d4","~/.cache/kdev-control/runs/595ede29-q/phone.txt":"a93c79ccda9f1addf997872cfac49ce490d57c969d8eb94ca4865b806d60e3f5","~/.cache/kdev-control/runs/595ede29-q/desktop/browse.png":"d260b87de2fbc129246d58e42ec3590a7a0915ec6dc2b5927c9ea2f1c66de3cd","~/.cache/kdev-control/runs/595ede29-q/desktop/search.png":"ef2a59e6f4674f5efc9f797fb82e63838ff370f5d116f487c33f11d71fea3d55","~/.cache/kdev-control/runs/595ede29-q/desktop/menu.png":"648308cd0d83b947ea238b1d4e57ea1b9223ed50348d54033c097d125b0b1778","~/.cache/kdev-control/runs/595ede29-q/phone/menu.png":"504ba974af65e6e8826d85be17d72fdef2b23a9c2b092a2b223db4dc02e014dc","~/.cache/kdev-control/runs/595ede29-q/phone/browse.png":"931934a15e624f4d172c7fd89aecd409084cf774cec3ea7b89b2a00fdb62a41b","~/.cache/kdev-control/runs/595ede29-q/phone/search.png":"5e98ea6068eecc9e30d1d96acf12cc946fc016c1b6b062334dfba84a7dc93667","~/.cache/kdev-control/runs/595ede29-q/phone/long-list.png":"ddeba417634ab3b62657fe24530fdaf7c9c6d9c3ac696aed9bfc278e8078b605"}},
{"id":"attach","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/595ede29-q/desktop.txt","~/.cache/kdev-control/runs/595ede29-q/phone.txt"],"verdict":"pass","review":{"desktop/attach":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/attach.png","simplicity_verdict":"pass","simplicity":"All sources shows the frequent local checkout first.","visual_verdict":"pass","visual":"The picker leaves both the search field and the first match visible."},"phone/attach":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/attach.png","simplicity_verdict":"pass","simplicity":"All sources shows the frequent local checkout first.","visual_verdict":"pass","visual":"The picker leaves both the search field and the first match visible."}},"sha256":{"~/.cache/kdev-control/runs/595ede29-q/desktop.txt":"1a3727ee13abcad4474dfa64647297468f1240350ba1cd186b83b52eb740c6d4","~/.cache/kdev-control/runs/595ede29-q/phone.txt":"a93c79ccda9f1addf997872cfac49ce490d57c969d8eb94ca4865b806d60e3f5","~/.cache/kdev-control/runs/595ede29-q/desktop/attach.png":"6fd8dd77a2d69515f4372e8e44a7c28d3b4e29db266ac57cdb44d716f28f42f9","~/.cache/kdev-control/runs/595ede29-q/phone/attach.png":"2966eb747faeacbf41bf51ed40377f0281fae045b9fc67115b8dc1a3cf4b40b3"}},
{"id":"replace","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. A desktop pointer click opened the chip after the source picker closed. The mobile sort button sat between search and refresh with a touch target of at least 44 by 44 CSS pixels. ","evidence":["~/.cache/kdev-control/runs/595ede29-q/desktop.txt","~/.cache/kdev-control/runs/595ede29-q/phone.txt","~/.cache/kdev-control/runs/595ede29-q/vit-current.txt","~/.cache/kdev-control/runs/595ede29-q/chat.txt"],"verdict":"pass","review":{"desktop/local-chip":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/local-chip.png","simplicity_verdict":"pass","simplicity":"Search keeps the matching local choices visible while the order changes.","visual_verdict":"pass","visual":"The highlighted sort control fits between search and Refresh. The repository name stays readable."},"desktop/remote-chip":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/remote-chip.png","simplicity_verdict":"pass","simplicity":"One provider match stays available after changing order.","visual_verdict":"pass","visual":"The sort and refresh targets fit next to the query. The provider name and repository remain on one line."},"phone/local-chip":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/local-chip.png","simplicity_verdict":"pass","simplicity":"Search keeps the matching local choices visible while the order changes.","visual_verdict":"pass","visual":"The highlighted sort control fits between search and Refresh. The repository name stays readable."},"phone/remote-chip":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/remote-chip.png","simplicity_verdict":"pass","simplicity":"One provider match stays available after changing order.","visual_verdict":"pass","visual":"The sort and refresh targets fit next to the query. The provider name and repository remain on one line."}},"sha256":{"~/.cache/kdev-control/runs/595ede29-q/desktop.txt":"1a3727ee13abcad4474dfa64647297468f1240350ba1cd186b83b52eb740c6d4","~/.cache/kdev-control/runs/595ede29-q/phone.txt":"a93c79ccda9f1addf997872cfac49ce490d57c969d8eb94ca4865b806d60e3f5","~/.cache/kdev-control/runs/595ede29-q/vit-current.txt":"ec0499daa2d2bbee6d69b62ac216b94fde23f76301345db6f053066799de250c","~/.cache/kdev-control/runs/595ede29-q/chat.txt":"2a3c409754fa9c0a66c6a8c6cfd38229773ea1ff27bfac1664d25259f7e46020","~/.cache/kdev-control/runs/595ede29-q/desktop/local-chip.png":"88a03d32c0e9a58c0bf828892b937935dac824440fefb43b9f8f7f44befe7482","~/.cache/kdev-control/runs/595ede29-q/desktop/remote-chip.png":"432677524c7bfa1c79adb32761eb9bd586df7d532655e9f10fa8e4ea00853f38","~/.cache/kdev-control/runs/595ede29-q/phone/local-chip.png":"0a25dd7aa99e2afebcb17af52c47335fd9f87d1fac9b8815ed36623f1b232dab","~/.cache/kdev-control/runs/595ede29-q/phone/remote-chip.png":"e60859efc550ea57366a900a8cba6fb78ff5f6fb83a2521db2835baec57e91d8"}},
{"id":"recover","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The desktop kept focus on the local repository through the reorder. Enter added it to the draft, and reading the created task confirmed its ID. The phone accepted the tap.","evidence":["~/.cache/kdev-control/runs/595ede29-q/desktop.txt","~/.cache/kdev-control/runs/595ede29-q/phone.txt","~/.cache/kdev-control/runs/595ede29-q/vit-current.txt"],"verdict":"pass","review":{"desktop/loading":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"desktop/fallback":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"desktop/empty":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"desktop/retry":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/retry.png","simplicity_verdict":"pass","simplicity":"Refresh puts the frequent checkout first.","visual_verdict":"pass","visual":"The search and source filter remain in place above the results."},"phone/loading":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"phone/fallback":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"phone/empty":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"phone/retry":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/retry.png","simplicity_verdict":"pass","simplicity":"Refresh puts the frequent checkout first.","visual_verdict":"pass","visual":"The search and source filter remain in place above the results."}},"sha256":{"~/.cache/kdev-control/runs/595ede29-q/desktop.txt":"1a3727ee13abcad4474dfa64647297468f1240350ba1cd186b83b52eb740c6d4","~/.cache/kdev-control/runs/595ede29-q/phone.txt":"a93c79ccda9f1addf997872cfac49ce490d57c969d8eb94ca4865b806d60e3f5","~/.cache/kdev-control/runs/595ede29-q/vit-current.txt":"ec0499daa2d2bbee6d69b62ac216b94fde23f76301345db6f053066799de250c","~/.cache/kdev-control/runs/595ede29-q/desktop/loading.png":"6538340dc6a6c3d2794e0594971b244e62d8ac4bdac3e982e7f996a3c7d0b65d","~/.cache/kdev-control/runs/595ede29-q/desktop/fallback.png":"11b922ed3531efb380501b70139859c6408b0034aee8af26aa1ac57863b4fc0f","~/.cache/kdev-control/runs/595ede29-q/desktop/empty.png":"12ff8bcbe985442b20d172931459fa0f9b0f602569d31ae7cc8d05479f747042","~/.cache/kdev-control/runs/595ede29-q/desktop/retry.png":"57bf1810d82b016ff5bc3cdb92be4a60eefd222049d75fea42ea89ddf1b011f2","~/.cache/kdev-control/runs/595ede29-q/phone/loading.png":"798ce1c2b1559d5dc13e25eb876d5235c58629cf639df3ffccfbb2e2da7b5a61","~/.cache/kdev-control/runs/595ede29-q/phone/fallback.png":"b2101064b4af98c2bb88351f1b681f1b7b20580171b47923b58820dca7badfd8","~/.cache/kdev-control/runs/595ede29-q/phone/empty.png":"c0e0ad875412073141d63cc3450d5de9473692e4a0c2b7a35b1e91edb1c80906","~/.cache/kdev-control/runs/595ede29-q/phone/retry.png":"781d261f156604218f4464b018a9aa37b3768115f57e26c348d9c13f831a9cdb"}},
{"id":"settings-save","attempt":10,"resolution":"Verified Quick Chat integration.","revision":"00e91d9148 + 2d1665f57b","digest":"8ba22db6677aa809689ffa65814315d41e205c2a0ff01b023fec6406ddc6aafd","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save and the response without the requested field kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/595ede29-q/desktop.txt","~/.cache/kdev-control/runs/595ede29-q/phone.txt","~/.cache/kdev-control/runs/595ede29-q/quality.txt","~/.cache/kdev-control/runs/595ede29-q/final-locales.txt","~/.cache/kdev-control/runs/595ede29-q/docs.txt"],"verdict":"pass","review":{"desktop/settings":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/settings.png","simplicity_verdict":"pass","simplicity":"A single row explains where the preference applies.","visual_verdict":"pass","visual":"The description remains legible next to other creation defaults."},"desktop/choices":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/choices.png","simplicity_verdict":"pass","simplicity":"All three options fit in one menu with a check beside the current choice.","visual_verdict":"pass","visual":"The labels are distinct and the menu stays within the viewport."},"desktop/save-error":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"desktop/saved":{"capture":"~/.cache/kdev-control/runs/595ede29-q/desktop/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."},"phone/settings":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/settings.png","simplicity_verdict":"pass","simplicity":"The label precedes the full-width control.","visual_verdict":"pass","visual":"The description wraps above the trigger without horizontal overflow."},"phone/choices":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/choices.png","simplicity_verdict":"pass","simplicity":"The three options appear directly under the label.","visual_verdict":"pass","visual":"The full-width menu has separate touch rows and a visible checkmark."},"phone/save-error":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"phone/saved":{"capture":"~/.cache/kdev-control/runs/595ede29-q/phone/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."}},"sha256":{"~/.cache/kdev-control/runs/595ede29-q/desktop.txt":"1a3727ee13abcad4474dfa64647297468f1240350ba1cd186b83b52eb740c6d4","~/.cache/kdev-control/runs/595ede29-q/phone.txt":"a93c79ccda9f1addf997872cfac49ce490d57c969d8eb94ca4865b806d60e3f5","~/.cache/kdev-control/runs/595ede29-q/quality.txt":"10e113903043ce6334e2fe72a4f87ad8ae123329b1df0358baac76c80411152c","~/.cache/kdev-control/runs/595ede29-q/final-locales.txt":"f56d22a2bbc92d38340a1244eaf7a4a30a7329dbbd41fbd8c604c66759fd9097","~/.cache/kdev-control/runs/595ede29-q/docs.txt":"15143de6ee923d43c604510be0bf175d42dbebc8c658dfda90c84e0754b905c0","~/.cache/kdev-control/runs/595ede29-q/desktop/settings.png":"d2eca816fd579a749bccaf58867df45b86672ab69d5b30dd036b7cd7cf0e6160","~/.cache/kdev-control/runs/595ede29-q/desktop/choices.png":"da8e939dd84466370ab88fb1d4a759218d387903085c516527aaa4aba4418632","~/.cache/kdev-control/runs/595ede29-q/desktop/save-error.png":"6dd56c6cfbc88afdb0b38508c8b131ecc8f00c1ede98b5622f887e3380fe646b","~/.cache/kdev-control/runs/595ede29-q/desktop/saved.png":"1749d2b564fcfbaaab3a783436d08ef80189dff663aa645073a8f1f284b1733e","~/.cache/kdev-control/runs/595ede29-q/phone/settings.png":"1aef9b0099cde7de83b8f535926c11c297af81ac25b1c198f4e04adc268e949d","~/.cache/kdev-control/runs/595ede29-q/phone/choices.png":"87f4eb647388da64cd2ee12ae5b246f72a2c5ac87992c527f4058fc56711d426","~/.cache/kdev-control/runs/595ede29-q/phone/save-error.png":"85dc484b5462a4ad3513f350363cc9b31bdf1bd4ea552c7b9e282f13da23b2c8","~/.cache/kdev-control/runs/595ede29-q/phone/saved.png":"11abe0573c6b93db6c5009c84eeae7f86cce7148d8e06c4aa969d89bb8da8759"}}
]
```
