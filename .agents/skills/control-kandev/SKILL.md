---
name: control-kandev
description: Drive a disposable Kandev instance, diagnose readiness and reproduce mapped user journeys with Playwright.
---

# Control Kandev

Use from the repository root on Linux with /proc, Node, Go and pnpm.
In a fresh checkout run `(cd apps && pnpm install --frozen-lockfile)`.
Run `make bootstrap-e2e` to install Chromium on a fresh machine.
Failed startup reports the private startup.json path before removing
the instance. Check its readiness stage and service error indicators.
Keep existing workspaces and credentials out of verification.

## Interactive inspection

1. Run `node scripts/kdev-control.mjs start --isolated` once per checkout.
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
mapped regression subset. stdout carries JSON, stderr carries local runner
diagnostics. Review the private summary.json and report.md under the returned
output directory. Failed synthetic cases retain local PNG screenshots from
the managed results directory under unique names before the next project
starts. Inspect and redact before sharing. Link approved local evidence relative to the run
directory and verify it after teardown. The smoke checks cover the named
assertions only. Record manual observations and remaining gaps separately.
Use [maintenance](../maintain-verification/SKILL.md) for stale recipes.
