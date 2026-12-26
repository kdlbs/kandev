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
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/server/builtin_catalog_test.go",
    "apps/backend/internal/mcp/server/builtin_packages_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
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
      "setup": "Manifests for a Kanban task with default policy, a Kanban task whose policy removes subscriptions, an automation, an Office task and a configuration chat",
      "action": "Build each manifest, register its servers and render its prompt. Serialize the three registered definitions.",
      "expected": "The web manifest validator accepts manifests with the subscriptions package and the tool-call parser maps kandev-subscriptions tools. The default task and the automation expose kandev-subscriptions with exactly the three tools and the prompt line. The removed policy, Office and configuration manifests have neither the tools nor the line, and an Office manifest naming the package fails validation. Definitions total at most 1,600 bytes and the line at most 160 bytes.",
      "check": "go test ./internal/common/mcpurl -run TestBuiltinMCPInstanceURL; go test ./internal/mcp/profile ./internal/mcp/server ./internal/sysprompt -run 'Subscription|BuiltinDescriptorsOwnNamesDefaultsAndActions|BuiltinPackageSelectionMatrix|BuiltinGuidanceFollowsBoundManifest'; pnpm --filter @kandev/web test -- builtin-mcp-validation builtin-mcp-view-model builtin-provider-catalog parse; automation MCP desktop and phone selection E2E",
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
      "action": "A lists, unsubscribes one of its own twice, then tries B's ID",
      "expected": "List shows A's two rows with target, label and events, and last and last_at only on the woken row, with no sources key. The first unsubscribe returns ended true and the second ended false. B's ID returns not_found and B's row stays active.",
      "check": "go test ./internal/mcp/handlers -run 'Test(Unsubscribe|ListSubscriptions)Kandev'",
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
