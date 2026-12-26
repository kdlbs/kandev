---
id: "01-namespace-setup"
specification_version: 1
title: "Repair qualification namespace setup"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RUNTIME-UPDATES-001
acceptance_criteria:
  - AC-AGENTS-RUNTIME-UPDATES-001.9
  - AC-AGENTS-RUNTIME-UPDATES-001.10
system_design:
  - ../../specs/agents/system-design/runtime-updates-01.md
---

# Task 01: Repair qualification namespace setup

## Summary

Run the isolation probe with a writable directory in the same private scratch
tree used for the real qualification cases. Keep validation ahead of branch
publication and expose the underlying setup error when a prerequisite fails.

## Acceptance

- An unprivileged invocation can establish the mount and network namespaces
  using an owned scratch directory. The harness sees only loopback networking.
- A denied setup or scratch directory hidden by a temporary-directory mount
  produces a diagnostic and stops before building or running vendor cases.
- The workflow requires staged proxy and durable-auth qualification before
  delivery records, push, PR creation, or validation dispatch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/qualify-proxy-agents.mjs",
    ".github/workflows/update-agent-runtime-pins.yml",
    ".github/scripts/update-agent-runtime-pins-workflow-contract_test.py",
    "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json"
  ],
  "scenarios": [
    {"id":"owned-namespace-scratch","ac":["AC-AGENTS-RUNTIME-UPDATES-001.9"],"owner":"01-namespace-setup","setup":"Run with an unprivileged account and an owned scratch base outside remounted temporary paths.","action":"Execute the isolated harness and verify the allocation in the namespace preflight regression.","expected":"The preflight and harness use the same loopback-only setup and never write under host /run.","check":"Workflow contract regression and isolated fixture harness","surfaces":[]},
    {"id":"qualification-fails-closed","ac":["AC-AGENTS-RUNTIME-UPDATES-001.9","AC-AGENTS-RUNTIME-UPDATES-001.10"],"owner":"01-namespace-setup","setup":"Simulate a denied namespace operation and inspect the real workflow step order.","action":"Invoke qualification and inspect exit status and diagnostics.","expected":"The underlying setup error is visible and branch publication is gated behind successful qualification.","check":"Workflow contract regression for denied setup and publication order","surfaces":[]}
  ]
}
```

## Verification

Add `test_qualification_preflight_uses_owned_scratch` to the workflow contract
suite. Stub the namespace command to inspect its actual arguments with a
caller-owned scratch root. Establish that the old preflight fails the test
because its mount source is allocated under `/run`. Exercise the invalid
scratch path and a namespace failure before fake vendor preparation. Use the
same Linux fixture harness to run the real mount and loopback setup under a
non-root account. Keep the existing workflow-order and unisolated-vendor
rejection tests.

```bash
python3 scripts/check-workflows.py .github/workflows/update-agent-runtime-pins.yml
python3 .github/scripts/update-agent-runtime-pins-workflow-contract_test.py
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case harness,codex-acp,claude-acp,opencode-v1,opencode-v2 --evidence-dir "$(mktemp -d)"
node --test scripts/update-agent-runtime-pins.test.mjs
node scripts/qualify-codex-acp-auth.mjs
git diff --check
```

## Files likely touched

- `scripts/qualify-proxy-agents.mjs`
- `.github/scripts/update-agent-runtime-pins-workflow-contract_test.py`

## Dependencies

None.

## Risks

Hosted verification must use the repaired script from the trusted checkout.
Selecting a dispatch ref alone still runs the script from `main`. Record the
checkout SHA and the qualification verdict when observing the hosted run.

## Parallelism

`sequential`

## Results

The regression failed against the original runner because it supplied no
owned mount source to `unshare`. The baseline failure and passing regression
were retained as separate local logs. The candidate then passed the full
proxy matrix and a second real harness run as UID 65534. The unprivileged
run reused the Go harness binary built by the proxy matrix.

The workflow checker validated YAML and embedded scripts. Actionlint was
unavailable locally. Offline zizmor passed for the updater workflow. The
full scan reported findings in unchanged workflows.

The prior pin-only Go checks cover the same catalogue bytes. Focused runtime
lifecycle tests passed after the broader lifecycle suite hit its package
timeout. Hosted workflow confirmation remains a rollout check.

```json
[
  {
    "id": "owned-namespace-scratch",
    "attempt": 1,
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6-dirty",
    "digest": "14b329fd1924c9e1f13513fc1422253d7233b59aa3f09f44aef7b658e124a8d0",
    "observed": "The real isolated harness passed as UID 65534 using a runner-owned scratch directory and the compiled qualification binary. All five proxy cases passed on the updated catalogue.",
    "evidence": [
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/unprivileged-harness.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/unprivileged-summary.json",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/proxy.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/proxy/run-1797893709668-51c8e019a30c/qualification-summary.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/unprivileged-harness.log": "7964cfd9bb6426b0b939a62b00e17445183b8d6da3c5971d98ff82fc094f32e2",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/unprivileged-summary.json": "6960a7b98906f964338a35029a0303af730c83370bdb8c441798dc5bb1539642",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/proxy.log": "ee5be2b532cb0d6c642ccab33af1c252b63794441410c8fe5f3bc4d270193e87",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/proxy/run-1797893709668-51c8e019a30c/qualification-summary.json": "c2542dbc3482e06354ce5cd6c91bcd34c2b0e632f9694de425f8fc0e4b284cbb"
    },
    "verdict": "pass"
  },
  {
    "id": "qualification-fails-closed",
    "attempt": 1,
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6-dirty",
    "digest": "14b329fd1924c9e1f13513fc1422253d7233b59aa3f09f44aef7b658e124a8d0",
    "observed": "The 18 workflow contract cases passed. The injected mount error was printed before Go or vendor execution, a symlink into remounted scratch was rejected, and the publication and dispatch order passed. Workflow YAML and embedded shell, action pinning, updater unit tests, targeted zizmor and Codex durable auth also passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/contracts.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/green-regression.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/workflow-syntax.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/action-pinning.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/updater.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/zizmor-updater.log",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/codex-auth.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/contracts.log": "e76acbec32a15ac77a5d3da9cd1cf5e08f8e7375f579c6c98019e9f3c22b445a",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/green-regression.log": "6ad95e83c7d2c81d4395fd47b013ec0481944dcd169e58b22b34435418b7f428",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/workflow-syntax.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/action-pinning.log": "389f6b9224365c4380f6d50b27ac433badcc53f8e9801657334906d9ab1a14a9",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/updater.log": "2449efe7412f76526dffa34fa8eadc0f683b8ceb2a36e1bb04e9ff13715d66d4",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/zizmor-updater.log": "dbd1bf4465cf6b3cf19b30dea38fec3ea94cf39a116e4ebdf11c86c8b1455df0",
      "~/.cache/kdev-control/runs/runtime-pin-qualification.Dt44vCsK/codex-auth.log": "95b60214cbe013d4937da6860f1f776fee9782e9e283292124f421afcd24ca83"
    },
    "verdict": "pass"
  }
]
```
