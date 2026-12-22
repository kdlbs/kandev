---
id: "03-keep-failures-in-details"
specification_version: 1
title: "Keep failures in expanded operation details"
status: done
wave: 3
depends_on: [02-render-and-anchor]
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-COMPACT-ACTIVITY-003
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-003.4
  - AC-UI-COMPACT-ACTIVITY-003.5
---

# Keep failures in expanded operation details

Remove the failure total from collapsed and expanded headers in Task Chat and Quick Chat. Keep the command outcome and exit code visible after expansion.

Verify that the header has no failure total before or after expansion, and that failed operations and their details remain inspectable on desktop and phone.
