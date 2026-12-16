---
specification_version: 1
id: "02-provider"
title: "Replace the demo with a packaged executor"
status: done
wave: 2
depends_on: ["01-worker"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-CLOUDFLARE-001
  - REQ-EXECUTORS-CLOUDFLARE-002
system_design:
  - ../../specs/executors/system-design/cloudflare-sandbox.md
acceptance_criteria:
  - AC-EXECUTORS-CLOUDFLARE-001.1
  - AC-EXECUTORS-CLOUDFLARE-001.2
  - AC-EXECUTORS-CLOUDFLARE-001.3
  - AC-EXECUTORS-CLOUDFLARE-002.1
  - AC-EXECUTORS-CLOUDFLARE-002.2
  - AC-EXECUTORS-CLOUDFLARE-002.3
  - AC-EXECUTORS-CLOUDFLARE-002.4
  - AC-EXECUTORS-CLOUDFLARE-002.5
---

# Replace the demo with a packaged executor

## Summary

Ship the Go provider as `kandev-plugin-cloudflare-0.1.0.tar.gz`.
Replace the demo identity and behavior together. Retain the package and release safeguards.

## In scope

- First add `TestCloudflareProviderContract` against the plugin passed to
  `pluginsdk.Serve`. Observe failure on the demo. Keep a compile-time interface assertion after conversion.
- Align module, binary, manifest, repository URL, npm metadata, archive checks and CI.
  Omit the optional placeholder author until attribution is confirmed. Keep the independent
  source-control recipe outside the archive. Retire the demo UI tests and bundle.
- Implement the full provider contract using the tested Worker protocol.
  Use the SDK 0.1.0 callback interfaces and the declared schemas. Bind the Worker secret
  to its origin, for example by checking an origin fingerprint in the configured credential
  before any outbound request. Avoid a dependency on previous process memory.
- Set minimum host 0.109.0. Pin `.kandev-tooling-ref` to its commit
  `d953df1c5c7d92940f7844a9e22d1cce6dfeb60f`. Preserve release version checks and
  negative tests. Replace CI greeting assertions with disposable install and discovery checks.

## Out of scope

Host edits, publication, template data migration and live cloud access.

## Acceptance

1. The installed declaration and executable agree on one provider. No demo permission or contribution remains.
2. All seven RPCs operate against the Worker protocol with safe failure and recovery.
3. Both host and full archives pass exact file, version and checksum verification.

## ASCII UI preview

UI-01 covers AC-EXECUTORS-CLOUDFLARE-001.1 through 001.3 in the installed browser check.
The original demo registered a Template sidebar entry and chat action. Remove both.
Use the normal plugin settings and executor profile routes.

```text
Settings > Plugins > Cloudflare Sandbox
Worker URL     [https://worker.example]
Worker token   [********]          [Save]

Settings > Executors > Cloudflare Sandbox
Desktop
Name [Build]         Maximum lifetime 6 hours
Lifetime in minutes [60]       [Save changes]

Phone
Name [Build]
Maximum lifetime 6 hours
Lifetime in minutes [60]
[Save changes]

New task > Executor > Build
Disabled plugin > Build (unavailable)
```

These excerpts show the required grouping. Labels and sample values are illustrative.
Keep the existing field error below an invalid value and retain edits after failure.
Use the host profile page for sustained editing. Stack fields below 768 px.
Keep the save action clear of the keyboard and safe area. Reuse the touch picker for
selection and the status drawer for expiry. Each surface owns one vertical scroll area.
Use shared validation, focus, reduced motion and disabled states. Preserve 28 px desktop
controls and at least 44 px touch targets. Compare both views with the
[UI review](../../../.agents/skills/qa/references/ui-review.md).

See the [complete preview](plan.md#ascii-ui-preview). Order 03 owns the installed browser checks.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/cloudflare-sandbox/plan.md",
    "docs/plans/cloudflare-sandbox/task-02-provider.md"
  ],
  "scenarios": [
    {
      "id": "P1",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-001.1",
        "AC-EXECUTORS-CLOUDFLARE-001.2",
        "AC-EXECUTORS-CLOUDFLARE-001.3"
      ],
      "owner": "02-provider",
      "setup": "Load the manifest and a test host.",
      "action": "Validate profile bounds, missing credentials and a changed origin.",
      "expected": "Register one provider and reject unsafe settings without allocation.",
      "check": "TestCloudflareProviderContract and TestValidateExecutorProfile",
      "surfaces": []
    },
    {
      "id": "P2",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-002.1",
        "AC-EXECUTORS-CLOUDFLARE-002.2"
      ],
      "owner": "02-provider",
      "setup": "Use a fake SDK host and Worker transport.",
      "action": "Fail admission, a checkpoint, transfer, digest verification or startup.",
      "expected": "Prevent invalid bootstrap and retain known handles for recovery.",
      "check": "TestBootstrapFailure",
      "surfaces": []
    },
    {
      "id": "P3",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-002.3",
        "AC-EXECUTORS-CLOUDFLARE-002.4",
        "AC-EXECUTORS-CLOUDFLARE-002.5"
      ],
      "owner": "02-provider",
      "setup": "Use a fresh provider with an existing resource.",
      "action": "Recover, attach, lease each port and repeat cleanup.",
      "expected": "Require matching identity. Preserve uncertainty when cleanup fails.",
      "check": "TestSandboxLifecycle and TestConnectionLease",
      "surfaces": []
    },
    {
      "id": "P4",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-001.1"
      ],
      "owner": "02-provider",
      "setup": "Build the plugin and extract its archive.",
      "action": "Validate checksums, target binaries and release identity.",
      "expected": "Exclude the template UI and Worker files. Reject invalid archives.",
      "check": "scripts/verify-package.sh and make test",
      "surfaces": []
    }
  ]
}
```

## Verification

- P1 (1.1, 1.2, 1.3) Use `TestCloudflareProviderContract` and `TestValidateExecutorProfile`
  to check provider identity, capability bounds, missing credentials, changed origin, redirects,
  incompatible Worker and lifetimes 0, 1, 360 and 361. Confirm no allocation from validation.
- P2 (2.1, 2.2) In `TestBootstrapFailure`, use a fake SDK host and controlled HTTPS client.
  Reject a failed checkpoint, malformed stream, canceled transfer and unreachable API.
  Assert that invalid artifacts never run and that allocated handles remain recoverable.
- P3 (2.3, 2.4, 2.5) In `TestSandboxLifecycle` and `TestConnectionLease`, replay the Worker
  fixtures through a fresh plugin process or instance. Test lost replies, unknown outcomes,
  wrong runtime, lease refresh for control and instance ports, and repeated cleanup.
  Check recorded requests, logs and inventory for credential leaks.
- P4 (1.1) Verify five binaries in the full package, one in the host archive, and generated checksums.
  Run the negative package and release tests through `make test`. Reject demo assets and Worker sources.

```bash
npm ci --ignore-scripts
go test ./server -run '^TestCloudflareProviderContract$' -count=1
go test -race ./server/... -count=1
make check-format vet test sdk-check build
make audit-recipes
tools_dir="$(mktemp -d)"
git -C ../kandev archive "$(cat .kandev-tooling-ref)" apps/backend pluginsdk > "$tools_dir/tooling.tar" &&
  tar -xf "$tools_dir/tooling.tar" -C "$tools_dir" &&
  make verify-package-host KANDEV_TOOLING="$tools_dir/apps/backend" &&
  make verify-package KANDEV_TOOLING="$tools_dir/apps/backend"
git diff --check
```

## Files likely touched

`manifest.yaml`, `go.mod`, `go.sum`, `server/{main,plugin,executor,worker}.go`,
`server/{plugin,executor}_test.go`, `ui/bundle.js`, `tests/ui-action.test.js`,
`package*.json`, `Makefile`, `.kandev-tooling-ref`, `scripts/*verify*.sh`
and `.github/workflows/{build,ci,release}.yml`.

## Risks

The template's archive checks require UI files. Adjust the expected inventory
without weakening checksum or tag checks. Preserve operator access to cleanup after credential rotation.

## Dependencies

Complete `01-worker` first. Run commands from the Cloudflare plugin repository root.
For packaging, place a Kandev checkout at `../kandev` that contains the commit
named in the plugin's `.kandev-tooling-ref`.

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
    "id": "P1",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "f0ea0f6e1dec3fdc6092ae3e68990340d9b9af6e5b7e293ade8054c00b83dde7",
    "observed": "The contract and profile tests passed for valid boundaries and rejected invalid settings.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt": "854dd9ef1b69d6c19d6b1deabbeb7a1bd3f64498773f3d9ffff330be48f07c39"
    }
  },
  {
    "id": "P2",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "f0ea0f6e1dec3fdc6092ae3e68990340d9b9af6e5b7e293ade8054c00b83dde7",
    "observed": "Failures blocked launch. A lost admission reply allowed recovery.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt": "854dd9ef1b69d6c19d6b1deabbeb7a1bd3f64498773f3d9ffff330be48f07c39"
    }
  },
  {
    "id": "P3",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "f0ea0f6e1dec3fdc6092ae3e68990340d9b9af6e5b7e293ade8054c00b83dde7",
    "observed": "The provider rejected the wrong identity, returned matching HTTP and WebSocket headers and confirmed cleanup only on success.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt": "854dd9ef1b69d6c19d6b1deabbeb7a1bd3f64498773f3d9ffff330be48f07c39"
    }
  },
  {
    "id": "P4",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "f0ea0f6e1dec3fdc6092ae3e68990340d9b9af6e5b7e293ade8054c00b83dde7",
    "observed": "All five binaries and the manifest matched their checksums. Negative package and version tests passed.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/provider-checks.txt": "854dd9ef1b69d6c19d6b1deabbeb7a1bd3f64498773f3d9ffff330be48f07c39"
    }
  }
]
```

Tested the [plugin revision in the plan](plan.md#scope). P1 failed on the original template,
then passed. P2 and P3 passed with a controlled Worker transport and SDK host.
The progress test exposed zero counts. The corrected provider supplies valid counts.
P4 initially required template UI files. Updated checks reject those files instead.
The ARM cross-build inherited enabled cgo. All five targets passed after disabling
cgo for packaging. Both package commands above passed with the pinned tooling archive.
All other listed commands passed, including race checks, 14 recipe tests and the audit.
The Linux host archive installed on a fresh Kandev 0.109.0 host.
Discovery and disable/enable passed. The full archive passed release version validation.
