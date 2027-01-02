---
id: "01-command-display"
specification_version: 1
title: "Readable commands and CPU order"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-003
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-003.3
  - AC-PLATFORM-RESOURCES-004.3
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 01: Readable commands and CPU order

## Summary

Show the program name and shortened paths in both command lists, and order the process tree by subtree CPU.

## In scope

The shared formatter, both row renderers, tree ordering and their tests.

## Out of scope

Backend changes, popover selection, other Task Manager tabs.

## Acceptance

- Both surfaces show the executable's file name, then dimmed arguments with long paths shortened, and keep the full command in the title.
- A parent whose descendants use more CPU than a sibling sorts above that sibling.

## UI mocks

`ui-01` and `ui-02` are described in prose below; the mock source is not committed. Program first, arguments dimmed and clipped at the end, columns unchanged (AC-PLATFORM-RESOURCES-003.3, AC-PLATFORM-RESOURCES-004.3).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/system-metrics/process-command.ts","apps/web/components/system-metrics/process-command.test.ts","apps/web/components/system-metrics/session-resource-details.tsx","apps/web/components/system-metrics/session-resources.test.tsx","apps/web/components/system-metrics/task-manager-inspect.tsx","apps/web/components/system-metrics/task-manager-model.ts","apps/web/components/system-metrics/task-manager.test.tsx","apps/web/e2e/tests/task/session-resources.spec.ts","apps/web/e2e/tests/task/mobile-session-resources.spec.ts","apps/backend/internal/agentctl/server/process/resource_command.go","apps/backend/internal/agentctl/server/process/resource_command_test.go","apps/backend/internal/agentctl/server/process/resource_usage.go","apps/backend/internal/system/metrics/resource_counters.go","apps/backend/internal/system/metrics/resource_stream.go","apps/web/lib/types/session-resources.ts"],"scenarios":[{"id":"commands","ac":["AC-PLATFORM-RESOURCES-003.3","AC-PLATFORM-RESOURCES-004.3"],"owner":"01-command-display","setup":"processes with long executable and script paths, a URL argument and no command","action":"open the popover and Processes","expected":"file name first, short paths, URL unchanged, full command in title","check":"Vitest and managed Playwright","surfaces":["desktop","phone"]},{"id":"order","ac":["AC-PLATFORM-RESOURCES-004.3"],"owner":"01-command-display","setup":"idle parent with a busy child beside a moderately busy sibling","action":"open Processes","expected":"the busy subtree is first and depth is unchanged","check":"Vitest","surfaces":[]}]}
```

## Verification

The likely failure is a program name that disappears or repeats when the process name differs from the executable, such as `MainThread` for `node`. Cover that case in `commands`.

```bash
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web exec vitest run components/system-metrics && pnpm --filter @kandev/web run typecheck && pnpm --filter @kandev/web run lint)
```

```bash
(make build-backend build-web && cd apps/web && pnpm e2e:run tests/task/session-resources.spec.ts && pnpm e2e:run --project=mobile-chrome tests/task/mobile-session-resources.spec.ts)
```

## Files likely touched

- `apps/web/components/system-metrics/`
- `apps/web/e2e/tests/task/session-resources.spec.ts`
- `apps/web/lib/types/session-resources.ts`
- `apps/backend/internal/agentctl/server/process/resource_command.go`
- `apps/backend/internal/agentctl/server/process/resource_usage.go`
- `apps/backend/internal/system/metrics/resource_counters.go`
- `apps/backend/internal/system/metrics/resource_stream.go`

## Dependencies

None

## Risks

Existing assertions expect the process name as the program.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/platform/requirements/session-resources.md) and [design, Inspection](../../specs/platform/system-design/session-resources.md#inspection).
- `task-manager-inspect.tsx`: `splitProcessCommand`, to replace.
- `task-manager-model.ts`: `orderProcessTree`, `compareProcesses`.
- `apps/backend/internal/agentctl/server/process/resource_command.go`: `resourceCommand`, the shape of the masked command.

## Results

Fixup after PR #6596 review: the backend now sends the masked program and arguments separately from argv, so a path with spaces keeps its file name. Backslash separators apply only to Windows-style paths. Subtree totals are computed in one pass. Re-run: 63 frontend unit tests, typecheck and lint passed; Go tests for the process and metrics packages passed; desktop E2E 7 passed and phone E2E 2 passed after rebuilding the backend and web E2E artifacts. The local plan gate is stale because the inputs changed; the popover visual review has not been re-run on this head.

```json
[
  {
    "id": "commands",
    "attempt": 1,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "d375097b9ee1c61acaf50f4af5b15c9f42a2248bcba39e9cfc09e06012fd0482",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics; e2e:raw session-resources.spec.ts (chromium) and mobile-session-resources.spec.ts (mobile-chrome)",
    "observed": "58 unit tests, 7 desktop and 2 phone E2E passed. Temporary screenshot steps showed program names, shortened paths and dimmed arguments.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "1d439c19245a384cd6f4c6ab7cb07195864452860f964cf46ff015cb2791c273",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log": "a50cffc790a267974dcadbf605dbb43c218014b7b6c2df92856ac12937725011",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log": "b7a40fdfa1165de5a0345318f051d1392c0e117c6526e28a92ac0e83fc2bcebb",
      "apps/web/.pr-assets/evidence/command-display/popover-desktop.png": "791876b56d39d95cb9a7c7a3d20757c00164d3ffd1f8f79dbeb19140cc60e9eb",
      "apps/web/.pr-assets/evidence/command-display/processes-phone.png": "66dcd49d43c00000672211c4b366f6789af1e2a68b0547d289668a82724aab43"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/evidence/command-display/popover-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls; the program reads first",
        "visual_verdict": "pass",
        "visual": "Arguments are dimmed and aligned columns are unchanged"
      },
      "phone": {
        "capture": "apps/web/.pr-assets/evidence/command-display/processes-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row composition as before",
        "visual_verdict": "pass",
        "visual": "No page overflow; long arguments clip at the end"
      }
    }
  },
  {
    "id": "order",
    "attempt": 1,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "d375097b9ee1c61acaf50f4af5b15c9f42a2248bcba39e9cfc09e06012fd0482",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics",
    "observed": "The new subtree and cycle case failed before the change and passes after it.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "1d439c19245a384cd6f4c6ab7cb07195864452860f964cf46ff015cb2791c273"
    },
    "verdict": "pass"
  },
  {
    "id": "commands",
    "attempt": 2,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "6657dcebdd6748e0df5bf612e6dd360724976889baa6f9103432a49a5a3226bc",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics; e2e:raw session-resources.spec.ts (chromium) and mobile-session-resources.spec.ts (mobile-chrome)",
    "observed": "58 unit tests, 7 desktop and 2 phone E2E passed. Temporary screenshot steps showed program names, shortened paths and dimmed arguments. Rerun after declaring mocks.html as an input, with product code unchanged and captures reused from the same build. One phone E2E run failed during seeding (workspace not found); the next run passed 2/2.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "1c6b39d35372ea64824bed86faf55ced9423844a534170d431f4329a1e3a69c4",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log": "6ac4e2ee2eaf911b27323b1a8cc99f82f2ad977f10f567d66fd308f1eae9004a",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log": "9bd0a40e44bf0e4f8e93ad55e8b059e39861fcf1a581c1c66170d8ccbd46bebd",
      "apps/web/.pr-assets/evidence/command-display/popover-desktop.png": "791876b56d39d95cb9a7c7a3d20757c00164d3ffd1f8f79dbeb19140cc60e9eb",
      "apps/web/.pr-assets/evidence/command-display/processes-phone.png": "66dcd49d43c00000672211c4b366f6789af1e2a68b0547d289668a82724aab43"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/evidence/command-display/popover-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls; the program reads first",
        "visual_verdict": "pass",
        "visual": "Arguments are dimmed and aligned columns are unchanged"
      },
      "phone": {
        "capture": "apps/web/.pr-assets/evidence/command-display/processes-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row composition as before",
        "visual_verdict": "pass",
        "visual": "No page overflow; long arguments clip at the end"
      }
    },
    "resolution": "Attempt 1 went stale when mocks.html was declared as an input; all checks were rerun."
  },
  {
    "id": "order",
    "attempt": 2,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "6657dcebdd6748e0df5bf612e6dd360724976889baa6f9103432a49a5a3226bc",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics",
    "observed": "The new subtree and cycle case failed before the change and passes after it. Rerun after declaring mocks.html as an input, with product code unchanged and captures reused from the same build. One phone E2E run failed during seeding (workspace not found); the next run passed 2/2.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "1c6b39d35372ea64824bed86faf55ced9423844a534170d431f4329a1e3a69c4"
    },
    "verdict": "pass",
    "resolution": "Attempt 1 went stale when mocks.html was declared as an input; all checks were rerun."
  },
  {
    "id": "commands",
    "attempt": 3,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "79d0720a279032fecab92ffd37b6db2284d30541f1fda2a79025b55467754e8e",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics; e2e:raw session-resources.spec.ts (chromium) and mobile-session-resources.spec.ts (mobile-chrome)",
    "observed": "60 unit tests, 7 desktop and 2 phone E2E passed on the rebuilt bundle, with new captures.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "226d02850b32eb17b540800047cde553f127f36ebca7e12c2df4e0ca7b6a9a33",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log": "1fc8f711eb2e47dba2d1abcd246b902904d47c94ba540565556fbf1b29153847",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log": "9517a6e1d5623ae3070a8aac1cd7192e330bf53846b54d7b95779ca576e6f2b4",
      "apps/web/.pr-assets/evidence/command-display/popover-desktop.png": "4e3b16d8944e031b30250c1dd70531650037b25d4cc94296556744fd97406ecc",
      "apps/web/.pr-assets/evidence/command-display/processes-phone.png": "66dcd49d43c00000672211c4b366f6789af1e2a68b0547d289668a82724aab43"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/evidence/command-display/popover-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls; the program reads first",
        "visual_verdict": "pass",
        "visual": "Arguments are dimmed and aligned columns are unchanged"
      },
      "phone": {
        "capture": "apps/web/.pr-assets/evidence/command-display/processes-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row composition as before",
        "visual_verdict": "pass",
        "visual": "No page overflow; long arguments clip at the end"
      }
    },
    "resolution": "Review fixes for assignment prefixes and home or drive roots changed the inputs; the two new formatter cases failed before the fix and pass after it."
  },
  {
    "id": "order",
    "attempt": 3,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "79d0720a279032fecab92ffd37b6db2284d30541f1fda2a79025b55467754e8e",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics",
    "observed": "Subtree, cycle and sibling tie cases passed.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "226d02850b32eb17b540800047cde553f127f36ebca7e12c2df4e0ca7b6a9a33"
    },
    "verdict": "pass",
    "resolution": "Review fixes for assignment prefixes and home or drive roots changed the inputs; the two new formatter cases failed before the fix and pass after it."
  },
  {
    "id": "commands",
    "attempt": 4,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "1098f13d41d5b220fb9dc56e90ef4ba3a3e54dc19538ef40e426ddf14442c4ca",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics; e2e:raw session-resources.spec.ts (chromium) and mobile-session-resources.spec.ts (mobile-chrome)",
    "observed": "61 unit tests, 7 desktop and 2 phone E2E passed on the rebuilt bundle, with new captures.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "ed6421042dc0fbb591bd32024b4e25d49dbbcb5b83194e40ba44af4bfeaf088e",
      "apps/web/.pr-assets/evidence/command-display/e2e-desktop.log": "be75c9af03a5c41d6f91d35dcd55f1c0e40dbb1dc323975ca696da3fb9d2ac67",
      "apps/web/.pr-assets/evidence/command-display/e2e-phone.log": "89dfd088ea5c957c00aeeea547e81841fa79f2dfe1fa3147b9dd47cc9e10d795",
      "apps/web/.pr-assets/evidence/command-display/popover-desktop.png": "4cd29bdf2904ccc51a18edb97e97b843f1599def03afd879c2425c2305abb906",
      "apps/web/.pr-assets/evidence/command-display/processes-phone.png": "66dcd49d43c00000672211c4b366f6789af1e2a68b0547d289668a82724aab43"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/evidence/command-display/popover-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls; the program reads first",
        "visual_verdict": "pass",
        "visual": "Arguments are dimmed and aligned columns are unchanged"
      },
      "phone": {
        "capture": "apps/web/.pr-assets/evidence/command-display/processes-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same row composition as before",
        "visual_verdict": "pass",
        "visual": "No page overflow; long arguments clip at the end"
      }
    },
    "resolution": "A review fix for a literal ~ directory changed the inputs; its new case failed before the fix and passes after it."
  },
  {
    "id": "order",
    "attempt": 4,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e+dirty",
    "digest": "1098f13d41d5b220fb9dc56e90ef4ba3a3e54dc19538ef40e426ddf14442c4ca",
    "command": "pnpm --filter @kandev/web exec vitest run components/system-metrics",
    "observed": "Subtree, cycle and sibling tie cases passed.",
    "evidence": [
      "apps/web/.pr-assets/evidence/command-display/vitest.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/command-display/vitest.log": "ed6421042dc0fbb591bd32024b4e25d49dbbcb5b83194e40ba44af4bfeaf088e"
    },
    "verdict": "pass",
    "resolution": "A review fix for a literal ~ directory changed the inputs; its new case failed before the fix and passes after it."
  }
]
```

The popover was not captured at phone width; the drawer component test covers it. The `e2e:raw` runner was used after rebuilding, in place of `e2e:run`.
