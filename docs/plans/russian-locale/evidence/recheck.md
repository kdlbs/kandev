# Integration checks after the wording changes

After updating the [count and limit labels](control-copy.md), both
catalog checks passed. Vitest passed 315 tests in 20 files, including
the workflow step options. All 33 selected Go tests passed across six
packages. The public docs suite passed 63 tests. The page, catalog
and specification validators also passed.

The four desktop and five phone cases from the [first run](activation.md)
passed again. Two additional local Playwright checks opened a workflow,
set the repeat limit to 1, 2, 5 and 20 and changed the recipient. Both
controls retained their accessible names. The longer recipient label
fit without horizontal scrolling on desktop and phone.

The production build started with a fresh database and kept Russian
on restart. In a 568 × 320 viewport, tapping the last language worked
and rotating the viewport returned focus to the selector. The keyboard
could still switch back to English.
