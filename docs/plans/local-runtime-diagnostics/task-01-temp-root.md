---
id: "01-temp-root"
specification_version: 1
title: "Start host utilities through the macOS temporary root"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-PLATFORM-LOCAL-RUNTIME-001.1
system_design:
  - ../../specs/platform/system-design/local-runtime-diagnostics.md
---

# Task 01: Start host utilities through the macOS temporary root

## Summary

The supported alias and real root permit registration and removal of owned files only. Redirected children and changed markers fail closed.

## In scope

Resolve the OS default root once before allocation and registration in NewRegistry and hostutility. Use the same physical path for lease validation and teardown. Keep configured roots strict and retain Lstat checks on descendants. Reject resolution failures before allocation.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-PLATFORM-LOCAL-RUNTIME-001.1 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/storage/tempartifacts/registry_test.go",
    "apps/backend/internal/system/storage/tempartifacts/registry.go",
    "apps/backend/internal/system/storage/path_safety.go",
    "apps/backend/internal/backendapp/storage_maintenance.go",
    "apps/backend/internal/agent/hostutility/manager.go",
    "apps/backend/internal/agent/hostutility/manager_temp_root_test.go",
    "apps/backend/internal/improvekandev/bundle.go",
    "apps/backend/internal/improvekandev/bundle_test.go"
  ],
  "scenarios": [
    {
      "id": "temp-root",
      "ac": [
        "AC-PLATFORM-LOCAL-RUNTIME-001.1"
      ],
      "owner": "01-temp-root",
      "setup": "Use a real directory, the macOS /tmp alias, a redirected child and a swapped marker",
      "action": "Start and stop the utility manager twice",
      "expected": "The supported alias and real root permit registration and removal of owned files only. Redirected children and changed markers fail closed.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestHostUtilityTempRoot|TestCreateBundleDirWithRegistry|TestRegistryReconcilesLegacyTempRootAlias' ./internal/improvekandev ./internal/system/storage/tempartifacts ./internal/system/storage ./internal/agent/hostutility)",
      "surfaces": []
    }
  ]
}
```

## Verification

Reconcile abandons historical rows after their owner exits. Cleanup still rejects an old path stored under the alias, leaving the artifact in place.

Use a real directory, the macOS /tmp alias, a redirected child and a swapped marker. Start and stop the utility manager twice. The supported alias and real root permit registration and removal of owned files only. Redirected children and changed markers fail closed.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestHostUtilityTempRoot|TestCreateBundleDirWithRegistry|TestRegistryReconcilesLegacyTempRootAlias' ./internal/improvekandev ./internal/system/storage/tempartifacts ./internal/system/storage ./internal/agent/hostutility)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/improvekandev/bundle_test.go`
- `apps/backend/internal/improvekandev/bundle.go`
- `apps/backend/internal/system/storage/tempartifacts/registry.go`
- `apps/backend/internal/system/storage/path_safety.go`
- `apps/backend/internal/backendapp/storage_maintenance.go`
- `apps/backend/internal/agent/hostutility/manager.go`
- `apps/backend/internal/agent/hostutility/manager_temp_root_test.go`

## Dependencies

None.

## Risks

Removing an unowned target through an alias. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-PLATFORM-LOCAL-RUNTIME-001](../../specs/platform/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/platform/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "temp-root",
    "attempt": 1,
    "revision": "3044a5a369 + working tree",
    "digest": "990c54df4983cca25854910922c932db7ae987e64567bdf67acdbd6d600d39dc",
    "observed": "The initial run stopped before executing tests because the shared Go build cache contained Go 1.26.8 artifacts while the selected tool was Go 1.26.0.",
    "evidence": [
      ".local-proof/01/attempt-01-red.log"
    ],
    "sha256": {
      ".local-proof/01/attempt-01-red.log": "dc520bdbba5cea27098499245470a0ab907c9599a698c6d3010e99b96fccc083"
    },
    "verdict": "blocked",
    "resolution": "The runtime environment was aligned to Go 1.26.8 before retrying."
  },
  {
    "id": "temp-root",
    "attempt": 2,
    "revision": "3044a5a369 + working tree",
    "digest": "990c54df4983cca25854910922c932db7ae987e64567bdf67acdbd6d600d39dc",
    "observed": "The default /tmp alias failed the expected containment check. The configured-root fixture also panicked because it lacked an agent registry.",
    "evidence": [
      ".local-proof/01/attempt-02-red.log"
    ],
    "sha256": {
      ".local-proof/01/attempt-02-red.log": "f41ba1f14575964d0f3629dc5238bd3366e440a20d8eebf37483210bc41ddda0"
    },
    "verdict": "fail",
    "resolution": "Added the missing fixture dependency, then retained the alias failure as the behavior baseline."
  },
  {
    "id": "temp-root",
    "attempt": 3,
    "revision": "3044a5a369 + working tree",
    "digest": "990c54df4983cca25854910922c932db7ae987e64567bdf67acdbd6d600d39dc",
    "observed": "With the fixture corrected, TestHostUtilityTempRoot still rejected the supported /tmp alias because the safety anchor was not a real directory.",
    "evidence": [
      ".local-proof/01/attempt-03-red.log"
    ],
    "sha256": {
      ".local-proof/01/attempt-03-red.log": "9ae193f7c08a86261bc63dcd2c868d3ec3d4b05fe08df0d28ddcd88ad9e4b3f8"
    },
    "verdict": "fail",
    "resolution": "Resolved the OS default through its physical directory before allocation and registration; configured roots remain strict."
  },
  {
    "id": "temp-root",
    "attempt": 4,
    "revision": "3044a5a369 + working tree",
    "digest": "990c54df4983cca25854910922c932db7ae987e64567bdf67acdbd6d600d39dc",
    "observed": "The focused temp-root test passed for the real root, supported alias, redirected child, and swapped marker.",
    "evidence": [
      ".local-proof/01/attempt-04-green.log"
    ],
    "sha256": {
      ".local-proof/01/attempt-04-green.log": "172ffc2a5090a67d3e89eecbccc2d582e0348b13b5d89cefe50213a14c63767b"
    },
    "verdict": "pass",
    "resolution": "Start, registration, lease validation, teardown, and repeated start/stop now use the same validated physical root."
  },
  {
    "id": "temp-root",
    "attempt": 5,
    "revision": "3044a5a369 + working tree",
    "digest": "990c54df4983cca25854910922c932db7ae987e64567bdf67acdbd6d600d39dc",
    "observed": "The final required command passed all three packages; hostutility ran TestHostUtilityTempRoot successfully.",
    "evidence": [
      ".local-proof/01/attempt-05-green.log"
    ],
    "sha256": {
      ".local-proof/01/attempt-05-green.log": "997d1717dcc54e363bf9e63644526a8def17fbabe3635bf89faf3a8e8ef5160a"
    },
    "verdict": "pass",
    "resolution": "Final rerun after the other work-order changes confirmed the temp-root behavior."
  },
  {
    "id": "temp-root",
    "attempt": 6,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "dd8fa074711fa5ea868d9e5d6d60b88a71e09e5c26fb852336b3b9d5dc393674",
    "observed": "Host utility and diagnostic bundle allocation use the physical default root, while configured roots and redirected children remain guarded.",
    "evidence": [
      ".local-proof/final/01.log"
    ],
    "sha256": {
      ".local-proof/final/01.log": "d2c6101414fd835132f0236b3fab95228524b877982252b6fe7d496e6269e786"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  },
  {
    "id": "temp-root",
    "attempt": 7,
    "revision": "a276b623edfac14e6ed09f595a68430cb044b127",
    "digest": "0877463cb888bcd155313fd91771a31bb542a579d09f54a92ba33a485d4704d9",
    "observed": "All declared tests passed. A legacy row stored through an aliased parent still reconciles to abandoned. Cleanup preserves the artifact when the recorded path is outside the physical root.",
    "evidence": [
      ".local-proof/fixup/01.log"
    ],
    "sha256": {
      ".local-proof/fixup/01.log": "433f3115a6702a4ef55b76113dc6308adb7524da7d87cf9d7935fa1005ce6908"
    },
    "verdict": "pass",
    "resolution": "Verified the CI and review fixes."
  }
]
```
