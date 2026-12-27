---
status: active
system: disambiguate-waiting
created: 2026-12-26
owners: [kandev]
---

# Background activity after a turn

A person returning to a waiting conversation needs to know whether the agent
is still doing work. A provider can give a complete list, including an empty
one. Silence or an incomplete list leaves activity uncertain.

## Requirements

### REQ-DW-EVIDENCE-001: Consistent waiting indicators

- **AC-DW-EVIDENCE-001.1:** When the final job ends and the agent resumes
  independently, then returns to waiting with an authoritative empty list,
  the session shall immediately lose its background spinner and active chip
  even if a helper process survives. A delayed older report or reload shall
  leave both clear. A sibling still working shall retain its own indicator
  and keep the task marked active.
- **AC-DW-EVIDENCE-001.2:** While a waiting session has confirmed active
  provider work, desktop sidebar and phone session picker shall show background
  activity and its composer shall show the existing job count and details.
  A missing host observation shall leave provider evidence intact. Ending
  the final job shall clear both active indicators without another prompt.
- **AC-DW-EVIDENCE-001.3:** When reliable coverage is unavailable, an observed
  detached launch with a matching live process shall show a spinner and a
  distinct accessible process indicator in that session's composer on both
  devices. Users shall be able to inspect its basis without receiving a
  fabricated job count or stop action. Loss of live evidence, resumption or
  session replacement shall clear the fallback. Operators shall be able to
  identify the matching process in local diagnostics without command arguments
  or environment data.

## Exclusions

Prompt admission, notification policy, workflow moves, historical job access
and foreground controls retain their existing rules. The task aggregates
sessions. A composer describes only its selected session.
