---
id: "01-read-on-connection-open"
specification_version: 1
title: "Read skipped statuses when the connection opens"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
acceptance_criteria:
  - AC-EXECUTORS-TASK-STATUS-001.1
  - AC-EXECUTORS-TASK-STATUS-001.2
  - AC-EXECUTORS-TASK-STATUS-001.8
system_design:
  - ../../specs/executors/system-design/task-status-indicators.md
---

# Task 01: Read skipped statuses when the connection opens

## Summary

A status read skipped because the WebSocket is not open is published as a
failure and not repeated for 90 seconds. Show loading while the connection
opens and read as soon as it is open.

## In scope

- Add `onNextWebSocketStatus` to `lib/ws/connection.ts`.
- Remember skipped scopes in the status resource and make them due on the next
  client status other than `connecting`.
- Unit regressions and one start-page journey on desktop and phone.

## Out of scope

- Reads in flight when a connection drops, the 90-second schedule, the SSH retry
  budget, Kubernetes reads, glyphs, copy, layout and backend code.

## Acceptance

1. While connecting, an indicator without a result shows loading and sends no
   request. Opening the connection causes exactly one read per visible scope.
2. A failed attempt shows unavailable at once, and a later connection recovers
   it without interaction.
3. No read starts for a scope without a consumer or in a hidden document.

## ASCII UI preview

UI-01, AC .8. See the [full preview](plan.md#ascii-ui-preview), which also has
the details view.

```text
                    Connecting         Connected
Before   Task A     [x] red            [x] red until hover or 90 s
After    Task A     [D] neutral        [D] green
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/ws/connection.ts",
    "apps/web/lib/ws/connection.test.tsx",
    "apps/web/lib/ws/client.ts",
    "apps/web/hooks/domains/session/remote-executor-status-resource.ts",
    "apps/web/hooks/domains/session/remote-executor-status-refresh.ts",
    "apps/web/hooks/domains/session/remote-executor-status-resource.test.ts",
    "apps/web/hooks/domains/session/remote-executor-status-transport.test.ts",
    "apps/web/hooks/domains/session/use-remote-executor-status.ts",
    "apps/web/components/task/remote-cloud-tooltip.tsx",
    "apps/web/components/task/remote-cloud-tooltip.test.tsx",
    "apps/web/e2e/tests/kanban/remote-status-connection-helpers.ts",
    "apps/web/e2e/tests/kanban/remote-status-connection.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-remote-status-connection.spec.ts"
  ],
  "scenarios": [
    {
      "id": "skipped-read",
      "owner": "01-read-on-connection-open",
      "ac": ["AC-EXECUTORS-TASK-STATUS-001.1", "AC-EXECUTORS-TASK-STATUS-001.2", "AC-EXECUTORS-TASK-STATUS-001.8"],
      "setup": "Use a fake clock and a controllable client status with a subscribed Remote Docker scope.",
      "action": "Load while connecting, then open the connection, fail the attempt, reconnect after an offline read, or unsubscribe first.",
      "expected": "Loading without a request, then one read. A failed attempt is unavailable at once. No read without a consumer.",
      "check": "Focused Vitest transport and connection cases with request counts and snapshots.",
      "surfaces": []
    },
    {
      "id": "start-page",
      "owner": "01-read-on-connection-open",
      "ac": ["AC-EXECUTORS-TASK-STATUS-001.8"],
      "verification_kind": "simulated",
      "setup": "Seed a task on a Remote Docker executor. Hold the browser WebSocket and simulate a running reply for that task.",
      "action": "Open the start page, check the untouched icon, then release the WebSocket.",
      "expected": "The icon is neutral while held and green after release with one status request and no pointer interaction.",
      "check": "Managed Playwright in chromium and mobile-chrome.",
      "surfaces": ["desktop/connecting", "desktop/connected", "phone/connecting", "phone/connected"]
    }
  ]
}
```

## Verification

Write the unit regressions first and run the Vitest line against unchanged
production code. "stays loading while connecting and reads once when connected"
must fail because the snapshot contains the unavailable error. Add the new
export to the module mock in the transport test. Keep the existing offline tests
unchanged, since they prove the fallback schedule.

The highest-risk failure is an icon that stays loading when the attempt fails.
"reports unavailable as soon as the connection attempt fails" must check this
without advancing the clock by 90 seconds.

For the browser journey, create the `remote_docker` executor and profile through
`ApiClient`, as in `mobile-docker-networks.spec.ts`. Follow
`interceptSSHStatus` for the reply, with `remote_state: "running"` and a current
`remote_checked_at`. Hold the socket by awaiting a promise in the
`routeWebSocket` handler before `connectToServer()`. Never hover or tap before
the final assertion. Confirm that this journey also fails before the fix.

Run the complete block from the repository root:

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run \
  lib/ws/connection.test.tsx \
  hooks/domains/session/remote-executor-status-resource.test.ts \
  hooks/domains/session/remote-executor-status-transport.test.ts \
  hooks/domains/session/use-session-resumption.test.ts \
  components/task/remote-cloud-tooltip.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings \
  lib/ws/connection.ts lib/ws/connection.test.tsx \
  hooks/domains/session/remote-executor-status-resource.ts \
  hooks/domains/session/remote-executor-status-transport.test.ts)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium tests/kanban/remote-status-connection.spec.ts -- --retries=0
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/kanban/mobile-remote-status-connection.spec.ts -- --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/lib/ws/connection.ts`
- `apps/web/lib/ws/connection.test.tsx`
- `apps/web/hooks/domains/session/remote-executor-status-resource.ts`
- `apps/web/hooks/domains/session/remote-executor-status-transport.test.ts`
- `apps/web/e2e/tests/kanban/remote-status-connection-helpers.ts`
- `apps/web/e2e/tests/kanban/remote-status-connection.spec.ts`
- `apps/web/e2e/tests/kanban/mobile-remote-status-connection.spec.ts`

## Dependencies

None.

## Risks

- Tests that mock `@/lib/ws/connection` without the new export fail if they load
  a status while not connected. Only the transport test does so today.

## Parallelism

`sequential`

## Inputs

- [Skipped reads design](../../specs/executors/system-design/task-status-indicators.md#reads-skipped-before-the-connection-opens).
- Patch in [#6457](https://github.com/kdlbs/kandev/issues/6457), with the
  [correction](plan.md#technical-approach).
- `apps/web/e2e/tests/settings/ssh-task-status-helpers.ts`.

## Results

```json
[
 {
  "id": "skipped-read",
  "attempt": 1,
  "revision": "4035c5e018 plus uncommitted changes",
  "digest": "dae9f0463bba8702ec6066a2d9f0777176a381b6b2dcd397e4607cae6f60f149",
  "observed": "Loading without a request while connecting, then one read; a failed attempt is unavailable at once; no read without a consumer. 119 tests pass after 5 failed on the old code.",
  "evidence": [
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/unit.txt"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/unit.txt": "3f67c751b99f7fdf0c93c837aad39ebbc3e00a73c27ec87c3f6b87fc98fb8070"
  },
  "verdict": "pass"
 },
 {
  "id": "start-page",
  "attempt": 1,
  "revision": "4035c5e018 plus uncommitted changes",
  "digest": "dae9f0463bba8702ec6066a2d9f0777176a381b6b2dcd397e4607cae6f60f149",
  "observed": "Untouched icon neutral while the socket is held, green after release with one status request, on desktop and phone. The old code showed a red icon.",
  "evidence": [
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/e2e.txt"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/e2e.txt": "85917fbae2f743ab22ad4a4fa788d1d5e58228564617619a5ca73804df379d86",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/desktop-connecting-details.png": "81ffb1bc68af90f1d311a9e453cedc6e2e03130bc755c6b9a71dd355374b7099",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/desktop-connected-details.png": "5032094ca68272a63ae326dc936cd612d9b93cc2426e6e751e43bc953a126cb6",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/phone-connecting-details.png": "17f26a5d1e8d7c9cc89310cb560fef8c503b36b2bac5338a46da98116b1e4bc7",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/phone-connected-details.png": "d1dac88ff7017a70e6fb74b86f7b81afe4b14d8feb36ad1c242ebb5d516c153f"
  },
  "verdict": "pass",
  "review": {
   "desktop/connecting": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/desktop-connecting-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "The tooltip opens on the neutral icon without extra steps",
    "visual_verdict": "pass",
    "visual": "Loading row is readable and unclipped"
   },
   "desktop/connected": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/desktop-connected-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "The same open tooltip updates in place",
    "visual_verdict": "pass",
    "visual": "Green icon on card and sidebar, rows aligned"
   },
   "phone/connecting": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/phone-connecting-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "One tap opens the existing drawer",
    "visual_verdict": "pass",
    "visual": "Loading row is readable inside the drawer"
   },
   "phone/connected": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open/phone-connected-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "The open drawer updates without another tap",
    "visual_verdict": "pass",
    "visual": "Running and check time are readable and unclipped"
   }
  }
 },
 {
  "id": "skipped-read",
  "attempt": 2,
  "revision": "4035c5e018 plus uncommitted changes, after the retention correction",
  "digest": "66d1f3f5e0a5dc734a8cd3f8173ffa75160d6074f4bf66b9e35f388006a8b177",
  "observed": "Departed scopes are forgotten, the observer is cancelled with the last one, the cache stays at 128, and a new subscriber reads once. 121 tests pass.",
  "resolution": "Review found skipped scopes retained after their last consumer left. Fixed and rechecked.",
  "evidence": [
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/unit.txt"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/unit.txt": "214f393c02195f95097ef02cac0c986cca4cad77e4fc606820f2b136e1cc7f57"
  },
  "verdict": "pass"
 },
 {
  "id": "start-page",
  "attempt": 2,
  "revision": "4035c5e018 plus uncommitted changes, after the retention correction",
  "digest": "66d1f3f5e0a5dc734a8cd3f8173ffa75160d6074f4bf66b9e35f388006a8b177",
  "observed": "Start-page journey passed on chromium and mobile-chrome: neutral while held, green after release with one read.",
  "resolution": "Review found skipped scopes retained after their last consumer left. Fixed and rechecked.",
  "evidence": [
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/e2e.txt"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/e2e.txt": "bc2af8f9febda900eda02d966076301c4a1ead3729d7c79cfeebae594119d1aa",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/desktop-connecting-details.png": "81ffb1bc68af90f1d311a9e453cedc6e2e03130bc755c6b9a71dd355374b7099",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/desktop-connected-details.png": "5032094ca68272a63ae326dc936cd612d9b93cc2426e6e751e43bc953a126cb6",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/phone-connecting-details.png": "17f26a5d1e8d7c9cc89310cb560fef8c503b36b2bac5338a46da98116b1e4bc7",
   "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/phone-connected-details.png": "d1dac88ff7017a70e6fb74b86f7b81afe4b14d8feb36ad1c242ebb5d516c153f"
  },
  "verdict": "pass",
  "review": {
   "desktop/connecting": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/desktop-connecting-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "The tooltip opens on the neutral icon without extra steps",
    "visual_verdict": "pass",
    "visual": "Loading row is readable and unclipped"
   },
   "desktop/connected": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/desktop-connected-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "The same open tooltip updates in place",
    "visual_verdict": "pass",
    "visual": "Green icon on card and sidebar, rows aligned"
   },
   "phone/connecting": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/phone-connecting-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "One tap opens the existing drawer",
    "visual_verdict": "pass",
    "visual": "Loading row is readable inside the drawer"
   },
   "phone/connected": {
    "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_5a6cdx0f/.kandev-artifacts/runs/6457-connection-open-2/phone-connected-details.png",
    "simplicity_verdict": "pass",
    "simplicity": "The open drawer updates without another tap",
    "visual_verdict": "pass",
    "visual": "Running and check time are readable and unclipped"
   }
  }
 }
]
```
