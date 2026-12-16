---
created: 2026-12-15
status: in_progress
requirements:
  - REQ-EXECUTORS-CLOUDFLARE-001
  - REQ-EXECUTORS-CLOUDFLARE-002
system_design:
  - ../../specs/executors/system-design/cloudflare-sandbox.md
legacy_specs: []
---

# Cloudflare Sandbox executor implementation plan

## Overview

The [Cloudflare repository](https://github.com/kdlbs/kandev-plugin-cloudflare/tree/13009021ed31dc14b267dcba07d816e000b1fac2)
retained the original demo during its SDK migration. See
[the migration record](https://github.com/kdlbs/kandev-plugin-cloudflare/blob/13009021ed31dc14b267dcba07d816e000b1fac2/docs/sdk-migration-validation.md).
At that revision, `make package-file` prints `kandev-plugin-template-0.1.0.tar.gz`.
`go test ./server` and `node --test tests/ui-action.test.js` pass for the demo.
A temporary Go overlay test asserted that the value passed to `pluginsdk.Serve`
implements `pluginsdk.ExecutorProviderPlugin`. It failed. No release or catalog entry was found.

## Scope

Deliver the [requirements](../../specs/executors/requirements/cloudflare-sandbox.md)
through the [provider design](../../specs/executors/system-design/cloudflare-sandbox.md).
All implementation paths are relative to the
[Cloudflare plugin at bdbd61e5](https://github.com/kdlbs/kandev-plugin-cloudflare/tree/bdbd61e52afc1a412fde59f54141583a697dca93).
The merged revision has the same Git tree as the tested branch at
[53f694d2](https://github.com/kdlbs/kandev-plugin-cloudflare/commit/53f694d244a57b069a86b5700a4cfe16d920f2f5).
Kandev holds the design package only. Exclude host changes, automatic deployment,
production credentials, publication and edits to any existing installation.

## Technical approach

Start with the Worker so that the Go implementation can use a tested operation protocol.
Replace the template in one package change. Check the installed result before claiming
that Cloudflare works. Use the existing SDK 0.1.0 provider interface. Use Kandev
0.109.0 as the minimum host for retained session and terminal support.
Keep the packaging tool version separately pinned.
No new Kandev feature flag, custom React surface or provider API is necessary.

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

## Tests

The work orders specify the exact commands and scenarios for each criterion.
Use the following regression points in the plugin repository.

- `worker/test/sandbox.test.ts` covers admission, duplicate launch, restart, fencing,
  expiry and destruction. `worker/test/transport.test.ts` covers lease scope and forwarding.
- `server/plugin_test.go` contains `TestCloudflareProviderContract` and
  `TestValidateExecutorProfile`. `server/executor_test.go` contains
  `TestSandboxLifecycle`, `TestBootstrapFailure` and `TestConnectionLease`.
- `scripts/test-verify-package.sh` rejects the template ID, UI and stale archive contents.

## E2E tests

Extend `scripts/stable-host-smoke.mjs` for desktop Chromium and Pixel 5 emulation.
Exercise UI-01, credential handling, disabled profiles and selection on a disposable host.
Use a separate opt-in live test for a task, reconnect and cleanup. Mock results cannot
establish live support.

## Work orders

- [x] [01 Worker and sandbox lifecycle](task-01-worker.md)
- [x] [02 Provider and package](task-02-provider.md)
- [ ] [03 Installed and live verification](task-03-verification.md)

## Verification results

The design passed the following checks in the Kandev checkout.

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check -- docs/specs docs/decisions docs/plans/cloudflare-sandbox
```

The PR documentation coverage check in `.github/scripts/pr-docs.cjs` exempts
documentation-only changes. A run with a simulated runtime change resolved all three work orders.
The plugin [test suite](https://github.com/kdlbs/kandev-plugin-cloudflare/actions/runs/49779356322)
and [package and installation checks](https://github.com/kdlbs/kandev-plugin-cloudflare/actions/runs/49779356259)
passed on the tested branch.
The Worker and provider checks passed. The full archive installed on an isolated
Linux x64 Kandev 0.109.0 host. Profile creation and selection passed on desktop
Chromium and an emulated phone. The released runtime also ran in a local container.
The [verification record](task-03-verification.md#results) lists the evidence and limits.
The live task and cloud cleanup checks require an authorized test deployment.

## Risks

Cloudflare requires an [operator deployment with a paid Workers plan](https://developers.cloudflare.com/sandbox/).
A running sandbox can incur charges after an agent stops. Files disappear at container loss.
Require an authorized isolated environment for the live check. Record a blocked check
if unavailable. A failed cleanup requires follow-up until absence is confirmed.
