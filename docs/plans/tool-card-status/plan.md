---
created: 2026-12-26
status: in_progress
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Tool card status

[Issue #6205](https://github.com/kdlbs/kandev/issues/6205) reports two false
completion cues in task chat. A permission approval can mask a failed or
running tool, and an inactive subagent can show Completed without a final
result.

Apply [the compact chat activity contract](../../specs/ui/requirements/compact-chat-activity.md)
to the existing card renderers. Test the tool status with and without a
permission response, and test the subagent status as the active turn changes.
The scope is limited to presentation and its regression coverage.

## ASCII UI preview

UI-01 uses the same transcript rows on desktop and phone. Use the existing
phone layout and disclosure targets.

```text
Before                           After
Run session tests     [check]    Run session tests     [error]
Inspect session logs  [check]    Inspect session logs  [?] Unknown
```

A running approved tool shows the spinner. A subagent in its own active turn
still shows Working.

## Work orders

- [ ] [Task 01: Show supported tool outcomes](task-01-tool-card-outcomes.md)
