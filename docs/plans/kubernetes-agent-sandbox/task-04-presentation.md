---
id: "04-presentation"
title: "Configure workloads and display compute state"
status: done
wave: 4
depends_on: ["03-lifecycle"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.2
  - AC-EXECUTORS-K8S-SANDBOX-001.6
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Configure workloads and display compute state

## Scope

Extend internal/kubernetes/sessions.go, kubernetes-workload-card.tsx and existing task status surfaces. Add localized labels in all locales. Test source switching, inline errors, permissions, paused versus missing, keyboard focus and phone layouts.

## Acceptance

A profile administrator can save an inline Sandbox or SandboxTemplate, a namespaced template reference, or a warm pool reference. The connection test identifies unsupported APIs, denied operations, and controller readiness problems.

Authorized users see running, pausing, paused, starting, missing, or unknown compute state separately from session state on cards, task lists, and the profile’s Active sessions view. Phone users can configure and inspect the same workloads.

## Boundaries

Use the existing executor and task ownership checks. Cluster installation in production and automatic expiration are outside this order.

## Profile and task status preview

```text
Desktop profile
  Workload type  [Sandbox v]     Source  [Warm pool v]
  Warm pool      [team-workers                       ]
                 [Test connection]

Phone profile
  Workload type
  [Sandbox                 v]
  Source
  [Warm pool               v]
  Warm pool
  [team-workers             ]
  [Test connection]

Task card / list / Active sessions
  Session: Cancelled    Sandbox: Paused
```

Use the [plan](plan.md) for the shared responsive behavior.

## Targeted verification

```sh
cd apps/web
pnpm e2e:run --project=chromium kubernetes-sandbox-profile
pnpm e2e:run --project=mobile-chrome kubernetes-sandbox-profile
```

## Results

- Profile settings preserve drafts when changing sources. Saving and testing send only the selected source. Localized errors appear beside invalid source and workspace fields.
- Active sessions and the existing task status disclosures show Sandbox compute state separately from the Kandev session state. The phone layout stacks the profile fields and uses the existing touch status drawer for task lists and cards.
- Frontend type checking, focused lint, localization checks, and 157 focused unit tests passed. Both profile Playwright scenarios passed against a production web build and the local backend executable. The scenarios used real profile persistence and stubbed diagnostics and session inventory responses. A temporary Playwright configuration omitted unrelated global fixture checks after the managed runner's delivery fixture failed to build. A later run passed both browser scenarios with the standard managed configuration under a 10 GiB systemd limit.
