---
specification_version: 1
id: "03-verification"
title: "Verify the installed plugin and a live task"
status: pending
wave: 3
depends_on: ["02-provider"]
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

# Verify the installed plugin and a live task

## Summary

Prove that the archive works through Kandev. Distinguish isolated installation
and browser evidence from a live Cloudflare task.

## In scope

- Adapt the existing minimum-host smoke script and CI to the new settings and provider.
  Use an isolated HOME, XDG directories, database, temporary directory and loopback port.
  Check the official Linux x64 archive digest and running host version.
- Document Worker deployment, the image, credentials, reachable Kandev API,
  Git access, lifetime and costs, rotation, cleanup and troubleshooting in the plugin README.
  Replace current template instructions. Retain the historical SDK migration record.
- Provide an opt-in live test with a dedicated Worker and disposable repository.
  Require explicit authorization for paid resources. Never use a primary Kandev instance.

## Out of scope

Release tags, marketplace registration, automatic account changes and production data.

## Acceptance

1. An isolated install proves the provider appears exactly once and has no template contributions.
2. Desktop and phone checks prove that a saved profile survives reload and can be selected.
3. A live task proves remote execution and recovery. Confirm deletion independently at the Worker.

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

See the [combined preview](plan.md#ascii-ui-preview). Use the host
`mobile-plugin-executor-profiles.spec.ts` as the touch and breakpoint reference.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/cloudflare-sandbox/plan.md",
    "docs/plans/cloudflare-sandbox/task-03-verification.md"
  ],
  "scenarios": [
    {
      "id": "V1",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-001.1",
        "AC-EXECUTORS-CLOUDFLARE-001.2"
      ],
      "owner": "03-verification",
      "setup": "Install the archive on Kandev 0.109.0 with a TLS fixture.",
      "action": "Test invalid credentials and disable and enable the provider twice.",
      "expected": "Expose one provider, keep the token masked and allocate no containers.",
      "check": "scripts/stable-host-smoke.mjs",
      "surfaces": []
    },
    {
      "id": "V2",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-001.3"
      ],
      "owner": "03-verification",
      "setup": "Use Chromium and Pixel 5 emulation.",
      "action": "Create a profile, edit it and select it after reload.",
      "expected": "Reject invalid lifetimes and retain the saved value on both layouts.",
      "check": "scripts/stable-host-smoke.mjs",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "V3",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-002.1",
        "AC-EXECUTORS-CLOUDFLARE-002.2",
        "AC-EXECUTORS-CLOUDFLARE-002.3",
        "AC-EXECUTORS-CLOUDFLARE-002.4"
      ],
      "owner": "03-verification",
      "setup": "Use a dedicated Worker and disposable repository.",
      "action": "Run a task, restart the host and reconnect after agent Stop.",
      "expected": "Preserve one workspace, file, handle and original deadline across reconnects.",
      "check": "Guarded live script and manual V3 task test",
      "surfaces": []
    },
    {
      "id": "V4",
      "ac": [
        "AC-EXECUTORS-CLOUDFLARE-002.4",
        "AC-EXECUTORS-CLOUDFLARE-002.5"
      ],
      "owner": "03-verification",
      "setup": "Use the test task and a second short-lived sandbox.",
      "action": "Archive the task, wait for the other sandbox to expire and check Cloudflare.",
      "expected": "Confirm both containers stop and old connections cannot restore them.",
      "check": "Guarded live script and manual V4 cleanup test",
      "surfaces": []
    }
  ]
}
```

## Verification

- V1 (1.1, 1.2) Install the verified archive into a fresh host. Verify one provider,
  no demo entry or ping handler and masked settings after reload. Reject invalid credentials
  with no allocation. Disable and enable twice. Confirm a single provider.
- V2 (1.3) Use an authenticated, non-allocating test Worker for desktop Chromium and Pixel 5.
  Save and reopen a profile, reject an invalid lifetime, select it in New task and check
  the saved selection after disable. Check keyboard operation, touch targets, scrolling,
  safe-area clearance, name and retention at 767 and 768 px, and no horizontal overflow.
- V3 (2.1 through 2.4) On an authorized test deployment start one task.
  Check a prompt response, an interactive terminal, a file write and Git status.
  Read the file from a second surface. Refresh the lease, restart the host and reconnect.
  Check the same marker and handle, one allocation and the original expiry. Repeat after agent Stop.
- V4 (2.4, 2.5) Archive the test task and verify absence independently.
  Allow a separate short-lived sandbox to expire. Confirm access denial, workspace loss and no replacement.
  In a finalizer request authorized cleanup for any remaining test resources.
  Record unresolved handles and costs without tokens.

Create the following entry points in this order. The isolated script owns host startup,
package upload, test Worker setup, browser dependencies and teardown. The live script
must require an explicit opt-in and dedicated credentials from the environment.

```bash
npm ci --ignore-scripts
node scripts/stable-host-smoke.mjs --version 0.109.0 --package kandev-plugin-cloudflare-0.1.0.tar.gz
git diff --check
```

Only in the authorized disposable environment run the live check.

```bash
KANDEV_CLOUDFLARE_LIVE=1 node scripts/cloudflare-live.mjs --package kandev-plugin-cloudflare-0.1.0.tar.gz
```

Keep live evidence pending until both scenarios pass. Record the archive SHA-256,
platform, Worker revision and sanitized screenshots. Do not copy secret-bearing traces.

## Files likely touched

`README.md`, `docs/repository-baseline.md`, `scripts/stable-host-smoke.mjs`,
`scripts/cloudflare-live.mjs`, `package*.json` and `.github/workflows/build.yml`.

## Risks

A mock cannot prove Cloudflare routing, image support or billing termination.
An unreachable Kandev API can prevent launch even with valid Worker settings.

## Dependencies

Complete `02-provider` first. Run commands from the Cloudflare plugin repository root.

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
    "id": "V1",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "85447bc06f8cc676b8b57e819f28f4bde510ca873f8849ad483899239532979a",
    "observed": "The fixture received no allocation calls. Provider discovery and redaction passed.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/browser.txt"
    ],
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/browser.txt": "1b25c21ea3d8d6a1badafaf482a8a3262a7aaeecca499e21119fa7cde878e494"
    }
  },
  {
    "id": "V2",
    "attempt": 1,
    "revision": "53f694d244a57b069a86b5700a4cfe16d920f2f5",
    "digest": "85447bc06f8cc676b8b57e819f28f4bde510ca873f8849ad483899239532979a",
    "observed": "Both layouts rejected 361 minutes, kept the edit to 45 minutes and allowed selection.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/cloudflare-sandbox/evidence/browser.txt",
      "docs/plans/cloudflare-sandbox/evidence/desktop.png",
      "docs/plans/cloudflare-sandbox/evidence/phone.png"
    ],
    "review": {
      "desktop": {
        "capture": "docs/plans/cloudflare-sandbox/evidence/desktop.png",
        "simplicity": "The profile edit stays on one page.",
        "visual": "The lifetime limit sits beside the name and the saved value is visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "docs/plans/cloudflare-sandbox/evidence/phone.png",
        "simplicity": "The fields form one vertical sequence.",
        "visual": "The lifetime limit fits below the name. The touch input shows the saved value without horizontal scrolling.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/cloudflare-sandbox/evidence/browser.txt": "1b25c21ea3d8d6a1badafaf482a8a3262a7aaeecca499e21119fa7cde878e494",
      "docs/plans/cloudflare-sandbox/evidence/desktop.png": "109cde5af9016fdcf88c04ab6c33f600c78d5718ee8b1b2990b9ac006b13c8c7",
      "docs/plans/cloudflare-sandbox/evidence/phone.png": "624c8c8c337e0b03e2b32c26437f80c6702c2ced6c2b77501658e1c78c9cc295"
    }
  }
]
```

Tested the [plugin revision in the plan](plan.md#scope) on Linux x64.
The installation commands above passed. The isolated browser check used local
OpenSSL and Chromium library paths. The verified Kandev 0.109.0 Linux x64 archive
had SHA-256 `c362723948efe436e1a4d7c7090f942faf051f50d2e1b8a8943ce2966b4d327b`.

- V1 passed. The full plugin installed and exposed one provider. The demo webhook
  returned 404. The masked setting stayed out of readback. A bad secret blocked
  profile creation. The TLS fixture received no allocation calls. Two disable
  and enable cycles preserved the profiles and the single provider.
- V2 passed in desktop Chromium and Pixel 5 emulation. Both rejected 361 minutes,
  saved 60, persisted an edit to 45 across reload and selected the saved profile.
  The editor showed the six-hour limit. The test checked keyboard and touch input,
  field heights, layout at 767 and 768 px, and horizontal overflow.
  See the [desktop](evidence/desktop.png) and [phone](evidence/phone.png) captures.
  Physical keyboard and device safe-area behavior remain unverified.
  Early runs exposed a stale template assertion, an incorrect alert selector
  and an incorrect fetch response check. The corrected script passed on rerun.
- V3 and V4 remain open. No authorized paid Worker or credentials were available.
  The live script refused to run without opt-in. No Worker revision was deployed.
  No cloud resources were created.

The following checks used temporary local scripts outside the published repository.
For repeatable installation checks, use the commands in [Verification](#verification).
The local command `bash .build/verify-runtime.sh` ran the released
agentctl in a network-isolated Podman container. Authentication, instance port
41001, health and a Git file change passed. A temporary local harness ran
`node .build/offline.mjs --package "$(make -s package-file)"` against the Worker
code and the same image. Transfer, routing, reattachment, destruction and expiry
passed. The harness simulated Cloudflare storage, networking and the external API
probe. It did not test a live agent task or a real Cloudflare WebSocket.

Archive SHA-256 values from the plugin workspace follow.

- `kandev-plugin-cloudflare-0.1.0.tar.gz` has digest `c86461d6009c83174b1c2ee4736cb5c91f31bd6b4722b9569320557439705780`.
- `kandev-cloudflare-worker-0.1.0.tar.gz` from `make package-worker` has digest `e3fa20bd4e26e5d406d14e6e80e300e4c0d0f962852a002868a1facb51d7eaee`.

All five binaries passed checksum checks. Only Linux x64 ran in the installed host.
The extracted Worker passed dependency installation, type checking, tests and build.

## Resume

Use an authorized disposable Worker, repository, agent profile and reachable test host.
Follow the [plugin test guide](https://github.com/kdlbs/kandev-plugin-cloudflare/blob/bdbd61e52afc1a412fde59f54141583a697dca93/README.md#test-a-dedicated-cloudflare-deployment)
for the environment variables and the guarded live command.
Run the separate task checks in V3 and V4. Confirm removal in Cloudflare even after
a failed test. Record the deployment revision, outcome and any unresolved resources.
