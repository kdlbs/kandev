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
    "apps/backend/internal/agent/runtime/environment/selection.go",
    "apps/backend/internal/agent/runtime/environment/provider_policy.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_slots.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_profile_slots.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_revision_order_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_provider_policy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/slot_freshness_test_helpers_test.go",
    "apps/backend/internal/secrets/shared_service.go",
    "apps/backend/internal/secrets/shared_store.go",
    "apps/backend/internal/secrets/org_service.go",
    "apps/backend/internal/secrets/org_store.go",
    "apps/backend/internal/secrets/value_revisions.go",
    "apps/backend/internal/secrets/slot_metadata.go",
    "apps/backend/internal/secrets/slot_metadata_test.go",
    "apps/backend/internal/secrets/service.go",
    "apps/backend/internal/secrets/shared_resolve_test.go",
    "apps/backend/internal/secrets/org_service_test.go",
    "apps/backend/internal/secrets/team_management_test.go",
    "apps/backend/internal/task/models/executor_ownership.go",
    "apps/backend/internal/task/service/executor_admission.go",
    "apps/backend/internal/task/service/profile_secret_bindings.go",
    "apps/backend/internal/automation/store.go",
    "apps/backend/internal/automation/slot_principal.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/secrets/user_visible_store.go",
    "apps/backend/internal/secrets/org_visible_store.go"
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
      "action": "Switch A to B after preflight and again in a separate run after release. Rotate immediately after the value read before registration.",
      "expected": "The delivered snapshot alone matches. Post-read rebind yields definition, rotation yields secret_value. No extra reveal or exposure. Capture failure preserves launch. No raw target or value in serialized evidence or launch diagnostics.",
      "check": "TestLaunchRecordSlotSnapshot in launch_environment_revision_order_test.go. Compare delivered fixture and persisted digest against independent expected snapshots.",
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
      "check": "TestTaskEnvironmentPendingSlotSelection in launch_environment_record_test.go and existing provider policy tests. Assert lookup counts and exact sorted diff.",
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
      "action": "Unbind, deny access, delete target, remove definition separately, simulate missing revision, wrong actor or tenant, version 3 and superseded execution. Warm resume then provision afresh. Compare as a different admitted viewer with both eligible, then revoke viewer and launcher eligibility independently. Repeat with missing automation grant or creator.",
      "expected": "Unknown for any unverifiable proof, removed for deleted definition. No unauthorized revision read. Warm resume preserves differences. Only a matching registered launch restores current. Both eligible permits comparison across accounts. Either denial or missing automation authority yields unknown before revision access.",
      "check": "TestTaskEnvironmentPendingSlotTrust in launch_environment_record_test.go. Read back the stored row and check execution fences and redaction.",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is recording B after delivering A. Gate the snapshot return, edit before registration and compare the stored baseline independently. Retain sanitized output for each scenario including negative authorization counts and warm resume after manager recreation. This order tests the backend pending response without rendered changes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/environment ./internal/agent/runtime/lifecycle ./internal/secrets -run 'Slot|LaunchRecord|LaunchEnvironment|TaskEnvironmentPending|Fingerprint|ValueRevision|SharedSnapshot|OrgSnapshot|ProviderPolicy' -count=1)
git diff --check
```

## Files likely touched

Use the exact paths listed in Scenarios. Include any additional changed dependencies before recording evidence.

## Dependencies

None.

## Risks

The metadata reader spans owners. Authorize before reading and reject inconsistent reads. A version bump deliberately invalidates existing records.

## Parallelism

sequential

## Inputs

[Session freshness](../../specs/workspaces/requirements/task-environment-focus.md) and [provisioning identity and refresh](../../specs/workspaces/system-design/task-environment-focus.md). Extend existing launch revision ordering fixtures.

## Results

Implemented workspace slot freshness for effective profile credentials. LaunchRecord version 4 requires matching key sets, valid SHA-256 digests, execution and environment identity, and a valid provider policy. Winning slot groups include the actual workspace, slot ID, target ID, and delivery revision from the authorized release snapshot in a length-delimited tagged HMAC input, while direct references keep pre-resolution revisions. Slot evidence remains transient, is discarded after hashing, and capture failures never change launch admission or exposure accounting. Pending comparison selects effective slots after provider policy and source selection, requires an admitted viewer and the original execution principal (including automation run verification), reads only scoped nonce revisions after authorization, revalidates binding and authority, and returns unknown for unbound, denied, missing, duplicate-inconsistent, legacy, incomplete, or superseded state. Serialized records and diagnostics contain no raw targets, values, slots, or workspaces.

Focused verification passed. `task01-required.log` and `task01-verbose.log` record the required Go command passing `TestLaunchRecordSlotSnapshot`, `TestTaskEnvironmentPendingSlotSelection`, `TestTaskEnvironmentPendingSlotTrust`, `TestTaskEnvironmentPendingOrgSlotTrust`, fingerprint/effective-slot tests, and secret snapshot revision tests. `lint-go-changed.log` records 0 issues on the changed Go packages; `git diff --check` passed.

```json
[
  {
    "id": "delivery",
    "observed": "TestLaunchRecordSlotSnapshot passed for post-preflight repoint delivery, rotation after value read, and unsupported capture. The persisted v4 record matched independent digests for the delivered target and revision, omitted raw target, workspace, slot, and value markers, and unsupported capture left launch delivery intact with no record. Fingerprint tests accepted only complete key sets and valid 64-hex digests and classified target repoint and rotation distinctly.",
    "evidence": [
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "375ce0c7602efbdced27bf5bc8149be761e161d82db291a65fd29d6712d44eeb",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log": "4c247dff36fd8f0adcd6192c9930122d486ede093f0a5e225cdc65b8db98ff69",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log": "f69b4d97462239b109b5a17220de49cb7007f2a91d891ee91fd498b700794383"
    }
  },
  {
    "id": "selection",
    "observed": "TestTaskEnvironmentPendingSlotSelection passed with exact lookup counts and sorted diffs: equal-valued repoint produced definition, fresh launch restored current, same-target identical-text write produced secret_value, direct rotation remained independent, unrelated secrets were not looked up, and re-saving unchanged bindings produced no change. Provider policy and suppressed-input tests passed in the same required command.",
    "evidence": [
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "375ce0c7602efbdced27bf5bc8149be761e161d82db291a65fd29d6712d44eeb",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log": "4c247dff36fd8f0adcd6192c9930122d486ede093f0a5e225cdc65b8db98ff69",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log": "f69b4d97462239b109b5a17220de49cb7007f2a91d891ee91fd498b700794383"
    }
  },
  {
    "id": "trust",
    "observed": "TestTaskEnvironmentPendingSlotTrust and TestTaskEnvironmentPendingOrgSlotTrust passed across manager recreation, rotation, revoked viewer and launcher eligibility, wrong or missing actor, unbound or missing target, removed definition, missing revision, legacy v3, superseded execution, automation principal verifier success and failure, and warm resume preserving the baseline. Stored records and logs omitted raw identifiers and values, and read counts confirmed zero revision reads without authority and only authorized scoped revision reads.",
    "evidence": [
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "375ce0c7602efbdced27bf5bc8149be761e161d82db291a65fd29d6712d44eeb",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-required.log": "4c247dff36fd8f0adcd6192c9930122d486ede093f0a5e225cdc65b8db98ff69",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task01-verbose.log": "f69b4d97462239b109b5a17220de49cb7007f2a91d891ee91fd498b700794383"
    }
  }
]
```
