---
created: 2027-01-01
status: pending
requirements:
  - REQ-PLUGINS-CARDREFRESH-001
  - REQ-PLUGINS-CARDREFRESH-002
  - REQ-PLUGINS-CARDREFRESH-003
system_design:
  - ../../specs/plugins/system-design/chat-home-card-refresh.md
legacy_specs: []
---

# Implementation plan · Cards that update on a schedule

## Overview

Read the [requirements](../../specs/plugins/requirements/chat-home-card-refresh.md) and
[design](../../specs/plugins/system-design/chat-home-card-refresh.md). The two work orders can run
at the same time: one is Go only, one is web only, and they meet at the design's contract.

## Work orders

- [ ] [Task 01 · Schedules, ticker and tool](task-01-server.md)
- [ ] [Task 02 · Card footer and actions](task-02-web.md)

Task 02 merges task 01 before its browser test.

## Risks

- A card tool may need a permission answer in some agent profiles, which stalls unattended runs.
  Task 01 checks this with a real Home chat before finishing and reports it.
