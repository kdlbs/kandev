---
created: 2026-12-19
status: implemented
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
legacy_specs: []
---

# Implementation Plan: Workspace slot freshness

## Overview

Correct the session comparison shipped in #5943. Workspaces owns slot authorization and the session freshness contract in [the active requirements](../../specs/workspaces/requirements/task-environment-focus.md#req-workspaces-task-env-manager-010-session-freshness). Keep the [completed panel package](../task-environment-focus/plan.md) as historical evidence.

## Scope

Cover effective environment slots, capture, comparison and refresh together. Exclude #5890 reload, task-scoped secrets, MCP, file editing, new provider transports and changes to launch or reset semantics.

## Technical approach

On main at 1e7ccc199f, launch with a profile key bound through a slot to A. Point it at B or write a new value to A without changing the profile. In environment/environment.go, definitionIdentity still returns the workspace and slot pair. In lifecycle/launch_environment_record.go, secretValueRevisions skips the empty direct SecretID. Both calls in fingerprint.go therefore reproduce the same digests. Even a forced pending check returns an empty diff. PatchWorkspaceProfileSecretBindings also returns without publishing, and secret.changed currently carries a raw ID.

Follow [provisioning identity](../../specs/workspaces/system-design/task-environment-focus.md#effective-workspace-slots). First bind version 4 evidence to the exact authorized release. Then compare current metadata in environment_conflicts.go. Finally route redacted invalidations into the existing session query. Task 01 makes explicit checks reliable. Task 02 depends on that result for live notifications and browser recovery. No schema migration or new UI.

## ASCII UI preview

### UI-01: Existing freshness states

Desktop dock and phone Views share this content for AC-WORKSPACES-TASK-ENV-MANAGER-010.2, AC-WORKSPACES-TASK-ENV-MANAGER-010.3, AC-WORKSPACES-TASK-ENV-MANAGER-010.4.

```text
Before rebind   Chat    [no warning]       Environment   Current
After rebind    Chat    Fresh environment needed  [Environment]
                Panel   TOKEN (definition changed)
After rotation  Panel   TOKEN (secret rotated)
Unverified      Panel   Unknown  [Retry]
Fresh launch    Chat    [no warning]       Environment   Current
```

Preserve current layout and localized copy. These labels illustrate state only. Only the panel names keys. Keep any prior warning qualified during uncertainty. Verify both layouts in recovery.

## Tests

- AC-WORKSPACES-TASK-ENV-MANAGER-010.1, AC-WORKSPACES-TASK-ENV-MANAGER-010.3 (delivery) TestLaunchRecordSlotSnapshot in launch_environment_revision_order_test.go. Compare delivered fixture and persisted digest against independent expected snapshots.
- AC-WORKSPACES-TASK-ENV-MANAGER-010.1 (selection) TestTaskEnvironmentPendingSlotSelection in launch_environment_record_test.go and existing provider policy tests. Assert lookup counts and exact sorted diff.
- AC-WORKSPACES-TASK-ENV-MANAGER-010.1, AC-WORKSPACES-TASK-ENV-MANAGER-010.2, AC-WORKSPACES-TASK-ENV-MANAGER-010.3 (trust) TestTaskEnvironmentPendingSlotTrust in launch_environment_record_test.go. Read back the stored row and check execution fences and redaction.
- AC-WORKSPACES-TASK-ENV-MANAGER-010.4 (routing) TestSlotBindingInvalidation in profile_secret_bindings_test.go, TestSecretRotationInvalidation in change_events_test.go and TestSecretChangedRoutesByScope in secret_notifications_test.go. Assert exact payloads, recipient sets, duplicate suppression and sanitized publisher failures.

## E2E tests

Recovery covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1, AC-WORKSPACES-TASK-ENV-MANAGER-010.2, AC-WORKSPACES-TASK-ENV-MANAGER-010.3, AC-WORKSPACES-TASK-ENV-MANAGER-010.4 in task-environment-panel.spec.ts (chromium) and mobile-task-environment-panel.spec.ts (mobile-chrome). Use the existing freshness journeys with real slot writes and a fresh execution.

## Work orders

- [x] [Task 01: Verify effective slot freshness](task-01-slot-freshness.md)
- [x] [Task 02: Refresh chat and panel after slot changes](task-02-slot-invalidation.md)

## Decisions

2026-12-19, design review of the requested slot fix. AC-010.1 through AC-010.4 retain their existing contract. Explicitly classify equal-value repoints and unavailable proof, require both authorities in trust, and replace ambiguous Org routing with one signal per workspace in routing and recovery. Run delivery, selection and trust before routing and recovery. No implementation evidence exists yet.

## Rollout

Flag the version change for the PR description and release-highlight assessment once a PR exists. All version 3 sessions, including direct-only sessions, show Unknown until fresh provisioning. The current envPanelPendingUnavailable message and Retry control in Environment explain how to recheck. Retry can recover a transient read failure but cannot upgrade a legacy baseline. The existing message does not explain that distinction. Include fresh provisioning guidance in the rollout note. Do not recommend destructive reset.

## Verification results

Task 01 and Task 02 passed. `task01-required.log` and `task01-verbose.log` cover the version 4 launch record, effective slot selection, delivery snapshot evidence, and dual-authority pending trust tests. `task02-required.log` and `task02-routing-verbose.log` cover slot batch invalidation, Shared and Org routing, redacted WebSocket routing, and frontend refresh scope. `web-vitest.log` reports 15 files and 100 tests passing; `web-typecheck.log` and `web-prettier.log` passed; `lint-go-changed.log` reports 0 issues. Chromium and mobile-chrome host E2E runs (`chromium.log`, `mobile.log`) each passed the workspace slot freshness journey, with ten reviewed captures under `captures-chromium` and `captures-mobile`. `git diff --check` passed. Evidence paths and SHA-256 hashes are recorded in each work order.

## Risks

A later lookup can falsely certify an unapplied rotation. An Org update routed only to the editor misses other authorized sessions. Older records, including direct-only version 3 records, lose verified status until fresh provisioning.
