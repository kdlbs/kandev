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
(cd apps/web && pnpm exec vitest run components/task-create-dialog-remote-repo-chips.test.tsx components/task/add-workspace-sources/workspace-source-form.test.tsx components/task-create-dialog-pill.test.tsx hooks/use-ensure-user-settings.test.ts components/task-create-dialog-repo-chips.test.tsx components/task/add-workspace-sources/add-workspace-sources-dialog.test.tsx components/task-create-dialog-repository-order.test.ts components/task-create-dialog-repository-picker.test.tsx components/task-create-dialog-workspace-repo-chips.test.tsx components/task-create-dialog-remote-repo-chip.test.tsx components/remote-repository-picker.test.tsx hooks/domains/repositories/use-repository-order.test.ts lib/ssr/user-settings.test.ts components/settings/task-behavior-settings.test.tsx components/settings/task-behavior-tabs.test.ts lib/settings-discovery/coverage-inventory.test.ts lib/settings-discovery/catalog.test.ts lib/settings-discovery/search.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/task-behavior-concise-help.spec.ts tests/task/create-task-mixed-repositories.spec.ts tests/task/add-workspace-sources.spec.ts tests/task/create-subtask-mixed-repositories.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/settings/mobile-task-behavior-concise-help.spec.ts tests/task/mobile-create-task-mixed-repositories.spec.ts tests/task/mobile-add-workspace-sources.spec.ts tests/task/mobile-create-subtask-mixed-repositories.spec.ts)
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
{"id":"rank","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"A frozen list retained stable ties. Numeric comparison put API-2 before api-10. Conflicting metadata and ambiguous paths did not inherit counts.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt":"05365a9af55ea01205a0c4f41f0660ea7eceb55f6c3f44da38c1206c2e0201b2","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt":"fbc3b4a283c56bdf73d7a87a84966824ba873ecc858e1ace5ee413cbfed939fb"}},
{"id":"scope","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"Switching users aborted the first read. A late reply did not change results. Alphabetical skipped reads and reopening recovered from failure.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt":"05365a9af55ea01205a0c4f41f0660ea7eceb55f6c3f44da38c1206c2e0201b2","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt":"fbc3b4a283c56bdf73d7a87a84966824ba873ecc858e1ace5ee413cbfed939fb"}},
{"id":"browse","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"The leaders for the rank query were mock-user/rank-web, Core Rank and Admin Rank for recent, frequent and alphabetical. Source filtering and clearing restored the expected sequences. Both mixed tasks preserved insertion order.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt"],"verdict":"pass","review":{"desktop/browse":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"desktop/search":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/search.png","simplicity_verdict":"pass","simplicity":"Three matches remain in order. The query and source control stay accessible.","visual_verdict":"pass","visual":"The three names, paths and source labels fit within the menu."},"phone/browse":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"phone/search":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/search.png","simplicity_verdict":"pass","simplicity":"Three matches remain in order. The query and source control stay accessible.","visual_verdict":"pass","visual":"The three names, paths and source labels fit within the menu."},"phone/long-list":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/long-list.png","simplicity_verdict":"pass","simplicity":"Scrolling reaches the final row while retaining the search controls.","visual_verdict":"pass","visual":"The last provider entry clears the fixed creation action."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt":"ff97c251deb04aee2e5296d9891a5934d2f54231902ccc9609e04c41b7728573","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt":"daf72b6c87a32f9225c9d366957df5a59d6fdd8980e89de331c60f80eaf25bb5","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/browse.png":"c4d8f944bedc9a46d9a1cb977d04a5fc50fc83fe6f45b0127fe665aab4dec534","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/search.png":"e3a6e134de71b15b5ac56cc0fe9b7258b2eea324e5cf956cadac1b41a2395a12","~/.cache/kdev-control/runs/repository-order-595ede29/phone/browse.png":"4f791895061b6701aa460516eca59c7e0a4d6170239066a10ddd75f08ec0b657","~/.cache/kdev-control/runs/repository-order-595ede29/phone/search.png":"650afaf05e45ab64091eaef524cee920d8722d0e8d1aa2f634304727e9556b82","~/.cache/kdev-control/runs/repository-order-595ede29/phone/long-list.png":"bff82d1e56dea736269de13dec42e268e01a15bef8d76d8e01f44da49eac7ede"}},
{"id":"attach","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"The older, more frequent local checkout led the list. The saved association raised its count from two to three. Both layouts persisted the attached files.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/visibility.txt"],"verdict":"pass","review":{"desktop/attach":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/attach.png","simplicity_verdict":"pass","simplicity":"The first result is immediately selectable without scrolling the form.","visual_verdict":"pass","visual":"The popover extends below the dialog and both result rows are fully visible."},"phone/attach":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/attach.png","simplicity_verdict":"pass","simplicity":"The sheet offers both checkouts under the selected Local tab.","visual_verdict":"pass","visual":"The bottom sheet keeps the controls and both rows clear of its bottom edge."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt":"ff97c251deb04aee2e5296d9891a5934d2f54231902ccc9609e04c41b7728573","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt":"daf72b6c87a32f9225c9d366957df5a59d6fdd8980e89de331c60f80eaf25bb5","~/.cache/kdev-control/runs/repository-order-595ede29/visibility.txt":"5a6ebfc91b38e0c8a55d3c6268fff6ed74d6aa906f0f2301ce3500b6e10e1aff","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/attach.png":"145cfd932eb650926ef5b92e12d1097920f5e1e9b9aa927c407beb0e3c98366d","~/.cache/kdev-control/runs/repository-order-595ede29/phone/attach.png":"d77f4eff79208fd7b7f0630b905959a989b24256e13c0d337fe9a7efdf8dd462"}},
{"id":"replace","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"Local and provider searches preserved the draft. The pill test checked order changes with active search, clearing and the current selection. Desktop and phone submissions kept the selected IDs and branches.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt"],"verdict":"pass","review":{"desktop/local-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/local-chip.png","simplicity_verdict":"pass","simplicity":"Typing mixed narrows the local choice without opening another form.","visual_verdict":"pass","visual":"The primary label and checkout path are separate from the search row."},"desktop/remote-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/remote-chip.png","simplicity_verdict":"pass","simplicity":"The provider match is directly selectable below the search field.","visual_verdict":"pass","visual":"The provider icon and full project name fit on one line."},"phone/local-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/local-chip.png","simplicity_verdict":"pass","simplicity":"Typing mixed narrows the local choice without opening another form.","visual_verdict":"pass","visual":"The primary label and checkout path are separate from the search row."},"phone/remote-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/remote-chip.png","simplicity_verdict":"pass","simplicity":"The provider match is directly selectable below the search field.","visual_verdict":"pass","visual":"The provider icon and full project name fit on one line."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt":"ff97c251deb04aee2e5296d9891a5934d2f54231902ccc9609e04c41b7728573","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt":"daf72b6c87a32f9225c9d366957df5a59d6fdd8980e89de331c60f80eaf25bb5","~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt":"05365a9af55ea01205a0c4f41f0660ea7eceb55f6c3f44da38c1206c2e0201b2","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt":"fbc3b4a283c56bdf73d7a87a84966824ba873ecc858e1ace5ee413cbfed939fb","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/local-chip.png":"8a56ad47625ec240100136d263c41bf7dae2a3456768388736086bc96d60b61c","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/remote-chip.png":"32a4b05a5d1e449bd95c5ee3f1b04663b60de7a8ea9b70aa66e008fc02133975","~/.cache/kdev-control/runs/repository-order-595ede29/phone/local-chip.png":"d30be8ffce6069ed7086ad858b70a10c3c891115344f988abe08008f3b424df2","~/.cache/kdev-control/runs/repository-order-595ede29/phone/remote-chip.png":"2098556cee5661d7604ab2c6f7f679747d8b11be1c091a511839d174996cc742"}},
{"id":"recover","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"A pending read and HTTP 503 kept all original matches. Empty search recovered, Refresh restored the remote leader with the query intact, and delayed usage preserved keyboard focus.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt"],"verdict":"pass","review":{"desktop/loading":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"desktop/fallback":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"desktop/empty":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"desktop/retry":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/retry.png","simplicity_verdict":"pass","simplicity":"Refresh promotes the remote without resetting the search.","visual_verdict":"pass","visual":"The remote is clearly separated from the two local rows."},"phone/loading":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"phone/fallback":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"phone/empty":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"phone/retry":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/retry.png","simplicity_verdict":"pass","simplicity":"Refresh promotes the remote without resetting the search.","visual_verdict":"pass","visual":"The remote is clearly separated from the two local rows."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt":"ff97c251deb04aee2e5296d9891a5934d2f54231902ccc9609e04c41b7728573","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt":"daf72b6c87a32f9225c9d366957df5a59d6fdd8980e89de331c60f80eaf25bb5","~/.cache/kdev-control/runs/repository-order-595ede29/vitest4.txt":"05365a9af55ea01205a0c4f41f0660ea7eceb55f6c3f44da38c1206c2e0201b2","~/.cache/kdev-control/runs/repository-order-595ede29/failures.txt":"fbc3b4a283c56bdf73d7a87a84966824ba873ecc858e1ace5ee413cbfed939fb","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/loading.png":"6c125d6f0f1954a9cab7c26d155ed6bc3713d5c4b02ad7fbf0c9560b17ea3db0","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/fallback.png":"6c125d6f0f1954a9cab7c26d155ed6bc3713d5c4b02ad7fbf0c9560b17ea3db0","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/empty.png":"f6d54f55f53c42cfea3ff0272681c4e50c714134d1228c6060eae45810528a67","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/retry.png":"8d2de52ed36f5ce453fca3bdfcde1e84d7afa6b6375e2427720177193778d5f4","~/.cache/kdev-control/runs/repository-order-595ede29/phone/loading.png":"01e05accfbde885be8ad77bb075788d42d8f5e752f631dcbea19deadaa21efe0","~/.cache/kdev-control/runs/repository-order-595ede29/phone/fallback.png":"01e05accfbde885be8ad77bb075788d42d8f5e752f631dcbea19deadaa21efe0","~/.cache/kdev-control/runs/repository-order-595ede29/phone/empty.png":"ec3955204aeda4929aa3b7ef2f0259bd0e986a4eff3a62a7369d45c9628bb06d","~/.cache/kdev-control/runs/repository-order-595ede29/phone/retry.png":"128a3ea79377ebb8e5f0eaf94ba717ce877702dd847623e5210210120a0b5af7"}},
{"id":"settings-save","attempt":1,"revision":"a6c2b6791a with working changes","digest":"0b55630f70e1068a54d181d8dfc32f6da71e5613ff5b5df985cb864923e1a6d5","observed":"Searching repo sort opened Tasks. Reset restored recent. A failed sparse PATCH kept Alphabetical as a draft. Retry, reload and a second open page reflected the saved choice. Most used then persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt"],"verdict":"pass","review":{"desktop/settings":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/settings.png","simplicity_verdict":"pass","simplicity":"A single row explains where the preference applies.","visual_verdict":"pass","visual":"The description remains legible next to other creation defaults."},"desktop/choices":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/choices.png","simplicity_verdict":"pass","simplicity":"All three options fit in one menu with a check beside the current choice.","visual_verdict":"pass","visual":"The labels are distinct and the menu stays within the viewport."},"desktop/save-error":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"desktop/saved":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/desktop/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."},"phone/settings":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/settings.png","simplicity_verdict":"pass","simplicity":"The label precedes the full-width control.","visual_verdict":"pass","visual":"The description wraps above the trigger without horizontal overflow."},"phone/choices":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/choices.png","simplicity_verdict":"pass","simplicity":"The three options appear directly under the label.","visual_verdict":"pass","visual":"The full-width menu has separate touch rows and a visible checkmark."},"phone/save-error":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"phone/saved":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/phone/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/desktop.txt":"ff97c251deb04aee2e5296d9891a5934d2f54231902ccc9609e04c41b7728573","~/.cache/kdev-control/runs/repository-order-595ede29/phone.txt":"daf72b6c87a32f9225c9d366957df5a59d6fdd8980e89de331c60f80eaf25bb5","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/settings.png":"d2eca816fd579a749bccaf58867df45b86672ab69d5b30dd036b7cd7cf0e6160","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/choices.png":"da8e939dd84466370ab88fb1d4a759218d387903085c516527aaa4aba4418632","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/save-error.png":"6dd56c6cfbc88afdb0b38508c8b131ecc8f00c1ede98b5622f887e3380fe646b","~/.cache/kdev-control/runs/repository-order-595ede29/desktop/saved.png":"1749d2b564fcfbaaab3a783436d08ef80189dff663aa645073a8f1f284b1733e","~/.cache/kdev-control/runs/repository-order-595ede29/phone/settings.png":"ee6ad6d7a8bf2c1a8ac28f5002e9a67a29c0fc205fac5ce77c5ca0297a0e9558","~/.cache/kdev-control/runs/repository-order-595ede29/phone/choices.png":"e6825327daa384f6e314a14c63a4c777a9dc06a415b10ab74b48f34a8ce5473e","~/.cache/kdev-control/runs/repository-order-595ede29/phone/save-error.png":"498cad6ce8618e37e3c9dc81cd5a7fdd9b1ee083aa51c06e5b97d7ebc8a041e5","~/.cache/kdev-control/runs/repository-order-595ede29/phone/saved.png":"62500dfe6ca0f00108b57585827732462f6b0eea0ca7a9a145f45b715afe5bb5"}},
{"id":"rank","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The comparator kept stable ties and sorted API-2 before api-10. No ambiguous path or conflicting host inherited another count.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt":"50e0febf3bb5c08a853f03e9d758db9310dee9d089d7c56e5e4742cb175637bd"}},
{"id":"scope","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/quality.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt":"50e0febf3bb5c08a853f03e9d758db9310dee9d089d7c56e5e4742cb175637bd","~/.cache/kdev-control/runs/repository-order-595ede29/override/quality.txt":"10e113903043ce6334e2fe72a4f87ad8ae123329b1df0358baac76c80411152c"}},
{"id":"browse","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The first desktop check failed because the sort button was missing. With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/red.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/smoke.txt"],"verdict":"pass","review":{"desktop/browse":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"desktop/search":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/search.png","simplicity_verdict":"pass","simplicity":"The query remains visible while Core Rank moves to the top.","visual_verdict":"pass","visual":"A tinted icon separates the override from Refresh without adding a label to the row."},"desktop/menu":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/menu.png","simplicity_verdict":"pass","simplicity":"Default marks the saved recent order while the check shows Most used.","visual_verdict":"pass","visual":"The menu aligns with the sort icon. The check and Default label have separate space."},"phone/menu":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/menu.png","simplicity_verdict":"pass","simplicity":"Default marks the saved recent order while the check shows Most used.","visual_verdict":"pass","visual":"The three radio choices fit in the inset phone menu with distinct touch rows."},"phone/browse":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"phone/search":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/search.png","simplicity_verdict":"pass","simplicity":"The query remains visible while Core Rank moves to the top.","visual_verdict":"pass","visual":"A tinted icon separates the override from Refresh without adding a label to the row."},"phone/long-list":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/long-list.png","simplicity_verdict":"pass","simplicity":"Scrolling reaches the final row while retaining the search controls.","visual_verdict":"pass","visual":"The last provider entry clears the fixed creation action."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt":"187e2d667adc1d9fe7c2a3edb88cc520f58b876c4b0a484cb855c9158f231224","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt":"ba8386bd93d62238dab1178fdaa9798f2ea187dfb4703d0afcdd0b6ef538ae8a","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt":"03aaa638b43c9408e1e89d5b260f8fdb72aec5e726e491b9a82a44a8c58911b8","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt":"0c13c74ca8e6449b492813b3518e9c0c7d8b8201cd14fb55c0d4b9145b934d5e","~/.cache/kdev-control/runs/repository-order-595ede29/override/red.txt":"8568587a69897167416d9e198b69e01ee621ec69f01ed02689e094ebe54e0d11","~/.cache/kdev-control/runs/repository-order-595ede29/override/smoke.txt":"66d04b35cbed974b6e7b5fbe4b377af624cc94c09c28cbc804d15bcddc3c8c78","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/browse.png":"1926c475dcd638e080e533f3efb7848fc099db09e8d056b9cc92e2fe798c8945","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/search.png":"66472c79d07a8c74dbea3fefa631b84ff72621b6d8f215f0dafecc5a35914a37","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/menu.png":"73c5d560151523623c3121ff9728645a2f0498d57009e823fdfe1c539d803ea0","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/menu.png":"0afd97886b2b351d639387463d0a446da72ff2e775d5af7a9eb8f647ddb279d9","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/browse.png":"9a38a41448383243e1f1fc5ab4468e8abb4577d7fc3e2bd4b623307a824e8f5f","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/search.png":"380129023edae3007da01d4376100627cd5f6c0e37cb784d97871e4df23e81a0","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/long-list.png":"da414707a846e523727f8b2732b0275e4814643b66bcf7218fab7423a5d99e74"}},
{"id":"attach","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt"],"verdict":"pass","review":{"desktop/attach":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/attach.png","simplicity_verdict":"pass","simplicity":"The first result is immediately selectable without scrolling the form.","visual_verdict":"pass","visual":"The popover extends below the dialog and both result rows are fully visible."},"phone/attach":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/attach.png","simplicity_verdict":"pass","simplicity":"The sheet offers both checkouts under the selected Local tab.","visual_verdict":"pass","visual":"The bottom sheet keeps the controls and both rows clear of its bottom edge."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt":"187e2d667adc1d9fe7c2a3edb88cc520f58b876c4b0a484cb855c9158f231224","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt":"ba8386bd93d62238dab1178fdaa9798f2ea187dfb4703d0afcdd0b6ef538ae8a","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt":"03aaa638b43c9408e1e89d5b260f8fdb72aec5e726e491b9a82a44a8c58911b8","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt":"0c13c74ca8e6449b492813b3518e9c0c7d8b8201cd14fb55c0d4b9145b934d5e","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/attach.png":"3329dcf7b52c08131f62623e383521b4d1821d07caa25df1e53e3656b22d9c53","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/attach.png":"ed3c7e00c88da60617c003f1b0b8b2f53b74123d15d3c3edf422f414353a877f"}},
{"id":"replace","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. Touch initially closed the chip menu during the opening tap. Opening on click fixed that failure. In the seeded desktop picker, Atlas Web stayed pinned until search. Alphabetical put Atlas API first and survived Refresh. Escape returned focus and reopening restored Most used.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile1.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/chip.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt"],"verdict":"pass","review":{"desktop/local-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/local-chip.png","simplicity_verdict":"pass","simplicity":"Search for mixed retains one local choice while the order changes.","visual_verdict":"pass","visual":"The highlighted sort control fits between search and Refresh. The repository name stays readable."},"desktop/remote-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/remote-chip.png","simplicity_verdict":"pass","simplicity":"One provider match stays available after changing order.","visual_verdict":"pass","visual":"The sort and refresh targets fit next to the query. The provider name and repository remain on one line."},"phone/local-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/local-chip.png","simplicity_verdict":"pass","simplicity":"Search for mixed retains one local choice while the order changes.","visual_verdict":"pass","visual":"The highlighted sort control fits between search and Refresh. The repository name stays readable."},"phone/remote-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/remote-chip.png","simplicity_verdict":"pass","simplicity":"One provider match stays available after changing order.","visual_verdict":"pass","visual":"The sort and refresh targets fit next to the query. The provider name and repository remain on one line."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt":"187e2d667adc1d9fe7c2a3edb88cc520f58b876c4b0a484cb855c9158f231224","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt":"ba8386bd93d62238dab1178fdaa9798f2ea187dfb4703d0afcdd0b6ef538ae8a","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt":"03aaa638b43c9408e1e89d5b260f8fdb72aec5e726e491b9a82a44a8c58911b8","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt":"0c13c74ca8e6449b492813b3518e9c0c7d8b8201cd14fb55c0d4b9145b934d5e","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile1.txt":"5291b5ec5de771ccad02fe7eb750f07f5ae61f4f9e7440ea180f364ff1d63a2e","~/.cache/kdev-control/runs/repository-order-595ede29/override/chip.txt":"fb7dbad053ec5a9c33671cbc2d9d1c614204ff3dac00074bf8694c2d4821a485","~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt":"50e0febf3bb5c08a853f03e9d758db9310dee9d089d7c56e5e4742cb175637bd","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/local-chip.png":"7800ac6e96205588baa85610775f94ffb207ad5c179908a55950632309b055ce","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/remote-chip.png":"80cc043121524b7670de58817b745b9bcba5f881a67663f832d41f2cdc24707b","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/local-chip.png":"47a450cb91bd424c50990e300ffa081b58b1665f7331f6a70c617473677ac069","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/remote-chip.png":"416aed26a93d821c73852d6e4c62e89a16aeae10c35039f583abf45ee341bbe0"}},
{"id":"recover","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing restored the remote leader with the query intact. The browser selected the correct first match after retry.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt"],"verdict":"pass","review":{"desktop/loading":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"desktop/fallback":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"desktop/empty":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"desktop/retry":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/retry.png","simplicity_verdict":"pass","simplicity":"Refresh promotes the remote without resetting the search.","visual_verdict":"pass","visual":"The remote is clearly separated from the two local rows."},"phone/loading":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"phone/fallback":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"phone/empty":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"phone/retry":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/retry.png","simplicity_verdict":"pass","simplicity":"Refresh promotes the remote without resetting the search.","visual_verdict":"pass","visual":"The remote is clearly separated from the two local rows."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt":"187e2d667adc1d9fe7c2a3edb88cc520f58b876c4b0a484cb855c9158f231224","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt":"ba8386bd93d62238dab1178fdaa9798f2ea187dfb4703d0afcdd0b6ef538ae8a","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt":"03aaa638b43c9408e1e89d5b260f8fdb72aec5e726e491b9a82a44a8c58911b8","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt":"0c13c74ca8e6449b492813b3518e9c0c7d8b8201cd14fb55c0d4b9145b934d5e","~/.cache/kdev-control/runs/repository-order-595ede29/override/vit-final.txt":"50e0febf3bb5c08a853f03e9d758db9310dee9d089d7c56e5e4742cb175637bd","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/loading.png":"765276eadc5c8401232c3a8e1deae9a448ec0d80c045d6d266be0407095fe014","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/fallback.png":"765276eadc5c8401232c3a8e1deae9a448ec0d80c045d6d266be0407095fe014","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/empty.png":"1cc1818d87b5d1508f06e62d164ce50ba46ff560fc5a3148a7d3460d19d5010e","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/retry.png":"2a4c1926ef66f2fcc3009b730a1f9ce9e599a9abddeaa01686c7a5a9966286b0","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/loading.png":"0e505326d1092d17efd604a54ac73eea1998887f693ca67470ff60fcebc7cbe8","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/fallback.png":"0e505326d1092d17efd604a54ac73eea1998887f693ca67470ff60fcebc7cbe8","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/empty.png":"4d1eddb89392f9ff05c1ae504045cd7cc08f7f4e627fc57a594ca191283310ff","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/retry.png":"1b81db99b3dc6d987fee5e4627092cd3aa501864d003a0cceeab72b91266a4fe"}},
{"id":"settings-save","attempt":2,"resolution":"Rechecked after the approved temporary order change on 2026-12-19.","revision":"a6c2b6791a with temporary picker order","digest":"65e42792b107cfdbef6991e072598e92629c18f9a616e01b3d57996233ac7bab","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/final-locales.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/quality.txt","~/.cache/kdev-control/runs/repository-order-595ede29/override/docs.txt"],"verdict":"pass","review":{"desktop/settings":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/settings.png","simplicity_verdict":"pass","simplicity":"A single row explains where the preference applies.","visual_verdict":"pass","visual":"The description remains legible next to other creation defaults."},"desktop/choices":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/choices.png","simplicity_verdict":"pass","simplicity":"All three options fit in one menu with a check beside the current choice.","visual_verdict":"pass","visual":"The labels are distinct and the menu stays within the viewport."},"desktop/save-error":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"desktop/saved":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."},"phone/settings":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/settings.png","simplicity_verdict":"pass","simplicity":"The label precedes the full-width control.","visual_verdict":"pass","visual":"The description wraps above the trigger without horizontal overflow."},"phone/choices":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/choices.png","simplicity_verdict":"pass","simplicity":"The three options appear directly under the label.","visual_verdict":"pass","visual":"The full-width menu has separate touch rows and a visible checkmark."},"phone/save-error":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"phone/saved":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop.txt":"187e2d667adc1d9fe7c2a3edb88cc520f58b876c4b0a484cb855c9158f231224","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone.txt":"ba8386bd93d62238dab1178fdaa9798f2ea187dfb4703d0afcdd0b6ef538ae8a","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktopCapture.txt":"03aaa638b43c9408e1e89d5b260f8fdb72aec5e726e491b9a82a44a8c58911b8","~/.cache/kdev-control/runs/repository-order-595ede29/override/mobile3.txt":"0c13c74ca8e6449b492813b3518e9c0c7d8b8201cd14fb55c0d4b9145b934d5e","~/.cache/kdev-control/runs/repository-order-595ede29/override/final-locales.txt":"996f034e9635adc7040d56c62c49ee5b8b9cccfd1cd7167d21a90153a44a5087","~/.cache/kdev-control/runs/repository-order-595ede29/override/quality.txt":"10e113903043ce6334e2fe72a4f87ad8ae123329b1df0358baac76c80411152c","~/.cache/kdev-control/runs/repository-order-595ede29/override/docs.txt":"c4204517e1b593c15af09365db74496a1484d7913e29347f332f674a5dea1ff6","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/settings.png":"d2eca816fd579a749bccaf58867df45b86672ab69d5b30dd036b7cd7cf0e6160","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/choices.png":"100e4cad877151ebbbd1f0306d21d1956b91895941bc452b441150063a6431b7","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/save-error.png":"6dd56c6cfbc88afdb0b38508c8b131ecc8f00c1ede98b5622f887e3380fe646b","~/.cache/kdev-control/runs/repository-order-595ede29/override/desktop/saved.png":"ea00fe9f30967cb1b342849b0eb19a8dd5b20deb9486e25a6a10df441cb8ba43","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/settings.png":"1aef9b0099cde7de83b8f535926c11c297af81ac25b1c198f4e04adc268e949d","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/choices.png":"87f4eb647388da64cd2ee12ae5b246f72a2c5ac87992c527f4058fc56711d426","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/save-error.png":"85dc484b5462a4ad3513f350363cc9b31bdf1bd4ea552c7b9e282f13da23b2c8","~/.cache/kdev-control/runs/repository-order-595ede29/override/phone/saved.png":"11abe0573c6b93db6c5009c84eeae7f86cce7148d8e06c4aa969d89bb8da8759"}},
{"id":"rank","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"The comparator kept stable ties and sorted API-2 before api-10. No ambiguous path or conflicting host inherited another count.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt":"bf7106430ca4799cea5b2e93539d660f98d2caec90b4835cdecbe705ab8118f7"}},
{"id":"scope","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"The hook canceled stale reads on user and workspace changes. Alphabetical skipped history. Settings loaded and round-tripped the confirmed preference.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/quality.txt"],"verdict":"pass","sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt":"bf7106430ca4799cea5b2e93539d660f98d2caec90b4835cdecbe705ab8118f7","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/quality.txt":"f386a9321cb4bac1a1de3eaafb059089cc64f9310b0a9b5a9d5f2150511fa3d3"}},
{"id":"browse","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"With a saved recent order, switching to Most used moved Core Rank first through filter changes and Refresh. Alphabetical moved Admin Rank first. The API still returned recent. Reopening put mock-user/site-rank-web first. Desktop keyboard and phone touch selected the requested modes.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt"],"verdict":"pass","review":{"desktop/browse":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"desktop/search":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/search.png","simplicity_verdict":"pass","simplicity":"The query remains visible while Core Rank moves to the top.","visual_verdict":"pass","visual":"A tinted icon separates the override from Refresh without adding a label to the row."},"desktop/menu":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/menu.png","simplicity_verdict":"pass","simplicity":"Default marks the saved recent order while the check shows Most used.","visual_verdict":"pass","visual":"The menu aligns with the sort icon. The check and Default label have separate space."},"phone/menu":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/menu.png","simplicity_verdict":"pass","simplicity":"Default marks the saved recent order while the check shows Most used.","visual_verdict":"pass","visual":"The three radio choices fit in the inset phone menu with distinct touch rows."},"phone/browse":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/browse.png","simplicity_verdict":"pass","simplicity":"The most recent remote is first and eligible local entries follow in the same list.","visual_verdict":"pass","visual":"The source icon and the smaller path line distinguish the rows."},"phone/search":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/search.png","simplicity_verdict":"pass","simplicity":"The query remains visible while Core Rank moves to the top.","visual_verdict":"pass","visual":"A tinted icon separates the override from Refresh without adding a label to the row."},"phone/long-list":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/long-list.png","simplicity_verdict":"pass","simplicity":"Scrolling reaches the final row while retaining the search controls.","visual_verdict":"pass","visual":"The last provider entry clears the fixed creation action."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt":"1e0e93ef30ec467c557e204d55b03dc8cd34ae60006f8dc216cf13f86b3f7e97","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt":"33486e46285f5676b4b130857c944d33571093207ff96aa4c7f43a546da64dfd","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/browse.png":"01578e59a2d6abd8c13c5c8e70c4acac4890b5066706cf039354efd4d17e79e8","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/search.png":"c290ae6e5bc915d2a9f8edb946502db07b6ddbda026c8d6d352679f046c77ea6","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/menu.png":"0bf13ba454fd85db132f071fbc95978965eb367f7a6b0fe4d56ff8da441542e0","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/menu.png":"e85b61d51c11e25b2af6add4a5e71a0a9e2a3b55e3285fb6de5f3e87f184c75b","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/browse.png":"e60948999feeb73cd9eff87e2532ec9ab3cff2b7360111375c7b21eb6fff72cd","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/search.png":"c38d2280239b8895773d186bf39b29eb79194c87809c70326a039e66846b06e1","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/long-list.png":"5479f86bd8516c2107ce87f8e59d89bbc0952bd8854171d4564e9e7de83ffd50"}},
{"id":"attach","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"The picker showed Most used as Default. Both layouts switched to Alphabetical and back. The saved attachment raised usage from two to three. Local branches and folder contents persisted.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt"],"verdict":"pass","review":{"desktop/attach":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/attach.png","simplicity_verdict":"pass","simplicity":"All sources shows the frequent local checkout first.","visual_verdict":"pass","visual":"The picker leaves both the search field and the first match visible."},"phone/attach":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/attach.png","simplicity_verdict":"pass","simplicity":"All sources shows the frequent local checkout first.","visual_verdict":"pass","visual":"The picker leaves both the search field and the first match visible."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt":"1e0e93ef30ec467c557e204d55b03dc8cd34ae60006f8dc216cf13f86b3f7e97","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt":"33486e46285f5676b4b130857c944d33571093207ff96aa4c7f43a546da64dfd","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/attach.png":"66401ba242a32a49301b03b7e8e2c4746b58616bc016c4b572565017ec84eac3","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/attach.png":"bfc7f72c05895a6250382d370248bdaebb3f18e5f0906ed5c947c67c143f8d28"}},
{"id":"replace","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"Desktop and phone changed both local and provider orders with an active query, then submitted the expected IDs and main branch. ","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt"],"verdict":"pass","review":{"desktop/local-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/local-chip.png","simplicity_verdict":"pass","simplicity":"Search keeps the matching local choices visible while the order changes.","visual_verdict":"pass","visual":"The highlighted sort control fits between search and Refresh. The repository name stays readable."},"desktop/remote-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/remote-chip.png","simplicity_verdict":"pass","simplicity":"One provider match stays available after changing order.","visual_verdict":"pass","visual":"The sort and refresh targets fit next to the query. The provider name and repository remain on one line."},"phone/local-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/local-chip.png","simplicity_verdict":"pass","simplicity":"Search keeps the matching local choices visible while the order changes.","visual_verdict":"pass","visual":"The highlighted sort control fits between search and Refresh. The repository name stays readable."},"phone/remote-chip":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/remote-chip.png","simplicity_verdict":"pass","simplicity":"One provider match stays available after changing order.","visual_verdict":"pass","visual":"The sort and refresh targets fit next to the query. The provider name and repository remain on one line."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt":"1e0e93ef30ec467c557e204d55b03dc8cd34ae60006f8dc216cf13f86b3f7e97","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt":"33486e46285f5676b4b130857c944d33571093207ff96aa4c7f43a546da64dfd","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt":"bf7106430ca4799cea5b2e93539d660f98d2caec90b4835cdecbe705ab8118f7","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/local-chip.png":"df5118e0609b705f44226b216412911fb9af0a8f5a92fc021e04d9acf000df7f","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/remote-chip.png":"432677524c7bfa1c79adb32761eb9bd586df7d532655e9f10fa8e4ea00853f38","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/local-chip.png":"7260611c23844344c9bb6a44209b280c320954ba5b9d5526ba0178d0d3407199","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/remote-chip.png":"62802b47c40c62253f1f15714188b5a29d589edc7bf3a2ea623948106b507783"}},
{"id":"recover","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"A delayed HTTP 503 left three matches usable. Clearing the empty state and refreshing promoted Core Rank above the more recent remote with the query intact. The browser selected the correct first match after retry.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt"],"verdict":"pass","review":{"desktop/loading":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"desktop/fallback":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"desktop/empty":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"desktop/retry":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/retry.png","simplicity_verdict":"pass","simplicity":"Refresh puts the frequent checkout first.","visual_verdict":"pass","visual":"The search and source filter remain in place above the results."},"phone/loading":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/loading.png","simplicity_verdict":"pass","simplicity":"The available rows can be chosen immediately.","visual_verdict":"pass","visual":"The list has no blocking overlay while history loads."},"phone/fallback":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/fallback.png","simplicity_verdict":"pass","simplicity":"The same choices remain available after the failed request.","visual_verdict":"pass","visual":"The search value and refresh control stay in place."},"phone/empty":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/empty.png","simplicity_verdict":"pass","simplicity":"No repositories found explains the empty list while the query remains editable.","visual_verdict":"pass","visual":"The message sits below the search row and stays clear of the create action."},"phone/retry":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/retry.png","simplicity_verdict":"pass","simplicity":"Refresh puts the frequent checkout first.","visual_verdict":"pass","visual":"The search and source filter remain in place above the results."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt":"1e0e93ef30ec467c557e204d55b03dc8cd34ae60006f8dc216cf13f86b3f7e97","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt":"33486e46285f5676b4b130857c944d33571093207ff96aa4c7f43a546da64dfd","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/vit-current.txt":"bf7106430ca4799cea5b2e93539d660f98d2caec90b4835cdecbe705ab8118f7","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/loading.png":"229591d802d37f64b7632a5292ec76b12e0b21bda4793fb29240bd387ddea5a7","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/fallback.png":"a2f9ddfb645987a4fc669b8edc09d95e87bf0bcdd401de6ba96405c5310ee9d6","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/empty.png":"12ff8bcbe985442b20d172931459fa0f9b0f602569d31ae7cc8d05479f747042","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/retry.png":"b7e23b994cf92857ffb41b15265012ba1e56d295bd54992380988cc326cf86a2","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/loading.png":"ce6e9975be2e9f7405e1b41cee30eb0289fb92875191e89a55935286ed6c7f9b","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/fallback.png":"ce6e9975be2e9f7405e1b41cee30eb0289fb92875191e89a55935286ed6c7f9b","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/empty.png":"8bdd3dacc7fef29eeb39f671351903a1bb12e1995321079b6b04739118410066","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/retry.png":"52ca62b6df572e7e09eaf1c83c9e0618d03fb24ec71733ea39ab3f43b23b0202"}},
{"id":"settings-save","attempt":3,"resolution":"Rechecked after integration with the unified picker on 2026-12-19.","revision":"6bdcabe338 with repository order","digest":"6cc26430dc12769bf550c7de42e3e8c1d531cffe6a2e9ec2484b9b79b867326e","observed":"Searching repo sort opened Tasks. Reset discarded the draft. The failed save kept the draft available, and retry synchronized a second page. The picker did not write the setting. Language, lint and type checks passed.","evidence":["~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/final-locales.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/quality.txt","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/docs.txt"],"verdict":"pass","review":{"desktop/settings":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/settings.png","simplicity_verdict":"pass","simplicity":"A single row explains where the preference applies.","visual_verdict":"pass","visual":"The description remains legible next to other creation defaults."},"desktop/choices":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/choices.png","simplicity_verdict":"pass","simplicity":"All three options fit in one menu with a check beside the current choice.","visual_verdict":"pass","visual":"The labels are distinct and the menu stays within the viewport."},"desktop/save-error":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"desktop/saved":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."},"phone/settings":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/settings.png","simplicity_verdict":"pass","simplicity":"The label precedes the full-width control.","visual_verdict":"pass","visual":"The description wraps above the trigger without horizontal overflow."},"phone/choices":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/choices.png","simplicity_verdict":"pass","simplicity":"The three options appear directly under the label.","visual_verdict":"pass","visual":"The full-width menu has separate touch rows and a visible checkmark."},"phone/save-error":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/save-error.png","simplicity_verdict":"pass","simplicity":"The retained draft can be retried directly or reset.","visual_verdict":"pass","visual":"The red error and green retry action are visible at the bottom."},"phone/saved":{"capture":"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/saved.png","simplicity_verdict":"pass","simplicity":"The new value remains visible after reload without another confirmation step.","visual_verdict":"pass","visual":"The row returns to its normal appearance and the save bar clears."}},"sha256":{"~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop.txt":"1e0e93ef30ec467c557e204d55b03dc8cd34ae60006f8dc216cf13f86b3f7e97","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone.txt":"33486e46285f5676b4b130857c944d33571093207ff96aa4c7f43a546da64dfd","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/final-locales.txt":"2715a061d030526f870e458e777d1b2c9cda2a8d0430b6d3beb5db1f6b29cc80","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/quality.txt":"f386a9321cb4bac1a1de3eaafb059089cc64f9310b0a9b5a9d5f2150511fa3d3","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/docs.txt":"b155793e2a410bef98a0529f472ac912b3d171586d70e2208dc878461fc1c36e","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/settings.png":"bb0b6e6c0c975a59e20c5d0c858e2951e28c2a88c31d321dea72c48a160f5c59","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/choices.png":"da8e939dd84466370ab88fb1d4a759218d387903085c516527aaa4aba4418632","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/save-error.png":"def561c59447640220a831d74347f0bd81e1c93d9ae11f6fc79b4a51cc333d23","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/desktop/saved.png":"1749d2b564fcfbaaab3a783436d08ef80189dff663aa645073a8f1f284b1733e","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/settings.png":"1aef9b0099cde7de83b8f535926c11c297af81ac25b1c198f4e04adc268e949d","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/choices.png":"87f4eb647388da64cd2ee12ae5b246f72a2c5ac87992c527f4058fc56711d426","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/save-error.png":"85dc484b5462a4ad3513f350363cc9b31bdf1bd4ea552c7b9e282f13da23b2c8","~/.cache/kdev-control/runs/repository-order-595ede29/pr/proof/phone/saved.png":"11abe0573c6b93db6c5009c84eeae7f86cce7148d8e06c4aa969d89bb8da8759"}}
]
```
