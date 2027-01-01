---
name: control-kandev
description: Start disposable Kandev instances, check readiness or replay user journeys with Playwright.
---

# Control Kandev

Use from the repository root with Node, Go and pnpm.
In a fresh checkout run `(cd apps && pnpm install --frozen-lockfile)`.
Run `make bootstrap-e2e` to install Chromium on a fresh machine.
Failed startup reports the private startup.json path before removing
the instance. Check its readiness stage and service error indicators.
Keep existing workspaces and credentials out of verification.

## Named controls

Run `node scripts/kdev-control.mjs --help` for operations. Append
`--instance NAME` consistently to isolate concurrent runs. Check
`doctor --capabilities --json` first. It reports local tool and installed
Chromium availability without starting an app, reading credentials or
contacting providers. Its environment is `local_simulated`; only claim hosts
and devices actually exercised. Use local alternatives when available and
exhaust them before pausing. Record missing external prerequisites as
blockers. Linux uses /proc, macOS uses ps and Python 3 when setsid is
unavailable, Windows uses the PowerShell launcher and process creation times.

```bash
node scripts/kdev-control.mjs start --isolated --instance demo
node scripts/kdev-control.mjs open --instance demo
node scripts/kdev-control.mjs new-task "Verify persistence" --instance demo
node scripts/kdev-control.mjs snapshot --instance demo
node scripts/kdev-control.mjs send "verification followup" --instance demo
node scripts/kdev-control.mjs screenshot --instance demo
node scripts/kdev-control.mjs trace --instance demo
node scripts/kdev-control.mjs record --instance demo
node scripts/kdev-control.mjs stop --instance demo
```

Use synthetic data only. The session records from open until record or
close and expires after ten minutes idle. Keep captures private. Never
enter credentials. Open accepts a local route. Click and wait-settle take
role and exact accessible name. Type takes label and value. Press takes a
Playwright key chord. Upload takes a label and supplies a built-in text
fixture. Inspect snapshot before choosing a unique control. After a timeout
read back actual state before repeating an action. Use console, network,
ws-events, backend-logs and perf-metrics for bounded diagnostics. Trace
exports the event timeline without payloads. Compare operation and session
IDs and verify persisted outcomes independently.

Start defaults to regular task creation. Override one registered feature
only for the instance with `--flag KANDEV_FEATURES_OFFICE=true`.
Use `seed basic` to check the default fixture, `seed active-session` once
to create a mock conversation or `seed multi-workspace` for isolation.
Inspect `reset --dry-run` before `reset --apply`, which replaces the named
instance with a fresh default fixture. Always stop it in cleanup.

For performance use `compare measurements.json` with before and after arrays
of milliseconds, a limit in milliseconds and identical baseline and current
labels encoding browser, viewport, seed, theme and cold or warm mode.
Use at least three samples per group. For visual comparisons use
`compare --visual captures.json` with matching labels, images containing two
approved PNG paths and region containing x, y, width and height in pixels.
Mask dynamic data at capture. Review changed pixels and never overwrite
a baseline automatically. A matching image cannot establish usability.

## Interactive inspection

1. Run `node scripts/kdev-control.mjs start --isolated` once per instance.
   Keep the returned web URL. Use only this URL with
   [Playwright CLI](../playwright-cli/SKILL.md) in a dedicated browser session.
2. Run `node scripts/kdev-control.mjs doctor` before driving and after a
   surprise. It checks process ownership, workspace, mock provider and HTTP
   shell, then checks the New Task action and live socket traffic in Chromium.
   In the browser dismiss onboarding, use the seeded Verification repository
   and explicitly select Mock Fast. Check the controls needed by the
   [journey](references/features/README.md). Inspect console and network
   failures before retrying.
3. Use synthetic inputs. Capture the action, visible outcome and persisted
   effect. Apply the [UI review](../qa/references/ui-review.md). Treat
   provider behavior as simulated. Do not publish raw logs or traces.
4. Close the dedicated browser and run `node scripts/kdev-control.mjs stop`
   even on failure. Report cleanup errors. Never stop a different checkout.
   Restart for a new disposable database if the UI cannot recover.

## Reproducible fixtures

Use the [feature map](references/features/README.md) with the managed
[E2E runner](../e2e/SKILL.md) for seeded repositories, profiles and sessions.
The runner creates and tears down its own instances. Never direct fixture
requests at the interactive instance. Run one project at a time.

Run `node scripts/kdev-control.mjs smoke --journeys all --json` for the
mapped regression subset. For repeated runs in a trusted local checkout,
append `--reuse-build` to validate build receipts for each project and retry.
stdout carries JSON, stderr carries local runner
diagnostics. Review the private summary.json and report.md under the returned
output directory. Synthetic pilot cases retain private PNG screenshots and videos from
the managed results directory under unique names before the next project
starts. Inspect and redact before sharing. Link approved local evidence relative to the run
directory and verify it after teardown with `node scripts/kdev-control.mjs
report RUN_DIRECTORY`. Check for missing or changed hashes. Render the
per-criterion statuses and observations with Kandev rich output when
available. Only attach inspected, approved captures. The smoke checks cover the named
assertions only. Record manual observations and remaining gaps separately.
Use [maintenance](../maintain-verification/SKILL.md) for stale recipes.

Smoke summaries mark `proof_environment: "local_simulated"` and
`simulated_provider: true`. They cannot satisfy hosted, staging or device
gates. The runner retries recognized transient contention at most twice only
before it writes a Playwright report. It preserves the first failure reason.
Authentication, credential, assertion and non-idempotent write failures do
not retry.

## Temporary files

Keep outputs in the [temporary files folder](../../../TOOLING-GUIDANCE.md#temporary-files).
Run `node scripts/kdev-control.mjs stop` when you finish with an instance, even
after a failure. A later `start` reclaims an interrupted instance except on Windows.
