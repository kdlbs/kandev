---
id: 01-readiness
title: Verify provider and upgrade readiness
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLATFORM-BG-GRADUATION-001
acceptance_criteria:
  - AC-PLATFORM-BG-GRADUATION-001.3
  - AC-PLATFORM-BG-GRADUATION-001.4
system_design:
  - ../../specs/platform/system-design/background-work-graduation.md
---

# Verify provider and upgrade readiness

## Summary and scope

Establish the enabled baseline before changing production code. Use the
existing adapter E2E harness under apps/backend/internal/agentctl/server/adapter/e2e,
particularly native_codex_test.go and opencode_plugin_test.go. Extend opt-in
coverage only for missing behavior. Do not change runtime defaults, production
accounts or user tasks. No visual changes in this order.

## Acceptance and risks

1. AC-PLATFORM-BG-GRADUATION-001.3. In a disposable local workspace use the
   current managed launch payload and a signed-in Claude ACP session. Request
   two short background shell jobs that print distinct markers after a delay.
   Observe two independent IDs, reconnect the viewer and verify active counts
   and terminal history against the actual markers. Use native Codex with its
   own flag explicitly enabled to exercise a supported targeted stop on one
   disposable job while its sibling finishes. Confirm stale repeats have no
   effect. Capture redacted provider, version, job identity and terminal outcome.
   If a provider cannot generate a job, record the gap. A foreground command,
   a skipped test or a fake response cannot establish live support.
2. AC-PLATFORM-BG-GRADUATION-001.4. Search deployment templates and available
   operator guidance for deliberate opt-outs. Record known reliance separately
   from unknown installation usage. On a disposable previous release set the
   override false, restart, verify inspection is hidden and preserve a database
   copy for 02. Record the previous binary version. Document the loss of this
   control and escalation of any concrete operator blocker before proceeding.

## Verification

```sh
codex --version
claude --version
git grep -n -E 'KANDEV_FEATURES_AGENT_BACKGROUND_WORK|features\.agentBackgroundWork' -- ':!docs/plans/**'
(cd apps/backend && KANDEV_OPENCODE_REAL_E2E=1 go test -trimpath -tags=e2e -count=1 -v ./internal/agentctl/server/adapter/e2e -run '^TestOpenCodePluginPackagedShellOutcome$')
(cd apps/backend && go test -trimpath -count=1 ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agentctl/server/adapter/transport/acp -run 'Background|Workload|ChildInterrupt')
```

Run the live procedure above through Kandev. The OpenCode test installs
pinned CLI packages with a simulated provider. Keep its evidence separate.
Use an isolated copy of the pre-change binary for the baseline.

## Results

Baseline be4b7e352d4f. A disposable process-manager test using the adapter
E2E harness observed two Claude ACP 0.117.1 jobs (CLI 2.1.322, IDs ending
JhwU1DFN and d2QTzDxG). Both ended and wrote their distinct markers. Native
Codex 0.167.0 reported two running terminals. A targeted stop on 0cdba42
prevented its marker, a duplicate failed and dcb8b80ca68 completed normally.
The packaged OpenCode 2.2.0 and 2.4.2 checks used a simulated provider.
Focused ACP and Codex tests passed. Viewer reconnect is checked separately
with Playwright fixtures, outside the live transport harness.

No intentional opt-outs found in tracked deployment files. External usage
is unknown. An isolated baseline stored false and returned false after
restart. Preserved a SQLite copy and the previous executable for 02.
The upgrade notice in public configuration documents the loss of this control.
