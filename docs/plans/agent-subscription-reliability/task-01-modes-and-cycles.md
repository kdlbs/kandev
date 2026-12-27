---
id: "01-modes-and-cycles"
specification_version: 1
title: "Explicit observation and acyclic waits"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.10
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.9
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.10
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.9
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscription-lifecycle.md
---

# Task 01: Explicit observation and acyclic waits

## Summary

Ship mode selection from MCP through persistence, settlement and the panel.
Preserve old waits and reject blocking dependency cycles atomically.

## In scope

- Mode migration, omitted-mode upsert semantics, repository graph validation,
  current-state reevaluation, compact MCP contract and localized panel badges.
- Fresh SQLite and hosted PostgreSQL migration/concurrency evidence. Extend
  the PostgreSQL 18 subscription test selector and its non-skipped PASS checks
  in `.github/workflows/backend-tests.yml`; the current selector omits these tests.

## Out of scope

- Delivery retry worker and new target kinds.

## Acceptance

- Existing rows preserve meaning; observation alone no longer holds settlement.
- Concurrent requests cannot create a blocking cycle or partially update a row.
- Agents and users can identify the effective mode on desktop and phone.

## ASCII UI preview

UI-01 modes: [full preview](plan.md#ascii-ui-preview), AC-TASKS-AGENT-SUBSCRIPTIONS-005.10.

```text
Desktop / Subscriptions panel
Watching | Watched by | History
Worker A  [Observing]  settled             [Remove]
Worker B  [Waiting]    failed              [Remove]
  Retrying delivery - next retry 14:32

Phone / full-height task view, 375px
< Back       Subscriptions
Watching | Watched by | History
Worker B                    [Waiting]
failed
Delivery delayed - retrying
[Remove]                     (44px)
```

Keep the current panel entry, tabs and confirmation. Secondary text wraps;
no horizontal scroll. Pending without a recipient uses Pending instead of a
failure label. Recovery removes the retry line. Mode badges use localized
text; bell count still includes both modes. Empty/loading/error states retain
the existing layout.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/sysprompt/builtin_packages_test.go",
    "apps/backend/internal/mcp/server/builtin_packages_test.go",
    "apps/backend/internal/task/repository/repoerrors/errors.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_graph.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_modes_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/web/components/task/subscriptions/subscription-row.tsx",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_reconciliation_test.go",
    ".github/workflows/backend-tests.yml",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/mcp/server/agent_subscription_tools_test.go",
    "apps/backend/internal/mcp/server/builtin_registration.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_admission_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go",
    "apps/backend/internal/sysprompt/builtin_packages.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go",
    "apps/backend/internal/task/models/agent_subscription.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/pnpm-lock.yaml",
    "apps/web/components/task/subscriptions/subscriptions-panel-primitives.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel.tsx",
    "apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel.spec.ts",
    "apps/web/hooks/domains/task/use-task-subscriptions.test.tsx",
    "apps/web/hooks/domains/task/use-task-subscriptions.ts",
    "apps/web/lib/api/domains/agent-subscriptions-api.test.ts",
    "apps/web/lib/api/domains/agent-subscriptions-api.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.ts",
    "apps/web/lib/types/agent-subscription-events.ts",
    "apps/web/package.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "mode-migration",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.10",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.2"
      ],
      "owner": "01-modes-and-cycles",
      "setup": "A pre-mode database with active and terminal subscriptions, plus a fresh database.",
      "action": "Upgrade, read back, create observe and explicit wait, upsert with omitted and explicit modes, then clear the last blocker.",
      "expected": "Old rows remain wait; new rows default observe; omitted update retains mode; a mode downgrade produces at most one settled occurrence in its cycle.",
      "check": "Extend TestAgentSubscriptionSchemaFreshDB and add TestAgentSubscriptionModeMigration in agent_subscriptions_test.go; TestAgentSubscriptionModesSettlement in agent_subscriptions_eval_session_test.go.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "cycle-admission",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.10"
      ],
      "owner": "01-modes-and-cycles",
      "setup": "Session paths A->B->C, mixed task/session dependencies, an existing legacy cycle, and 19 active rows.",
      "action": "Race cycle-closing admissions and observe-to-wait updates; test own-task, failure-only edges, unrelated observations and transfer/resumption.",
      "expected": "No new blocking cycle or cap overflow; rejected update preserves old mode/events; observations and unrelated edges remain admissible.",
      "check": "Extend TestAgentSubscriptionAdmissionReciprocalSettledRaces into multi-edge/mixed graph cases and add TestAgentSubscriptionAdmissionWaitCycles in agent_subscriptions_test.go; assert independent stored rows.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "mode-mcp",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.6",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.10"
      ],
      "owner": "01-modes-and-cycles",
      "setup": "Session-bound MCP principal and long Unicode target labels.",
      "action": "Call subscribe/list with each mode, omission, invalid mode and rejected cycle.",
      "expected": "Effective mode is returned; errors are stable and bounded; ownership and schema/response/prompt budgets hold.",
      "check": "Extend TestSubscribeKandev cases in agent_subscriptions_test.go and tool definition budget coverage in MCP server/handler tests.",
      "surfaces": []
    },
    {
      "id": "mode-panel",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.10"
      ],
      "owner": "01-modes-and-cycles",
      "setup": "Panel API fixtures contain observe and wait rows in Watching and Watched by.",
      "action": "Open both tabs, remove a row, reconnect and reload at desktop and 375px phone.",
      "expected": "Localized modes remain visible with existing actions and all-active bell counts; no overflow and >=44px phone actions.",
      "check": "Extend subscriptions-panel.spec.ts and mobile-subscriptions-panel.spec.ts; capture and inspect mode rows in both tabs; API/slice/hook tests prove revision ordering.",
      "surfaces": [
        "desktop/modes",
        "phone/modes"
      ]
    }
  ]
}
```

## Verification

The highest risk is a three-party admission race bypassing a pairwise check.
Use barriers across real repository transactions and independently reread the
committed rows. Prove this early before downstream retry work. Lifecycle scope
includes resumption, duplicate evaluation, mode replacement and transfer;
transport retry ownership belongs to Task 02. API and MCP share admission.
Use existing cases first; new named tests cover distinct gaps only.

```bash
(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 ./internal/task/repository/sqlite ./internal/orchestrator ./internal/mcp/handlers ./internal/mcp/server ./internal/task/handlers -run 'TestAgentSubscription|TestSubscribeKandev|TestSubscription')
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web exec vitest run lib/api/domains/agent-subscriptions-api.test.ts lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts hooks/domains/task/use-task-subscriptions.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/subscriptions-panel.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-subscriptions-panel.spec.ts)
git diff --check
```

Hosted PostgreSQL evidence is owned by Task 02's final integrated completion
check. This order owns the migration, tests and CI selector implementation and
early SQLite proof; moving hosted execution does not waive it or move it past
the Implement gate.

## Files likely touched

The Scenarios inputs are the owned files. Add any new helper/migration file
to the manifest before recording results.

## Dependencies

None. Continue from PR 6188 and the three preserved working-tree review fixes;
this order does not wait for deferred change-request/plugin implementations.

## Risks

Old tests implicitly created blocking subscriptions without a mode. Convert
those fixtures to explicit wait only where the test intends a dependency.
Inspect membership mutation paths before relying on graph stability.

## Parallelism

`sequential`

## Inputs

The linked requirements, main design, MCP contract and lifecycle design.
Existing repository admission tests and panel primitives are the baseline.

## Results

The initial default-observe RED failed with `blocker=true`; after implementation the same regression passed. The first mobile build attempt stopped when inputs changed during hashing and the stable rerun passed. `go run ./cmd/sqlguard ./internal`, storeconformance race, i18n/typecheck, workflow contract and changed-file lint also passed.

```json
[
  {
    "id": "mode-migration",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Grouped backend race command passed: fresh default observe, legacy active and ended migration to wait, omitted-mode upsert, wait-to-observe release of session and task settlement and no replay in the same cycle. The first default-observe regression failed before implementation; subsequent migration and graph cases were added after production edits.",
    "digest": "45cfa72cb8423158ada58cf63a8e2b202981869a3f4a0eeaef62f97e832492ce",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-backend-race.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-backend-race.log": "9152fc01cad84f3a468b10f18ee29ded1d612dd88eb36b6e37d8399b08062ee6"
    }
  },
  {
    "id": "cycle-admission",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Grouped backend race command passed: three concurrent failure-wait edges admit two, simultaneous observe-to-wait updates admit one, mixed task/session cycle rejection preserves old mode/events, self-task waits and transfer fixtures. Existing-cycle downgrade and own-task observation were independently probed by the primary agent. PostgreSQL candidate reports remain a Task 02 gate.",
    "digest": "45cfa72cb8423158ada58cf63a8e2b202981869a3f4a0eeaef62f97e832492ce",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-backend-race.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-backend-race.log": "9152fc01cad84f3a468b10f18ee29ded1d612dd88eb36b6e37d8399b08062ee6"
    }
  },
  {
    "id": "mode-mcp",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Grouped backend race command passed mode upsert/list, invalid mode, ended-during-admission, cycle errors, Unicode budget, server schema and bounded prompt tests.",
    "digest": "45cfa72cb8423158ada58cf63a8e2b202981869a3f4a0eeaef62f97e832492ce",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-backend-race.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-backend-race.log": "9152fc01cad84f3a468b10f18ee29ded1d612dd88eb36b6e37d8399b08062ee6"
    }
  },
  {
    "id": "mode-panel",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Final managed desktop Chromium and mobile-chrome runs each passed 2/2; fixtures show both modes in both tabs and after reload, remove/history actions remain usable, and phone hit targets and overflow assertions pass. Inspected four captures: simplicity and visual hierarchy pass; labels and wrapped text are legible, with no clipping. Web unit tests passed 11/11. These fixtures demonstrate rendering, while persistence is covered by repository and MCP tests.",
    "digest": "45cfa72cb8423158ada58cf63a8e2b202981869a3f4a0eeaef62f97e832492ce",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/desktop-e2e-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/mobile-e2e-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/desktop-watched-by-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/phone-watched-by-modes.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/desktop-e2e-final.log": "216cdccaa8b1ff242423a22e36125a2ce36aa97afece49a3c86a5e29f160d03c",
      "apps/web/.pr-assets/agent-subscription-reliability/mobile-e2e-final.log": "9b43358e81533e0594587b1f830b40e635422bfbc9d3c1625dc18e5b6c060518",
      "apps/web/.pr-assets/agent-subscription-reliability/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/desktop-watched-by-modes.png": "41b23cef303ccd50b00d52e08039ae340c4664142891f96b38db4176580fccf6",
      "apps/web/.pr-assets/agent-subscription-reliability/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/phone-watched-by-modes.png": "faa0522dce2230d243c77918db8ab93534c79829a7dc6e72e868588fb9c9c046"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both modes are visible in their existing tabs and removal remains accessible.",
        "visual_verdict": "pass",
        "visual": "Both badges fit beside the labels; the second tab capture also shows clear spacing."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both modes and touch-sized remove actions remain visible in the existing panel.",
        "visual_verdict": "pass",
        "visual": "Labels and wrapped context remain legible without clipping in both tab captures."
      }
    }
  }
  ,
  {
    "id": "mode-migration",
    "attempt": 2,
    "resolution": "Reran the case on the final working-tree inputs after shared edits invalidated attempt 1; it passes with the current digest.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Fresh final seven-package race batch passed the migration/default, old-row backfill, omitted-mode upsert and wait-to-observe settlement cases on the current working-tree snapshot.",
    "digest": "264b147cc39104bf6a91b166a9dcc3ec048dd168bf442bf5eae4d41c997a4f4a",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "cycle-admission",
    "attempt": 2,
    "resolution": "Reran the case on the final working-tree inputs after shared edits invalidated attempt 1; it passes with the current digest.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Fresh final seven-package race batch passed concurrent wait-cycle admission, mixed task/session graph, existing-cycle downgrade, and transactional mode/event preservation cases.",
    "digest": "264b147cc39104bf6a91b166a9dcc3ec048dd168bf442bf5eae4d41c997a4f4a",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "mode-mcp",
    "attempt": 2,
    "resolution": "Reran the case on the final working-tree inputs after shared edits invalidated attempt 1; it passes with the current digest.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Fresh seven-package race batch and MCP fixture retest passed mode upsert/list, omitted arguments, invalid mode/cycle responses, ownership and bounded-output coverage.",
    "digest": "264b147cc39104bf6a91b166a9dcc3ec048dd168bf442bf5eae4d41c997a4f4a",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log": "fd2715214b6ba2dfa653e225f0863565dc00c7b050a36458a01c5b28a46ebc20"
    }
  },
  {
    "id": "mode-panel",
    "attempt": 2,
    "resolution": "Reran desktop and phone mode coverage and inspected final captures after shared edits invalidated attempt 1; the current digest passes.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Final managed Chromium and mobile-chrome runs passed 3/3 each; the final polish reruns passed 2/2 each. Both modes render in Watching and Watched by and survive reload; 11 focused web tests passed. I inspected both desktop and both phone tab captures: the modes and remove action remain clear, and phone wrapping has no clipping or horizontal overflow.",
    "digest": "264b147cc39104bf6a91b166a9dcc3ec048dd168bf442bf5eae4d41c997a4f4a",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop.log": "06000053533376b0dbd77bc906b7e84810f6385c45ccbf10c5185ae27e731acc",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone.log": "595ec959b3b4754e483ff7938b6fa3e9d15407647b1689d8be9334a58ffdb7c0",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log": "8e01c5e02e15271935feb0e8fa1e4a43ba6e0fceddade294c519334e3665838a",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log": "647f7c32f8eb4b8c63bd62504540776ab36b1df858c9084dfcd49c44851c8346",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png": "617e8b4cef1e4ed263666d8dfdf529d2d29dc79d5a7863793cb893ae975f25e5",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png": "e07150eafd8fd7c76a366883c5c9ac6683f134757cb723beaae165a274f1a885"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing tabs and removal remain the only navigation/actions; mode labels are visible in each row.",
        "visual_verdict": "pass",
        "visual": "Badges align with the session labels and preserve the existing card hierarchy."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both mode labels and the visible Remove action remain reachable in the existing full-height view.",
        "visual_verdict": "pass",
        "visual": "Long context wraps under the row without clipping or competing with the mode badge."
      }
    }
  },
  {
    "id": "mode-migration",
    "attempt": 3,
    "resolution": "Refreshed local evidence for the current package identity after the terminal-notice cleanup race regression was added.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch passed fresh/default observe behavior, legacy wait migration, omitted-mode upsert and wait-to-observe settlement on the current working tree.",
    "digest": "817dab194cdd7f16a3beb336642e30243e5ad3ca3dcfc7c10accf88e4066f810",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "cycle-admission",
    "attempt": 3,
    "resolution": "Refreshed local evidence for the current package identity after the terminal-notice cleanup race regression was added.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch passed concurrent wait-cycle admission, mixed task/session graph rejection, existing-cycle handling and transactional mode/event preservation.",
    "digest": "817dab194cdd7f16a3beb336642e30243e5ad3ca3dcfc7c10accf88e4066f810",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "mode-mcp",
    "attempt": 3,
    "resolution": "Refreshed local evidence for the current package identity after the terminal-notice cleanup race regression was added.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch and MCP fixture retest passed mode upsert/list, omitted arguments, invalid mode/cycle responses, ownership and bounded-output coverage.",
    "digest": "817dab194cdd7f16a3beb336642e30243e5ad3ca3dcfc7c10accf88e4066f810",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log": "fd2715214b6ba2dfa653e225f0863565dc00c7b050a36458a01c5b28a46ebc20"
    }
  },
  {
    "id": "mode-panel",
    "attempt": 3,
    "resolution": "Reused the final desktop and phone mode journeys and inspected the current captures; the latest change is confined to backend terminal-notice cleanup.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Managed desktop Chromium and mobile-chrome mode journeys passed; panel polish reruns passed 2/2 each. Focused web tests passed 11/11. I inspected the desktop and phone captures: mode labels and Remove stay clear, with no phone clipping or horizontal overflow.",
    "digest": "817dab194cdd7f16a3beb336642e30243e5ad3ca3dcfc7c10accf88e4066f810",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-desktop.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-mobile.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-desktop.log": "ad1151ed6a0d95db91f779a6abd91fc8c259ab9daef732142c3b3983c3955c77",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-mobile.log": "e32cf04850f33b18cea94ed4dfa04dca783314e68e7e27c32968915104cd0bf2",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log": "8e01c5e02e15271935feb0e8fa1e4a43ba6e0fceddade294c519334e3665838a",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log": "647f7c32f8eb4b8c63bd62504540776ab36b1df858c9084dfcd49c44851c8346",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png": "617e8b4cef1e4ed263666d8dfdf529d2d29dc79d5a7863793cb893ae975f25e5",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png": "e07150eafd8fd7c76a366883c5c9ac6683f134757cb723beaae165a274f1a885"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Modes stay beside targets within existing tabs; no new interaction path is added.",
        "visual_verdict": "pass",
        "visual": "Badges remain legible and subordinate to the session labels."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-height panel keeps both modes and the Remove action reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped labels remain legible without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "mode-migration",
    "attempt": 4,
    "resolution": "Rebound unchanged passing implementation evidence to the clarified lifecycle design; only documentation changed after the recorded race suite.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The seven-package race batch still covers observe defaults, legacy wait migration, omitted-mode upsert and wait-to-observe settlement. The lifecycle design now explicitly states that observation-only cycles can generate recurring wakes.",
    "digest": "da8070813be79ee4cd96152a51dcd0ab4d2fcde09e424a84a5488f06fa3b5151",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "cycle-admission",
    "attempt": 4,
    "resolution": "Rebound unchanged passing implementation evidence to the clarified lifecycle design; only documentation changed after the recorded race suite.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final race batch and isolated graph probes still verify that only wait rows add cycle edges and that atomic mixed task/session wait admission rejects cycle-closing updates.",
    "digest": "da8070813be79ee4cd96152a51dcd0ab4d2fcde09e424a84a5488f06fa3b5151",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "mode-mcp",
    "attempt": 4,
    "resolution": "Rebound unchanged passing implementation evidence to the clarified lifecycle design; only documentation changed after the recorded race suite.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch and fixture retest still pass mode upsert/list, omitted arguments, invalid mode/cycle responses, ownership and bounded-output coverage.",
    "digest": "da8070813be79ee4cd96152a51dcd0ab4d2fcde09e424a84a5488f06fa3b5151",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log": "fd2715214b6ba2dfa653e225f0863565dc00c7b050a36458a01c5b28a46ebc20"
    }
  },
  {
    "id": "mode-panel",
    "attempt": 4,
    "resolution": "Reran integrated desktop and phone journeys after the approved observation-cycle caveat was added to the lifecycle design; panel and frontend inputs remain unchanged.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The fresh desktop and mobile journeys each passed 3/3. Existing panel-polish runs passed 2/2 on both viewports, and the current four mode captures remain legible and contained without phone clipping.",
    "digest": "da8070813be79ee4cd96152a51dcd0ab4d2fcde09e424a84a5488f06fa3b5151",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log": "9a521f7eeb1039cef3cb72b247413b67bcb221ee45bcc9dd129c735fd567f24d",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log": "87691f794004e95dbd65d180159b601e0586e172b434dbbc089f825128bccb02",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log": "8e01c5e02e15271935feb0e8fa1e4a43ba6e0fceddade294c519334e3665838a",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log": "647f7c32f8eb4b8c63bd62504540776ab36b1df858c9084dfcd49c44851c8346",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png": "617e8b4cef1e4ed263666d8dfdf529d2d29dc79d5a7863793cb893ae975f25e5",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png": "e07150eafd8fd7c76a366883c5c9ac6683f134757cb723beaae165a274f1a885"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Modes stay beside targets within existing tabs; no new interaction path is added.",
        "visual_verdict": "pass",
        "visual": "Badges remain legible and subordinate to the session labels."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-height panel keeps both modes and the Remove action reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped labels remain legible without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "mode-migration",
    "attempt": 5,
    "resolution": "Reran the PostgreSQL mode migration and admission tests after fixing their missing workspace setup and stale prepared-plan reuse.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "TestAgentSubscriptionStorePostgres and TestAgentSubscriptionAdmissionPostgres both passed on local Docker PostgreSQL 16.16 and 18.7. The store test covered legacy wait migration, readback and upsert; the migration helper now reconnects after changing the schema shape.",
    "digest": "3d4e15cb238ad8c636794d65bbe324f0540b5b1d93662b78ad64815effb0b5df",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.zu6KABQR.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.ApEK7eif.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.zu6KABQR.log": "05b651f63830906b916ee98d0bc7d60ad24c53299b7a50cfa4d5f663fdaf387c",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.ApEK7eif.log": "6fd0626e98b29efbdebb38c4fb41fcea4d84fea375564b3d83a20097b28979f3",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911"
    }
  },
  {
    "id": "cycle-admission",
    "attempt": 5,
    "resolution": "Reran the PostgreSQL graph-admission scenarios against both local database versions after correcting the test fixture.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Both PostgreSQL tests passed on Docker PostgreSQL 16.16 and 18.7. TestAgentSubscriptionAdmissionPostgres exercised concurrent wait-cycle admission, mixed task/session graph rejection, rollback and the three-way race; the existing SQLite race batch also remains passing.",
    "digest": "3d4e15cb238ad8c636794d65bbe324f0540b5b1d93662b78ad64815effb0b5df",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.zu6KABQR.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.ApEK7eif.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.zu6KABQR.log": "05b651f63830906b916ee98d0bc7d60ad24c53299b7a50cfa4d5f663fdaf387c",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.ApEK7eif.log": "6fd0626e98b29efbdebb38c4fb41fcea4d84fea375564b3d83a20097b28979f3",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8"
    }
  },
  {
    "id": "mode-mcp",
    "attempt": 5,
    "resolution": "Rebound unchanged MCP implementation evidence to the current work-order digest after PostgreSQL test-fixture changes.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch and MCP fixture retest still pass mode upsert/list, omitted arguments, invalid mode/cycle responses, ownership and bounded-output coverage.",
    "digest": "3d4e15cb238ad8c636794d65bbe324f0540b5b1d93662b78ad64815effb0b5df",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-mcp-final.log": "fd2715214b6ba2dfa653e225f0863565dc00c7b050a36458a01c5b28a46ebc20"
    }
  },
  {
    "id": "mode-panel",
    "attempt": 5,
    "resolution": "Rebound the unchanged desktop and phone journeys and captures to the current work-order digest; only PostgreSQL test setup changed.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The desktop and mobile journeys each passed 3/3 after the lifecycle clarification. Panel polish passed 2/2 on both viewports. The four mode captures remain legible and contained without phone clipping.",
    "digest": "3d4e15cb238ad8c636794d65bbe324f0540b5b1d93662b78ad64815effb0b5df",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log": "9a521f7eeb1039cef3cb72b247413b67bcb221ee45bcc9dd129c735fd567f24d",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log": "87691f794004e95dbd65d180159b601e0586e172b434dbbc089f825128bccb02",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log": "8e01c5e02e15271935feb0e8fa1e4a43ba6e0fceddade294c519334e3665838a",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log": "647f7c32f8eb4b8c63bd62504540776ab36b1df858c9084dfcd49c44851c8346",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png": "617e8b4cef1e4ed263666d8dfdf529d2d29dc79d5a7863793cb893ae975f25e5",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png": "e07150eafd8fd7c76a366883c5c9ac6683f134757cb723beaae165a274f1a885"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Modes stay beside targets within existing tabs; no new interaction path is added.",
        "visual_verdict": "pass",
        "visual": "Badges remain legible and subordinate to the session labels."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-height panel keeps both modes and the Remove action reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped labels remain legible without clipping or horizontal overflow."
      }
    }
  },
  {
    "id": "mode-migration",
    "attempt": 6,
    "resolution": "Reran migration proof after correcting PostgreSQL fixture setup and resetting cached schema descriptors, then refreshed local evidence to the current source identity.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The current five-package race batch passed. TestAgentSubscriptionStorePostgres also passed on local Docker PostgreSQL 16.16 and 18.7, including legacy wait migration, readback and upsert. Changed-file lint, gofmt and diff checks passed. Local Docker results do not replace Task 02's hosted gate.",
    "digest": "dec676588af12014251660ab109bdf7586eff764ba0dcd03490baa2d3d7d577d",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.QiYFZNDI.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.GF89zoLq.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.QiYFZNDI.log": "7e9255b2d9af19fad23e18133ca70d7dede29c192ddfb52e50dc2bd32bc828f2",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.GF89zoLq.log": "4e2e35a52c7888c55ece1926c418d333d1dfe44e255bfad6a53e57b5d11cfbdf",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log": "56db086b966822ba7a0e16ed222923540934dbffc74eb67f73b107a4c972f60e",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "cycle-admission",
    "attempt": 6,
    "resolution": "Reran the focused admission suite against the current source identity and both available local PostgreSQL versions.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The five-package race batch passed concurrent wait-cycle admission, mixed task/session graph rejection and preservation of old mode/events. TestAgentSubscriptionAdmissionPostgres passed on local Docker PostgreSQL 16.16 and 18.7. Changed-file lint, gofmt and diff checks passed; hosted candidate reports remain a separate Task 02 gate.",
    "digest": "dec676588af12014251660ab109bdf7586eff764ba0dcd03490baa2d3d7d577d",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.QiYFZNDI.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.GF89zoLq.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.QiYFZNDI.log": "7e9255b2d9af19fad23e18133ca70d7dede29c192ddfb52e50dc2bd32bc828f2",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.GF89zoLq.log": "4e2e35a52c7888c55ece1926c418d333d1dfe44e255bfad6a53e57b5d11cfbdf",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log": "56db086b966822ba7a0e16ed222923540934dbffc74eb67f73b107a4c972f60e",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "mode-mcp",
    "attempt": 6,
    "resolution": "Refreshed local MCP evidence after the repository cleanup helper was relocated to its retry-specific file.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The current race batch passed mode upsert/list, omitted arguments, invalid mode/cycle responses, ownership and bounded-output coverage. Changed-file lint and format checks passed.",
    "digest": "dec676588af12014251660ab109bdf7586eff764ba0dcd03490baa2d3d7d577d",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log": "56db086b966822ba7a0e16ed222923540934dbffc74eb67f73b107a4c972f60e",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "mode-panel",
    "attempt": 6,
    "resolution": "Rebound unchanged desktop and phone mode journeys to the current source digest; subsequent edits only changed backend test fixtures and relocated the identical repository method.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The desktop and mobile journeys each passed 3/3 after the lifecycle clarification. The existing focused web tests passed 11/11. Frontend inputs and rendered captures are unchanged; the modes, remove action and phone wrapping remain legible and unclipped.",
    "digest": "dec676588af12014251660ab109bdf7586eff764ba0dcd03490baa2d3d7d577d",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log": "9a521f7eeb1039cef3cb72b247413b67bcb221ee45bcc9dd129c735fd567f24d",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log": "87691f794004e95dbd65d180159b601e0586e172b434dbbc089f825128bccb02",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watched-by-modes.png": "617e8b4cef1e4ed263666d8dfdf529d2d29dc79d5a7863793cb893ae975f25e5",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watched-by-modes.png": "e07150eafd8fd7c76a366883c5c9ac6683f134757cb723beaae165a274f1a885"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Modes stay beside targets within the existing tabs, without adding a separate interaction path.",
        "visual_verdict": "pass",
        "visual": "Badges remain legible and subordinate to the session labels."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-height panel keeps both modes and the Remove action reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped labels remain legible without clipping or horizontal overflow."
      }
    }
  }
]
```
