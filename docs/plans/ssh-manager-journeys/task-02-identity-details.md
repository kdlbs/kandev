---
id: "02-identity-details"
title: "Make identity details compact and removal actionable"
status: pending
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.25
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Make identity details compact and removal actionable

Follow the [preview](plan.md). Reuse Settings rows and disclosure. Remove the duplicate read-only name row. Show custody and reference beside the kind. Place Copy beside the key disclosure. Render grouped dependencies with safe links and friendly labels where available. Keep the existing deletion guard. Test direct and bastion-mediated references, profile and session links, an unresolved owner, a race during confirmation, and successful deletion after references are cleared. Verify responsive wrapping, keyboard and touch behavior, public clipboard fidelity and external credential preservation.
