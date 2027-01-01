---
id: "02-recoverable-notifications"
specification_version: 1
title: "Recoverable coalesced notifications"
status: in_progress
wave: 2
depends_on: ["01-modes-and-cycles"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.10
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.9
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.10
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.9
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscription-lifecycle.md
---

# Task 02: Recoverable coalesced notifications

## Summary

Make retained notifications recover automatically after transient failures and
show delivery progress. Document coalescing and verify the full mode-to-wake
journey once on the integrated candidate.

## In scope

- Durable retry metadata, bounded service-owned loop, cancellation and ownership
  fences, both queue consumers, restart and storage-outage rediscovery.
- Coalescing/replay guarantees, compact wake guidance and public documentation.
- Localized retry projection and the integrated desktop/phone journey.

## Out of scope

- Every-event ledger, new scheduler service, change-request or plugin sources.

## Acceptance

- A transient failure recovers with no unrelated event or restart.
- Cancelled or superseded work never returns through a retry callback.
- Users see mode and delivery state; recipients are told to reread target state.

## ASCII UI preview

UI-02 retries: [full preview](plan.md#ascii-ui-preview), AC-TASKS-AGENT-SUBSCRIPTIONS-005.10.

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
    ".github/workflows/backend-tests.yml",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/mcp/server/agent_subscription_tools_test.go",
    "apps/backend/internal/mcp/server/builtin_packages_test.go",
    "apps/backend/internal/mcp/server/builtin_registration.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_admission_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_events.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_events_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_failure_paths_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_retry.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_retry_test.go",
    "apps/backend/internal/orchestrator/dynamic_queued_transcript.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_github_pr_automation.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/subscription_recovery.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/orchestrator/queued_turn_start_profile_switch.go",
    "apps/backend/internal/orchestrator/queued_undispatched_delivery.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/sysprompt/builtin_packages.go",
    "apps/backend/internal/sysprompt/builtin_packages_test.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go",
    "apps/backend/internal/task/models/agent_subscription.go",
    "apps/backend/internal/task/repository/repoerrors/errors.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_graph.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_modes_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_queue.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_reconciliation_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_retry.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_agent_subscriptions_test.go",
    "apps/pnpm-lock.yaml",
    "apps/web/components/task/subscriptions/subscription-row.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel-primitives.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions.spec.ts",
    "apps/web/e2e/tests/chat/mobile-agent-subscriptions.spec.ts",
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
    "apps/web/src/locales/zh-tw/task.json",
    "docs/agent-observability.md",
    "docs/public/agent-communication.md",
    "docs/public/automation-and-mcp.md"
  ],
  "scenarios": [
    {
      "id": "automatic-retry",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.8"
      ],
      "owner": "02-recoverable-notifications",
      "setup": "Inject a transient repository/guard failure for structured and passthrough queues with a fake clock; separately remove all eligible recipients.",
      "action": "Advance 5/10/20/40/60 second deadlines without publishing target events; recover storage and restart a fresh service on the same store.",
      "expected": "Eligible retained work reaches a consumer automatically; no-recipient stays Pending; backoff is bounded and work survives restart.",
      "check": "Add TestAgentSubscriptionRetryRecovery in agent_subscriptions_retry_test.go; assert consumed queue payload and persisted state, not just retry count.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "retry-fences",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.8"
      ],
      "owner": "02-recoverable-notifications",
      "setup": "A reserved occurrence blocked by a transient error or left orphaned after recipient replacement, on both transports.",
      "action": "Remove/unsubscribe/archive/delete/transfer or supersede before retry; discard a reservation after session-incarnation replacement; restart with a retained reservation; separately terminal-end target; Stop/Start while timer is due; scan >100 rows.",
      "expected": "Removed/stale work never dispatches, a vanished queue row reopens only its current occurrence, target terminal notice remains deliverable, Stop joins old generation, and later pages progress without duplicate ownership.",
      "check": "Add TestAgentSubscriptionRetryFences, TestAgentSubscriptionRetryLifecycle and TestAgentSubscriptionRetryRecoversAfterRecipientReplacement in agent_subscriptions_retry_test.go; extend existing delivery guard table cases.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "coalescing-contract",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.6",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.9"
      ],
      "owner": "02-recoverable-notifications",
      "setup": "Multiple pending and reserved occurrences of one event, >128 retained-key candidates, and fresh-service restart.",
      "action": "Replace an older wake, repeat retained keys, evict an older key, and recover after an offline transient condition has disappeared.",
      "expected": "Latest retained hint delivers with state-read guidance; retained keys deduplicate, evicted keys may replay, and no fabricated transition ledger is produced.",
      "check": "Extend TestAgentSubscriptionOccurrenceRetainsNewestSeenKeys, delivery/reconcile tests, and MCP Unicode/budget tests; review public docs against behavior.",
      "surfaces": []
    },
    {
      "id": "integrated-subscription-recovery",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.10",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.6",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.10"
      ],
      "owner": "02-recoverable-notifications",
      "setup": "Real managed backend with mock agent, observe and wait coordinators, plus deterministic retry panel fixtures.",
      "action": "Subscribe through MCP, finish workers, receive and read back durable wakes, clear waits, remove a pending row, reconnect and reload. Inject retry then delayed state in presentation fixtures and recover it.",
      "expected": "Backend journey persists correct mode/settlement/wakes and removal; panel distinguishes mode, Pending, Retrying and Delivery delayed, clears on recovery and remains usable on phone.",
      "check": "Extend agent-subscriptions-helpers.ts and desktop/phone journey specs for real backend state; panel helper/specs own injected retry states. Capture each surface and perform usability/visual inspection. Backend retry tests separately prove injected failures; UI fixtures are not transport evidence.",
      "surfaces": [
        "desktop/modes",
        "phone/modes",
        "desktop/retrying",
        "phone/retrying",
        "desktop/delayed",
        "phone/delayed",
        "desktop/recovered",
        "phone/recovered"
      ],
      "cadence": "integrated",
      "verification_kind": "simulated"
    },
    {
      "id": "postgres-modes",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.10"
      ],
      "owner": "02-recoverable-notifications",
      "setup": "Hosted PostgreSQL 16/18 CI database with pre-mode fixtures and concurrent connections.",
      "action": "Run migration and graph cases through the real repository transaction.",
      "expected": "Migration preserves waits; simultaneous cycle-closing updates cannot both commit; rejected upsert rolls back.",
      "check": "Extend TestAgentSubscriptionAdmissionPostgres and TestAgentSubscriptionStorePostgres in agent_subscriptions_test.go; retain test-level non-skipped reports at the candidate revision.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "integrated",
      "verification_kind": "hosted",
      "prerequisites": [
        "Hosted PostgreSQL 16/18 CI and candidate test reports"
      ]
    }
  ]
}
```

## Verification

Highest risk: a retry callback dispatches work after user removal. Pause at
reservation, persist removal, advance the fake clock and assert no consumer
invocation for both transports. Also prove a valid terminal notice still
arrives. The early scenarios cover pause/resume, fresh-service restart,
duplicate/stale delivery, ownership change, concurrent supersession and
entry-path parity. No lifecycle checklist item is excluded. Use a progressing
scan with more than 100 rows to expose starvation. Retain initial failures and
subsequent proof instead of replacing earlier results.

```bash
(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/handlers ./internal/task/handlers -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestSubscription')
(cd apps && pnpm --filter @kandev/web exec vitest run lib/api/domains/agent-subscriptions-api.test.ts lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts hooks/domains/task/use-task-subscriptions.test.tsx)
(cd apps && pnpm --filter @kandev/web typecheck && pnpm --filter @kandev/web lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/agent-subscriptions.spec.ts tests/chat/subscriptions-panel.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-agent-subscriptions.spec.ts tests/chat/mobile-subscriptions-panel.spec.ts)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

This order owns the final hosted PostgreSQL migration/admission check against
the integrated candidate. Task 01 owns the code and early SQLite proof. Routine broad lint/suites remain with confirmed CI;
focused changed-file checks and all altered test files remain local. The
managed mock-agent and fixture UI cases are simulated evidence, not physical
phone or hosted transport proof. Inspect captures for every surface before
recording a pass. Group each project's specs into one run on stable inputs.

Hosted check, executed by the existing PostgreSQL CI environment (not a local
container), must not skip for a missing DSN:

```bash
(cd apps/backend && test -n "$KANDEV_TEST_POSTGRES_DSN" && go test -trimpath -tags fts5 -race -count=1 -p=2 ./internal/task/repository/sqlite -run 'TestAgentSubscription(AdmissionPostgres|StorePostgres)')
```

The repository job `.github/workflows/backend-tests.yml` runs the PostgreSQL
16 cohorts. Its PostgreSQL 18 path currently omits subscription-specific tests;
add the two existing test names to that selector and PASS assertion list, and
ensure each exercises mode migration plus graph races. Confirm uploaded reports
on the candidate before accepting evidence; service presence is insufficient.
No later-gate waiver is assumed. Missing hosted evidence leaves Implement open.

## Files likely touched

The Scenarios inputs include the union of Task 01 plus delivery, recovery,
queue consumers, E2E fixtures and public documentation. Future retry source
and test paths are intentional. Add any further touched dependency before proof.

## Dependencies

Task 01 supplies effective modes, the settlement predicate and early local
migration/concurrency proof. Hosted PostgreSQL evidence is required at this
order's final Implement gate, allowing local retry implementation while it is
unavailable. No external verification obligation is waived or moved to Review.

## Risks

A complete storage outage cannot persist retry metadata; the scan must recover
queued work as well as pending JSON. A transport acceptance ambiguity must
remain with existing durable queue recovery, never a new blind resend path.

## Parallelism

`sequential`

## Inputs

Linked lifecycle design, existing delivery/reconciliation tests, service-owned
recovery worker patterns and the current subscription E2E helpers. Apply the
docs-maintainer skill while updating public docs during implementation.

## Resume

```json
{
  "code_complete": true,
  "progress": "Observe/wait modes, cycle checks, persisted bounded retry, coalesced wake guidance, localized retry states and public docs are implemented in the working tree. Observation-only cycles remain admitted and may produce recurring settled wakes; this accepted consequence is now explicit in the lifecycle design. After the PostgreSQL fixture corrections and repository helper relocation, the current five-package race batch passed, including explicit manual terminal-removal and same-occurrence re-arm regressions. Local Docker PostgreSQL reruns passed TestAgentSubscriptionAdmissionPostgres and TestAgentSubscriptionStorePostgres on 16.16 and 18.7; these do not satisfy the hosted candidate gate. Focused changed-file Go lint reported 0 issues, and gofmt and diff checks were clean. Independent SQLite probes passed for legacy cycles, terminal observations, stale retry writes and pagination beyond 100 rows. Both integrated browser runs passed 3/3, and both panel runs passed 2/2 after final visual polish. Web static checks, 11 focused tests and workflow contract 34/34 passed. All eight final desktop/phone mode, retrying, delayed and recovered captures were inspected.",
  "files": "See the Scenarios inputs, git status and diffs. The checked-out branch is feature/research-mcp-subscri-bd1 over PR 6188 head 6526f006f73a1c28944e64468f4496e182999eac. Earlier review fixes and unrelated untracked .cursor files must be preserved.",
  "evidence": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/ retains the previous seven-package race log, current five-package race log kandev-run.backend-test.Hmug4g1e.log, focused lint log local-lint-verify/kandev-run.backend-lint.TGlt86w3.log, isolated review probes, desktop/phone E2E logs, docs validation and inspected PNGs. Local Docker PostgreSQL 16.16 and 18.7 test logs: kandev-run.backend-test.QiYFZNDI.log and kandev-run.backend-test.GF89zoLq.log. The workflow contract suite passed 34/34.",
  "remaining": "Hosted PostgreSQL 16 and 18 must produce candidate-specific, non-skipped reports for the mode migration and admission/store tests. This gate remains open; the published PR checks are for the older clean HEAD and do not establish the dirty working-tree candidate. No commit, push or review publication was performed.",
  "next": "Keep Task 02 in progress. Run the hosted PostgreSQL migration and graph cases on the eventual published candidate, confirm uploaded test-level reports for both supported versions, then refresh the package identity and complete the Implement and independent Review gates."
}
```

## Results

```json
[
  {
    "id": "automatic-retry",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch passed bounded retry progression, queued-entry rediscovery after a storage outage, due-time admission, and fresh-service restart recovery without a target event.",
    "digest": "ac133f430073f400a3238252a45539e7a57386aa676b81ee2df57c827ed593b7",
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
    "id": "retry-fences",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final race batch and isolated probes passed structured/passthrough removal and supersession fencing, valid terminal notices, transfer cleanup, stale retry write rejection, Stop/Start generation ownership, and recovery pagination beyond 100 rows.",
    "digest": "ac133f430073f400a3238252a45539e7a57386aa676b81ee2df57c827ed593b7",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "coalescing-contract",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Race tests passed newest-occurrence replacement, bounded retained-key deduplication and recovery behavior. Wake text and public guidance instruct consumers to reread current target state and state that notifications may coalesce. Documentation and specification validators passed.",
    "digest": "ac133f430073f400a3238252a45539e7a57386aa676b81ee2df57c827ed593b7",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-doc-validation.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-doc-validation.txt": "60077fc89f90f2e169fdbb57c63be5465c859518539ad3fbe19eec021c7536f7"
    }
  },
  {
    "id": "integrated-subscription-recovery",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Managed desktop Chromium and mobile-chrome integrated runs passed 3/3 each; panel polish reruns passed 2/2 each. Focused web tests passed 11/11, static checks passed, and the workflow contract suite passed 34/34. I inspected all eight current mode/retrying/delayed/recovered captures: both layouts keep mode and delivery state legible, removal reachable, and phone content contained without clipping.",
    "digest": "ac133f430073f400a3238252a45539e7a57386aa676b81ee2df57c827ed593b7",
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop.log": "06000053533376b0dbd77bc906b7e84810f6385c45ccbf10c5185ae27e731acc",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone.log": "595ec959b3b4754e483ff7938b6fa3e9d15407647b1689d8be9334a58ffdb7c0",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log": "8e01c5e02e15271935feb0e8fa1e4a43ba6e0fceddade294c519334e3665838a",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log": "647f7c32f8eb4b8c63bd62504540776ab36b1df858c9084dfcd49c44851c8346",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log": "f28cf958be8d9e746056ac2decd868e9b53761eca8691c083c00d9a27c09d262",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log": "b3768a061b5681bcd48f52e2b2e3d9856a3efbd1cd521188e112e527a75630a4",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png": "c0fe48f3024255c7decc7b74f7fba375c94d1c1e03930f88fea1c1937b8d8187",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png": "2f5ade9667ec995c65143a31cb4cb69808910532d179f1fa2963659c873d2ea1",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png": "8a25d443f00b0a71f804f15a710ba9fcc4d857ef358c69d5b693bf04a1d9a925",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png": "81f96efb3a6aea2a1655df5644b8c96fde96899db7d335d287256b83c06d018b",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png": "725bc13a2b6fc35f1d4d6c4272412ffd5d0314099f6aa2340bc67bed85dbeb06",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png": "01534b64691c2583b83e4994ea5a4ecdb396b3c6255a9755d2d3112e12789bd6"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Modes stay alongside the target labels in the existing row; no extra flow is added.",
        "visual_verdict": "pass",
        "visual": "The badges are legible and subordinate to the task/session name."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-height panel keeps the same tabs and visible Remove action.",
        "visual_verdict": "pass",
        "visual": "Badges and wrapped content have clear spacing with no clipping."
      },
      "desktop/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry state and next retry time sit directly under the affected subscription.",
        "visual_verdict": "pass",
        "visual": "The orange status is distinct without competing with the mode badge."
      },
      "phone/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry timing is visible within the card and Remove remains reachable.",
        "visual_verdict": "pass",
        "visual": "The next retry text wraps naturally and the view has no horizontal clipping."
      },
      "desktop/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delayed delivery is explicit and remains attached to its row.",
        "visual_verdict": "pass",
        "visual": "The status hierarchy remains clear beside the readable retry time."
      },
      "phone/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delayed state and removal action are visible without opening another surface.",
        "visual_verdict": "pass",
        "visual": "Long labels stay within the card and the secondary status remains legible."
      },
      "desktop/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The retry status clears after recovery without a user action.",
        "visual_verdict": "pass",
        "visual": "The row compacts cleanly and retains its mode and event context."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery removes the status line while preserving the same reachable controls.",
        "visual_verdict": "pass",
        "visual": "The resulting card remains contained with no visual gap or clipping."
      }
    }
  },
  {
    "id": "automatic-retry",
    "attempt": 2,
    "resolution": "Rechecked the stale local receipt against the final working-tree inputs.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The fresh seven-package race batch passed bounded retry progression, queued-entry rediscovery after a storage outage, due-time admission, and fresh-service restart recovery without a target event. Changed-file Go lint reported 0 issues.",
    "digest": "b6e19715521f65aeb225c618a67f2121d9b3d942a6dd9081cac0af2a494f1d62",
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
    "id": "retry-fences",
    "attempt": 2,
    "resolution": "Rechecked retry ownership and cancellation on the final working-tree inputs.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The race suite and independent SQLite probes passed structured/passthrough removal and supersession fencing, valid terminal notices, transfer cleanup, stale retry-write rejection, Stop/Start generation ownership, and recovery pagination beyond 100 rows.",
    "digest": "b6e19715521f65aeb225c618a67f2121d9b3d942a6dd9081cac0af2a494f1d62",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "coalescing-contract",
    "attempt": 2,
    "resolution": "Rechecked coalescing, replay bounds, state-read guidance, and documentation on the final working-tree inputs.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Race tests passed newest-occurrence replacement, bounded retained-key deduplication and recovery behavior. Wake text and public guidance require rereading authoritative state and disclose coalescing. Public-doc, specification, and diff validators passed.",
    "digest": "b6e19715521f65aeb225c618a67f2121d9b3d942a6dd9081cac0af2a494f1d62",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-doc-validation.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-doc-validation.txt": "60077fc89f90f2e169fdbb57c63be5465c859518539ad3fbe19eec021c7536f7"
    }
  },
  {
    "id": "integrated-subscription-recovery",
    "attempt": 2,
    "resolution": "Reran both integrated browser projects after the prior local receipt became stale, inspected all eight current desktop/phone captures, and recorded the refreshed results.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Fresh managed desktop Chromium and mobile-chrome integrated runs each passed 3/3. Web typecheck/lint/i18n, focused tests 11/11, and workflow contract 34/34 passed. I inspected all eight mode/retrying/delayed/recovered captures: both layouts keep mode and delivery state legible, removal reachable, and phone content contained without clipping.",
    "digest": "b6e19715521f65aeb225c618a67f2121d9b3d942a6dd9081cac0af2a494f1d62",
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-desktop.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-mobile.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-desktop.log": "ad1151ed6a0d95db91f779a6abd91fc8c259ab9daef732142c3b3983c3955c77",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-review-mobile.log": "e32cf04850f33b18cea94ed4dfa04dca783314e68e7e27c32968915104cd0bf2",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-verified-go.log": "47f9e652d52a545c7392f8445fadc12fdf8ab73c99498930f2720d4525d81b16",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log": "f28cf958be8d9e746056ac2decd868e9b53761eca8691c083c00d9a27c09d262",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log": "b3768a061b5681bcd48f52e2b2e3d9856a3efbd1cd521188e112e527a75630a4",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png": "c0fe48f3024255c7decc7b74f7fba375c94d1c1e03930f88fea1c1937b8d8187",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png": "2f5ade9667ec995c65143a31cb4cb69808910532d179f1fa2963659c873d2ea1",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png": "8a25d443f00b0a71f804f15a710ba9fcc4d857ef358c69d5b693bf04a1d9a925",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png": "81f96efb3a6aea2a1655df5644b8c96fde96899db7d335d287256b83c06d018b",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png": "725bc13a2b6fc35f1d4d6c4272412ffd5d0314099f6aa2340bc67bed85dbeb06",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png": "01534b64691c2583b83e4994ea5a4ecdb396b3c6255a9755d2d3112e12789bd6"
    },
    "review": {
      "desktop/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "Modes stay beside targets in the existing tabs, with no added interaction path.",
        "visual_verdict": "pass",
        "visual": "Badges remain legible and subordinate to the target names."
      },
      "phone/modes": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "The full-height view keeps both modes and the Remove action reachable.",
        "visual_verdict": "pass",
        "visual": "Wrapped content stays legible without clipping or horizontal overflow."
      },
      "desktop/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry state and due time sit directly under the affected subscription.",
        "visual_verdict": "pass",
        "visual": "The orange status is distinct without competing with the mode badge."
      },
      "phone/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry timing is visible in the card and Remove remains reachable.",
        "visual_verdict": "pass",
        "visual": "Retry text wraps naturally with no clipping."
      },
      "desktop/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delayed delivery remains attached to its row.",
        "visual_verdict": "pass",
        "visual": "The status hierarchy remains clear beside the retry time."
      },
      "phone/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delayed state and removal are visible without another surface.",
        "visual_verdict": "pass",
        "visual": "Long labels stay within the card and remain legible."
      },
      "desktop/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery clears retry status without a user action.",
        "visual_verdict": "pass",
        "visual": "The row compacts cleanly and retains mode and event context."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The status clears while the same controls stay reachable.",
        "visual_verdict": "pass",
        "visual": "The card remains contained with no visual gap or clipping."
      }
    }
  },
  {
    "id": "automatic-retry",
    "attempt": 3,
    "resolution": "Refreshed retry evidence for the current package identity after adding the terminal-notice cleanup race regression.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The fresh seven-package race batch passed bounded retry progression, queue rediscovery after a storage outage, due-time admission and fresh-service restart recovery without a target event. Changed-file Go lint reported 0 issues.",
    "digest": "1fce4f4b22461007b7100555cd2585e336dcf777fd4021facc356c35007fd640",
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
    "id": "retry-fences",
    "attempt": 3,
    "resolution": "Refreshed retry ownership and cancellation evidence for the current package identity; the terminal-cleanup race was rechecked directly.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final race batch and isolated probes passed structured/passthrough removal and supersession fencing, valid terminal notices, transfer cleanup, stale retry-write rejection, Stop/Start generation ownership and recovery pagination beyond 100 rows. The named manual-removal and same-occurrence re-arm regressions both passed.",
    "digest": "1fce4f4b22461007b7100555cd2585e336dcf777fd4021facc356c35007fd640",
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
    "id": "coalescing-contract",
    "attempt": 3,
    "resolution": "Refreshed coalescing and public guidance evidence for the current package identity.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Race tests passed newest-occurrence replacement, bounded retained-key deduplication and recovery behavior. Wake text and public guidance require rereading authoritative state and disclose coalescing; public-doc and specification validators passed.",
    "digest": "1fce4f4b22461007b7100555cd2585e336dcf777fd4021facc356c35007fd640",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-doc-validation.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-doc-validation.txt": "60077fc89f90f2e169fdbb57c63be5465c859518539ad3fbe19eec021c7536f7"
    }
  },
  {
    "id": "automatic-retry",
    "attempt": 4,
    "resolution": "Rebound unchanged passing retry implementation evidence to the clarified lifecycle design; only documentation changed after the recorded race suite.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final seven-package race batch still passes bounded retry progression, queue rediscovery after a storage outage, due-time admission and fresh-service restart recovery without a target event. Changed-file Go lint reported 0 issues.",
    "digest": "b6ea748062d7e97cdbda0d1b2b2021fa49deaa93b94cf8814247e05345b4c7b1",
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
    "id": "retry-fences",
    "attempt": 4,
    "resolution": "Rechecked the named terminal removal and same-occurrence re-arm regressions against the final code; no implementation change was needed.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final race batch and isolated probes pass structured/passthrough removal and supersession fencing, valid terminal notices, transfer cleanup, stale retry writes, Stop/Start generation ownership and recovery pagination beyond 100 rows. Fresh race tests for TestRemovedTerminalSubscriptionNoticeClearsSettlingBlocker and TestAgentSubscriptionRemovedTerminalCleanupPreservesRearmedOccurrence both passed.",
    "digest": "b6ea748062d7e97cdbda0d1b2b2021fa49deaa93b94cf8814247e05345b4c7b1",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.qHB4i1Mk.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.qHB4i1Mk.log": "f217622d2a27d03aaab7cf0eab1c47ddcd92e8c740af01273ff19b070897f5f8"
    }
  },
  {
    "id": "coalescing-contract",
    "attempt": 4,
    "resolution": "Revalidated wake coalescing, current-state guidance and the newly explicit observation-cycle consequence against the current lifecycle design.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The final race batch passes newest-occurrence replacement, bounded retained-key deduplication and recovery. Wake text and public guidance require rereading authoritative state and disclose coalescing; the lifecycle design now documents that observation-only cycles may produce recurring settled wakes. Current public-doc and specification validators passed.",
    "digest": "b6ea748062d7e97cdbda0d1b2b2021fa49deaa93b94cf8814247e05345b4c7b1",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.docs.vvsN9SYW.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.docs.vvsN9SYW.log": "e59a47ee47be58646cd7fe3393ed2cadf0e676a810d5cf5c11574a0d2d916700"
    }
  },
  {
    "id": "integrated-subscription-recovery",
    "attempt": 3,
    "resolution": "Reran full desktop and phone integrated journeys after the terminal-cleanup review and clarified the accepted observation-cycle limitation in the lifecycle design.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Fresh managed desktop Chromium and mobile-chrome integrated runs each passed 3/3. Web typecheck/lint/i18n, focused tests 11/11 and workflow contract 34/34 remain passing. I inspected all eight current mode/retrying/delayed/recovered captures: both layouts keep mode and delivery state legible, removal reachable and phone content contained without clipping. Separate fresh race tests passed explicit terminal removal and same-occurrence re-arm.",
    "digest": "b6ea748062d7e97cdbda0d1b2b2021fa49deaa93b94cf8814247e05345b4c7b1",
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.docs.vvsN9SYW.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log": "9a521f7eeb1039cef3cb72b247413b67bcb221ee45bcc9dd129c735fd567f24d",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log": "87691f794004e95dbd65d180159b601e0586e172b434dbbc089f825128bccb02",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-go-race.log": "a932a0c85aa234a92dc639e366b4df9e54e6e8d6273441864c37475c073ce911",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-replacement-final-lint-confirmed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.docs.vvsN9SYW.log": "e59a47ee47be58646cd7fe3393ed2cadf0e676a810d5cf5c11574a0d2d916700",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log": "f28cf958be8d9e746056ac2decd868e9b53761eca8691c083c00d9a27c09d262",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log": "b3768a061b5681bcd48f52e2b2e3d9856a3efbd1cd521188e112e527a75630a4",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-desktop-polish.log": "8e01c5e02e15271935feb0e8fa1e4a43ba6e0fceddade294c519334e3665838a",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-phone-polish.log": "647f7c32f8eb4b8c63bd62504540776ab36b1df858c9084dfcd49c44851c8346",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png": "c0fe48f3024255c7decc7b74f7fba375c94d1c1e03930f88fea1c1937b8d8187",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png": "2f5ade9667ec995c65143a31cb4cb69808910532d179f1fa2963659c873d2ea1",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png": "8a25d443f00b0a71f804f15a710ba9fcc4d857ef358c69d5b693bf04a1d9a925",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png": "81f96efb3a6aea2a1655df5644b8c96fde96899db7d335d287256b83c06d018b",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png": "725bc13a2b6fc35f1d4d6c4272412ffd5d0314099f6aa2340bc67bed85dbeb06",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png": "01534b64691c2583b83e4994ea5a4ecdb396b3c6255a9755d2d3112e12789bd6"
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
      },
      "desktop/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry state and due time sit directly under the affected subscription.",
        "visual_verdict": "pass",
        "visual": "The orange status is distinct without competing with the mode badge."
      },
      "phone/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry timing is visible in the card and Remove remains reachable.",
        "visual_verdict": "pass",
        "visual": "Retry text wraps naturally with no clipping."
      },
      "desktop/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delayed delivery remains attached to its row.",
        "visual_verdict": "pass",
        "visual": "The status hierarchy remains clear beside the retry time."
      },
      "phone/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delayed state and removal are visible without another surface.",
        "visual_verdict": "pass",
        "visual": "Long labels stay within the card and remain legible."
      },
      "desktop/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery clears retry status without a user action.",
        "visual_verdict": "pass",
        "visual": "The row compacts cleanly and retains mode and event context."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The status clears while the same controls stay reachable.",
        "visual_verdict": "pass",
        "visual": "The card remains contained with no visual gap or clipping."
      }
    }
  },
  {
    "id": "automatic-retry",
    "attempt": 5,
    "resolution": "Reran retry recovery coverage after the PostgreSQL fixture corrections and repository helper relocation.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The current five-package race batch passed bounded retry progression, queue rediscovery after a storage outage, due-time admission and fresh-service restart recovery without a target event. Focused changed-file lint reported 0 issues; gofmt and diff checks were clean.",
    "digest": "4a8778d0134525747c4aefc342365f4a9321f6d002292927f7b0f34edb2f21dc",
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
    "id": "retry-fences",
    "attempt": 5,
    "resolution": "Reran terminal-removal and same-occurrence re-arm coverage on the current working tree after the repository cleanup helper relocation.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The current five-package race batch included the explicit manual terminal-removal and same-occurrence re-arm regressions. Independent probes also passed structured/passthrough removal and supersession fencing, valid terminal notices, transfer cleanup, stale retry-write rejection, Stop/Start generation ownership and recovery pagination beyond 100 rows. Focused changed-file lint and formatting checks passed.",
    "digest": "4a8778d0134525747c4aefc342365f4a9321f6d002292927f7b0f34edb2f21dc",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.qHB4i1Mk.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log": "56db086b966822ba7a0e16ed222923540934dbffc74eb67f73b107a4c972f60e",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.qHB4i1Mk.log": "f217622d2a27d03aaab7cf0eab1c47ddcd92e8c740af01273ff19b070897f5f8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-review-probes.log": "13e93882d768dd50ec6d00bf64959d8e11217927c205d6d8542c0192a95192b8",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "coalescing-contract",
    "attempt": 5,
    "resolution": "Refreshed coalescing and public-guidance evidence to the current source identity; those runtime and documentation inputs were unchanged by the backend fixture corrections.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "The current race batch passed newest-occurrence replacement, bounded retained-key deduplication and recovery behavior. Wake text and public guidance require rereading authoritative state and disclose coalescing; public-document validation previously passed on unchanged docs.",
    "digest": "4a8778d0134525747c4aefc342365f4a9321f6d002292927f7b0f34edb2f21dc",
    "verdict": "pass",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.docs.vvsN9SYW.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log": "56db086b966822ba7a0e16ed222923540934dbffc74eb67f73b107a4c972f60e",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.docs.vvsN9SYW.log": "e59a47ee47be58646cd7fe3393ed2cadf0e676a810d5cf5c11574a0d2d916700"
    }
  },
  {
    "id": "integrated-subscription-recovery",
    "attempt": 4,
    "resolution": "Rebound the unchanged browser/static evidence to the current package identity; subsequent backend fixture and file-organization changes do not alter UI inputs. Reran the backend race batch.",
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "Managed desktop Chromium and mobile-chrome integrated runs each passed 3/3; panel polish reruns passed 2/2 each. Web typecheck/lint/i18n, focused tests 11/11 and workflow contract 34/34 passed. All eight current mode/retrying/delayed/recovered captures were inspected: status and mode are legible, removal is reachable, and phone content has no clipping.",
    "digest": "4a8778d0134525747c4aefc342365f4a9321f6d002292927f7b0f34edb2f21dc",
    "verdict": "pass",
    "proof_kind": "simulated",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.U8ZJzCJn.log": "9a521f7eeb1039cef3cb72b247413b67bcb221ee45bcc9dd129c735fd567f24d",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.e2e.b7G7wVTx.log": "87691f794004e95dbd65d180159b601e0586e172b434dbbc089f825128bccb02",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.Hmug4g1e.log": "56db086b966822ba7a0e16ed222923540934dbffc74eb67f73b107a4c972f60e",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/local-lint-verify/kandev-run.backend-lint.TGlt86w3.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-web-final.log": "f28cf958be8d9e746056ac2decd868e9b53761eca8691c083c00d9a27c09d262",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-sub-retry-workflow-contract.log": "b3768a061b5681bcd48f52e2b2e3d9856a3efbd1cd521188e112e527a75630a4",
      "apps/web/.pr-assets/agent-subscription-reliability/web-unit.log": "811c272254096a058fd29b8a5df7765b2f66a3c8e6e640c16f81e085050c1451",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-watching-modes.png": "26f273ec9de33e1975568fcf8f83098d46e804dae420808d3c04cd7863199b59",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-watching-modes.png": "28f811eb8567b2fe83ff5aa05b77dc34c3a515cdc073c4a5e9c8e3496d125564",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png": "c0fe48f3024255c7decc7b74f7fba375c94d1c1e03930f88fea1c1937b8d8187",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png": "2f5ade9667ec995c65143a31cb4cb69808910532d179f1fa2963659c873d2ea1",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png": "8a25d443f00b0a71f804f15a710ba9fcc4d857ef358c69d5b693bf04a1d9a925",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png": "81f96efb3a6aea2a1655df5644b8c96fde96899db7d335d287256b83c06d018b",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png": "725bc13a2b6fc35f1d4d6c4272412ffd5d0314099f6aa2340bc67bed85dbeb06",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png": "01534b64691c2583b83e4994ea5a4ecdb396b3c6255a9755d2d3112e12789bd6"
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
      },
      "desktop/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry state and due time sit directly under the affected subscription.",
        "visual_verdict": "pass",
        "visual": "The orange status is distinct without competing with the mode badge."
      },
      "phone/retrying": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-retrying.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry timing is visible in the card and Remove remains reachable.",
        "visual_verdict": "pass",
        "visual": "The next retry text wraps naturally with no clipping."
      },
      "desktop/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Delayed delivery remains attached to its row.",
        "visual_verdict": "pass",
        "visual": "The status hierarchy remains clear beside the retry time."
      },
      "phone/delayed": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delayed state and removal action are visible without another surface.",
        "visual_verdict": "pass",
        "visual": "Long labels stay within the card and remain legible."
      },
      "desktop/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery clears retry status without a user action.",
        "visual_verdict": "pass",
        "visual": "The row compacts cleanly and retains mode and event context."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The status clears while the same controls stay reachable.",
        "visual_verdict": "pass",
        "visual": "The card remains contained with no visual gap or clipping."
      }
    }
  },
  {
    "id": "postgres-modes",
    "attempt": 1,
    "revision": "6526f006f73a1c28944e64468f4496e182999eac",
    "observed": "TestAgentSubscriptionAdmissionPostgres and TestAgentSubscriptionStorePostgres both passed with non-skipped reports against local Docker PostgreSQL 16.16 and 18.7. These local runs do not establish candidate-specific hosted CI evidence, so the required hosted scenario remains blocked.",
    "digest": "4a8778d0134525747c4aefc342365f4a9321f6d002292927f7b0f34edb2f21dc",
    "verdict": "blocked",
    "proof_kind": "local",
    "evidence": [
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.QiYFZNDI.log",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.GF89zoLq.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.QiYFZNDI.log": "7e9255b2d9af19fad23e18133ca70d7dede29c192ddfb52e50dc2bd32bc828f2",
      "apps/web/.pr-assets/agent-subscription-reliability/final-handoff/kandev-run.backend-test.GF89zoLq.log": "4e2e35a52c7888c55ece1926c418d333d1dfe44e255bfad6a53e57b5d11cfbdf"
    }
  }
]
```
