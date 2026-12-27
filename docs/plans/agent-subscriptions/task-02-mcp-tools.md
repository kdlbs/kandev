---
id: "02-mcp-tools"
specification_version: 1
title: "Subscription MCP tools"
status: in_progress
wave: 2
depends_on: []
finishes_after:
  - "01-subscription-core"
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.9
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
---

# Task 02: Subscription MCP tools

## Approved continuation

The [reliability package](../agent-subscription-reliability/plan.md) owns the
2026-12-26 mode, cycle, retry and coalescing changes. Revalidate this order's
affected scenarios against that contract before completion; existing Results
prove earlier inputs only. Preserve the existing deferred work and CI gates.

## Summary

Add the optional built-in package `kandev-subscriptions` with
`subscribe_kandev`, `unsubscribe_kandev` and `list_subscriptions_kandev` for
session and task targets, exactly as defined by the
[MCP contract](../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md).
The subscriber always comes from the trusted principal. Document the tools
publicly.

## In scope

- `PackageSubscriptions`: eligibility, catalog descriptor, tool membership,
  registration, strict-argument validation and WebSocket actions.
- The `subscriptions_section` prompt line, and the package label and
  description in every web locale.
- The web package allowlists listed in the contract's Package section, so
  manifests with the new package validate and tool-call cards recognize
  `kandev-subscriptions`.
- The contract's definitions, target grammar for `session:` and `task:`,
  response shapes and `state` mapping for session and task targets.
- Handler mapping of admission outcomes to the contract's error codes:
  self-target, workspace, existence, ended target, unsupported event, limit
  of 20 with re-subscribe allowed, own-task `settled` and reciprocal
  `settled` at session and task level. Atomicity is proven in task 01.
- The definition and response budget tests.
- Public docs in `docs/public/agent-communication.md`,
  `docs/public/automation-and-mcp.md` and `docs/public/coverage.json`.

## Out of scope

- PR and MR URL targets and their `state` values, which task 03 adds. Until
  then a URL target returns `invalid_argument`.
- `plugin:` targets and source listing, which task 07 adds. In this PR,
  `plugin:` targets and the `sources` argument are unsupported and return
  `invalid_argument`.

## Acceptance

- Each tool's success and rejection paths are covered through the real
  handler and the task 01 service, with the contract's exact codes.
- Principals without a session get `no_session`, and other sessions' IDs
  read as `not_found`.
- The package is selected by default, absent when policy removes it, and
  ineligible on Office and configuration surfaces.
- The definitions and prompt line stay within budget.
- The catalog and public docs validators pass.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/mcpconfig/builtin_policy.go",
    "apps/backend/internal/agent/mcpconfig/builtin_choices.go",
    "apps/backend/internal/agent/mcpconfig/builtin_policy_test.go",
    "apps/backend/internal/agent/mcpconfig/builtin_policy_view_test.go",
    "apps/backend/internal/common/mcpurl/builtin.go",
    "apps/backend/internal/common/mcpurl/builtin_test.go",
    "apps/backend/internal/mcp/profile/builtin_packages.go",
    "apps/backend/internal/mcp/profile/builtin_packages_test.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors_test.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
    "apps/backend/internal/mcp/server/builtin_registration.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/agent_subscription_tools_test.go",
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/server/builtin_catalog_test.go",
    "apps/backend/internal/mcp/server/builtin_packages_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/agent/settings/store/builtin_mcp_policy_test.go",
    "apps/backend/internal/mcp/scope/principal.go",
    "apps/backend/internal/sysprompt/builtin_packages.go",
    "apps/backend/internal/sysprompt/builtin_packages_test.go",
    "apps/backend/config/prompts/kandev-context.md",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/lib/types/builtin-mcp.ts",
    "apps/web/lib/state/slices/session-runtime/builtin-mcp-validation.ts",
    "apps/web/lib/state/slices/session-runtime/builtin-mcp-validation.test.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-mcp-view-model.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-mcp-view-model.test.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-provider-binding.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-provider-catalog.test.ts",
    "apps/web/components/task/chat/messages/kandev/parse.ts",
    "apps/web/components/task/chat/messages/kandev/parse.test.ts",
    "apps/web/e2e/helpers/automation-mcp.ts",
    "apps/web/e2e/tests/automations-mcp-selection.spec.ts",
    "apps/web/e2e/tests/settings/mobile-automations-mcp-selection.spec.ts",
    "docs/public/builtin-mcp-packages.md",
    "docs/public/agent-communication.md",
    "docs/public/automation-and-mcp.md",
    "docs/public/coverage.json"
  ],
  "scenarios": [
    {
      "id": "mcp-package",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.9"
      ],
      "owner": "02-mcp-tools",
      "setup": "Manifests for a Kanban task with default policy, a Kanban task whose saved policy predates the subscriptions package, a Kanban task whose policy removes subscriptions, an automation, an Office task and a configuration chat",
      "action": "Build each manifest, register its servers and render its prompt. Serialize the three registered definitions.",
      "expected": "The web manifest validator accepts manifests with the subscriptions package and the tool-call parser maps kandev-subscriptions tools. The default task and the automation expose kandev-subscriptions with exactly the three tools and the prompt line. A saved policy that predates the package loads with its default selection; the removed policy, Office and configuration manifests have neither the tools nor the line, and an Office manifest naming the package fails validation. Definitions total at most 1,600 bytes and the line at most 160 bytes.",
      "check": "go test ./internal/common/mcpurl -run TestBuiltinMCPInstanceURL; go test ./internal/agent/settings/store -run '^TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage$'; go test ./internal/mcp/profile ./internal/mcp/server ./internal/sysprompt -run 'Subscription|BuiltinDescriptorsOwnNamesDefaultsAndActions|BuiltinPackageSelectionMatrix|BuiltinGuidanceFollowsBoundManifest'; pnpm --filter @kandev/web test -- builtin-mcp-validation builtin-mcp-view-model builtin-provider-catalog parse; automation MCP desktop and phone selection E2E",
      "surfaces": []
    },
    {
      "id": "mcp-subscribe",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.8"
      ],
      "owner": "02-mcp-tools",
      "setup": "Two tasks in one workspace, one in another workspace, principal bound to session A, plus one principal without a session",
      "action": "Subscribe to a sibling session, the same target again, self, the caller's own task for settled, a foreign-workspace task, a completed session, an unsupported event, a 21st new target, an existing target at 20, a direct mutual settled pair, settled on a task whose session already watches the caller's task, a re-subscribe that upgrades an existing failed-only watch to failed plus settled while the target watches the caller for settled, a malformed target, a ref on a session target, and any call from the sessionless principal",
      "expected": "First call returns id, label, events, a state from the session set and created true. The repeat and the existing target at 20 return the same id with created false. The settled upgrade returns would_never_settle and the row keeps failed only. The other rejections return self_target, would_never_settle, not_found, target_ended, unsupported_event listing valid events, limit_reached, invalid_argument and no_session. Every response and message stays within the contract bounds.",
      "check": "go test ./internal/mcp/handlers -run 'TestSubscribeKandev|TestSubscriptionToolErrorCodes'",
      "surfaces": []
    },
    {
      "id": "mcp-unsubscribe-list",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.6"
      ],
      "owner": "02-mcp-tools",
      "setup": "Session A with two active subscriptions, one of them woken once, and session B with one",
      "action": "A lists with omitted arguments, unsubscribes one of its own twice, then tries B's ID",
      "expected": "The list tool forwards an empty object when the client omits arguments. List shows A's two rows with target, label and events, and last and last_at only on the woken row, with no sources key. The first unsubscribe returns ended true and the second ended false. B's ID returns not_found and B's row stays active.",
      "check": "go test ./internal/mcp/handlers -run 'Test(Unsubscribe|ListSubscriptions)Kandev'; go test ./internal/mcp/server -run '^TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted$'",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/mcpconfig -run 'TestBuiltinPolicy')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/common/mcpurl -run TestBuiltinMCPInstanceURL)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/mcp/profile ./internal/mcp/server ./internal/sysprompt -run 'Subscription|Catalog|ArgumentValidation|Package')
bash scripts/lint-go-changed apps/backend/internal/agent/mcpconfig/builtin_policy.go apps/backend/internal/agent/mcpconfig/builtin_policy_test.go apps/backend/internal/agent/mcpconfig/builtin_policy_view_test.go apps/backend/internal/common/mcpurl/builtin.go apps/backend/internal/common/mcpurl/builtin_test.go apps/backend/internal/mcp/profile/builtin_packages.go apps/backend/internal/mcp/profile/builtin_packages_test.go apps/backend/internal/mcp/profile/builtin_descriptors.go apps/backend/internal/mcp/profile/builtin_descriptors_test.go apps/backend/internal/mcp/profile/builtin_catalog.go apps/backend/internal/mcp/server/builtin_registration.go apps/backend/internal/mcp/server/server.go apps/backend/internal/mcp/server/handlers.go apps/backend/internal/mcp/server/tool_argument_validation.go apps/backend/internal/mcp/server/builtin_catalog_test.go apps/backend/internal/mcp/server/builtin_packages_test.go apps/backend/internal/mcp/handlers/handlers.go apps/backend/internal/mcp/handlers/agent_subscriptions.go apps/backend/internal/mcp/handlers/agent_subscriptions_test.go apps/backend/internal/sysprompt/builtin_packages.go apps/backend/internal/sysprompt/builtin_packages_test.go apps/backend/pkg/websocket/actions.go
(cd apps && pnpm --filter @kandev/web test -- builtin-mcp-validation builtin-mcp-view-model builtin-provider-catalog parse)
(cd apps && pnpm --filter @kandev/web typecheck)
(cd apps && pnpm --filter @kandev/web i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/automations-mcp-selection.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-automations-mcp-selection.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

See the scenario inputs, plus the package label in every other locale's
`settings.json`.

## Dependencies

Finishes after `01-subscription-core`. It builds on task 01's store and
service code but can start before task 01's PostgreSQL scenario has CI
evidence. It cannot complete any phase before task 01 does.

## Risks

- Tool names are stable once published. See
  [MCP tool name stability](../../specs/tasks/system-design/mcp-tool-name-stability.md).
- Package membership is part of the manifest and selection hash. Existing
  stored manifests without the package stay valid and simply lack the tools
  until their next binding.

## Parallelism

`sequential`

## Inputs

- Requirement section 001. The MCP contract, and the main design's
  Admission and Security sections.
- Pattern: `PackageWalkthroughs` for package wiring and prompt gating;
  `mcp/handlers/task_change_request.go` for principal checks.

## Review corrections (2026-12-26)

Review correction on 2026-12-26 (working tree over `6526f006f7`):
`TestSubscriptionResponseBoundsUnicodeLabelAndDetail` reproduced a 15-second
timeout: the response-size loop repeatedly truncated an already-eight-rune
detail to eight runes and never reached the label. Each iteration now removes
up to eight runes, eventually removing the optional detail and shortening the
label. The focused MCP and task-handler race suites passed. No tool contract
or subscription semantics changed.

## Results

```json
[
  {
    "id": "mcp-package",
    "attempt": 1,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "906bcc83ef6bb64f651c86939c02fc575934c4a9662c91e3b378a81c1575c828",
    "observed": "A prior managed MCP E2E attempt failed during fixture worktree cleanup with repository_context_unavailable. The raw temporary log was not retained, so the exact failing test and wrapped OS error are unverified; this is recorded as a failure, not a pass.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/initial-e2e-cleanup-failure.txt"
    ],
    "verdict": "fail",
    "resolution": "Retained the failure. Later managed E2E reruns used canonical TMPDIR and passed without changing cleanup safeguards."
  },
  {
    "id": "mcp-package",
    "attempt": 2,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "906bcc83ef6bb64f651c86939c02fc575934c4a9662c91e3b378a81c1575c828",
    "command": "Focused Go MCP policy/catalog/definition/prompt tests; focused web built-in MCP tests; typecheck, lint and i18n checks; public-doc validation; desktop automations-mcp-selection.spec.ts and mobile-automations-mcp-selection.spec.ts.",
    "observed": "MCP policy, catalog, definitions, prompt and handler tests passed; the six web test files passed 94 tests and the three subscription client/store/hook files passed 9 tests. Web typecheck, lint, i18n checks and public-doc validation passed. Desktop automation MCP E2E passed 8 tests and phone E2E passed 5; the default subscription package was present in the bound automation manifest.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.go-test.1Ar1ZDCT.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.web-test.CwrF9Mle.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.web-check.Q4gG6Pkd.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.e2e.Nwc54kpV.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-lint.2xSYekO3.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.docs-check.Fb458bld.log"
    ],
    "verdict": "pass",
    "resolution": "Retained the reported cleanup failure. Reran with TMPDIR set to the real path of os.tmpdir() on macOS; desktop and phone E2E passed without changing cleanup safeguards.",
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.go-test.1Ar1ZDCT.log": "bc6fa4d757149d0d478cfb04af6f0fb2d953570cf3ddba6397f473a04b61a6e1",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.web-test.CwrF9Mle.log": "fcad58b312d18ef32319eaf84204f92983c0af1f3244b1c7b864bd65b1ea6ab5",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.web-check.Q4gG6Pkd.log": "7f6b20d1e3c422f429c2546bb4ef17fa6b95bf694fa6aa56a8b092ff7e007ce9",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.e2e.Nwc54kpV.log": "3c466334a0c98e2d6e2b8d4c2d663d167e474782ba5c2aac5e12c29b49bc2b09",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.backend-lint.2xSYekO3.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.docs-check.Fb458bld.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    }
  },
  {
    "id": "mcp-subscribe",
    "attempt": 1,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "906bcc83ef6bb64f651c86939c02fc575934c4a9662c91e3b378a81c1575c828",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes')",
    "observed": "Subscription create, re-subscribe, admission rejection and contract error-code cases passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.go-test.1Ar1ZDCT.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.go-test.1Ar1ZDCT.log": "bc6fa4d757149d0d478cfb04af6f0fb2d953570cf3ddba6397f473a04b61a6e1"
    }
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 1,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "906bcc83ef6bb64f651c86939c02fc575934c4a9662c91e3b378a81c1575c828",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes')",
    "observed": "Unsubscribe ownership, repeat removal, per-session list contents and response bounds passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.go-test.1Ar1ZDCT.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kandev-run.go-test.1Ar1ZDCT.log": "bc6fa4d757149d0d478cfb04af6f0fb2d953570cf3ddba6397f473a04b61a6e1"
    }
  },
  {
    "id": "mcp-package",
    "attempt": 3,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "4d2cf636b7289042437e68e5e1149a7dcee226b321718e376e3a90e38b87e148",
    "command": "Focused MCP policy, URL, catalog, definition and prompt Go tests; focused built-in MCP and subscription Vitest files; web typecheck, lint and i18n checks; public-doc validation; managed desktop and phone automation MCP plus subscription-panel E2E.",
    "observed": "MCP policy, package selection, definitions, prompt and URL tests passed. Seven web test files passed 68 tests; typecheck, lint, i18n and public-doc validation passed. Desktop E2E passed 10 tests and phone E2E passed 7, including automation package selection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-8fusoatt/log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-00rzpper/log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-4d589ltn/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log": "87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-8fusoatt/log": "8112df5d86a8da5c526b4ce5cf8217beaa32d8844fab07d0d1691456ecdfe228",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-00rzpper/log": "5c32ac9d038824b80ac719ffde5da58ef3c8e968c324f126e1d45deb25adb70d",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-4d589ltn/log": "88c98e26a27a33f41966da08e5d0f2c73be75724a6b2013ff9006e12016550fc"
    },
    "verdict": "pass",
    "resolution": "Reran on the current candidate after the subscription admission and terminal-delivery review fixes; the earlier cleanup failure remains recorded as resolved by successful reruns."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 2,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "4d2cf636b7289042437e68e5e1149a7dcee226b321718e376e3a90e38b87e148",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscription|Subscri')",
    "observed": "Subscribe, re-subscribe, admission rejection and exact contract error-code cases passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log": "87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"
    },
    "verdict": "pass",
    "resolution": "Reran MCP and task-handler subscription tests against the revised admission path."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 2,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "4d2cf636b7289042437e68e5e1149a7dcee226b321718e376e3a90e38b87e148",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscription|Subscri')",
    "observed": "Unsubscribe ownership, repeat removal, per-session list contents and response bounds passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-panel-review/kdev-verify-n11xen46/log": "87edb3a0bc6d8e84c429a35bd41aba4614951aead7dd5058a5ee5ad20ac877d0"
    },
    "verdict": "pass",
    "resolution": "Reran MCP and task-handler subscription tests against the current list and removal contract."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 3,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "539f080f82d42c8f544dcfec6ecf60c3700f9064177ce5b334643a4ea28a90f3",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe, re-subscribe, admission rejection and exact contract error-code cases passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Reran the focused handlers after the admission and design evidence inputs changed."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 3,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "539f080f82d42c8f544dcfec6ecf60c3700f9064177ce5b334643a4ea28a90f3",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Unsubscribe ownership, repeated removal, per-session list contents and response bounds passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Reran the list and removal cases on the current candidate."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "6158a255e3b720f53ef37573840f8bd35d306810da591e9afee1326e5abb9eee",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe, re-subscribe, admission rejection and exact contract error-code cases passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed handler suite to the current plan digest."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "6158a255e3b720f53ef37573840f8bd35d306810da591e9afee1326e5abb9eee",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Unsubscribe ownership, repeated removal, per-session list contents and response bounds passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed list and removal suite to the current plan digest."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "088b1cb00f00d26c92c858980fa087d4f490285fb134783ef4c57ca8a88a6102",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe, re-subscribe, admission rejection and exact contract error-code cases passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed handler suite to the canonical current plan digest."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "088b1cb00f00d26c92c858980fa087d4f490285fb134783ef4c57ca8a88a6102",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Unsubscribe ownership, repeated removal, per-session list contents and response bounds passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed list and removal suite to the canonical current plan digest."
  },
  {
    "id": "mcp-package",
    "attempt": 4,
    "revision": "7788301f0798fd0f3e836155141e6aec7673fe3f + working tree",
    "digest": "dd923d8c32c3117673cafb249814ab4533ba045ae6bf4ae0ef81ade549fe443f",
    "command": "Focused backend MCP policy, URL, catalog, prompt and handler tests; plugin SDK, host and fixture suites; web MCP tests, typecheck, lint and i18n checks; managed desktop and phone MCP automation E2E.",
    "observed": "Backend MCP packages and handlers passed, including rejection of plugin targets and source-listing arguments. Web MCP tests passed (6 files, 94 tests); typecheck, lint and i18n checks passed. Desktop E2E passed 10 tests and phone E2E passed 7, including MCP automation selection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.Isc8rCog.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log": "462f486cd9fb6763b968f030671d42d3a151d4374e9886b1d1285fbf1238ced3",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.Isc8rCog.log": "f3b73dffbc2a86ab4f0b48336193e30124538be4dd91e6fe0a799733a7df146b"
    },
    "verdict": "pass",
    "resolution": "Refreshed all MCP-package evidence after removing plugin targets and sources from the shipped contract."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 6,
    "revision": "7788301f0798fd0f3e836155141e6aec7673fe3f + working tree",
    "digest": "dd923d8c32c3117673cafb249814ab4533ba045ae6bf4ae0ef81ade549fe443f",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe, re-subscribe, admission rejection and exact contract error cases passed under the race detector. Plugin targets and the deferred source-listing argument are rejected as invalid_argument.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Refreshed handler evidence for the sessions-and-tasks-only MCP target contract."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 6,
    "revision": "7788301f0798fd0f3e836155141e6aec7673fe3f + working tree",
    "digest": "dd923d8c32c3117673cafb249814ab4533ba045ae6bf4ae0ef81ade549fe443f",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Unsubscribe ownership, repeated removal, per-session list contents, response bounds and absence of source-listing output passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Refreshed list and removal evidence against the current supported-target contract."
  },
  {
    "id": "mcp-package",
    "attempt": 5,
    "revision": "7788301f07 + working tree",
    "digest": "dd923d8c32c3117673cafb249814ab4533ba045ae6bf4ae0ef81ade549fe443f",
    "command": "Focused backend MCP policy, catalog, prompt and handler tests; plugin SDK/host/fixture compatibility tests; web MCP tests, typecheck, lint and i18n; desktop and phone MCP automation E2E.",
    "observed": "Backend tests passed, including rejection of plugin targets and source-listing arguments. Web MCP tests passed (6 files, 94 tests); typecheck, lint and i18n passed. Desktop E2E passed 10 tests and phone E2E passed 7.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.Isc8rCog.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log": "e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log": "462f486cd9fb6763b968f030671d42d3a151d4374e9886b1d1285fbf1238ced3",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.Isc8rCog.log": "f3b73dffbc2a86ab4f0b48336193e30124538be4dd91e6fe0a799733a7df146b"
    },
    "verdict": "pass",
    "resolution": "Rebound the full MCP package evidence to the current proof-log hash."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 7,
    "revision": "7788301f07 + working tree",
    "digest": "dd923d8c32c3117673cafb249814ab4533ba045ae6bf4ae0ef81ade549fe443f",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe, re-subscribe, admission rejection and exact contract error cases passed under the race detector. Plugin targets and the deferred source-listing argument are rejected as invalid_argument.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log": "e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"
    },
    "verdict": "pass",
    "resolution": "Rebound the handler evidence to the current proof-log hash."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 7,
    "revision": "7788301f07 + working tree",
    "digest": "dd923d8c32c3117673cafb249814ab4533ba045ae6bf4ae0ef81ade549fe443f",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Unsubscribe ownership, repeated removal, per-session list contents, response bounds and absence of source-listing output passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log": "e0c5064ab55aa3254d1b1f0e02f420c1b718998d114dfce409c662e4a617795e"
    },
    "verdict": "pass",
    "resolution": "Rebound the list and removal evidence to the current proof-log hash."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 8,
    "revision": "4082383d631983173a7710ba0a4537568f219984 + working tree",
    "digest": "02935eba175faaea750f9f8504a83fbd54436aadbeb1381de561b7ef9d0de661",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe and admission paths passed under the race detector. Plugin targets, the deferred sources list argument and ref are rejected with invalid_argument.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/mcp-scope-correction-20261226.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/mcp-scope-correction-20261226.log": "3f15457f58ad50ef8490f49674ba98de641700016dc4a6c814e220849d979750"
    },
    "verdict": "pass",
    "resolution": "Verified the narrowed MCP target contract with explicit unsupported-field regression cases."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 8,
    "revision": "4082383d631983173a7710ba0a4537568f219984 + working tree",
    "digest": "02935eba175faaea750f9f8504a83fbd54436aadbeb1381de561b7ef9d0de661",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "List and unsubscribe ownership, repeated removal, response bounds and absence of source-listing output passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/mcp-scope-correction-20261226.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/mcp-scope-correction-20261226.log": "3f15457f58ad50ef8490f49674ba98de641700016dc4a6c814e220849d979750"
    },
    "verdict": "pass",
    "resolution": "Verified list and removal behavior still expose no unimplemented source enumeration."
  },
  {
    "id": "mcp-package",
    "attempt": 6,
    "revision": "4082383d631983173a7710ba0a4537568f219984 + working tree",
    "digest": "45d70d40f65229b3caa2be21abfed54e040a27bb9203397b9e3e766cf8883466",
    "command": "(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium e2e/tests/automations-mcp-selection.spec.ts)",
    "observed": "The desktop E2E run had 7 passing and 1 failing test. Test 6's cleanup hit repository_context_unavailable during worktree path-ownership inspection while TMPDIR used the symlink path.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.tI0kx7vD.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.tI0kx7vD.log": "521aba8b1f81f70c5a856ea64c4ead983523af58a76e46307d84849a4522209d"
    },
    "verdict": "fail",
    "resolution": "Reran desktop and phone automation selection with canonical TMPDIR; both suites passed."
  },
  {
    "id": "mcp-package",
    "attempt": 7,
    "revision": "4082383d631983173a7710ba0a4537568f219984 + working tree",
    "digest": "45d70d40f65229b3caa2be21abfed54e040a27bb9203397b9e3e766cf8883466",
    "command": "Focused backend MCP and handler tests; web MCP tests, typecheck, lint and i18n; public-doc and spec validation; desktop and phone automation MCP selection E2E.",
    "observed": "Backend MCP packages and handlers passed. Web MCP tests passed (6 files, 94 tests); typecheck, lint and i18n passed. Public-doc, spec and plan checks passed. Desktop E2E passed 8 tests and phone E2E passed 5.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-packages-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-handlers-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/mcp-package-current-20261226.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-go-lint-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-docs-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-automation-desktop-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-automation-phone-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-packages-final.log": "e794548d2f00f6964e55efe56ce4ec75147bd7cf36eeff95990e3c95e8e80574",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-handlers-final.log": "664ab4ad73f963869bcaa47115c9fdbd5ad13785b7dc50deb012c16c0b7d4b22",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/mcp-package-current-20261226.log": "51c95a557f747b0c3a9fc7ca1faea5e9e585376afd3d7bfafb08cf4645a5d46c",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log": "462f486cd9fb6763b968f030671d42d3a151d4374e9886b1d1285fbf1238ced3",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-docs-final.log": "e5a4d0c29fb9fe872af5b19a993c1924cd189e80f7362ba953682cff622877f7",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-automation-desktop-final.log": "8d4a701eb2ff553de8db1d4766b704aaeef551eb155b5de2ddc014b11f6077c4",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-automation-phone-final.log": "a093f343dd9e43ecf85b5ce00c63dc01121ae5bb158b8923ff37da02f4395738"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current session/task-only MCP package evidence after canonical-TMPDIR E2E reruns."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 9,
    "revision": "4082383d631983173a7710ba0a4537568f219984 + working tree",
    "digest": "45d70d40f65229b3caa2be21abfed54e040a27bb9203397b9e3e766cf8883466",
    "command": "(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe and admission cases passed under the race detector. Plugin targets and the deferred sources/ref arguments are rejected with invalid_argument.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-handlers-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-handlers-final.log": "664ab4ad73f963869bcaa47115c9fdbd5ad13785b7dc50deb012c16c0b7d4b22"
    },
    "verdict": "pass",
    "resolution": "Reran the unsupported-target and input-field regressions against the final contract wording."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 9,
    "revision": "4082383d631983173a7710ba0a4537568f219984 + working tree",
    "digest": "45d70d40f65229b3caa2be21abfed54e040a27bb9203397b9e3e766cf8883466",
    "command": "(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "List and unsubscribe ownership, repeated removal, response bounds, and absence of source-list output passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-handlers-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/task02-handlers-final.log": "664ab4ad73f963869bcaa47115c9fdbd5ad13785b7dc50deb012c16c0b7d4b22"
    },
    "verdict": "pass",
    "resolution": "Reran list and removal behavior against the contract that exposes no source enumeration."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 10,
    "revision": "045500d53aa8256f3b5772197e6801d510cf7676 + working tree",
    "digest": "e77eb948d4d218d448032c65e2864c7bd37697b3720b2f6810a8463b58e598a2",
    "command": "(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "Subscribe/admission regressions passed, including invalid_argument for plugin targets and ref; source and ref list arguments were rejected.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-mcp-scope.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-mcp-scope.log": "ad9e7e5b1ff5f4d1f7aba7d0fe5fa66933bc98d14f2d0175920e1ad6ca0feb1d"
    },
    "verdict": "pass",
    "resolution": "Reran the narrowed handler suite after adding explicit rejection coverage for both deferred list fields."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 10,
    "revision": "045500d53aa8256f3b5772197e6801d510cf7676 + working tree",
    "digest": "e77eb948d4d218d448032c65e2864c7bd37697b3720b2f6810a8463b58e598a2",
    "command": "(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers ./internal/task/handlers -run 'Subscri')",
    "observed": "List/removal ownership and response tests passed; the list tool rejected both sources and ref arguments under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-mcp-scope.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-mcp-scope.log": "ad9e7e5b1ff5f4d1f7aba7d0fe5fa66933bc98d14f2d0175920e1ad6ca0feb1d"
    },
    "verdict": "pass",
    "resolution": "Reran list and removal cases on the sessions-and-tasks-only contract."
  },
  {
    "id": "mcp-package",
    "attempt": 8,
    "revision": "045500d53aa8256f3b5772197e6801d510cf7676 + working tree",
    "digest": "e77eb948d4d218d448032c65e2864c7bd37697b3720b2f6810a8463b58e598a2",
    "command": "Focused backend MCP race matrix; web MCP Vitest, typecheck, lint and i18n; managed desktop/phone E2E; specification and public-doc validation.",
    "observed": "Backend MCP packages passed. Web tests passed (141 tests across 10 files); typecheck, lint, i18n and docs checks passed. Desktop E2E passed 15/15 and phone E2E 13/13, including automation MCP selection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-backend-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-mcp-scope.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-web-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-desktop-e2e.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-phone-e2e.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-docs-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-sleep-ratchet.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-backend-final.log": "345c458f7b9a40b06ecca52ef6f56d857167db87f8474aec205e21431659af5d",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-mcp-scope.log": "ad9e7e5b1ff5f4d1f7aba7d0fe5fa66933bc98d14f2d0175920e1ad6ca0feb1d",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-web-final.log": "90e49942efff85197ac5c40f290f96d2a1129dde3c173e3cddc439f3c45ccb5e",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-desktop-e2e.log": "5bdc6ee91c4bcf164bf7f4272e303b01c0b7c799e95ca9577a18c2e6153a1be4",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-phone-e2e.log": "356255cee9e2e0b4c38fd40d5557cc5459f146fc89cca0db4867d9cf24486a06",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-docs-final.log": "f17e2313810001615f5dcbd8f53c04470db9fec54a5dd3eb9243be8b212ae459",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/main-merge-sleep-ratchet.log": "c6eb7b5242872b4c241f0e4d6088a0ae9405a5e6c8a4768764ea153d83b0a326"
    },
    "verdict": "pass",
    "resolution": "Refreshed package-selection, automation, and documentation evidence on the latest merged candidate."
  },
  {
    "id": "mcp-package",
    "attempt": 9,
    "revision": "88a4019067 + working tree",
    "digest": "c5d42b9b90e3fbcfbb82d792c25c18ea14886acfc31ad0096f894699414402b3",
    "command": "Focused backend race matrix; six web MCP test files; web typecheck, lint and i18n; managed desktop and phone automation MCP selection.",
    "observed": "The backend policy, stored-policy compatibility, MCP server and subscription handler cases passed in the nine-package race matrix. All 94 web MCP tests passed. Typecheck, lint and i18n passed; desktop E2E passed 8 tests and phone E2E passed 5.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-test.4wHPK8uf.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-check.6oiPaKHS.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-lint.zzzEUqTf.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.5DDCJ7mH.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.VFiOmj0L.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log": "59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-test.4wHPK8uf.log": "231c9846cb9265308f88921dd41195a5aa9c7635871e9e649b4652cb0baa02d5",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-check.6oiPaKHS.log": "545fb54c84150d74c3ee3fa65e0e712157db15bd94443cfb1c83da2e1d518e19",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-lint.zzzEUqTf.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.5DDCJ7mH.log": "affa5676dbdecbc422fcd41429cae145665da0f4eceb062f1250a5f935ff2c1b",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.VFiOmj0L.log": "aa527f9588ea5323717fa82645bb9f8687141ccab9d8aedeb9fadb17fdc75f98"
    },
    "verdict": "pass",
    "resolution": "Reran the package, policy compatibility and MCP selection coverage after the review fixes."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 11,
    "revision": "88a4019067 + working tree",
    "digest": "c5d42b9b90e3fbcfbb82d792c25c18ea14886acfc31ad0096f894699414402b3",
    "command": "(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)",
    "observed": "Subscribe, resubscribe and admission cases passed under the race detector. Plugin targets and the deferred ref/source arguments remain rejected as invalid_argument.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log": "59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"
    },
    "verdict": "pass",
    "resolution": "Reran the supported-target and rejected-input tests after the review fixes."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 11,
    "revision": "88a4019067 + working tree",
    "digest": "c5d42b9b90e3fbcfbb82d792c25c18ea14886acfc31ad0096f894699414402b3",
    "command": "(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -race -count=1 -p=2 -run 'TestAgentSubscription|TestQueuedLifecycleDelivery|TestTransferTaskEndsAgentSubscriptions|TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted|TestBuiltinPolicy|TestBuiltinStoreLoadsPolicySavedBeforeSubscriptionsPackage|TestAgentSubscriptionChangedForwarding|TestTaskPRAutomationSummariesOnlyIncludeEnabledSwitches|Test(Subscribe|Unsubscribe|ListSubscriptions)Kandev|TestSubscriptionToolErrorCodes' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/mcp/server ./internal/task/handlers ./internal/agent/mcpconfig ./internal/agent/settings/store ./internal/gateway/websocket ./internal/backendapp ./internal/mcp/handlers)",
    "observed": "Unsubscribe ownership, repeated removal, list bounds and omitted-arguments forwarding passed under the race detector; the response exposes no source listing.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log": "59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"
    },
    "verdict": "pass",
    "resolution": "Reran list and removal behavior after the review fixes."
  },
  {
    "id": "mcp-package",
    "attempt": 10,
    "revision": "ff74b108fc + working tree",
    "digest": "c1f76c909934f0a437c0a39d3d32d3a0da14eba073f974ef1f06e635dabdaa38",
    "command": "Focused backend race matrix, web tests and static checks, plus desktop and phone E2E for MCP package selection and subscriptions.",
    "observed": "Saved policies predating the subscriptions package loaded with the default selection. Tool registration and omitted-argument forwarding passed; web checks passed. Desktop E2E passed 11 tests and phone E2E passed 8, including automation MCP selection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-test.TfSWR6j8.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-check.6oiPaKHS.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-lint.zzzEUqTf.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.aXU7rn0Z.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.MuBUw4i4.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log": "59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-test.TfSWR6j8.log": "4f0844cd55d60585d24918b2367360a8df5f67d90b87c6472fac2848e351f498",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.web-check.6oiPaKHS.log": "545fb54c84150d74c3ee3fa65e0e712157db15bd94443cfb1c83da2e1d518e19",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-lint.zzzEUqTf.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.aXU7rn0Z.log": "4e034e490d58d4fa098e896fc85b536a6d02a2b3be0b3de7b1d942d8bb9367b6",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.e2e.MuBUw4i4.log": "50ccbb9eaac0f2d68b3c3853f991569ed78b4cbbc74a89f0c3850b2eaff521c6"
    },
    "verdict": "pass",
    "resolution": "Reran on the merged candidate after the review fixes."
  },
  {
    "id": "mcp-subscribe",
    "attempt": 12,
    "revision": "ff74b108fc + working tree",
    "digest": "c1f76c909934f0a437c0a39d3d32d3a0da14eba073f974ef1f06e635dabdaa38",
    "command": "Focused subscription race matrix across orchestrator, SQLite, MCP server and handlers.",
    "observed": "Subscribe, resubscribe, admission, caller binding and rejected plugin/ref/source inputs passed under the race detector.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log": "59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"
    },
    "verdict": "pass",
    "resolution": "Reran after the review fixes."
  },
  {
    "id": "mcp-unsubscribe-list",
    "attempt": 12,
    "revision": "ff74b108fc + working tree",
    "digest": "c1f76c909934f0a437c0a39d3d32d3a0da14eba073f974ef1f06e635dabdaa38",
    "command": "Focused subscription race matrix across orchestrator, SQLite, MCP server and handlers.",
    "observed": "Unsubscribe ownership, repeated removal, list bounds and omitted-argument forwarding passed under the race detector; the result exposes no source listing.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-fix-review/kandev-run.backend-test.RJYRwLvj.log": "59ae3a6b04ef730d9d9ffe3f03b7e2dfe3b9527bfcc757b5331854b9bbc97247"
    },
    "verdict": "pass",
    "resolution": "Reran after the review fixes."
  }
]
```

## Resume

```json
{
  "code_complete": true,
  "progress": "Task 02 local scenarios pass on the sessions-and-tasks-only contract. Plugin targets and source listing are unsupported in this PR. The initial E2E cleanup failure is retained; canonical-TMPDIR reruns passed.",
  "files": "apps/backend/internal/agent/mcpconfig; apps/backend/internal/common/mcpurl; apps/backend/internal/mcp/profile; apps/backend/internal/mcp/server; apps/backend/internal/mcp/handlers/agent_subscriptions.go; apps/backend/internal/sysprompt; apps/web/lib/state/slices/session-runtime/builtin-mcp-validation.ts; apps/web/components/task/chat/mcp-explorer; apps/web/components/task/chat/messages/kandev/parse.ts; docs/public/agent-communication.md; docs/public/automation-and-mcp.md; docs/public/coverage.json",
  "evidence": "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kdev-verify-pzx7lmzc/log; /Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.web-check.AalSpPlN.log; /Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.e2e.Isc8rCog.log",
  "remaining": "Task 02 cannot close until 01-subscription-core satisfies its finishes_after gate. The prior PR-head PostgreSQL run passed both tests, but confirmation on the merged PR head is pending. Do not start a local PostgreSQL container.",
  "next": "After the merged PR-head PostgreSQL result is recorded, refresh plan context and next, then close Task 02 only if its dependency and evidence gates are satisfied."
}
```
