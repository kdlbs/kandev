---
id: "02-startup-activation"
title: "Apply instance policy on save and startup"
status: in_progress
wave: 2
depends_on: ["01-runtime-admission"]
plan: plan.md
requirements:
  - REQ-EXECUTORS-HOST-001
acceptance_criteria:
  - AC-EXECUTORS-HOST-001.1
  - AC-EXECUTORS-HOST-001.3
  - AC-EXECUTORS-HOST-001.7
  - AC-EXECUTORS-HOST-001.8
  - AC-EXECUTORS-HOST-001.9
  - AC-EXECUTORS-HOST-001.5
system_design:
  - ../../specs/executors/system-design/control-plane-execution.md
---

# Apply instance policy on save and startup

## Scope

Own the settings record, revision-checked browser API, authorization and deployment-list parsing. Test authenticated single-tenant admins, multi-tenant operators, org admins, the auth-disabled administrator and unauthenticated callers with auth enabled, PATs and task credentials. Test conflicting saves, failed persistence, launch/save races and restart after a partial drain. Prove a locked type stays disabled across UI changes and a disabled worker is stopped using its executor. Wire deployment configuration only after all launch guards exist. Gate readiness and reconcile surviving local task, utility and shell processes. Cover repeated startup, PID reuse, cleanup failure and worker recovery.

Likely files and packages: `apps/backend/internal/{common/config,backendapp,agent/managedruntime,agent/runtime/lifecycle}`. Remote helper replacements are outside this order.

## Acceptance and verification

Use owned child processes in a restart integration test. Confirm exit precedes active readiness. Inject unverifiable identity and failed stop, verify admission remains closed and stored profiles, sessions and checkouts survive. Start with failing tests for these cases.

```sh
make -C apps/backend test
(cd apps/backend && go run ./cmd/sqlguard ./internal && go test -tags fts5 -trimpath -race ./internal/persistence/storeconformance -count=1)
```

## Results

Focused Go tests passed for deployment configuration, durable revisions, browser-operator authorization, and fencing concurrent launch admission. The workspace-preserving stop regression test, SQL guard, and SQLite store conformance and policy race tests passed. Both browser projects confirmed that an existing host shell was gone before the policy reported active and that the saved restriction survived a backend restart.

Phone validation used mobile Chrome emulation. No physical phone was available.
