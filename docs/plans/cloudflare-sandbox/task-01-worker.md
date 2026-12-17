---
specification_version: 1
id: "01-worker"
title: "Control one Cloudflare sandbox per launch"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-CLOUDFLARE-001
  - REQ-EXECUTORS-CLOUDFLARE-002
system_design:
  - ../../specs/executors/system-design/cloudflare-sandbox.md
acceptance_criteria:
  - AC-EXECUTORS-CLOUDFLARE-001.2
  - AC-EXECUTORS-CLOUDFLARE-002.1
  - AC-EXECUTORS-CLOUDFLARE-002.2
  - AC-EXECUTORS-CLOUDFLARE-002.3
  - AC-EXECUTORS-CLOUDFLARE-002.4
  - AC-EXECUTORS-CLOUDFLARE-002.5
---

# Control one Cloudflare sandbox per launch

## Summary

Supply an operator-deployable Worker and container image. Test the private protocol
against a controlled container adapter before connecting the plugin.

## In scope

- Pin compatible Worker tooling and runtime types. Supply the Durable Object binding,
  image definition, migration and example deployment configuration without secrets.
- Define fixed management calls for compatibility, admission, transfer, start, lookup,
  lease issuance and deletion. Specify payloads, limits and safe errors in shared test fixtures.
- Persist the operation record before start. Serialize conflicting requests.
  Implement authenticated forwarding, inactivity management and deadline cleanup.

## Out of scope

Go registration, public preview URLs, live deployment and general command execution APIs.

## Acceptance

1. Only a valid caller can start the fixed image or reach the authorized runtime port.
2. Duplicate or delayed requests cannot replace a sandbox or affect a successor.
3. Expiry revokes access and triggers verifiable cleanup even when Kandev is offline.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/cloudflare-sandbox/plan.md",
    "docs/plans/cloudflare-sandbox/task-01-worker.md"
  ],
  "scenarios": [
    {
      "id": "W1",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-001.2",
        "AC-EXECUTORS-CLOUDFLARE-002.1"
      ],
      "owner": "01-worker",
      "setup": "Use a fake container and shared storage.",
      "action": "Retry admission after cancellation and object recreation.",
      "expected": "Only one start succeeds. Invalid credentials fail and a late start cannot undo absence.",
      "check": "worker/test/sandbox.test.ts",
      "surfaces": []
    },
    {
      "id": "W2",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-002.2",
        "AC-EXECUTORS-CLOUDFLARE-002.3"
      ],
      "owner": "01-worker",
      "setup": "Stage the runtime in batches.",
      "action": "Send a bad digest and exercise both runtime ports with signed leases.",
      "expected": "Reject invalid uploads and leases. Preserve Kandev authentication on forwarded requests.",
      "check": "worker/test/sandbox.test.ts and worker/test/transport.test.ts",
      "surfaces": []
    },
    {
      "id": "W3",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-002.4",
        "AC-EXECUTORS-CLOUDFLARE-002.5"
      ],
      "owner": "01-worker",
      "setup": "Use a fake clock and simulate a failed deletion.",
      "action": "Advance through the deadline and retry destruction.",
      "expected": "Keep the original expiry. Reject stale ownership and confirm loss after retry.",
      "check": "worker/test/sandbox.test.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

- W1 (1.2, 2.1) In `sandbox.test.ts`, reject a bad token and check compatibility with zero starts.
  Race duplicate admissions, cancel one waiter and lose the reply. Recreate the object with the same storage.
  Check the same handle and one start. Reject a changed digest. Fence delayed starts after absence.
- W2 (2.2, 2.3) Reject missing chunks, a digest mismatch and repeated bootstrap.
  In `transport.test.ts`, exercise HTTP and upgraded sockets on two ports.
  Assert preserved Kandev authentication, removed lease headers and denial for altered, expired or cross-resource tokens.
- W3 (2.4, 2.5) Advance a fake clock through inactivity, object restart and expiry with an open socket.
  Confirm the original deadline, closed access and eventual removal after a failed destroy.
  Check a stale cleanup against a successor and verify that lookup never starts a stopped container.

```bash
npm ci --prefix worker --ignore-scripts
npm --prefix worker run typecheck
npm --prefix worker test
npm --prefix worker run build
git diff --check
```

The build script must perform local bundling only. Use injected test secrets.
Inspect emitted logs and stored records for the secret sentinels.

## Files likely touched

New `worker/package.json`, `worker/package-lock.json`, `worker/tsconfig.json`,
`worker/wrangler.jsonc`, `worker/Dockerfile`, `worker/src/index.ts`,
`worker/src/sandbox.ts`, `worker/test/{sandbox,transport}.test.ts`,
`worker/README.md` and `tests/fixtures/worker/`.

## Risks

A container can stop while code runs inside it. Test the alarm and restore inactivity
settings on object restart. A local adapter cannot establish real network or billing behavior.

## Dependencies

None. Run commands from the Cloudflare plugin repository root.

## Parallelism

Sequential.

## Inputs

Use the [requirements](../../specs/executors/requirements/cloudflare-sandbox.md),
[design](../../specs/executors/system-design/cloudflare-sandbox.md) and [plan](plan.md).
The scenario suffixes above refer to the acceptance IDs in this file.

## Results

```json
[
  {
    "id": "W1",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "040e91245071069fdb9bc06241cb37e96a4d10ea7578f04cccefb69e5adbcaee",
    "observed": "The fake container started once. Cancellation did not affect the other caller.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/worker-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/worker-checks.txt": "c7825a7aa051b04ac676f6ad4cadd52cc691a341afa71a891a64e18b324f27e4"
    }
  },
  {
    "id": "W2",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "040e91245071069fdb9bc06241cb37e96a4d10ea7578f04cccefb69e5adbcaee",
    "observed": "The Worker rejected an invalid digest and expired leases. Forwarding preserved authentication and upgrade headers.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/worker-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/worker-checks.txt": "c7825a7aa051b04ac676f6ad4cadd52cc691a341afa71a891a64e18b324f27e4"
    }
  },
  {
    "id": "W3",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "040e91245071069fdb9bc06241cb37e96a4d10ea7578f04cccefb69e5adbcaee",
    "observed": "The alarm retried deletion. Expired and stale requests could not restart compute.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/worker-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/worker-checks.txt": "c7825a7aa051b04ac676f6ad4cadd52cc691a341afa71a891a64e18b324f27e4"
    }
  }
]
```

Tested the [plugin revision in the plan](plan.md#scope). All five commands above passed.
The initial tests failed before the Worker existed. All six Worker cases passed.
W1 confirmed one start and late-request rejection. W2 checked ordered writes,
a full 4 MiB upload, checksum failure, stale ownership, both port paths and authentication on simulated upgrades.
W3 confirmed deadline deletion and retry. The fake container models stream
termination by stopping compute. Live WebSocket termination remains part of V4.
Podman built the image. Wrangler 4.173.1 completed a deployment dry run with
a local Podman wrapper for Docker flags and stdin. No cloud resources were created.
