---
created: 2026-12-01
status: done
requirements:
  - REQ-OFFICE-RUNTIME-001
system_design:
  - ../../specs/office/system-design/runtime-01.md
legacy_specs: []
---

# Office sidebar error badge

The sidebar exposes each unresolved failure through the existing run detail page.
[The work order](task-01-link-failed-runs.md) covers the menu, links, and browser
verification. Reuse inbox records and exercise the paused-agent flow in the same
suite to check that recovery controls still work.

## ASCII UI preview

UI-01: Office desktop agent row

```text
Project Lead                       [1 error]  -> Failed run
Project Lead                      [2 errors]  -> Menu
                                  +----------------------------+
                                  | Executor unavailable  a1b2 |
                                  | Model not supported   c3d4 |
                                  +----------------------------+
```

The badge controls navigation under `AC-OFFICE-RUNTIME-001.12`. The menu can
scroll within the viewport. On phones, run history is available from the
agent page in Office navigation.
