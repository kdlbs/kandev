---
id: "01-reconnect-after-restart"
specification_version: 1
title: "Reconnect after a restart"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-SEND-NOW-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.7
system_design:
  - ../../specs/ui/system-design/message-queue-send-now.md
---

# Task 01: Reconnect after a restart

## Summary

A restarted agent process can connect its stream even when an earlier startup on
the same execution succeeded. Send Now then delivers after an agent-started turn.

## In scope

- The stale-attempt rule in `deliveryStreamStartupSnapshot`.
- Lifecycle regressions for replacement and context reset.
- One browser journey that uses the queue row's Send Now during an agent-started
  turn.

## Out of scope

- Changes to cancellation, retirement, or the other readers of the startup record.
- The failure warning in Task 02.

## Acceptance

- With a retained successful attempt, the replacement prompt and a context reset
  both connect. Each regression fails first with
  `updates stream re-attach superseded by a newer startup`.
- An older attempt that is still running is still refused.
- In the browser, the queued message runs once and leaves the queue.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/delivery_bootstrap.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_startup_generation_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go",
    "apps/web/e2e/tests/chat/queue-after-background-followup.spec.ts"
  ],
  "scenarios": [
    {
      "id": "restart-connects",
      "ac": ["AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2", "AC-UI-MESSAGE-QUEUE-SEND-NOW-001.7"],
      "owner": "01-reconnect-after-restart",
      "setup": "An execution with a retained successful startup attempt, and one with an attempt still running.",
      "action": "Cancel an agent-started turn and prompt again. Separately, reset the context.",
      "expected": "Both restarts connect to the current generation. The unfinished older attempt is refused.",
      "check": "Lifecycle Go tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "send-now-journey",
      "ac": ["AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2", "AC-UI-MESSAGE-QUEUE-SEND-NOW-001.7"],
      "owner": "01-reconnect-after-restart",
      "setup": "A mock agent runs a self-started follow-up that stays open. One message is queued behind it.",
      "action": "Select Send Now on the queue row.",
      "expected": "The message runs once, its reply appears, and the queue is empty.",
      "check": "Managed Playwright, chromium",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest-risk journey is a second restart on one execution. A likely wrong fix
would also accept an unfinished older startup, so the refusal case is mandatory.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'CopilotAsync|Startup|Reattach|Bootstrap|Delivery|Restart|Rebind' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run 'SendNow' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/delivery_bootstrap.go apps/backend/internal/agent/runtime/lifecycle/delivery_startup_generation_test.go apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/chat/queue-after-background-followup.spec.ts)
```

Unset inherited `KANDEV_*` variables before the Go and browser tests.

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The mock agent can confirm the cancellation, which skips the restart. Check the
  backend log for `restarting agent process for context reset` before accepting the
  browser result. If it is absent, extend the mock scenario to ignore cancellation.

## Parallelism

`sequential`

## Inputs

- [Restart after an agent-started turn](../../specs/ui/system-design/message-queue-send-now.md#restart-after-an-agent-started-turn)
- `delivery_bootstrap.go`: `deliveryStreamStartupSnapshot`, the only production change.
- `streams.go`: `ConnectAllAndWait` and `dialUpdatesStream`, which compare generations.
- `manager_interaction_copilot_async_cancel_test.go`: `newCopilotAsyncCancelFixture`.
- `apps/backend/cmd/mock-agent`: the `/async-followup` scenario.

## Results

```json
[
  {
    "id": "restart-connects",
    "attempt": 1,
    "revision": "63a98f4ff5c2b2917b05db6d9b419f57bfc1775b+dirty",
    "digest": "fa8f4ae9006d315e04a50214758aeac1488ce19bb022ebbb13eb7f716bdae6db",
    "observed": "Before the fix, TestCopilotAsyncCancelReplacementResumesNativeSession with a retained successful startup attempt and TestContextResetReconnectsAfterRetainedSuccessfulStartup both failed with 'updates stream re-attach superseded by a newer startup'. After deliveryStreamStartupSnapshot returned the current generation for a retired successful attempt, both connected and passed; an unfinished older attempt was still refused as superseded. The lifecycle subset matching CopilotAsync|Startup|Reattach|Bootstrap|Delivery|Restart|Rebind passed.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-lifecycle.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-lifecycle-named.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-orchestrator-sendnow.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-lint-go-changed.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/pnpm-install.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-lifecycle.log": "13b4183c34858483c2c788ded861e6ca6fa829232c582c2d9934d40f8929195f",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-lifecycle-named.log": "1f6dd2106263132cc5a96766e3e787e9dba5c393395444ef32fcb947977928e9",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-orchestrator-sendnow.log": "3c1cdafec4b4bef37867087ba3e1a89b68058b68a133fb1e3867744e020d8c2e",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-task02-lint-go-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/pnpm-install.log": "9319a9c0ffed8a0b8450719934229764c4cff4c3358e2d41c69cf1adb07548cd"
    }
  },
  {
    "id": "send-now-journey",
    "attempt": 1,
    "revision": "63a98f4ff5c2b2917b05db6d9b419f57bfc1775b+dirty",
    "digest": "fa8f4ae9006d315e04a50214758aeac1488ce19bb022ebbb13eb7f716bdae6db",
    "observed": "Managed Playwright chromium passed both queue-after-background-followup tests. Selecting Send Now during the open agent-started follow-up logged 'restarting agent process for context reset', delivered the queued message once with its reply visible, and left the queue empty. The existing FIFO follow-up journey also remained green.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-e2e-chromium.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/pnpm-install.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/task01-e2e-chromium.log": "2ea42be0ba7869b9cf7cbd46892c720b68320704f383a0ad92d44f685cbe9abc",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/pnpm-install.log": "9319a9c0ffed8a0b8450719934229764c4cff4c3358e2d41c69cf1adb07548cd"
    }
  },
  {
    "id": "restart-connects",
    "attempt": 2,
    "revision": "920d669ef79df3afafaaeae41189ac2faa337b6b+dirty",
    "digest": "7918eccfe22726c1f6a94898fc903bc40a9a72c43e7beab1615d24930e71a668",
    "resolution": "QA changed the worker so that a session capacity refusal adds no warning, and updated the system design. The affected checks ran again on the changed code.",
    "observed": "The lifecycle tests matching CopilotAsync|Startup|Reattach|Bootstrap passed.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/lifecycle.log": "941bd19aadc01accb86f56c89623fe03e83d681de6a525c21d1a6ff823a4a371"
    }
  },
  {
    "id": "send-now-journey",
    "attempt": 2,
    "revision": "920d669ef79df3afafaaeae41189ac2faa337b6b+dirty",
    "digest": "7918eccfe22726c1f6a94898fc903bc40a9a72c43e7beab1615d24930e71a668",
    "resolution": "QA changed the worker so that a session capacity refusal adds no warning, and updated the system design. The affected checks ran again on the changed code.",
    "observed": "Both queue-after-background-followup tests passed on chromium.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/e2e-followup.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/qa/e2e-followup.log": "b8b1d5108935192eda6425d85ea3160f2e8877cf15bb531d9dfefffa1cc6195b"
    }
  },
  {
    "id": "restart-connects",
    "attempt": 3,
    "revision": "adde74068807b7768922e1aef751e2f01b53929a+dirty",
    "digest": "0b39c6d1da714553497e6bd145ab8704ffbba404d2ff9686404cf86c095e9ef7",
    "resolution": "Delivery fixes addressed review findings: atomic startup snapshot, FIFO ownership/guard coordination, alert semantics, and audited E2E fixture selection. Affected checks ran again on the changed code.",
    "observed": "The startup generation and stored attempt now change under one lifecycle lock, and a replacement attempt is paired with its generation. Retained successful startup still yields to the current generation, the replacement attempt is kept, and an unfinished older attempt is still refused as superseded. The lifecycle subset and orchestrator SendNow|ExternalUser|MessageTurnCapacity tests passed; changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lifecycle.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lifecycle-named.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/orchestrator.log",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lint-go.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lifecycle.log": "19f94f2e60c6be621172193481a3dfae846442268496f0161d5ede17eeb842f7",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lifecycle-named.log": "cc967e65cd335d1ed4e46fd819a1386c366b22e2ac26b988327492a7e748e6b0",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/orchestrator.log": "e1ca7a4a3d9db1afcad40f7537d2b43f1e44d4b91f29df2fefbf9f66cf07ca3c",
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/lint-go.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "send-now-journey",
    "attempt": 3,
    "revision": "adde74068807b7768922e1aef751e2f01b53929a+dirty",
    "digest": "0b39c6d1da714553497e6bd145ab8704ffbba404d2ff9686404cf86c095e9ef7",
    "resolution": "Delivery fixes addressed review findings: atomic startup snapshot, FIFO ownership/guard coordination, alert semantics, and audited E2E fixture selection. Affected checks ran again on the changed code.",
    "observed": "Managed Playwright chromium passed both queue-after-background-followup tests after the startup locking change. Send Now restarted the retired agent-started turn, delivered the queued message once with its reply visible, and left the queue empty.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/e2e-queue-after-background-followup.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0f13dc99-e20b_jp4d7d0j/.kandev-artifacts/runs/send-now-agent-started-restart/delivery/e2e-queue-after-background-followup.log": "a52305d3cd4001081051184e498a33fa4318e62b09c3ca26748983bce34335ac"
    }
  }
]
```
