# Task 02 visual review corrections

The focused sidebar regression reproduced the missing default utilities
before the correction. The expanded default desktop sidebar now keeps Quick
Chat and Quick terminal together directly under the picker and above Home
with Kanban off. Its new task control disappears. The first integrated desktop capture also caught that the active sidebar
renderer owns both projected defaults and saved layouts. Focused coverage
now exercises that renderer and recognizes the default node order after
a reset. The saved-layout journey keeps one copy of each explicitly saved shortcut and verifies that the
default utility row does not appear there.

The Kanban icon is 16px and aligns with the center of the first label line.
The switch stays centered on the full row. Browser geometry checks verify
both alignments in the On and Off states. The phone Home launcher uses the
standard visible button face, a target at least 44 CSS pixels high, and
matching horizontal padding. The phone settings captures keep the full Apps
card and the next section heading in view and check their separation.

## Captures

The matrix covers Chromium at 1440 × 900 and 1024 × 768 and mobile Chrome
at 390 × 844. Light and dark captures include Apps On, Off, unsaved, saving
and conflict, enabled and disabled Home and its navigation, and the direct
task link with the return affordance visible while Kanban is off. Desktop
includes the disabled command palette. Phone includes the top and Settings
row of the menu for both app states. The pseudo locale and read-only views
have separate captures. The 66-image index is
`/root/.cache/kdev-control/runs/workspace-apps-1b/visual-corrections/visual-index-r13.txt`. Its SHA-256 is
`58314900a504516a83a033edcab08de0fe485a2f09ff7c945774bf0e7c89ace9`.

## Regression replay

The 66 focused sidebar and layout cases and the 67 focused workspace, plugin, routing
and save cases passed. Typecheck and changed-file checks passed. The backend
replay covered the cold boot regressions, plugin metadata projection, HTTP
400 and 409, viewer and outsider refusal, Office-bound refusal, atomic unit
move, clone response and event readback, and the first save from a workspace
update event. SQLite and PostgreSQL both passed initial version precision,
first save and persisted preference readback. The earlier review receipt
records the negative controls and names the backend cases.

All 24 managed cases passed across the grouped run and the exact desktop
retry. The first Chromium detail run timed out while it was waiting for
the recovery URL and reported the expected URL at the timeout. The same
case passed in isolation on the same build. Both visual journeys passed
in the grouped run.

The scenario receipts point to byte-identical copies under
`/root/.cache/kdev-control/runs/6215v13`. The index lists the original captures.
