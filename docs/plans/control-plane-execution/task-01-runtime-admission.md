---
id: "01-runtime-admission"
title: "Enforce placement and host process admission"
status: in_progress
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-HOST-001
acceptance_criteria:
  - AC-EXECUTORS-HOST-001.1
  - AC-EXECUTORS-HOST-001.2
  - AC-EXECUTORS-HOST-001.3
  - AC-EXECUTORS-HOST-001.9
  - AC-EXECUTORS-HOST-001.4
system_design:
  - ../../specs/executors/system-design/control-plane-execution.md
---

# Enforce placement and host process admission

## Scope

Compute the effective set from both sources and the Local dependency. Test independent Worktree, Local, Docker and Kubernetes restrictions, legacy type normalization and plugin remote placement. Introduce a revisioned policy snapshot and inject it into task admission, delayed dispatch, host discovery, hostutility and terminal services. Exercise the enabled policy internally before wiring its public startup switch. Inventory direct process starts and classify each by destination.

Likely files and packages: `apps/backend/internal/{backendapp,agent/runtime,agent/hostutility,agent/loginpty,quickterminal}`. Remote helper replacements are outside this order.

## Acceptance and verification

Record zero calls to workspace preparation and process launch for blocked starts from API, MCP and workflow paths. Start and resume a worker with an empty host agent PATH. Test normal local execution with policy off. Start with failing tests for these cases.

```sh
make -C apps/backend test
```

## Results

Focused Go tests passed for policy parsing, the Local and Worktree dependency, and refusal before lifecycle setup. Desktop and phone browser tests confirmed the host shell API rejects new starts after activation. The full backend suite encountered shell fixture failures and test timeouts. Live worker launch and resume evidence is pending.

Live worker launch and resume require a configured remote worker and credentials. Verify AC-EXECUTORS-HOST-001.4 there before closing the live-worker validation work. Phone checks used Chrome emulation.
