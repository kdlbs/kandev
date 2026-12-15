---
created: 2026-12-15
status: completed
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
legacy_specs: []
---

# Keep the sidebar PR count inside the icon

## Scope and approach

In pr-task-icon-disclosure.tsx the trigger appends a digit and a gap after
the 21px glyph. A second PR therefore takes space from the title even when
the corner is empty. Move the count into the existing task glyph on desktop
and phone. Preserve the top bar, CI logic, touch target and row height.
Apply AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.23 through .27.

## ASCII UI preview

Compact task row, desktop and phone. Brackets show the fixed slot.
The asterisk represents the spinner.

```text
Before   Title  [PR  ] 2   ...
After    Title  [PR 2]   ...
Running  Title  [PR *]   ...
                [   2]
```

The two lines depict positions within one row. If a second status symbol
fills the lower position, keep both marks. Details and the accessible name
always carry the exact total. This also avoids clipping wide counts.

## Work orders and verification

[01 Compact count](task-01-compact-count.md) has no dependencies.
Check the entire trigger width across count and CI changes, including
hydration, in desktop and phone browsers. Guard against overlapping symbols
and clipped digits. The desktop and phone checks passed. See the work order for results.
