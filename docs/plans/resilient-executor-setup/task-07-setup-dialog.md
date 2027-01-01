---
id: "07-setup-dialog"
specification_version: 1
title: "Simplify the setup dialog"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-007
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.2
  - AC-EXECUTORS-ENVIRONMENT-SETUP-007.1
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 07: Simplify the setup dialog

## Summary

The dialog becomes one column in decision order. The agent list explains why workflow agents come first.

## In scope

- Field order, repository rows, agent groups and More options.
- Full-height phone drawer and all locales.

## Out of scope

- Changes to the start request.

## Acceptance

- The dialog sends the same request as today.
- Workflow agents appear under their own heading instead of a line on each agent.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview). Order and grouping are required; spacing is illustrative.

```text
UI-03: Setup dialog
| Set up spritesv2 with an agent                       |
| Repositories                                         |
|   kdlbs/kandev                       [main     ] [x] |
|   + Add repository                                   |
| Setup agent            [Codex, 6 Luna Max        v]  |
|   open list: Used in your workflows / Other agents   |
| Also check these agents (optional)  [chip x] + Add   |
| > More options (workspace, extra instructions)       |
|                              [Cancel] [Start setup]  |
Phone: full-height drawer, body scrolls, footer fixed.
```

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/components/settings/environment-setup/start-setup-dialog.tsx",
  "apps/web/components/settings/environment-setup/start-setup-dialog-body.tsx",
  "apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx",
  "apps/web/components/settings/environment-setup/start-setup-dialog.test.tsx",
  "apps/web/components/settings/environment-setup/environment-setup-options.ts",
  "apps/web/src/locales/en/executors.json",
  "apps/web/e2e/helpers/environment-setup.ts",
  "apps/web/e2e/tests/settings/environment-setup-agent.spec.ts",
  "apps/web/e2e/tests/settings/mobile-environment-setup-agent.spec.ts",
  "apps/web/components/combobox-option-item.tsx"
 ],
 "scenarios": [
  {
   "id": "start",
   "ac": [
    "AC-EXECUTORS-ENVIRONMENT-SETUP-002.2",
    "AC-EXECUTORS-ENVIRONMENT-SETUP-007.1"
   ],
   "owner": "07-setup-dialog",
   "setup": "two repositories, one workflow agent and one other agent",
   "action": "choose repositories, agent and options, then start",
   "expected": "groups are correct, request is unchanged, a missing credential still blocks start",
   "check": "managed Playwright",
   "surfaces": [
    "desktop/dialog",
    "desktop/agent-list",
    "phone/dialog"
   ]
  }
 ]
}
```

## Verification

Run the block from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/environment-setup)
(cd apps/web && pnpm e2e:run tests/settings/environment-setup-agent.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/settings/mobile-environment-setup-agent.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/environment-setup/start-setup-dialog.tsx`
- `apps/web/components/settings/environment-setup/start-setup-dialog-body.tsx`
- `apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx`
- `apps/web/components/settings/environment-setup/start-setup-dialog.test.tsx`
- `apps/web/components/settings/environment-setup/environment-setup-options.ts`
- `apps/web/src/locales/en/executors.json`
- `apps/web/e2e/helpers/environment-setup.ts`
- `apps/web/e2e/tests/settings/environment-setup-agent.spec.ts`
- `apps/web/e2e/tests/settings/mobile-environment-setup-agent.spec.ts`

## Dependencies

None.

## Risks

- The shared agent selector has other consumers. Groups must be optional.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "start",
    "attempt": 1,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "1dbd621cd52b6714ec550404d993585989ea0e5c7dd8931779bfc8f5cdf2296d",
    "observed": "The selector groups workflow agents before other agents; desktop and phone flows preserve the request fields and enforce missing-credential readiness.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/vitest-environment-setup-profiles.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-desktop-final.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-phone-final.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-desktop.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-agent-list-desktop.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-phone.png"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/vitest-environment-setup-profiles.log": "41c533344a4545f7250574e0a4f6d6da72f0c5e6ffa08bd51fec7fc32718ea3c",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-desktop-final.log": "9a7541dd44dcd3e995f0aa7f398eb8597b07b03d96a89049fd1997ddca43c649",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/web-e2e-phone-final.log": "3cd051ce3947d35983de53db4caa87e7414183621e68c6731a2f4e05750399ee",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/scenario-test-index.md": "fc3a6a546e55de8c2cc68d5b3480d81223de666951aa4f741649c58e78397cf8",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-desktop.png": "016da103fe9af51b5c36d025541afd112feb441b2b231e41f7038c4255a3ca4b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-agent-list-desktop.png": "d70671cc82d8ebcf6d4c951414d6530d2613ed91d952d9523b9fb51147ed9004",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-phone.png": "92a4c9254a82af53b78198644ba7abce2534d1282f3cf022ee149c7f40807d00",
      "tmp/executor-ui/order-07-dialog-desktop.png": "016da103fe9af51b5c36d025541afd112feb441b2b231e41f7038c4255a3ca4b",
      "tmp/executor-ui/order-07-agent-list-desktop.png": "d70671cc82d8ebcf6d4c951414d6530d2613ed91d952d9523b9fb51147ed9004",
      "tmp/executor-ui/order-07-dialog-phone.png": "92a4c9254a82af53b78198644ba7abce2534d1282f3cf022ee149c7f40807d00"
    },
    "verdict": "pass",
    "review": {
      "desktop/dialog": {
        "capture": "tmp/executor-ui/order-07-dialog-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured surface is legible and matches the approved layout."
      },
      "desktop/agent-list": {
        "capture": "tmp/executor-ui/order-07-agent-list-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured surface is legible and matches the approved layout."
      },
      "phone/dialog": {
        "capture": "tmp/executor-ui/order-07-dialog-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured phone surface is legible with the expected responsive layout."
      }
    },
    "command": "TMPDIR=/private/tmp/kdv-507d/worker E2E_PORT_OFFSET=0 pnpm -s e2e:run --host --no-build --project chromium -- tests/settings/environment-failure.spec.ts tests/settings/environment-setup-agent.spec.ts tests/settings/executor-profile-tabs.spec.ts tests/settings/executor-profile-routing.spec.ts tests/settings/executors-list.spec.ts tests/settings/environment-repair-journey.spec.ts; TMPDIR=/private/tmp/kdv-507d/worker E2E_PORT_OFFSET=15 pnpm -s e2e:run --host --no-build --project mobile-chrome -- tests/settings/mobile-environment-failure.spec.ts tests/settings/mobile-environment-setup-agent.spec.ts tests/settings/mobile-executor-profile-tabs.spec.ts tests/settings/mobile-executor-profile-routing.spec.ts tests/settings/mobile-executors-list.spec.ts tests/settings/mobile-environment-repair-journey.spec.ts; pnpm exec vitest run components/settings/environment-setup components/settings/profile-edit components/settings/plugin-executor-profile-dialog.test.tsx components/task/environment-setup app/settings/executors"
  },
  {
    "id": "start",
    "attempt": 2,
    "revision": "226c7f9208 (dirty working tree)",
    "digest": "1dbd621cd52b6714ec550404d993585989ea0e5c7dd8931779bfc8f5cdf2296d",
    "observed": "The selector groups workflow agents before other agents; desktop and phone flows preserve the request fields and enforce missing-credential readiness.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-u/desktop-settings.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-u/recheck-desktop.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-u/phone-settings.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-desktop.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-agent-list-desktop.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-phone.png"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-u/desktop-settings.log": "219c08d71661423a1b2653a2e8fa75c48924055b4975224aa4cdf16ce4515190",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-u/recheck-desktop.log": "ffc193314abb2252b8450988fcd664bfcc71f7bdc3ea115c50bc80c9b2720b4d",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-u/phone-settings.log": "948127c8ad92c62c7e6507d1f32324768893d8bf62481cd3d038c3ac31685036",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-desktop.png": "44fe6d75704f779c4b79bd45bb0cc01b5c8e1d2d4cfe9e54a0b9a256c175eb07",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-agent-list-desktop.png": "3464ca64e39612ef2b4bece6a1ed21f158884dd5e1fc77fb948f96569b6fc302",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/kdlbs-kandev/tmp/executor-ui/order-07-dialog-phone.png": "84142f7099075f7d098359d0e42e1eeeaf55197d5a6fb90a1abfa39a2d41298f",
      "tmp/executor-ui/order-07-dialog-desktop.png": "44fe6d75704f779c4b79bd45bb0cc01b5c8e1d2d4cfe9e54a0b9a256c175eb07",
      "tmp/executor-ui/order-07-agent-list-desktop.png": "3464ca64e39612ef2b4bece6a1ed21f158884dd5e1fc77fb948f96569b6fc302",
      "tmp/executor-ui/order-07-dialog-phone.png": "84142f7099075f7d098359d0e42e1eeeaf55197d5a6fb90a1abfa39a2d41298f"
    },
    "verdict": "pass",
    "review": {
      "desktop/dialog": {
        "capture": "tmp/executor-ui/order-07-dialog-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured surface is legible and matches the approved layout."
      },
      "desktop/agent-list": {
        "capture": "tmp/executor-ui/order-07-agent-list-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured surface is legible and matches the approved layout."
      },
      "phone/dialog": {
        "capture": "tmp/executor-ui/order-07-dialog-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The required controls and information are visible in the expected order.",
        "visual_verdict": "pass",
        "visual": "The captured phone surface is legible with the expected responsive layout."
      }
    },
    "command": "See the first line of each log; the desktop repair journey is in recheck-desktop.log.",
    "resolution": "Reran on the final build. The first desktop batch had one repair journey failure when macOS refused to signal a Git process group; the rerun passed."
  }
]
```
