---
id: "01-bastion-continuation"
title: "Make the bastion detour explicit"
status: pending
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.24
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Make the bastion detour explicit

Follow the [preview](plan.md). Implement the labelled New bastion view, one context-specific Back or Use bastion action, and editor selection awaiting explicit save. Keep the generic Connections view for independent bastions. Ensure dirty-save failures focus the error. Exercise new destination and saved destination, cancel before save, cancel after save, unavailable and ready bastion, edit conflict, outer executor context, browser history, and a legacy return bookmark. Assert selected IDs and request counts at every step. Do not expose a nested bastion control in the direct bastion form.
