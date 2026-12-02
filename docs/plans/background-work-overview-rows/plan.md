---
created: 2026-11-28
status: completed
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
system_design:
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Implementation plan for Background Work overview rows

Make job details easier to open and disclose missing output in the overview.
One work order covers the shared row, desktop header, translations, and checks.
The existing [viewer package](../background-work-running-history/plan.md)
supplies the desktop and phone entry points.

## Technical approach

Use the dock tab title on desktop and the existing title and Close control on
phones. Make each row a native button that uses the existing detail callback.
Use the retained output and readable-output capability to choose the notice.
Keep the phone overview and detail as successive views with one list scroller
and the existing safe-area clearance and focus return.

## ASCII UI preview

UI-01 shows the Active overview after opening the desktop dock tab or phone
Panels entry. The header and filters stay fixed above the scrolling rows.
Select the whole row to open details. The chevron marks the destination.

```text
Desktop                         Phone
Dock tab: Background Work       Background Work       [Close]
[Active] [History] [Search]      [Active] [History] [Search]

[Icon] Shell    [Running] >     [Icon] Shell    [Running] >
       Output unavailable              Output unavailable
```

## Work orders

- [x] [Task 01 for overview rows and output notices](task-01-overview-rows.md)

## Verification

The desktop and phone Playwright suites passed. They cover row activation,
status alignment, output notices, narrow widths, and Back focus. See the
[work order](task-01-overview-rows.md#results) for the full verification results.
