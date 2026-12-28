---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
---

# GitHub PR Status Disclosure System Design

## Boundary and evidence

This design changes detailed GitHub status presentation. It does not change
provider state or the informational task-summary contract.

Source inspection shows three contributing conditions:

- `PRChecksSection` replaces aggregate counts with detailed workflow rows.
  Notices, comments, automation controls, and the refresh footer also appear conditionally.
- `CHANGE_REQUEST_CI_DESKTOP_SCROLL_CLASS` gives the whole popover a maximum
  height, not a stable height. Its header scrolls with the details.
- The chat chip requests `side="top"`. Increasing content height therefore
  moves the header away from the trigger. The header PR link has a small icon target.

The browser regression reproduced a 104 CSS pixel vertical movement before
implementation. The corrected test measures the frame and original link
coordinates across initial loading and later refreshes. The attached video
was not available for inspection.

## Requirement mapping

| Criteria for REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001 | Design section |
| --- | --- |
| .1, .4 | Stable frame and scroll ownership |
| .2, .3 | Header and asynchronous content |
| .5, .6 | Pointer, keyboard, and mobile |
| .7, .8 | Desktop height at opening |

## Status rows and PR actions

`components/integrations/change-request-check-rows.tsx` renders one row per check outcome, and
`pr-workflow-attention-row.tsx` renders the approval row. Failed and running
groups start open because the frame height is set at opening, so content
revealed later only scrolls. `pr-popover-header.tsx` owns the Open PR link and
the menus from `components/integrations/change-request-link-menu.tsx`. Menus render in a portal, and the hover
disclosure stays open while pointer or focus is inside them.

## Stable frame and scroll ownership

Use the existing Radix Popover and Drawer primitives. Do not modify their
global defaults. Apply stable geometry explicitly to GitHub status surfaces.

Desktop caps the outer height at 28rem, bounded by the dynamic viewport and
Radix's available-height constraint. The opening height is selected from the
initial content as described below. Retain current widths: 20rem for single-PR
surfaces and 24rem for multi-PR surfaces. Use a width cap for narrow
viewports. Height must be independent of result count after the first visible
frame. Preserve collision handling at opening.
Viewport resizing may recompute geometry. Data updates must not do so.

The hierarchy is an outer non-scrolling flex column, an optional fixed tab
strip, a fixed PR header, one flexible scrolling details region, a fixed merge
action row, and a fixed refresh footer. `PRMergeButton` renders in the action
row outside the scroll body. The row collapses when no merge action is
available. When a merge action appears during an opening, the outer frame and
Open PR position stay fixed and the details region shrinks to make room. Propagate `min-h-0` and flex sizing through the multi-PR
tabpanel. Avoid a second scroll container at the PopoverContent level.
The body uses `overflow-y-auto`, `overscroll-contain`, and a stable scrollbar
gutter. Check small viewports where header and footer consume more space.

Keep the same frame across PR tab selection. Each selected PR may reset its
details scroll position. Retain existing selection and unlink rules.

### Desktop height at opening

This design sets the preferred height for desktop popovers. The frame still
has a fixed height for the duration of a visible opening.

Apply the sizing at the GitHub `PopoverContent` boundary in
`PRStatusChipHoverCard`, `PRStatusChipMultiHoverCard`, `PRSingleButton`, and
`PRMultiDesktopSurface`. Use the live `PRCIPopover` and, when present, the
selector in `MultiPRCIPopover`. Keep the sizing state with the open frame so
the selected PR can change without starting another measurement.

Measure the initial content once before the popover becomes visible. Use the
actual capped width and untransformed layout dimensions. Include the frame
padding, selector, header, gaps, natural details height, and footer. Measure
the details content inside the flexible scroll body to exclude its empty
space. The existing feedback snapshot supplies already loaded check rows.
For a cold opening, allow a minimum of 9rem for the details region
so the loading rows and known status have room. A known authentication error
can size from its reconnect content. Apply that reserve only while selecting
the opening height; the scroll region must stay shrinkable inside short
drawers and an already-pinned frame.

Pin the resulting preferred height to that opening and retain the existing
28rem, dynamic viewport, and Radix available-height caps. Use the current
capped height if the frame cannot be measured at opening. Hold the size
through refresh, PR selection, Automation expansion, and exit motion. The
next opening can size from newly available content. Keep later status updates
in the existing scroll region. Use the same `usePRCIPopover` resource and
request timing for every state.

Verify a sparse cached opening with the footer directly after the details,
and a cold opening with replies delayed until after the first visible frame.
Scroll to Automation and operate the original Open PR target after the body
grows. Check both desktop entry points and the bounded multi-PR selector.

## Header and asynchronous content

`PRCIPopover` supplies explicit header, body, and footer regions. Reserve a
two-line title/author area so late author data cannot change header height.
Truncate the title within the remaining width. Preserve title detail behavior.

Render the external link as an icon with the localized accessible name and
tooltip Open PR, retaining its URL, target, and `pr-popover-pr-link` test ID. Use a 28px
desktop control height and at least 44px in both dimensions on phone/touch.
Do not change topbar click navigation to the internal review panel.

`usePRCIPopover` already returns cached results while fetching. Preserve that
resource behavior and its workspace/host/PR isolation. Show skeleton rows only
when no feedback exists and a fetch is pending. Keep the header and footer
slots mounted in all states. Skeletons are non-interactive and aria-hidden.
Use the existing localized loading/updating status. Do not replace cached
results with skeletons during refresh or invent successful checks.

Keep authentication recovery and existing errors in the body. Preserve the
known PR link even if status authentication fails. Avoid additional requests,
new retries, or a second cache. All content updates remain live.

Do not animate frame height or position during loading. Existing short opening
motion remains subject to reduced-motion handling. Loading feedback must not
depend on animation alone.

## Pointer, keyboard, and mobile

Preserve `useHoverPopover` and its pointer bridge. Wire focus presence for the
content as needed so tabbing to the link or scrolling body keeps it open.
The scroll body has a localized accessible name and a visible focus indicator.
Test Escape and focus return without overriding trigger click behavior.

Use the existing `PRStatusChipDrawer` and `PRStatusChipMultiDrawer` as the
mobile exemplars. Retain their explicit tap entry and close control. The
GitHub drawer uses a stable 80dvh frame with its existing safe-area handling.
At viewport heights of 480px or less, use the full dynamic viewport height.
Hide the decorative handle and retain the drawer title for screen readers.
Pin Close at the top right and reserve space for it in the PR header and
selector. Apply top, left, and right cutout insets to compact content padding
and offset Close by its top and right insets. This compact composition keeps
the PR action visible at 240px
height while retaining the same state, actions, and scrolling details.
Keep the drawer title, PR tabs, PR identity, and Open PR action outside the
single scrolling details body. Disable the wrapper body's scrolling only for
this composition. Do not nest it around another vertical scroller.

Reserve horizontal space inside the details scroller for the automation
switches' extended touch targets. Matching negative margins preserve the
visible content alignment. Do not clip the targets to hide overflow.
On phones, let PR tabs share the available width and wrap when needed;
each tab shows only its status glyph and PR number. Fix the phone tab
selector height to the smaller of 3.5rem and 20dvh, with rows aligned to its top.
Reserve this space for short lists so live association updates cannot move
the PR action while the multi-PR disclosure remains open. When it overflows, selection scrolls
vertically within that bound; status details retain their separate scroll owner.
Selection must leave the fixed PR action and a usable details region visible
on short screens.

Preserve current pointer-based drawer routing. Narrow fine-pointer popovers
still need viewport containment and 44px phone action targets. Share data and
handlers across both presentations. No new mobile data path is needed.

## Shared component compatibility

`change-request-ci-anatomy.tsx` and `change-request-status-chrome.tsx` also serve
GitLab and registered providers. Add only optional layout/header capabilities
with existing defaults, or use a GitHub-owned composition when simpler.
GitLab and plugin callers retain their current geometry and copy. Do not
change exported plugin contracts. Run their existing affected component tests
if implementation modifies shared rendering paths.

## Verification

Measure frame and link bounding boxes before and after separately released
summary and feedback responses. Keep differences within one CSS pixel for
subpixel rounding. Click the original link center with raw mouse coordinates
after each update. Locator auto-positioning alone can conceal this bug.

Cover topbar and chat chip, top/bottom placement, short viewport, one/multiple
PRs, tab switching, first load, cached refresh, empty/error content, and long
workflow lists. Mobile checks assert the drawer, fixed link, actual touch
target, internal scroll, safe-area containment, and no page overflow.

## Related contracts

- [Current GitHub check results](github-pr-check-results.md)
- [Shared task summaries](../../ui/system-design/pr-task-status-summary.md)
- [Feedback resource efficiency](../../ui/requirements/session-refresh-efficiency.md)
- [Implementation plan](../../../plans/stable-pr-status-disclosure/plan.md)
- [Compact desktop disclosure plan](../../../plans/compact-pr-status-disclosure/plan.md)
