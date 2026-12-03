---
id: "03-capability-feedback"
title: "Build executor policy settings and explain restricted actions"
status: in_progress
wave: 3
depends_on: ["02-startup-activation"]
plan: plan.md
requirements:
  - REQ-EXECUTORS-HOST-001
acceptance_criteria:
  - AC-EXECUTORS-HOST-001.4
  - AC-EXECUTORS-HOST-001.7
  - AC-EXECUTORS-HOST-001.9
  - AC-EXECUTORS-HOST-001.8
  - AC-EXECUTORS-HOST-001.6
system_design:
  - ../../specs/executors/system-design/control-plane-execution.md
---

# Build executor policy settings and explain restricted actions

## Scope

Build the executor policy page under Executors using the instance management API. Show saved, locked and dependent choices, preview which running executor types and host tools a save will stop, and expose revision conflict and cleanup status. Test live save, reload, reversal, deployment locks and unauthorized navigation. Project policy reason through capability and error responses. Update task selection, helper, shell and login states, localized copy and public configuration and executor docs. Document enabling, restarting, activation failure and rollback.

Likely files and packages: `apps/web/components, apps/web/hooks, apps/web/e2e/tests, docs/public/configuration.md, docs/public/executors.md`. Remote helper replacements are outside this order.

## Acceptance and verification

Exercise configured worker selection, no eligible worker and direct host-only action failures on desktop and phone. Verify history stays readable and worker health is independent of host agent discovery. Start with failing tests for these cases.

```sh
make -C apps/backend test
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --project auth tests/auth/host-execution-policy.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-host-execution-policy.spec.ts)
```

Add desktop and phone host-execution-policy specs for the command above. [Combined preview](plan.md#ascii-ui-preview).

## ASCII UI preview

UI-02. Settings > Executors > Executor policy. In this example, deployment disables SSH and the administrator has selected Local for disabling. The impact summary appears before Save. Use existing settings rows on desktop and stacked, labeled controls on phone. Reasons stay visible without hover.

```text
Executor policy
Local        [Disabled]
Worktree      Disabled because Local is disabled
SSH           Disabled by deployment
Kubernetes   [Enabled]

Saving stops Local and Worktree tasks and host shells.
[Save changes]
```

Show Applying while cleanup runs. On failure keep the affected types disabled and display the cleanup status. For a stale edit, reload current selections and ask the operator to review them. Verify AC-EXECUTORS-HOST-001.7 and .8 with keyboard and touch.

On a phone, open Executors from the settings index, then select Executor policy. Use the same form for the single-user administrator when authentication is off. Rows fill the settings content width on both layouts. Both layouts show the type icon beside each label. Verify a packaged plugin gets its own named switch and its selection survives reload independently of the plugin-wide switch. Verify a saved change after reload and check that deployment locks persist.

UI-01. New task executor selector with the restriction active. Desktop and phone use their existing selector or sheet. Place the reason in the scrolling option list so keyboard and touch users can read it. Example names and spacing are illustrative.

```text
Executor
  Local        Unavailable
  Worktree     Unavailable
  Local execution is disabled on this instance.
  Kubernetes   Select
```

Apply the same inline explanation at host terminal and login entry points. If no worker is eligible, show “A worker executor is required.” Verify AC-EXECUTORS-HOST-001.6 at both viewport sizes.

## Results

Web typecheck and 68 settings-route and task-form tests passed. The auth desktop and mobile-chrome Playwright projects each passed the policy scenario on a fresh backend build. They covered deployment locks, live save and reversal, host shell stop and denial, and persistence after restart. Live worker selection with real credentials remains unverified.

Desktop and phone browser tests also opened the editor from Executors with authentication off, saved and reversed a Worktree restriction, and confirmed that SSH stayed locked by deployment after reload. The authenticated scenario exercised the redirect from the previous System URL. The isolated sandbox showed an icon for each of its eight executor types at both viewport sizes.

The desktop and phone suites installed a packaged plugin, saved and reversed a restriction on its named executor provider, and checked the effect of the plugin-wide switch. All four browser tests passed. In the isolated sandbox, the list filled the settings column at 1,248 CSS pixels on desktop and 361 CSS pixels on phone. The switches had 16 CSS pixels of inset on desktop and 12 on phone.
