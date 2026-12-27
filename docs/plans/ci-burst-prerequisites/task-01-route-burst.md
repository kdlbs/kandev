---
id: "01-route-burst"
specification_version: 1
title: "Route prerequisites and backend verification"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004
system_design:
  - ../../specs/platform/system-design/external-e2e-runner-capacity.md
acceptance_criteria:
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002.1
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002.2
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.4
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.1
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.3
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.4
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.6
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.7
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.1
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.2
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.5
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.1
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.3
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.2
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.5
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002.3
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.3
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.4
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.6
  - AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.2
---

# Task 01: Route prerequisites and backend verification

## Summary

Extend the three Linux workflows with one shared placement policy. Preserve
the hosted fallback and the exact test inventory.

## In scope

- Check the trust boundary first. Use light for change detection and standard
  for the selected E2E build. Preserve the existing change filters.
- Declare backend static and matrix families, consume their outputs and update
  the runbook. Replace hosted-only assertions for precisely the new jobs.
- Read shard pairs from real family JSON in both backend coverage tests.
  Keep native package enumeration, repository exclusions and gate assertions.

## Out of scope

Live configuration, dispatch, publication, service and privileged workloads.
This change is nonvisual.

## Acceptance

- Every new placement follows the reviewed permissions and rollback rules.
- Enabling a positive burst releases prerequisites without another queued job.
- Percentage routing preserves every shard, index, artifact and gate.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/actions/plan-external-runners/action.yml",
    ".github/scripts/runner-plan.py",
    ".github/scripts/external-runner-workflow-contract_test.py",
    ".github/scripts/runner-plan_test.py",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/scripts/frontend-tests-workflow-contract_test.py",
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    "docs/ci-merge-queue.md",
    "docs/decisions/2026-12-19-ci-burst-prerequisites.md"
  ],
  "scenarios": [
    {
      "id": "trust",
      "ac": [
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002.1",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002.2",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.4"
      ],
      "owner": "01-route-burst",
      "setup": "Load the three workflows and compare each job to the base.",
      "action": "Enumerate dynamic runners, grants, token uses, checkout and cache writes.",
      "expected": "Only the named jobs join the pilot. Read-only permissions, nonpersistent checkouts, cache writers and protected hosted labels remain intact.",
      "check": "Run external-runner-workflow-contract_test.py and inspect the workflow diff against HEAD before committing.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "prerequisites",
      "ac": [
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.1",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.3",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.4",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.6",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.7",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.1",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.2",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.5",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.1",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.3"
      ],
      "owner": "01-route-burst",
      "setup": "Use empty, off and enabled switches, missing tiers and 0, 1, 50, 100, blank, decimal, exponent and 101 percentages.",
      "action": "Check all three change selectors and build, then disable burst and simulate a cancelled changes job.",
      "expected": "Positive bursts select light and standard directly. Invalid inputs and missing tiers use the appropriate hosted fallback. A nonempty unavailable label stays selected. Cancellation cannot pass a gate.",
      "check": "Run external-runner-workflow-contract_test.py and ci-gates_test.py. Inspect the literal predicates and verify no new dependency.",
      "surfaces": []
    },
    {
      "id": "allocation",
      "ac": [
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.2",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001.5",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002.3",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.3",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.4",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003.6",
        "AC-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004.2"
      ],
      "owner": "01-route-burst",
      "setup": "Extract actual workflow family inputs with distinct light and standard labels.",
      "action": "Run build_plan twice per run ID at 50%, repeat at 0 and 100 and check disabled mode. Follow the outputs through each consumer.",
      "expected": "At 50% the external counts are 2/4 Go, 1/3 repository, 1/2 frontend and 14/28 browser. Static and gate buckets are stable. Shard identities, required checks and artifacts survive all placements. Runbook identifies expected labels and queue measurements.",
      "check": "Run all six suites and compare workflow and runbook diffs with the placement table.",
      "surfaces": [],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run from the root. Capture the failing baseline for new assertions and the
passing output per scenario. The main risk is an external checkout or cache
write outside the approved set. Check the entire job block including nested
steps and assert the unchanged exclusions. A second risk is losing a shard
when changing the matrix shape. Compare the full ordered pairs and run the
existing package coverage harness. Capture the resolved labels and diff.
Actual provider pickup and savings require subsequent hosted observation.

```bash
python3 .github/scripts/external-runner-workflow-contract_test.py
python3 .github/scripts/runner-plan_test.py
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/frontend-tests-workflow-contract_test.py
python3 .github/scripts/e2e-tests-workflow-contract_test.py
git diff --check
```

## Files likely touched

- `.github/workflows/backend-tests.yml`
- `.github/workflows/frontend-tests.yml`
- `.github/workflows/e2e-tests.yml`
- `.github/scripts/external-runner-workflow-contract_test.py`
- `.github/scripts/ci-gates_test.py`
- `.github/scripts/backend-tests-workflow-contract_test.py`
- `.github/scripts/e2e-tests-workflow-contract_test.py`
- `docs/ci-merge-queue.md`

## Dependencies

None.

## Risks

Switch comparison differs between GitHub expressions and Python. Verify the
documented input forms. Review the extra checkout of historical SDK sources
and the E2E timing artifact path. Record provider errors separately from test failures.

## Parallelism

sequential

## Inputs

Use the linked design's burst prerequisites, placement and security sections,
the existing composite action and the frontend matrix consumer.

## Results

Local checks against the base below passed for all changed assertions.
The initial tests detected the hosted prerequisites and missing backend
families. The full backend suite passed on retry after warming the Go cache. Actionlint passed on all three workflows with
shellcheck and pyflakes disabled. Zizmor reported seven high, three low
and one informational finding on both revisions. No hosted runs were
triggered. There are no visual surfaces.

```json
[
  {
    "id": "trust",
    "attempt": 1,
    "revision": "0eb75610643818615e7ad1f9eb9c45ba3e0a4e90",
    "digest": "e174f12de915661398a513daebe35367c514f0b491574e3569363614f4eadd76",
    "observed": "Parsed workflow comparison preserved permissions, cache writes, triggers, checkout and execution steps. Pinning passed. Zizmor returned 14 with the same findings as the base.",
    "evidence": [
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/verify.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/external-runner-workflow-contract.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/lint-action-pinning.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/security.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/base-security.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/verify.txt": "0c5f3ebe2841a6904cf7e66a4a9b05328ad8dd4b0b57d597c9db1d416f7957b8",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/external-runner-workflow-contract.txt": "3501d8d6339e8af2c8f5aed6736d05ee088485c5a7f11b91dc901075f832e0ea",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/lint-action-pinning.txt": "9b9f72c7c147932e56ac9eeba4373d5d3d8f6d8b5e3d3289e0950ea6f4e2de98",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/security.txt": "793bfb44f190ffc2d7de9303f9bef60f390001486019495252075d339e4b5591",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/base-security.txt": "02325408a238c0168499fb3d4dc1d8396939df960ad243e723c448add5b76759"
    },
    "verdict": "pass"
  },
  {
    "id": "prerequisites",
    "attempt": 1,
    "revision": "0eb75610643818615e7ad1f9eb9c45ba3e0a4e90",
    "digest": "e174f12de915661398a513daebe35367c514f0b491574e3569363614f4eadd76",
    "observed": "All four selectors passed 4,400 local expression evaluations in total. Disabled, malformed, zero and empty-tier cases fell back to hosted runners. Gate contracts passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/verify.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/ci-gates.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/external-runner-workflow-contract.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/red.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/verify.txt": "0c5f3ebe2841a6904cf7e66a4a9b05328ad8dd4b0b57d597c9db1d416f7957b8",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/ci-gates.txt": "5c7556e0b2fda79128f0acd5dda3117eee27d37520044c536b9817dee822c323",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/external-runner-workflow-contract.txt": "3501d8d6339e8af2c8f5aed6736d05ee088485c5a7f11b91dc901075f832e0ea",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/red.txt": "402d3b2c96984a625e4f4b3d2e2b2ca6b7f39ec089a833d53d1d816c8576b881"
    },
    "verdict": "pass"
  },
  {
    "id": "allocation",
    "attempt": 1,
    "revision": "0eb75610643818615e7ad1f9eb9c45ba3e0a4e90",
    "digest": "e174f12de915661398a513daebe35367c514f0b491574e3569363614f4eadd76",
    "observed": "Two Go fixtures timed out after 60 seconds each during shared compiler contention. All other backend cases passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/backend-timeouts.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/backend-focused.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/runner-plan.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/frontend-tests-workflow-contract.txt",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/e2e-tests-workflow-contract.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/backend-timeouts.txt": "914bb44304679ea3ad05784190b066b943e2726d29c0fe5fb1094bbdcc5c771c",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/backend-focused.txt": "670bceedcb57b957c55fa666344e458d9bde2714ebfa9d7efb06a088260d0db7",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/runner-plan.txt": "5fe891a4b6095ac8ed0a6a4a29fb22e367601eacc0394efe49e1e87d0fba0509",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/frontend-tests-workflow-contract.txt": "f9ce943aff4970ee58056f7cab107ca3256f4ff48c1d0f9665c1afbed170933d",
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/e2e-tests-workflow-contract.txt": "2f9cc852fc7ca2ca705199cbe5620a1c0f30f265b66c012976caaa7ceeac5237"
    },
    "verdict": "blocked"
  },
  {
    "id": "allocation",
    "attempt": 2,
    "revision": "0eb75610643818615e7ad1f9eb9c45ba3e0a4e90",
    "digest": "e174f12de915661398a513daebe35367c514f0b491574e3569363614f4eadd76",
    "observed": "All 26 backend contract tests passed using Go 1.26 after warming its cache. Previously passed planner tests confirm the allocation and shard inventory.",
    "evidence": [
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/backend-tests-workflow-contract.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ci-burst-5bf11184/backend-tests-workflow-contract.txt": "3232d36ca4e73834ecf4155735ba9c7267ceebc064a1c8d31045fe4bd083b89e"
    },
    "verdict": "pass",
    "resolution": "Used the configured Go 1.26 executable, warmed the shared cache and reran the original suite with unchanged timeouts."
  }
]
```

