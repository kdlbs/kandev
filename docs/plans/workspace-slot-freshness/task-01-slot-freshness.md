---
id: "01-slot-freshness"
specification_version: 1
title: "Verify effective slot freshness"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.3
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 01: Verify effective slot freshness

## Summary

Reproduce the empty diff in TestTaskEnvironmentPendingSlotSelection before editing production code. Carry the delivered target and snapshot revision through comparison for explicit pending checks.

## In scope

- Extend Shared and Org snapshot internals to return a transient nonce revision with the authorized release. Preserve direct revision timing, validation, audit and warm resume. Finalize the record using evidence from the strict resolver callback. Never put evidence on a serializable definition.
- Use the selected groups after provider policy, including indexed key handling. Bind current resolution to the authenticated task, workspace and execution. Treat unsupported overlays or ambiguous evidence as unknown. Validate version and digest completeness. Require independent viewer and execution authority before metadata access. Keep raw target identifiers out of release diagnostics.

## Out of scope

Live invalidation and browser recovery belong to Task 02. Preserve launch policy, direct references and warm resume. Exclude reload, MCP, files and task secrets.

## Acceptance

- Effective target changes and same-target rotations yield distinct causes on explicit comparison.
- Incomplete evidence yields unknown without affecting admission, delivery or exposure accounting.
- The recorded revision belongs to the delivered snapshot even across concurrent edits.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/environment/environment.go",
    "apps/backend/internal/agent/runtime/environment/fingerprint.go",
    "apps/backend/internal/agent/runtime/environment/fingerprint_test.go",
    "apps/backend/internal/agent/runtime/environment/effective_indexed.go",
    "apps/backend/internal/agent/runtime/environment/effective_indexed_test.go",
    "apps/backend/internal/agent/runtime/environment/selection.go",
    "apps/backend/internal/agent/runtime/environment/provider_policy.go",
    "apps/backend/internal/agent/runtime/environment/preflight.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_slots.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_profile_slots.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_revision_order_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_provider_policy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/slot_freshness_test_helpers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_slot_freshness_regressions_test.go",
    "apps/backend/internal/secrets/shared_service.go",
    "apps/backend/internal/secrets/shared_store.go",
    "apps/backend/internal/secrets/org_service.go",
    "apps/backend/internal/secrets/org_store.go",
    "apps/backend/internal/secrets/value_revisions.go",
    "apps/backend/internal/secrets/slot_metadata.go",
    "apps/backend/internal/secrets/slot_metadata_test.go",
    "apps/backend/internal/secrets/service.go",
    "apps/backend/internal/secrets/shared_resolve_test.go",
    "apps/backend/internal/secrets/shared_slot_log_test.go",
    "apps/backend/internal/secrets/org_service_test.go",
    "apps/backend/internal/secrets/team_management_test.go",
    "apps/backend/internal/task/models/executor_ownership.go",
    "apps/backend/internal/task/service/executor_admission.go",
    "apps/backend/internal/task/service/executor_ownership_test.go",
    "apps/backend/internal/task/service/profile_secret_bindings.go",
    "apps/backend/internal/automation/store.go",
    "apps/backend/internal/automation/slot_principal.go",
    "apps/backend/internal/automation/slot_principal_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/secrets/user_visible_store.go",
    "apps/backend/internal/secrets/org_visible_store.go",
    ".changelog/pr-6038.json"
  ],
  "scenarios": [
    {
      "id": "delivery",
      "owner": "01-slot-freshness",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.1",
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.3"
      ],
      "setup": "Launch a selected agent or executor slot on A. Gate the actual Shared and Org snapshot returns separately.",
      "action": "Switch A to B after preflight and again in a separate run after release. Rotate or rebind immediately after the value read before registration for both Shared and Org slots.",
      "expected": "The delivered snapshot alone matches. Post-read rebind yields definition and same-target rotation yields secret_value for both Shared and Org slots. No extra reveal or exposure. Capture failure preserves launch. No raw target or value in serialized evidence or launch diagnostics.",
      "check": "TestLaunchRecordSlotSnapshot and TestLaunchRecordPostReadChangeMatrix in launch_environment_revision_order_test.go cover Shared and Org rotation/rebind after delivery. Compare delivered fixture and persisted digest against independent expected snapshots.",
      "surfaces": []
    },
    {
      "id": "selection",
      "owner": "01-slot-freshness",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.1"
      ],
      "setup": "Seed equal-valued A and B, a second workspace sharing a profile, direct keys and filtered or losing definitions.",
      "action": "Repoint, rotate, restore identical text, re-save unchanged, edit unrelated and shadowed inputs and switch provider modes.",
      "expected": "Only effective keys change. No excluded lookup. Proxy and executor exclusions, managed precedence, conflicts and direct changes retain their behavior. Other workspace stays current.",
      "check": "TestTaskEnvironmentPendingSlotSelection in launch_environment_record_test.go and existing provider policy tests. Assert lookup counts and exact sorted diff. TestFingerprintIndexedGitSelectionTracksOnlyIncludedCompleteEntries, TestTaskEnvironmentPendingIgnoresUnusedIndexedGitSlot and TestTaskEnvironmentPendingTracksIncludedIndexedGitSlot pin count, completeness, unused indexed Git selection and pruned validation/resolution/capture.",
      "surfaces": []
    },
    {
      "id": "trust",
      "owner": "01-slot-freshness",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.1",
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.2",
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.3"
      ],
      "setup": "Persist a mixed baseline with a stable key and one slot. Recreate the manager.",
      "action": "Unbind, deny access, delete target, remove definition separately, simulate missing revision, wrong actor or tenant, missing recorded launch authority, version 3 and superseded execution. Warm resume then provision afresh. Compare as a different admitted viewer with both eligible, replace session attribution with an eligible viewer, revoke viewer and recorded launcher eligibility independently, and exercise read-only conflict previews. Repeat with missing automation grant or creator, exact run mismatch, removed run and a newer superseding run; remove task automation metadata after launch and add metadata after a non-automation launch. Inject synthetic target identifiers into log observation and usage-store failure errors.",
      "expected": "Unknown for any unverifiable proof, removed for deleted definition. No unauthorized revision read. Preview admission never mutates session attribution. Recorded launch actor and exact launch run/task drive authorization, never mutable session actor or newest task run. Warm resume preserves differences and authority. Only a matching registered launch restores current. Both eligible permits comparison across accounts. Either denial or missing automation authority yields unknown before revision access. Operational logs and recording errors never expose the target identifier while restricted exposure rows and failure blocks release remain intact.",
      "check": "TestTaskEnvironmentPendingSlotTrust in launch_environment_record_test.go. Read back the stored row and check execution fences and redaction. TestTaskEnvironmentPendingReadmitsSessionProfileSelection pins concurrent profile selection re-admission, TestPersistResumedLaunchEnvironmentRecordCarriesOnlyMatchingBaseline, TestTaskEnvironmentPendingRetainedProcessResumeKeepsOldBaseline and TestTaskEnvironmentPendingReplacementResumeDoesNotCertifyOldBaseline pin retained-process warm-resume registration carry versus replacement-process unknown behavior, and VerifyExecutionPrincipal tests retain exact run and grant checks after complexity extraction.",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is recording B after delivering A. Gate the snapshot return, edit before registration and compare the stored baseline independently. Retain sanitized output for each scenario including negative authorization counts and warm resume after manager recreation. This order tests the backend pending response without rendered changes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/environment ./internal/agent/runtime/lifecycle ./internal/secrets -run 'Slot|LaunchRecord|LaunchEnvironment|TaskEnvironmentPending|TaskEnvironmentConflicts|Fingerprint|ValueRevision|SharedSnapshot|OrgSnapshot|ProviderPolicy|SharedUseRecording' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/automation -run 'VerifyExecutionPrincipal' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service -run 'ExecutorOwnershipReadOnlyAdmissionPreservesSessionActor' -count=1)
git diff --check
```

## Files likely touched

Use the exact paths listed in Scenarios. Include any additional changed dependencies before recording evidence.

## Dependencies

None.

## Risks

The metadata reader spans owners. Authorize before reading and reject inconsistent reads. A version bump deliberately invalidates existing records; version 4 records recorded before launch authority was stored also stay unknown for effective slots until fresh provisioning. Preview admission must remain read-only and automation verification must use the exact recorded run rather than the newest task run.

## Parallelism

sequential

## Inputs

[Session freshness](../../specs/workspaces/requirements/task-environment-focus.md) and [provisioning identity and refresh](../../specs/workspaces/system-design/task-environment-focus.md). Extend existing launch revision ordering fixtures.

## Results

Implemented workspace slot freshness for effective profile credentials. LaunchRecord version 4 requires matching key sets, valid SHA-256 digests, execution and environment identity, and a valid provider policy. At capture it binds the authenticated launch account and the launch request's exact automation run, independent of mutable session attribution or later task metadata. Winning slot groups include the actual workspace, slot ID, target ID, and delivery revision from the authorized release snapshot in a length-delimited tagged HMAC input, while direct references keep pre-resolution revisions. Slot evidence remains transient, is discarded after hashing, and capture failures never change launch admission or exposure accounting. Pending comparison selects effective slots after provider policy and source selection, including indexed Git entries limited to complete key/value pairs inside each block's selected count, requires an admitted viewer and the recorded launch principal, re-admits session-derived executor/profile selections when a later session read differs from the initial admission, verifies the exact launch automation run/task/creator and current grant through the automation service, reads only scoped nonce revisions after authorization, revalidates binding and authority, and returns unknown for unbound, denied, missing, duplicate-inconsistent, legacy, incomplete, mismatched run, removed run, or superseded state. A warm resume carries the unchanged baseline to the newly registered execution only when positive existing-process provenance proves the old environment was retained, the previous execution and environment match, and the registration won; replacement executions with a previous execution ID stay unknown instead of certifying an unapplied target, and a warm resume never recaptures or overwrites the baseline. VerifyExecutionPrincipal retains its exact run and grant checks through helper extraction that bounds cyclomatic complexity. Conflict and pending previews use read-only executor admission so they never rewrite session attribution. Shared slot delivery logs and recording errors redact the target identifier while preserving restricted exposure rows and fail-closed release. Serialized records and diagnostics contain no raw targets, values, slots, or workspaces.

Focused verification passed. `task01-required.log`, `task01-verbose.log` and `task01-automation.log` record the required Go commands passing `TestLaunchRecordSlotSnapshot`, `TestLaunchRecordPostReadChangeMatrix`, `TestTaskEnvironmentPendingSlotSelection`, `TestTaskEnvironmentPendingSlotTrust`, `TestTaskEnvironmentPendingAdmissionIsReadOnly`, `TestTaskEnvironmentPendingReadmitsSessionProfileSelection`, `TestPersistResumedLaunchEnvironmentRecordCarriesOnlyMatchingBaseline`, `TestTaskEnvironmentPendingRetainedProcessResumeKeepsOldBaseline`, `TestTaskEnvironmentPendingReplacementResumeDoesNotCertifyOldBaseline`, `TestTaskEnvironmentPendingIgnoresUnusedIndexedGitSlot`, `TestTaskEnvironmentPendingTracksIncludedIndexedGitSlot`, `TestTaskEnvironmentConflictsRunsExecutorAdmission`, `TestTaskEnvironmentPendingOrgSlotTrust`, `TestVerifyExecutionPrincipalBindsExactRunAndCurrentGrant`, `TestVerifyExecutionPrincipalRemovedRunFailsClosed`, `TestExecutorOwnershipReadOnlyAdmissionPreservesSessionActor`, `TestSharedSlotDeliveryLogsRedactTargetAndKeepExposureRecord`, `TestSharedUseRecordingFailureIsRedactedAndBlocksRelease`, `TestResolveSkipsUnusedIndexedSecretsAndTracksIncludedPairs`, `TestFingerprintIndexedGitSelectionTracksOnlyIncludedCompleteEntries`, fingerprint/effective-slot tests, and secret snapshot revision tests. `gofmt -l` reported no unformatted changed Go files and `git diff --check` passed.

```json
[
  {
    "id": "delivery",
    "observed": "LaunchRecord version 4 persisted the captured launch account and exact automation run alongside delivery snapshot digests. TestLaunchRecordSlotSnapshot passed for post-preflight repoint delivery, rotation after value read, and unsupported capture. TestLaunchRecordPostReadChangeMatrix passed for Shared and Org slots: same-target rotation after delivery yielded secret_value and rebind after delivery yielded definition with one delivery call and no redelivery on pending comparison. The persisted record matched independent digests for the delivered target and revision, omitted raw target, workspace, slot, and value markers, and unsupported capture left launch delivery intact with no record. Fingerprint tests accepted only complete key sets and valid 64-hex digests and classified target repoint and rotation distinctly.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "3e464c330eb052df3e0ada963cc3da9329b449cfc28632236df4825334ee8e8f",
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log": "8909aaf1eea5d8e6122c2982a39becf3d75db1e81996a223eaa4744063513b86",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log": "b50a1a03a9732188ee74904f444e2a36dbe2d7ee11a34177cbbb41823dee9e96"
    }
  },
  {
    "id": "selection",
    "observed": "TestTaskEnvironmentPendingSlotSelection passed with exact lookup counts and sorted diffs: equal-valued repoint produced definition, fresh launch restored current, same-target identical-text write produced secret_value, direct rotation remained independent, unrelated secrets were not looked up, and re-saving unchanged bindings produced no change. Pending comparison used the recorded launch principal while provider policy and suppressed-input tests passed in the same required command. TestResolveSkipsUnusedIndexedSecretsAndTracksIncludedPairs, TestFingerprintIndexedGitSelectionTracksOnlyIncludedCompleteEntries, TestTaskEnvironmentPendingIgnoresUnusedIndexedGitSlot and TestTaskEnvironmentPendingTracksIncludedIndexedGitSlot confirmed validation, resolution, capture and pending comparison select only complete indexed Git pairs inside the selected count: out-of-count pairs contribute no lookup, evidence or fingerprint, while included complete pairs still report same-target rotation and unknown unbinding.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "3e464c330eb052df3e0ada963cc3da9329b449cfc28632236df4825334ee8e8f",
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log": "8909aaf1eea5d8e6122c2982a39becf3d75db1e81996a223eaa4744063513b86",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log": "b50a1a03a9732188ee74904f444e2a36dbe2d7ee11a34177cbbb41823dee9e96"
    }
  },
  {
    "id": "trust",
    "observed": "TestTaskEnvironmentPendingSlotTrust and TestTaskEnvironmentPendingOrgSlotTrust passed across manager recreation, rotation, revoked viewer and recorded launcher eligibility, eligible-viewer session attribution replacement, missing or legacy launch authority, unbound or missing target, removed definition, missing revision, legacy v3, superseded execution, automation principal verification success/failure, task metadata removal and after-launch additions, warm resume registration and attribution changes, and fresh baseline replacement. TestPersistResumedLaunchEnvironmentRecordCarriesOnlyMatchingBaseline, TestTaskEnvironmentPendingRetainedProcessResumeKeepsOldBaseline and the warm-resume pending assertions confirmed the unchanged baseline transfers only to the newly registered execution with positive existing-process provenance after matching previous execution and environment, and rejects mismatched or replacement-process records. TestTaskEnvironmentPendingReplacementResumeDoesNotCertifyOldBaseline confirmed an A→B replacement execution with PreviousExecutionID resolves B yet leaves the old baseline uncarried, so reverting to A stays unknown instead of falsely current. TestTaskEnvironmentPendingReadmitsSessionProfileSelection confirmed a session profile reassignment between admission and the later session read re-admits the replacement profile read-only and fails closed without profile or revision access when denied. Read counts confirmed zero scoped revision reads without authority and one authorized scoped revision read on comparison. TestTaskEnvironmentPendingAdmissionIsReadOnly, TestTaskEnvironmentConflictsRunsExecutorAdmission and TestExecutorOwnershipReadOnlyAdmissionPreservesSessionActor confirmed preview admission requests read-only context and preserves session attribution. TestVerifyExecutionPrincipalBindsExactRunAndCurrentGrant and TestVerifyExecutionPrincipalRemovedRunFailsClosed confirmed exact launch run/task/creator binding, current grant revocation, newer superseded run isolation and removed-run unknown behavior after complexity-bounded helper extraction. TestSharedSlotDeliveryLogsRedactTargetAndKeepExposureRecord and TestSharedUseRecordingFailureIsRedactedAndBlocksRelease confirmed observer logs, usage-store recording errors and missing-target resolution errors omit the target identifier while restricted exposure accounting and fail-closed release remain intact.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-automation.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "3e464c330eb052df3e0ada963cc3da9329b449cfc28632236df4825334ee8e8f",
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-automation.log": "c6f3c9f21d96a836bea74b11ed9cab30deb39132c2096c1d43b758e98d68a8e4",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log": "8909aaf1eea5d8e6122c2982a39becf3d75db1e81996a223eaa4744063513b86",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log": "b50a1a03a9732188ee74904f444e2a36dbe2d7ee11a34177cbbb41823dee9e96"
    }
  }
]
```
