---
id: "03-journey-verification"
title: "Exercise complete SSH manager journeys"
status: pending
wave: 2
depends_on: ['01-bastion-continuation', '02-identity-details']
plan: plan.md
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.22
  - AC-EXECUTORS-SSH-CONNECTIONS-004.23
  - AC-EXECUTORS-SSH-CONNECTIONS-004.24
  - AC-EXECUTORS-SSH-CONNECTIONS-004.25
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Exercise complete SSH manager journeys

Implement the [journey matrix](journey-matrix.md) by extending the nearest existing Playwright fixtures and specs. Keep one browser journey per related user outcome and use Go wire coverage for transport permutations that do not change the UI. Test desktop Chromium and mobile Chrome with a freshly built QA bundle. Run live scenarios against disposable targets, record exactly what passed, and replay the affected journeys after fixes. Capture and inspect desktop and phone screenshots at the decision points. Run every test runner within a systemd scope with MemoryMax=10000000000 and MemorySwapMax=0. Refresh the isolated lab after verification.
