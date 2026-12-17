---
id: "01-header"
specification_version: 1
title: "Move version selection into the fixed header"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-RELEASE-PR-CHANGELOG-002
system_design:
  - ../../specs/release/system-design/pr-changelog.md
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-002.2
  - AC-RELEASE-PR-CHANGELOG-002.4
  - AC-RELEASE-PR-CHANGELOG-002.5
---

# Task 01. Move version selection into the fixed header

## Summary

Keep one trigger mounted across selection changes. Extend checkWhatsNew
before replacing its native select so the checks expose the old layout.

## In scope

Use the existing localized count and accessible release label. Replace
only the dialog's selectOption calls with role-based menu interactions.
Remove unused picker props and keep versioned article headings.

## Out of scope

Leave the product filter, persistence, release generation and shared
menu defaults unchanged.

## Acceptance

1. The fixed header matches the two layouts with an inset chevron.
2. Switching and cancelling preserve the correct content and focus.
3. Both managed browser projects exercise the dialog and pass.

[Full plan preview](plan.md#ascii-ui-preview)

## ASCII UI preview

UI-01. Open What's New with three unseen releases. Current desktop layout
has the picker inside the scroller. The single-release layout moves it
beside the article title.

```text
What's New                                x
3 new releases
-------------------------------------------
[Recent Kandev releases v]
Kandev v0.109.0
```

UI-02. Proposed desktop header and expanded menu. Selecting a version
changes the trigger to that version. The first menu row restores the group.

```text
What's New          [ 3 new releases  v ]   x
--------------------+-------------------+----
Kandev v0.109.0     | 3 new releases  * |
2026-12-14          |-------------------|
                    | v0.109.0          |
                    | v0.108.0          |
                    +-------------------+
```

UI-03. Proposed phone header. Tap the full row to open the same choices
in the shared phone sheet.

```text
What's New                  x
[ 3 new releases          v ]
-----------------------------
Kandev v0.109.0
View commits   View on GitHub
...scrolling notes...
-----------------------------
Changelog
```

Keep title, selector and close fixed above the notes and Changelog fixed
below. The star represents a checkmark. Values and spacing are illustrative.
UI-01 is the comparison baseline. UI-02 and UI-03 cover AC-RELEASE-PR-CHANGELOG-002.2,
AC-RELEASE-PR-CHANGELOG-002.4 and AC-RELEASE-PR-CHANGELOG-002.5 through
the layout and switch scenarios.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/release-notes/release-notes-dialog.tsx",
    "apps/web/components/release-notes/release-heading.tsx",
    "apps/web/components/release-notes/release-entry-body.tsx",
    "apps/web/e2e/helpers/plugin-changelog.ts",
    "apps/web/e2e/tests/system/changelog-redirect.spec.ts",
    "apps/web/e2e/tests/system/mobile-plugin-changelog.spec.ts",
    "apps/packages/ui/src/dropdown-menu.tsx",
    "apps/web/hooks/use-release-notes.ts"
  ],
  "scenarios": [
    {
      "id": "layout",
      "ac": [
        "AC-RELEASE-PR-CHANGELOG-002.4",
        "AC-RELEASE-PR-CHANGELOG-002.5"
      ],
      "owner": "01-header",
      "setup": "Open with three unseen releases",
      "action": "Scroll notes and open the menu",
      "expected": "One fixed count trigger, inset icon, reachable close, checked group above divider",
      "check": "Playwright geometry and screenshots for UI-02 and UI-03",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "switch",
      "ac": [
        "AC-RELEASE-PR-CHANGELOG-002.2",
        "AC-RELEASE-PR-CHANGELOG-002.4"
      ],
      "owner": "01-header",
      "setup": "Scroll grouped notes with plugin installed",
      "action": "Choose the fourth release, toggle commits, restore group, close and reopen",
      "expected": "Older heading at top, matching GitHub target, plugin preserved, three articles restored, latest alone on reopen",
      "check": "Playwright article IDs, scroll position, links and menu state",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "keyboard",
      "ac": [
        "AC-RELEASE-PR-CHANGELOG-002.4"
      ],
      "owner": "01-header",
      "setup": "Focus selector after scrolling",
      "action": "Open, Escape, reopen, navigate with arrows and Enter",
      "expected": "Escape preserves dialog and scroll, selection updates heading and both paths restore focus",
      "check": "Playwright focus, visibility and scroll assertions",
      "surfaces": [
        "desktop"
      ]
    }
  ]
}
```

## Verification

Run from the repository root; each command is independently rooted so it can
be rerun in any order in a fresh worktree.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/system/changelog-redirect.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/system/mobile-plugin-changelog.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/whats-new-header
python3 scripts/plan.py next docs/plans/whats-new-header --json
git diff --check
```

`scripts/plan.py validate` and `next --json` check requirement and
system-design cross-references, acceptance-criterion ownership, input digests,
evidence gaps and completed status. The browser checks cover layout and switch
on desktop and phone, then keyboard on desktop.

- **layout**. Reuse the fourth shipped version as the last-seen baseline.
  Open from sidebar More. On phone open the navigation first. If the
  phone shell lacks this entry, open at desktop width in the touch project
  then resize to 390 px before interacting and record that limitation.
  Capture closed and expanded picker screenshots on both layouts. Compare
  trigger bounds before and after scrolling, 12 px inline padding, 28 px
  fine-pointer height and at least 44 px touch height. Check a long localized
  label at 320 px for overlap and horizontal overflow. Dismiss by tapping
  outside the sheet and verify the dialog stays open.
- **switch**. Use the same seed. Assert the scenario outcomes with the
  existing host IDs and plugin warning. Query portalled radio items from
  the page. Verify the group option disappears on reopen. Capture selected
  and restored headings on both layouts.
- **keyboard**. The highest risk is Escape closing both layers. Record
  focus and scroll before and after Escape, then select by keyboard.
  Retain the trace showing the selected value and focused trigger.

Record revision, dirty inputs, scenario verdicts, counts and artifact paths
in Results and summarize in the plan. Repeat affected checks after edits.

## Files likely touched

- `apps/web/components/release-notes/release-notes-dialog.tsx`
- `apps/web/components/release-notes/release-heading.tsx`
- `apps/web/components/release-notes/release-entry-body.tsx`
- `apps/web/e2e/helpers/plugin-changelog.ts`
- `apps/web/e2e/tests/system/changelog-redirect.spec.ts`
- `apps/web/e2e/tests/system/mobile-plugin-changelog.spec.ts`

## Dependencies

None.

## Risks

The shared menu renders outside the dialog DOM. A dialog-scoped locator
can miss a visible menu. Check that the release history scrolls independently.

## Parallelism

Sequential.

## Inputs

Use the [requirements](../../specs/release/requirements/pr-changelog.md)
and [design](../../specs/release/system-design/pr-changelog.md) for section
002, the existing plugin fixture and the shared dropdown radio items.

## Results

Implemented on base `337bbf63f0ec` with a dirty worktree. Changes are limited to
the work order's `Inputs` and the linked requirement/design:

- `apps/web/components/release-notes/release-notes-dialog.tsx`: mounted one
  fixed-header `ReleaseVersionPicker` on the shared dropdown radio menu with a
  checked group option, conditional separator, bounded scrollable history,
  localized count/version trigger label, 12px inline padding, 28px desktop and
  44px touch sizing, phone full-width row, close reservation, selection scroll
  reset, and unchanged plugin/footer placement. Dialog description stays
  accessible as screen-reader-only copy.
- `release-heading.tsx` and `release-entry-body.tsx`: removed the picker slot
  and always render versioned article headings.
- `apps/web/e2e/helpers/plugin-changelog.ts`: extended `checkWhatsNew` to exercise
  layout, switch and keyboard scenarios on desktop and phone with real
  portalled radio menu interactions, geometry/focus/scroll assertions,
  screenshots and evidence JSON.

TDD record: the extended desktop journey ran before the production edit and
failed with `release-version-picker-trigger` missing on the old native select
(first failure preserved in command output). After implementation, fixes
covered the persistent group option, asynchronous Radix arrow focus, menu entry
animation geometry, and close alignment. Final checks:

- `(cd apps && pnpm install --frozen-lockfile)`: passed (already up to date).
- `(cd apps/web && pnpm run typecheck)`: passed (log in private evidence).
- `(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/system/changelog-redirect.spec.ts)`:
  1 passed, 0 failed; 3 scenarios (`layout`, `switch`, `keyboard`).
- `(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/system/mobile-plugin-changelog.spec.ts)`:
  1 passed, 0 failed; 2 scenarios (`layout`, `switch`).
- `python3 scripts/list-docs.py validate`: validated 498 decisions and 2305
  specifications.
- `python3 scripts/lint-spec-files.py --all`: all specification files passed.
- `python3 scripts/plan.py validate docs/plans/whats-new-header`: validated 1
  work orders.
- `python3 scripts/plan.py next docs/plans/whats-new-header --json`:
  `action=complete`, `evidence_gaps=[]`, `can_finish=true`.
- `git diff --check`: passed.

Evidence counts: 3 passing scenario records, 10 inspected captures, 6 scenario
JSON traces and 3 command logs under private `~/.cache/kdev-control/runs/whats-new-header-final/`.
Dirty inputs: the four code files above, the modified requirement and design,
the untracked plan/work-order package, and the unchanged untracked planning
preview PNGs at the repository root. Limitation: the phone shell lacks a
What's New entry; the touch project opened the dialog at desktop width and
resized to 390px before interaction as the work order allows. UI review verdicts
are separate `simplicity_verdict` and `visual_verdict` fields below.

```json
[
  {
    "id": "layout",
    "attempt": 1,
    "revision": "337bbf63f0ec+worktree",
    "digest": "fd8ee9314e6a069f8aceaca9bf80445b7ab590652b66f79afe08c8fe4dc9e67b",
    "observed": "Desktop 1280x720: trigger 127.6x28 at y=75 stayed at the same bounds after scrolling notes to 240; inline padding computed 12px on both sides, chevron clear of label and border, close and trigger hit-tests clear, close aligned with title and trigger. Phone 390x727: full-width trigger 324x44 at y=127.5 stayed fixed after scroll 240; close 44x44 aligned with title and clear of trigger; shared sheet rows 44px, checked group above separator, version history scrollable (5833 vs 509); outside tap/click closed only the menu and kept dialog, scroll and selection. French 320px check showed '3 nouvelles versions' / 'Version de Kandev: 3 nouvelles versions' with 252/252 width, no document overflow and close reachable. Phone shell lacks a What's New entry, so the touch project opened at desktop width then resized to 390px per work order. 10 captures were inspected.",
    "evidence": [
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-layout.json",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-closed.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-expanded.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-layout.json",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-closed.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-expanded.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-320-fr.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-localized.json",
      "~/.cache/kdev-control/runs/whats-new-header-final/typecheck.log",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop-e2e.log",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-layout.json": "f7121a3b509cbe2e42f678b2f2f86a28224351eaeb0cd5f7b240d63438d99574",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-closed.png": "e52c4bb75781dda2efc3c9c5bdb0dbd10ec323e26f9d76236133252196deacb9",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-expanded.png": "a85b9b46f5e1ddde51443e99278845dafd85cc6431698c079e48197cd7f5ef0d",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-layout.json": "44fe2a1f2fcc50ea19798b8e4926d66f57e3ca62a79305b71eaafab2cf12a405",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-closed.png": "16802c5d8e4ae9bc386389e0e2016499969e6160498588a860d339ce71818170",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-expanded.png": "ed4891615312803ddcf708c765230fb33f4da01eac5ddba1e7119c15a4f164f0",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-320-fr.png": "08df1d56682e132616d427ae315e4d669b38f0ed8d4f52b3de34392bd7285d00",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-localized.json": "898cdc8f967e5c852cb0b683709324e0252c9d8ce56454105c094b232176b937",
      "~/.cache/kdev-control/runs/whats-new-header-final/typecheck.log": "b7f0fb9eac6c9100a05259a0515376903b3c0b2c72833facb6d642877946fd46",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop-e2e.log": "ea4aaafc60da2ee0319dba77e364019cb9b0ea1fa2613dc92646114c0760efbd",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile-e2e.log": "ae3e796d5db8904697fa574bb9ea97ad0af32808bec78ac238ffd21c02d99494"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-closed.png",
        "simplicity_verdict": "pass",
        "simplicity": "One fixed header trigger opens a bounded version menu from anywhere in the notes. The count names the grouped choice, and Escape or an outside click returns to the same dialog without changing scroll or selection.",
        "visual_verdict": "pass",
        "visual": "Title, 28px trigger and close are aligned on one row. The trigger has 12px inline padding with a clear inset chevron, and the bounded menu keeps the checked group option and separator above the scrollable version history. Closed and expanded captures were inspected."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-closed.png",
        "simplicity_verdict": "pass",
        "simplicity": "A full-width header row stays above scrolling notes and opens the shared bottom sheet. The checked group row restores all releases, and tapping outside dismisses only the sheet.",
        "visual_verdict": "pass",
        "visual": "Title and 44px close align above a full-width 44px selector with its inset chevron. The shared sheet has 44px rows, a checkmark and group separator, and the 320px French label fits without horizontal overflow or covering close. Closed, expanded and 320px captures were inspected."
      }
    }
  },
  {
    "id": "switch",
    "attempt": 1,
    "revision": "337bbf63f0ec+worktree",
    "digest": "fd8ee9314e6a069f8aceaca9bf80445b7ab590652b66f79afe08c8fe4dc9e67b",
    "observed": "Both managed projects: grouped notes with the installed plugin scrolled to 240, then selected the fourth release v0.106.0 from the portalled radio menu. Heading 'Kandev v0.106.0' appeared at scroll top (scroll 0) with trigger 'Kandev release: v0.106.0', matching GitHub release link, plugin warning and Changelog footer preserved, and View commits toggled to View entries. Restoring the group returned three host articles [v0.109.0, v0.108.0, v0.107.0] in order at scroll 0. Closing and reopening showed latest alone v0.109.0; the reopened menu omitted the group option and separator and marked v0.109.0 checked. Selected and restored captures were inspected on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-switch.json",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-selected.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-restored.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-switch.json",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-selected.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-restored.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-switch.json": "6d40a72f4d949c235749d96afe1165a075632065207759a070bd4b771f46e918",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-selected.png": "dd6fbf8a0c392bd16c768791c1ecc65abfd8b798e5169d878d94b07179aaa245",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-restored.png": "69e9fd6991a3ac240bf75cec1a4214e146e600df5dab56a0ed477670927b723a",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-switch.json": "6d40a72f4d949c235749d96afe1165a075632065207759a070bd4b771f46e918",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-selected.png": "bc65edaef0a6e6362e630778046f932df1174f70cf4cc2785c6a2e9ea3726c1d",
      "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-restored.png": "5b8def27e810317d7c52f81690edbc720fab0f699148265df171c7b333f6c04c"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting a release updates the fixed header value and shows one versioned article at scroll top, while plugin notes and the Changelog footer remain available. Restoring the group and reopening produce the expected single latest release.",
        "visual_verdict": "pass",
        "visual": "Selected and restored captures agree with their trigger values and article headings. The plugin highlight and footer stay below the host-release switch, and the reopened menu hides the group and separator while marking the latest version checked."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/whats-new-header-final/mobile/whats-new-phone-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection, commit toggle, group restore and reopen outcomes work through the phone bottom sheet with no extra steps.",
        "visual_verdict": "pass",
        "visual": "Selected and restored captures show the updated selector and versioned headings with plugin content preserved and no clipping or overlap; the reopened phone menu has no group row or separator."
      }
    }
  },
  {
    "id": "keyboard",
    "attempt": 1,
    "revision": "337bbf63f0ec+worktree",
    "digest": "fd8ee9314e6a069f8aceaca9bf80445b7ab590652b66f79afe08c8fe4dc9e67b",
    "observed": "Desktop: scrolled notes to 240 and reached the selector by Tab from dialog focus. Enter opened the menu with the group option checked. Escape dismissed only the menu, preserved the dialog and scroll 240 and the three-article grouped selection, and returned focus to the trigger. Reopening with Enter, ArrowDown navigation reached v0.106.0 and Enter selected it: heading 'Kandev v0.106.0', trigger aria-label 'Kandev release: v0.106.0', scroll reset to 0, and focus returned to the trigger. Trace recorded in whats-new-desktop-keyboard.json.",
    "evidence": [
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-keyboard.json",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-keyboard-selected.png",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-keyboard.json": "400996564284cfcf749b9e46f95cbd37f53ad46bb146d619514b19558283cc15",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-keyboard-selected.png": "f4b4280b8a30cccbd850472250cff3e9185928d6174cbe34c34d82cae0f59fa8",
      "~/.cache/kdev-control/runs/whats-new-header-final/desktop-e2e.log": "ea4aaafc60da2ee0319dba77e364019cb9b0ea1fa2613dc92646114c0760efbd"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/whats-new-header-final/desktop/whats-new-desktop-keyboard-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard Enter and Escape operate the menu without closing the dialog, preserve scroll, and arrow plus Enter selection updates the heading while returning focus to the trigger.",
        "visual_verdict": "pass",
        "visual": "The selected capture shows the updated v0.106.0 trigger focused above the matching versioned heading at the top of the notes."
      }
    }
  }
]
```
